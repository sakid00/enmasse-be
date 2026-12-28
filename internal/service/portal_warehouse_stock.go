package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type WarehouseProductInput struct {
	ArtistID        string `json:"artistId"`
	SKU             string `json:"sku"`
	Name            string `json:"name"`
	ListPrice       *int64 `json:"listPrice"`
	InitialQuantity int32  `json:"initialQuantity"`
	Reason          string `json:"reason"`
}

func (in *WarehouseProductInput) validateProduct() error {
	var err error
	if in.SKU, err = whText(in.SKU, 80, true, "sku"); err != nil {
		return err
	}
	if in.Name, err = whText(in.Name, 160, true, "name"); err != nil {
		return err
	}
	if _, err = whMoney(in.ListPrice, "listPrice"); err != nil {
		return err
	}
	return whQuantity(in.InitialQuantity, 0, "initialQuantity")
}

func (in *WarehouseProductInput) validate() (uuid.UUID, error) {
	artist, err := whParseID(in.ArtistID, "artistId")
	if err != nil {
		return uuid.Nil, err
	}
	return artist, in.validateProduct()
}

func (s *PortalService) CreateWarehouseProduct(ctx context.Context, meta WarehouseMeta, in WarehouseProductInput) (*WarehouseProduct, error) {
	var out *WarehouseProduct
	err := s.whWrite(ctx, meta, domain.PermWarehouseCreate, in.Reason, func(w *whTx) error { return s.whCreateWarehouseProduct(ctx, w, in, &out) })
	return out, err
}

func (s *PortalService) whCreateWarehouseProduct(ctx context.Context, w *whTx, in WarehouseProductInput, out **WarehouseProduct) error {
	artist, err := in.validate()
	if err != nil {
		return err
	}
	artists, err := w.q.WHArtists(ctx, &artist)
	if err != nil {
		return err
	}
	if len(artists) == 0 {
		return domain.ErrNotFound
	}
	if err := w.lock(ctx, nil, nil); err != nil {
		return err
	}
	id, err := w.q.WHCreateProduct(ctx, store.WHCreateProductParams{
		ArtistID: artist, Sku: in.SKU, Name: in.Name, ListPrice: *in.ListPrice,
	})
	if err != nil {
		return err
	}
	if in.InitialQuantity > 0 {
		if err := w.q.WHCreateMove(ctx, store.WHCreateMoveParams{
			ID: uuid.New(), ProductID: id, Kind: whIntake, PlaceID: whMainID,
			Quantity: in.InitialQuantity, Day: whToday(),
		}); err != nil {
			return err
		}
	}
	d, err := whLoad(ctx, w.q, whScope{Product: &id})
	if err != nil {
		return err
	}
	v := d.productView(d.productBy[id], nil)
	(*out) = &v
	return whLog(ctx, w, "create", "warehouse_products", id, v)
}

type WarehousePriceInput struct {
	ListPrice *int64 `json:"listPrice"`
	Reason    string `json:"reason"`
}

func (s *PortalService) UpdateWarehouseProduct(ctx context.Context, meta WarehouseMeta, id uuid.UUID, in WarehousePriceInput) error {
	return s.whWrite(ctx, meta, domain.PermWarehouseUpdate, in.Reason, func(w *whTx) error {
		price, err := whMoney(in.ListPrice, "listPrice")
		if err != nil {
			return err
		}
		d, err := w.load(ctx, whScope{Product: &id})
		if err != nil {
			return err
		}
		p, err := d.product(id)
		if err != nil {
			return err
		}
		if err := w.q.WHUpdateProductPrice(ctx, store.WHUpdateProductPriceParams{ID: id, ListPrice: price}); err != nil {
			return err
		}
		before := WarehousePriceInput{ListPrice: &p.ListPrice}
		return mutationLog(ctx, w.q, meta.Actor.UserID, "update", "warehouse_products", id, in.Reason, meta.RequestID, meta.IP, before, in)
	})
}

type WarehouseMoveInput struct {
	RequestID string  `json:"requestId"`
	Kind      string  `json:"kind"`
	PlaceID   *string `json:"placeId"`
	Quantity  int32   `json:"quantity"`
	Day       string  `json:"day"`
	Note      string  `json:"note"`
	Reason    string  `json:"reason"`
}

func (in WarehouseMoveInput) parse(product uuid.UUID) (store.WHCreateMoveParams, error) {
	m := store.WHCreateMoveParams{ProductID: product, Kind: in.Kind, Quantity: in.Quantity}
	var err error
	if m.ID, err = whParseID(in.RequestID, "requestId"); err != nil {
		return m, err
	}
	if err = whQuantity(in.Quantity, 1, "quantity"); err != nil {
		return m, err
	}
	if m.Day, err = whPastDate(in.Day, "day"); err != nil {
		return m, err
	}
	if m.Note, err = whText(in.Note, 500, false, "note"); err != nil {
		return m, err
	}
	place, err := whOptionalID(in.PlaceID, "placeId")
	if err != nil {
		return m, err
	}
	m.PlaceID = whMainID
	if place != nil {
		m.PlaceID = *place
	}
	return m, whMoveDirection(&m)
}

func whMoveDirection(m *store.WHCreateMoveParams) error {
	switch m.Kind {
	case whIntake:
		if m.PlaceID != whMainID {
			return errField("intake must go to Warehouse")
		}
	case whTransfer:
		if m.PlaceID == whMainID {
			return errField("placeId must identify the event or store to bring stock back from")
		}
		dest := whMainID
		m.DestinationID = &dest
	case whReturn, whDamage:
	default:
		return errField("kind must be intake, transfer, return, or damage")
	}
	return nil
}

func whSameUUID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// whReplay reports whether an identical movement was already recorded.
func whReplay(ctx context.Context, q *store.Queries, m store.WHCreateMoveParams) (bool, error) {
	old, err := q.WHGetMove(ctx, m.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !whSameMove(old, m) {
		return false, whConflict("requestId was already used for a different stock movement")
	}
	return true, nil
}

func whSameMove(old store.WarehouseMove, m store.WHCreateMoveParams) bool {
	return old.ProductID == m.ProductID && old.Kind == m.Kind && old.PlaceID == m.PlaceID &&
		whSameUUID(old.DestinationID, m.DestinationID) && old.Quantity == m.Quantity &&
		whDay(old.Day) == whDay(m.Day) && old.Note == m.Note && old.Closing == m.Closing
}

func (s *PortalService) RecordWarehouseMove(ctx context.Context, meta WarehouseMeta, product uuid.UUID, in WarehouseMoveInput) (*WarehouseMove, error) {
	var out *WarehouseMove
	err := s.whWrite(ctx, meta, domain.PermWarehouseUpdate, in.Reason, func(w *whTx) error {
		m, err := in.parse(product)
		if err != nil {
			return err
		}
		d, err := w.load(ctx, whScope{Product: &product})
		if err != nil {
			return err
		}
		p, err := d.product(product)
		if err != nil {
			return err
		}
		replay, err := whReplay(ctx, w.q, m)
		if err != nil {
			return err
		}
		if !replay {
			if err := w.recordMove(ctx, d, p, m); err != nil {
				return err
			}
		}
		v := d.moveView(store.WarehouseMove{
			ID: m.ID, ProductID: m.ProductID, Kind: m.Kind, PlaceID: m.PlaceID,
			DestinationID: m.DestinationID, Quantity: m.Quantity, Day: m.Day, Note: m.Note,
		})
		out = &v
		return nil
	})
	return out, err
}

func (w *whTx) recordMove(ctx context.Context, d *whData, p store.WHProductsRow, m store.WHCreateMoveParams) error {
	if err := w.lock(ctx, []uuid.UUID{m.PlaceID}, []uuid.UUID{p.ID}); err != nil {
		return err
	}
	if m.PlaceID != whMainID {
		place, err := d.openPlace(m.PlaceID)
		if err != nil {
			return err
		}
		if err := d.unlocked(p.ArtistID, whMovementPeriod(place, m.Day)); err != nil {
			return err
		}
	}
	if m.PlaceID == whMainID && m.Kind != whIntake {
		if int64(m.Quantity) > d.available(p.ID, nil) {
			return whConflict("insufficient available stock in Warehouse; some units may be reserved for events or stores")
		}
	}
	if err := w.q.WHCreateMove(ctx, m); err != nil {
		return err
	}
	if err := whCheckLedger(ctx, w.q, []uuid.UUID{p.ID}); err != nil {
		return err
	}
	return whLog(ctx, w, "create", "warehouse_moves", m.ID, d.moveView(store.WarehouseMove{
		ID: m.ID, ProductID: m.ProductID, Kind: m.Kind, PlaceID: m.PlaceID,
		DestinationID: m.DestinationID, Quantity: m.Quantity, Day: m.Day, Note: m.Note,
	}))
}

func whMovementPeriod(p store.WHPlacesRow, day time.Time) time.Time {
	if p.Kind == whEvent && p.EndsOn != nil {
		return *p.EndsOn
	}
	return day
}
