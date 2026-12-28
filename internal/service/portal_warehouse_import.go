package service

import (
	"context"
	"encoding/csv"
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

const (
	whImportMaxRows  = 500
	whImportMaxBytes = 1 << 20
	whImportHeader   = "sku,name,list_price,initial_quantity"
)

type WarehouseProductImportInput struct {
	Filename string `json:"filename"`
	CSV      string `json:"csv"`
	Reason   string `json:"reason"`
}

type WarehouseProductImport struct {
	Created    int    `json:"created"`
	ArtistID   string `json:"artistId"`
	ArtistName string `json:"artistName"`
}

type whImportRow struct {
	line int
	in   WarehouseProductInput
}

func (s *PortalService) ImportWarehouseProducts(ctx context.Context, meta WarehouseMeta, in WarehouseProductImportInput) (*WarehouseProductImport, error) {
	var out *WarehouseProductImport
	err := s.whWrite(ctx, meta, domain.PermWarehouseCreate, in.Reason, func(w *whTx) error {
		return s.whImportWarehouseProducts(ctx, w, in, &out)
	})
	return out, err
}

func (s *PortalService) whImportWarehouseProducts(ctx context.Context, w *whTx, in WarehouseProductImportInput, out **WarehouseProductImport) error {
	rows, err := whParseImportCSV(in.CSV)
	if err != nil {
		return err
	}
	artist, err := whImportArtist(ctx, w.q, in.Filename)
	if err != nil {
		return err
	}
	if err := whCheckImportSKUs(ctx, w.q, artist.ID, rows); err != nil {
		return err
	}
	if err := w.lock(ctx, nil, nil); err != nil {
		return err
	}
	for _, row := range rows {
		row.in.ArtistID = artist.ID.String()
		var created *WarehouseProduct
		if err := s.whCreateWarehouseProduct(ctx, w, row.in, &created); err != nil {
			return err
		}
	}
	*out = &WarehouseProductImport{Created: len(rows), ArtistID: artist.ID.String(), ArtistName: artist.Name}
	return nil
}

func whArtistFileSlug(name string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(name))), "-")
}

func whImportFilenameStem(filename string) (string, error) {
	base := path.Base(strings.TrimSpace(filename))
	if base == "" || base == "." || base == "/" {
		return "", errField("filename is required")
	}
	if !strings.HasSuffix(strings.ToLower(base), ".csv") {
		return "", errField("filename must be a .csv file")
	}
	stem := strings.TrimSpace(base[:len(base)-4])
	if stem == "" {
		return "", errField("filename is required")
	}
	if strings.Contains(stem, " ") {
		return "", errField("filename cannot contain spaces")
	}
	return strings.ToLower(stem), nil
}

func whImportArtist(ctx context.Context, q *store.Queries, filename string) (store.WHArtistsRow, error) {
	stem, err := whImportFilenameStem(filename)
	if err != nil {
		return store.WHArtistsRow{}, err
	}
	artists, err := q.WHArtists(ctx, nil)
	if err != nil {
		return store.WHArtistsRow{}, err
	}
	var match store.WHArtistsRow
	found := 0
	for _, artist := range artists {
		if whArtistFileSlug(artist.Name) != stem {
			continue
		}
		match = artist
		found++
	}
	if found == 0 {
		return store.WHArtistsRow{}, errField("no artist matches this filename")
	}
	if found > 1 {
		return store.WHArtistsRow{}, errField("more than one artist matches this filename")
	}
	return match, nil
}

func whParseImportCSV(raw string) ([]whImportRow, error) {
	text := strings.TrimPrefix(raw, "\ufeff")
	if strings.TrimSpace(text) == "" {
		return nil, errField("csv is required")
	}
	if len(text) > whImportMaxBytes {
		return nil, errField("csv must be at most 1 MB")
	}
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, errField("csv is invalid")
	}
	if err := whImportCSVHeader(records); err != nil {
		return nil, err
	}
	return whImportCSVRows(records)
}

func whImportCSVHeader(records [][]string) error {
	if len(records) == 0 {
		return errField("csv header must be " + whImportHeader)
	}
	header := records[0]
	want := strings.Split(whImportHeader, ",")
	if len(header) != len(want) {
		return errField("csv header must be " + whImportHeader)
	}
	for i, name := range want {
		if strings.ToLower(strings.TrimSpace(header[i])) != name {
			return errField("csv header must be " + whImportHeader)
		}
	}
	return nil
}

func whImportCSVRows(records [][]string) ([]whImportRow, error) {
	rows := []whImportRow{}
	errs := []string{}
	for i, record := range records[1:] {
		line := i + 2
		if whCSVBlank(record) {
			continue
		}
		row, err := whImportCSVRow(line, record)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		rows = append(rows, row)
	}
	if len(errs) > 0 {
		return nil, errField(strings.Join(errs, "; "))
	}
	if len(rows) == 0 || len(rows) > whImportMaxRows {
		return nil, errField("csv must contain 1 to 500 products")
	}
	return rows, nil
}

func whCSVBlank(record []string) bool {
	for _, cell := range record {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func whImportCSVRow(line int, record []string) (whImportRow, error) {
	if len(record) != 4 {
		return whImportRow{}, fmt.Errorf("line %d: expected 4 columns", line)
	}
	price, err := whCSVInt(record[2], true)
	if err != nil {
		return whImportRow{}, fmt.Errorf("line %d: list_price must be a whole rupiah amount of zero or more", line)
	}
	qty, err := whCSVQuantity(record[3])
	if err != nil {
		return whImportRow{}, fmt.Errorf("line %d: initial_quantity must be a whole number of zero or more", line)
	}
	in := WarehouseProductInput{SKU: record[0], Name: record[1], ListPrice: &price, InitialQuantity: qty}
	if err := in.validateProduct(); err != nil {
		return whImportRow{}, fmt.Errorf("line %d: %s", line, whAppMessage(err))
	}
	return whImportRow{line: line, in: in}, nil
}

func whCSVInt(raw string, required bool) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		if required {
			return 0, errField("required")
		}
		return 0, nil
	}
	if !utf8.ValidString(s) {
		return 0, errField("invalid")
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, errField("invalid")
	}
	return n, nil
}

func whCSVQuantity(raw string) (int32, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil || n < 0 {
		return 0, errField("invalid")
	}
	qty, err := whInt32(n)
	if err != nil {
		return 0, err
	}
	return qty, nil
}

func whInt32(n int64) (int32, error) {
	if n < 0 || n > int64(^uint32(0)>>1) {
		return 0, errField("invalid")
	}
	return int32(n), nil
}

func whAppMessage(err error) string {
	if ae, ok := domain.IsAppError(err); ok {
		return ae.Message
	}
	return err.Error()
}

func whCheckImportSKUs(ctx context.Context, q *store.Queries, artist uuid.UUID, rows []whImportRow) error {
	existing, err := q.WHProducts(ctx, store.WHProductsParams{ArtistID: &artist})
	if err != nil {
		return err
	}
	taken := map[string]struct{}{}
	for _, product := range existing {
		taken[strings.ToLower(product.Sku)] = struct{}{}
	}
	seen := map[string]int{}
	errs := []string{}
	for _, row := range rows {
		key := strings.ToLower(row.in.SKU)
		if first, ok := seen[key]; ok {
			errs = append(errs, fmt.Sprintf("line %d: sku is already listed on line %d", row.line, first))
			continue
		}
		seen[key] = row.line
		if _, ok := taken[key]; ok {
			errs = append(errs, fmt.Sprintf("line %d: sku already exists for this artist", row.line))
		}
	}
	if len(errs) > 0 {
		return errField(strings.Join(errs, "; "))
	}
	return nil
}
