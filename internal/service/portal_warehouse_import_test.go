package service

import (
	"strings"
	"testing"
)

func TestWarehouseArtistFileSlug(t *testing.T) {
	if got := whArtistFileSlug("  Vote Artist 1 "); got != "vote-artist-1" {
		t.Fatalf("slug = %q", got)
	}
	if got := whArtistFileSlug("Artist Alpha"); got != "artist-alpha" {
		t.Fatalf("slug = %q", got)
	}
}

func TestWarehouseImportFilenameStem(t *testing.T) {
	stem, err := whImportFilenameStem("vote-artist-1.csv")
	if err != nil || stem != "vote-artist-1" {
		t.Fatalf("stem = %q, err = %v", stem, err)
	}
	stem, err = whImportFilenameStem("Vote-Artist-1.CSV")
	if err != nil || stem != "vote-artist-1" {
		t.Fatalf("uppercase stem = %q, err = %v", stem, err)
	}
	if _, err := whImportFilenameStem("Vote Artist 1.csv"); err == nil {
		t.Fatal("spaced filename was accepted")
	}
	if _, err := whImportFilenameStem("vote-artist-1.txt"); err == nil {
		t.Fatal("non-csv filename was accepted")
	}
}

func TestWarehouseParseImportCSV(t *testing.T) {
	rows, err := whParseImportCSV("\ufeffSKU,Name,List_Price,Initial_Quantity\nVA1-MUG,Ceramic mug,150000,4\nVA1-PRINT,A3 print,85000,\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].in.SKU != "VA1-MUG" || rows[0].in.InitialQuantity != 4 || rows[1].in.InitialQuantity != 0 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestWarehouseParseImportCSVRejectsBadRows(t *testing.T) {
	_, err := whParseImportCSV("sku,name,list_price,initial_quantity\n,Mug,150000,1\nOK,Print,12.5,1\n")
	if err == nil || !strings.Contains(err.Error(), "line 2:") || !strings.Contains(err.Error(), "line 3:") {
		t.Fatalf("error = %v", err)
	}
	_, err = whParseImportCSV("sku,name,price\nA,B,1\n")
	if err == nil || !strings.Contains(err.Error(), "csv header must be") {
		t.Fatalf("header error = %v", err)
	}
	_, err = whParseImportCSV("sku,name,list_price,initial_quantity\n")
	if err == nil || !strings.Contains(err.Error(), "1 to 500") {
		t.Fatalf("empty error = %v", err)
	}
}
