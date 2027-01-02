package service

import "testing"

func TestOpenCallNameMatch(t *testing.T) {
	t.Parallel()
	item := OpenCallApplicationView{
		ArtistName: "Studio Ada",
		FirstName:  "Ada",
		LastName:   "Lovelace",
		Email:      "ada@example.com",
	}
	checkNameMatch(t, []nameMatchCase{
		{name: "empty q", q: "", want: true},
		{name: "blank q", q: "  ", want: true},
		{name: "artist name", q: "studio", want: true},
		{name: "first name", q: "ADA", want: true},
		{name: "last name", q: "love", want: true},
		{name: "first last", q: "Ada Love", want: true},
		{name: "email ignored", q: "ada@example.com", want: false},
		{name: "no match", q: "grace", want: false},
	}, func(q string) bool {
		return openCallNameMatch(item, q)
	})
}

func TestRegisteredArtistNameMatch(t *testing.T) {
	t.Parallel()
	item := RegisteredArtistView{
		ArtistName: "Clay House",
		FirstName:  "Bea",
		LastName:   "Nguyen",
		Email:      "bea@example.com",
	}
	checkNameMatch(t, []nameMatchCase{
		{name: "empty q", q: "", want: true},
		{name: "artist name", q: "HOUSE", want: true},
		{name: "first name", q: "bea", want: true},
		{name: "last name", q: "NGUY", want: true},
		{name: "first last", q: "Bea Nguyen", want: true},
		{name: "email", q: "BEA@EXAMPLE", want: true},
		{name: "no match", q: "ada", want: false},
	}, func(q string) bool {
		return registeredArtistNameMatch(item, q)
	})
}

type nameMatchCase struct {
	name string
	q    string
	want bool
}

func checkNameMatch(t *testing.T, tests []nameMatchCase, match func(string) bool) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := match(tt.q); got != tt.want {
				t.Fatalf("q %q got %v want %v", tt.q, got, tt.want)
			}
		})
	}
}
