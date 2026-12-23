package receiptedit_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"time"

	receiptedit "github.com/receiptedit/receiptedit-go"
)

func ExampleNew() {
	// The key is read from RECEIPTEDIT_API_KEY when WithAPIKey is left out.
	client := receiptedit.New(
		receiptedit.WithAPIKey(os.Getenv("RECEIPTEDIT_API_KEY")),
		receiptedit.WithTimeout(30*time.Second),
		receiptedit.WithUserAgent("my-shop/2.1"),
	)
	fmt.Println(client.BaseURL())
	// Output: https://receiptedit.com
}

func ExampleDocumentService_Create() {
	ctx := context.Background()
	client := receiptedit.New() // uses RECEIPTEDIT_API_KEY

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
	fmt.Println(doc.DocumentID, doc.Total)
}

func ExampleDocumentService_CreateLink() {
	ctx := context.Background()
	client := receiptedit.New()

	link, err := client.Receipts.CreateLink(ctx, &receiptedit.ReceiptRequest{
		Seller: receiptedit.Party{Name: "Elm Street Bakehouse", Address: "5 Elm Street\nAustin, TX 78701"},
		Items: []receiptedit.Item{
			{Description: "Sourdough loaf", Quantity: 2, UnitPrice: 6.5},
			{Description: "Latte", UnitPrice: 4.75},
		},
		TaxRate:       receiptedit.Float(8.25),
		PaymentMethod: "Card",
	}, &receiptedit.CreateOptions{IdempotencyKey: "order-1001"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(link.DownloadURL) // works for 24 hours
}

func ExampleDocumentService_Totals() {
	ctx := context.Background()
	client := receiptedit.New() // no key needed

	totals, err := client.Invoices.Totals(ctx, map[string]any{
		"seller":   map[string]any{"name": "Northwind Studio"},
		"items":    []any{map[string]any{"description": "Consulting", "quantity": 3, "unit_price": 85}},
		"tax_rate": 8.25,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(totals.Totals.Subtotal, totals.Totals.Tax, totals.Totals.Total)
}

func ExampleSalesTaxService_Get() {
	ctx := context.Background()
	client := receiptedit.New()

	ny, err := client.SalesTax.Get(ctx, "New York") // slug, name or two-letter code
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(ny.StateSalesTaxPct, ny.AvgCombinedSalesTaxPct)
}

func ExampleSalesTaxService_Zip() {
	ctx := context.Background()
	client := receiptedit.New()

	zip, err := client.SalesTax.Zip(ctx, "98101") // or "98101-2034"
	var apiErr *receiptedit.Error
	if errors.As(err, &apiErr) && apiErr.Code == receiptedit.CodeZipNotFound {
		log.Fatal("unknown ZIP code")
	} else if err != nil {
		log.Fatal(err)
	}
	fmt.Println(zip.RatePct, zip.Accuracy, zip.Mixed)
	for _, rate := range zip.Rates {
		fmt.Println(rate.Jurisdiction, rate.CombinedRatePct)
	}
}

func ExampleDocumentService_Create_eInvoice() {
	ctx := context.Background()
	client := receiptedit.New()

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
	var apiErr *receiptedit.Error
	if errors.As(err, &apiErr) && apiErr.Code == receiptedit.CodeEInvoiceRulesFailed {
		for _, issue := range apiErr.Details {
			fmt.Println(issue.Rule, issue.Message)
		}
		return
	} else if err != nil {
		log.Fatal(err)
	}
	fmt.Println(xml.ContentType) // application/xml
	_ = os.WriteFile("RE-2026-0042.xml", xml.Data, 0o644)
}

func ExampleEInvoiceService_Validate() {
	ctx := context.Background()
	client := receiptedit.New()

	file, err := os.ReadFile("invoice.xml") // XML or PDF
	if err != nil {
		log.Fatal(err)
	}
	report, err := client.EInvoices.Validate(ctx, file, nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(report.Valid, report.Format)
	for _, issue := range report.Errors {
		fmt.Println(issue.Rule, issue.Message)
	}
}

func ExampleClient_Layouts() {
	// A stand-in server so this example runs without the network.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"invoice":[{"id":"classic"},{"id":"modern"}],"receipt":[{"id":"thermal"},{"id":"simple"}]}`)
	}))
	defer server.Close()

	client := receiptedit.New(receiptedit.WithBaseURL(server.URL))
	layouts, err := client.Layouts(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	for _, layout := range layouts.Invoice {
		fmt.Println(layout.ID)
	}
	// Output:
	// classic
	// modern
}

func ExampleError() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"code":"INVALID_INPUT","message":"unit_price must be a number","field":"items[0].unit_price"}}`)
	}))
	defer server.Close()

	client := receiptedit.New(receiptedit.WithBaseURL(server.URL))
	_, err := client.Invoices.Totals(context.Background(), map[string]any{"items": []any{map[string]any{"unit_price": "ten"}}})

	var apiErr *receiptedit.Error
	if errors.As(err, &apiErr) {
		fmt.Println(apiErr.Status, apiErr.Code, apiErr.Field)
	}
	// Output: 400 INVALID_INPUT items[0].unit_price
}
