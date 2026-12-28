package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func whArtist(p domain.PortalPrincipal) error {
	if p.ArtistID == uuid.Nil {
		return domain.ErrForbidden
	}
	return nil
}

func (s *PortalService) GetArtistConsignment(ctx context.Context, actor domain.PortalPrincipal) (*ArtistConsignment, error) {
	if err := whArtist(actor); err != nil {
		return nil, err
	}
	out := &ArtistConsignment{
		Products: []WarehouseProduct{}, Moves: []WarehouseMove{}, Sales: []WarehouseSale{},
		Requests: []WarehouseConsent{}, Statements: []WarehouseStatement{},
	}
	err := s.whRead(ctx, func(q *store.Queries) error {
		d, err := whLoad(ctx, q, whScope{Artist: &actor.ArtistID})
		if err != nil {
			return err
		}
		for _, p := range d.products {
			out.Products = append(out.Products, d.productView(p, nil))
		}
		for _, m := range d.moves {
			v := d.moveView(m)
			v.Note = ""
			out.Moves = append(out.Moves, v)
		}
		for _, sale := range d.sales {
			out.Sales = append(out.Sales, d.saleView(sale))
		}
		out.Requests = d.visibleConsents(true)
		for _, st := range d.statements {
			v, err := d.statementView(st)
			if err != nil {
				return err
			}
			out.Statements = append(out.Statements, v)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

type WarehouseDecisionInput struct {
	Decision string `json:"decision"`
}

func (d *whData) declineReversible(r store.WarehouseConsentRequest) bool {
	p, err := d.openPlace(r.PlaceID)
	if err != nil {
		return false
	}
	since := r.CreatedAt
	if r.DecidedAt.Valid {
		since = r.DecidedAt.Time
	}
	active := 0
	for _, o := range d.offers[r.ID] {
		l, ok := d.activeLine(r.PlaceID, o.ProductID)
		if !ok {
			continue
		}
		active++
		if !whOfferMatches(o, l, p) || d.agreedAfter(r.PlaceID, o.ProductID, since) {
			return false
		}
	}
	return active > 0
}

func (d *whData) agreedAfter(place, product uuid.UUID, since time.Time) bool {
	for _, a := range d.agreements(place, product) {
		if a.Effective.After(since) {
			return true
		}
	}
	return false
}

func (d *whData) offerCurrent(r store.WarehouseConsentRequest) bool {
	p, err := d.openPlace(r.PlaceID)
	if err != nil {
		return false
	}
	offers := d.offers[r.ID]
	if len(offers) == 0 {
		return false
	}
	for _, o := range offers {
		l, ok := d.activeLine(r.PlaceID, o.ProductID)
		if !ok || !whOfferMatches(o, l, p) {
			return false
		}
	}
	return true
}

func (s *PortalService) DecideWarehouseConsent(ctx context.Context, meta WarehouseMeta, id uuid.UUID, in WarehouseDecisionInput) error {
	if err := whArtist(meta.Actor); err != nil {
		return err
	}
	if in.Decision != whApproved && in.Decision != whDeclined {
		return errField("decision must be approved or declined")
	}
	return s.whRun(ctx, &whTx{meta: meta, reason: artistSelfReason}, func(w *whTx) error {
		rows, err := w.q.WHRequests(ctx, store.WHRequestsParams{ArtistID: &meta.Actor.ArtistID, RequestID: &id})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return domain.ErrNotFound
		}
		r := rows[0]
		d, err := w.load(ctx, whScope{Artist: &meta.Actor.ArtistID, Place: &r.PlaceID})
		if err != nil {
			return err
		}
		if err := d.checkDecision(r, in.Decision); err != nil {
			return err
		}
		if err := whDecide(ctx, w.q, id, in.Decision); err != nil {
			return err
		}
		return whLog(ctx, w, "update", "warehouse_consent_requests", id, in)
	})
}

func (d *whData) checkDecision(r store.WarehouseConsentRequest, decision string) error {
	if _, err := d.openPlace(r.PlaceID); err != nil {
		return err
	}
	state := whRequestState(r, d.now)
	if state == whDeclined && decision == whApproved && d.declineReversible(r) {
		return nil
	}
	if whOpenState(state) && d.offerCurrent(r) {
		return nil
	}
	return whConflict("this consent request is no longer open")
}

func (s *PortalService) AcknowledgeWarehouseStatement(ctx context.Context, meta WarehouseMeta, id uuid.UUID) error {
	if err := whArtist(meta.Actor); err != nil {
		return err
	}
	return s.whRun(ctx, &whTx{meta: meta, reason: artistSelfReason}, func(w *whTx) error {
		rows, err := w.q.WHStatements(ctx, store.WHStatementsParams{ArtistID: &meta.Actor.ArtistID, StatementID: &id})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return domain.ErrNotFound
		}
		st := rows[0]
		if st.AcknowledgedAt.Valid {
			return whConflict("this statement has already been acknowledged")
		}
		if err := w.q.WHAcknowledgeStatement(ctx, store.WHAcknowledgeStatementParams{ID: id, AcknowledgedBy: &meta.Actor.UserID}); err != nil {
			return err
		}
		return whLog(ctx, w, "acknowledge", "warehouse_statements", id, whStatementLog{
			ArtistID: st.ArtistID.String(), Quarter: whDay(st.Quarter), Total: st.Total,
		})
	})
}
