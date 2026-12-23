package receiptedit

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// DocumentService makes one kind of document: Client.Invoices or Client.Receipts.
type DocumentService struct {
	client *Client
	path   string
}

// CreateOptions are the options for Create and CreateLink.
type CreateOptions struct {
	// IdempotencyKey is any unique value up to 100 characters, for example
	// your order number. The same key with the same body returns the same
	// document for 24 hours and is not counted again. When empty, the client
	// makes a random UUID and sends it on every attempt of the call.
	IdempotencyKey string
}

// Create makes the document and returns the file bytes: PDF or PNG, or XML
// for the xrechnung, xrechnung_cii and peppol e-invoice formats (see
// Document.ContentType). body is an *InvoiceRequest, a *ReceiptRequest or any
// value that encodes to a JSON object. Needs an API key.
func (s *DocumentService) Create(ctx context.Context, body any, opts *CreateOptions) (*Document, error) {
	resp, key, err := s.send(ctx, body, "file", opts)
	if err != nil {
		return nil, err
	}
	doc := &Document{
		Data:           resp.body,
		ContentType:    resp.header.Get("Content-Type"),
		FileName:       fileName(resp.header.Get("Content-Disposition")),
		DocumentID:     resp.header.Get("X-ReceiptEdit-Document-Id"),
		Total:          resp.header.Get("X-ReceiptEdit-Total"),
		RemainingMonth: remainingMonth(resp.header),
		Replayed:       resp.header.Get("Idempotent-Replayed") == "true",
		IdempotencyKey: key,
	}
	if doc.ContentType == "" {
		doc.ContentType = "application/octet-stream"
	}
	return doc, nil
}

// CreateLink makes the document and returns JSON with a DownloadURL that
// works for 24 hours. For XML e-invoices it also has PDFDownloadURL (a
// readable PDF copy) and EInvoice. Needs an API key.
func (s *DocumentService) CreateLink(ctx context.Context, body any, opts *CreateOptions) (*DocumentLink, error) {
	resp, key, err := s.send(ctx, body, "link", opts)
	if err != nil {
		return nil, err
	}
	var link DocumentLink
	if err := decode(resp, &link); err != nil {
		return nil, err
	}
	link.Raw = json.RawMessage(resp.body)
	link.Total = resp.header.Get("X-ReceiptEdit-Total")
	link.RemainingMonth = remainingMonth(resp.header)
	link.Replayed = resp.header.Get("Idempotent-Replayed") == "true"
	link.IdempotencyKey = key
	if link.DocumentID == "" {
		link.DocumentID = resp.header.Get("X-ReceiptEdit-Document-Id")
	}
	if link.Remaining == nil {
		link.Remaining = link.RemainingMonth
	}
	return &link, nil
}

// Totals works out the totals without making a file. It runs the same input
// checks as Create, including the e-invoice checks (EINVOICE_INPUT), so it
// is a free way to test a body. No key needed and not counted.
func (s *DocumentService) Totals(ctx context.Context, body any) (*Totals, error) {
	var out Totals
	if err := s.client.postJSON(ctx, s.path+"/totals", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *DocumentService) send(ctx context.Context, body any, output string, opts *CreateOptions) (*response, string, error) {
	c := s.client
	if c.apiKey == "" {
		return nil, "", &Error{Status: http.StatusUnauthorized, Code: CodeKeyRequired, Message: "An API key is needed to make documents. Get a free key at https://receiptedit.com/account/developer."}
	}
	data, err := withOutput(body, output)
	if err != nil {
		return nil, "", err
	}
	// One key for every attempt of this call, so a retry never makes a second document.
	key := ""
	if opts != nil {
		key = opts.IdempotencyKey
	}
	if key == "" {
		key = newUUID()
	}
	resp, err := c.do(ctx, request{method: http.MethodPost, path: s.path, body: data, contentType: "application/json", auth: true, idempotencyKey: key})
	return resp, key, err
}

// withOutput encodes body as a JSON object and sets "output".
func withOutput(body any, output string) ([]byte, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, &Error{Code: CodeInvalidInput, Field: "body", Message: "body could not be encoded as JSON: " + err.Error(), Err: err}
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(encoded, &fields); err != nil || fields == nil {
		return nil, inputError("body", "body must encode to a JSON object, for example an *InvoiceRequest or a map[string]any.")
	}
	fields["output"] = json.RawMessage(strconv.Quote(output))
	return json.Marshal(fields)
}

var fileNamePattern = regexp.MustCompile(`filename="([^"]+)"`)

func fileName(disposition string) string {
	if m := fileNamePattern.FindStringSubmatch(disposition); m != nil {
		return m[1]
	}
	return ""
}

func remainingMonth(h http.Header) *int {
	value := strings.TrimSpace(h.Get("X-RateLimit-Remaining-Month"))
	if value == "" {
		return nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return nil
	}
	return &n
}

// SalesTaxService looks up 2026 US sales tax rates. No key needed. The data
// is free for any use with a visible link to ReceiptEdit (https://receiptedit.com).
type SalesTaxService struct {
	client *Client
}

// List returns all 50 states with base and average combined rates.
func (s *SalesTaxService) List(ctx context.Context) (*SalesTaxIndex, error) {
	var out SalesTaxIndex
	if err := s.client.getJSON(ctx, "/api/v1/sales-tax", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

var stateSeparators = regexp.MustCompile(`[\s_]+`)

// Get returns one state by slug ("new-york"), name ("New York") or
// two-letter code ("NY"). An unknown state returns an *Error with code
// STATE_NOT_FOUND.
func (s *SalesTaxService) Get(ctx context.Context, state string) (*SalesTaxState, error) {
	slug := stateSeparators.ReplaceAllString(strings.ToLower(strings.TrimSpace(state)), "-")
	if slug == "" {
		return nil, inputError("state", `state must be a state name, slug or two-letter code, for example "california", "New York" or "TX".`)
	}
	var out SalesTaxState
	if err := s.client.getJSON(ctx, "/api/v1/sales-tax/"+url.PathEscape(slug), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

var zipPattern = regexp.MustCompile(`^\d{5}(-?\d{4})?$`)

// Zip returns the combined state and local rate for a US ZIP code, "98101"
// or "98101-2034". RatePct is the rate for most of the ZIP; when parts of
// the ZIP have different rates, Mixed is true and Rates lists each one with
// its Share. A badly formed ZIP is refused before any request (INVALID_INPUT);
// an unknown ZIP returns an *Error with code ZIP_NOT_FOUND.
func (s *SalesTaxService) Zip(ctx context.Context, zip string) (*ZipSalesTax, error) {
	zip = strings.TrimSpace(zip)
	if !zipPattern.MatchString(zip) {
		return nil, inputError("zip", `zip must be a 5-digit US ZIP code, for example "98101" or "98101-2034".`)
	}
	var out ZipSalesTax
	if err := s.client.getJSON(ctx, "/api/v1/sales-tax/zip/"+url.PathEscape(zip), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// EInvoiceService checks e-invoice files. No key needed.
type EInvoiceService struct {
	client *Client
}

// ValidateOptions are the options for Validate.
type ValidateOptions struct {
	// ContentType is application/xml or application/pdf. When empty it is
	// guessed from the file: application/pdf for a file that starts with
	// %PDF, application/xml otherwise.
	ContentType string
}

// Validate checks an XRechnung, Peppol, UBL, CII, Factur-X or ZUGFeRD file
// (XML or PDF bytes) against the official rules. Up to 10 MB, 20 checks a
// minute. Nothing is stored. No key needed.
func (s *EInvoiceService) Validate(ctx context.Context, file []byte, opts *ValidateOptions) (*EInvoiceReport, error) {
	if len(file) == 0 {
		return nil, inputError("file", "file is empty.")
	}
	contentType := ""
	if opts != nil {
		contentType = opts.ContentType
	}
	if contentType == "" {
		contentType = "application/xml"
		if bytes.HasPrefix(file, []byte("%PDF")) {
			contentType = "application/pdf"
		}
	}
	resp, err := s.client.do(ctx, request{method: http.MethodPost, path: "/api/v1/einvoices/validate", body: file, contentType: contentType})
	if err != nil {
		return nil, err
	}
	var out EInvoiceReport
	if err := decode(resp, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ValidateString checks e-invoice XML text. It is Validate with the text as
// bytes and Content-Type application/xml.
func (s *EInvoiceService) ValidateString(ctx context.Context, xml string) (*EInvoiceReport, error) {
	return s.Validate(ctx, []byte(xml), &ValidateOptions{ContentType: "application/xml"})
}
