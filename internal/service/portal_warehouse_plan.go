package service

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type WarehousePlanInput struct {
	Quantity  *int32   `json:"quantity"`
	PriceMode string   `json:"priceMode"`
	MarkupPct *float64 `json:"markupPct"`
	SellPrice *int64   `json:"sellPrice"`
	Reason    string   `json:"reason"`
}

func (s *PortalService) PlanWarehouseProduct(ctx context.Context, meta WarehouseMeta, placeID, productID uuid.UUID, in WarehousePlanInput) error {
	return s.whWrite(ctx, meta, domain.PermWarehouseUpdate, in.Reason, func(w *whTx) error { return s.whPlanWarehouseProduct(ctx, w, placeID, productID, in) })
}

func (s *PortalService) whPlanWarehouseProduct(ctx context.Context, w *whTx, placeID uuid.UUID, productID uuid.UUID, in WarehousePlanInput) error {
	artist, err := w.planArtist(ctx, productID, in)
	if err != nil {
		return err
	}
	d, err := w.load(ctx, whScope{Artist: &artist})
	if err != nil {
		return err
	}
	if err := w.lock(ctx, []uuid.UUID{placeID}, []uuid.UUID{productID}); err != nil {
		return err
	}
	p, err := d.openPlace(placeID)
	if err != nil {
		return err
	}
	var line store.WHLinesRow
	if *in.Quantity == 0 {
		line, err = d.cancelLine(placeID, productID)
	} else {
		line, err = d.planLine(p, d.productBy[productID], in)
	}
	if err != nil {
		return err
	}
	if err := w.saveLine(ctx, line); err != nil {
		return err
	}
	if err := w.autoConsent(ctx, placeID, artist); err != nil {
		return err
	}
	return whLog(ctx, w, "update", "warehouse_places", placeID, whPlanLog{ProductID: productID.String(), Plan: in})
}

func (w *whTx) planArtist(ctx context.Context, productID uuid.UUID, in WarehousePlanInput) (uuid.UUID, error) {
	if in.Quantity == nil {
		return uuid.Nil, errField("quantity is required")
	}
	if err := whQuantity(*in.Quantity, 0, "quantity"); err != nil {
		return uuid.Nil, err
	}
	products, err := w.q.WHProducts(ctx, store.WHProductsParams{ProductID: &productID})
	if err != nil {
		return uuid.Nil, err
	}
	if len(products) == 0 {
		return uuid.Nil, domain.ErrNotFound
	}
	return products[0].ArtistID, nil
}

type whPlanLog struct {
	ProductID string             `json:"productId"`
	Plan      WarehousePlanInput `json:"plan"`
}

func (d *whData) cancelLine(place, product uuid.UUID) (store.WHLinesRow, error) {
	l, ok := d.activeLine(place, product)
	if !ok {
		return l, domain.ErrNotFound
	}
	sent := d.sent[whKey{product, place}]
	if sent > math.MaxInt32 {
		return l, whConflict("sent quantity exceeds the supported limit")
	}
	if sent > 0 {
		l.Quantity = int32(sent)
		return l, nil
	}
	l.Quantity = 0
	for _, s := range d.sales {
		if s.PlaceID == place && s.ProductID == product {
			return l, nil
		}
	}
	l.Deleted = true
	return l, nil
}

func (d *whData) planLine(p store.WHPlacesRow, product store.WHProductsRow, in WarehousePlanInput) (store.WHLinesRow, error) {
	old, exists := d.activeLine(p.ID, product.ID)
	sent := d.sent[whKey{product.ID, p.ID}]
	qty := int64(*in.Quantity)
	if qty < sent {
		return old, whConflict("planned quantity cannot be less than the quantity already sent")
	}
	var previous int64
	if exists {
		previous = max(int64(old.Quantity)-sent, 0)
	}
	if qty-sent > previous && qty-sent > d.available(product.ID, &p.ID) {
		return old, whConflict("insufficient available stock in Warehouse for " + product.Sku)
	}
	if exists && old.Quantity != *in.Quantity && whSamePricing(old, in) {
		old.Quantity = *in.Quantity
		return old, nil
	}
	line := store.WHLinesRow{PlaceID: p.ID, ProductID: product.ID, Quantity: *in.Quantity, PriceMode: in.PriceMode}
	err := whSetPlanPrice(&line, p, product, in)
	return line, err
}

// whSamePricing identifies a quantity-only edit, which keeps the saved price.
func whSamePricing(old store.WHLinesRow, in WarehousePlanInput) bool {
	if old.PriceMode != in.PriceMode {
		return false
	}
	switch in.PriceMode {
	case whMarkup:
		m, err := whPercent(in.MarkupPct, 1000, "markupPct")
		return err == nil && m == old.MarkupPct
	case whGrossUp:
		if in.SellPrice == nil {
			return !old.ManualPrice
		}
		return *in.SellPrice == old.SellPrice
	default:
		return true
	}
}

func whSetPlanPrice(l *store.WHLinesRow, p store.WHPlacesRow, product store.WHProductsRow, in WarehousePlanInput) error {
	l.ListPrice = product.ListPrice
	var err error
	switch in.PriceMode {
	case whList:
		l.SellPrice = product.ListPrice
	case whGrossUp:
		if in.SellPrice != nil {
			l.SellPrice, err = whMoney(in.SellPrice, "sellPrice")
			if err == nil && l.SellPrice < product.ListPrice {
				err = errField("sellPrice cannot be below the list price")
			}
			l.ManualPrice = true
		} else {
			l.SellPrice, err = whGrossPrice(product.ListPrice, p.StorePct)
		}
	case whMarkup:
		l.MarkupPct, err = whPercent(in.MarkupPct, 1000, "markupPct")
		if err != nil {
			return err
		}
		if l.MarkupPct == 0 {
			return errField("markupPct must be greater than 0")
		}
		l.SellPrice, err = whMarkupPrice(product.ListPrice, l.MarkupPct)
	default:
		return errField("priceMode must be list, gross_up, or markup")
	}
	return err
}

type WarehouseSendLine struct {
	RequestID string `json:"requestId"`
	ProductID string `json:"productId"`
	Quantity  int32  `json:"quantity"`
}

type WarehouseSendInput struct {
	Day    string              `json:"day"`
	Lines  []WarehouseSendLine `json:"lines"`
	Reason string              `json:"reason"`
}

func whBatchSize(n int) error {
	if n < 1 || n > 2000 {
		return errField("supply between 1 and 2000 lines")
	}
	return nil
}

func (s *PortalService) SendWarehouseStock(ctx context.Context, meta WarehouseMeta, placeID uuid.UUID, in WarehouseSendInput) error {
	return s.whWrite(ctx, meta, domain.PermWarehouseUpdate, in.Reason, func(w *whTx) error { return s.whSendWarehouseStock(ctx, w, placeID, in) })
}

func (s *PortalService) whSendWarehouseStock(ctx context.Context, w *whTx, placeID uuid.UUID, in WarehouseSendInput) error {
	day, err := whPastDate(in.Day, "day")
	if err != nil {
		return err
	}
	moves, ids, err := whSendMoves(placeID, day, in.Lines)
	if err != nil {
		return err
	}
	d, err := whLoad(ctx, w.q, whScope{Place: &placeID})
	if err != nil {
		return err
	}
	if err := w.lock(ctx, []uuid.UUID{placeID}, ids); err != nil {
		return err
	}
	replayed, err := w.replaySend(ctx, moves)
	if err != nil || replayed {
		return err
	}
	p, err := d.openPlace(placeID)
	if err != nil {
		return err
	}
	if err := w.recordSend(ctx, d, p, moves); err != nil {
		return err
	}
	if err := whCheckLedger(ctx, w.q, ids); err != nil {
		return err
	}
	return whLog(ctx, w, "update", "warehouse_places", placeID, in)
}

func (w *whTx) replaySend(ctx context.Context, moves []store.WHCreateMoveParams) (bool, error) {
	replayed := 0
	for _, m := range moves {
		ok, err := whReplay(ctx, w.q, m)
		if err != nil {
			return false, err
		}
		if ok {
			replayed++
		}
	}
	if replayed == len(moves) {
		return true, nil
	}
	if replayed > 0 {
		return false, whConflict("some requestIds were already used")
	}
	return false, nil
}

func (w *whTx) recordSend(ctx context.Context, d *whData, p store.WHPlacesRow, moves []store.WHCreateMoveParams) error {
	for _, m := range moves {
		if err := d.checkSend(p, m); err != nil {
			return err
		}
		if err := w.q.WHCreateMove(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

func whSendMoves(place uuid.UUID, day time.Time, lines []WarehouseSendLine) ([]store.WHCreateMoveParams, []uuid.UUID, error) {
	if err := whBatchSize(len(lines)); err != nil {
		return nil, nil, err
	}
	moves := make([]store.WHCreateMoveParams, 0, len(lines))
	ids := make([]uuid.UUID, 0, len(lines))
	seenProducts := map[uuid.UUID]bool{}
	seenRequests := map[uuid.UUID]bool{}
	for _, l := range lines {
		product, err := whParseID(l.ProductID, "productId")
		if err != nil {
			return nil, nil, err
		}
		request, err := whParseID(l.RequestID, "requestId")
		if err != nil {
			return nil, nil, err
		}
		if err := whQuantity(l.Quantity, 1, "quantity"); err != nil {
			return nil, nil, err
		}
		if seenProducts[product] || seenRequests[request] {
			return nil, nil, errField("each product and requestId may appear only once")
		}
		seenProducts[product] = true
		seenRequests[request] = true
		dest := place
		moves = append(moves, store.WHCreateMoveParams{
			ID: request, ProductID: product, Kind: whTransfer, PlaceID: whMainID,
			DestinationID: &dest, Quantity: l.Quantity, Day: day,
		})
		ids = append(ids, product)
	}
	return moves, ids, nil
}

func (d *whData) checkSend(p store.WHPlacesRow, m store.WHCreateMoveParams) error {
	l, ok := d.activeLine(p.ID, m.ProductID)
	if !ok {
		return whConflict("add the product to this place before sending it")
	}
	product := d.productBy[m.ProductID]
	if _, ok := d.agreed(l); !ok {
		return whConflict("waiting for the artist to approve " + product.Sku)
	}
	if err := d.unlocked(product.ArtistID, whMovementPeriod(p, m.Day)); err != nil {
		return err
	}
	if p.Kind == whStore && p.StartsOn != nil && m.Day.Before(whMonth(*p.StartsOn)) {
		return errField("stock cannot be sent to a store before its opening month")
	}
	k := whKey{m.ProductID, p.ID}
	if d.sent[k]+int64(m.Quantity) > int64(l.Quantity) {
		return whConflict("that is more than the planned quantity for " + product.Sku)
	}
	if int64(m.Quantity) > d.available(m.ProductID, &p.ID) {
		return whConflict("insufficient available stock in Warehouse for " + product.Sku)
	}
	return nil
}
