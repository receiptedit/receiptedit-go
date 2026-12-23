package receiptedit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// Mock server tests. They make no real documents and need no network.

type step struct {
	status  int
	json    string
	raw     []byte
	headers map[string]string
}

type seenRequest struct {
	method string
	path   string
	header http.Header
	body   []byte
}

type mockServer struct {
	*httptest.Server
	mu     sync.Mutex
	script []step
	seen   []seenRequest
}

func newMock(t *testing.T, steps ...step) *mockServer {
	t.Helper()
	m := &mockServer{script: steps}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		m.seen = append(m.seen, seenRequest{method: r.Method, path: r.URL.EscapedPath(), header: r.Header.Clone(), body: body})
		s := step{status: 500, json: `{"error":{"code":"NO_SCRIPT","message":"none"}}`}
		if len(m.script) > 0 {
			s = m.script[0]
			m.script = m.script[1:]
		}
		m.mu.Unlock()
		for k, v := range s.headers {
			w.Header().Set(k, v)
		}
		payload := s.raw
		if s.json != "" {
			w.Header().Set("Content-Type", "application/json")
			payload = []byte(s.json)
		}
		w.WriteHeader(s.status)
		_, _ = w.Write(payload)
	}))
	t.Cleanup(m.Close)
	return m
}

func (m *mockServer) requests() []seenRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]seenRequest(nil), m.seen...)
}

// testClient returns a client for the mock server that records waits
// instead of sleeping.
func testClient(m *mockServer, waits *[]time.Duration, opts ...Option) *Client {
	all := append([]Option{WithAPIKey("re_live_test"), WithBaseURL(m.URL)}, opts...)
	c := New(all...)
	c.sleep = func(ctx context.Context, d time.Duration) error {
		*waits = append(*waits, d)
		return ctx.Err()
	}
	return c
}

var body = map[string]any{
	"seller": map[string]any{"name": "Northwind Studio"},
	"items":  []any{map[string]any{"description": "Design", "quantity": 1, "unit_price": 20}},
}

var (
	pdfStep = step{status: 200, raw: []byte("%PDF-1.7 fake"), headers: map[string]string{
		"Content-Type":                "application/pdf",
		"Content-Disposition":         `attachment; filename="invoice-INV-1.pdf"`,
		"X-ReceiptEdit-Document-Id":   "11111111-2222-4333-8444-555555555555",
		"X-ReceiptEdit-Total":         "22 USD",
		"X-RateLimit-Remaining-Month": "299",
	}}
	busyStep      = step{status: 503, json: `{"error":{"code":"BUSY","message":"busy"}}`, headers: map[string]string{"Retry-After": "0"}}
	perMinuteStep = step{status: 429, json: `{"error":{"code":"RATE_LIMITED","message":"slow"}}`, headers: map[string]string{"Retry-After": "0"}}
)

func asError(t *testing.T, err error) *Error {
	t.Helper()
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("want *Error, got %T %v", err, err)
	}
	return apiErr
}

func TestDefaults(t *testing.T) {
	t.Setenv("RECEIPTEDIT_API_KEY", "re_live_env")
	c := New()
	if c.BaseURL() != "https://receiptedit.com" || DefaultBaseURL != "https://receiptedit.com" {
		t.Fatalf("base URL %q", c.BaseURL())
	}
	if c.apiKey != "re_live_env" || c.maxRetries != 2 || c.maxRetryDelay != 60*time.Second || c.timeout != 60*time.Second {
		t.Fatalf("defaults %+v", c)
	}
	if New(WithAPIKey("")).apiKey != "" {
		t.Fatal("WithAPIKey(\"\") should override the environment")
	}
	if got := New(WithBaseURL("http://localhost:3074///")).BaseURL(); got != "http://localhost:3074" {
		t.Fatalf("trailing slashes kept: %q", got)
	}
	if got := New(WithUserAgent("my-shop/2.1")).userAgent; got != "my-shop/2.1 receiptedit-go/1.0.0" {
		t.Fatalf("user agent %q", got)
	}
}

func TestRetriesWithSameIdempotencyKey(t *testing.T) {
	m := newMock(t, busyStep, perMinuteStep, pdfStep)
	var waits []time.Duration
	doc, err := testClient(m, &waits).Invoices.Create(context.Background(), body, nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := m.requests()
	if len(seen) != 3 {
		t.Fatalf("want 3 attempts, got %d", len(seen))
	}
	key := seen[0].header.Get("Idempotency-Key")
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(key) {
		t.Fatalf("idempotency key is not a UUID v4: %q", key)
	}
	for i, s := range seen {
		if s.header.Get("Idempotency-Key") != key {
			t.Fatalf("attempt %d used another key", i)
		}
		if string(s.body) != string(seen[0].body) {
			t.Fatalf("attempt %d sent another body", i)
		}
		if s.method != "POST" || s.path != "/api/v1/invoices" {
			t.Fatalf("attempt %d: %s %s", i, s.method, s.path)
		}
	}
	if doc.IdempotencyKey != key {
		t.Fatalf("document key %q, sent %q", doc.IdempotencyKey, key)
	}
	if !reflect.DeepEqual(waits, []time.Duration{0, 0}) {
		t.Fatalf("waits %v", waits)
	}
	h := seen[0].header
	if h.Get("Authorization") != "Bearer re_live_test" || h.Get("Content-Type") != "application/json" ||
		h.Get("User-Agent") != "receiptedit-go/1.0.0" || h.Get("Accept") != acceptHeader {
		t.Fatalf("headers %v", h)
	}
	var sent map[string]any
	if err := json.Unmarshal(seen[0].body, &sent); err != nil || sent["output"] != "file" {
		t.Fatalf("output not file: %s", seen[0].body)
	}
	if string(doc.Data) != "%PDF-1.7 fake" || doc.ContentType != "application/pdf" || doc.FileName != "invoice-INV-1.pdf" ||
		doc.DocumentID != "11111111-2222-4333-8444-555555555555" || doc.Total != "22 USD" ||
		doc.RemainingMonth == nil || *doc.RemainingMonth != 299 || doc.Replayed {
		t.Fatalf("document %+v", doc)
	}
}

func TestGivesUpAfterTwoRetries(t *testing.T) {
	m := newMock(t, busyStep, busyStep, busyStep, pdfStep)
	var waits []time.Duration
	_, err := testClient(m, &waits).Receipts.Create(context.Background(), body, nil)
	e := asError(t, err)
	if e.Status != 503 || e.Code != CodeBusy {
		t.Fatalf("got %v", e)
	}
	if n := len(m.requests()); n != 3 {
		t.Fatalf("want 3 attempts, got %d", n)
	}
	if m.requests()[0].path != "/api/v1/receipts" {
		t.Fatal("wrong path")
	}
}

func TestIdempotencyInProgressRetried(t *testing.T) {
	m := newMock(t, step{status: 409, json: `{"error":{"code":"IDEMPOTENCY_IN_PROGRESS","message":"wait"}}`, headers: map[string]string{"Retry-After": "2"}}, pdfStep)
	var waits []time.Duration
	if _, err := testClient(m, &waits).Invoices.Create(context.Background(), body, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(waits, []time.Duration{2 * time.Second}) {
		t.Fatalf("waits %v", waits)
	}
}

func TestMissingRetryAfterWaitsOneSecond(t *testing.T) {
	m := newMock(t, step{status: 503, json: `{"error":{"code":"BUSY","message":"busy"}}`}, pdfStep)
	var waits []time.Duration
	if _, err := testClient(m, &waits).Invoices.Create(context.Background(), body, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(waits, []time.Duration{time.Second}) {
		t.Fatalf("waits %v", waits)
	}
}

func TestOwnIdempotencyKey(t *testing.T) {
	m := newMock(t, pdfStep)
	var waits []time.Duration
	doc, err := testClient(m, &waits).Invoices.Create(context.Background(), body, &CreateOptions{IdempotencyKey: "order-1001"})
	if err != nil {
		t.Fatal(err)
	}
	if got := m.requests()[0].header.Get("Idempotency-Key"); got != "order-1001" || doc.IdempotencyKey != "order-1001" {
		t.Fatalf("sent %q, document %q", got, doc.IdempotencyKey)
	}
}

func TestMonthlyLimitAndInputErrorsNotRetried(t *testing.T) {
	m := newMock(t,
		step{status: 429, json: `{"error":{"code":"MONTHLY_LIMIT","message":"used"}}`, headers: map[string]string{"Retry-After": "0"}},
		step{status: 400, json: `{"error":{"code":"INVALID_INPUT","message":"bad","field":"items[0].unit_price"}}`},
	)
	var waits []time.Duration
	c := testClient(m, &waits)
	e := asError(t, mustFail(c.Invoices.Create(context.Background(), body, nil)))
	if e.Code != CodeMonthlyLimit || e.Status != 429 || e.RetryAfter == nil || *e.RetryAfter != 0 {
		t.Fatalf("got %+v", e)
	}
	if len(m.requests()) != 1 {
		t.Fatal("monthly limit was retried")
	}
	e = asError(t, mustFail(c.Invoices.Totals(context.Background(), body)))
	if e.Status != 400 || e.Code != CodeInvalidInput || e.Field != "items[0].unit_price" || e.Message != "bad" {
		t.Fatalf("got %+v", e)
	}
	if len(m.requests()) != 2 || len(waits) != 0 {
		t.Fatalf("input error was retried: %d requests, waits %v", len(m.requests()), waits)
	}
	if m.requests()[1].path != "/api/v1/invoices/totals" || m.requests()[1].header.Get("Authorization") != "" {
		t.Fatal("totals should go to /totals without a key")
	}
	if !strings.Contains(e.Error(), "INVALID_INPUT (HTTP 400): bad [field items[0].unit_price]") {
		t.Fatalf("Error() = %q", e.Error())
	}
}

func mustFail[T any](_ T, err error) error { return err }

func TestLongRetryAfterIsNotWaitedFor(t *testing.T) {
	m := newMock(t, step{status: 429, json: `{"error":{"code":"RATE_LIMITED","message":"slow"}}`, headers: map[string]string{"Retry-After": "60"}})
	var waits []time.Duration
	e := asError(t, mustFail(testClient(m, &waits, WithMaxRetryDelay(5*time.Second)).Invoices.Create(context.Background(), body, nil)))
	if e.Code != CodeRateLimited || e.RetryAfter == nil || *e.RetryAfter != 60*time.Second {
		t.Fatalf("got %+v", e)
	}
	if len(waits) != 0 || len(m.requests()) != 1 {
		t.Fatalf("waited %v", waits)
	}
}

func TestCreateLink(t *testing.T) {
	m := newMock(t, step{status: 200,
		json:    `{"document_id":"abc","download_url":"https://example.com/f","expires_at":"2026-12-20T00:00:00Z","file_name":"r.pdf","format":"pdf","totals":{"total":5},"remaining":10,"einvoice":{"format":"xrechnung","standard":"XRechnung 3.0","valid":true},"pdf_download_url":"https://example.com/p"}`,
		headers: map[string]string{"X-RateLimit-Remaining-Month": "10", "Idempotent-Replayed": "true", "X-ReceiptEdit-Total": "5 USD"}})
	var waits []time.Duration
	link, err := testClient(m, &waits).Receipts.CreateLink(context.Background(), &ReceiptRequest{Seller: Party{Name: "Elm Street Bakehouse"}, Items: []Item{{Description: "Latte", UnitPrice: 5}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var sent map[string]any
	_ = json.Unmarshal(m.requests()[0].body, &sent)
	if sent["output"] != "link" {
		t.Fatalf("output not link: %s", m.requests()[0].body)
	}
	if link.DownloadURL != "https://example.com/f" || link.Remaining == nil || *link.Remaining != 10 || !link.Replayed ||
		link.Totals.Total != 5 || link.Total != "5 USD" || link.EInvoice == nil || !link.EInvoice.Valid ||
		link.PDFDownloadURL != "https://example.com/p" || link.IdempotencyKey == "" || len(link.Raw) == 0 {
		t.Fatalf("link %+v", link)
	}
}

func TestNoKey(t *testing.T) {
	m := newMock(t, step{status: 200, json: `{"invoice":[{"id":"classic","name":"Classic invoice"}],"receipt":[]}`})
	var waits []time.Duration
	c := testClient(m, &waits, WithAPIKey(""))
	e := asError(t, mustFail(c.Invoices.Create(context.Background(), body, nil)))
	if e.Code != CodeKeyRequired || e.Status != 401 {
		t.Fatalf("got %+v", e)
	}
	layouts, err := c.Layouts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	seen := m.requests()
	if len(seen) != 1 || seen[0].header.Get("Authorization") != "" || seen[0].path != "/api/v1/layouts" || seen[0].method != "GET" {
		t.Fatalf("requests %+v", seen)
	}
	if layouts.Invoice[0].ID != "classic" {
		t.Fatalf("layouts %+v", layouts)
	}
}

func TestStateNotFoundAndSlug(t *testing.T) {
	m := newMock(t, step{status: 404, json: `{"error":"state_not_found","message":"Unknown state slug"}`})
	var waits []time.Duration
	c := testClient(m, &waits)
	e := asError(t, mustFail(c.SalesTax.Get(context.Background(), " New_Hampshire ")))
	if e.Status != 404 || e.Code != CodeStateNotFound || e.Message != "Unknown state slug" {
		t.Fatalf("got %+v", e)
	}
	if p := m.requests()[0].path; p != "/api/v1/sales-tax/new-hampshire" {
		t.Fatalf("path %q", p)
	}
	e = asError(t, mustFail(c.SalesTax.Get(context.Background(), "  ")))
	if e.Code != CodeInvalidInput || e.Field != "state" || len(m.requests()) != 1 {
		t.Fatalf("empty state: %+v", e)
	}
}

func TestZipFormatCheckAndNotFound(t *testing.T) {
	m := newMock(t,
		step{status: 404, json: `{"error":"zip_not_found","message":"Send a 5-digit US ZIP code"}`},
		step{status: 200, json: `{"zip":"98101","state_code":"WA","rate_pct":10.55,"zip5_rate_pct":null,"rates":[{"combined_rate_pct":10.55,"state_rate_pct":6.5,"county_rate_pct":null,"city_rate_pct":4.05,"special_rate_pct":null,"jurisdiction":"Seattle","share":1}],"mixed":false,"accuracy":"zip_plus_4"}`},
	)
	var waits []time.Duration
	c := testClient(m, &waits)
	for _, bad := range []string{"9810", "98101-20", "abcde", ""} {
		e := asError(t, mustFail(c.SalesTax.Zip(context.Background(), bad)))
		if e.Code != CodeInvalidInput || e.Field != "zip" || e.Status != 0 {
			t.Fatalf("%q: %+v", bad, e)
		}
	}
	if len(m.requests()) != 0 {
		t.Fatal("a bad ZIP was sent")
	}
	e := asError(t, mustFail(c.SalesTax.Zip(context.Background(), " 00000 ")))
	if e.Status != 404 || e.Code != CodeZipNotFound {
		t.Fatalf("got %+v", e)
	}
	if p := m.requests()[0].path; p != "/api/v1/sales-tax/zip/00000" {
		t.Fatalf("path %q", p)
	}
	z, err := c.SalesTax.Zip(context.Background(), "98101-2034")
	if err != nil {
		t.Fatal(err)
	}
	if m.requests()[1].path != "/api/v1/sales-tax/zip/98101-2034" || z.RatePct != 10.55 || z.Zip5RatePct != nil ||
		z.Rates[0].CountyRatePct != nil || *z.Rates[0].CityRatePct != 4.05 || *z.Rates[0].Share != 1 {
		t.Fatalf("zip %+v", z)
	}
}

func TestValidateSendsRawFile(t *testing.T) {
	report := step{status: 200, json: `{"valid":true,"format":"XRechnung (UBL)","syntax":"UBL","errors":[],"warnings":[]}`}
	m := newMock(t, report, report, report, report)
	var waits []time.Duration
	c := testClient(m, &waits, WithAPIKey(""))
	r, err := c.EInvoices.ValidateString(context.Background(), "<Invoice/>")
	if err != nil || !r.Valid || r.Syntax == nil || *r.Syntax != "UBL" {
		t.Fatalf("report %+v, %v", r, err)
	}
	for _, file := range [][]byte{[]byte("%PDF-1.7 fake"), []byte("<?xml")} {
		if _, err := c.EInvoices.Validate(context.Background(), file, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.EInvoices.Validate(context.Background(), []byte("%PDF"), &ValidateOptions{ContentType: "application/xml"}); err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, s := range m.requests() {
		types = append(types, s.header.Get("Content-Type"))
		if s.header.Get("Authorization") != "" || s.path != "/api/v1/einvoices/validate" {
			t.Fatalf("request %+v", s)
		}
	}
	if !reflect.DeepEqual(types, []string{"application/xml", "application/pdf", "application/xml", "application/xml"}) {
		t.Fatalf("content types %v", types)
	}
	if string(m.requests()[0].body) != "<Invoice/>" {
		t.Fatalf("body %q", m.requests()[0].body)
	}
	if e := asError(t, mustFail(c.EInvoices.Validate(context.Background(), nil, nil))); e.Field != "file" {
		t.Fatalf("empty file: %+v", e)
	}
}

func TestRuleFailuresKeepDetails(t *testing.T) {
	m := newMock(t, step{status: 422, json: `{"error":{"code":"EINVOICE_RULES_FAILED","message":"rules failed","field":"einvoice","details":[{"rule":"BR-DE-15","message":"Buyer reference is missing","location":"/Invoice"}]}}`})
	var waits []time.Duration
	e := asError(t, mustFail(testClient(m, &waits).Invoices.Create(context.Background(), body, nil)))
	if e.Code != CodeEInvoiceRulesFailed || e.Field != "einvoice" || len(e.Details) != 1 || e.Details[0].Rule != "BR-DE-15" || e.Details[0].Location != "/Invoice" {
		t.Fatalf("got %+v", e)
	}
	if len(m.requests()) != 1 || !strings.Contains(string(e.Body), "BR-DE-15") {
		t.Fatal("retried or body missing")
	}
}

func TestXMLEInvoiceBytes(t *testing.T) {
	m := newMock(t, step{status: 200, raw: []byte(`<?xml version="1.0"?><Invoice/>`), headers: map[string]string{"Content-Type": "application/xml", "Content-Disposition": `attachment; filename="RE-1.xml"`}})
	var waits []time.Duration
	req := &InvoiceRequest{
		Number: "RE-1", Seller: Party{Name: "Lindenhof Druckerei GmbH", Country: "DE"},
		Items:    []Item{{Description: "Print", Quantity: 1, UnitPrice: 420}},
		EInvoice: &EInvoiceOptions{Format: "xrechnung", BuyerReference: "991-01234-56", Payment: &EInvoicePayment{IBAN: "DE02120300000000202051"}},
	}
	doc, err := testClient(m, &waits).Invoices.Create(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if doc.ContentType != "application/xml" || doc.FileName != "RE-1.xml" || !strings.HasPrefix(string(doc.Data), "<?xml") || doc.RemainingMonth != nil {
		t.Fatalf("document %+v", doc)
	}
	var sent struct {
		Output   string `json:"output"`
		EInvoice struct {
			Format  string `json:"format"`
			Payment struct {
				IBAN string `json:"iban"`
			} `json:"payment"`
		} `json:"einvoice"`
	}
	if err := json.Unmarshal(m.requests()[0].body, &sent); err != nil || sent.Output != "file" || sent.EInvoice.Format != "xrechnung" || sent.EInvoice.Payment.IBAN == "" {
		t.Fatalf("sent %s", m.requests()[0].body)
	}
}

func TestTypedBodyEncoding(t *testing.T) {
	m := newMock(t, step{status: 200, json: `{"document_type":"invoice","currency":"USD","totals":{"subtotal":20,"tax":0,"total":20},"lines":[]}`})
	var waits []time.Duration
	totals, err := testClient(m, &waits).Invoices.Totals(context.Background(), &InvoiceRequest{
		Seller:  Party{Name: "Northwind Studio"},
		Items:   []Item{{Description: "Design", UnitPrice: 0, Taxable: Bool(false)}, {Description: "Hosting", Quantity: 2, UnitPrice: 10, TaxRate: Float(0)}},
		TaxRate: Float(0),
	})
	if err != nil {
		t.Fatal(err)
	}
	if totals.Totals.Total != 20 {
		t.Fatalf("totals %+v", totals)
	}
	var sent map[string]any
	if err := json.Unmarshal(m.requests()[0].body, &sent); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"seller":   map[string]any{"name": "Northwind Studio"},
		"tax_rate": 0.0,
		"items": []any{
			map[string]any{"description": "Design", "unit_price": 0.0, "taxable": false},
			map[string]any{"description": "Hosting", "quantity": 2.0, "unit_price": 10.0, "tax_rate": 0.0},
		},
	}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent %s", m.requests()[0].body)
	}
}

func TestBodyMustBeObject(t *testing.T) {
	m := newMock(t)
	var waits []time.Duration
	e := asError(t, mustFail(testClient(m, &waits).Invoices.Create(context.Background(), []int{1, 2}, nil)))
	if e.Code != CodeInvalidInput || e.Field != "body" || len(m.requests()) != 0 {
		t.Fatalf("got %+v", e)
	}
}

func TestNetworkErrorsRetriedThenReturned(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close() // nothing listens here now
	var waits []time.Duration
	c := New(WithAPIKey("x"), WithBaseURL("http://"+addr), WithTimeout(2*time.Second))
	c.sleep = func(ctx context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	e := asError(t, mustFail(c.SalesTax.List(context.Background())))
	if e.Status != 0 || (e.Code != CodeNetworkError && e.Code != CodeTimeout) || e.Unwrap() == nil {
		t.Fatalf("got %+v", e)
	}
	if !reflect.DeepEqual(waits, []time.Duration{time.Second, 2 * time.Second}) {
		t.Fatalf("waits %v", waits)
	}
}

func TestTimeoutPerAttempt(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	c := New(WithBaseURL(server.URL), WithTimeout(50*time.Millisecond), WithMaxRetries(0))
	e := asError(t, mustFail(c.Layouts(context.Background())))
	if e.Code != CodeTimeout || e.Status != 0 {
		t.Fatalf("got %+v", e)
	}
}

func TestContextCancelDuringWait(t *testing.T) {
	m := newMock(t, step{status: 503, json: `{"error":{"code":"BUSY","message":"busy"}}`, headers: map[string]string{"Retry-After": "30"}}, pdfStep)
	c := New(WithAPIKey("re_live_test"), WithBaseURL(m.URL)) // real sleep
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.Invoices.Create(ctx, body, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want context.DeadlineExceeded, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("waited %s after the context ended", elapsed)
	}
	if len(m.requests()) != 1 {
		t.Fatalf("want 1 attempt, got %d", len(m.requests()))
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	if d := parseRetryAfter("1.5", now); d == nil || *d != 1500*time.Millisecond {
		t.Fatalf("seconds: %v", d)
	}
	if d := parseRetryAfter("Wed, 23 Dec 2026 12:00:10 GMT", now); d == nil || *d != 10*time.Second {
		t.Fatalf("date: %v", d)
	}
	if parseRetryAfter("", now) != nil || parseRetryAfter("soon", now) != nil {
		t.Fatal("bad values should be nil")
	}
}

func TestNonJSONErrorBody(t *testing.T) {
	m := newMock(t, step{status: 502, raw: []byte("<html>Bad gateway</html>")})
	var waits []time.Duration
	e := asError(t, mustFail(testClient(m, &waits).Layouts(context.Background())))
	if e.Status != 502 || e.Code != "HTTP_502" || string(e.Body) != "<html>Bad gateway</html>" || len(m.requests()) != 1 {
		t.Fatalf("got %+v", e)
	}
}
