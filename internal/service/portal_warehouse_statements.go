package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func (s *PortalService) whBanking(ctx context.Context, q *store.Queries, artist uuid.UUID) (*WarehouseBanking, error) {
	row, err := q.GetLiveArtistPayout(ctx, artist)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load artist banking: %w", err)
	}
	b, err := s.decryptBanking(row)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	return &WarehouseBanking{
		BankName: b.BankName, Currency: b.Currency, AccountHolder: b.AccountHolder,
		AccountNumber: b.AccountNumber, BankAddress: b.BankAddress,
		SwiftCode: b.SwiftCode, IBAN: b.IBAN,
	}, nil
}

func (d *whData) statementFor(artist uuid.UUID, quarter time.Time) (store.WarehouseStatement, bool) {
	for _, st := range d.statements {
		if st.ArtistID == artist && whDay(st.Quarter) == whDay(quarter) {
			return st, true
		}
	}
	return store.WarehouseStatement{}, false
}

func (d *whData) preview(artist uuid.UUID, quarter time.Time) (WarehousePreview, error) {
	a, ok := d.artists[artist]
	if !ok {
		return WarehousePreview{}, domain.ErrNotFound
	}
	out := WarehousePreview{
		ArtistID: artist.String(), ArtistName: a.Name, Quarter: whDay(quarter),
		Lines: []WarehouseSale{}, MissingReports: []string{},
	}
	if st, ok := d.statementFor(artist, quarter); ok {
		v, err := d.statementView(st)
		out.Lines = v.Lines
		out.Total = v.Total
		out.Published = true
		return out, err
	}
	end := quarter.AddDate(0, 3, 0)
	for _, sale := range d.sales {
		if d.productBy[sale.ProductID].ArtistID != artist || sale.Period.Before(quarter) || !sale.Period.Before(end) {
			continue
		}
		v := d.saleView(sale)
		out.Lines = append(out.Lines, v)
		out.Total += v.Net
	}
	for _, m := range d.missing(&artist) {
		if whQuarter(m.Period).Equal(quarter) {
			p := d.placeByID[m.Place]
			sku := d.productBy[m.Product].Sku
			if p.Kind == whEvent {
				out.MissingReports = append(out.MissingReports, fmt.Sprintf("%s: %s (event not closed)", p.Name, sku))
			} else {
				out.MissingReports = append(out.MissingReports, fmt.Sprintf("%s: %s (%s)", p.Name, sku, whDay(m.Period)))
			}
		}
	}
	return out, nil
}

func (s *PortalService) PreviewWarehouseStatement(ctx context.Context, actor domain.PortalPrincipal, artistRaw, quarterRaw string) (*WarehousePreview, error) {
	if err := whStaff(actor, domain.PermConsignmentFinanceView); err != nil {
		return nil, err
	}
	artist, err := whParseID(artistRaw, "artistId")
	if err != nil {
		return nil, err
	}
	quarter, err := whParseQuarter(quarterRaw)
	if err != nil {
		return nil, err
	}
	var out WarehousePreview
	err = s.whRead(ctx, func(q *store.Queries) error {
		d, err := whLoad(ctx, q, whScope{Artist: &artist})
		if err != nil {
			return err
		}
		if out, err = d.preview(artist, quarter); err != nil {
			return err
		}
		out.Banking, err = s.whBanking(ctx, q, artist)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

type WarehousePublishInput struct {
	ArtistID      string `json:"artistId"`
	Quarter       string `json:"quarter"`
	ExpectedTotal *int64 `json:"expectedTotal"`
	Reason        string `json:"reason"`
}

func (s *PortalService) PublishWarehouseStatement(ctx context.Context, meta WarehouseMeta, in WarehousePublishInput) (*WarehouseStatement, error) {
	var out WarehouseStatement
	err := s.whWrite(ctx, meta, domain.PermConsignmentFinanceUpdate, in.Reason, func(w *whTx) error { return s.whPublishWarehouseStatement(ctx, w, meta, in, &out) })
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *PortalService) whPublishWarehouseStatement(ctx context.Context, w *whTx, meta WarehouseMeta, in WarehousePublishInput, out *WarehouseStatement) error {
	artist, quarter, err := in.parse()
	if err != nil {
		return err
	}
	d, err := w.load(ctx, whScope{Artist: &artist})
	if err != nil {
		return err
	}
	p, err := d.preview(artist, quarter)
	if err != nil {
		return err
	}
	if err := whCanPublish(d, p, quarter, *in.ExpectedTotal); err != nil {
		return err
	}
	lines, err := json.Marshal(p.Lines)
	if err != nil {
		return err
	}
	id, err := w.q.WHCreateStatement(ctx, store.WHCreateStatementParams{
		ArtistID: artist, Quarter: quarter, Total: p.Total, Lines: lines, PublishedBy: meta.Actor.UserID,
	})
	if err != nil {
		return err
	}
	(*out), err = whGetStatement(ctx, w.q, id)
	if err != nil {
		return err
	}
	return whLog(ctx, w, "publish", "warehouse_statements", id, whStatementLog{
		ArtistID: (*out).ArtistID, Quarter: (*out).Quarter, Total: (*out).Total,
	})
}

func (in WarehousePublishInput) parse() (uuid.UUID, time.Time, error) {
	artist, err := whParseID(in.ArtistID, "artistId")
	if err != nil {
		return uuid.Nil, time.Time{}, err
	}
	quarter, err := whParseQuarter(in.Quarter)
	if err != nil {
		return uuid.Nil, time.Time{}, err
	}
	if in.ExpectedTotal == nil || *in.ExpectedTotal < 0 {
		return uuid.Nil, time.Time{}, errField("expectedTotal is required and must be non-negative")
	}
	return artist, quarter, nil
}

type whStatementLog struct {
	ArtistID  string `json:"artistId"`
	Quarter   string `json:"quarter"`
	Total     int64  `json:"total"`
	Reference string `json:"reference,omitempty"`
}

func whCanPublish(d *whData, p WarehousePreview, quarter time.Time, expected int64) error {
	if p.Published {
		return whConflict("a statement for this quarter has already been published")
	}
	if d.today.Before(quarter.AddDate(0, 3, -1)) {
		return whConflict("publication opens on the final day of the quarter")
	}
	if len(p.Lines) == 0 {
		return whConflict("this quarter has no reports")
	}
	if len(p.MissingReports) > 0 {
		return whConflict("reports are still missing for this quarter")
	}
	if p.Total != expected {
		return whConflict("the statement total has changed; refresh and review it again")
	}
	return nil
}

func whGetStatement(ctx context.Context, q *store.Queries, id uuid.UUID) (WarehouseStatement, error) {
	rows, err := q.WHStatements(ctx, store.WHStatementsParams{StatementID: &id})
	if err != nil {
		return WarehouseStatement{}, err
	}
	if len(rows) == 0 {
		return WarehouseStatement{}, domain.ErrNotFound
	}
	artists, err := q.WHArtists(ctx, &rows[0].ArtistID)
	if err != nil {
		return WarehouseStatement{}, err
	}
	d := &whData{artists: map[uuid.UUID]store.WHArtistsRow{}}
	for _, a := range artists {
		d.artists[a.ID] = a
	}
	return d.statementView(rows[0])
}

func (s *PortalService) ListWarehouseStatements(ctx context.Context, actor domain.PortalPrincipal, f WarehouseFilter) (WarehousePage[WarehouseStatement], error) {
	out := []WarehouseStatement{}
	if err := whStaff(actor, domain.PermConsignmentFinanceView); err != nil {
		return WarehousePage[WarehouseStatement]{}, err
	}
	quarter := ""
	if f.Quarter != "" {
		q, err := whParseQuarter(f.Quarter)
		if err != nil {
			return WarehousePage[WarehouseStatement]{}, err
		}
		quarter = whDay(q)
	}
	err := s.whRead(ctx, func(q *store.Queries) error { return s.whListWarehouseStatements(ctx, q, f, &out, quarter) })
	return whPaginate(out, f.Page), err
}

func (s *PortalService) whListWarehouseStatements(ctx context.Context, q *store.Queries, f WarehouseFilter, out *[]WarehouseStatement, quarter string) error {
	rows, err := q.WHStatements(ctx, store.WHStatementsParams{ArtistID: f.ArtistID})
	if err != nil {
		return err
	}
	artists, err := q.WHArtists(ctx, f.ArtistID)
	if err != nil {
		return err
	}
	d := &whData{artists: map[uuid.UUID]store.WHArtistsRow{}}
	for _, a := range artists {
		d.artists[a.ID] = a
	}
	for _, row := range rows {
		v, err := d.statementView(row)
		if err != nil {
			return err
		}
		if quarter != "" && v.Quarter != quarter {
			continue
		}
		if whMatch(f.Q, v.ArtistName, v.Quarter, deref(v.Reference)) {
			(*out) = append((*out), v)
		}
	}
	return nil
}

func (s *PortalService) GetWarehouseStatement(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID) (*WarehouseStatementDetail, error) {
	if err := whStaff(actor, domain.PermConsignmentFinanceView); err != nil {
		return nil, err
	}
	var out WarehouseStatementDetail
	err := s.whRead(ctx, func(q *store.Queries) error {
		v, err := whGetStatement(ctx, q, id)
		if err != nil {
			return err
		}
		out.Statement = v
		artist, err := uuid.Parse(v.ArtistID)
		if err != nil {
			return err
		}
		out.Banking, err = s.whBanking(ctx, q, artist)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

type WarehousePayInput struct {
	Reference string `json:"reference"`
	Reason    string `json:"reason"`
}

func (s *PortalService) PayWarehouseStatement(ctx context.Context, meta WarehouseMeta, id uuid.UUID, in WarehousePayInput) error {
	return s.whWrite(ctx, meta, domain.PermConsignmentFinanceUpdate, in.Reason, func(w *whTx) error {
		ref, err := whText(in.Reference, 200, true, "reference")
		if err != nil {
			return err
		}
		v, err := whGetStatement(ctx, w.q, id)
		if err != nil {
			return err
		}
		if v.AcknowledgedAt == nil || v.PaidAt != nil {
			return whConflict("select an acknowledged, unpaid statement")
		}
		if err := w.q.WHPayStatement(ctx, store.WHPayStatementParams{ID: id, Reference: &ref}); err != nil {
			return err
		}
		return whLog(ctx, w, "pay", "warehouse_statements", id, whStatementLog{
			ArtistID: v.ArtistID, Quarter: v.Quarter, Total: v.Total, Reference: ref,
		})
	})
}
