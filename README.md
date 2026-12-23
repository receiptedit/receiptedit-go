# receiptedit-go

[![Go Reference](https://pkg.go.dev/badge/github.com/receiptedit/receiptedit-go.svg)](https://pkg.go.dev/github.com/receiptedit/receiptedit-go)
[![CI](https://github.com/receiptedit/receiptedit-go/actions/workflows/ci.yml/badge.svg)](https://github.com/receiptedit/receiptedit-go/actions/workflows/ci.yml)

Official Go client for the free [ReceiptEdit API](https://receiptedit.com/developers).

- Make invoices, quotes, estimates, proforma invoices, credit notes, purchase orders, packing slips and receipts as PDF or PNG, in 11 languages.
- Work out document totals (no key needed).
- Make EU e-invoices: Factur-X, ZUGFeRD, XRechnung (UBL or CII) and Peppol BIS Billing 3.0, checked against the official rules.
- Check any e-invoice file against the official rules (no key needed).
- Look up 2026 US sales tax rates by state or by ZIP code (no key needed).

Standard library only. Go 1.21 or newer. Every call takes a `context.Context`.

## Install

```sh
go get github.com/receiptedit/receiptedit-go
```

```go
import receiptedit "github.com/receiptedit/receiptedit-go"
```

## Get a key

Making documents needs a free key from https://receiptedit.com/account/developer (300 documents a month, 10 a minute). Totals, layouts, sales tax and e-invoice checks need no key and do not count.

## Make an invoice PDF

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	receiptedit "github.com/receiptedit/receiptedit-go"
)

func main() {
	ctx := context.Background()
	client := receiptedit.New(receiptedit.WithAPIKey(os.Getenv("RECEIPTEDIT_API_KEY")))

	doc, err := client.Invoices.Create(ctx, &receiptedit.InvoiceRequest{
		Number:  "INV-1001",
		Date:    "2026-12-23",
		DueDate: "2027-01-22",
		Seller:  receiptedit.Party{Name: "Northwind Studio", Address: "12 Market Street\nPortland, OR 97205", Email: "billing@northwind.example"},
		Buyer:   &receiptedit.Party{Name: "Contoso Ltd", Address: "400 Pine Avenue\nSeattle, WA 98101"},
		Items: []receiptedit.Item{
			{Description: "Website design", Quantity: 1, UnitPrice: 1200},
			{Description: "Hosting (12 months)", Quantity: 12, UnitPrice: 15},
		},
		TaxRate:  receiptedit.Float(8.25),
		TaxLabel: "Sales tax",
		Notes:    "Thank you for your business.",
	}, nil)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("invoice.pdf", doc.Data, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println(doc.DocumentID, doc.Total, *doc.RemainingMonth)
}
```

`Create` returns a `*Document`:

| Field | Meaning |
| --- | --- |
| `Data` | The file as `[]byte` |
| `ContentType` | `application/pdf`, `image/png` or `application/xml` |
| `FileName` | Suggested file name |
| `DocumentID` | ID stamped into the file |
| `Total` | Document total and currency, for example `"1493.85 USD"` |
| `RemainingMonth` | Documents left this month (`*int`, nil when not sent) |
| `Replayed` | `true` when the answer is a stored copy for a repeated Idempotency-Key |
| `IdempotencyKey` | The key that was sent |

Request bodies can be the typed `*InvoiceRequest` and `*ReceiptRequest` structs or a plain `map[string]any` with the field names from the [OpenAPI file](https://receiptedit.com/api/v1/openapi.json). Optional numbers where 0 means something (like `TaxRate`) are pointers; use `receiptedit.Float(0)` and `receiptedit.Bool(false)` to set them.

## Get a download link instead of the file

```go
link, err := client.Receipts.CreateLink(ctx, &receiptedit.ReceiptRequest{
	Seller: receiptedit.Party{Name: "Elm Street Bakehouse", Address: "5 Elm Street\nAustin, TX 78701"},
	Items: []receiptedit.Item{
		{Description: "Sourdough loaf", Quantity: 2, UnitPrice: 6.5},
		{Description: "Latte", UnitPrice: 4.75},
	},
	TaxRate:       receiptedit.Float(8.25),
	PaymentMethod: "Card",
}, nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(link.DownloadURL) // works for 24 hours
```

## Totals without a file (no key)

```go
totals, err := receiptedit.New().Invoices.Totals(ctx, &receiptedit.InvoiceRequest{
	Seller:  receiptedit.Party{Name: "Northwind Studio"},
	Items:   []receiptedit.Item{{Description: "Consulting", Quantity: 3, UnitPrice: 85}},
	TaxRate: receiptedit.Float(8.25),
})
if err != nil {
	log.Fatal(err)
}
fmt.Println(totals.Totals.Subtotal, totals.Totals.Tax, totals.Totals.Total)
```

## Sales tax (no key)

```go
client := receiptedit.New()

all, err := client.SalesTax.List(ctx)           // all 50 states
ny, err := client.SalesTax.Get(ctx, "New York") // slug, name or two-letter code
fmt.Println(len(all.States), ny.StateSalesTaxPct, ny.AvgCombinedSalesTaxPct)
```

An unknown state returns an error with code `STATE_NOT_FOUND`.

### By ZIP code (no key)

```go
zip, err := client.SalesTax.Zip(ctx, "98101") // or "98101-2034"
if err != nil {
	log.Fatal(err)
}
fmt.Println(zip.RatePct, zip.Accuracy, zip.Mixed)
for _, rate := range zip.Rates {
	fmt.Println(rate.Jurisdiction, rate.CombinedRatePct, *rate.Share)
}
```

`RatePct` is the rate for most of the ZIP. When parts of a ZIP have different rates, `Mixed` is `true` and `Rates` lists each one with its `Share`. `Accuracy` says how exact the answer is (`address`, `zip_plus_4`, `zip`, `estimate`, `statewide` or `state_only`). A badly formed ZIP is refused before any request (`INVALID_INPUT`, field `zip`) and an unknown ZIP returns `ZIP_NOT_FOUND`.

Sales tax data is free for any use with a visible link to ReceiptEdit (https://receiptedit.com).

## Layouts, document types and languages (no key)

```go
layouts, err := client.Layouts(ctx)
fmt.Println(layouts.Invoice, layouts.Receipt, layouts.DocumentTypes, layouts.Languages)
```

## More document options

```go
// GST invoice with CGST and SGST, prices include tax, Hindi labels and a UPI QR code
doc, err := client.Invoices.Create(ctx, &receiptedit.InvoiceRequest{
	Language: "hi", Currency: "INR", Locale: "en-IN",
	Seller:           receiptedit.Party{Name: "Northwind Studio", TaxID: "27ABCDE1234F1Z5"},
	Items:            []receiptedit.Item{{Description: "Design work", Quantity: 1, UnitPrice: 11800}},
	Taxes:            []receiptedit.TaxLine{{Label: "CGST", Rate: 9}, {Label: "SGST", Rate: 9}},
	PricesIncludeTax: true,
	QRCode:           &receiptedit.QRCode{Data: "upi://pay?pa=northwind@bank&am=11800", Label: "Pay by UPI"},
}, nil)

// A quote in the modern layout as PNG
doc, err = client.Invoices.Create(ctx, &receiptedit.InvoiceRequest{
	DocumentType: "quote", Layout: "modern", Format: "png", ValidUntil: "2027-01-31",
	Seller: receiptedit.Party{Name: "Northwind Studio"},
	Items:  []receiptedit.Item{{Description: "Logo design", UnitPrice: 450}},
}, nil)
```

## EU e-invoices

Set `EInvoice` on an invoice. `facturx` and `zugferd` return a Factur-X / ZUGFeRD PDF with the XML inside. `xrechnung`, `xrechnung_cii` and `peppol` return XML (`ContentType` is `application/xml`). E-invoices need net prices, one VAT rate per line, a number, a date, and the seller and buyer country; parties can use `Street`, `PostalCode`, `City`, `Country`, `ContactName`, `CompanyID` and `ElectronicAddress`.

```go
xml, err := client.Invoices.Create(ctx, &receiptedit.InvoiceRequest{
	Language: "de", Currency: "EUR", Number: "RE-2026-0042", Date: "2026-12-23",
	TaxRate: receiptedit.Float(19), TaxLabel: "USt.",
	Seller: receiptedit.Party{Name: "Lindenhof Druckerei GmbH", Street: "Lindenstrasse 4", PostalCode: "10969", City: "Berlin", Country: "DE",
		TaxID: "DE123456789", ContactName: "Rechnungsstelle", Phone: "+49 30 1234567", Email: "rechnung@lindenhof.example"},
	Buyer: &receiptedit.Party{Name: "Stadtwerke Musterstadt", Street: "Am Markt 1", PostalCode: "12345", City: "Musterstadt", Country: "DE"},
	Items: []receiptedit.Item{{Description: "Broschueren A5, 500 Stueck", Quantity: 1, Unit: "pcs", UnitPrice: 420}},
	EInvoice: &receiptedit.EInvoiceOptions{
		Format:         "xrechnung",
		BuyerReference: "991-01234-56",
		Payment:        &receiptedit.EInvoicePayment{IBAN: "DE02 1203 0000 0000 2020 51"},
	},
}, nil)
if err != nil {
	log.Fatal(err)
}
os.WriteFile("RE-2026-0042.xml", xml.Data, 0o644)
```

With `CreateLink` the answer also has `PDFDownloadURL` (a readable PDF copy of an XML e-invoice) and `EInvoice` (format, standard, valid).

Every file is checked before it is returned. Missing input returns `EINVOICE_INPUT` (with `Field`); a failed official rule returns `EINVOICE_RULES_FAILED` with the rules in `Details`:

```go
var apiErr *receiptedit.Error
if errors.As(err, &apiErr) && apiErr.Code == receiptedit.CodeEInvoiceRulesFailed {
	for _, issue := range apiErr.Details {
		fmt.Println(issue.Rule, issue.Message)
	}
}
```

Tip: `Invoices.Totals` runs the same input checks for free, so you can test an e-invoice body without using your monthly allowance.

### Check an e-invoice file (no key)

```go
file, _ := os.ReadFile("invoice.xml") // XML or PDF bytes
report, err := client.EInvoices.Validate(ctx, file, nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(report.Valid, report.Format)
for _, issue := range report.Errors {
	fmt.Println(issue.Rule, issue.Message)
}
```

`ValidateString(ctx, xmlText)` takes XML text. The content type is guessed from the file (`%PDF` means PDF); set `ValidateOptions.ContentType` to override it. Up to 10 MB, 20 checks a minute. Nothing is stored.

## Retries and safe repeats

The client retries up to 2 times when the API answers `503 BUSY`, `429 RATE_LIMITED` (the per-minute limit) or `409 IDEMPOTENCY_IN_PROGRESS`, waiting the number of seconds in `Retry-After`. It also retries network errors and timeouts (after 1 and 2 seconds). It does not retry the monthly limit or input errors. Waits end early when the context is canceled.

Every `Create` and `CreateLink` call sends an `Idempotency-Key`. If you do not pass one, the client makes a random UUID and uses it for every attempt of that call, so a retry never makes a second document. Pass your own key (for example your order number) to make repeats safe across processes:

```go
doc, err := client.Invoices.Create(ctx, body, &receiptedit.CreateOptions{IdempotencyKey: "order-" + orderID})
```

The same key with the same body returns the same document for 24 hours and does not count again (`doc.Replayed` is `true`). The same key with a different body is refused with `IDEMPOTENCY_KEY_REUSED`.

## Errors

Failed calls return a `*receiptedit.Error`:

```go
var apiErr *receiptedit.Error
if errors.As(err, &apiErr) {
	fmt.Println(apiErr.Status, apiErr.Code, apiErr.Field, apiErr.Message, apiErr.RetryAfter, apiErr.Details)
}
```

Common codes (constants like `receiptedit.CodeInvalidInput`): `INVALID_INPUT` (400, `Field` names the field), `EINVOICE_INPUT` and `EINVOICE_RULES_FAILED` (422, the second with `Details`), `KEY_REQUIRED` and `INVALID_KEY` (401), `KEY_BLOCKED` (403), `BRAND_NOT_ALLOWED` (422, the API makes documents for your own business only), `IDEMPOTENCY_KEY_REUSED` (422), `RATE_LIMITED` and `MONTHLY_LIMIT` (429), `BUSY` (503), `STATE_NOT_FOUND` and `ZIP_NOT_FOUND` (404), and `NETWORK_ERROR` or `TIMEOUT` (status 0, the cause is in `Unwrap()`). A canceled or expired context returns the context's own error, so `errors.Is(err, context.Canceled)` works.

## Options

```go
client := receiptedit.New(
	receiptedit.WithAPIKey("re_live_..."),               // RECEIPTEDIT_API_KEY is used when this is left out
	receiptedit.WithBaseURL("https://receiptedit.com"),
	receiptedit.WithMaxRetries(2),
	receiptedit.WithMaxRetryDelay(60*time.Second),       // a longer Retry-After is not waited for
	receiptedit.WithTimeout(60*time.Second),             // per attempt; 0 turns it off
	receiptedit.WithHTTPClient(&http.Client{}),          // your own transport or proxy
	receiptedit.WithUserAgent("my-shop/2.1"),            // put in front of receiptedit-go/1.0.0
)
```

A `Client` is safe for concurrent use. Make one and reuse it.

## Tests

```sh
go test -race ./...                              # mock server tests, no network
RECEIPTEDIT_LIVE=1 go test -run Live -v ./...    # free live calls, no key, no documents
```

## Links

- API docs: https://receiptedit.com/developers
- OpenAPI: https://receiptedit.com/api/v1/openapi.json
- Free online receipt maker: https://receiptedit.com/receipt-maker
- Free online invoice generator: https://receiptedit.com/invoice-generator
- Other clients: [JavaScript](https://github.com/receiptedit/receiptedit-js), [Python](https://github.com/receiptedit/receiptedit-python)
- Support: hello@receiptedit.com

## License

MIT. See [LICENSE](LICENSE).
