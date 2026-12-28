package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalWarehouseHandler struct {
	svc *service.PortalService
}

func NewPortalWarehouseHandler(svc *service.PortalService) *PortalWarehouseHandler {
	return &PortalWarehouseHandler{svc: svc}
}

type whRequest struct {
	w    http.ResponseWriter
	r    *http.Request
	svc  *service.PortalService
	meta service.WarehouseMeta
}

func (h *PortalWarehouseHandler) handle(fn func(*whRequest) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, err := portalActor(r)
		if err != nil {
			writeError(w, err)
			return
		}
		if h.svc == nil {
			writeError(w, domain.ErrUnavailable)
			return
		}
		reqID, ip := reqMeta(r)
		c := &whRequest{w: w, r: r, svc: h.svc, meta: service.WarehouseMeta{Actor: actor, RequestID: reqID, IP: ip}}
		if err := fn(c); err != nil {
			writeError(w, err)
		}
	}
}

func (c *whRequest) ctx() context.Context {
	return c.r.Context()
}

func (c *whRequest) id(name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(c.r, name))
	if err != nil {
		return uuid.Nil, domain.ErrNotFound
	}
	return id, nil
}

func whRespond[T any](c *whRequest, status int, v T, err error) error {
	if err != nil {
		return err
	}
	writeJSON(c.w, status, v)
	return nil
}

func whOK(c *whRequest, err error) error {
	return whRespond(c, http.StatusOK, service.WarehouseOK{OK: true}, err)
}

func whBody[T any](c *whRequest) (T, error) {
	var in T
	if err := decode(c.r, &in); err != nil {
		return in, errBadJSON()
	}
	return in, nil
}

func (c *whRequest) filter() (service.WarehouseFilter, error) {
	page, err := requestPage(c.r)
	if err != nil {
		return service.WarehouseFilter{}, err
	}
	q := c.r.URL.Query()
	f := service.WarehouseFilter{
		Page: page, Q: strings.TrimSpace(q.Get("q")), Filter: q.Get("filter"),
		Kind: q.Get("kind"), Quarter: q.Get("quarter"),
	}
	if strings.ContainsRune(f.Q, 0) {
		return f, newVal("invalid q")
	}
	if f.ArtistID, err = optionalQueryUUID(q.Get("artistId"), "artistId"); err != nil {
		return f, err
	}
	f.PlaceID, err = optionalQueryUUID(q.Get("placeId"), "placeId")
	return f, err
}

func whList[T any](c *whRequest, fn func(service.WarehouseFilter) (service.WarehousePage[T], error)) error {
	f, err := c.filter()
	if err != nil {
		return err
	}
	page, err := fn(f)
	if err != nil {
		return err
	}
	if page.Items == nil {
		page.Items = []T{}
	}
	writeJSON(c.w, http.StatusOK, itemPage[T]{Items: page.Items, Total: page.Total})
	return nil
}

func (h *PortalWarehouseHandler) Artists() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		return whList(c, func(f service.WarehouseFilter) (service.WarehousePage[service.WarehouseArtist], error) {
			return c.svc.ListWarehouseArtists(c.ctx(), c.meta.Actor, f)
		})
	})
}

func (h *PortalWarehouseHandler) Events() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		return whList(c, func(f service.WarehouseFilter) (service.WarehousePage[service.WarehouseEvent], error) {
			return c.svc.ListWarehouseEvents(c.ctx(), c.meta.Actor, f)
		})
	})
}

func (h *PortalWarehouseHandler) Products() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		return whList(c, func(f service.WarehouseFilter) (service.WarehousePage[service.WarehouseProduct], error) {
			return c.svc.ListWarehouseProducts(c.ctx(), c.meta.Actor, f)
		})
	})
}

func (h *PortalWarehouseHandler) Places() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		return whList(c, func(f service.WarehouseFilter) (service.WarehousePage[service.WarehousePlace], error) {
			return c.svc.ListWarehousePlaces(c.ctx(), c.meta.Actor, f)
		})
	})
}

func (h *PortalWarehouseHandler) Statements() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		return whList(c, func(f service.WarehouseFilter) (service.WarehousePage[service.WarehouseStatement], error) {
			return c.svc.ListWarehouseStatements(c.ctx(), c.meta.Actor, f)
		})
	})
}

func (h *PortalWarehouseHandler) Moves() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		id, err := c.id("id")
		if err != nil {
			return err
		}
		return whList(c, func(f service.WarehouseFilter) (service.WarehousePage[service.WarehouseMove], error) {
			return c.svc.ListWarehouseMoves(c.ctx(), c.meta.Actor, id, f)
		})
	})
}

func (h *PortalWarehouseHandler) Place() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		id, err := c.id("id")
		if err != nil {
			return err
		}
		v, err := c.svc.GetWarehousePlace(c.ctx(), c.meta.Actor, id)
		return whRespond(c, http.StatusOK, v, err)
	})
}

func (h *PortalWarehouseHandler) CreateProduct() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		in, err := whBody[service.WarehouseProductInput](c)
		if err != nil {
			return err
		}
		v, err := c.svc.CreateWarehouseProduct(c.ctx(), c.meta, in)
		return whRespond(c, http.StatusCreated, v, err)
	})
}

func (h *PortalWarehouseHandler) ImportProducts() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		in, err := whBody[service.WarehouseProductImportInput](c)
		if err != nil {
			return err
		}
		v, err := c.svc.ImportWarehouseProducts(c.ctx(), c.meta, in)
		return whRespond(c, http.StatusCreated, v, err)
	})
}

func (h *PortalWarehouseHandler) CreatePlace() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		in, err := whBody[service.WarehousePlaceInput](c)
		if err != nil {
			return err
		}
		v, err := c.svc.CreateWarehousePlace(c.ctx(), c.meta, in)
		return whRespond(c, http.StatusCreated, v, err)
	})
}

// whWrite decodes a body and applies a write to the {id} in the path.
func whWrite[T any](h *PortalWarehouseHandler, fn func(*whRequest, uuid.UUID, T) error) http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		id, err := c.id("id")
		if err != nil {
			return err
		}
		in, err := whBody[T](c)
		if err != nil {
			return err
		}
		return whOK(c, fn(c, id, in))
	})
}

func (h *PortalWarehouseHandler) UpdateProduct() http.HandlerFunc {
	return whWrite(h, func(c *whRequest, id uuid.UUID, in service.WarehousePriceInput) error {
		return c.svc.UpdateWarehouseProduct(c.ctx(), c.meta, id, in)
	})
}

func (h *PortalWarehouseHandler) CreateMove() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		id, err := c.id("id")
		if err != nil {
			return err
		}
		in, err := whBody[service.WarehouseMoveInput](c)
		if err != nil {
			return err
		}
		v, err := c.svc.RecordWarehouseMove(c.ctx(), c.meta, id, in)
		return whRespond(c, http.StatusOK, v, err)
	})
}

func (h *PortalWarehouseHandler) UpdatePlace() http.HandlerFunc {
	return whWrite(h, func(c *whRequest, id uuid.UUID, in service.WarehousePlaceInput) error {
		return c.svc.UpdateWarehousePlace(c.ctx(), c.meta, id, in)
	})
}

type whReasonBody struct {
	Reason string `json:"reason"`
}

func (h *PortalWarehouseHandler) DeletePlace() http.HandlerFunc {
	return whWrite(h, func(c *whRequest, id uuid.UUID, in whReasonBody) error {
		return c.svc.DeleteWarehousePlace(c.ctx(), c.meta, id, in.Reason)
	})
}

func (h *PortalWarehouseHandler) Plan() http.HandlerFunc {
	return whWrite(h, func(c *whRequest, id uuid.UUID, in service.WarehousePlanInput) error {
		product, err := c.id("productId")
		if err != nil {
			return err
		}
		return c.svc.PlanWarehouseProduct(c.ctx(), c.meta, id, product, in)
	})
}

func (h *PortalWarehouseHandler) Send() http.HandlerFunc {
	return whWrite(h, func(c *whRequest, id uuid.UUID, in service.WarehouseSendInput) error {
		return c.svc.SendWarehouseStock(c.ctx(), c.meta, id, in)
	})
}

func (h *PortalWarehouseHandler) Sales() http.HandlerFunc {
	return whWrite(h, func(c *whRequest, id uuid.UUID, in service.WarehouseSalesInput) error {
		return c.svc.SaveWarehouseSales(c.ctx(), c.meta, id, in)
	})
}

func (h *PortalWarehouseHandler) Close() http.HandlerFunc {
	return whWrite(h, func(c *whRequest, id uuid.UUID, in service.WarehouseCloseInput) error {
		return c.svc.CloseWarehousePlace(c.ctx(), c.meta, id, in)
	})
}

func (h *PortalWarehouseHandler) Consent() http.HandlerFunc {
	return whWrite(h, func(c *whRequest, id uuid.UUID, in service.WarehouseConsentInput) error {
		return c.svc.RetryWarehouseConsent(c.ctx(), c.meta, id, in)
	})
}

func (h *PortalWarehouseHandler) Preview() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		c.w.Header().Set("Cache-Control", "no-store")
		q := c.r.URL.Query()
		v, err := c.svc.PreviewWarehouseStatement(c.ctx(), c.meta.Actor, q.Get("artistId"), q.Get("quarter"))
		return whRespond(c, http.StatusOK, v, err)
	})
}

func (h *PortalWarehouseHandler) Publish() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		in, err := whBody[service.WarehousePublishInput](c)
		if err != nil {
			return err
		}
		v, err := c.svc.PublishWarehouseStatement(c.ctx(), c.meta, in)
		return whRespond(c, http.StatusCreated, v, err)
	})
}

func (h *PortalWarehouseHandler) Statement() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		c.w.Header().Set("Cache-Control", "no-store")
		id, err := c.id("id")
		if err != nil {
			return err
		}
		v, err := c.svc.GetWarehouseStatement(c.ctx(), c.meta.Actor, id)
		return whRespond(c, http.StatusOK, v, err)
	})
}

func (h *PortalWarehouseHandler) Pay() http.HandlerFunc {
	return whWrite(h, func(c *whRequest, id uuid.UUID, in service.WarehousePayInput) error {
		return c.svc.PayWarehouseStatement(c.ctx(), c.meta, id, in)
	})
}

func (h *PortalWarehouseHandler) ArtistConsignment() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		v, err := c.svc.GetArtistConsignment(c.ctx(), c.meta.Actor)
		return whRespond(c, http.StatusOK, v, err)
	})
}

func (h *PortalWarehouseHandler) ArtistDecision() http.HandlerFunc {
	return whWrite(h, func(c *whRequest, id uuid.UUID, in service.WarehouseDecisionInput) error {
		return c.svc.DecideWarehouseConsent(c.ctx(), c.meta, id, in)
	})
}

type whAcknowledgeBody struct{}

func (h *PortalWarehouseHandler) ArtistAcknowledge() http.HandlerFunc {
	return h.handle(func(c *whRequest) error {
		id, err := c.id("id")
		if err != nil {
			return err
		}
		defer func() { _ = c.r.Body.Close() }()
		var in whAcknowledgeBody
		err = json.NewDecoder(http.MaxBytesReader(c.w, c.r.Body, jsonBodyMax)).Decode(&in)
		if err != nil && !errors.Is(err, io.EOF) {
			return errBadJSON()
		}
		return whOK(c, c.svc.AcknowledgeWarehouseStatement(c.ctx(), c.meta, id))
	})
}
