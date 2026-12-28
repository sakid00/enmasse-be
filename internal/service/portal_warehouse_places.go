package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type WarehousePlaceInput struct {
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	EventListID *string  `json:"eventListId"`
	StartsOn    string   `json:"startsOn"`
	EndsOn      *string  `json:"endsOn"`
	StorePct    *float64 `json:"storePct"`
	EnmassePct  *float64 `json:"enmassePct"`
	SplitMode   string   `json:"splitMode"`
	Reason      string   `json:"reason"`
}

func (in WarehousePlaceInput) parse(kind string) (store.WHCreatePlaceParams, error) {
	var p store.WHCreatePlaceParams
	if kind != whEvent && kind != whStore {
		return p, errField("kind must be event or store")
	}
	p.Kind = kind
	name, err := whText(strings.Join(strings.Fields(in.Name), " "), 100, true, "name")
	if err != nil {
		return p, err
	}
	p.Name = name
	if err := in.parseDates(&p); err != nil {
		return p, err
	}
	if p.EventListID, err = whOptionalID(in.EventListID, "eventListId"); err != nil {
		return p, err
	}
	if p.EventListID != nil && kind != whEvent {
		return p, errField("only an event can be linked to the event list")
	}
	return p, in.parseRates(&p)
}

func (in WarehousePlaceInput) parseDates(p *store.WHCreatePlaceParams) error {
	start, err := whParseDate(in.StartsOn, "startsOn")
	if err != nil {
		return err
	}
	p.StartsOn = &start
	hasEnd := in.EndsOn != nil && strings.TrimSpace(*in.EndsOn) != ""
	if p.Kind == whStore {
		if hasEnd {
			return errField("a store cannot have an end date")
		}
		return nil
	}
	if !hasEnd {
		return errField("endsOn is required for an event")
	}
	end, err := whParseDate(*in.EndsOn, "endsOn")
	if err != nil {
		return err
	}
	if end.Before(start) {
		return errField("endsOn cannot be before startsOn")
	}
	p.EndsOn = &end
	return nil
}

func (in WarehousePlaceInput) parseRates(p *store.WHCreatePlaceParams) error {
	var err error
	if p.StorePct, err = whPercent(in.StorePct, 100, "storePct"); err != nil {
		return err
	}
	if p.EnmassePct, err = whPercent(in.EnmassePct, 100, "enmassePct"); err != nil {
		return err
	}
	if in.SplitMode != whAfterStore && in.SplitMode != whThreeWay {
		return errField("splitMode must be after_store or three_way")
	}
	if in.SplitMode == whThreeWay && p.StorePct+p.EnmassePct > 10000 {
		return errField("storePct and enmassePct cannot add up to more than 100")
	}
	p.SplitMode = in.SplitMode
	return nil
}

func (w *whTx) checkEvent(ctx context.Context, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	rows, err := w.q.WHEvents(ctx, id)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return errField("eventListId does not identify an existing event")
	}
	return nil
}

func (s *PortalService) CreateWarehousePlace(ctx context.Context, meta WarehouseMeta, in WarehousePlaceInput) (*WarehousePlace, error) {
	var out *WarehousePlace
	err := s.whWrite(ctx, meta, domain.PermWarehouseCreate, in.Reason, func(w *whTx) error {
		p, err := in.parse(in.Kind)
		if err != nil {
			return err
		}
		if err := w.checkEvent(ctx, p.EventListID); err != nil {
			return err
		}
		if err := w.lock(ctx, nil, nil); err != nil {
			return err
		}
		id, err := w.q.WHCreatePlace(ctx, p)
		if err != nil {
			return err
		}
		d, err := whLoad(ctx, w.q, whScope{Place: &id})
		if err != nil {
			return err
		}
		v := d.placeView(d.placeByID[id])
		out = &v
		return whLog(ctx, w, "create", "warehouse_places", id, v)
	})
	return out, err
}

func (s *PortalService) UpdateWarehousePlace(ctx context.Context, meta WarehouseMeta, id uuid.UUID, in WarehousePlaceInput) error {
	return s.whWrite(ctx, meta, domain.PermWarehouseUpdate, in.Reason, func(w *whTx) error { return s.whUpdateWarehousePlace(ctx, w, meta, id, in) })
}

func (s *PortalService) whUpdateWarehousePlace(ctx context.Context, w *whTx, meta WarehouseMeta, id uuid.UUID, in WarehousePlaceInput) error {
	d, err := w.load(ctx, whScope{Place: &id})
	if err != nil {
		return err
	}
	old, err := d.openPlace(id)
	if err != nil {
		return err
	}
	next, err := w.preparePlaceUpdate(ctx, old, in)
	if err != nil {
		return err
	}
	if err := w.changePlaceDates(ctx, d, old, next); err != nil {
		return err
	}
	if err := w.q.WHUpdatePlace(ctx, store.WHUpdatePlaceParams{
		ID: id, Name: next.Name, EventListID: next.EventListID, StartsOn: next.StartsOn,
		EndsOn: next.EndsOn, StorePct: next.StorePct, EnmassePct: next.EnmassePct, SplitMode: next.SplitMode,
	}); err != nil {
		return err
	}
	if err := w.repricePlace(ctx, d, old, next); err != nil {
		return err
	}
	for _, a := range d.placeArtists(id) {
		if err := w.autoConsent(ctx, id, a); err != nil {
			return err
		}
	}
	return mutationLog(ctx, w.q, meta.Actor.UserID, "update", "warehouse_places", id, in.Reason, meta.RequestID, meta.IP, d.placeView(old), in)
}

func (w *whTx) preparePlaceUpdate(ctx context.Context, old store.WHPlacesRow, in WarehousePlaceInput) (store.WHCreatePlaceParams, error) {
	if in.Kind != "" && in.Kind != old.Kind {
		return store.WHCreatePlaceParams{}, errField("kind cannot be changed")
	}
	next, err := in.parse(old.Kind)
	if err != nil {
		return next, err
	}
	if !whSameUUID(old.EventListID, next.EventListID) {
		return next, w.checkEvent(ctx, next.EventListID)
	}
	return next, nil
}

func (d *whData) checkEventEndChange(old store.WHPlacesRow, end time.Time) error {
	if !end.After(d.today) {
		return nil
	}
	for _, sale := range d.sales {
		if sale.PlaceID == old.ID {
			return whConflict("the final report is already recorded, so the event cannot end in the future")
		}
	}
	return nil
}

func (w *whTx) changePlaceDates(ctx context.Context, d *whData, old store.WHPlacesRow, next store.WHCreatePlaceParams) error {
	if old.Kind == whStore {
		return d.checkStoreStart(old, *next.StartsOn)
	}
	if whSameDate(old.EndsOn, next.EndsOn) {
		return nil
	}
	if err := d.checkEventEndChange(old, *next.EndsOn); err != nil {
		return err
	}
	products := []uuid.UUID{}
	for _, l := range d.lines {
		if l.PlaceID != old.ID {
			continue
		}
		products = append(products, l.ProductID)
		if l.Deleted && d.sent[whKey{l.ProductID, old.ID}] == 0 {
			continue
		}
		artist := d.productBy[l.ProductID].ArtistID
		if err := d.checkEventDateLocks(old, *next.EndsOn, artist, l.ProductID); err != nil {
			return err
		}
	}
	if err := w.q.WHMoveEventSales(ctx, store.WHMoveEventSalesParams{PlaceID: old.ID, NewPeriod: *next.EndsOn}); err != nil {
		return err
	}
	return whCheckLedger(ctx, w.q, products)
}

func (d *whData) checkEventDateLocks(old store.WHPlacesRow, end time.Time, artist, product uuid.UUID) error {
	relevant := d.sent[whKey{product, old.ID}] > 0
	for _, s := range d.sales {
		if s.PlaceID == old.ID && s.ProductID == product {
			relevant = true
		}
	}
	if !relevant {
		return nil
	}
	if err := d.unlocked(artist, *old.EndsOn); err != nil {
		return err
	}
	return d.unlocked(artist, end)
}

func (d *whData) checkStoreStart(old store.WHPlacesRow, start time.Time) error {
	if whSameDate(old.StartsOn, &start) {
		return nil
	}
	month := whMonth(start)
	for _, m := range d.moves {
		if m.DestinationID != nil && *m.DestinationID == old.ID && m.Day.Before(month) {
			return whConflict("stock was already sent before that opening month")
		}
	}
	for _, s := range d.sales {
		if s.PlaceID == old.ID && s.Period.Before(month) {
			return whConflict("sales were already recorded before that opening month")
		}
	}
	return d.checkStoreStartPublished(old, start)
}

func (d *whData) checkStoreStartPublished(old store.WHPlacesRow, start time.Time) error {
	from, to := whMonth(*old.StartsOn), whMonth(start)
	if from.After(to) {
		from, to = to, from
	}
	for _, l := range d.lines {
		if l.PlaceID != old.ID || l.Deleted {
			continue
		}
		artist := d.productBy[l.ProductID].ArtistID
		for m := from; m.Before(to) && !m.After(d.today); m = m.AddDate(0, 1, 0) {
			if d.heldDuring(old.ID, l.ProductID, m) {
				if err := d.unlocked(artist, m); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (w *whTx) repricePlace(ctx context.Context, d *whData, old store.WHPlacesRow, next store.WHCreatePlaceParams) error {
	if old.StorePct == next.StorePct {
		return nil
	}
	for _, l := range d.lines {
		if l.PlaceID != old.ID || l.Deleted || l.PriceMode != whGrossUp || l.ManualPrice {
			continue
		}
		product := d.productBy[l.ProductID]
		price, err := whGrossPrice(product.ListPrice, next.StorePct)
		if err != nil {
			return err
		}
		l.SellPrice = price
		l.ListPrice = product.ListPrice
		if err := w.saveLine(ctx, l); err != nil {
			return err
		}
	}
	return nil
}

func (w *whTx) saveLine(ctx context.Context, l store.WHLinesRow) error {
	return w.q.WHSaveLine(ctx, store.WHSaveLineParams{
		PlaceID: l.PlaceID, ProductID: l.ProductID, Quantity: l.Quantity, PriceMode: l.PriceMode,
		MarkupPct: whMarkupParam(l.PriceMode, l.MarkupPct), ListPrice: l.ListPrice,
		SellPrice: l.SellPrice, ManualPrice: l.ManualPrice, Deleted: l.Deleted,
	})
}

func (d *whData) checkPlaceDeletable(id uuid.UUID) error {
	for _, m := range d.moves {
		if m.PlaceID == id || (m.DestinationID != nil && *m.DestinationID == id) {
			return whConflict("this place already has stock movements; close it instead")
		}
	}
	for _, sale := range d.sales {
		if sale.PlaceID == id {
			return whConflict("this place already has sales; close it instead")
		}
	}
	return nil
}

func (s *PortalService) DeleteWarehousePlace(ctx context.Context, meta WarehouseMeta, id uuid.UUID, reason string) error {
	return s.whWrite(ctx, meta, domain.PermWarehouseDelete, reason, func(w *whTx) error { return s.whDeleteWarehousePlace(ctx, w, id) })
}

func (s *PortalService) whDeleteWarehousePlace(ctx context.Context, w *whTx, id uuid.UUID) error {
	d, err := w.load(ctx, whScope{Place: &id})
	if err != nil {
		return err
	}
	p, err := d.openPlace(id)
	if err != nil {
		return err
	}
	if err := d.checkPlaceDeletable(id); err != nil {
		return err
	}
	if err := w.q.WHSupersedePlaceRequests(ctx, id); err != nil {
		return err
	}
	if err := w.q.WHDeletePlaceLines(ctx, id); err != nil {
		return err
	}
	if err := w.q.WHDeletePlace(ctx, id); err != nil {
		return err
	}
	return whLog(ctx, w, "delete", "warehouse_places", id, d.placeView(p))
}
