package service

import "testing"

func TestSlicePage(t *testing.T) {
	t.Parallel()
	items := []string{"a", "b", "c", "d"}
	tests := []struct {
		name  string
		page  *Page
		want  []string
		total int64
	}{
		{name: "omitted", want: items, total: 4},
		{name: "first page", page: &Page{Limit: 2, Offset: 0}, want: []string{"a", "b"}, total: 4},
		{name: "second page", page: &Page{Limit: 2, Offset: 2}, want: []string{"c", "d"}, total: 4},
		{name: "past end", page: &Page{Limit: 2, Offset: 10}, want: []string{}, total: 4},
		{name: "partial last", page: &Page{Limit: 3, Offset: 2}, want: []string{"c", "d"}, total: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, total := slicePage(items, tt.page)
			if total != tt.total {
				t.Fatalf("total %d", total)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("len %d", len(got))
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("got %v", got)
				}
			}
		})
	}
}

func TestSlicePageNil(t *testing.T) {
	t.Parallel()
	got, total := slicePage[string](nil, nil)
	if total != 0 || got == nil || len(got) != 0 {
		t.Fatalf("got %v total %d", got, total)
	}
}
