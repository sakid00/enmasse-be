package http

import (
	"github.com/go-chi/chi/v5"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/http/handlers"
	mw "github.com/sakid00/enmasse-be/internal/http/middleware"
)

func mountWarehouse(r chi.Router, h *handlers.PortalWarehouseHandler) {
	view := r.With(mw.RequirePermission(domain.PermWarehouseView))
	create := r.With(mw.RequirePermission(domain.PermWarehouseCreate))
	update := r.With(mw.RequirePermission(domain.PermWarehouseUpdate))
	finance := r.With(mw.RequirePermission(domain.PermConsignmentFinanceView))
	financeUpdate := r.With(mw.RequirePermission(domain.PermConsignmentFinanceUpdate))

	r.With(mw.RequireAnyPermission(domain.PermWarehouseView, domain.PermConsignmentFinanceView)).Get("/warehouse/artists", h.Artists())
	view.Get("/warehouse/events", h.Events())
	view.Get("/warehouse/products", h.Products())
	create.Post("/warehouse/products", h.CreateProduct())
	create.Post("/warehouse/products/import", h.ImportProducts())
	update.Patch("/warehouse/products/{id}", h.UpdateProduct())
	view.Get("/warehouse/products/{id}/moves", h.Moves())
	update.Post("/warehouse/products/{id}/moves", h.CreateMove())

	view.Get("/warehouse/places", h.Places())
	create.Post("/warehouse/places", h.CreatePlace())
	view.Get("/warehouse/places/{id}", h.Place())
	update.Patch("/warehouse/places/{id}", h.UpdatePlace())
	r.With(mw.RequirePermission(domain.PermWarehouseDelete)).Delete("/warehouse/places/{id}", h.DeletePlace())
	update.Put("/warehouse/places/{id}/plan/{productId}", h.Plan())
	update.Post("/warehouse/places/{id}/send", h.Send())
	update.Put("/warehouse/places/{id}/sales", h.Sales())
	update.Post("/warehouse/places/{id}/close", h.Close())
	update.Post("/warehouse/places/{id}/consent", h.Consent())

	finance.Get("/warehouse/statements", h.Statements())
	finance.Get("/warehouse/statements/preview", h.Preview())
	financeUpdate.Post("/warehouse/statements", h.Publish())
	finance.Get("/warehouse/statements/{id}", h.Statement())
	financeUpdate.Post("/warehouse/statements/{id}/pay", h.Pay())

	artist := r.With(mw.RequireArtist)
	artist.Get("/artist/consignment", h.ArtistConsignment())
	artist.Post("/artist/consignment/requests/{id}", h.ArtistDecision())
	artist.Post("/artist/consignment/statements/{id}/acknowledge", h.ArtistAcknowledge())
}
