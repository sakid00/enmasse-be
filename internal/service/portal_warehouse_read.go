package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func (d *whData) productView(p store.WHProductsRow, except *uuid.UUID) WarehouseProduct {
	var consigned int64
	for k, n := range d.balance {
		if k.Product == p.ID && k.Place != whMainID {
			consigned += n
		}
	}
	return WarehouseProduct{
		ID: p.ID.String(), ArtistID: p.ArtistID.String(), ArtistName: p.ArtistName,
		SKU: p.Sku, Name: p.Name, ListPrice: p.ListPrice,
		WarehouseQuantity: d.balance[whKey{p.ID, whMainID}],
		AvailableQuantity: max(d.available(p.ID, except), 0),
		ConsignedQuantity: consigned,
	}
}

func (d *whData) moveView(m store.WarehouseMove) WarehouseMove {
	v := WarehouseMove{
		ID: m.ID.String(), ProductID: m.ProductID.String(), Kind: m.Kind,
		PlaceID: m.PlaceID.String(), PlaceName: d.placeByID[m.PlaceID].Name,
		Quantity: m.Quantity, Day: whDay(m.Day), Note: m.Note,
	}
	if m.DestinationID != nil {
		v.DestinationID = whIDPtr(m.DestinationID)
		name := d.placeByID[*m.DestinationID].Name
		v.DestinationName = &name
	}
	return v
}

func (d *whData) placeStatus(p store.WHPlacesRow) string {
	switch {
	case p.ClosedAt.Valid:
		return "closed"
	case p.StartsOn != nil && p.StartsOn.After(d.today):
		return "upcoming"
	case p.EndsOn != nil && p.EndsOn.Before(d.today):
		return "reporting"
	default:
		return "live"
	}
}

func (d *whData) placeView(p store.WHPlacesRow) WarehousePlace {
	v := WarehousePlace{
		ID: p.ID.String(), Kind: p.Kind, Name: p.Name, EventListID: whIDPtr(p.EventListID),
		EndsOn: whDayPtr(p.EndsOn), StorePct: whPct(p.StorePct), EnmassePct: whPct(p.EnmassePct),
		SplitMode: p.SplitMode, Status: d.placeStatus(p), ClosedAt: whTimestamp(p.ClosedAt),
	}
	if p.StartsOn != nil {
		v.StartsOn = whDay(*p.StartsOn)
	}
	for k, n := range d.balance {
		if k.Place == p.ID {
			v.Quantity += n
		}
	}
	return v
}

func (d *whData) lineView(l store.WHLinesRow) WarehouseLine {
	p := d.productBy[l.ProductID]
	k := whKey{l.ProductID, l.PlaceID}
	place := l.PlaceID
	return WarehouseLine{
		ProductID: p.ID.String(), ArtistID: p.ArtistID.String(), ArtistName: p.ArtistName,
		SKU: p.Sku, Name: p.Name, ListPrice: l.ListPrice, Quantity: l.Quantity,
		PriceMode: l.PriceMode, MarkupPct: whMarkupView(l.PriceMode, l.MarkupPct),
		SellPrice: l.SellPrice, Sent: d.sent[k], Units: d.balance[k],
		Available: max(d.available(p.ID, &place), 0), ConsentStatus: d.consentStatus(l),
	}
}

func (d *whData) saleView(s store.WHSalesRow) WarehouseSale {
	p := d.productBy[s.ProductID]
	return WarehouseSale{
		ID: s.ID.String(), PlaceID: s.PlaceID.String(), PlaceName: d.placeByID[s.PlaceID].Name,
		ProductID: p.ID.String(), SKU: p.Sku, ProductName: p.Name,
		ArtistID: p.ArtistID.String(), ArtistName: p.ArtistName, Period: whDay(s.Period),
		Quantity: s.Quantity, Gross: s.Gross, Discount: s.Discount,
		StorePct: whPct(s.StorePct), EnmassePct: whPct(s.EnmassePct), SplitMode: s.SplitMode,
		StoreFee: s.StoreFee, EnmasseFee: s.EnmasseFee,
		Net: s.Gross - s.Discount - s.StoreFee - s.EnmasseFee,
	}
}

func (d *whData) consentView(r store.WarehouseConsentRequest) WarehouseConsent {
	v := WarehouseConsent{
		ID: r.ID.String(), PlaceID: r.PlaceID.String(), PlaceName: d.placeByID[r.PlaceID].Name,
		ArtistID: r.ArtistID.String(), ArtistName: d.artists[r.ArtistID].Name,
		Status: whRequestState(r, d.now), SentAt: whTimestamp(r.SentAt),
		CreatedAt: whTime(r.CreatedAt), Offers: []WarehouseOffer{},
	}
	if r.SentAt.Valid {
		deadline := whTime(r.SentAt.Time.Add(whConsentWindow))
		v.Deadline = &deadline
	}
	for _, o := range d.offers[r.ID] {
		p := d.productBy[o.ProductID]
		v.Offers = append(v.Offers, WarehouseOffer{
			ProductID: o.ProductID.String(), SKU: p.Sku, Name: p.Name, Quantity: o.Quantity,
			ListPrice: o.ListPrice, SellPrice: o.SellPrice, PriceMode: o.PriceMode,
			MarkupPct: whMarkupView(o.PriceMode, o.MarkupPct),
			StorePct:  whPct(o.StorePct), EnmassePct: whPct(o.EnmassePct), SplitMode: o.SplitMode,
		})
	}
	return v
}

func (d *whData) statementView(st store.WarehouseStatement) (WarehouseStatement, error) {
	v := WarehouseStatement{
		ID: st.ID.String(), ArtistID: st.ArtistID.String(), ArtistName: d.artists[st.ArtistID].Name,
		Quarter: whDay(st.Quarter), Total: st.Total, PublishedAt: whTime(st.PublishedAt),
		AcknowledgedAt: whTimestamp(st.AcknowledgedAt), PaidAt: whTimestamp(st.PaidAt),
		Reference: st.Reference, Lines: []WarehouseSale{},
	}
	if len(st.Lines) > 0 {
		if err := json.Unmarshal(st.Lines, &v.Lines); err != nil {
			return v, fmt.Errorf("decode warehouse statement: %w", err)
		}
	}
	if v.Lines == nil {
		v.Lines = []WarehouseSale{}
	}
	return v, nil
}

func (s *PortalService) ListWarehouseArtists(ctx context.Context, actor domain.PortalPrincipal, f WarehouseFilter) (WarehousePage[WarehouseArtist], error) {
	out := []WarehouseArtist{}
	if err := whStaff(actor, domain.PermWarehouseView, domain.PermConsignmentFinanceView); err != nil {
		return WarehousePage[WarehouseArtist]{}, err
	}
	if err := s.requireDB(); err != nil {
		return WarehousePage[WarehouseArtist]{}, err
	}
	rows, err := s.db.Queries.WHArtists(ctx, nil)
	if err != nil {
		return WarehousePage[WarehouseArtist]{}, whDBError(err)
	}
	for _, a := range rows {
		if whMatch(f.Q, a.Name) {
			out = append(out, WarehouseArtist{ID: a.ID.String(), Name: a.Name})
		}
	}
	return whPaginate(out, f.Page), nil
}

func (s *PortalService) ListWarehouseEvents(ctx context.Context, actor domain.PortalPrincipal, f WarehouseFilter) (WarehousePage[WarehouseEvent], error) {
	out := []WarehouseEvent{}
	if err := whStaff(actor, domain.PermWarehouseView); err != nil {
		return WarehousePage[WarehouseEvent]{}, err
	}
	if err := s.requireDB(); err != nil {
		return WarehousePage[WarehouseEvent]{}, err
	}
	rows, err := s.db.Queries.WHEvents(ctx, nil)
	if err != nil {
		return WarehousePage[WarehouseEvent]{}, whDBError(err)
	}
	for _, e := range rows {
		if whMatch(f.Q, e.Name) {
			out = append(out, WarehouseEvent{ID: e.ID.String(), Name: e.Name, StartsOn: whDayPtr(e.StartsOn), EndsOn: whDayPtr(e.EndsOn)})
		}
	}
	return whPaginate(out, f.Page), nil
}

func (s *PortalService) ListWarehouseProducts(ctx context.Context, actor domain.PortalPrincipal, f WarehouseFilter) (WarehousePage[WarehouseProduct], error) {
	out := []WarehouseProduct{}
	if f.Filter == "" {
		f.Filter = "stock"
	}
	if f.Filter != "stock" && f.Filter != "all" {
		return WarehousePage[WarehouseProduct]{}, errField("filter must be stock or all")
	}
	if err := whStaff(actor, domain.PermWarehouseView); err != nil {
		return WarehousePage[WarehouseProduct]{}, err
	}
	err := s.whRead(ctx, func(q *store.Queries) error { return s.whListWarehouseProducts(ctx, q, f, &out) })
	return whPaginate(out, f.Page), err
}

func (s *PortalService) whListWarehouseProducts(ctx context.Context, q *store.Queries, f WarehouseFilter, out *[]WarehouseProduct) error {
	d, err := whLoad(ctx, q, whScope{Artist: f.ArtistID})
	if err != nil {
		return err
	}
	if f.PlaceID != nil {
		if _, err := d.place(*f.PlaceID); err != nil {
			return err
		}
	}
	for _, p := range d.products {
		v := d.productView(p, f.PlaceID)
		if f.Filter == "stock" && v.WarehouseQuantity <= 0 {
			continue
		}
		if whMatch(f.Q, v.SKU, v.Name, v.ArtistName) {
			(*out) = append((*out), v)
		}
	}
	return nil
}

func (s *PortalService) ListWarehouseMoves(ctx context.Context, actor domain.PortalPrincipal, product uuid.UUID, f WarehouseFilter) (WarehousePage[WarehouseMove], error) {
	out := []WarehouseMove{}
	if err := whStaff(actor, domain.PermWarehouseView); err != nil {
		return WarehousePage[WarehouseMove]{}, err
	}
	err := s.whRead(ctx, func(q *store.Queries) error {
		d, err := whLoad(ctx, q, whScope{Product: &product})
		if err != nil {
			return err
		}
		if _, err := d.product(product); err != nil {
			return err
		}
		for _, m := range d.moves {
			v := d.moveView(m)
			if whMatch(f.Q, v.Kind, v.PlaceName, deref(v.DestinationName), v.Note, v.Day) {
				out = append(out, v)
			}
		}
		return nil
	})
	return whPaginate(out, f.Page), err
}

func (s *PortalService) ListWarehousePlaces(ctx context.Context, actor domain.PortalPrincipal, f WarehouseFilter) (WarehousePage[WarehousePlace], error) {
	out := []WarehousePlace{}
	if f.Kind != "" && f.Kind != whEvent && f.Kind != whStore {
		return WarehousePage[WarehousePlace]{}, errField("kind must be event or store")
	}
	if err := whStaff(actor, domain.PermWarehouseView); err != nil {
		return WarehousePage[WarehousePlace]{}, err
	}
	err := s.whRead(ctx, func(q *store.Queries) error { return s.whListWarehousePlaces(ctx, q, f, &out) })
	return whPaginate(out, f.Page), err
}

func (s *PortalService) whListWarehousePlaces(ctx context.Context, q *store.Queries, f WarehouseFilter, out *[]WarehousePlace) error {
	d, err := whLoad(ctx, q, whScope{})
	if err != nil {
		return err
	}
	for _, p := range d.places {
		if p.Deleted || p.Kind == "warehouse" || (f.Kind != "" && p.Kind != f.Kind) {
			continue
		}
		if whMatch(f.Q, p.Name, p.Kind) {
			(*out) = append((*out), d.placeView(p))
		}
	}
	return nil
}

func (s *PortalService) GetWarehousePlace(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID) (*WarehousePlaceDetail, error) {
	if err := whStaff(actor, domain.PermWarehouseView); err != nil {
		return nil, err
	}
	out := &WarehousePlaceDetail{
		Lines: []WarehouseLine{}, Sales: []WarehouseSale{},
		Requests: []WarehouseConsent{}, MissingReports: []WarehouseMissingReport{},
	}
	err := s.whRead(ctx, func(q *store.Queries) error { return s.whGetWarehousePlace(ctx, q, id, out) })
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *PortalService) whGetWarehousePlace(ctx context.Context, q *store.Queries, id uuid.UUID, out *WarehousePlaceDetail) error {
	d, err := whLoad(ctx, q, whScope{Place: &id})
	if err != nil {
		return err
	}
	p, err := d.place(id)
	if err != nil {
		return err
	}
	out.Place = d.placeView(p)
	for _, product := range d.products {
		if l, ok := d.activeLine(id, product.ID); ok {
			out.Lines = append(out.Lines, d.lineView(l))
		}
	}
	for _, sale := range d.sales {
		if sale.PlaceID == id {
			out.Sales = append(out.Sales, d.saleView(sale))
		}
	}
	out.Requests = d.visibleConsents(false)
	for _, m := range d.missing(nil) {
		if m.Place == id {
			out.MissingReports = append(out.MissingReports, WarehouseMissingReport{
				ProductID: m.Product.String(), SKU: d.productBy[m.Product].Sku, Period: whDay(m.Period),
			})
		}
	}
	return nil
}

func (d *whData) visibleConsents(artist bool) []WarehouseConsent {
	out := []WarehouseConsent{}
	for _, r := range d.requests {
		p := d.placeByID[r.PlaceID]
		state := whRequestState(r, d.now)
		if p.Deleted || state == whSuperseded {
			continue
		}
		if artist && state == whDeclined && !d.declineReversible(r) {
			continue
		}
		if artist && p.ClosedAt.Valid && whOpenState(state) {
			continue
		}
		out = append(out, d.consentView(r))
	}
	return out
}

type whMissing struct {
	Place   uuid.UUID
	Product uuid.UUID
	Period  time.Time
}

func (d *whData) hasSale(place, product uuid.UUID, period time.Time) bool {
	for _, s := range d.sales {
		if s.PlaceID == place && s.ProductID == product && whDay(s.Period) == whDay(period) {
			return true
		}
	}
	return false
}

func (d *whData) missing(artist *uuid.UUID) []whMissing {
	out := []whMissing{}
	for _, p := range d.places {
		if p.Deleted || p.Kind == "warehouse" {
			continue
		}
		for _, l := range d.lines {
			if l.PlaceID != p.ID || l.Deleted {
				continue
			}
			owner := d.productBy[l.ProductID].ArtistID
			if artist != nil && owner != *artist {
				continue
			}
			out = append(out, d.missingLine(p, l.ProductID)...)
		}
	}
	return out
}

func (d *whData) missingLine(p store.WHPlacesRow, product uuid.UUID) []whMissing {
	owner := d.productBy[product].ArtistID
	if p.Kind == whEvent {
		return d.missingEventLine(p, product)
	}
	if p.StartsOn == nil {
		return nil
	}
	out := []whMissing{}
	last := whMonth(d.today)
	if p.ClosedAt.Valid {
		closed := whMonth(whDateOf(p.ClosedAt.Time))
		if closed.Before(last) {
			last = closed
		}
	}
	for m := whMonth(*p.StartsOn); !m.After(last); m = m.AddDate(0, 1, 0) {
		if d.published(owner, m) || d.hasSale(p.ID, product, m) {
			continue
		}
		if d.heldDuring(p.ID, product, m) {
			out = append(out, whMissing{Place: p.ID, Product: product, Period: m})
		}
	}
	return out
}

func (d *whData) missingEventLine(p store.WHPlacesRow, product uuid.UUID) []whMissing {
	owner := d.productBy[product].ArtistID
	if p.ClosedAt.Valid || p.EndsOn == nil || p.EndsOn.After(d.today) {
		return nil
	}
	if d.sent[whKey{product, p.ID}] == 0 || d.published(owner, *p.EndsOn) || d.hasSale(p.ID, product, *p.EndsOn) {
		return nil
	}
	return []whMissing{{Place: p.ID, Product: product, Period: *p.EndsOn}}
}

func whSentDuring(m store.WarehouseMove, place, product uuid.UUID, month time.Time) bool {
	return m.ProductID == product && m.Kind == whTransfer && m.DestinationID != nil && *m.DestinationID == place &&
		!m.Day.Before(month) && m.Day.Before(month.AddDate(0, 1, 0))
}

func (d *whData) heldDuring(place, product uuid.UUID, month time.Time) bool {
	for _, m := range d.moves {
		if whSentDuring(m, place, product, month) {
			return true
		}
	}
	var before int64
	for _, l := range d.ledger {
		if l.ProductID == product && l.PlaceID == place && l.Day.Before(month) {
			before += l.Delta
		}
	}
	return before > 0
}
