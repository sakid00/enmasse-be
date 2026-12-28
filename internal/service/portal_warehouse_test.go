package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/sakid00/enmasse-be/internal/store"
)

func whPtr[T any](v T) *T { return &v }

func TestWarehouseSplit(t *testing.T) {
	tests := []struct {
		name           string
		net            int64
		rates          whRates
		store, enmasse int64
	}{
		{"after store", 100000, whRates{2000, 3000, whAfterStore}, 20000, 24000},
		{"three way", 100000, whRates{2000, 3000, whThreeWay}, 20000, 30000},
		{"half rounds up", 5, whRates{1000, 0, whAfterStore}, 1, 0},
		{"fractional", 101, whRates{1250, 1250, whAfterStore}, 13, 11},
		{"three way capped", 1, whRates{5000, 5000, whThreeWay}, 1, 0},
		{"zero", 0, whRates{2000, 3000, whThreeWay}, 0, 0},
		{"full store fee", 999, whRates{10000, 5000, whAfterStore}, 999, 0},
		{"maximum", whMaxMoney, whRates{0, 10000, whAfterStore}, 0, whMaxMoney},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, e := whSplit(tt.net, tt.rates)
			if s != tt.store || e != tt.enmasse {
				t.Fatalf("got store=%d enmasse=%d, want store=%d enmasse=%d", s, e, tt.store, tt.enmasse)
			}
		})
	}
}

func TestWarehousePlanPrices(t *testing.T) {
	product := store.WHProductsRow{ListPrice: 100001}
	tests := []struct {
		name  string
		store int32
		in    WarehousePlanInput
		want  int64
		fail  bool
	}{
		{"list", 2000, WarehousePlanInput{PriceMode: whList}, 100001, false},
		{"gross up", 2000, WarehousePlanInput{PriceMode: whGrossUp}, 125002, false},
		{"manual", 2000, WarehousePlanInput{PriceMode: whGrossUp, SellPrice: whPtr[int64](130000)}, 130000, false},
		{"manual below list", 2000, WarehousePlanInput{PriceMode: whGrossUp, SellPrice: whPtr[int64](100000)}, 0, true},
		{"gross up impossible", 10000, WarehousePlanInput{PriceMode: whGrossUp}, 0, true},
		{"markup", 2000, WarehousePlanInput{PriceMode: whMarkup, MarkupPct: whPtr(12.5)}, 112502, false},
		{"markup missing", 2000, WarehousePlanInput{PriceMode: whMarkup}, 0, true},
		{"markup zero", 2000, WarehousePlanInput{PriceMode: whMarkup, MarkupPct: whPtr(0.0)}, 0, true},
		{"markup too high", 2000, WarehousePlanInput{PriceMode: whMarkup, MarkupPct: whPtr(1000.01)}, 0, true},
		{"unknown", 2000, WarehousePlanInput{PriceMode: "other"}, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := store.WHLinesRow{PriceMode: tt.in.PriceMode}
			err := whSetPlanPrice(&l, store.WHPlacesRow{StorePct: tt.store}, product, tt.in)
			if (err != nil) != tt.fail {
				t.Fatalf("error = %v, want failure %v", err, tt.fail)
			}
			if !tt.fail && l.SellPrice != tt.want {
				t.Fatalf("price = %d, want %d", l.SellPrice, tt.want)
			}
		})
	}
}

func TestWarehousePlaceValidation(t *testing.T) {
	base := WarehousePlaceInput{
		Kind: whEvent, Name: "Fair", StartsOn: "2026-12-01", EndsOn: whPtr("2026-12-03"),
		StorePct: whPtr(20.0), EnmassePct: whPtr(12.5), SplitMode: whAfterStore,
	}
	tests := []struct {
		name   string
		change func(*WarehousePlaceInput)
		fail   bool
	}{
		{"valid event", func(*WarehousePlaceInput) {}, false},
		{"valid store", func(p *WarehousePlaceInput) { p.Kind = whStore; p.EndsOn = nil }, false},
		{"warehouse kind", func(p *WarehousePlaceInput) { p.Kind = "warehouse" }, true},
		{"empty name", func(p *WarehousePlaceInput) { p.Name = " " }, true},
		{"event without end", func(p *WarehousePlaceInput) { p.EndsOn = nil }, true},
		{"end before start", func(p *WarehousePlaceInput) { p.EndsOn = whPtr("2026-11-30") }, true},
		{"store with end", func(p *WarehousePlaceInput) { p.Kind = whStore }, true},
		{"missing percentage", func(p *WarehousePlaceInput) { p.StorePct = nil }, true},
		{"too many decimals", func(p *WarehousePlaceInput) { p.StorePct = whPtr(1.234) }, true},
		{"negative percentage", func(p *WarehousePlaceInput) { p.EnmassePct = whPtr(-1.0) }, true},
		{"three way exceeds 100", func(p *WarehousePlaceInput) {
			p.SplitMode = whThreeWay
			p.StorePct = whPtr(60.0)
			p.EnmassePct = whPtr(50.0)
		}, true},
		{"after store above 100 combined", func(p *WarehousePlaceInput) {
			p.StorePct = whPtr(60.0)
			p.EnmassePct = whPtr(50.0)
		}, false},
		{"store linked to event", func(p *WarehousePlaceInput) {
			p.Kind = whStore
			p.EndsOn = nil
			p.EventListID = whPtr(uuid.NewString())
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := base
			tt.change(&in)
			_, err := in.parse(in.Kind)
			if (err != nil) != tt.fail {
				t.Fatalf("error = %v, want failure %v", err, tt.fail)
			}
		})
	}
}

func TestWarehouseInputValidation(t *testing.T) {
	today := whDay(whToday())
	future := whDay(whToday().AddDate(0, 0, 1))
	place := uuid.NewString()
	request := uuid.NewString()

	moves := []struct {
		name string
		in   WarehouseMoveInput
		fail bool
	}{
		{"intake", WarehouseMoveInput{RequestID: request, Kind: whIntake, Quantity: 1, Day: today}, false},
		{"bring back", WarehouseMoveInput{RequestID: request, Kind: whTransfer, PlaceID: &place, Quantity: 1, Day: today}, false},
		{"transfer from warehouse", WarehouseMoveInput{RequestID: request, Kind: whTransfer, Quantity: 1, Day: today}, true},
		{"intake at place", WarehouseMoveInput{RequestID: request, Kind: whIntake, PlaceID: &place, Quantity: 1, Day: today}, true},
		{"future", WarehouseMoveInput{RequestID: request, Kind: whIntake, Quantity: 1, Day: future}, true},
		{"zero", WarehouseMoveInput{RequestID: request, Kind: whDamage, Day: today}, true},
		{"bad request id", WarehouseMoveInput{RequestID: "x", Kind: whReturn, Quantity: 1, Day: today}, true},
		{"invalid date", WarehouseMoveInput{RequestID: request, Kind: whReturn, Quantity: 1, Day: "2026-02-30"}, true},
	}
	for _, tt := range moves {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.in.parse(uuid.New())
			if (err != nil) != tt.fail {
				t.Fatalf("error = %v, want failure %v", err, tt.fail)
			}
		})
	}

	product := uuid.NewString()
	sales := []struct {
		name string
		in   WarehouseSaleInput
		fail bool
	}{
		{"valid", WarehouseSaleInput{ProductID: product, Quantity: whPtr[int32](1), Gross: whPtr[int64](100), Discount: whPtr[int64](10)}, false},
		{"zero report", WarehouseSaleInput{ProductID: product, Quantity: whPtr[int32](0), Gross: whPtr[int64](0), Discount: whPtr[int64](0)}, false},
		{"discount too high", WarehouseSaleInput{ProductID: product, Quantity: whPtr[int32](1), Gross: whPtr[int64](100), Discount: whPtr[int64](101)}, true},
		{"gross without units", WarehouseSaleInput{ProductID: product, Quantity: whPtr[int32](0), Gross: whPtr[int64](100), Discount: whPtr[int64](0)}, true},
		{"missing quantity", WarehouseSaleInput{ProductID: product, Gross: whPtr[int64](0), Discount: whPtr[int64](0)}, true},
	}
	for _, tt := range sales {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.in.parse()
			if (err != nil) != tt.fail {
				t.Fatalf("error = %v, want failure %v", err, tt.fail)
			}
		})
	}

	for _, tt := range []struct {
		raw string
		ok  bool
	}{{"2026-01-01", true}, {"2026-10-01", true}, {"2026-02-01", false}, {"2026-Q1", false}, {"", false}} {
		if _, err := whParseQuarter(tt.raw); (err == nil) != tt.ok {
			t.Errorf("quarter %q: error = %v", tt.raw, err)
		}
	}
}

func TestWarehouseConsentClock(t *testing.T) {
	sent := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	stamp := pgtype.Timestamptz{Time: sent, Valid: true}
	tests := []struct {
		name string
		r    store.WarehouseConsentRequest
		now  time.Time
		want string
	}{
		{"unsent", store.WarehouseConsentRequest{}, sent.Add(1000 * time.Hour), whUnsent},
		{"pending", store.WarehouseConsentRequest{SentAt: stamp}, sent.Add(168*time.Hour - time.Second), whPending},
		{"automatic", store.WarehouseConsentRequest{SentAt: stamp}, sent.Add(168 * time.Hour), whAutoApproved},
		{"declined", store.WarehouseConsentRequest{SentAt: stamp, Decision: whPtr(whDeclined)}, sent.Add(200 * time.Hour), whDeclined},
	}
	for _, tt := range tests {
		if got := whRequestState(tt.r, tt.now); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, got, tt.want)
		}
	}
	if got := whDay(whDateOf(sent)); got != "2026-12-02" {
		t.Errorf("Jakarta date = %s, want 2026-12-02", got)
	}
}
