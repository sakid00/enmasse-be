package service

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

const skuPrefixLen = 3

func stockSKUPrefix(artistName, firstName, lastName string) string {
	if prefix := skuLetters(artistName); prefix != "" {
		return prefix
	}
	if prefix := skuLetters(firstName + " " + lastName); prefix != "" {
		return prefix
	}
	return "XXX"
}

func skuLetters(name string) string {
	var letters []rune
	for _, r := range name {
		if r > unicode.MaxASCII {
			continue
		}
		if r >= 'A' && r <= 'Z' {
			letters = append(letters, r)
		} else if r >= 'a' && r <= 'z' {
			letters = append(letters, unicode.ToUpper(r))
		}
		if len(letters) == skuPrefixLen {
			break
		}
	}
	if len(letters) == 0 {
		return ""
	}
	for len(letters) < skuPrefixLen {
		letters = append(letters, 'X')
	}
	return string(letters)
}

func uniqueStockSKUPrefix(base string, own []StockItemView, taken []string) string {
	if prefix := ownStockSKUPrefix(base, own); prefix != "" {
		return prefix
	}
	if !skuPrefixTaken(base, taken) {
		return base
	}
	for n := 0; n < 26*26; n++ {
		candidate := base + skuCollisionSuffix(n)
		if !skuPrefixTaken(candidate, taken) {
			return candidate
		}
	}
	return base + "ZZ"
}

func ownStockSKUPrefix(base string, items []StockItemView) string {
	for _, item := range items {
		prefix := leadingSKULetters(item.SKU)
		if prefix == base || strings.HasPrefix(prefix, base) {
			return prefix
		}
	}
	return ""
}

const skuAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

func skuCollisionSuffix(n int) string {
	if n < 26 {
		return skuAlphabet[n : n+1]
	}
	n -= 26
	return skuAlphabet[n/26:n/26+1] + skuAlphabet[n%26:n%26+1]
}

func skuPrefixTaken(prefix string, taken []string) bool {
	for _, got := range taken {
		if got == prefix {
			return true
		}
	}
	return false
}

func leadingSKULetters(sku string) string {
	var letters []rune
	for _, r := range sku {
		if r > unicode.MaxASCII || !unicode.IsLetter(r) {
			break
		}
		letters = append(letters, unicode.ToUpper(r))
	}
	return string(letters)
}

func takenStockSKUPrefixes(rows []liveStockSKU, artistID uuid.UUID) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.ArtistID == artistID {
			continue
		}
		if prefix := leadingSKULetters(row.SKU); prefix != "" {
			out = append(out, prefix)
		}
	}
	return out
}

type liveStockSKU struct {
	ArtistID uuid.UUID
	SKU      string
}

func nextStockSKU(prefix string, items []StockItemView, in StockItemInput) string {
	if in.Variant == "" {
		return prefix + strconv.Itoa(nextMainSKUNumber(prefix, items))
	}
	main := familyMainSKUNumber(prefix, items, in)
	if main == 0 {
		main = nextMainSKUNumber(prefix, items)
	}
	return fmt.Sprintf("%s%d-%d", prefix, main, nextVariantSKUNumber(prefix, main, items))
}

func nextMainSKUNumber(prefix string, items []StockItemView) int {
	max := 0
	for _, item := range items {
		main, _, ok := parseStockSKU(prefix, item.SKU)
		if ok && main > max {
			max = main
		}
	}
	return max + 1
}

func familyMainSKUNumber(prefix string, items []StockItemView, in StockItemInput) int {
	for _, item := range items {
		if !sameStockFamily(item, in) {
			continue
		}
		main, _, ok := parseStockSKU(prefix, item.SKU)
		if ok {
			return main
		}
	}
	return 0
}

func nextVariantSKUNumber(prefix string, main int, items []StockItemView) int {
	max := 0
	for _, item := range items {
		gotMain, variant, ok := parseStockSKU(prefix, item.SKU)
		if ok && gotMain == main && variant > max {
			max = variant
		}
	}
	return max + 1
}

func sameStockFamily(item StockItemView, in StockItemInput) bool {
	return strings.EqualFold(item.ItemName, in.ItemName) &&
		strings.EqualFold(item.Category, in.Category) &&
		strings.EqualFold(item.SubCategory, in.SubCategory)
}

func parseStockSKU(prefix, sku string) (int, int, bool) {
	if prefix == "" || !strings.HasPrefix(sku, prefix) {
		return 0, 0, false
	}
	rest := strings.TrimPrefix(sku, prefix)
	mainText, variantText, hasVariant := strings.Cut(rest, "-")
	main, err := strconv.Atoi(mainText)
	if err != nil || main < 1 {
		return 0, 0, false
	}
	if !hasVariant {
		return main, 0, true
	}
	variant, err := strconv.Atoi(variantText)
	if err != nil || variant < 1 {
		return 0, 0, false
	}
	return main, variant, true
}
