// Package receiptedit is the official Go client for the free ReceiptEdit API
// (https://receiptedit.com/developers).
//
// With it you can:
//
//   - make invoices, quotes, estimates, proforma invoices, credit notes,
//     purchase orders, packing slips and receipts as PDF or PNG, in 11 languages
//   - work out document totals without making a file (no key needed)
//   - make EU e-invoices: Factur-X, ZUGFeRD, XRechnung (UBL or CII) and
//     Peppol BIS Billing 3.0, checked against the official rules
//   - check any e-invoice file against the official rules (no key needed)
//   - look up 2026 US sales tax rates by state or by ZIP code (no key needed)
//
// The package uses only the standard library and works with Go 1.21 or newer.
//
// # Getting started
//
// Making documents needs a free key from https://receiptedit.com/account/developer
// (300 documents a month, 10 a minute). Totals, layouts, sales tax and
// e-invoice checks need no key and are not counted.
//
//	client := receiptedit.New(receiptedit.WithAPIKey(os.Getenv("RECEIPTEDIT_API_KEY")))
//
//	doc, err := client.Invoices.Create(ctx, &receiptedit.InvoiceRequest{
//		Number: "INV-1001",
//		Seller: receiptedit.Party{Name: "Northwind Studio"},
//		Buyer:  &receiptedit.Party{Name: "Contoso Ltd"},
//		Items: []receiptedit.Item{
//			{Description: "Website design", Quantity: 1, UnitPrice: 1200},
//		},
//		TaxRate: receiptedit.Float(8.25),
//	}, nil)
//	if err != nil {
//		log.Fatal(err)
//	}
//	os.WriteFile("invoice.pdf", doc.Data, 0o644)
//
// When no key is given with [WithAPIKey], [New] reads RECEIPTEDIT_API_KEY
// from the environment.
//
// # Request bodies
//
// Document methods take any value that encodes to a JSON object: the typed
// [InvoiceRequest] and [ReceiptRequest] structs, or a map[string]any with the
// field names from https://receiptedit.com/api/v1/openapi.json.
//
// # Retries and idempotency
//
// The client retries up to 2 times when the API answers 503 BUSY,
// 429 RATE_LIMITED (the per-minute limit) or 409 IDEMPOTENCY_IN_PROGRESS,
// waiting the number of seconds in Retry-After. Network errors are retried
// too. The monthly limit and input errors are not retried.
//
// Every document call sends an Idempotency-Key: yours from [CreateOptions], or
// a random UUID made once per call and sent on every attempt, so a retry
// never makes a second document.
//
// # Errors
//
// Failed calls return an [*Error] with the HTTP status, the API code (for
// example INVALID_INPUT, EINVOICE_RULES_FAILED, ZIP_NOT_FOUND), the input
// field at fault and, for failed e-invoice rules, each failed rule in
// Details. Use [errors.As] to read it. A canceled or expired context is
// returned as the context's own error.
//
// More: https://receiptedit.com/developers. Free online tools: the receipt
// maker at https://receiptedit.com/receipt-maker and the invoice generator at
// https://receiptedit.com/invoice-generator.
package receiptedit
