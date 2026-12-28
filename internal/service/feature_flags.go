package service

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"net/http"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

const (
	// PortalVersionHeader is the portal app version, major.minor.patch.
	PortalVersionHeader = "X-Portal-Version"
	// FeatureVendor gates the portal Vendors tab and /v1/portal/vendors routes.
	FeatureVendor = "VENDOR"
	// FeatureWarehouse gates warehouse products and consignment for staff and artists.
	FeatureWarehouse = "WAREHOUSE"
)

type featureFlag struct {
	Key            string
	Enabled        bool
	RollPercentage int
	Version        string
}

// FeatureKeys is the keys this portal user may use at portalVersion.
func (s *PortalService) FeatureKeys(ctx context.Context, userID uuid.UUID, portalVersion string) ([]string, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	rows, err := s.db.Queries.ListFeatureFlags(ctx)
	if err != nil {
		return nil, fmt.Errorf("list feature flags: %w", err)
	}
	flags := make([]featureFlag, len(rows))
	for i, row := range rows {
		flags[i] = featureFlagFromRow(row)
	}
	return allowedFeatureKeys(userID, portalVersion, flags), nil
}

// FeatureOn reports whether key is on for this user at portalVersion.
// portalVersion is the portal package.json version from X-Portal-Version.
// A missing key is false.
func (s *PortalService) FeatureOn(ctx context.Context, userID uuid.UUID, key, portalVersion string) (bool, error) {
	if err := s.requireDB(); err != nil {
		return false, err
	}
	row, err := s.db.Queries.GetFeatureFlag(ctx, key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("get feature flag: %w", err)
	}
	keys := allowedFeatureKeys(userID, portalVersion, []featureFlag{featureFlagFromRow(row)})
	return len(keys) == 1, nil
}

func featureFlagFromRow(row store.FeatureFlag) featureFlag {
	return featureFlag{
		Key:            row.Key,
		Enabled:        row.Enabled,
		RollPercentage: int(row.RollPercentage),
		Version:        row.Version,
	}
}

// ValidatePortalVersion rejects a missing or non-semver portal version.
func ValidatePortalVersion(v string) error {
	if _, _, _, ok := parseVersion(v); !ok {
		return domain.NewAppError(http.StatusBadRequest, "validation", "invalid portal version")
	}
	return nil
}

func allowedFeatureKeys(userID uuid.UUID, callerVersion string, flags []featureFlag) []string {
	keys := make([]string, 0)
	for _, flag := range flags {
		if featureOn(userID, callerVersion, flag) {
			keys = append(keys, flag.Key)
		}
	}
	sort.Strings(keys)
	return keys
}

func featureOn(userID uuid.UUID, callerVersion string, flag featureFlag) bool {
	if !flag.Enabled {
		return false
	}
	if !versionAtLeast(callerVersion, flag.Version) {
		return false
	}
	if flag.RollPercentage <= 0 || flag.RollPercentage > 100 {
		return false
	}
	return featureBucket(userID, flag.Key) < flag.RollPercentage
}

func versionAtLeast(caller, minimum string) bool {
	if minimum == "" {
		return true
	}
	minMajor, minMinor, minPatch, ok := parseVersion(minimum)
	if !ok {
		return false
	}
	major, minor, patch, ok := parseVersion(caller)
	if !ok {
		return false
	}
	if major != minMajor {
		return major > minMajor
	}
	if minor != minMinor {
		return minor > minMinor
	}
	return patch >= minPatch
}

func parseVersion(v string) (major, minor, patch int, ok bool) {
	parts := splitVersion(v)
	if parts == nil {
		return 0, 0, 0, false
	}
	nums := [3]int{}
	for i, part := range parts {
		n, good := parseVersionPart(part)
		if !good {
			return 0, 0, 0, false
		}
		nums[i] = n
	}
	return nums[0], nums[1], nums[2], true
}

func splitVersion(v string) []string {
	parts := make([]string, 0, 3)
	start := 0
	for i := 0; i <= len(v); i++ {
		if i == len(v) || v[i] == '.' {
			parts = append(parts, v[start:i])
			start = i + 1
		}
	}
	if len(parts) != 3 {
		return nil
	}
	return parts
}

func parseVersionPart(part string) (int, bool) {
	if part == "" || (len(part) > 1 && part[0] == '0') {
		return 0, false
	}
	n := 0
	for _, c := range part {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

func featureBucket(userID uuid.UUID, key string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(userID.String() + ":" + key))
	return int(h.Sum32() % 100)
}
