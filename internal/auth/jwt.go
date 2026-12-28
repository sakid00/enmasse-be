package auth

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
)

const (
	TypAccess  = "access"
	TypService = "service"
	TypSignup  = "signup"

	AudEnmasse       = "enmasse"
	AudEnmassePortal = "enmasse-portal"
	AudMassmaker     = "massmaker"
	AudJicaf         = "jicaf"
	IssMassmaker     = "massmaker"
	IssEnmasse       = "enmasse"
	SubMassmaker     = "massmaker-internal"
	SubEnmasse       = "enmasse-internal"
)

type AccessClaims struct {
	jwt.RegisteredClaims
	Role string `json:"role"`
	Typ  string `json:"typ"`
}

type ServiceClaims struct {
	jwt.RegisteredClaims
	Typ string `json:"typ"`
}

type SignupClaims struct {
	jwt.RegisteredClaims
	Typ string `json:"typ"`
}

func MintAccess(secret, issuer, userID, role string, ttl time.Duration) (string, error) {
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, AccessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   userID,
			Audience:  jwt.ClaimStrings{AudEnmasse, AudMassmaker},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			ID:        uuid.NewString(),
		},
		Role: role,
		Typ:  TypAccess,
	})
	return tok.SignedString([]byte(secret))
}

func ParseAccess(secret, issuer, token string) (*AccessClaims, error) {
	claims, err := parseHS256(secret, token, &AccessClaims{}, domain.ErrUnauthorized, jwt.WithIssuer(issuer), jwt.WithAudience(AudEnmasse))
	if err != nil || claims.Typ != TypAccess {
		return nil, domain.ErrUnauthorized
	}
	if claims.Role != "artist" && claims.Role != "vendor" {
		return nil, domain.ErrUnauthorized
	}
	return claims, nil
}

func MintPortalAccess(secret, issuer, userID string, ttl time.Duration) (string, error) {
	return mintPortalAccess(secret, issuer, userID, "internal", ttl)
}

func MintCuratorAccess(secret, issuer, curatorID string, ttl time.Duration) (string, error) {
	return mintPortalAccess(secret, issuer, curatorID, domain.RoleCurator, ttl)
}

func MintArtistPortalAccess(secret, issuer, userID string, ttl time.Duration) (string, error) {
	return mintPortalAccess(secret, issuer, userID, domain.RoleArtist, ttl)
}

func mintPortalAccess(secret, issuer, subject, role string, ttl time.Duration) (string, error) {
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, AccessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   subject,
			Audience:  jwt.ClaimStrings{AudEnmasse, AudEnmassePortal},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			ID:        uuid.NewString(),
		},
		Role: role,
		Typ:  TypAccess,
	})
	return tok.SignedString([]byte(secret))
}

func ParsePortalAccess(secret, issuer, token string) (*AccessClaims, error) {
	claims, err := parseHS256(secret, token, &AccessClaims{}, domain.ErrUnauthorized, jwt.WithIssuer(issuer), jwt.WithAudience(AudEnmassePortal))
	if err != nil || claims.Typ != TypAccess || !portalRole(claims.Role) {
		return nil, domain.ErrUnauthorized
	}
	return claims, nil
}

func portalRole(role string) bool {
	return role == "internal" || role == domain.RoleCurator || role == domain.RoleArtist
}

func ParseService(secret, token string) (*ServiceClaims, error) {
	claims, err := parseHS256(secret, token, &ServiceClaims{}, domain.ErrUnauthorized, jwt.WithIssuer(IssMassmaker), jwt.WithAudience(AudEnmasse))
	if err != nil || claims.Typ != TypService {
		return nil, domain.ErrUnauthorized
	}
	return claims, nil
}

func MintEnmasseService(secret string, ttl time.Duration) (string, error) {
	return mintService(secret, ttl, AudMassmaker)
}

func MintJicafService(secret string, ttl time.Duration) (string, error) {
	return mintService(secret, ttl, AudJicaf)
}

func mintService(secret string, ttl time.Duration, audience string) (string, error) {
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, ServiceClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    IssEnmasse,
			Subject:   SubEnmasse,
			Audience:  jwt.ClaimStrings{audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		Typ: TypService,
	})
	return tok.SignedString([]byte(secret))
}

func MintService(secret string, ttl time.Duration) (string, error) {
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, ServiceClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    IssMassmaker,
			Subject:   SubMassmaker,
			Audience:  jwt.ClaimStrings{AudEnmasse},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		Typ: TypService,
	})
	return tok.SignedString([]byte(secret))
}

func MintSignup(secret, issuer, email string, ttl time.Duration) (string, error) {
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, SignupClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   email,
			Audience:  jwt.ClaimStrings{AudEnmasse},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			ID:        uuid.NewString(),
		},
		Typ: TypSignup,
	})
	return tok.SignedString([]byte(secret))
}

func ParseSignup(secret, issuer, token string) (*SignupClaims, error) {
	claims, err := parseHS256(secret, token, &SignupClaims{}, domain.ErrInvalidToken, jwt.WithIssuer(issuer), jwt.WithAudience(AudEnmasse))
	if err != nil || claims.Typ != TypSignup || claims.Subject == "" {
		return nil, domain.ErrInvalidToken
	}
	return claims, nil
}

func parseHS256[C jwt.Claims](secret, token string, claims C, fail error, opts ...jwt.ParserOption) (C, error) {
	var zero C
	all := make([]jwt.ParserOption, 0, 1+len(opts))
	all = append(all, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	all = append(all, opts...)
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fail
		}
		return []byte(secret), nil
	}, all...)
	if err != nil || parsed == nil || !parsed.Valid {
		return zero, fail
	}
	out, ok := parsed.Claims.(C)
	if !ok {
		return zero, fail
	}
	return out, nil
}
