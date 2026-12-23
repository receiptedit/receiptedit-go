package receiptedit

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Version is the version of this client.
const Version = "1.0.0"

// DefaultBaseURL is the API host the client talks to unless WithBaseURL is used.
const DefaultBaseURL = "https://receiptedit.com"

const acceptHeader = "application/json, application/pdf, image/png, application/xml"

// Client talks to the ReceiptEdit API. Make one with New and reuse it; it is
// safe for concurrent use.
type Client struct {
	apiKey        string
	baseURL       string
	httpClient    *http.Client
	maxRetries    int
	maxRetryDelay time.Duration
	timeout       time.Duration
	userAgent     string
	sleep         func(ctx context.Context, d time.Duration) error

	// Invoices makes invoices, quotes, estimates, proforma invoices, credit
	// notes, purchase orders, packing slips and EU e-invoices.
	Invoices *DocumentService
	// Receipts makes receipts, donation receipts and rent receipts.
	Receipts *DocumentService
	// SalesTax looks up US sales tax rates by state or ZIP code. No key needed.
	SalesTax *SalesTaxService
	// EInvoices checks e-invoice files against the official rules. No key needed.
	EInvoices *EInvoiceService
}

// Option changes a Client setting in New.
type Option func(*Client)

// WithAPIKey sets the API key. Get a free key at
// https://receiptedit.com/account/developer. Without this option the client
// reads RECEIPTEDIT_API_KEY from the environment. Calls that need no key work
// without one.
func WithAPIKey(key string) Option { return func(c *Client) { c.apiKey = key } }

// WithBaseURL sets the API host. The default is https://receiptedit.com.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/"); baseURL != "" {
			c.baseURL = baseURL
		}
	}
}

// WithHTTPClient sets the http.Client used for requests. The default is a
// new http.Client with no overall timeout (WithTimeout limits each attempt).
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithMaxRetries sets how many times a call is retried on BUSY, per-minute
// limits, idempotency conflicts and network errors. The default is 2.
func WithMaxRetries(n int) Option {
	return func(c *Client) {
		if n < 0 {
			n = 0
		}
		c.maxRetries = n
	}
}

// WithMaxRetryDelay sets the longest wait before a retry. When the API asks
// for a longer wait (Retry-After), the error is returned instead. The
// default is 60 seconds.
func WithMaxRetryDelay(d time.Duration) Option { return func(c *Client) { c.maxRetryDelay = d } }

// WithTimeout sets the time limit for each attempt. The default is 60
// seconds; 0 turns it off.
func WithTimeout(d time.Duration) Option { return func(c *Client) { c.timeout = d } }

// WithUserAgent puts your app name in front of the client's User-Agent,
// for example "my-shop/2.1 receiptedit-go/1.0.0".
func WithUserAgent(product string) Option {
	return func(c *Client) {
		if product = strings.TrimSpace(product); product != "" {
			c.userAgent = product + " " + c.userAgent
		}
	}
}

// New makes a Client. With no options it talks to https://receiptedit.com
// and uses the key in RECEIPTEDIT_API_KEY, if set.
func New(opts ...Option) *Client {
	c := &Client{
		apiKey:        os.Getenv("RECEIPTEDIT_API_KEY"),
		baseURL:       DefaultBaseURL,
		httpClient:    &http.Client{},
		maxRetries:    2,
		maxRetryDelay: 60 * time.Second,
		timeout:       60 * time.Second,
		userAgent:     "receiptedit-go/" + Version,
		sleep:         sleepContext,
	}
	for _, opt := range opts {
		opt(c)
	}
	c.Invoices = &DocumentService{client: c, path: "/api/v1/invoices"}
	c.Receipts = &DocumentService{client: c, path: "/api/v1/receipts"}
	c.SalesTax = &SalesTaxService{client: c}
	c.EInvoices = &EInvoiceService{client: c}
	return c
}

// BaseURL returns the API host the client talks to.
func (c *Client) BaseURL() string { return c.baseURL }

// Layouts lists the invoice and receipt layouts, document types and
// languages. No key needed.
func (c *Client) Layouts(ctx context.Context) (*Layouts, error) {
	var out Layouts
	if err := c.getJSON(ctx, "/api/v1/layouts", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand does not fail on supported platforms; fall back to the clock.
		now := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(now >> (8 * (i % 8)))
		}
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

type request struct {
	method         string
	path           string
	body           []byte
	contentType    string
	auth           bool
	idempotencyKey string
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	resp, err := c.do(ctx, request{method: http.MethodGet, path: path})
	if err != nil {
		return err
	}
	return decode(resp, out)
}

func (c *Client) postJSON(ctx context.Context, path string, body any, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return &Error{Code: CodeInvalidInput, Field: "body", Message: "body could not be encoded as JSON: " + err.Error(), Err: err}
	}
	resp, err := c.do(ctx, request{method: http.MethodPost, path: path, body: data, contentType: "application/json"})
	if err != nil {
		return err
	}
	return decode(resp, out)
}

func decode(resp *response, out any) error {
	if err := json.Unmarshal(resp.body, out); err != nil {
		return &Error{Status: resp.status, Code: "INVALID_RESPONSE", Message: "the API answer is not the expected JSON: " + err.Error(), Body: resp.body, Err: err}
	}
	return nil
}

func retryable(e *Error) bool {
	switch {
	case e.Status == http.StatusServiceUnavailable && e.Code == CodeBusy,
		e.Status == http.StatusTooManyRequests && e.Code == CodeRateLimited,
		e.Status == http.StatusConflict && e.Code == CodeIdempotencyInProgress:
		return true
	}
	return false
}

// do sends the request, retrying BUSY, per-minute limits, idempotency
// conflicts and network errors. The same body and Idempotency-Key go out on
// every attempt.
func (c *Client) do(ctx context.Context, r request) (*response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	url := c.baseURL + r.path
	for attempt := 0; ; attempt++ {
		resp, err := c.attempt(ctx, url, r)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if attempt < c.maxRetries {
				wait := time.Second << attempt
				if wait > c.maxRetryDelay {
					wait = c.maxRetryDelay
				}
				if serr := c.sleep(ctx, wait); serr != nil {
					return nil, serr
				}
				continue
			}
			return nil, err
		}
		if resp.status >= 200 && resp.status < 300 {
			return resp, nil
		}
		apiErr := errorFromResponse(resp.status, resp.header, resp.body)
		wait := time.Second
		if apiErr.RetryAfter != nil {
			wait = *apiErr.RetryAfter
		}
		if attempt < c.maxRetries && retryable(apiErr) && wait <= c.maxRetryDelay {
			if serr := c.sleep(ctx, wait); serr != nil {
				return nil, serr
			}
			continue
		}
		return nil, apiErr
	}
}

func (c *Client) attempt(ctx context.Context, url string, r request) (*response, error) {
	attemptCtx := ctx
	cancel := context.CancelFunc(func() {})
	if c.timeout > 0 {
		attemptCtx, cancel = context.WithTimeout(ctx, c.timeout)
	}
	defer cancel()
	var body io.Reader
	if r.body != nil {
		body = bytes.NewReader(r.body)
	}
	req, err := http.NewRequestWithContext(attemptCtx, r.method, url, body)
	if err != nil {
		return nil, &Error{Code: CodeNetworkError, Message: "could not build the request: " + err.Error(), Err: err}
	}
	req.Header.Set("Accept", acceptHeader)
	req.Header.Set("User-Agent", c.userAgent)
	if r.body != nil {
		req.Header.Set("Content-Type", r.contentType)
	}
	if r.auth {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	if r.idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", r.idempotencyKey)
	}
	res, err := c.httpClient.Do(req)
	if err == nil {
		var data []byte
		data, err = io.ReadAll(res.Body)
		res.Body.Close()
		if err == nil {
			return &response{status: res.StatusCode, header: res.Header, body: data}, nil
		}
	}
	if ctx.Err() == nil && (errors.Is(err, context.DeadlineExceeded) || errors.Is(attemptCtx.Err(), context.DeadlineExceeded)) {
		return nil, &Error{Code: CodeTimeout, Message: fmt.Sprintf("no answer within %s", c.timeout), Err: err}
	}
	return nil, &Error{Code: CodeNetworkError, Message: "network error: " + err.Error(), Err: err}
}
