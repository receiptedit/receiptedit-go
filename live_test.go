package receiptedit

import (
	"context"
	"errors"
	"math"
	"os"
	"testing"
	"time"
)

// Live tests call the free, no-key endpoints of the real API. They make no
// documents and send no key. Run them with:
//
//	RECEIPTEDIT_LIVE=1 go test -run Live -v
//
// RECEIPTEDIT_BASE_URL changes the host (default https://receiptedit.com).

var liveInvoice = map[string]any{
	"number": "INV-SDK-GO-1",
	"seller": map[string]any{"name": "Northwind Studio", "address": "12 Market Street\nPortland, OR 97205"},
	"buyer":  map[string]any{"name": "Contoso Ltd"},
	"items": []any{
		map[string]any{"description": "Website design", "quantity": 1, "unit_price": 1200},
		map[string]any{"description": "Hosting (12 months)", "quantity": 12, "unit_price": 15},
	},
	"tax_rate":  8.25,
	"tax_label": "Sales tax",
}

func liveClient(t *testing.T) *Client {
	t.Helper()
	if os.Getenv("RECEIPTEDIT_LIVE") != "1" {
		t.Skip("set RECEIPTEDIT_LIVE=1 to call the real API")
	}
	base := os.Getenv("RECEIPTEDIT_BASE_URL")
	if base == "" {
		base = DefaultBaseURL
	}
	return New(WithAPIKey(""), WithBaseURL(base), WithMaxRetryDelay(20*time.Second))
}

// pause spaces out live calls so the per-minute limit is not hit.
func pause() { time.Sleep(2 * time.Second) }

func near(a, b float64) bool { return math.Abs(a-b) < 0.001 }

func TestLiveFreeEndpoints(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()

	layouts, err := c.Layouts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(layouts.Invoice) != 2 || layouts.Invoice[0].ID != "classic" || layouts.Invoice[1].ID != "modern" {
		t.Fatalf("invoice layouts %+v", layouts.Invoice)
	}
	pause()

	ny, err := c.SalesTax.Get(ctx, "New York")
	if err != nil {
		t.Fatal(err)
	}
	if ny.Slug != "new-york" || ny.StateCode != "NY" {
		t.Fatalf("New York %+v", ny)
	}
	pause()

	tx, err := c.SalesTax.Get(ctx, "TX")
	if err != nil {
		t.Fatal(err)
	}
	if tx.State != "Texas" {
		t.Fatalf("TX %+v", tx)
	}
	pause()

	seattle, err := c.SalesTax.Zip(ctx, "98101")
	if err != nil {
		t.Fatal(err)
	}
	if seattle.StateCode != "WA" || seattle.RatePct <= 0 || len(seattle.Rates) == 0 {
		t.Fatalf("98101 %+v", seattle)
	}
	pause()

	_, err = c.SalesTax.Zip(ctx, "00000")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != CodeZipNotFound {
		t.Fatalf("00000: %v", err)
	}
	pause()

	totals, err := c.Invoices.Totals(ctx, liveInvoice)
	if err != nil {
		t.Fatal(err)
	}
	if !near(totals.Totals.Subtotal, 1380) || !near(totals.Totals.Tax, 113.85) || !near(totals.Totals.Total, 1493.85) {
		t.Fatalf("invoice totals %+v", totals.Totals)
	}
	pause()

	receipt, err := c.Receipts.Totals(ctx, &ReceiptRequest{
		Number: "R-SDK-GO-1", Time: "14:05",
		Seller:        Party{Name: "Elm Street Bakehouse", Address: "5 Elm Street\nAustin, TX 78701"},
		Items:         []Item{{Description: "Sourdough loaf", Quantity: 2, UnitPrice: 6.5}, {Description: "Latte", UnitPrice: 4.75}},
		TaxRate:       Float(8.25),
		PaymentMethod: "Card",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !near(receipt.Totals.Total, 19.21) {
		t.Fatalf("receipt totals %+v", receipt.Totals)
	}
	pause()

	// An XRechnung body without the seller country fails the e-invoice input check.
	_, err = c.Invoices.Totals(ctx, &InvoiceRequest{
		Language: "de", Currency: "EUR", Number: "RE-SDK-GO-1", Date: time.Now().Format("2006-01-02"),
		TaxRate: Float(19), TaxLabel: "USt.",
		Seller: Party{Name: "Lindenhof Druckerei GmbH", Street: "Lindenstrasse 4", PostalCode: "10969", City: "Berlin",
			TaxID: "DE123456789", ContactName: "Rechnungsstelle", Phone: "+49 30 1234567", Email: "rechnung@lindenhof.example"},
		Buyer: &Party{Name: "Stadtwerke Musterstadt", Street: "Am Markt 1", PostalCode: "12345", City: "Musterstadt", Country: "DE", Email: "eingang@stadtwerke.example"},
		Items: []Item{
			{Description: "Broschueren A5, 500 Stueck", Quantity: 1, Unit: "pcs", UnitPrice: 420},
			{Description: "Satz und Gestaltung", Quantity: 3, Unit: "hour", UnitPrice: 65},
		},
		EInvoice: &EInvoiceOptions{Format: "xrechnung", BuyerReference: "991-01234-56",
			Payment: &EInvoicePayment{IBAN: "DE02 1203 0000 0000 2020 51", AccountName: "Lindenhof Druckerei GmbH"}},
	})
	if !errors.As(err, &apiErr) || apiErr.Status != 422 || apiErr.Code != CodeEInvoiceInput || apiErr.Field != "seller.country" {
		t.Fatalf("e-invoice input: %v", err)
	}
}
