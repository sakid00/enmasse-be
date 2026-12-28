package service

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/mail"
	"github.com/sakid00/enmasse-be/internal/store"
)

func whRequestState(r store.WarehouseConsentRequest, now time.Time) string {
	if r.Decision != nil {
		return *r.Decision
	}
	if !r.SentAt.Valid {
		return whUnsent
	}
	if !now.Before(r.SentAt.Time.Add(whConsentWindow)) {
		return whAutoApproved
	}
	return whPending
}

func whAccepted(state string) bool {
	return state == whApproved || state == whAutoApproved
}

func whOpenState(state string) bool {
	return state == whUnsent || state == whPending
}

func whEffective(r store.WarehouseConsentRequest, now time.Time) time.Time {
	switch whRequestState(r, now) {
	case whApproved:
		if r.DecidedAt.Valid {
			return r.DecidedAt.Time
		}
	case whAutoApproved:
		return r.SentAt.Time.Add(whConsentWindow)
	}
	return r.CreatedAt
}

type whAgreement struct {
	Offer     store.WHOffersRow
	Request   store.WarehouseConsentRequest
	State     string
	Effective time.Time
}

func whPlaceRates(p store.WHPlacesRow) whRates {
	return whRates{Store: p.StorePct, Enmasse: p.EnmassePct, Mode: p.SplitMode}
}

func whOfferRates(o store.WHOffersRow) whRates {
	return whRates{Store: o.StorePct, Enmasse: o.EnmassePct, Mode: o.SplitMode}
}

// Switching between gross-up and markup at the same price does not change the
// money, as in the reference ledger.
func whOfferMatches(o store.WHOffersRow, l store.WHLinesRow, p store.WHPlacesRow) bool {
	return (o.PriceMode == whList) == (l.PriceMode == whList) &&
		o.SellPrice == l.SellPrice &&
		whOfferRates(o) == whPlaceRates(p)
}

func (d *whData) agreements(place, product uuid.UUID) []whAgreement {
	out := []whAgreement{}
	for _, r := range d.requests {
		if r.PlaceID != place {
			continue
		}
		state := whRequestState(r, d.now)
		if !whAccepted(state) {
			continue
		}
		for _, o := range d.offers[r.ID] {
			if o.ProductID == product {
				out = append(out, whAgreement{Offer: o, Request: r, State: state, Effective: whEffective(r, d.now)})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Effective.After(out[j].Effective)
	})
	return out
}

func (d *whData) latestAgreement(place, product uuid.UUID) (whAgreement, bool) {
	a := d.agreements(place, product)
	if len(a) == 0 {
		return whAgreement{}, false
	}
	return a[0], true
}

func (d *whData) agreed(l store.WHLinesRow) (whAgreement, bool) {
	a, ok := d.latestAgreement(l.PlaceID, l.ProductID)
	if !ok {
		return a, false
	}
	return a, whOfferMatches(a.Offer, l, d.placeByID[l.PlaceID])
}

func whOfferDeclines(o store.WHOffersRow, l store.WHLinesRow, p store.WHPlacesRow) bool {
	a, b := whOfferRates(o), whPlaceRates(p)
	return o.ProductID == l.ProductID && o.SellPrice == l.SellPrice &&
		a.Store == b.Store && whEquivalent(a) == whEquivalent(b)
}

func (d *whData) declined(l store.WHLinesRow) bool {
	p := d.placeByID[l.PlaceID]
	for _, r := range d.requests {
		if r.PlaceID != l.PlaceID || whRequestState(r, d.now) != whDeclined {
			continue
		}
		for _, o := range d.offers[r.ID] {
			if whOfferDeclines(o, l, p) {
				return true
			}
		}
	}
	return false
}

func (d *whData) consentStatus(l store.WHLinesRow) string {
	if a, ok := d.agreed(l); ok {
		return a.State
	}
	if d.declined(l) {
		return whDeclined
	}
	p := d.placeByID[l.PlaceID]
	for _, r := range d.requests {
		state := whRequestState(r, d.now)
		if r.PlaceID != l.PlaceID || !whOpenState(state) {
			continue
		}
		for _, o := range d.offers[r.ID] {
			if o.ProductID == l.ProductID && whOfferMatches(o, l, p) {
				return state
			}
		}
	}
	return "none"
}

func (d *whData) neededConsent(place, artist uuid.UUID) []store.WHLinesRow {
	out := []store.WHLinesRow{}
	for _, l := range d.lines {
		if l.PlaceID != place || l.Deleted || d.productBy[l.ProductID].ArtistID != artist {
			continue
		}
		if _, ok := d.agreed(l); ok {
			continue
		}
		if d.declined(l) {
			continue
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ProductID.String() < out[j].ProductID.String()
	})
	return out
}

func whSameOffers(offers []store.WHOffersRow, lines []store.WHLinesRow, p store.WHPlacesRow) bool {
	if len(offers) != len(lines) {
		return false
	}
	byProduct := map[uuid.UUID]store.WHOffersRow{}
	for _, o := range offers {
		byProduct[o.ProductID] = o
	}
	for _, l := range lines {
		o, ok := byProduct[l.ProductID]
		if !ok || !whOfferMatches(o, l, p) {
			return false
		}
	}
	return true
}

func whDecide(ctx context.Context, q *store.Queries, id uuid.UUID, decision string) error {
	return q.WHDecideRequest(ctx, store.WHDecideRequestParams{ID: id, Decision: &decision})
}

// syncConsent reconciles open requests with the current plan. It returns the
// request that still needs an email and whether that request is new.
func (w *whTx) syncConsent(ctx context.Context, place, artist uuid.UUID) (uuid.UUID, bool, error) {
	d, err := whLoad(ctx, w.q, whScope{Artist: &artist, Place: &place})
	if err != nil {
		return uuid.Nil, false, err
	}
	p := d.placeByID[place]
	needed := d.neededConsent(place, artist)
	existing, err := w.keepOrSupersede(ctx, d, p, artist, needed)
	if err != nil {
		return uuid.Nil, false, err
	}
	if existing != nil {
		if whRequestState(*existing, d.now) == whUnsent {
			return existing.ID, false, nil
		}
		return uuid.Nil, false, nil
	}
	if len(needed) == 0 {
		return uuid.Nil, false, nil
	}
	id, err := w.q.WHCreateRequest(ctx, store.WHCreateRequestParams{PlaceID: place, ArtistID: artist})
	if err != nil {
		return uuid.Nil, false, err
	}
	for _, l := range needed {
		if err := w.q.WHCreateOffer(ctx, store.WHCreateOfferParams{
			RequestID: id, ProductID: l.ProductID, Quantity: l.Quantity,
			ListPrice: l.ListPrice, SellPrice: l.SellPrice, PriceMode: l.PriceMode,
			MarkupPct: whMarkupParam(l.PriceMode, l.MarkupPct),
			StorePct:  p.StorePct, EnmassePct: p.EnmassePct, SplitMode: p.SplitMode,
		}); err != nil {
			return uuid.Nil, false, err
		}
	}
	return id, true, nil
}

func (w *whTx) keepOrSupersede(ctx context.Context, d *whData, p store.WHPlacesRow, artist uuid.UUID, needed []store.WHLinesRow) (*store.WarehouseConsentRequest, error) {
	var kept *store.WarehouseConsentRequest
	for i := range d.requests {
		r := d.requests[i]
		if r.PlaceID != p.ID || r.ArtistID != artist || !whOpenState(whRequestState(r, d.now)) {
			continue
		}
		if kept == nil && whSameOffers(d.offers[r.ID], needed, p) {
			kept = &r
			continue
		}
		if err := whDecide(ctx, w.q, r.ID, whSuperseded); err != nil {
			return nil, err
		}
	}
	return kept, nil
}

func whMarkupParam(mode string, v int32) *int32 {
	if mode != whMarkup {
		return nil
	}
	return &v
}

func (w *whTx) autoConsent(ctx context.Context, place, artist uuid.UUID) error {
	id, created, err := w.syncConsent(ctx, place, artist)
	if err != nil {
		return err
	}
	if created {
		w.mails = append(w.mails, id)
	}
	return nil
}

type WarehouseConsentInput struct {
	ArtistID *string `json:"artistId"`
	Reason   string  `json:"reason"`
}

func (s *PortalService) RetryWarehouseConsent(ctx context.Context, meta WarehouseMeta, placeID uuid.UUID, in WarehouseConsentInput) error {
	artist, err := whOptionalID(in.ArtistID, "artistId")
	if err != nil {
		return err
	}
	return s.whWrite(ctx, meta, domain.PermWarehouseUpdate, in.Reason, func(w *whTx) error { return s.whRetryWarehouseConsent(ctx, w, placeID, in, artist) })
}

func (s *PortalService) whRetryWarehouseConsent(ctx context.Context, w *whTx, placeID uuid.UUID, in WarehouseConsentInput, artist *uuid.UUID) error {
	d, err := w.load(ctx, whScope{Place: &placeID})
	if err != nil {
		return err
	}
	if _, err := d.openPlace(placeID); err != nil {
		return err
	}
	artists := d.placeArtists(placeID)
	if artist != nil {
		if _, ok := d.artists[*artist]; !ok {
			return domain.ErrNotFound
		}
		artists = []uuid.UUID{*artist}
	}
	for _, a := range artists {
		id, _, err := w.syncConsent(ctx, placeID, a)
		if err != nil {
			return err
		}
		if id != uuid.Nil {
			w.mails = append(w.mails, id)
		}
	}
	return whLog(ctx, w, "update", "warehouse_places", placeID, in)
}

func (d *whData) placeArtists(place uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	out := []uuid.UUID{}
	for _, l := range d.lines {
		if l.PlaceID != place {
			continue
		}
		a := d.productBy[l.ProductID].ArtistID
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

type whDelivery struct {
	to      string
	message mail.ConsentEmail
	token   uuid.UUID
	ready   bool
}

func (s *PortalService) whDeliver(ctx context.Context, ids []uuid.UUID) {
	if len(ids) == 0 {
		return
	}
	// The transaction has committed. Finish delivery even if the client disconnected.
	base := context.WithoutCancel(ctx)
	for _, id := range ids {
		sendCtx, cancel := context.WithTimeout(base, 20*time.Second)
		err := s.whDeliverOne(sendCtx, id)
		cancel()
		if err != nil {
			slog.Warn("warehouse consent email not delivered", "request", id.String(), "err", err)
		}
	}
}

func (s *PortalService) whDeliverOne(ctx context.Context, id uuid.UUID) error {
	var delivery whDelivery
	err := s.whRun(ctx, &whTx{}, func(w *whTx) error {
		var err error
		delivery, err = s.whReserve(ctx, w.q, id)
		return err
	})
	if err != nil || !delivery.ready {
		return err
	}
	sendErr := domain.ErrUnavailable
	var result error = sendErr
	if s.mail != nil {
		result = s.mail.SendConsignmentConsent(ctx, delivery.to, delivery.message)
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err = s.whRun(finishCtx, &whTx{}, func(w *whTx) error {
		return w.q.WHFinishDelivery(finishCtx, store.WHFinishDeliveryParams{
			ID: id, Token: delivery.token, Success: result == nil,
		})
	})
	if err != nil {
		return err
	}
	if result != nil {
		// Provider errors may contain recipient details; keep the log minimal.
		return fmt.Errorf("email delivery failed")
	}
	return nil
}

func (s *PortalService) whConsentURL() string {
	if s.cfg == nil {
		return ""
	}
	base := strings.TrimRight(strings.TrimSpace(s.cfg.PublicAppURL), "/")
	if base == "" {
		return ""
	}
	return base + "/artist/consignment"
}

func whNeedsDelivery(r store.WarehouseConsentRequest) bool {
	if whRequestState(r, time.Now()) != whUnsent {
		return false
	}
	return !r.ReservedAt.Valid || time.Since(r.ReservedAt.Time) >= 5*time.Minute
}

func (s *PortalService) whReserve(ctx context.Context, q *store.Queries, id uuid.UUID) (whDelivery, error) {
	rows, err := q.WHRequests(ctx, store.WHRequestsParams{RequestID: &id})
	if err != nil {
		return whDelivery{}, err
	}
	if len(rows) == 0 {
		return whDelivery{}, domain.ErrNotFound
	}
	r := rows[0]
	if !whNeedsDelivery(r) {
		return whDelivery{}, nil
	}
	d, err := whLoad(ctx, q, whScope{Artist: &r.ArtistID, Place: &r.PlaceID})
	if err != nil {
		return whDelivery{}, err
	}
	p, err := d.openPlace(r.PlaceID)
	if err != nil {
		return whDelivery{}, err
	}
	a := d.artists[r.ArtistID]
	link := s.whConsentURL()
	if strings.TrimSpace(a.Email) == "" || link == "" {
		return whDelivery{}, fmt.Errorf("consent email recipient or public app URL is missing")
	}
	token := uuid.New()
	if err := q.WHReserveDelivery(ctx, store.WHReserveDeliveryParams{ID: id, DeliveryToken: &token}); err != nil {
		return whDelivery{}, err
	}
	view := d.consentView(r)
	return whDelivery{
		to: a.Email, token: token, ready: true,
		message: mail.ConsentEmail{ArtistName: a.Name, PlaceName: p.Name, URL: link, Details: whEmailDetails(view)},
	}, nil
}

func whEmailDetails(c WarehouseConsent) string {
	var b strings.Builder
	for _, o := range c.Offers {
		fmt.Fprintf(&b, "- %d x %s (%s): list price Rp%d, selling price Rp%d\n", o.Quantity, o.Name, o.SKU, o.ListPrice, o.SellPrice)
		if o.SplitMode == whThreeWay {
			fmt.Fprintf(&b, "  Venue: %g%% of the discounted sale. EnMasse: %g%% of the discounted sale.\n", o.StorePct, o.EnmassePct)
		} else {
			fmt.Fprintf(&b, "  Venue: %g%% of the discounted sale. EnMasse: %g%% of the remainder.\n", o.StorePct, o.EnmassePct)
		}
	}
	return b.String()
}
