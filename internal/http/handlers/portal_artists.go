package handlers

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type artistPatchBody struct {
	Reason               string    `json:"reason"`
	ParticipatedEventIds *[]string `json:"participatedEventIds"`
	FirstName            *string   `json:"firstName"`
	LastName             *string   `json:"lastName"`
	ArtistName           *string   `json:"artistName"`
	Bio                  *string   `json:"bio"`
	Nationality          *string   `json:"nationality"`
	Address              *string   `json:"address"`
	Province             *string   `json:"province"`
	City                 *string   `json:"city"`
	District             *string   `json:"district"`
	WhatsApp             *string   `json:"whatsapp"`
	InstagramHandle      *string   `json:"instagramHandle"`
	TwitterHandle        *string   `json:"twitterHandle"`
	WebsiteURL           *string   `json:"websiteUrl"`
	PassportNumber       *string   `json:"passportNumber"`
	BankName             *string   `json:"bankName"`
	Currency             *string   `json:"currency"`
	BankAddress          *string   `json:"bankAddress"`
	AccountHolder        *string   `json:"accountHolder"`
	AccountNumber        *string   `json:"accountNumber"`
	SwiftCode            *string   `json:"swiftCode"`
	IBAN                 *string   `json:"iban"`
	RoutingNumber        *string   `json:"routingNumber"`
	BranchCode           *string   `json:"branchCode"`
}

func artistPatchHasBanking(body artistPatchBody) bool {
	return anyStringSet(
		body.BankName, body.Currency, body.BankAddress, body.AccountHolder,
		body.AccountNumber, body.SwiftCode, body.IBAN, body.RoutingNumber, body.BranchCode,
	)
}

func artistPatchHasProfile(body artistPatchBody) bool {
	return anyStringSet(
		body.FirstName, body.LastName, body.ArtistName, body.Bio, body.Nationality,
		body.Address, body.Province, body.City, body.District, body.WhatsApp,
		body.InstagramHandle, body.TwitterHandle, body.WebsiteURL, body.PassportNumber,
	)
}

func anyStringSet(values ...*string) bool {
	for _, value := range values {
		if value != nil {
			return true
		}
	}
	return false
}

func artistPatchEventIDs(raw *[]string) (*[]uuid.UUID, error) {
	if raw == nil {
		return nil, nil
	}
	ids, err := parseUUIDs(*raw)
	if err != nil {
		return nil, err
	}
	return &ids, nil
}

type PortalArtistsHandler struct {
	svc *service.PortalService
}

func NewPortalArtistsHandler(svc *service.PortalService) *PortalArtistsHandler {
	return &PortalArtistsHandler{svc: svc}
}

func (h *PortalArtistsHandler) List(w http.ResponseWriter, r *http.Request) {
	portalList(w, r, h.svc, requestPage, (*service.PortalService).ListArtists)
}

func (h *PortalArtistsHandler) Get(w http.ResponseWriter, r *http.Request) {
	portalGet(w, r, h.svc, (*service.PortalService).GetArtist)
}

func (h *PortalArtistsHandler) GetProfilePhoto(w http.ResponseWriter, r *http.Request) {
	h.getPhoto(w, r, "profile")
}

func (h *PortalArtistsHandler) GetPassportPhoto(w http.ResponseWriter, r *http.Request) {
	h.getPhoto(w, r, "passport")
}

func (h *PortalArtistsHandler) getPhoto(w http.ResponseWriter, r *http.Request, kind string) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	file, err := h.svc.ArtistPhoto(r.Context(), id, kind)
	if err != nil {
		writeError(w, err)
		return
	}
	writePhoto(w, file.ContentType, file.Body)
}

func (h *PortalArtistsHandler) Patch(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var body artistPatchBody
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	eventIDs, err := artistPatchEventIDs(body.ParticipatedEventIds)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.PatchArtist(r.Context(), actor, id, service.PatchArtistInput{
		Reason:               body.Reason,
		ParticipatedEventIDs: eventIDs,
		HasProfile:           artistPatchHasProfile(body),
		HasBanking:           artistPatchHasBanking(body),
		Profile: service.PatchArtistSelfInput{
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
		},
	}, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}
