package handlers

import (
	"net/http"

	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalArtistSelfHandler struct {
	svc *service.PortalService
}

func NewPortalArtistSelfHandler(svc *service.PortalService) *PortalArtistSelfHandler {
	return &PortalArtistSelfHandler{svc: svc}
}

func (h *PortalArtistSelfHandler) Profile(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	item, err := h.svc.ArtistSelfProfile(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalArtistSelfHandler) PatchProfile(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	var body struct {
		FirstName       *string `json:"firstName"`
		LastName        *string `json:"lastName"`
		ArtistName      *string `json:"artistName"`
		Bio             *string `json:"bio"`
		Nationality     *string `json:"nationality"`
		Address         *string `json:"address"`
		Province        *string `json:"province"`
		City            *string `json:"city"`
		District        *string `json:"district"`
		WhatsApp        *string `json:"whatsapp"`
		InstagramHandle *string `json:"instagramHandle"`
		TwitterHandle   *string `json:"twitterHandle"`
		WebsiteURL      *string `json:"websiteUrl"`
		PassportNumber  *string `json:"passportNumber"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	item, err := h.svc.PatchArtistSelfProfile(r.Context(), actor, service.PatchArtistSelfInput{
		FirstName:       body.FirstName,
		LastName:        body.LastName,
		ArtistName:      body.ArtistName,
		Bio:             body.Bio,
		Nationality:     body.Nationality,
		Address:         body.Address,
		Province:        body.Province,
		City:            body.City,
		District:        body.District,
		WhatsApp:        body.WhatsApp,
		InstagramHandle: body.InstagramHandle,
		TwitterHandle:   body.TwitterHandle,
		WebsiteURL:      body.WebsiteURL,
		PassportNumber:  body.PassportNumber,
	}, chiMiddleware.GetReqID(r.Context()), remoteIP(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalArtistSelfHandler) Banking(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	item, err := h.svc.ArtistBanking(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalArtistSelfHandler) PutBanking(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	var body struct {
		BankName      string `json:"bankName"`
		Currency      string `json:"currency"`
		BankAddress   string `json:"bankAddress"`
		AccountHolder string `json:"accountHolder"`
		AccountNumber string `json:"accountNumber"`
		SwiftCode     string `json:"swiftCode"`
		IBAN          string `json:"iban"`
		RoutingNumber string `json:"routingNumber"`
		BranchCode    string `json:"branchCode"`
		Code          string `json:"code"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	item, err := h.svc.PutArtistBanking(r.Context(), actor, service.ArtistBankingInput{
		BankName:      body.BankName,
		Currency:      body.Currency,
		BankAddress:   body.BankAddress,
		AccountHolder: body.AccountHolder,
		AccountNumber: body.AccountNumber,
		SwiftCode:     body.SwiftCode,
		IBAN:          body.IBAN,
		RoutingNumber: body.RoutingNumber,
		BranchCode:    body.BranchCode,
		Code:          body.Code,
	}, chiMiddleware.GetReqID(r.Context()), remoteIP(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalArtistSelfHandler) Events(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	items, err := h.svc.ArtistEvents(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, itemList[service.ArtistEventView]{Items: items})
}

func (h *PortalArtistSelfHandler) Products(w http.ResponseWriter, r *http.Request) {
	actor, eventID, err := h.artistEvent(r)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := h.svc.ArtistProducts(r.Context(), actor, eventID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *PortalArtistSelfHandler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	actor, eventID, err := h.artistEvent(r)
	if err != nil {
		writeError(w, err)
		return
	}
	in, err := stockBody(r)
	if err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.CreateArtistProduct(r.Context(), actor, eventID, in, chiMiddleware.GetReqID(r.Context()), remoteIP(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalArtistSelfHandler) PatchProduct(w http.ResponseWriter, r *http.Request) {
	actor, eventID, err := h.artistEvent(r)
	if err != nil {
		writeError(w, err)
		return
	}
	productID, err := pathUUID(r, "productId")
	if err != nil {
		writeError(w, err)
		return
	}
	in, err := stockBody(r)
	if err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.PatchArtistProduct(r.Context(), actor, eventID, productID, in, chiMiddleware.GetReqID(r.Context()), remoteIP(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalArtistSelfHandler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	actor, eventID, err := h.artistEvent(r)
	if err != nil {
		writeError(w, err)
		return
	}
	productID, err := pathUUID(r, "productId")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.svc.DeleteArtistProduct(r.Context(), actor, eventID, productID, chiMiddleware.GetReqID(r.Context()), remoteIP(r)); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *PortalArtistSelfHandler) PutProductPhoto(w http.ResponseWriter, r *http.Request) {
	actor, eventID, productID, err := h.artistProduct(r)
	if err != nil {
		writeError(w, err)
		return
	}
	raw, err := readPhotoUpload(w, r)
	if err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.PutArtistProductPhoto(r.Context(), actor, eventID, productID, raw, chiMiddleware.GetReqID(r.Context()), remoteIP(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalArtistSelfHandler) GetProductPhoto(w http.ResponseWriter, r *http.Request) {
	actor, eventID, productID, err := h.artistProduct(r)
	if err != nil {
		writeError(w, err)
		return
	}
	file, err := h.svc.ArtistProductPhoto(r.Context(), actor, eventID, productID)
	if err != nil {
		writeError(w, err)
		return
	}
	writePhoto(w, file.ContentType, file.Body)
}

func (h *PortalArtistSelfHandler) GetTradingTerms(w http.ResponseWriter, r *http.Request) {
	actor, eventID, err := h.artistEvent(r)
	if err != nil {
		writeError(w, err)
		return
	}
	file, err := h.svc.ArtistTradingTerms(r.Context(), actor, eventID)
	if err != nil {
		writeError(w, err)
		return
	}
	writePDF(w, file.Body)
}

func (h *PortalArtistSelfHandler) AgreeTradingTerms(w http.ResponseWriter, r *http.Request) {
	actor, eventID, err := h.artistEvent(r)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := h.svc.AgreeArtistTradingTerms(r.Context(), actor, eventID, chiMiddleware.GetReqID(r.Context()), remoteIP(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *PortalArtistSelfHandler) artistProduct(r *http.Request) (domain.PortalPrincipal, uuid.UUID, uuid.UUID, error) {
	actor, eventID, err := h.artistEvent(r)
	if err != nil {
		return domain.PortalPrincipal{}, uuid.Nil, uuid.Nil, err
	}
	productID, err := pathUUID(r, "productId")
	if err != nil {
		return domain.PortalPrincipal{}, uuid.Nil, uuid.Nil, err
	}
	return actor, eventID, productID, nil
}

func (h *PortalArtistSelfHandler) PutProfilePhoto(w http.ResponseWriter, r *http.Request) {
	h.putPhoto(w, r, "profile")
}

func (h *PortalArtistSelfHandler) PutPassportPhoto(w http.ResponseWriter, r *http.Request) {
	h.putPhoto(w, r, "passport")
}

func (h *PortalArtistSelfHandler) GetProfilePhoto(w http.ResponseWriter, r *http.Request) {
	h.getPhoto(w, r, "profile")
}

func (h *PortalArtistSelfHandler) GetPassportPhoto(w http.ResponseWriter, r *http.Request) {
	h.getPhoto(w, r, "passport")
}

func (h *PortalArtistSelfHandler) putPhoto(w http.ResponseWriter, r *http.Request, kind string) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	raw, err := readPhotoUpload(w, r)
	if err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.PutArtistSelfPhoto(r.Context(), actor, kind, raw, chiMiddleware.GetReqID(r.Context()), remoteIP(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalArtistSelfHandler) getPhoto(w http.ResponseWriter, r *http.Request, kind string) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	file, err := h.svc.ArtistSelfPhoto(r.Context(), actor, kind)
	if err != nil {
		writeError(w, err)
		return
	}
	writePhoto(w, file.ContentType, file.Body)
}

func (h *PortalArtistSelfHandler) artistEvent(r *http.Request) (domain.PortalPrincipal, uuid.UUID, error) {
	actor, err := portalActor(r)
	if err != nil {
		return domain.PortalPrincipal{}, uuid.Nil, err
	}
	if h.svc == nil {
		return domain.PortalPrincipal{}, uuid.Nil, domain.ErrUnavailable
	}
	eventID, err := pathUUID(r, "eventId")
	if err != nil {
		return domain.PortalPrincipal{}, uuid.Nil, err
	}
	return actor, eventID, nil
}

func stockBody(r *http.Request) (service.StockItemInput, error) {
	var body struct {
		Category    string `json:"category"`
		SubCategory string `json:"subCategory"`
		ItemName    string `json:"itemName"`
		Variant     string `json:"variant"`
		Quantity    int32  `json:"quantity"`
		Price       int32  `json:"price"`
		SKU         string `json:"sku"`
		Description string `json:"description"`
	}
	if err := decode(r, &body); err != nil {
		return service.StockItemInput{}, errBadJSON()
	}
	return service.StockItemInput{
		Category:    body.Category,
		SubCategory: body.SubCategory,
		ItemName:    body.ItemName,
		Variant:     body.Variant,
		Quantity:    body.Quantity,
		Price:       body.Price,
		SKU:         body.SKU,
		Description: body.Description,
	}, nil
}
