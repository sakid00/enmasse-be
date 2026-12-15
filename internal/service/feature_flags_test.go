package service

import (
	"testing"

	"github.com/google/uuid"
)

func TestAllowedFeatureKeys(t *testing.T) {
	t.Parallel()
	userID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	on := featureFlag{Key: "ship_it", Enabled: true, RollPercentage: 100, Version: "1.2.0"}

	tests := []struct {
		name    string
		version string
		flags   []featureFlag
		want    []string
	}{
		{
			name:    "enabled version and full rollout",
			version: "1.2.0",
			flags:   []featureFlag{on},
			want:    []string{"ship_it"},
		},
		{
			name:    "newer caller passes the minimum",
			version: "1.3.0",
			flags:   []featureFlag{on},
			want:    []string{"ship_it"},
		},
		{
			name:    "older caller stays off",
			version: "1.1.9",
			flags:   []featureFlag{on},
			want:    nil,
		},
		{
			name:    "disabled stays off",
			version: "9.0.0",
			flags:   []featureFlag{{Key: "ship_it", Enabled: false, RollPercentage: 100, Version: "1.0.0"}},
			want:    nil,
		},
		{
			name:    "zero rollout is nobody",
			version: "1.2.0",
			flags:   []featureFlag{{Key: "ship_it", Enabled: true, RollPercentage: 0, Version: "1.0.0"}},
			want:    nil,
		},
		{
			name:    "empty version has no minimum",
			version: "0.0.1",
			flags:   []featureFlag{{Key: "ship_it", Enabled: true, RollPercentage: 100, Version: ""}},
			want:    []string{"ship_it"},
		},
		{
			name:    "bad stored version stays off",
			version: "1.2.0",
			flags:   []featureFlag{{Key: "ship_it", Enabled: true, RollPercentage: 100, Version: "1.2"}},
			want:    nil,
		},
		{
			name:    "bad caller version stays off when a minimum is set",
			version: "latest",
			flags:   []featureFlag{on},
			want:    nil,
		},
		{
			name:    "keys are sorted",
			version: "2.0.0",
			flags: []featureFlag{
				{Key: "zeta", Enabled: true, RollPercentage: 100, Version: ""},
				{Key: "alpha", Enabled: true, RollPercentage: 100, Version: ""},
			},
			want: []string{"alpha", "zeta"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := allowedFeatureKeys(userID, tt.version, tt.flags)
			if len(got) != len(tt.want) {
				t.Fatalf("keys = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("keys = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestAllowedFeatureKeysStickyBucket(t *testing.T) {
	t.Parallel()
	userID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	const key = "sticky_flag"
	bucket := featureBucket(userID, key)
	flag := featureFlag{Key: key, Enabled: true, RollPercentage: bucket, Version: ""}
	if keys := allowedFeatureKeys(userID, "1.0.0", []featureFlag{flag}); len(keys) != 0 {
		t.Fatalf("bucket %d with roll %d included %v", bucket, bucket, keys)
	}
	flag.RollPercentage = bucket + 1
	first := allowedFeatureKeys(userID, "1.0.0", []featureFlag{flag})
	second := allowedFeatureKeys(userID, "1.0.0", []featureFlag{flag})
	if len(first) != 1 || first[0] != key || len(second) != 1 || second[0] != key {
		t.Fatalf("sticky keys = %v then %v, want [%s]", first, second, key)
	}
}

func TestValidatePortalVersion(t *testing.T) {
	t.Parallel()
	if err := ValidatePortalVersion("0.1.0"); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"", "1.2", "01.2.3", "1.2.3-beta", "v1.2.3"} {
		if err := ValidatePortalVersion(v); err == nil {
			t.Fatalf("version %q accepted", v)
		}
	}
}
