package http

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/sakid00/enmasse-be/internal/auth"
	"github.com/sakid00/enmasse-be/internal/config"
	"github.com/sakid00/enmasse-be/internal/datacrypt"
	"github.com/sakid00/enmasse-be/internal/mail"
	"github.com/sakid00/enmasse-be/internal/service"
	"github.com/sakid00/enmasse-be/internal/store"
)

const (
	whTestSecret = "warehouse-test-access-secret-32-bytes"
	whTestIssuer = "https://warehouse.test"
)

type whTestMail struct {
	mail.Mailer
	mu       sync.Mutex
	fail     bool
	messages []mail.ConsentEmail
	check    func()
}

func (m *whTestMail) SendConsignmentConsent(_ context.Context, _ string, e mail.ConsentEmail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.check != nil {
		m.check()
	}
	if m.fail {
		return errors.New("delivery failed")
	}
	m.messages = append(m.messages, e)
	return nil
}

type whFixture struct {
	t       *testing.T
	db      *store.DB
	router  http.Handler
	mail    *whTestMail
	admin   string
	staff   string
	finance string
	viewer  string
	artistA string
	artistB string
	tokenA  string
	tokenB  string
	event   string
	today   time.Time
}

func whTestDB(t *testing.T) *store.DB {
	t.Helper()
	adminURL := os.Getenv("ENMASSE_WAREHOUSE_TEST_ADMIN_URL")
	if adminURL == "" {
		t.Skip("set ENMASSE_WAREHOUSE_TEST_ADMIN_URL to run disposable Postgres integration tests")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	const name = "enmasse_warehouse_test"
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		_ = admin.Close(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop test database: %v", err)
		}
		_ = admin.Close(context.Background())
	})
	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	db, err := store.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	sqlDB := stdlib.OpenDBFromPool(db.Pool)
	defer func(db *sql.DB) { _ = db.Close() }(sqlDB)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetLogger(goose.NopLogger())
	if err := goose.Up(sqlDB, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	return db
}

func (f *whFixture) exec(query string) {
	f.t.Helper()
	if _, err := f.db.Pool.Exec(context.Background(), query); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
}

func (f *whFixture) scalar(query string) string {
	f.t.Helper()
	var out string
	if err := f.db.Pool.QueryRow(context.Background(), query).Scan(&out); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
	return out
}

func (f *whFixture) user(role string) string {
	id := uuid.NewString()
	f.exec(fmt.Sprintf(`INSERT INTO users (id,email,password_hash,role,handle) VALUES ('%s','%s@example.test','hash','%s','%s')`, id, id, role, id))
	return id
}

func whToken(t *testing.T, user string, artist bool) string {
	t.Helper()
	mint := auth.MintPortalAccess
	if artist {
		mint = auth.MintArtistPortalAccess
	}
	token, err := mint(whTestSecret, whTestIssuer, user, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (f *whFixture) staffUser(role string, perms ...string) string {
	user := f.user("internal")
	internal := uuid.NewString()
	f.exec(fmt.Sprintf(`INSERT INTO user_internal (id,user_id,first_name,last_name) VALUES ('%s','%s','Test','Staff')`, internal, user))
	var roleID string
	if role == "god_admin" {
		roleID = f.scalar(`SELECT id::text FROM roles WHERE slug='god_admin'`)
	} else {
		roleID = uuid.NewString()
		f.exec(fmt.Sprintf(`INSERT INTO roles (id,slug,name) VALUES ('%s','%s','Test role')`, roleID, roleID))
	}
	f.exec(fmt.Sprintf(`INSERT INTO user_roles (user_internal_id,role_id) VALUES ('%s','%s')`, internal, roleID))
	for _, p := range perms {
		f.exec(fmt.Sprintf(`INSERT INTO role_permissions (role_id,permission_id) SELECT '%s',id FROM permissions WHERE slug='%s'`, roleID, p))
	}
	return whToken(f.t, user, false)
}

func (f *whFixture) artistUser(name string) (string, string) {
	user := f.user("artist")
	id := uuid.NewString()
	f.exec(fmt.Sprintf(`INSERT INTO artists (id,user_id,artist_name) VALUES ('%s','%s','%s')`, id, user, name))
	f.exec(fmt.Sprintf(`INSERT INTO event_artists (event_list_id,artist_id,source) VALUES ('%s','%s','registered')`, f.event, id))
	return id, whToken(f.t, user, true)
}

func newWHFixture(t *testing.T) *whFixture {
	t.Helper()
	db := whTestDB(t)
	key := strings.Repeat("ab", 32)
	m := &whTestMail{}
	svc := service.NewPortalService(db, &config.Config{PublicAppURL: "https://portal.example.test/", ArtistDataKey: key}, nil, m)
	now := time.Now().In(time.FixedZone("WIB", 7*3600))
	f := &whFixture{
		t: t, db: db, mail: m,
		router: NewRouter(nil, svc, RouterOptions{JWTAccessSecret: whTestSecret, JWTIssuer: whTestIssuer}),
		today:  time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC),
		event:  uuid.NewString(),
	}
	f.exec(fmt.Sprintf(`INSERT INTO event_list (id,name) VALUES ('%s','Linked fair')`, f.event))
	f.admin = f.staffUser("god_admin")
	f.staff = f.staffUser("", "warehouse.view", "warehouse.create", "warehouse.update", "warehouse.delete")
	f.finance = f.staffUser("", "consignment_finance.view", "consignment_finance.update")
	f.viewer = f.staffUser("", "warehouse.view")
	f.artistA, f.tokenA = f.artistUser("Artist Alpha")
	f.artistB, f.tokenB = f.artistUser("Artist Beta")

	box, err := datacrypt.New(key, false)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := box.Encrypt("123456789")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Pool.Exec(context.Background(), `INSERT INTO artist_payouts
		(artist_id,bank_name,currency,bank_address_ciphertext,account_holder_ciphertext,account_number_ciphertext,swift_code_ciphertext,iban_ciphertext,routing_number_ciphertext,branch_code_ciphertext)
		VALUES ($1,'Test Bank','IDR',$2,$2,$2,$2,$2,$2,$2)`, f.artistA, enc)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *whFixture) day(offset int) string {
	return f.today.AddDate(0, 0, offset).Format(time.DateOnly)
}

func (f *whFixture) raw(token, method, path, body string) *httptest.ResponseRecorder {
	if !strings.HasPrefix(path, "/artist/") {
		path = "/warehouse" + path
	}
	req := httptest.NewRequest(method, "/v1/portal"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Portal-Version", "1.0.0")
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *whFixture) call(token, method, path, body string, want int) []byte {
	f.t.Helper()
	rec := f.raw(token, method, path, body)
	if rec.Code != want {
		f.t.Fatalf("%s %s: got %d, want %d; request=%s; response=%s", method, path, rec.Code, want, body, rec.Body.String())
	}
	return rec.Body.Bytes()
}

func whDecode[T any](t *testing.T, b []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("decode %s: %v", b, err)
	}
	return v
}

type whTestList[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

func (f *whFixture) product(artist, sku string, initial int) string {
	f.t.Helper()
	b := f.call(f.staff, "POST", "/products", fmt.Sprintf(
		`{"artistId":%q,"sku":%q,"name":"Product %s","listPrice":100000,"initialQuantity":%d,"reason":"create product"}`,
		artist, sku, sku, initial), http.StatusCreated)
	return whDecode[service.WarehouseProduct](f.t, b).ID
}

func (f *whFixture) place(kind, name, start, end string) string {
	f.t.Helper()
	ends := "null"
	if end != "" {
		ends = fmt.Sprintf("%q", end)
	}
	b := f.call(f.staff, "POST", "/places", fmt.Sprintf(
		`{"kind":%q,"name":%q,"startsOn":%q,"endsOn":%s,"storePct":20,"enmassePct":12.5,"splitMode":"after_store","reason":"create place"}`,
		kind, name, start, ends), http.StatusCreated)
	return whDecode[service.WarehousePlace](f.t, b).ID
}

func (f *whFixture) detail(place string) service.WarehousePlaceDetail {
	f.t.Helper()
	return whDecode[service.WarehousePlaceDetail](f.t, f.call(f.staff, "GET", "/places/"+place, "", 200))
}

func (f *whFixture) getProduct(id string) service.WarehouseProduct {
	f.t.Helper()
	b := f.call(f.staff, "GET", "/products?filter=all", "", 200)
	for _, p := range whDecode[whTestList[service.WarehouseProduct]](f.t, b).Items {
		if p.ID == id {
			return p
		}
	}
	f.t.Fatalf("product %s not found", id)
	return service.WarehouseProduct{}
}

func (f *whFixture) plan(place, product string, qty int) {
	f.t.Helper()
	f.call(f.staff, "PUT", "/places/"+place+"/plan/"+product,
		fmt.Sprintf(`{"quantity":%d,"priceMode":"list","reason":"plan stock"}`, qty), 200)
}

func whSendBody(product, request, day string, qty int) string {
	return fmt.Sprintf(`{"day":%q,"lines":[{"requestId":%q,"productId":%q,"quantity":%d}],"reason":"send stock"}`,
		day, request, product, qty)
}

func (f *whFixture) decide(token, request, decision string, want int) {
	f.t.Helper()
	f.call(token, "POST", "/artist/consignment/requests/"+request, fmt.Sprintf(`{"decision":%q}`, decision), want)
}

func (f *whFixture) move(product, body string, want int) []byte {
	f.t.Helper()
	return f.call(f.staff, "POST", "/products/"+product+"/moves", body, want)
}

func whMoveBody(kind, place, day string, qty int) string {
	p := "null"
	if place != "" {
		p = fmt.Sprintf("%q", place)
	}
	return fmt.Sprintf(`{"requestId":%q,"kind":%q,"placeId":%s,"quantity":%d,"day":%q,"note":"internal note","reason":"record movement"}`,
		uuid.NewString(), kind, p, qty, day)
}

func TestWarehouseIntegration(t *testing.T) {
	f := newWHFixture(t)
	t.Run("feature flags", f.testFlags)
	f.exec(`INSERT INTO feature_flags (key,enabled,roll_percentage,description,version)
		VALUES ('WAREHOUSE',true,100,'Warehouse','')
		ON CONFLICT (key) DO UPDATE SET enabled=true,roll_percentage=100,version=''`)
	t.Run("permissions", f.testPermissions)
	t.Run("product import", f.testProductImport)
	t.Run("event lifecycle", f.testEventLifecycle)
	t.Run("store and consent", f.testStore)
	t.Run("concurrency and backdating", f.testConcurrency)
}

func (f *whFixture) warehouseRoutes() []string {
	f.t.Helper()
	router, ok := f.router.(chi.Routes)
	if !ok {
		f.t.Fatal("router does not expose routes")
	}
	var out []string
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.Contains(route, "/v1/portal/warehouse/") || strings.Contains(route, "/v1/portal/artist/consignment") {
			route = strings.TrimPrefix(route, "/v1/portal")
			route = strings.ReplaceAll(route, "{id}", uuid.Nil.String())
			route = strings.ReplaceAll(route, "{productId}", uuid.Nil.String())
			if !strings.HasPrefix(route, "/artist/") {
				route = strings.TrimPrefix(route, "/warehouse")
			}
			out = append(out, method+" "+route)
		}
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f *whFixture) testFlags(t *testing.T) {
	routes := f.warehouseRoutes()
	if len(routes) != 26 {
		t.Fatalf("got %d warehouse routes: %v", len(routes), routes)
	}
	states := []struct {
		name string
		sql  string
		on   bool
	}{
		{"default off", `UPDATE feature_flags SET enabled=false WHERE key='WAREHOUSE'`, false},
		{"on", `UPDATE feature_flags SET enabled=true,roll_percentage=100 WHERE key='WAREHOUSE'`, true},
		{"missing", `DELETE FROM feature_flags WHERE key='WAREHOUSE'`, false},
	}
	for _, state := range states {
		f.exec(state.sql)
		for _, route := range routes {
			method, path, _ := strings.Cut(route, " ")
			token := f.admin
			if strings.HasPrefix(path, "/artist/") {
				token = f.tokenA
			}
			rec := f.raw(token, method, path, `{}`)
			if !state.on && rec.Code != http.StatusForbidden {
				t.Errorf("%s: %s got %d, want 403", state.name, route, rec.Code)
			}
			if state.on && rec.Code == http.StatusForbidden {
				t.Errorf("%s: %s unexpectedly forbidden: %s", state.name, route, rec.Body.String())
			}
		}
	}
	f.exec(`INSERT INTO feature_flags (key,enabled,roll_percentage,description,version) VALUES ('WAREHOUSE',false,0,'Warehouse','')`)
}

func (f *whFixture) testPermissions(t *testing.T) {
	for _, route := range f.warehouseRoutes() {
		method, path, _ := strings.Cut(route, " ")
		if strings.HasPrefix(path, "/artist/") {
			f.call(f.admin, method, path, `{}`, 403)
			continue
		}
		f.call(f.tokenA, method, path, `{}`, 403)
		if strings.HasPrefix(path, "/statements") {
			f.call(f.staff, method, path, `{}`, 403)
		} else if path != "/artists" {
			f.call(f.finance, method, path, `{}`, 403)
		}
		if method != http.MethodGet {
			f.call(f.viewer, method, path, `{}`, 403)
		}
	}
	for _, path := range []string{"/artists", "/events", "/products", "/places"} {
		b := f.call(f.viewer, "GET", path+"?q=no-such-record", "", 200)
		if !strings.Contains(string(b), `"items":[]`) {
			t.Errorf("%s did not return an empty array: %s", path, b)
		}
	}
	f.call(f.finance, "GET", "/artists", "", 200)
	f.call(f.finance, "GET", "/statements", "", 200)
	f.call(f.viewer, "GET", "/products?limit=101", "", 400)
	f.call(f.staff, "POST", "/products", fmt.Sprintf(`{"artistId":%q,"sku":"X","name":"X","listPrice":1}`, f.artistA), 400)
}

func (f *whFixture) importBody(filename, csv string) string {
	f.t.Helper()
	b, err := json.Marshal(map[string]string{"filename": filename, "csv": csv, "reason": "import products"})
	if err != nil {
		f.t.Fatal(err)
	}
	return string(b)
}

func (f *whFixture) productCount() int {
	f.t.Helper()
	b := f.call(f.staff, "GET", "/products?filter=all&limit=100", "", 200)
	return whDecode[whTestList[service.WarehouseProduct]](f.t, b).Total
}

func (f *whFixture) testProductImport(t *testing.T) {
	csv := "sku,name,list_price,initial_quantity\nIMP-MUG,Ceramic mug,150000,4\nIMP-PRINT,A3 print,85000,\n"
	before := f.productCount()
	f.call(f.viewer, "POST", "/products/import", f.importBody("artist-alpha.csv", csv), 403)
	f.call(f.staff, "POST", "/products/import", f.importBody("nobody.csv", csv), 400)
	f.call(f.staff, "POST", "/products/import", f.importBody("Artist Alpha.csv", csv), 400)
	if f.productCount() != before {
		t.Fatal("rejected import changed the catalogue")
	}

	got := whDecode[service.WarehouseProductImport](t, f.call(f.staff, "POST", "/products/import", f.importBody("artist-alpha.csv", csv), http.StatusCreated))
	if got.Created != 2 || got.ArtistID != f.artistA || got.ArtistName != "Artist Alpha" {
		t.Fatalf("import = %+v", got)
	}
	if f.productCount() != before+2 {
		t.Fatal("successful import did not create both products")
	}

	bad := "sku,name,list_price,initial_quantity\nIMP-NEW,New print,100000,1\nIMP-MUG,Duplicate mug,100000,1\n"
	f.call(f.staff, "POST", "/products/import", f.importBody("artist-alpha.csv", bad), 400)
	if f.productCount() != before+2 {
		t.Fatal("partial import wrote products")
	}

	twin, _ := f.artistUser("Artist Alpha")
	f.call(f.staff, "POST", "/products/import", f.importBody("artist-alpha.csv", "sku,name,list_price,initial_quantity\nIMP-TWIN,Twin,1,0\n"), 400)
	f.exec(fmt.Sprintf(`DELETE FROM event_artists WHERE artist_id='%s'`, twin))
	f.exec(fmt.Sprintf(`DELETE FROM artists WHERE id='%s'`, twin))
	f.exec(`UPDATE warehouse_products SET deleted=TRUE, updated_at=NOW() WHERE sku IN ('IMP-MUG','IMP-PRINT')`)
}

func (f *whFixture) previousQuarter() string {
	m := time.Month((int(f.today.Month())-1)/3*3 + 1)
	return time.Date(f.today.Year(), m, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -3, 0).Format(time.DateOnly)
}

func (f *whFixture) testEventLifecycle(t *testing.T) {
	q := f.previousQuarter()
	a := f.product(f.artistA, "EV-A", 0)
	b := f.product(f.artistB, "EV-B", 3)
	f.call(f.staff, "POST", "/products", fmt.Sprintf(`{"artistId":%q,"sku":"ev-a","name":"Duplicate","listPrice":1,"reason":"duplicate"}`, f.artistA), 409)

	f.testIntakeRetry(t, a, q)

	place := f.place("event", "Past fair", q, q)
	f.call(f.staff, "PATCH", "/places/"+place, fmt.Sprintf(
		`{"kind":"event","name":"Past fair","eventListId":%q,"startsOn":%q,"endsOn":%q,"storePct":20,"enmassePct":12.5,"splitMode":"after_store","reason":"link event"}`,
		f.event, q, q), 200)

	f.testEventPlanning(t, place, a, b)

	send := whSendBody(a, uuid.NewString(), q, 8)
	f.call(f.staff, "POST", "/places/"+place+"/send", send, 409)

	d := f.detail(place)
	for _, r := range d.Requests {
		if r.ArtistID == f.artistA {
			f.decide(f.tokenB, r.ID, "approved", 404)
			f.decide(f.tokenA, r.ID, "approved", 200)
		}
	}
	f.call(f.staff, "POST", "/places/"+place+"/send", send, 200)
	f.call(f.staff, "POST", "/places/"+place+"/send", send, 200)
	if p := f.getProduct(a); p.WarehouseQuantity != 2 || p.ConsignedQuantity != 8 {
		t.Fatalf("after send: %+v", p)
	}
	f.plan(place, b, 0)

	f.call(f.staff, "DELETE", "/places/"+place, `{"reason":"delete"}`, 409)
	f.call(f.staff, "POST", "/places/"+place+"/close", `{"lines":[],"reason":"close"}`, 409)

	sale := fmt.Sprintf(`{"lines":[{"productId":%q,"quantity":3,"gross":300000,"discount":20000}],"reason":"record sales"}`, a)
	f.call(f.staff, "PUT", "/places/"+place+"/sales", sale, 200)
	d = f.detail(place)
	if len(d.Sales) != 1 {
		t.Fatalf("sales: %+v", d.Sales)
	}
	// 280000 * 20%% = 56000; remaining 224000 * 12.5%% = 28000.
	if s := d.Sales[0]; s.StoreFee != 56000 || s.EnmasseFee != 28000 || s.Net != 196000 {
		t.Fatalf("sale split: %+v", s)
	}

	f.testEventClose(t, place, a, q)
}

func (f *whFixture) changeEventTerms(place, product, q string) {
	f.t.Helper()
	f.call(f.staff, "PATCH", "/places/"+place, fmt.Sprintf(
		`{"name":"Past fair","startsOn":%q,"endsOn":%q,"storePct":10,"enmassePct":10,"splitMode":"three_way","reason":"change terms"}`, q, q), 200)
	for _, r := range f.detail(place).Requests {
		if r.Status == "pending" && r.ArtistID == f.artistA {
			f.decide(f.tokenA, r.ID, "approved", 200)
		}
	}
	correct := fmt.Sprintf(`{"lines":[{"productId":%q,"quantity":3,"gross":300000,"discount":20000}],"reason":"correct sales"}`, product)
	f.call(f.staff, "PUT", "/places/"+place+"/sales", correct, 200)
	if s := f.detail(place).Sales[0]; s.SplitMode != "after_store" || s.StorePct != 20 {
		f.t.Fatalf("correction changed saved rates: %+v", s)
	}
	recalc := strings.Replace(correct, `"discount":20000`, `"discount":20000,"recalculate":true`, 1)
	f.call(f.staff, "PUT", "/places/"+place+"/sales", recalc, 200)
	if s := f.detail(place).Sales[0]; s.SplitMode != "three_way" || s.Net != 224000 {
		f.t.Fatalf("recalculation: %+v", s)
	}
}

func (f *whFixture) testStatement(t *testing.T, product, q string) {
	path := "/statements/preview?artistId=" + f.artistA + "&quarter=" + q
	p := whDecode[service.WarehousePreview](t, f.call(f.finance, "GET", path, "", 200))
	if p.Total != 224000 || p.Published || p.Banking == nil || p.Banking.AccountNumber != "123456789" {
		t.Fatalf("preview mismatch: total=%d published=%v", p.Total, p.Published)
	}
	publish := func(total int) string {
		return fmt.Sprintf(`{"artistId":%q,"quarter":%q,"expectedTotal":%d,"reason":"publish statement"}`, f.artistA, q, total)
	}
	f.call(f.finance, "POST", "/statements", publish(1), 409)
	st := whDecode[service.WarehouseStatement](t, f.call(f.finance, "POST", "/statements", publish(224000), 201))
	f.call(f.finance, "POST", "/statements", publish(224000), 409)
	f.call(f.finance, "GET", "/statements/"+st.ID, "", 200)
	f.call(f.finance, "GET", "/statements?quarter="+q+"&q=Alpha", "", 200)

	pay := `{"reference":"TRANSFER-1","reason":"record payment"}`
	f.call(f.finance, "POST", "/statements/"+st.ID+"/pay", pay, 409)
	ack := "/artist/consignment/statements/" + st.ID + "/acknowledge"
	f.call(f.tokenB, "POST", ack, `{}`, 404)
	f.call(f.tokenA, "POST", ack, `{}`, 200)
	f.call(f.finance, "POST", "/statements/"+st.ID+"/pay", pay, 200)
	f.call(f.finance, "POST", "/statements/"+st.ID+"/pay", pay, 409)

	f.testStatementIsolation(t, product, q, st.ID)
}

func (f *whFixture) testStore(t *testing.T) {
	p := f.product(f.artistB, "ST-B", 5)
	storeID := f.place("store", "Current store", f.day(0), "")

	req := f.testStoreEmailRetry(t, storeID, p)
	var d service.WarehousePlaceDetail

	f.plan(storeID, p, 4)
	if d = f.detail(storeID); len(d.Requests) != 1 || d.Requests[0].ID != req {
		t.Fatalf("quantity change created a request: %+v", d.Requests)
	}

	f.decide(f.tokenB, req, "declined", 200)
	f.call(f.staff, "POST", "/places/"+storeID+"/consent", `{"reason":"retry email"}`, 200)
	f.plan(storeID, p, 3)
	if d = f.detail(storeID); len(d.Requests) != 1 || d.Lines[0].ConsentStatus != "declined" {
		t.Fatalf("decline did not persist: %+v", d)
	}
	f.call(f.staff, "POST", "/places/"+storeID+"/send", whSendBody(p, uuid.NewString(), f.day(0), 1), 409)

	f.call(f.staff, "PUT", "/places/"+storeID+"/plan/"+p,
		`{"quantity":3,"priceMode":"markup","markupPct":10,"reason":"change price"}`, 200)
	d = f.detail(storeID)
	var pending string
	for _, r := range d.Requests {
		if r.Status == "pending" {
			pending = r.ID
		}
	}
	if pending == "" {
		t.Fatal("price change did not create a consent request")
	}
	f.decide(f.tokenB, req, "approved", 409)
	f.exec(fmt.Sprintf(`UPDATE warehouse_consent_requests SET sent_at=clock_timestamp()-interval '168 hours' WHERE id='%s'`, pending))
	if d = f.detail(storeID); d.Lines[0].ConsentStatus != "auto_approved" || d.Lines[0].SellPrice != 110000 {
		t.Fatalf("automatic approval: %+v", d.Lines)
	}
	f.call(f.staff, "POST", "/places/"+storeID+"/send", whSendBody(p, uuid.NewString(), f.day(0), 3), 200)

	f.testStoreSales(t, storeID, p)
}

func (f *whFixture) testConcurrency(t *testing.T) {
	p := f.product(f.artistA, "CON-A", 0)
	f.move(p, whMoveBody("intake", "", f.day(-3), 5), 200)
	place := f.place("store", "Concurrent store", f.day(-3), "")
	f.plan(place, p, 5)
	f.decide(f.tokenA, f.detail(place).Requests[0].ID, "approved", 200)

	const n = 6
	codes := make([]int, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes[i] = f.raw(f.staff, "POST", "/places/"+place+"/send",
				whSendBody(p, uuid.NewString(), f.day(-2), 2)).Code
		}()
	}
	close(start)
	wg.Wait()
	success := 0
	for _, c := range codes {
		switch c {
		case 200:
			success++
		case 409:
		default:
			t.Errorf("unexpected concurrent status %d", c)
		}
	}
	if success != 2 {
		t.Fatalf("successful concurrent sends = %d, want 2; codes=%v", success, codes)
	}

	// Current stock is 1, but no stock existed before the intake three days ago.
	f.move(p, whMoveBody("damage", "", f.day(-4), 1), 409)
	f.move(p, whMoveBody("intake", "", f.day(1), 1), 400)
	f.call(f.staff, "POST", "/places/"+place+"/send", whSendBody(p, uuid.NewString(), f.day(-3), 1), 200)

	// A later intake increases today's balance, but cannot cover a withdrawal
	// dated before that intake.
	f.move(p, whMoveBody("intake", "", f.day(0), 4), 200)
	f.move(p, whMoveBody("return", "", f.day(-1), 1), 409)
	f.move(p, whMoveBody("return", "", f.day(0), 1), 200)
	if got := f.getProduct(p); got.WarehouseQuantity != 3 || got.ConsignedQuantity != 5 {
		t.Fatalf("final balances: %+v", got)
	}
}

func (f *whFixture) testEventClose(t *testing.T, place, a, q string) {
	f.changeEventTerms(place, a, q)
	f.call(f.staff, "POST", "/places/"+place+"/close",
		fmt.Sprintf(`{"lines":[{"productId":%q,"missing":1,"note":""}],"reason":"close"}`, a), 400)
	f.call(f.staff, "POST", "/places/"+place+"/close",
		fmt.Sprintf(`{"lines":[{"productId":%q,"missing":1,"note":"lost at fair"}],"reason":"close"}`, a), 200)
	if p := f.getProduct(a); p.WarehouseQuantity != 6 || p.ConsignedQuantity != 0 {
		t.Fatalf("after close: %+v", p)
	}
	if d := f.detail(place); d.Place.Status != "closed" || d.Place.Quantity != 0 {
		t.Fatalf("closed place: %+v", d.Place)
	}
	f.testStatement(t, a, q)
}

func (f *whFixture) testStatementIsolation(t *testing.T, product, q, statementID string) {
	// A new event in the published quarter cannot receive this artist's stock.
	locked := f.place("event", "Locked quarter fair", q, q)
	f.plan(locked, product, 1)
	for _, r := range f.detail(locked).Requests {
		f.decide(f.tokenA, r.ID, "approved", 200)
	}
	f.call(f.staff, "POST", "/places/"+locked+"/send", whSendBody(product, uuid.NewString(), q, 1), 409)
	f.call(f.staff, "DELETE", "/places/"+locked, `{"reason":"remove unused place"}`, 200)

	f.checkArtistIsolation(t, product, statementID)
}

func (f *whFixture) testStoreSales(t *testing.T, storeID, p string) {
	d := f.detail(storeID)
	if len(d.MissingReports) != 1 {
		t.Fatalf("missing store reports: %+v", d.MissingReports)
	}
	month := f.today.Format("2006-01") + "-01"
	f.call(f.staff, "PUT", "/places/"+storeID+"/sales",
		fmt.Sprintf(`{"month":%q,"lines":[{"productId":%q,"quantity":0,"gross":0,"discount":0}],"reason":"zero sales"}`, month, p), 200)
	f.call(f.staff, "PUT", "/places/"+storeID+"/sales",
		fmt.Sprintf(`{"month":%q,"lines":[{"productId":%q,"quantity":4,"gross":400000,"discount":0}],"reason":"too many sales"}`, month, p), 409)
	f.move(p, whMoveBody("transfer", storeID, f.day(0), 1), 200)
	f.call(f.staff, "POST", "/places/"+storeID+"/close", `{"lines":[],"reason":"close store"}`, 200)
	if got := f.getProduct(p); got.WarehouseQuantity != 5 || got.ConsignedQuantity != 0 {
		t.Fatalf("store close: %+v", got)
	}
}

func (f *whFixture) testStoreEmailRetry(t *testing.T, storeID, p string) string {
	f.mail.fail = true
	f.plan(storeID, p, 3)
	f.mail.fail = false
	d := f.detail(storeID)
	if len(d.Requests) != 1 || d.Requests[0].Status != "unsent" || d.Requests[0].Deadline != nil {
		t.Fatalf("failed email: %+v", d.Requests)
	}
	req := d.Requests[0].ID
	f.call(f.staff, "POST", "/places/"+storeID+"/consent", `{"reason":"retry email"}`, 200)
	d = f.detail(storeID)
	if d.Requests[0].ID != req || d.Requests[0].Status != "pending" || d.Requests[0].Deadline == nil {
		t.Fatalf("retried email: %+v", d.Requests)
	}
	last := f.mail.messages[len(f.mail.messages)-1]
	if last.URL != "https://portal.example.test/artist/consignment" {
		t.Fatalf("consent URL: %s", last.URL)
	}

	return req
}

func (f *whFixture) testIntakeRetry(t *testing.T, a, q string) {
	intake := whMoveBody("intake", "", q, 10)
	first := whDecode[service.WarehouseMove](t, f.move(a, intake, 200))
	again := whDecode[service.WarehouseMove](t, f.move(a, intake, 200))
	if first.ID != again.ID || f.getProduct(a).WarehouseQuantity != 10 {
		t.Fatal("intake retry was not idempotent")
	}
	f.move(a, strings.Replace(intake, `"quantity":10`, `"quantity":11`, 1), 409)

}

func (f *whFixture) checkArtistIsolation(t *testing.T, product, statementID string) {
	own := whDecode[service.ArtistConsignment](t, f.call(f.tokenA, "GET", "/artist/consignment", "", 200))
	other := f.call(f.tokenB, "GET", "/artist/consignment", "", 200)
	if len(own.Products) != 1 || len(own.Sales) != 1 || len(own.Statements) != 1 {
		t.Fatalf("artist data: %+v", own)
	}
	for _, m := range own.Moves {
		if m.Note != "" {
			t.Fatal("artist received an internal note")
		}
	}
	if strings.Contains(string(other), product) || strings.Contains(string(other), statementID) {
		t.Fatalf("another artist received private data: %s", other)
	}
	if strings.Contains(string(f.call(f.tokenA, "GET", "/artist/consignment", "", 200)), "123456789") {
		t.Fatal("artist consignment response contains banking data")
	}
	leaks := f.scalar(`SELECT count(*)::text FROM activity_logs WHERE coalesce(before_json::text,'') || coalesce(after_json::text,'') LIKE '%123456789%'`)
	if leaks != "0" {
		t.Fatal("activity log contains banking data")
	}
}

func (f *whFixture) testEventPlanning(t *testing.T, place, a, b string) {
	f.mail.check = func() {
		var n int
		if err := f.db.Pool.QueryRow(context.Background(), `SELECT count(*) FROM warehouse_consent_requests`).Scan(&n); err != nil || n == 0 {
			t.Errorf("consent email sent before commit: %v", err)
		}
	}
	f.plan(place, a, 8)
	f.mail.check = nil
	f.plan(place, b, 1)

	list := whDecode[whTestList[service.WarehouseProduct]](t, f.call(f.staff, "GET", "/products?placeId="+place+"&artistId="+f.artistA, "", 200))
	if len(list.Items) != 1 || list.Items[0].AvailableQuantity != 10 {
		t.Fatalf("editing availability: %+v", list)
	}
	if got := f.getProduct(a).AvailableQuantity; got != 2 {
		t.Fatalf("available = %d, want 2", got)
	}
	f.move(a, whMoveBody("return", "", f.day(0), 3), 409)

}
