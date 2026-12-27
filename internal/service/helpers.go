package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func isEmailVerified(user store.User) bool {
	return user.EmailVerifiedAt.Valid
}

func verifiedNow() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Now(), Valid: true}
}

func userView(user store.User) UserView {
	return UserView{
		ID:            user.ID.String(),
		Email:         user.Email,
		Handle:        user.Handle,
		Role:          user.Role,
		EmailVerified: isEmailVerified(user),
	}
}

func (s *PortalService) requireDB() error {
	if s == nil || s.db == nil {
		return domain.ErrUnavailable
	}
	return nil
}

func (s *PortalService) requireAuthDB() error {
	if s == nil || s.auth == nil || s.db == nil {
		return domain.ErrUnavailable
	}
	return nil
}

func (s *PortalService) requireReady(reason string) error {
	if err := RequireReason(reason); err != nil {
		return err
	}
	return s.requireDB()
}

func rollback(ctx context.Context, tx pgx.Tx) {
	_ = tx.Rollback(ctx)
}

func (s *PortalService) begin(ctx context.Context, wrap string) (pgx.Tx, *store.Queries, error) {
	if err := s.requireDB(); err != nil {
		return nil, nil, err
	}
	tx, err := s.db.Pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: begin: %w", wrap, err)
	}
	return tx, s.db.Queries.WithTx(tx), nil
}

func commit(ctx context.Context, tx pgx.Tx, wrap string) error {
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%s: commit: %w", wrap, err)
	}
	return nil
}

func mapNoRows(err error, wrap string) error {
	return mapNoRowsAs(err, domain.ErrNotFound, wrap)
}

func mapNoRowsAs(err error, as error, wrap string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return as
	}
	return fmt.Errorf("%s: %w", wrap, err)
}

type Page struct {
	Limit  int32
	Offset int32
}

func slicePage[T any](items []T, page *Page) ([]T, int64) {
	if items == nil {
		items = []T{}
	}
	total := int64(len(items))
	if page == nil {
		return items, total
	}
	start := int(page.Offset)
	if start > len(items) {
		start = len(items)
	}
	end := start + int(page.Limit)
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total
}

func pageOf[R, V any](
	s *PortalService,
	ctx context.Context,
	count func(*store.Queries, context.Context) (int64, error),
	list func(*store.Queries, context.Context) ([]R, error),
	wrap string,
	view func(context.Context, *store.Queries, R) (V, error),
) ([]V, int64, error) {
	if err := s.requireDB(); err != nil {
		return nil, 0, err
	}
	q := s.db.Queries
	total, err := count(q, ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("count %s: %w", wrap, err)
	}
	rows, err := list(q, ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("list %s: %w", wrap, err)
	}
	items := make([]V, 0, len(rows))
	for _, row := range rows {
		v, err := view(ctx, q, row)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, v)
	}
	return items, total, nil
}

func getBy[R, V any](
	s *PortalService,
	ctx context.Context,
	id uuid.UUID,
	get func(*store.Queries, context.Context, uuid.UUID) (R, error),
	wrap string,
	view func(context.Context, *store.Queries, R) (V, error),
) (*V, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	q := s.db.Queries
	row, err := get(q, ctx, id)
	if err != nil {
		return nil, mapNoRows(err, wrap)
	}
	v, err := view(ctx, q, row)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func loadByIDs[T any](ctx context.Context, ids []uuid.UUID, get func(context.Context, uuid.UUID) (T, error), wrap string) ([]T, error) {
	out := make([]T, 0, len(ids))
	seen := map[uuid.UUID]struct{}{}
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		row, err := get(ctx, id)
		if err != nil {
			return nil, mapNoRows(err, wrap)
		}
		out = append(out, row)
	}
	return out, nil
}

func nonempty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func mutationLog(
	ctx context.Context,
	q *store.Queries,
	actorID uuid.UUID,
	action, objectType string,
	objectID uuid.UUID,
	reason, requestID, ip string,
	before, after any,
) error {
	var bJSON, aJSON []byte
	if before != nil {
		bJSON, _ = json.Marshal(before)
	}
	if after != nil {
		aJSON, _ = json.Marshal(after)
	}
	r := strings.TrimSpace(reason)
	oid := objectID
	return WriteMutationActivity(ctx, q, ActivityInput{
		UserID:     &actorID,
		Action:     action,
		ObjectType: objectType,
		ObjectID:   &oid,
		Reason:     &r,
		Before:     bJSON,
		After:      aJSON,
		RequestID:  strPtr(requestID),
		IP:         strPtr(ip),
	})
}

type internalPatch struct {
	FirstName      *string
	LastName       *string
	Address        *string
	Province       *string
	City           *string
	District       *string
	WhatsappNumber *string
	Active         *bool
}

func applyInternalPatch(cur store.UserInternal, in internalPatch) (store.UpdateUserInternalParams, error) {
	first, last, err := patchRequiredName(cur.FirstName, cur.LastName, in.FirstName, in.LastName)
	if err != nil {
		return store.UpdateUserInternalParams{}, err
	}
	address, province, city, district, err := patchInternalPlace(cur, in)
	if err != nil {
		return store.UpdateUserInternalParams{}, err
	}
	wa := cur.WhatsappNumber
	if in.WhatsappNumber != nil {
		wa, err = optionalWhatsApp(*in.WhatsappNumber)
		if err != nil {
			return store.UpdateUserInternalParams{}, err
		}
	}
	active := cur.Active
	if in.Active != nil {
		active = *in.Active
	}
	return store.UpdateUserInternalParams{
		ID:             cur.ID,
		FirstName:      first,
		LastName:       last,
		Address:        address,
		Province:       province,
		City:           city,
		District:       district,
		WhatsappNumber: wa,
		Active:         active,
	}, nil
}

func patchInternalPlace(cur store.UserInternal, in internalPatch) (*string, *string, *string, *string, error) {
	address, err := patchOptional(cur.Address, in.Address, portalAddressMax)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	province, err := patchOptional(cur.Province, in.Province, portalPlaceMax)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	city, err := patchOptional(cur.City, in.City, portalPlaceMax)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	district, err := patchOptional(cur.District, in.District, portalPlaceMax)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return address, province, city, district, nil
}

func patchOptional(cur *string, in *string, max int) (*string, error) {
	if in == nil {
		return cur, nil
	}
	s, err := cleanPortalText(*in, max, false, "")
	if err != nil {
		return nil, err
	}
	return strPtr(s), nil
}

func patchRequiredName(curFirst, curLast string, first, last *string) (string, string, error) {
	if first != nil {
		clean, err := cleanPortalText(*first, portalNameMax, true, "firstName is required")
		if err != nil {
			return "", "", err
		}
		curFirst = clean
	}
	if last != nil {
		clean, err := cleanPortalText(*last, portalNameMax, true, "lastName is required")
		if err != nil {
			return "", "", err
		}
		curLast = clean
	}
	return curFirst, curLast, nil
}
