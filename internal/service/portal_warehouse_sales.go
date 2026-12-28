package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type WarehouseSaleInput struct {
	ProductID   string `json:"productId"`
	Quantity    *int32 `json:"quantity"`
	Gross       *int64 `json:"gross"`
	Discount    *int64 `json:"discount"`
	Recalculate bool   `json:"recalculate"`
}

type WarehouseSalesInput struct {
	Month  string               `json:"month"`
	Lines  []WarehouseSaleInput `json:"lines"`
	Reason string               `json:"reason"`
}

func (d *whData) salePeriod(p store.WHPlacesRow, month string) (time.Time, error) {
	if p.Kind == whEvent {
		if d.today.Before(*p.EndsOn) {
			return time.Time{}, whConflict("the final report opens on the last day of the event")
		}
		return *p.EndsOn, nil
	}
	m, err := whParseDate(month, "month")
	if err != nil {
		return time.Time{}, err
	}
	if m.Day() != 1 {
		return time.Time{}, errField("month must be the first day of a month")
	}
	if m.After(d.today) || m.Before(whMonth(*p.StartsOn)) {
		return time.Time{}, errField("month must be between the opening of this store and the current month")
	}
	return m, nil
}

func (in WarehouseSaleInput) parse() (store.WHSaveSaleParams, error) {
	var out store.WHSaveSaleParams
	var err error
	if out.ProductID, err = whParseID(in.ProductID, "productId"); err != nil {
		return out, err
	}
	if in.Quantity == nil {
		return out, errField("quantity is required")
	}
	if err := whQuantity(*in.Quantity, 0, "quantity"); err != nil {
		return out, err
	}
	out.Quantity = *in.Quantity
	if out.Gross, err = whMoney(in.Gross, "gross"); err != nil {
		return out, err
	}
	if out.Discount, err = whMoney(in.Discount, "discount"); err != nil {
		return out, err
	}
	if out.Discount > out.Gross {
		return out, errField("discount cannot exceed gross")
	}
	if out.Quantity == 0 && out.Gross != 0 {
		return out, errField("gross must be zero when quantity is zero")
	}
	return out, nil
}

func (s *PortalService) SaveWarehouseSales(ctx context.Context, meta WarehouseMeta, placeID uuid.UUID, in WarehouseSalesInput) error {
	return s.whWrite(ctx, meta, domain.PermWarehouseUpdate, in.Reason, func(w *whTx) error { return s.whSaveWarehouseSales(ctx, w, placeID, in) })
}

func (s *PortalService) whSaveWarehouseSales(ctx context.Context, w *whTx, placeID uuid.UUID, in WarehouseSalesInput) error {
	if err := whBatchSize(len(in.Lines)); err != nil {
		return err
	}
	d, err := w.load(ctx, whScope{Place: &placeID})
	if err != nil {
		return err
	}
	p, err := d.openPlace(placeID)
	if err != nil {
		return err
	}
	period, err := d.salePeriod(p, in.Month)
	if err != nil {
		return err
	}
	seen := map[uuid.UUID]bool{}
	ids := []uuid.UUID{}
	for _, line := range in.Lines {
		id, err := w.saveSaleLine(ctx, d, p, period, line, seen)
		if err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := whCheckLedger(ctx, w.q, ids); err != nil {
		return err
	}
	return whLog(ctx, w, "update", "warehouse_places", placeID, in)
}

func (w *whTx) saveSaleLine(ctx context.Context, d *whData, p store.WHPlacesRow, period time.Time, line WarehouseSaleInput, seen map[uuid.UUID]bool) (uuid.UUID, error) {
	sale, err := line.parse()
	if err != nil {
		return uuid.Nil, err
	}
	if seen[sale.ProductID] {
		return uuid.Nil, errField("each product may appear only once")
	}
	seen[sale.ProductID] = true
	sale.PlaceID = p.ID
	sale.Period = period
	if err := d.prepareSale(p, &sale, line.Recalculate); err != nil {
		return uuid.Nil, err
	}
	return sale.ProductID, w.q.WHSaveSale(ctx, sale)
}

func (d *whData) prepareSale(p store.WHPlacesRow, sale *store.WHSaveSaleParams, recalculate bool) error {
	product, ok := d.productBy[sale.ProductID]
	if !ok || d.sent[whKey{sale.ProductID, p.ID}] == 0 {
		return whConflict("a product in this report was never sent to this place")
	}
	if err := d.unlocked(product.ArtistID, sale.Period); err != nil {
		return err
	}
	rates, ok := d.savedRates(*sale)
	if !ok || recalculate {
		rates, ok = d.agreedRates(p, sale.ProductID, sale.Period, recalculate)
	}
	if !ok {
		return whConflict("no agreed terms for " + product.Sku)
	}
	sale.StorePct = rates.Store
	sale.EnmassePct = rates.Enmasse
	sale.SplitMode = rates.Mode
	sale.StoreFee, sale.EnmasseFee = whSplit(sale.Gross-sale.Discount, rates)
	return nil
}

func (d *whData) savedRates(sale store.WHSaveSaleParams) (whRates, bool) {
	for _, s := range d.sales {
		if s.PlaceID == sale.PlaceID && s.ProductID == sale.ProductID && whDay(s.Period) == whDay(sale.Period) {
			return whRates{Store: s.StorePct, Enmasse: s.EnmassePct, Mode: s.SplitMode}, true
		}
	}
	return whRates{}, false
}

func (d *whData) agreedRates(p store.WHPlacesRow, product uuid.UUID, period time.Time, current bool) (whRates, bool) {
	a := d.agreements(p.ID, product)
	if len(a) == 0 {
		return whRates{}, false
	}
	if current || p.Kind == whEvent {
		return whOfferRates(a[0].Offer), true
	}
	end := period.AddDate(0, 1, -1)
	for _, agreement := range a {
		if !whDateOf(agreement.Effective).After(end) {
			return whOfferRates(agreement.Offer), true
		}
	}
	return whOfferRates(a[len(a)-1].Offer), true
}

type WarehouseCloseLine struct {
	ProductID string `json:"productId"`
	Missing   int32  `json:"missing"`
	Note      string `json:"note"`
}

type WarehouseCloseInput struct {
	Lines  []WarehouseCloseLine `json:"lines"`
	Reason string               `json:"reason"`
}

func (s *PortalService) CloseWarehousePlace(ctx context.Context, meta WarehouseMeta, placeID uuid.UUID, in WarehouseCloseInput) error {
	return s.whWrite(ctx, meta, domain.PermWarehouseUpdate, in.Reason, func(w *whTx) error {
		d, err := w.load(ctx, whScope{Place: &placeID})
		if err != nil {
			return err
		}
		p, err := d.openPlace(placeID)
		if err != nil {
			return err
		}
		if p.Kind == whEvent && d.today.Before(*p.EndsOn) {
			return whConflict("this event is still running")
		}
		for _, m := range d.missing(nil) {
			if m.Place == placeID {
				return whConflict("sales report is missing for " + d.productBy[m.Product].Sku + " (" + whDay(m.Period) + ")")
			}
		}
		counts, err := whCloseCounts(d, placeID, in.Lines)
		if err != nil {
			return err
		}
		return w.finishClose(ctx, d, p, counts, in)
	})
}

func whCloseCounts(d *whData, place uuid.UUID, lines []WarehouseCloseLine) (map[uuid.UUID]WarehouseCloseLine, error) {
	if len(lines) > 2000 {
		return nil, errField("supply up to 2000 lines")
	}
	out := map[uuid.UUID]WarehouseCloseLine{}
	for _, l := range lines {
		id, err := whParseID(l.ProductID, "productId")
		if err != nil {
			return nil, err
		}
		if _, dup := out[id]; dup {
			return nil, errField("each product may appear only once")
		}
		if _, ok := d.activeLine(place, id); !ok {
			return nil, errField("a closing line does not belong to this place")
		}
		if l.Missing < 0 || int64(l.Missing) > d.balance[whKey{id, place}] {
			return nil, errField("invalid number of missing units")
		}
		if l.Note, err = whText(l.Note, 480, l.Missing > 0, "note"); err != nil {
			return nil, err
		}
		out[id] = l
	}
	return out, nil
}

func (w *whTx) finishClose(ctx context.Context, d *whData, p store.WHPlacesRow, counts map[uuid.UUID]WarehouseCloseLine, in WarehouseCloseInput) error {
	// Set the closing time first so current-month store sales are deducted today.
	if err := w.q.WHClosePlace(ctx, store.WHClosePlaceParams{ID: p.ID, ClosedBy: &w.meta.Actor.UserID}); err != nil {
		return err
	}
	ids := []uuid.UUID{}
	for _, l := range d.lines {
		if l.PlaceID != p.ID || l.Deleted {
			continue
		}
		ids = append(ids, l.ProductID)
		if err := w.closeLine(ctx, d, p.ID, l.ProductID, counts[l.ProductID]); err != nil {
			return err
		}
	}
	if err := whCheckLedger(ctx, w.q, ids); err != nil {
		return err
	}
	if err := w.q.WHSupersedePlaceRequests(ctx, p.ID); err != nil {
		return err
	}
	return whLog(ctx, w, "close", "warehouse_places", p.ID, in)
}

func (w *whTx) closeLine(ctx context.Context, d *whData, place, product uuid.UUID, count WarehouseCloseLine) error {
	units := d.balance[whKey{product, place}]
	if count.Missing > 0 {
		if err := w.q.WHCreateMove(ctx, store.WHCreateMoveParams{
			ID: uuid.New(), ProductID: product, Kind: whDamage, PlaceID: place,
			Quantity: count.Missing, Day: d.today, Note: "Missing at close: " + count.Note, Closing: true,
		}); err != nil {
			return err
		}
	}
	remaining := units - int64(count.Missing)
	if remaining <= 0 {
		return nil
	}
	if remaining > 2147483647 {
		return whConflict("remaining quantity is too large")
	}
	dest := whMainID
	return w.q.WHCreateMove(ctx, store.WHCreateMoveParams{
		ID: uuid.New(), ProductID: product, Kind: whTransfer, PlaceID: place, DestinationID: &dest,
		Quantity: int32(remaining), Day: d.today, Note: "Returned at close", Closing: true,
	})
}
