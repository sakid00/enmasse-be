package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/massmaker"
	"github.com/sakid00/enmasse-be/internal/store"
)

type VendorView struct {
	ID                string   `json:"id"`
	UserID            string   `json:"userId"`
	Email             string   `json:"email"`
	Handle            string   `json:"handle"`
	Name              string   `json:"name"`
	PhotoURL          string   `json:"photoUrl"`
	Province          string   `json:"province"`
	City              string   `json:"city"`
	District          string   `json:"district"`
	PICName           string   `json:"picName"`
	WhatsApp          string   `json:"whatsapp"`
	Address           string   `json:"address"`
	Bio               string   `json:"bio"`
	ProfileComplete   bool     `json:"profileComplete"`
	ListingStatus     string   `json:"listingStatus"`
	PublicationStatus string   `json:"publicationStatus,omitempty"`
	ReadyForReview    bool     `json:"readyForReview"`
	Missing           []string `json:"missing"`
	VerificationDate  *string  `json:"verificationDate,omitempty"`
	MakerID           string   `json:"makerId,omitempty"`
	CreatedAt         string   `json:"createdAt"`
	UpdatedAt         string   `json:"updatedAt"`
}

func (s *PortalService) ListVendors(ctx context.Context, page Page) ([]VendorView, int64, error) {
	if err := s.requireDB(); err != nil {
		return nil, 0, err
	}
	total, err := s.db.Queries.CountVendors(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("count vendors: %w", err)
	}
	rows, err := s.db.Queries.ListVendorsWithUsers(ctx, store.ListVendorsWithUsersParams{
		PageLimit:  page.Limit,
		PageOffset: page.Offset,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list vendors: %w", err)
	}
	listings, unknown := s.vendorListings(ctx, rows)
	out := make([]VendorView, 0, len(rows))
	for _, row := range rows {
		out = append(out, vendorPortalView(row, listingFor(listings, row.ID.String()), unknown))
	}
	return out, total, nil
}

func (s *PortalService) vendorListings(ctx context.Context, rows []store.ListVendorsWithUsersRow) (map[string]massmaker.MakerListing, bool) {
	listings := map[string]massmaker.MakerListing{}
	if s.mm == nil || len(rows) == 0 {
		return listings, s.mm == nil
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID.String())
	}
	items, err := s.mm.ListMakers(ctx, ids)
	if err != nil {
		return listings, true
	}
	for _, item := range items {
		listings[item.EnmasseVendorID] = item
	}
	return listings, false
}

func listingFor(listings map[string]massmaker.MakerListing, id string) *massmaker.MakerListing {
	item, ok := listings[id]
	if !ok {
		return nil
	}
	return &item
}

func (s *PortalService) GetVendor(ctx context.Context, id uuid.UUID) (*VendorView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	row, err := s.db.Queries.GetVendorWithUser(ctx, id)
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrNotFound, "portal vendor")
	}
	listRow := store.ListVendorsWithUsersRow(row)
	var listing *massmaker.MakerListing
	unknown := s.mm == nil
	if s.mm != nil {
		got, err := s.mm.GetMaker(ctx, id.String())
		if err == nil {
			listing = got
		} else if !errors.Is(err, domain.ErrNotFound) {
			unknown = true
		}
	}
	view := vendorPortalView(listRow, listing, unknown)
	return &view, nil
}

func (s *PortalService) PublishVendor(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason, requestID, ip string) (*VendorView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	cur, err := s.GetVendor(ctx, id)
	if err != nil {
		return nil, err
	}
	if !cur.ProfileComplete {
		return nil, domain.NewAppError(409, "conflict", "vendor identity is incomplete")
	}
	if s.mm == nil {
		return nil, domain.ErrUnavailable
	}
	if _, err := s.mm.Publish(ctx, id.String()); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewAppError(409, "conflict", "vendor has not submitted a Massmaker overlay")
		}
		return nil, err
	}
	after, err := s.GetVendor(ctx, id)
	if err != nil {
		return nil, err
	}
	_ = mutationLog(ctx, s.db.Queries, actor.UserID, "publish", "vendors", id, reason, requestID, ip, cur, after)
	return after, nil
}

func (s *PortalService) WithdrawVendor(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason, requestID, ip string) (*VendorView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	cur, err := s.GetVendor(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.mm == nil {
		return nil, domain.ErrUnavailable
	}
	if _, err := s.mm.Withdraw(ctx, id.String()); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewAppError(409, "conflict", "vendor has not submitted a Massmaker overlay")
		}
		return nil, err
	}
	after, err := s.GetVendor(ctx, id)
	if err != nil {
		return nil, err
	}
	_ = mutationLog(ctx, s.db.Queries, actor.UserID, "withdraw", "vendors", id, reason, requestID, ip, cur, after)
	return after, nil
}

func vendorPortalView(row store.ListVendorsWithUsersRow, listing *massmaker.MakerListing, unknown bool) VendorView {
	fields := domain.VendorFields{
		Name:     row.Name,
		Province: deref(row.Province),
		City:     row.City,
		District: deref(row.District),
		PICName:  deref(row.PicName),
		Address:  deref(row.Address),
		WhatsApp: deref(row.Whatsapp),
		Bio:      deref(row.Bio),
	}
	view := VendorView{
		ID:              row.ID.String(),
		UserID:          row.UserID.String(),
		Email:           row.Email,
		Handle:          row.Handle,
		Name:            row.Name,
		PhotoURL:        deref(row.PhotoUrl),
		Province:        deref(row.Province),
		City:            row.City,
		District:        deref(row.District),
		PICName:         deref(row.PicName),
		WhatsApp:        deref(row.Whatsapp),
		Address:         deref(row.Address),
		Bio:             deref(row.Bio),
		ProfileComplete: fields.Complete(),
		ListingStatus:   "not_submitted",
		Missing:         fields.Missing(),
		CreatedAt:       row.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:       row.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
	if view.Missing == nil {
		view.Missing = []string{}
	}
	if unknown {
		view.ListingStatus = "unknown"
		return view
	}
	if listing == nil {
		return view
	}
	view.PublicationStatus = listing.PublicationStatus
	view.ReadyForReview = fields.Complete() && listing.ReadyForReview
	view.VerificationDate = listing.VerificationDate
	view.MakerID = listing.MakerID
	if listing.Missing != nil {
		view.Missing = append(view.Missing, listing.Missing...)
	}
	switch listing.ListingStatus {
	case "published", "withdrawn", "demo":
		view.ListingStatus = listing.ListingStatus
	default:
		if view.ReadyForReview {
			view.ListingStatus = "ready_for_review"
		} else {
			view.ListingStatus = "draft"
		}
	}
	return view
}
