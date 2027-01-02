package service

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/artistimage"
	"github.com/sakid00/enmasse-be/internal/datacrypt"
	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

const artistSelfReason = "artist self-service"

var (
	errArtistEvent          = domain.NewAppError(http.StatusBadRequest, "validation", "this event is not open for products")
	errStockQuantity        = domain.NewAppError(http.StatusBadRequest, "validation", "quantity must be at least 1")
	errStockPrice           = domain.NewAppError(http.StatusBadRequest, "validation", "price must be greater than 0")
	errStockName            = domain.NewAppError(http.StatusBadRequest, "validation", "item name is required")
	errArtistOnboard        = domain.NewAppError(http.StatusBadRequest, "validation", "fill personal data, banking, marketing, and photos before adding stock")
	errStockDescription     = domain.NewAppError(http.StatusBadRequest, "validation", "description is required")
	errStockDescriptionLong = domain.NewAppError(http.StatusBadRequest, "validation", "description must be 2000 characters or fewer")
	errTermsMissing         = domain.NewAppError(http.StatusBadRequest, "validation", "trading terms are not uploaded yet")
	errTermsAgree           = domain.NewAppError(http.StatusBadRequest, "validation", "agree to the trading terms before adding stock")
)

const stockDescriptionMax = 2000

type ArtistSelfProfile struct {
	ID                 string             `json:"id"`
	UserID             string             `json:"userId"`
	Email              string             `json:"email"`
	Handle             string             `json:"handle"`
	FirstName          string             `json:"firstName"`
	LastName           string             `json:"lastName"`
	ArtistName         string             `json:"artistName"`
	Bio                string             `json:"bio"`
	Nationality        string             `json:"nationality"`
	Address            string             `json:"address"`
	Province           string             `json:"province"`
	City               string             `json:"city"`
	District           string             `json:"district"`
	WhatsApp           string             `json:"whatsapp"`
	InstagramHandle    string             `json:"instagramHandle"`
	TwitterHandle      string             `json:"twitterHandle"`
	WebsiteURL         string             `json:"websiteUrl"`
	PhotoURL           string             `json:"photoUrl"`
	PassportNumber     string             `json:"passportNumber"`
	PassportPhotoURL   string             `json:"passportPhotoUrl"`
	OnboardingComplete bool               `json:"onboardingComplete"`
	Reviews            []ArtistReviewSelf `json:"reviews"`
}

type ArtistBankingView struct {
	BankName      string `json:"bankName"`
	Currency      string `json:"currency"`
	BankAddress   string `json:"bankAddress"`
	AccountHolder string `json:"accountHolder"`
	AccountNumber string `json:"accountNumber"`
	SwiftCode     string `json:"swiftCode"`
	IBAN          string `json:"iban"`
	RoutingNumber string `json:"routingNumber"`
	BranchCode    string `json:"branchCode"`
	AccountLast4  string `json:"accountLast4"`
}

type ArtistEventView struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Status       string `json:"status"`
	PrimaryColor string `json:"primaryColor"`
}

type StockItemView struct {
	ID          string `json:"id"`
	Category    string `json:"category"`
	SubCategory string `json:"subCategory"`
	ItemName    string `json:"itemName"`
	Variant     string `json:"variant"`
	Quantity    int32  `json:"quantity"`
	Price       int32  `json:"price"`
	SKU         string `json:"sku"`
	Description string `json:"description"`
	HasPhoto    bool   `json:"hasPhoto"`
}

type ArtistProductList struct {
	Items         []StockItemView `json:"items"`
	SKUPrefix     string          `json:"skuPrefix"`
	TermsUploaded bool            `json:"termsUploaded"`
	TermsAgreed   bool            `json:"termsAgreed"`
	ReviewStatus  string          `json:"reviewStatus"`
	ReviewNote    string          `json:"reviewNote"`
}

type PatchArtistSelfInput struct {
	FirstName       *string
	LastName        *string
	ArtistName      *string
	Bio             *string
	Nationality     *string
	Address         *string
	Province        *string
	City            *string
	District        *string
	WhatsApp        *string
	InstagramHandle *string
	TwitterHandle   *string
	WebsiteURL      *string
	PassportNumber  *string
}

type ArtistBankingInput struct {
	BankName      string
	Currency      string
	BankAddress   string
	AccountHolder string
	AccountNumber string
	SwiftCode     string
	IBAN          string
	RoutingNumber string
	BranchCode    string
	Code          string
}

type StockItemInput struct {
	Category    string
	SubCategory string
	ItemName    string
	Variant     string
	Quantity    int32
	Price       int32
	SKU         string
	Description string
	PhotoURL    string
}

func (s *PortalService) ArtistSelfProfile(ctx context.Context, actor domain.PortalPrincipal) (*ArtistSelfProfile, error) {
	artist, user, err := s.loadSelfArtist(ctx, actor)
	if err != nil {
		return nil, err
	}
	view, err := s.artistSelfProfileView(ctx, artist, user)
	if err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) PatchArtistSelfProfile(ctx context.Context, actor domain.PortalPrincipal, in PatchArtistSelfInput, requestID, ip string) (*ArtistSelfProfile, error) {
	artist, user, err := s.loadSelfArtist(ctx, actor)
	if err != nil {
		return nil, err
	}
	next, err := applyArtistSelfPatch(artist, in)
	if err != nil {
		return nil, err
	}
	if artistSelfHasPersonal(in) {
		if err := requireArtistSelfProfile(next); err != nil {
			return nil, err
		}
	}
	updated, err := s.writeArtistSelfProfile(ctx, actor, artist, user, next, requestID, ip)
	if err != nil {
		return nil, err
	}
	view, err := s.artistSelfProfileView(ctx, updated, user)
	if err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) writeArtistSelfProfile(
	ctx context.Context,
	actor domain.PortalPrincipal,
	artist store.Artist,
	user store.User,
	next store.UpdateArtistOnboardingProfileParams,
	requestID, ip string,
) (store.Artist, error) {
	tx, q, err := s.begin(ctx, "portal artist profile")
	if err != nil {
		return store.Artist{}, err
	}
	defer rollback(ctx, tx)
	updated, err := q.UpdateArtistOnboardingProfile(ctx, next)
	if err != nil {
		return store.Artist{}, err
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "artists", artist.ID, artistSelfReason, requestID, ip, artistSelfView(artist, user), artistSelfView(updated, user)); err != nil {
		return store.Artist{}, err
	}
	if err := q.ResetArtistEventReviews(ctx, artist.ID); err != nil {
		return store.Artist{}, err
	}
	if err := commit(ctx, tx, "portal artist profile"); err != nil {
		return store.Artist{}, err
	}
	return updated, nil
}

func (s *PortalService) ArtistBanking(ctx context.Context, actor domain.PortalPrincipal) (*ArtistBankingView, error) {
	if _, _, err := s.loadSelfArtist(ctx, actor); err != nil {
		return nil, err
	}
	return s.bankingForArtist(ctx, actor.ArtistID)
}

func (s *PortalService) PutArtistBanking(ctx context.Context, actor domain.PortalPrincipal, in ArtistBankingInput, requestID, ip string) (*ArtistBankingView, error) {
	if strings.TrimSpace(in.Code) == "" {
		return nil, domain.ErrOTPRequired
	}
	if _, _, err := s.loadSelfArtist(ctx, actor); err != nil {
		return nil, err
	}
	if err := s.consumeSignedInOTP(ctx, actor, domain.OTPBanking, in.Code); err != nil {
		return nil, err
	}
	return s.saveBanking(ctx, actor, actor.ArtistID, in, artistSelfReason, requestID, ip)
}

func (s *PortalService) ArtistEvents(ctx context.Context, actor domain.PortalPrincipal) ([]ArtistEventView, error) {
	if _, _, err := s.loadSelfArtist(ctx, actor); err != nil {
		return nil, err
	}
	rows, err := s.db.Queries.ListLiveEventArtistsByArtist(ctx, actor.ArtistID)
	if err != nil {
		return nil, err
	}
	out := make([]ArtistEventView, 0, len(rows))
	for _, row := range rows {
		if row.Status != "planned" && row.Status != "running" {
			continue
		}
		out = append(out, ArtistEventView{
			ID:           row.EventListID.String(),
			Name:         row.Name,
			Status:       row.Status,
			PrimaryColor: row.PrimaryColor,
		})
	}
	return out, nil
}

func (s *PortalService) ArtistProducts(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) (*ArtistProductList, error) {
	if err := s.requireArtistEvent(ctx, actor, eventID); err != nil {
		return nil, err
	}
	items, err := s.listStockItems(ctx, eventID, actor.ArtistID)
	if err != nil {
		return nil, err
	}
	prefix, err := s.artistStockSKUPrefix(ctx, actor, items)
	if err != nil {
		return nil, err
	}
	uploaded, agreed, err := s.artistTradingTermsState(ctx, eventID, actor.ArtistID)
	if err != nil {
		return nil, err
	}
	status, note, err := s.reviewStatusFor(ctx, eventID, actor.ArtistID)
	if err != nil {
		return nil, err
	}
	return &ArtistProductList{
		Items:         items,
		SKUPrefix:     prefix,
		TermsUploaded: uploaded,
		TermsAgreed:   agreed,
		ReviewStatus:  status,
		ReviewNote:    note,
	}, nil
}

func (s *PortalService) CreateArtistProduct(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, in StockItemInput, requestID, ip string) (*StockItemView, error) {
	if err := s.requireArtistEventOpen(ctx, actor, eventID); err != nil {
		return nil, err
	}
	copied, copyErr := s.withFamilyMedia(ctx, eventID, actor.ArtistID, in)
	if copyErr != nil {
		return nil, copyErr
	}
	clean, err := cleanStockItem(copied)
	if err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 5; attempt++ {
		sku, skuErr := s.assignStockSKU(ctx, actor, eventID, clean)
		if skuErr != nil {
			return nil, skuErr
		}
		clean.SKU = sku
		view, createErr := s.insertArtistProduct(ctx, actor, eventID, clean, requestID, ip)
		if createErr == nil {
			return view, nil
		}
		if !isUniqueViolation(createErr) {
			return nil, createErr
		}
	}
	return nil, domain.ErrConflict
}

func (s *PortalService) insertArtistProduct(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, clean StockItemInput, requestID, ip string) (*StockItemView, error) {
	tx, q, err := s.begin(ctx, "portal artist product")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	row, err := q.CreateEventStockItem(ctx, store.CreateEventStockItemParams{
		EventListID: eventID,
		ArtistID:    actor.ArtistID,
		Category:    clean.Category,
		SubCategory: clean.SubCategory,
		ItemName:    clean.ItemName,
		Variant:     clean.Variant,
		Quantity:    clean.Quantity,
		Price:       clean.Price,
		Sku:         clean.SKU,
		PhotoUrl:    clean.PhotoURL,
		Description: clean.Description,
	})
	if err != nil {
		return nil, err
	}
	if err := s.syncFamilyMedia(ctx, q, eventID, actor.ArtistID, clean, row.PhotoUrl); err != nil {
		return nil, err
	}
	view := stockItemView(row)
	if err := mutationLog(ctx, q, actor.UserID, "create", "event_stock_items", row.ID, artistSelfReason, requestID, ip, nil, view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "portal artist product"); err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) PatchArtistProduct(ctx context.Context, actor domain.PortalPrincipal, eventID, productID uuid.UUID, in StockItemInput, requestID, ip string) (*StockItemView, error) {
	if err := s.requireArtistEventOpen(ctx, actor, eventID); err != nil {
		return nil, err
	}
	cur, err := s.ownStockItem(ctx, actor.ArtistID, eventID, productID)
	if err != nil {
		return nil, err
	}
	clean, err := cleanStockItem(in)
	if err != nil {
		return nil, err
	}
	clean.PhotoURL = cur.PhotoUrl
	clean, err = s.withPatchedSKU(ctx, actor, eventID, cur, clean)
	if err != nil {
		return nil, err
	}
	tx, q, err := s.begin(ctx, "portal artist product")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	row, err := q.UpdateEventStockItem(ctx, store.UpdateEventStockItemParams{
		ID:          productID,
		Category:    clean.Category,
		SubCategory: clean.SubCategory,
		ItemName:    clean.ItemName,
		Variant:     clean.Variant,
		Quantity:    clean.Quantity,
		Price:       clean.Price,
		Sku:         clean.SKU,
		Description: clean.Description,
	})
	if err != nil {
		return nil, err
	}
	if err := s.syncFamilyMedia(ctx, q, eventID, actor.ArtistID, clean, row.PhotoUrl); err != nil {
		return nil, err
	}
	view := stockItemView(row)
	if err := mutationLog(ctx, q, actor.UserID, "update", "event_stock_items", row.ID, artistSelfReason, requestID, ip, stockItemView(cur), view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "portal artist product"); err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) withPatchedSKU(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, cur store.EventStockItem, clean StockItemInput) (StockItemInput, error) {
	clean.SKU = cur.Sku
	if clean.SKU != "" {
		return clean, nil
	}
	sku, err := s.assignStockSKU(ctx, actor, eventID, clean)
	if err != nil {
		return StockItemInput{}, err
	}
	clean.SKU = sku
	return clean, nil
}

func (s *PortalService) DeleteArtistProduct(ctx context.Context, actor domain.PortalPrincipal, eventID, productID uuid.UUID, requestID, ip string) error {
	if err := s.requireArtistEventOpen(ctx, actor, eventID); err != nil {
		return err
	}
	cur, err := s.ownStockItem(ctx, actor.ArtistID, eventID, productID)
	if err != nil {
		return err
	}
	tx, q, err := s.begin(ctx, "portal artist product")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	if err := q.SoftDeleteEventStockItem(ctx, productID); err != nil {
		return err
	}
	if err := mutationLog(ctx, q, actor.UserID, "delete", "event_stock_items", productID, artistSelfReason, requestID, ip, stockItemView(cur), nil); err != nil {
		return err
	}
	return commit(ctx, tx, "portal artist product")
}

func (s *PortalService) loadSelfArtist(ctx context.Context, actor domain.PortalPrincipal) (store.Artist, store.User, error) {
	if err := s.requireDB(); err != nil {
		return store.Artist{}, store.User{}, err
	}
	if actor.ArtistID == uuid.Nil {
		return store.Artist{}, store.User{}, domain.ErrForbidden
	}
	artist, err := s.db.Queries.GetArtistByID(ctx, actor.ArtistID)
	if err != nil {
		return store.Artist{}, store.User{}, mapNoRowsAs(err, domain.ErrUnauthorized, "portal artist self")
	}
	user, err := s.db.Queries.GetUserByID(ctx, actor.UserID)
	if err != nil {
		return store.Artist{}, store.User{}, mapNoRowsAs(err, domain.ErrUnauthorized, "portal artist user")
	}
	return artist, user, nil
}

func (s *PortalService) bankingForArtist(ctx context.Context, artistID uuid.UUID) (*ArtistBankingView, error) {
	row, err := s.db.Queries.GetLiveArtistPayout(ctx, artistID)
	if errors.Is(err, pgx.ErrNoRows) {
		return &ArtistBankingView{}, nil
	}
	if err != nil {
		return nil, err
	}
	return s.decryptBanking(row)
}

func (s *PortalService) saveBanking(ctx context.Context, actor domain.PortalPrincipal, artistID uuid.UUID, in ArtistBankingInput, reason, requestID, ip string) (*ArtistBankingView, error) {
	if s.crypt == nil {
		return nil, domain.ErrUnavailable
	}
	clean, err := cleanBankingInput(in)
	if err != nil {
		return nil, err
	}
	params, err := s.encryptBanking(artistID, clean)
	if err != nil {
		return nil, err
	}
	if err := s.persistBanking(ctx, actor, artistID, params, reason, requestID, ip); err != nil {
		return nil, err
	}
	return s.bankingForArtist(ctx, artistID)
}

func (s *PortalService) persistBanking(
	ctx context.Context,
	actor domain.PortalPrincipal,
	artistID uuid.UUID,
	params store.UpdateArtistPayoutParams,
	reason, requestID, ip string,
) error {
	tx, q, err := s.begin(ctx, "portal artist banking")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	if err := writeArtistPayout(ctx, q, artistID, params); err != nil {
		return err
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "artist_payouts", artistID, reason, requestID, ip, nil, map[string]string{"changed": "payout"}); err != nil {
		return err
	}
	if err := q.ResetArtistEventReviews(ctx, artistID); err != nil {
		return err
	}
	return commit(ctx, tx, "portal artist banking")
}

func writeArtistPayout(ctx context.Context, q *store.Queries, artistID uuid.UUID, params store.UpdateArtistPayoutParams) error {
	_, err := q.GetLiveArtistPayout(ctx, artistID)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = q.CreateArtistPayout(ctx, store.CreateArtistPayoutParams(params))
		return err
	}
	if err != nil {
		return err
	}
	_, err = q.UpdateArtistPayout(ctx, params)
	return err
}

func cleanBankingInput(in ArtistBankingInput) (ArtistBankingInput, error) {
	bankName, err := cleanPortalText(in.BankName, portalBankMax, true, "bankName is required")
	if err != nil {
		return ArtistBankingInput{}, err
	}
	currency, err := cleanPortalText(in.Currency, portalCurrencyMax, true, "currency is required")
	if err != nil {
		return ArtistBankingInput{}, err
	}
	bankAddress, err := cleanPortalText(in.BankAddress, portalAddressMax, true, "bankAddress is required")
	if err != nil {
		return ArtistBankingInput{}, err
	}
	holder, err := cleanPortalText(in.AccountHolder, portalNameMax, true, "accountHolder is required")
	if err != nil {
		return ArtistBankingInput{}, err
	}
	number, err := cleanPortalText(in.AccountNumber, portalAccountMax, true, "accountNumber is required")
	if err != nil {
		return ArtistBankingInput{}, err
	}
	in.BankName = bankName
	in.Currency = currency
	in.BankAddress = bankAddress
	in.AccountHolder = holder
	in.AccountNumber = number
	return cleanBankingOptional(in)
}

func cleanBankingOptional(in ArtistBankingInput) (ArtistBankingInput, error) {
	swift, err := cleanPortalText(in.SwiftCode, portalSwiftMax, false, "")
	if err != nil {
		return ArtistBankingInput{}, err
	}
	iban, err := cleanPortalText(in.IBAN, portalIBANMax, false, "")
	if err != nil {
		return ArtistBankingInput{}, err
	}
	routing, err := cleanPortalText(in.RoutingNumber, portalSwiftMax, false, "")
	if err != nil {
		return ArtistBankingInput{}, err
	}
	branch, err := cleanPortalText(in.BranchCode, portalSwiftMax, false, "")
	if err != nil {
		return ArtistBankingInput{}, err
	}
	in.SwiftCode = swift
	in.IBAN = iban
	in.RoutingNumber = routing
	in.BranchCode = branch
	return in, nil
}

func (s *PortalService) encryptBanking(artistID uuid.UUID, in ArtistBankingInput) (store.UpdateArtistPayoutParams, error) {
	bankAddress, err := s.crypt.Encrypt(strings.TrimSpace(in.BankAddress))
	if err != nil {
		return store.UpdateArtistPayoutParams{}, err
	}
	holder, err := s.crypt.Encrypt(strings.TrimSpace(in.AccountHolder))
	if err != nil {
		return store.UpdateArtistPayoutParams{}, err
	}
	number, err := s.crypt.Encrypt(strings.TrimSpace(in.AccountNumber))
	if err != nil {
		return store.UpdateArtistPayoutParams{}, err
	}
	swift, err := s.crypt.Encrypt(strings.TrimSpace(in.SwiftCode))
	if err != nil {
		return store.UpdateArtistPayoutParams{}, err
	}
	iban, err := s.crypt.Encrypt(strings.TrimSpace(in.IBAN))
	if err != nil {
		return store.UpdateArtistPayoutParams{}, err
	}
	routing, err := s.crypt.Encrypt(strings.TrimSpace(in.RoutingNumber))
	if err != nil {
		return store.UpdateArtistPayoutParams{}, err
	}
	branch, err := s.crypt.Encrypt(strings.TrimSpace(in.BranchCode))
	if err != nil {
		return store.UpdateArtistPayoutParams{}, err
	}
	return store.UpdateArtistPayoutParams{
		ArtistID:                artistID,
		BankName:                strings.TrimSpace(in.BankName),
		Currency:                strings.TrimSpace(in.Currency),
		BankAddressCiphertext:   bankAddress,
		AccountHolderCiphertext: holder,
		AccountNumberCiphertext: number,
		SwiftCodeCiphertext:     swift,
		IbanCiphertext:          iban,
		RoutingNumberCiphertext: routing,
		BranchCodeCiphertext:    branch,
		AccountLast4:            datacrypt.Last4(in.AccountNumber),
		KeyID:                   s.crypt.KeyID(),
	}, nil
}

func (s *PortalService) decryptBanking(row store.ArtistPayout) (*ArtistBankingView, error) {
	if s.crypt == nil {
		return nil, domain.ErrUnavailable
	}
	bankAddress, err := s.crypt.Decrypt(row.BankAddressCiphertext)
	if err != nil {
		return nil, err
	}
	holder, err := s.crypt.Decrypt(row.AccountHolderCiphertext)
	if err != nil {
		return nil, err
	}
	number, err := s.crypt.Decrypt(row.AccountNumberCiphertext)
	if err != nil {
		return nil, err
	}
	swift, err := s.crypt.Decrypt(row.SwiftCodeCiphertext)
	if err != nil {
		return nil, err
	}
	iban, err := s.crypt.Decrypt(row.IbanCiphertext)
	if err != nil {
		return nil, err
	}
	routing, err := s.crypt.Decrypt(row.RoutingNumberCiphertext)
	if err != nil {
		return nil, err
	}
	branch, err := s.crypt.Decrypt(row.BranchCodeCiphertext)
	if err != nil {
		return nil, err
	}
	return &ArtistBankingView{
		BankName:      row.BankName,
		Currency:      row.Currency,
		BankAddress:   bankAddress,
		AccountHolder: holder,
		AccountNumber: number,
		SwiftCode:     swift,
		IBAN:          iban,
		RoutingNumber: routing,
		BranchCode:    branch,
		AccountLast4:  row.AccountLast4,
	}, nil
}

func (s *PortalService) assignStockSKU(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, in StockItemInput) (string, error) {
	items, err := s.listStockItems(ctx, eventID, actor.ArtistID)
	if err != nil {
		return "", err
	}
	prefix, err := s.artistStockSKUPrefix(ctx, actor, items)
	if err != nil {
		return "", err
	}
	return nextStockSKU(prefix, items, in), nil
}

func (s *PortalService) artistStockSKUPrefix(ctx context.Context, actor domain.PortalPrincipal, items []StockItemView) (string, error) {
	artist, _, err := s.loadSelfArtist(ctx, actor)
	if err != nil {
		return "", err
	}
	rows, err := s.db.Queries.ListLiveStockSKUs(ctx)
	if err != nil {
		return "", err
	}
	live := make([]liveStockSKU, 0, len(rows))
	for _, row := range rows {
		live = append(live, liveStockSKU{ArtistID: row.ArtistID, SKU: row.Sku})
	}
	base := stockSKUPrefix(artist.ArtistName, artist.FirstName, artist.LastName)
	return uniqueStockSKUPrefix(base, items, takenStockSKUPrefixes(live, actor.ArtistID)), nil
}

func (s *PortalService) listStockItems(ctx context.Context, eventID, artistID uuid.UUID) ([]StockItemView, error) {
	rows, err := s.db.Queries.ListEventStockItems(ctx, store.ListEventStockItemsParams{
		EventListID: eventID,
		ArtistID:    artistID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]StockItemView, 0, len(rows))
	for _, row := range rows {
		out = append(out, stockItemView(row))
	}
	return out, nil
}

func (s *PortalService) requireArtistEvent(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) error {
	if _, _, err := s.loadSelfArtist(ctx, actor); err != nil {
		return err
	}
	_, err := s.db.Queries.GetLiveEventArtist(ctx, store.GetLiveEventArtistParams{
		EventListID: eventID,
		ArtistID:    actor.ArtistID,
	})
	return mapNoRows(err, "portal artist event")
}

func (s *PortalService) requireArtistEventOpen(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) error {
	if err := s.requireArtistEvent(ctx, actor, eventID); err != nil {
		return err
	}
	if err := s.requireArtistOnboarding(ctx, actor); err != nil {
		return err
	}
	event, err := s.db.Queries.GetEventList(ctx, eventID)
	if err != nil {
		return mapNoRows(err, "portal artist event list")
	}
	if event.Status != "planned" && event.Status != "running" {
		return errArtistEvent
	}
	if err := s.requireTradingTermsAgreed(ctx, eventID, actor.ArtistID); err != nil {
		return err
	}
	return s.requireArtistAccepted(ctx, eventID, actor.ArtistID)
}

func (s *PortalService) ownStockItem(ctx context.Context, artistID, eventID, productID uuid.UUID) (store.EventStockItem, error) {
	row, err := s.db.Queries.GetEventStockItem(ctx, productID)
	if err != nil {
		return store.EventStockItem{}, mapNoRows(err, "portal artist product")
	}
	if row.ArtistID != artistID || row.EventListID != eventID {
		return store.EventStockItem{}, domain.ErrNotFound
	}
	return row, nil
}

func applyArtistSelfPatch(cur store.Artist, in PatchArtistSelfInput) (store.UpdateArtistOnboardingProfileParams, error) {
	next := store.UpdateArtistOnboardingProfileParams{
		ID:              cur.ID,
		FirstName:       cur.FirstName,
		LastName:        cur.LastName,
		ArtistName:      cur.ArtistName,
		Address:         cur.Address,
		WebsiteUrl:      cur.WebsiteUrl,
		InstagramHandle: cur.InstagramHandle,
		TwitterHandle:   cur.TwitterHandle,
		Whatsapp:        cur.Whatsapp,
		Bio:             cur.Bio,
		Nationality:     cur.Nationality,
		Province:        cur.Province,
		ProvinceCode:    cur.ProvinceCode,
		City:            cur.City,
		CityCode:        cur.CityCode,
		District:        cur.District,
		DistrictCode:    cur.DistrictCode,
		PassportNumber:  cur.PassportNumber,
	}
	assignText(&next.FirstName, in.FirstName)
	assignText(&next.LastName, in.LastName)
	assignText(&next.ArtistName, in.ArtistName)
	assignPtr(&next.Bio, in.Bio)
	assignPtr(&next.Nationality, in.Nationality)
	assignPtr(&next.Address, in.Address)
	assignPtr(&next.Province, in.Province)
	assignPtr(&next.City, in.City)
	assignPtr(&next.District, in.District)
	assignPtr(&next.InstagramHandle, in.InstagramHandle)
	assignPtr(&next.TwitterHandle, in.TwitterHandle)
	assignPtr(&next.WebsiteUrl, in.WebsiteURL)
	if err := assignWhatsApp(&next.Whatsapp, in.WhatsApp); err != nil {
		return store.UpdateArtistOnboardingProfileParams{}, err
	}
	if err := assignPassportNumber(&next.PassportNumber, in.PassportNumber); err != nil {
		return store.UpdateArtistOnboardingProfileParams{}, err
	}
	if err := cleanArtistProfileText(&next); err != nil {
		return store.UpdateArtistOnboardingProfileParams{}, err
	}
	return next, nil
}

func cleanArtistProfileText(next *store.UpdateArtistOnboardingProfileParams) error {
	first, err := cleanPortalText(next.FirstName, portalNameMax, false, "")
	if err != nil {
		return err
	}
	last, err := cleanPortalText(next.LastName, portalNameMax, false, "")
	if err != nil {
		return err
	}
	artistName, err := cleanPortalText(next.ArtistName, portalNameMax, false, "")
	if err != nil {
		return err
	}
	next.FirstName = first
	next.LastName = last
	next.ArtistName = artistName
	return cleanArtistOptionalText(next)
}

func cleanArtistOptionalText(next *store.UpdateArtistOnboardingProfileParams) error {
	bio, err := cleanOptionalPtr(next.Bio, portalBioMax)
	if err != nil {
		return err
	}
	nationality, err := cleanOptionalPtr(next.Nationality, portalPlaceMax)
	if err != nil {
		return err
	}
	address, err := cleanOptionalPtr(next.Address, portalAddressMax)
	if err != nil {
		return err
	}
	next.Bio = bio
	next.Nationality = nationality
	next.Address = address
	return cleanArtistPlaceAndMarketing(next)
}

func cleanArtistPlaceAndMarketing(next *store.UpdateArtistOnboardingProfileParams) error {
	province, err := cleanOptionalPtr(next.Province, portalPlaceMax)
	if err != nil {
		return err
	}
	city, err := cleanOptionalPtr(next.City, portalPlaceMax)
	if err != nil {
		return err
	}
	district, err := cleanOptionalPtr(next.District, portalPlaceMax)
	if err != nil {
		return err
	}
	next.Province = province
	next.City = city
	next.District = district
	return cleanArtistMarketingText(next)
}

func cleanArtistMarketingText(next *store.UpdateArtistOnboardingProfileParams) error {
	instagram, err := cleanOptionalPtr(next.InstagramHandle, portalHandleMax)
	if err != nil {
		return err
	}
	twitter, err := cleanOptionalPtr(next.TwitterHandle, portalHandleMax)
	if err != nil {
		return err
	}
	website, err := cleanOptionalPtr(next.WebsiteUrl, portalWebsiteMax)
	if err != nil {
		return err
	}
	next.InstagramHandle = instagram
	next.TwitterHandle = twitter
	next.WebsiteUrl = website
	return nil
}

func requireArtistSelfProfile(next store.UpdateArtistOnboardingProfileParams) error {
	if err := requireArtistSelfNames(next); err != nil {
		return err
	}
	return requireArtistSelfPlace(next)
}

func requireArtistSelfNames(next store.UpdateArtistOnboardingProfileParams) error {
	if _, err := cleanPortalText(next.FirstName, portalNameMax, true, "firstName is required"); err != nil {
		return err
	}
	if _, err := cleanPortalText(next.LastName, portalNameMax, true, "lastName is required"); err != nil {
		return err
	}
	if _, err := cleanPortalText(next.ArtistName, portalNameMax, true, "artistName is required"); err != nil {
		return err
	}
	if _, err := cleanPortalText(deref(next.Bio), portalBioMax, true, "bio is required"); err != nil {
		return err
	}
	_, err := cleanPortalText(deref(next.Nationality), portalPlaceMax, true, "nationality is required")
	return err
}

func requireArtistSelfPlace(next store.UpdateArtistOnboardingProfileParams) error {
	if _, err := cleanPortalText(deref(next.Address), portalAddressMax, true, "address is required"); err != nil {
		return err
	}
	if _, err := cleanPortalText(deref(next.Province), portalPlaceMax, true, "province is required"); err != nil {
		return err
	}
	if _, err := cleanPortalText(deref(next.City), portalPlaceMax, true, "city is required"); err != nil {
		return err
	}
	if _, err := cleanPortalText(deref(next.District), portalPlaceMax, true, "district is required"); err != nil {
		return err
	}
	if _, err := cleanPortalText(deref(next.Whatsapp), portalWhatsAppMax, true, "whatsapp is required"); err != nil {
		return err
	}
	if artistimage.NeedsPassport(deref(next.Nationality)) {
		_, err := cleanPortalText(deref(next.PassportNumber), 32, true, "passportNumber is required")
		return err
	}
	return nil
}

func artistSelfHasPersonal(in PatchArtistSelfInput) bool {
	fields := []*string{
		in.FirstName,
		in.LastName,
		in.ArtistName,
		in.Bio,
		in.Nationality,
		in.Address,
		in.Province,
		in.City,
		in.District,
		in.WhatsApp,
		in.PassportNumber,
	}
	for _, field := range fields {
		if field != nil {
			return true
		}
	}
	return false
}

func assignPassportNumber(dst **string, src *string) error {
	if src == nil {
		return nil
	}
	norm, err := artistimage.NormalizePassportNumber(*src)
	if err != nil {
		return err
	}
	*dst = strPtr(norm)
	return nil
}

func assignWhatsApp(dst **string, src *string) error {
	if src == nil {
		return nil
	}
	raw := strings.TrimSpace(*src)
	if raw == "" {
		*dst = nil
		return nil
	}
	norm, err := domain.NormalizeArtistWhatsApp(raw)
	if err != nil {
		return err
	}
	*dst = &norm
	return nil
}

func assignText(dst *string, src *string) {
	if src != nil {
		*dst = strings.TrimSpace(*src)
	}
}

func assignPtr(dst **string, src *string) {
	if src != nil {
		*dst = strPtr(strings.TrimSpace(*src))
	}
}

func (s *PortalService) artistSelfProfileView(ctx context.Context, artist store.Artist, user store.User) (ArtistSelfProfile, error) {
	view := artistSelfView(artist, user)
	bank, err := s.bankingForArtist(ctx, artist.ID)
	if err != nil {
		return ArtistSelfProfile{}, err
	}
	view.OnboardingComplete = artistOnboardingComplete(artist, bank)
	reviews, err := s.artistReviewNotes(ctx, artist.ID)
	if err != nil {
		return ArtistSelfProfile{}, err
	}
	view.Reviews = reviews
	return view, nil
}

func (s *PortalService) requireArtistOnboarding(ctx context.Context, actor domain.PortalPrincipal) error {
	artist, _, err := s.loadSelfArtist(ctx, actor)
	if err != nil {
		return err
	}
	bank, err := s.bankingForArtist(ctx, actor.ArtistID)
	if err != nil {
		return err
	}
	if !artistOnboardingComplete(artist, bank) {
		return errArtistOnboard
	}
	return nil
}

func artistOnboardingComplete(artist store.Artist, bank *ArtistBankingView) bool {
	if bank == nil {
		bank = &ArtistBankingView{}
	}
	return domain.ArtistOnboardingFields{
		FirstName:        artist.FirstName,
		LastName:         artist.LastName,
		ArtistName:       artist.ArtistName,
		Bio:              deref(artist.Bio),
		Nationality:      deref(artist.Nationality),
		Address:          deref(artist.Address),
		Province:         deref(artist.Province),
		City:             deref(artist.City),
		District:         deref(artist.District),
		WhatsApp:         deref(artist.Whatsapp),
		InstagramHandle:  deref(artist.InstagramHandle),
		TwitterHandle:    deref(artist.TwitterHandle),
		WebsiteURL:       deref(artist.WebsiteUrl),
		BankName:         bank.BankName,
		Currency:         bank.Currency,
		BankAddress:      bank.BankAddress,
		AccountHolder:    bank.AccountHolder,
		AccountNumber:    bank.AccountNumber,
		PhotoURL:         deref(artist.PhotoUrl),
		PassportNumber:   deref(artist.PassportNumber),
		PassportPhotoURL: deref(artist.PassportPhotoUrl),
	}.Complete()
}

func artistSelfView(artist store.Artist, user store.User) ArtistSelfProfile {
	return ArtistSelfProfile{
		ID:               artist.ID.String(),
		UserID:           user.ID.String(),
		Email:            user.Email,
		Handle:           user.Handle,
		FirstName:        artist.FirstName,
		LastName:         artist.LastName,
		ArtistName:       artist.ArtistName,
		Bio:              deref(artist.Bio),
		Nationality:      deref(artist.Nationality),
		Address:          deref(artist.Address),
		Province:         deref(artist.Province),
		City:             deref(artist.City),
		District:         deref(artist.District),
		WhatsApp:         deref(artist.Whatsapp),
		InstagramHandle:  deref(artist.InstagramHandle),
		TwitterHandle:    deref(artist.TwitterHandle),
		WebsiteURL:       deref(artist.WebsiteUrl),
		PhotoURL:         deref(artist.PhotoUrl),
		PassportNumber:   deref(artist.PassportNumber),
		PassportPhotoURL: deref(artist.PassportPhotoUrl),
		Reviews:          []ArtistReviewSelf{},
	}
}

func stockItemView(row store.EventStockItem) StockItemView {
	return StockItemView{
		ID:          row.ID.String(),
		Category:    row.Category,
		SubCategory: row.SubCategory,
		ItemName:    row.ItemName,
		Variant:     row.Variant,
		Quantity:    row.Quantity,
		Price:       row.Price,
		SKU:         row.Sku,
		Description: row.Description,
		HasPhoto:    strings.TrimSpace(row.PhotoUrl) != "",
	}
}

func cleanStockItem(in StockItemInput) (StockItemInput, error) {
	clean, err := cleanStockText(in)
	if err != nil {
		return StockItemInput{}, err
	}
	if clean.ItemName == "" {
		return StockItemInput{}, errStockName
	}
	if clean.Description == "" {
		return StockItemInput{}, errStockDescription
	}
	if len([]rune(clean.Description)) > stockDescriptionMax {
		return StockItemInput{}, errStockDescriptionLong
	}
	if clean.Quantity < 1 {
		return StockItemInput{}, errStockQuantity
	}
	if clean.Price <= 0 {
		return StockItemInput{}, errStockPrice
	}
	return clean, nil
}

func cleanStockText(in StockItemInput) (StockItemInput, error) {
	category, err := cleanPortalText(in.Category, portalStockNameMax, true, "category is required")
	if err != nil {
		return StockItemInput{}, err
	}
	sub, err := cleanPortalText(in.SubCategory, portalStockNameMax, true, "subCategory is required")
	if err != nil {
		return StockItemInput{}, err
	}
	name, err := cleanPortalText(in.ItemName, portalStockNameMax, false, "")
	if err != nil {
		return StockItemInput{}, err
	}
	variant, err := cleanPortalText(in.Variant, portalStockNameMax, false, "")
	if err != nil {
		return StockItemInput{}, err
	}
	desc := strings.TrimSpace(in.Description)
	if hasControl(desc) {
		return StockItemInput{}, errField("invalid characters")
	}
	in.Category = category
	in.SubCategory = sub
	in.ItemName = name
	in.Variant = variant
	in.SKU = strings.TrimSpace(in.SKU)
	in.Description = desc
	return in, nil
}
