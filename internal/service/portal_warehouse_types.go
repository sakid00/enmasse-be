package service

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
)

const (
	whMaxMoney      int64 = 999999999999
	whIntake              = "intake"
	whTransfer            = "transfer"
	whReturn              = "return"
	whDamage              = "damage"
	whEvent               = "event"
	whStore               = "store"
	whAfterStore          = "after_store"
	whThreeWay            = "three_way"
	whList                = "list"
	whGrossUp             = "gross_up"
	whMarkup              = "markup"
	whApproved            = "approved"
	whAutoApproved        = "auto_approved"
	whDeclined            = "declined"
	whPending             = "pending"
	whUnsent              = "unsent"
	whSuperseded          = "superseded"
	whConsentWindow       = 168 * time.Hour
)

var whMainID = uuid.MustParse("00000000-0000-4000-8000-000000000026")
var whZone = time.FixedZone("Asia/Jakarta", 7*60*60)

type WarehouseProduct struct {
	ID                string `json:"id"`
	ArtistID          string `json:"artistId"`
	ArtistName        string `json:"artistName"`
	SKU               string `json:"sku"`
	Name              string `json:"name"`
	ListPrice         int64  `json:"listPrice"`
	WarehouseQuantity int64  `json:"warehouseQuantity"`
	AvailableQuantity int64  `json:"availableQuantity"`
	ConsignedQuantity int64  `json:"consignedQuantity"`
}

type WarehouseMove struct {
	ID              string  `json:"id"`
	ProductID       string  `json:"productId"`
	Kind            string  `json:"kind"`
	PlaceID         string  `json:"placeId"`
	PlaceName       string  `json:"placeName"`
	DestinationID   *string `json:"destinationId"`
	DestinationName *string `json:"destinationName"`
	Quantity        int32   `json:"quantity"`
	Day             string  `json:"day"`
	Note            string  `json:"note"`
}

type WarehousePlace struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	Name        string  `json:"name"`
	EventListID *string `json:"eventListId"`
	StartsOn    string  `json:"startsOn"`
	EndsOn      *string `json:"endsOn"`
	StorePct    float64 `json:"storePct"`
	EnmassePct  float64 `json:"enmassePct"`
	SplitMode   string  `json:"splitMode"`
	Status      string  `json:"status"`
	ClosedAt    *string `json:"closedAt"`
	Quantity    int64   `json:"quantity"`
}

type WarehouseLine struct {
	ProductID     string   `json:"productId"`
	ArtistID      string   `json:"artistId"`
	ArtistName    string   `json:"artistName"`
	SKU           string   `json:"sku"`
	Name          string   `json:"name"`
	ListPrice     int64    `json:"listPrice"`
	Quantity      int32    `json:"quantity"`
	PriceMode     string   `json:"priceMode"`
	MarkupPct     *float64 `json:"markupPct"`
	SellPrice     int64    `json:"sellPrice"`
	Sent          int64    `json:"sent"`
	Units         int64    `json:"units"`
	Available     int64    `json:"available"`
	ConsentStatus string   `json:"consentStatus"`
}

type WarehouseSale struct {
	ID          string  `json:"id"`
	PlaceID     string  `json:"placeId"`
	PlaceName   string  `json:"placeName"`
	ProductID   string  `json:"productId"`
	SKU         string  `json:"sku"`
	ProductName string  `json:"productName"`
	ArtistID    string  `json:"artistId"`
	ArtistName  string  `json:"artistName"`
	Period      string  `json:"period"`
	Quantity    int32   `json:"quantity"`
	Gross       int64   `json:"gross"`
	Discount    int64   `json:"discount"`
	StorePct    float64 `json:"storePct"`
	EnmassePct  float64 `json:"enmassePct"`
	SplitMode   string  `json:"splitMode"`
	StoreFee    int64   `json:"storeFee"`
	EnmasseFee  int64   `json:"enmasseFee"`
	Net         int64   `json:"net"`
}

type WarehouseOffer struct {
	ProductID  string   `json:"productId"`
	SKU        string   `json:"sku"`
	Name       string   `json:"name"`
	Quantity   int32    `json:"quantity"`
	ListPrice  int64    `json:"listPrice"`
	SellPrice  int64    `json:"sellPrice"`
	PriceMode  string   `json:"priceMode"`
	MarkupPct  *float64 `json:"markupPct"`
	StorePct   float64  `json:"storePct"`
	EnmassePct float64  `json:"enmassePct"`
	SplitMode  string   `json:"splitMode"`
}

type WarehouseConsent struct {
	ID         string           `json:"id"`
	PlaceID    string           `json:"placeId"`
	PlaceName  string           `json:"placeName"`
	ArtistID   string           `json:"artistId"`
	ArtistName string           `json:"artistName"`
	Status     string           `json:"status"`
	SentAt     *string          `json:"sentAt"`
	Deadline   *string          `json:"deadline"`
	CreatedAt  string           `json:"createdAt"`
	Offers     []WarehouseOffer `json:"offers"`
}

type WarehouseStatement struct {
	ID             string          `json:"id"`
	ArtistID       string          `json:"artistId"`
	ArtistName     string          `json:"artistName"`
	Quarter        string          `json:"quarter"`
	Total          int64           `json:"total"`
	PublishedAt    string          `json:"publishedAt"`
	AcknowledgedAt *string         `json:"acknowledgedAt"`
	PaidAt         *string         `json:"paidAt"`
	Reference      *string         `json:"reference"`
	Lines          []WarehouseSale `json:"lines"`
}

type WarehouseArtist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type WarehouseEvent struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	StartsOn *string `json:"startsOn"`
	EndsOn   *string `json:"endsOn"`
}

type WarehouseMissingReport struct {
	ProductID string `json:"productId"`
	SKU       string `json:"sku"`
	Period    string `json:"period"`
}

type WarehousePlaceDetail struct {
	Place          WarehousePlace           `json:"place"`
	Lines          []WarehouseLine          `json:"lines"`
	Sales          []WarehouseSale          `json:"sales"`
	Requests       []WarehouseConsent       `json:"requests"`
	MissingReports []WarehouseMissingReport `json:"missingReports"`
}

type WarehouseBanking struct {
	BankName      string `json:"bankName"`
	Currency      string `json:"currency"`
	AccountHolder string `json:"accountHolder"`
	AccountNumber string `json:"accountNumber"`
	BankAddress   string `json:"bankAddress"`
	SwiftCode     string `json:"swiftCode,omitempty"`
	IBAN          string `json:"iban,omitempty"`
}

type WarehousePreview struct {
	ArtistID       string            `json:"artistId"`
	ArtistName     string            `json:"artistName"`
	Quarter        string            `json:"quarter"`
	Total          int64             `json:"total"`
	Lines          []WarehouseSale   `json:"lines"`
	MissingReports []string          `json:"missingReports"`
	Published      bool              `json:"published"`
	Banking        *WarehouseBanking `json:"banking"`
}

type WarehouseStatementDetail struct {
	Statement WarehouseStatement `json:"statement"`
	Banking   *WarehouseBanking  `json:"banking"`
}

type ArtistConsignment struct {
	Products   []WarehouseProduct   `json:"products"`
	Moves      []WarehouseMove      `json:"moves"`
	Sales      []WarehouseSale      `json:"sales"`
	Requests   []WarehouseConsent   `json:"requests"`
	Statements []WarehouseStatement `json:"statements"`
}

type WarehouseOK struct {
	OK bool `json:"ok"`
}

func whConflict(msg string) error {
	return domain.NewAppError(409, "conflict", msg)
}

func whToday() time.Time {
	return whDateOf(time.Now())
}

func whDateOf(t time.Time) time.Time {
	t = t.In(whZone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func whDay(t time.Time) string {
	return t.Format(time.DateOnly)
}

func whDayPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := whDay(*t)
	return &s
}

func whTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func whIDPtr(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}

func whParseDate(raw, field string) (time.Time, error) {
	d, err := time.Parse(time.DateOnly, raw)
	if err != nil || d.Format(time.DateOnly) != raw {
		return time.Time{}, errField(field + " must be a date in YYYY-MM-DD format")
	}
	if d.Year() < 2023 || d.Year() > 2100 {
		return time.Time{}, errField(field + " must be between 2023 and 2100")
	}
	return d, nil
}

func whPastDate(raw, field string) (time.Time, error) {
	d, err := whParseDate(raw, field)
	if err != nil {
		return time.Time{}, err
	}
	if d.After(whToday()) {
		return time.Time{}, errField(field + " cannot be in the future")
	}
	return d, nil
}

func whParseID(raw, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, errField("invalid " + field)
	}
	return id, nil
}

func whOptionalID(raw *string, field string) (*uuid.UUID, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	id, err := whParseID(*raw, field)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func whText(raw string, max int, required bool, field string) (string, error) {
	s := strings.TrimSpace(raw)
	if required && s == "" {
		return "", errField(field + " is required")
	}
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return "", errField(field + " contains invalid characters")
	}
	if utf8.RuneCountInString(s) > max {
		return "", errField(fmt.Sprintf("%s must be at most %d characters", field, max))
	}
	return s, nil
}

func whPercent(v *float64, max float64, field string) (int32, error) {
	if v == nil {
		return 0, errField(field + " is required")
	}
	n := *v
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > max {
		return 0, errField(fmt.Sprintf("%s must be between 0 and %g", field, max))
	}
	scaled := n * 100
	rounded := math.Round(scaled)
	if math.Abs(scaled-rounded) > 0.000001 {
		return 0, errField(field + " must have at most 2 decimal places")
	}
	return int32(rounded), nil
}

func whPct(v int32) float64 {
	return float64(v) / 100
}

func whMarkupView(mode string, v int32) *float64 {
	if mode != whMarkup {
		return nil
	}
	p := whPct(v)
	return &p
}

func whMoney(v *int64, field string) (int64, error) {
	if v == nil || *v < 0 || *v > whMaxMoney {
		return 0, errField(fmt.Sprintf("%s must be a whole number of rupiah between 0 and %d", field, whMaxMoney))
	}
	return *v, nil
}

func whQuantity(v int32, minimum int32, field string) error {
	if v < minimum {
		return errField(fmt.Sprintf("%s must be at least %d", field, minimum))
	}
	return nil
}

func whMonth(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func whQuarter(d time.Time) time.Time {
	m := time.Month((int(d.Month())-1)/3*3 + 1)
	return time.Date(d.Year(), m, 1, 0, 0, 0, 0, time.UTC)
}

func whParseQuarter(raw string) (time.Time, error) {
	d, err := whParseDate(raw, "quarter")
	if err != nil {
		return time.Time{}, err
	}
	if !d.Equal(whQuarter(d)) {
		return time.Time{}, errField("quarter must be the first day of a calendar quarter")
	}
	return d, nil
}

func whSameDate(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return whDay(*a) == whDay(*b)
}

type whRates struct {
	Store   int32
	Enmasse int32
	Mode    string
}

func whSplit(net int64, r whRates) (int64, int64) {
	storeFee := (net*int64(r.Store) + 5000) / 10000
	if r.Mode == whThreeWay {
		fee := (net*int64(r.Enmasse) + 5000) / 10000
		return storeFee, min(fee, net-storeFee)
	}
	return storeFee, ((net-storeFee)*int64(r.Enmasse) + 5000) / 10000
}

func whCeilDiv(n, d int64) int64 {
	return (n + d - 1) / d
}

func whGrossPrice(list int64, store int32) (int64, error) {
	if store >= 10000 {
		return 0, errField("a 100% store fee cannot be covered by a higher price")
	}
	return whCheckPrice(whCeilDiv(list*10000, int64(10000-store)))
}

func whMarkupPrice(list int64, markup int32) (int64, error) {
	return whCheckPrice(whCeilDiv(list*int64(10000+markup), 10000))
}

func whCheckPrice(p int64) (int64, error) {
	if p < 0 || p > whMaxMoney {
		return 0, errField("selling price is too high")
	}
	return p, nil
}

func whEquivalent(r whRates) int64 {
	if r.Mode == whThreeWay {
		return int64(r.Enmasse) * 10000
	}
	return int64(r.Enmasse) * int64(10000-r.Store)
}
