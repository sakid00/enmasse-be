package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/config"
	"github.com/sakid00/enmasse-be/internal/datacrypt"
	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/jicaf"
	"github.com/sakid00/enmasse-be/internal/mail"
	"github.com/sakid00/enmasse-be/internal/massmaker"
	"github.com/sakid00/enmasse-be/internal/r2"
	"github.com/sakid00/enmasse-be/internal/store"
)

type PortalService struct {
	db    *store.DB
	cfg   *config.Config
	auth  *AuthService
	mail  mail.Mailer
	mm    *massmaker.Client
	jc    *jicaf.Client
	crypt *datacrypt.Box
	media *r2.Client
}

func NewPortalService(db *store.DB, cfg *config.Config, auth *AuthService, mailer mail.Mailer) *PortalService {
	s := &PortalService{db: db, cfg: cfg, auth: auth, mail: mailer}
	if cfg != nil && strings.TrimSpace(cfg.MassmakerAPIURL) != "" {
		s.mm = massmaker.New(cfg.MassmakerAPIURL, cfg.JWTServiceSecret)
	}
	if cfg != nil && strings.TrimSpace(cfg.JicafAPIURL) != "" {
		s.jc = jicaf.New(cfg.JicafAPIURL, cfg.JWTServiceSecret)
	}
	s.crypt = loadArtistCrypt(cfg)
	s.media = loadArtistMedia(cfg)
	return s
}

func loadArtistMedia(cfg *config.Config) *r2.Client {
	if cfg == nil {
		client, err := r2.New(context.Background(), r2.Config{})
		if err != nil {
			return &r2.Client{}
		}
		return client
	}
	client, err := r2.New(context.Background(), r2.Config{
		AccountID:       cfg.R2AccountID,
		AccessKeyID:     cfg.R2AccessKeyID,
		SecretAccessKey: cfg.R2SecretAccessKey,
		Bucket:          cfg.R2Bucket,
		Endpoint:        cfg.R2Endpoint,
		PublicBaseURL:   cfg.R2PublicBaseURL,
	})
	if err != nil {
		fallback, fallbackErr := r2.New(context.Background(), r2.Config{})
		if fallbackErr != nil {
			return &r2.Client{}
		}
		return fallback
	}
	return client
}

func loadArtistCrypt(cfg *config.Config) *datacrypt.Box {
	if cfg == nil {
		return nil
	}
	raw, err := cfg.ArtistDataKeyMaterial()
	if err != nil {
		return nil
	}
	box, err := datacrypt.New(raw, !cfg.IsProduction())
	if err != nil {
		return nil
	}
	return box
}

func (s *PortalService) LoadPortal(ctx context.Context, userID uuid.UUID) (*domain.PortalPrincipal, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	row, err := s.liveInternalByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	roles, perms, bypass, err := s.portalACL(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	return &domain.PortalPrincipal{
		UserID:         userID,
		UserInternalID: row.ID,
		Roles:          roles,
		Permissions:    perms,
		Bypass:         bypass,
	}, nil
}

func (s *PortalService) LoadArtist(ctx context.Context, userID uuid.UUID) (*domain.PortalPrincipal, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	user, err := s.db.Queries.GetUserByID(ctx, userID)
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrUnauthorized, "portal load artist user")
	}
	if user.Role != "artist" || user.PasswordHash == nil {
		return nil, domain.ErrUnauthorized
	}
	artist, err := s.db.Queries.GetArtistByUserID(ctx, user.ID)
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrUnauthorized, "portal load artist")
	}
	n, err := s.db.Queries.CountLiveEventArtistsByArtist(ctx, artist.ID)
	if err != nil {
		return nil, err
	}
	if n < 1 {
		return nil, domain.ErrUnauthorized
	}
	return &domain.PortalPrincipal{
		UserID:      user.ID,
		ArtistID:    artist.ID,
		Roles:       []string{"artist"},
		Permissions: []string{},
	}, nil
}

func (s *PortalService) LoadCurator(ctx context.Context, curatorID uuid.UUID) (*domain.PortalPrincipal, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	row, err := s.db.Queries.GetExternalCuratorAuth(ctx, curatorID)
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrUnauthorized, "portal load curator")
	}
	if row.PasswordHash == nil {
		return nil, domain.ErrUnauthorized
	}
	return &domain.PortalPrincipal{
		CuratorID:   row.ID,
		Roles:       []string{domain.RoleCurator},
		Permissions: curatorPermissions(),
	}, nil
}

func curatorPermissions() []string {
	return []string{
		domain.PermCurationVotesView,
		domain.PermCurationVotesCreate,
		domain.PermCurationVotesUpdate,
	}
}

func (s *PortalService) liveInternalByUserID(ctx context.Context, userID uuid.UUID) (store.UserInternal, error) {
	row, err := s.db.Queries.GetUserInternalByUserID(ctx, userID)
	if err != nil {
		return store.UserInternal{}, mapNoRowsAs(err, domain.ErrUnauthorized, "portal load user_internal")
	}
	if !row.Active {
		return store.UserInternal{}, domain.ErrUnauthorized
	}
	return row, nil
}

func (s *PortalService) portalACL(ctx context.Context, userInternalID uuid.UUID) (roles, perms []string, bypass bool, err error) {
	roles, err = s.db.Queries.ListLiveRoleSlugsForUserInternal(ctx, userInternalID)
	if err != nil {
		return nil, nil, false, fmt.Errorf("portal load roles: %w", err)
	}
	if len(roles) == 0 {
		return nil, nil, false, domain.ErrUnauthorized
	}
	bypass = hasSlug(roles, domain.RoleGodAdmin)
	if bypass {
		return nonempty(roles), []string{}, true, nil
	}
	perms, err = s.db.Queries.ListLivePermissionSlugsForUserInternal(ctx, userInternalID)
	if err != nil {
		return nil, nil, false, fmt.Errorf("portal load permissions: %w", err)
	}
	return nonempty(roles), nonempty(perms), false, nil
}

func hasSlug(roles []string, slug string) bool {
	for _, r := range roles {
		if r == slug {
			return true
		}
	}
	return false
}

type UserInternalView struct {
	ID             string    `json:"id"`
	UserID         string    `json:"userId"`
	Email          string    `json:"email"`
	Handle         string    `json:"handle"`
	FirstName      string    `json:"firstName"`
	LastName       string    `json:"lastName"`
	Address        string    `json:"address"`
	Province       string    `json:"province"`
	City           string    `json:"city"`
	District       string    `json:"district"`
	WhatsappNumber string    `json:"whatsappNumber"`
	Active         bool      `json:"active"`
	Deleted        bool      `json:"deleted"`
	Roles          []string  `json:"roles"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type PortalProfile struct {
	User               UserView         `json:"user"`
	Profile            UserInternalView `json:"profile"`
	Roles              []string         `json:"roles"`
	Permissions        []string         `json:"permissions"`
	Bypass             bool             `json:"bypass"`
	AssignedEventStaff bool             `json:"assignedEventStaff"`
}

func (s *PortalService) Profile(ctx context.Context, p domain.PortalPrincipal) (*PortalProfile, error) {
	if p.CuratorID != uuid.Nil {
		return s.curatorProfile(ctx, p)
	}
	if p.ArtistID != uuid.Nil {
		return s.artistSessionProfile(ctx, p)
	}
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	user, err := s.db.Queries.GetUserByID(ctx, p.UserID)
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrUnauthorized, "portal profile: user")
	}
	row, err := s.db.Queries.GetUserInternalByID(ctx, p.UserInternalID)
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrUnauthorized, "portal profile: load")
	}
	roles := nonempty(p.Roles)
	perms := p.Permissions
	if p.Bypass {
		perms = []string{"*"}
	} else {
		perms = nonempty(perms)
	}
	view := userInternalView(row, user, roles)
	assigned, err := s.assignedEventStaff(ctx, p)
	if err != nil {
		return nil, err
	}
	return &PortalProfile{
		User:               userView(user),
		Profile:            view,
		Roles:              roles,
		Permissions:        perms,
		Bypass:             p.Bypass,
		AssignedEventStaff: assigned,
	}, nil
}

func (s *PortalService) artistSessionProfile(ctx context.Context, p domain.PortalPrincipal) (*PortalProfile, error) {
	artist, user, err := s.loadSelfArtist(ctx, p)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	id := artist.ID.String()
	roles := nonempty(p.Roles)
	return &PortalProfile{
		User: userView(user),
		Profile: UserInternalView{
			ID:             id,
			UserID:         user.ID.String(),
			Email:          user.Email,
			Handle:         user.Handle,
			FirstName:      artist.FirstName,
			LastName:       artist.LastName,
			Address:        deref(artist.Address),
			Province:       deref(artist.Province),
			City:           deref(artist.City),
			District:       deref(artist.District),
			WhatsappNumber: deref(artist.Whatsapp),
			Active:         true,
			Roles:          roles,
			CreatedAt:      now,
			UpdatedAt:      now,
		},
		Roles:       roles,
		Permissions: []string{},
	}, nil
}

func (s *PortalService) curatorProfile(ctx context.Context, p domain.PortalPrincipal) (*PortalProfile, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	row, err := s.db.Queries.GetExternalCuratorAuth(ctx, p.CuratorID)
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrUnauthorized, "portal curator profile")
	}
	if row.PasswordHash == nil {
		return nil, domain.ErrUnauthorized
	}
	now := time.Now()
	id := row.ID.String()
	roles := nonempty(p.Roles)
	perms := nonempty(p.Permissions)
	return &PortalProfile{
		User: UserView{
			ID:            id,
			Email:         deref(row.Email),
			Role:          domain.RoleCurator,
			EmailVerified: true,
		},
		Profile: UserInternalView{
			ID:        id,
			UserID:    id,
			Email:     deref(row.Email),
			FirstName: deref(row.FirstName),
			LastName:  deref(row.LastName),
			Active:    true,
			Roles:     roles,
			CreatedAt: now,
			UpdatedAt: now,
		},
		Roles:       roles,
		Permissions: perms,
	}, nil
}

type PatchOwnProfileInput struct {
	Reason         string
	FirstName      *string
	LastName       *string
	Address        *string
	Province       *string
	City           *string
	District       *string
	WhatsappNumber *string
}

func (s *PortalService) PatchOwnProfile(ctx context.Context, p domain.PortalPrincipal, in PatchOwnProfileInput, requestID, ip string) (*UserInternalView, error) {
	if p.ArtistID != uuid.Nil {
		return nil, domain.ErrForbidden
	}
	if err := s.requireReady(in.Reason); err != nil {
		return nil, err
	}
	user, cur, err := s.loadOwnInternal(ctx, p)
	if err != nil {
		return nil, err
	}
	fields, err := applyInternalPatch(cur, internalPatch{
		FirstName:      in.FirstName,
		LastName:       in.LastName,
		Address:        in.Address,
		Province:       in.Province,
		City:           in.City,
		District:       in.District,
		WhatsappNumber: in.WhatsappNumber,
	})
	if err != nil {
		return nil, err
	}
	return s.saveOwnProfile(ctx, p, user, cur, fields, in.Reason, requestID, ip)
}

func (s *PortalService) loadOwnInternal(ctx context.Context, p domain.PortalPrincipal) (store.User, store.UserInternal, error) {
	user, err := s.db.Queries.GetUserByID(ctx, p.UserID)
	if err != nil {
		return store.User{}, store.UserInternal{}, mapNoRowsAs(err, domain.ErrUnauthorized, "portal patch me: user")
	}
	cur, err := s.db.Queries.GetUserInternalByID(ctx, p.UserInternalID)
	if err != nil {
		return store.User{}, store.UserInternal{}, mapNoRowsAs(err, domain.ErrUnauthorized, "portal patch me: load")
	}
	return user, cur, nil
}

func (s *PortalService) saveOwnProfile(
	ctx context.Context,
	p domain.PortalPrincipal,
	user store.User,
	cur store.UserInternal,
	fields store.UpdateUserInternalParams,
	reason, requestID, ip string,
) (*UserInternalView, error) {
	tx, q, err := s.begin(ctx, "portal patch me")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	updated, err := q.UpdateUserInternal(ctx, fields)
	if err != nil {
		return nil, fmt.Errorf("portal patch me: update: %w", err)
	}
	roles := nonempty(p.Roles)
	if err := mutationLog(ctx, q, p.UserID, "update", "users", updated.ID, reason, requestID, ip, userInternalView(cur, user, roles), userInternalView(updated, user, roles)); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "portal patch me"); err != nil {
		return nil, err
	}
	view := userInternalView(updated, user, roles)
	return &view, nil
}

func userInternalView(row store.UserInternal, user store.User, roles []string) UserInternalView {
	if roles == nil {
		roles = []string{}
	}
	return UserInternalView{
		ID:             row.ID.String(),
		UserID:         row.UserID.String(),
		Email:          user.Email,
		Handle:         user.Handle,
		FirstName:      row.FirstName,
		LastName:       row.LastName,
		Address:        deref(row.Address),
		Province:       deref(row.Province),
		City:           deref(row.City),
		District:       deref(row.District),
		WhatsappNumber: deref(row.WhatsappNumber),
		Active:         row.Active,
		Deleted:        row.Deleted,
		Roles:          roles,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}
