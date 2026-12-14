package handlers

import (
	"net/url"
	"testing"
)

func TestParseActivityFilterActorEmail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query string
		want  string
	}{
		{name: "blank", query: "actorEmail=%20", want: ""},
		{name: "trimmed", query: "actorEmail=%20Ada%40x.test%20", want: "%Ada@x.test%"},
		{name: "wildcards", query: "actorEmail=" + url.QueryEscape(`a%b_c`), want: `%a\%b\_c%`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			q, err := url.ParseQuery(tt.query)
			if err != nil {
				t.Fatal(err)
			}
			f, err := parseActivityFilter(q)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if f.ActorEmail != nil {
				got = *f.ActorEmail
			}
			if got != tt.want {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestParseActivityFilterPage(t *testing.T) {
	t.Parallel()
	checkLimitOffset(t, activityLimitOffset, []limitOffsetCase{
		{name: "omitted", query: "", limit: 100, offset: 0},
		{name: "valid", query: "limit=25&offset=50", limit: 25, offset: 50},
		{name: "max limit", query: "limit=100&offset=0", limit: 100, offset: 0},
		{name: "max offset", query: "offset=2147483647", limit: 100, offset: 2147483647},
		{name: "limit zero", query: "limit=0", wantErr: true},
		{name: "limit over max", query: "limit=101", wantErr: true},
		{name: "limit junk", query: "limit=abc", wantErr: true},
		{name: "limit overflow", query: "limit=2147483648", wantErr: true},
		{name: "offset negative", query: "offset=-1", wantErr: true},
		{name: "offset junk", query: "offset=nope", wantErr: true},
		{name: "offset overflow", query: "offset=2147483648", wantErr: true},
	})
}

func activityLimitOffset(q url.Values) (int32, int32, error) {
	f, err := parseActivityFilter(q)
	return f.Limit, f.Offset, err
}
