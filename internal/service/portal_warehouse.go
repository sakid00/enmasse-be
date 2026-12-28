package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type WarehouseMeta struct {
	Actor     domain.PortalPrincipal
	RequestID string
	IP        string
}

type whKey struct {
	Product uuid.UUID
	Place   uuid.UUID
}

type whScope struct {
	Artist  *uuid.UUID
	Product *uuid.UUID
	Place   *uuid.UUID
}

type whData struct {
	now        time.Time
	today      time.Time
	places     []store.WHPlacesRow
	placeByID  map[uuid.UUID]store.WHPlacesRow
	products   []store.WHProductsRow
	productBy  map[uuid.UUID]store.WHProductsRow
	artists    map[uuid.UUID]store.WHArtistsRow
	moves      []store.WarehouseMove
	lines      []store.WHLinesRow
	sales      []store.WHSalesRow
	ledger     []store.WHLedgerRow
	requests   []store.WarehouseConsentRequest
	offers     map[uuid.UUID][]store.WHOffersRow
	statements []store.WarehouseStatement
	balance    map[whKey]int64
	sent       map[whKey]int64
}

func whTimestamp(t pgtype.Timestamptz) *string {
	if !t.Valid {
		return nil
	}
	s := whTime(t.Time)
	return &s
}

func whDBError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := domain.IsAppError(err); ok {
		return err
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return whConflict("a record with the same unique value already exists")
		case "23503":
			return whConflict("a referenced record does not exist")
		case "23514":
			return errField("the submitted values violate a warehouse constraint")
		case "40001", "40P01":
			return whConflict("another warehouse change conflicted with this one; retry")
		}
	}
	return fmt.Errorf("warehouse: %w", err)
}

func whStaff(p domain.PortalPrincipal, perms ...string) error {
	if p.ArtistID != uuid.Nil || p.CuratorID != uuid.Nil {
		return domain.ErrForbidden
	}
	for _, perm := range perms {
		if p.Allows(perm) {
			return nil
		}
	}
	return domain.ErrForbidden
}

func (s *PortalService) whRead(ctx context.Context, fn func(*store.Queries) error) error {
	if err := s.requireDB(); err != nil {
		return err
	}
	tx, err := s.db.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("warehouse read: begin: %w", err)
	}
	defer rollback(ctx, tx)
	if err := fn(s.db.Queries.WithTx(tx)); err != nil {
		return whDBError(err)
	}
	return whDBError(commit(ctx, tx, "warehouse read"))
}

type whTx struct {
	q      *store.Queries
	meta   WarehouseMeta
	reason string
	mails  []uuid.UUID
}

func (s *PortalService) whWrite(ctx context.Context, meta WarehouseMeta, perm, reason string, fn func(*whTx) error) error {
	if err := whStaff(meta.Actor, perm); err != nil {
		return err
	}
	if err := s.requireReady(reason); err != nil {
		return err
	}
	return s.whRun(ctx, &whTx{meta: meta, reason: reason}, fn)
}

func (s *PortalService) whRun(ctx context.Context, w *whTx, fn func(*whTx) error) error {
	tx, q, err := s.begin(ctx, "warehouse write")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	w.q = q
	// Serialize warehouse writes so stock, consent, and published statements
	// cannot change underneath one another.
	if err := q.WHLock(ctx); err != nil {
		return whDBError(err)
	}
	if err := fn(w); err != nil {
		return whDBError(err)
	}
	if err := commit(ctx, tx, "warehouse write"); err != nil {
		return whDBError(err)
	}
	s.whDeliver(ctx, w.mails)
	return nil
}

func whLog[T any](ctx context.Context, w *whTx, action, object string, id uuid.UUID, after T) error {
	return mutationLog(ctx, w.q, w.meta.Actor.UserID, action, object, id, w.reason, w.meta.RequestID, w.meta.IP, nil, after)
}

// whLock locks affected places before affected products, each in ID order.
func (w *whTx) lock(ctx context.Context, places, products []uuid.UUID) error {
	places = append([]uuid.UUID{whMainID}, places...)
	if _, err := w.q.WHLockPlaces(ctx, places); err != nil {
		return err
	}
	if len(products) == 0 {
		return nil
	}
	_, err := w.q.WHLockProducts(ctx, products)
	return err
}

func (w *whTx) load(ctx context.Context, scope whScope) (*whData, error) {
	products, err := w.q.WHProducts(ctx, store.WHProductsParams{
		ArtistID: scope.Artist, ProductID: scope.Product, PlaceID: scope.Place,
	})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(products))
	for _, p := range products {
		ids = append(ids, p.ID)
	}
	places := []uuid.UUID{}
	if scope.Place != nil {
		places = append(places, *scope.Place)
	}
	lines, err := w.q.WHLines(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, l := range lines {
		places = append(places, l.PlaceID)
	}
	if err := w.lock(ctx, places, ids); err != nil {
		return nil, err
	}
	return whLoad(ctx, w.q, scope)
}

func whLoad(ctx context.Context, q *store.Queries, scope whScope) (*whData, error) {
	d := &whData{
		now:       time.Now(),
		today:     whToday(),
		placeByID: map[uuid.UUID]store.WHPlacesRow{},
		productBy: map[uuid.UUID]store.WHProductsRow{},
		artists:   map[uuid.UUID]store.WHArtistsRow{},
		offers:    map[uuid.UUID][]store.WHOffersRow{},
		balance:   map[whKey]int64{},
		sent:      map[whKey]int64{},
	}
	var err error
	if d.places, err = q.WHPlaces(ctx); err != nil {
		return nil, err
	}
	for _, p := range d.places {
		d.placeByID[p.ID] = p
	}
	if d.products, err = q.WHProducts(ctx, store.WHProductsParams{
		ArtistID: scope.Artist, ProductID: scope.Product, PlaceID: scope.Place,
	}); err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(d.products))
	for _, p := range d.products {
		ids = append(ids, p.ID)
		d.productBy[p.ID] = p
	}
	artists, err := q.WHArtists(ctx, scope.Artist)
	if err != nil {
		return nil, err
	}
	for _, a := range artists {
		d.artists[a.ID] = a
	}
	if err := d.loadStock(ctx, q, ids); err != nil {
		return nil, err
	}
	if err := d.loadConsent(ctx, q, scope); err != nil {
		return nil, err
	}
	d.statements, err = q.WHStatements(ctx, store.WHStatementsParams{ArtistID: scope.Artist})
	return d, err
}

func (d *whData) loadStock(ctx context.Context, q *store.Queries, ids []uuid.UUID) error {
	var err error
	if d.moves, err = q.WHMoves(ctx, ids); err != nil {
		return err
	}
	if d.lines, err = q.WHLines(ctx, ids); err != nil {
		return err
	}
	if d.sales, err = q.WHSales(ctx, ids); err != nil {
		return err
	}
	if d.ledger, err = q.WHLedger(ctx, ids); err != nil {
		return err
	}
	for _, l := range d.ledger {
		d.balance[whKey{l.ProductID, l.PlaceID}] += l.Delta
	}
	for _, m := range d.moves {
		if m.Kind == whTransfer && m.DestinationID != nil {
			d.sent[whKey{m.ProductID, *m.DestinationID}] += int64(m.Quantity)
		}
	}
	return nil
}

func (d *whData) loadConsent(ctx context.Context, q *store.Queries, scope whScope) error {
	var err error
	d.requests, err = q.WHRequests(ctx, store.WHRequestsParams{ArtistID: scope.Artist, PlaceID: scope.Place})
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, 0, len(d.requests))
	for _, r := range d.requests {
		ids = append(ids, r.ID)
	}
	offers, err := q.WHOffers(ctx, ids)
	if err != nil {
		return err
	}
	for _, o := range offers {
		d.offers[o.RequestID] = append(d.offers[o.RequestID], o)
	}
	return nil
}

func (d *whData) product(id uuid.UUID) (store.WHProductsRow, error) {
	p, ok := d.productBy[id]
	if !ok {
		return p, domain.ErrNotFound
	}
	return p, nil
}

func (d *whData) place(id uuid.UUID) (store.WHPlacesRow, error) {
	p, ok := d.placeByID[id]
	if !ok || p.Deleted || p.Kind == "warehouse" {
		return p, domain.ErrNotFound
	}
	return p, nil
}

func (d *whData) openPlace(id uuid.UUID) (store.WHPlacesRow, error) {
	p, err := d.place(id)
	if err != nil {
		return p, err
	}
	if p.ClosedAt.Valid {
		return p, whConflict(p.Name + " is closed")
	}
	return p, nil
}

func (d *whData) line(place, product uuid.UUID) (store.WHLinesRow, bool) {
	for _, l := range d.lines {
		if l.PlaceID == place && l.ProductID == product {
			return l, true
		}
	}
	return store.WHLinesRow{}, false
}

func (d *whData) activeLine(place, product uuid.UUID) (store.WHLinesRow, bool) {
	l, ok := d.line(place, product)
	return l, ok && !l.Deleted
}

func (d *whData) available(product uuid.UUID, except *uuid.UUID) int64 {
	free := d.balance[whKey{product, whMainID}]
	for _, l := range d.lines {
		if l.ProductID != product || l.Deleted {
			continue
		}
		if except != nil && l.PlaceID == *except {
			continue
		}
		p := d.placeByID[l.PlaceID]
		if p.Deleted || p.ClosedAt.Valid {
			continue
		}
		free -= max(int64(l.Quantity)-d.sent[whKey{product, l.PlaceID}], 0)
	}
	return free
}

func (d *whData) published(artist uuid.UUID, day time.Time) bool {
	q := whDay(whQuarter(day))
	for _, st := range d.statements {
		if st.ArtistID == artist && whDay(st.Quarter) == q {
			return true
		}
	}
	return false
}

func (d *whData) unlocked(artist uuid.UUID, day time.Time) error {
	if d.published(artist, day) {
		return whConflict("a statement for the quarter starting " + whDay(whQuarter(day)) + " has already been published")
	}
	return nil
}

func whCheckLedger(ctx context.Context, q *store.Queries, products []uuid.UUID) error {
	rows, err := q.WHLedger(ctx, products)
	if err != nil {
		return err
	}
	var current whKey
	var balance int64
	for i, r := range rows {
		k := whKey{r.ProductID, r.PlaceID}
		if i == 0 || k != current {
			current = k
			balance = 0
		}
		balance += r.Delta
		if balance < 0 {
			return whConflict("insufficient stock on " + whDay(r.Day))
		}
	}
	return nil
}

type WarehouseFilter struct {
	Page     Page
	Q        string
	Filter   string
	ArtistID *uuid.UUID
	PlaceID  *uuid.UUID
	Kind     string
	Quarter  string
}

func whMatch(q string, values ...string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return true
	}
	for _, v := range values {
		if strings.Contains(strings.ToLower(v), q) {
			return true
		}
	}
	return false
}

type WarehousePage[T any] struct {
	Items []T
	Total int64
}

func whPaginate[T any](items []T, page Page) WarehousePage[T] {
	if page.Limit <= 0 {
		page.Limit = 100
	}
	out, total := slicePage(items, &page)
	if out == nil {
		out = []T{}
	}
	return WarehousePage[T]{Items: out, Total: total}
}
