package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/http/handlers"
	mw "github.com/sakid00/enmasse-be/internal/http/middleware"
	"github.com/sakid00/enmasse-be/internal/service"
)

// portalFeaturePrefixes gates every route under the prefix. A new feature adds one line.
var portalFeaturePrefixes = []mw.FeaturePrefix{
	{Prefix: "/vendors", Key: service.FeatureVendor},
	{Prefix: "/warehouse", Key: service.FeatureWarehouse},
	{Prefix: "/artist/consignment", Key: service.FeatureWarehouse},
}

type RouterOptions struct {
	CORSOrigins      string
	JWTAccessSecret  string
	JWTIssuer        string
	JWTServiceSecret string
}

func NewRouter(authSvc *service.AuthService, portalSvc *service.PortalService, opts RouterOptions) http.Handler {
	r := chi.NewRouter()
	r.Use(chiMiddleware.RequestID)
	r.Use(chiMiddleware.RealIP)
	r.Use(chiMiddleware.Logger)
	r.Use(chiMiddleware.Recoverer)
	r.Use(mw.CORS(opts.CORSOrigins))

	authH := handlers.NewAuthHandler(authSvc)
	meH := handlers.NewMeHandler(authSvc)
	intH := handlers.NewInternalHandler(authSvc)
	portalAuth := handlers.NewPortalAuthHandler(portalSvc)
	portalPassword := handlers.NewPortalPasswordHandler(portalSvc)
	portalProfile := handlers.NewPortalProfileHandler(portalSvc)
	portalFlags := handlers.NewPortalFeatureFlagsHandler(portalSvc)
	portalUsers := handlers.NewPortalUsersHandler(portalSvc)
	portalRoles := handlers.NewPortalRolesHandler(portalSvc)
	portalPerms := handlers.NewPortalPermissionsHandler(portalSvc)
	portalLogs := handlers.NewPortalActivityHandler(portalSvc)
	portalArtists := handlers.NewPortalArtistsHandler(portalSvc)
	portalVendors := handlers.NewPortalVendorsHandler(portalSvc)
	portalEvents := handlers.NewPortalEventsHandler(portalSvc)
	portalCurators := handlers.NewPortalCuratorsHandler(portalSvc)
	portalArtistSelf := handlers.NewPortalArtistSelfHandler(portalSvc)
	portalTickets := handlers.NewPortalIssueTicketsHandler(portalSvc)

	r.Get("/health", handlers.Health)

	r.Route("/v1", func(r chi.Router) {
		r.Route("/auth", func(r chi.Router) {
			r.With(handlers.RateLimit(30, time.Minute)).Get("/password-key", authH.PasswordKey)
			r.With(handlers.RateLimit(10, 10*time.Minute)).Post("/register/artist", authH.RegisterArtist)
			r.With(handlers.RateLimit(10, 10*time.Minute)).Post("/register/vendor", authH.RegisterVendor)
			r.With(handlers.RateLimit(10, 10*time.Minute)).Post("/email/status", authH.EmailStatus)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/login", authH.Login)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/claim", authH.Claim)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/password/claim", authH.ClaimPassword)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/password/set", authH.SetPassword)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/password/forgot", authH.ForgotPassword)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/password/reset", authH.ResetPassword)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/otp/resend", authH.ResendOTP)
			r.With(handlers.RateLimit(10, 10*time.Minute)).Post("/otp/verify", authH.VerifyOTP)
			r.With(mw.HumanAuth(opts.JWTAccessSecret, opts.JWTIssuer)).Post("/password/change", authH.ChangePassword)
			r.With(handlers.RateLimit(5, 10*time.Minute), mw.HumanAuth(opts.JWTAccessSecret, opts.JWTIssuer)).Post("/email/verify/send", authH.SendVerifyEmail)
			r.With(handlers.RateLimit(10, 10*time.Minute), mw.HumanAuth(opts.JWTAccessSecret, opts.JWTIssuer)).Post("/email/verify", authH.VerifyEmail)
		})

		r.Route("/me", func(r chi.Router) {
			r.Use(mw.HumanAuth(opts.JWTAccessSecret, opts.JWTIssuer))
			r.Get("/profile", meH.Get)
			r.Patch("/profile", meH.Patch)
		})

		r.Route("/internal", func(r chi.Router) {
			r.Use(mw.ServiceAuth(opts.JWTServiceSecret))
			r.Get("/profile-status/{id}", intH.ProfileStatus)
			r.Get("/artists/{id}", intH.Artist)
			r.Get("/vendors/{id}", intH.Vendor)
		})

		r.Route("/portal", func(r chi.Router) {
			r.With(handlers.RateLimit(30, time.Minute)).Get("/password-key", portalAuth.PasswordKey)
			r.With(handlers.RateLimit(10, 10*time.Minute)).Post("/email/status", portalAuth.EmailStatus)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/login", portalAuth.Login)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/password/set", portalAuth.SetPassword)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/password/forgot", portalAuth.ForgotPassword)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/password/reset", portalAuth.ResetPassword)
			r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/otp/resend", portalAuth.ResendOTP)
			r.Group(func(r chi.Router) {
				r.Use(mw.PortalJWT(opts.JWTAccessSecret, opts.JWTIssuer))
				var loader mw.PortalLoader
				if portalSvc != nil {
					loader = portalSvc
				}
				r.With(handlers.RequirePortalVersion, mw.PortalIdentity(loader)).Get("/feature-flags", portalFlags.Get)
				r.Group(func(r chi.Router) {
					r.Use(mw.PortalIdentity(loader))
					var portalGate mw.FeatureGate
					if portalSvc != nil {
						portalGate = portalSvc
					}
					r.Use(mw.GateFeatures(portalGate, portalFeaturePrefixes))
					r.Get("/profile", portalProfile.Get)
					r.Patch("/profile", portalProfile.Patch)
					r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/otp/send", portalAuth.SendOTP)
					r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/password/change/start", portalPassword.StartChange)
					r.With(handlers.RateLimit(5, 10*time.Minute)).Post("/password/change", portalPassword.Change)

					r.With(mw.RequirePermission(domain.PermUsersView)).Get("/users", portalUsers.List)
					r.With(
						handlers.RateLimit(10, 10*time.Minute),
						mw.RequirePermission(domain.PermUsersCreate),
					).Post("/users", portalUsers.Create)
					r.With(mw.RequirePermission(domain.PermUsersView)).Get("/users/{id}", portalUsers.Get)
					r.With(mw.RequirePermission(domain.PermUsersUpdate)).Patch("/users/{id}", portalUsers.Patch)
					r.With(mw.RequirePermission(domain.PermUsersDelete)).Delete("/users/{id}", portalUsers.Delete)
					r.With(mw.RequirePermission(domain.PermRolesView)).Get("/users/{id}/roles", portalUsers.ListRoles)
					r.With(mw.RequirePermission(domain.PermUsersUpdate)).Put("/users/{id}/roles", portalUsers.ReplaceRoles)

					r.With(mw.RequirePermission(domain.PermRolesView)).Get("/roles", portalRoles.List)
					r.With(mw.RequirePermission(domain.PermRolesCreate)).Post("/roles", portalRoles.Create)
					r.With(mw.RequirePermission(domain.PermRolesView)).Get("/roles/{id}", portalRoles.Get)
					r.With(mw.RequirePermission(domain.PermRolesUpdate)).Patch("/roles/{id}", portalRoles.Patch)
					r.With(mw.RequirePermission(domain.PermRolesDelete)).Delete("/roles/{id}", portalRoles.Delete)
					r.With(mw.RequirePermission(domain.PermRolesUpdate)).Put("/roles/{id}/permissions", portalRoles.ReplacePermissions)

					r.With(mw.RequirePermission(domain.PermPermissionsView)).Get("/permissions", portalPerms.List)
					r.With(mw.RequirePermission(domain.PermPermissionsCreate)).Post("/permissions", portalPerms.Create)
					r.With(mw.RequirePermission(domain.PermPermissionsView)).Get("/permissions/{id}", portalPerms.Get)
					r.With(mw.RequirePermission(domain.PermPermissionsUpdate)).Patch("/permissions/{id}", portalPerms.Patch)
					r.With(mw.RequirePermission(domain.PermPermissionsDelete)).Delete("/permissions/{id}", portalPerms.Delete)

					r.With(mw.RequireAdmin).Get("/activity-logs", portalLogs.List)

					r.With(mw.RequirePermission(domain.PermEventListView)).Get("/event-list", portalEvents.List)
					r.With(mw.RequireInternal).Get("/event-groups", portalEvents.Groups)
					r.With(mw.RequirePermission(domain.PermEventListCreate)).Post("/event-list", portalEvents.Create)
					r.With(mw.RequireInternal).Get("/event-list/{id}", portalEvents.Get)
					r.With(mw.RequireInternal).Get("/event-list/{id}/overview", portalEvents.Overview)
					r.With(mw.RequireInternal).Get("/event-list/{id}/open-call", portalEvents.OpenCall)
					r.With(mw.RequireInternal).Get("/event-list/{id}/open-call/{applicationId}/application", portalEvents.OpenCallApplication)
					r.With(mw.RequireInternal).Get("/event-list/{id}/registered-artists", portalEvents.RegisteredArtists)
					r.With(mw.RequireInternal).Get("/event-list/{id}/registered-artists/{artistId}/profile-photo", portalEvents.RegisteredArtistPhoto)
					r.With(mw.RequirePermission(domain.PermCuratorsView)).Get("/event-list/{id}/curators", portalCurators.ListForEvent)
					r.With(mw.RequirePermission(domain.PermCuratorsUpdate)).Put("/event-list/{id}/curators", portalCurators.ReplaceForEvent)
					r.With(mw.RequireAnyPermission(domain.PermCurationVotesView, domain.PermCurationVotesCreate, domain.PermCurationVotesUpdate)).Get("/event-list/{id}/curation", portalCurators.Board)
					r.With(mw.RequireAnyPermission(domain.PermCurationVotesView, domain.PermCurationVotesCreate, domain.PermCurationVotesUpdate)).Get("/event-list/{id}/curation/{artistId}/profile-photo", portalCurators.CandidatePhoto)
					r.With(mw.RequireAnyPermission(domain.PermCurationVotesView, domain.PermCurationVotesCreate, domain.PermCurationVotesUpdate)).Get("/event-list/{id}/curation/{applicationId}/application", portalCurators.CandidateApplication)
					r.With(mw.RequireAnyPermission(domain.PermCurationVotesCreate, domain.PermCurationVotesUpdate)).Post("/event-list/{id}/curation-votes", portalCurators.Toggle)
					r.With(mw.RequireInternal).Get("/event-list/{id}/curation-shortlist", portalCurators.Shortlist)
					r.With(mw.RequireInternal).Post("/event-list/{id}/curation-shortlist", portalCurators.Confirm)
					r.With(mw.RequireInternal).Get("/event-list/{id}/onboarding-shortlist", portalCurators.OnboardingShortlist)
					r.With(mw.RequireInternal).Post("/event-list/{id}/onboarding-shortlist", portalCurators.ConfirmOnboarding)
					r.With(mw.RequireInternal).Get("/event-list/{id}/artists", portalEvents.Artists)
					r.With(mw.RequireInternal).Get("/event-list/{id}/artists/{artistId}", portalEvents.Artist)
					r.With(mw.RequireInternal).Get("/event-list/{id}/artists/{artistId}/products/{productId}/photo", portalEvents.ArtistProductPhoto)
					r.With(mw.RequireInternal).Get("/event-list/{id}/trading-terms", portalEvents.GetTradingTerms)
					r.With(mw.RequireInternal).Put("/event-list/{id}/trading-terms", portalEvents.PutTradingTerms)
					r.With(mw.RequireInternal).Get("/event-list/{id}/staff", portalEvents.Staff)
					r.With(mw.RequireInternal).Put("/event-list/{id}/staff", portalEvents.ReplaceStaff)
					r.With(mw.RequireInternal).Get("/event-list/{id}/artists/{artistId}/review", portalEvents.ArtistReview)
					r.With(mw.RequireInternal).Post("/event-list/{id}/artists/{artistId}/review/accept", portalEvents.AcceptArtistReview)
					r.With(mw.RequireInternal).Post("/event-list/{id}/artists/{artistId}/review/send-back", portalEvents.SendBackArtistReview)
					r.With(mw.RequireInternal).Get("/event-list/{id}/artists/{artistId}/review/photo", portalEvents.ArtistReviewPhoto)
					r.With(mw.RequireInternal).Get("/issue-tickets", portalTickets.List)
					r.With(mw.RequireInternal).Get("/issue-tickets/{id}", portalTickets.Get)
					r.With(mw.RequireInternal).Post("/issue-tickets/{id}/fix", portalTickets.Fix)
					r.With(mw.RequireInternal).Post("/issue-tickets/{id}/escalate", portalTickets.Escalate)
					r.With(mw.RequirePermission(domain.PermCurationVotesView)).Get("/curator-events", portalCurators.Events)
					r.With(mw.RequireInternal).Patch("/event-list/{id}", portalEvents.Patch)
					r.With(mw.RequireInternal).Patch("/event-list/{id}/details", portalEvents.PatchDetails)
					r.With(mw.RequireInternal).Post("/event-list/{id}/phase-complete", portalEvents.CompletePhase)
					r.With(mw.RequirePermission(domain.PermEventListDelete)).Delete("/event-list/{id}", portalEvents.Delete)

					r.With(mw.RequirePermission(domain.PermCuratorsView)).Get("/curators", portalCurators.List)
					r.With(mw.RequirePermission(domain.PermCuratorsCreate)).Post("/curators", portalCurators.Create)
					r.With(mw.RequirePermission(domain.PermCuratorsView)).Get("/curators/{id}", portalCurators.Get)
					r.With(mw.RequirePermission(domain.PermCuratorsUpdate)).Patch("/curators/{id}", portalCurators.Patch)
					r.With(mw.RequirePermission(domain.PermCuratorsDelete)).Delete("/curators/{id}", portalCurators.Delete)

					r.With(mw.RequirePermission(domain.PermArtistsView)).Get("/artists", portalArtists.List)
					r.With(mw.RequirePermission(domain.PermArtistsView)).Get("/artists/{id}", portalArtists.Get)
					r.With(mw.RequirePermission(domain.PermArtistsView)).Get("/artists/{id}/profile-photo", portalArtists.GetProfilePhoto)
					r.With(mw.RequirePermission(domain.PermArtistsView)).Get("/artists/{id}/passport-photo", portalArtists.GetPassportPhoto)
					r.With(mw.RequirePermission(domain.PermArtistsUpdate)).Patch("/artists/{id}", portalArtists.Patch)

					r.With(mw.RequirePermission(domain.PermVendorsView)).Get("/vendors", portalVendors.List)
					r.With(mw.RequirePermission(domain.PermVendorsView)).Get("/vendors/{id}", portalVendors.Get)
					r.With(mw.RequirePermission(domain.PermVendorsUpdate)).Post("/vendors/{id}/publish", portalVendors.Publish)
					r.With(mw.RequirePermission(domain.PermVendorsUpdate)).Post("/vendors/{id}/withdraw", portalVendors.Withdraw)

					mountWarehouse(r, handlers.NewPortalWarehouseHandler(portalSvc))

					r.With(mw.RequireArtist).Get("/artist/profile", portalArtistSelf.Profile)
					r.With(mw.RequireArtist).Patch("/artist/profile", portalArtistSelf.PatchProfile)
					r.With(mw.RequireArtist).Put("/artist/profile-photo", portalArtistSelf.PutProfilePhoto)
					r.With(mw.RequireArtist).Get("/artist/profile-photo", portalArtistSelf.GetProfilePhoto)
					r.With(mw.RequireArtist).Put("/artist/passport-photo", portalArtistSelf.PutPassportPhoto)
					r.With(mw.RequireArtist).Get("/artist/passport-photo", portalArtistSelf.GetPassportPhoto)
					r.With(mw.RequireArtist).Get("/artist/banking", portalArtistSelf.Banking)
					r.With(mw.RequireArtist).Put("/artist/banking", portalArtistSelf.PutBanking)
					r.With(mw.RequireArtist).Get("/artist/events", portalArtistSelf.Events)
					r.With(mw.RequireArtist).Get("/artist/events/{eventId}/products", portalArtistSelf.Products)
					r.With(mw.RequireArtist).Post("/artist/events/{eventId}/products", portalArtistSelf.CreateProduct)
					r.With(mw.RequireArtist).Patch("/artist/events/{eventId}/products/{productId}", portalArtistSelf.PatchProduct)
					r.With(mw.RequireArtist).Delete("/artist/events/{eventId}/products/{productId}", portalArtistSelf.DeleteProduct)
					r.With(mw.RequireArtist).Put("/artist/events/{eventId}/products/{productId}/photo", portalArtistSelf.PutProductPhoto)
					r.With(mw.RequireArtist).Get("/artist/events/{eventId}/products/{productId}/photo", portalArtistSelf.GetProductPhoto)
					r.With(mw.RequireArtist).Get("/artist/events/{eventId}/trading-terms", portalArtistSelf.GetTradingTerms)
					r.With(mw.RequireArtist).Post("/artist/events/{eventId}/trading-terms/agree", portalArtistSelf.AgreeTradingTerms)
					r.With(mw.RequireArtist).Get("/artist/events/{eventId}/tickets", portalArtistSelf.Tickets)
					r.With(mw.RequireArtist).Post("/artist/events/{eventId}/tickets", portalArtistSelf.CreateTicket)
					r.With(mw.RequireArtist).Get("/artist/events/{eventId}/tickets/{ticketId}", portalArtistSelf.Ticket)
					r.With(mw.RequireArtist).Get("/artist/events/{eventId}/feedback", portalArtistSelf.Feedback)
					r.With(mw.RequireArtist).Post("/artist/events/{eventId}/feedback/{feedbackId}/resolve", portalArtistSelf.ResolveFeedback)
				})
			})
		})
	})

	return r
}
