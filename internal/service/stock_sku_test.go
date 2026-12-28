package service

import (
	"testing"

	"github.com/google/uuid"
)

func TestStockSKUPrefix(t *testing.T) {
	t.Parallel()
	if got := stockSKUPrefix("Vote Artist 1", "Vote", "Test 1"); got != "VOT" {
		t.Fatalf("prefix %q", got)
	}
	if got := stockSKUPrefix("", "Aiko", "Putri"); got != "AIK" {
		t.Fatalf("fallback %q", got)
	}
	if got := stockSKUPrefix("Al", "", ""); got != "ALX" {
		t.Fatalf("pad %q", got)
	}
	if got := stockSKUPrefix("123", "", ""); got != "XXX" {
		t.Fatalf("empty %q", got)
	}
}

func TestUniqueStockSKUPrefix(t *testing.T) {
	t.Parallel()
	if got := uniqueStockSKUPrefix("VOT", nil, nil); got != "VOT" {
		t.Fatalf("free %q", got)
	}
	if got := uniqueStockSKUPrefix("VOT", nil, []string{"VOT"}); got != "VOTA" {
		t.Fatalf("collision %q", got)
	}
	own := []StockItemView{{SKU: "VOTA1"}}
	if got := uniqueStockSKUPrefix("VOT", own, []string{"VOT"}); got != "VOTA" {
		t.Fatalf("keep own %q", got)
	}
}

func TestTakenStockSKUPrefixes(t *testing.T) {
	t.Parallel()
	self := uuid.MustParse("c0c0d9c6-579f-4295-9fbf-a559dc5f12ed")
	other := uuid.MustParse("8c38bb60-8da3-487c-81a3-cabfa4e39a98")
	got := takenStockSKUPrefixes([]liveStockSKU{
		{ArtistID: self, SKU: "VOT1"},
		{ArtistID: other, SKU: "VOTA1"},
	}, self)
	if len(got) != 1 || got[0] != "VOTA" {
		t.Fatalf("taken %v", got)
	}
}

func TestNextStockSKU(t *testing.T) {
	t.Parallel()
	prefix := "VOT"
	first := nextStockSKU(prefix, nil, StockItemInput{ItemName: "Print"})
	if first != "VOT1" {
		t.Fatalf("first %q", first)
	}
	items := []StockItemView{{
		ItemName: "Print", Category: "Prints", SubCategory: "Digital Print", SKU: "VOT1",
	}}
	second := nextStockSKU(prefix, items, StockItemInput{ItemName: "Mug"})
	if second != "VOT2" {
		t.Fatalf("second %q", second)
	}
	variantIn := StockItemInput{
		ItemName: "Shirt", Category: "Fabrics", SubCategory: "T-shirt/Polo", Variant: "Red",
	}
	v1 := nextStockSKU(prefix, items, variantIn)
	if v1 != "VOT2-1" {
		t.Fatalf("variant %q", v1)
	}
	items = append(items, StockItemView{
		ItemName: "Shirt", Category: "Fabrics", SubCategory: "T-shirt/Polo",
		Variant: "Red", SKU: "VOT2-1",
	})
	variantIn.Variant = "Blue"
	v2 := nextStockSKU(prefix, items, variantIn)
	if v2 != "VOT2-2" {
		t.Fatalf("second variant %q", v2)
	}
}
