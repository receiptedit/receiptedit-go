package receiptedit

import "encoding/json"

// Float returns a pointer to v. Use it for optional numbers where 0 has a
// meaning, such as TaxRate.
func Float(v float64) *float64 { return &v }

// Bool returns a pointer to v. Use it for optional true or false fields,
// such as Item.Taxable.
func Bool(v bool) *bool { return &v }

// Party is a seller, buyer or ship-to address. Every field is optional,
// except that the seller needs a Name.
type Party struct {
	// Name of the business or person. For the seller, brand names from the
	// ReceiptEdit catalog are refused with BRAND_NOT_ALLOWED.
	Name string `json:"name,omitempty"`
	// Address is up to 6 lines, separated by \n.
	Address string `json:"address,omitempty"`
	Email   string `json:"email,omitempty"`
	Phone   string `json:"phone,omitempty"`
	Website string `json:"website,omitempty"`
	// TaxID is a VAT, GST, EIN or other tax number to print.
	TaxID string `json:"tax_id,omitempty"`
	// Street and number. With City, PostalCode and Country, needed for e-invoices.
	Street     string `json:"street,omitempty"`
	City       string `json:"city,omitempty"`
	PostalCode string `json:"postal_code,omitempty"`
	// Country is an ISO 3166 two-letter code, for example DE. Required on e-invoices.
	Country string `json:"country,omitempty"`
	// ContactName is the contact person (XRechnung needs the seller contact
	// name, phone and email).
	ContactName string `json:"contact_name,omitempty"`
	// CompanyID is a company register number, for example HRB 12345 B.
	CompanyID string `json:"company_id,omitempty"`
	// ElectronicAddress is an e-invoice address: an email, or a Peppol ID
	// like 0088:5798000000001.
	ElectronicAddress string `json:"electronic_address,omitempty"`
}

// Item is one line of a document.
type Item struct {
	Description string `json:"description"`
	// Quantity defaults to 1 when left at 0.
	Quantity float64 `json:"quantity,omitempty"`
	// UnitPrice is always sent; 0 makes a free line.
	UnitPrice float64 `json:"unit_price"`
	Unit      string  `json:"unit,omitempty"`
	// TaxRate is this line's tax rate, when lines have different rates.
	TaxRate *float64 `json:"tax_rate,omitempty"`
	// Taxable set to false leaves this line untaxed.
	Taxable         *bool   `json:"taxable,omitempty"`
	Discount        float64 `json:"discount,omitempty"`
	DiscountPercent float64 `json:"discount_percent,omitempty"`
	// TaxCategory is for e-invoices only: the VAT category of this line
	// (S standard; Z, E, AE, K, G or O for 0% lines).
	TaxCategory string `json:"tax_category,omitempty"`
}

// TaxLine is one of several taxes on every line, for example CGST and SGST.
type TaxLine struct {
	Label string  `json:"label"`
	Rate  float64 `json:"rate"`
}

// CustomField is an extra label and value printed on the document.
type CustomField struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// QRCode is printed on the document. Label is optional.
type QRCode struct {
	Data  string `json:"data"`
	Label string `json:"label,omitempty"`
}

// EInvoicePayment holds the payment details of an e-invoice.
type EInvoicePayment struct {
	IBAN        string `json:"iban,omitempty"`
	BIC         string `json:"bic,omitempty"`
	AccountName string `json:"account_name,omitempty"`
	// MeansCode is a UNTDID 4461 code: 58 SEPA credit transfer (default with
	// an IBAN), 30 bank transfer, 48 card, 59 SEPA direct debit.
	MeansCode string `json:"means_code,omitempty"`
}

// EInvoiceOptions turns an invoice into an EU e-invoice. Formats facturx and
// zugferd return a PDF with the XML inside; xrechnung, xrechnung_cii and
// peppol return XML (application/xml).
type EInvoiceOptions struct {
	// Format is facturx, zugferd, xrechnung, xrechnung_cii or peppol.
	Format string `json:"format"`
	// BuyerReference is BT-10. Required for XRechnung (the Leitweg-ID).
	// Peppol needs this or OrderReference.
	BuyerReference string `json:"buyer_reference,omitempty"`
	// OrderReference is the buyer's purchase order number (BT-13).
	OrderReference string `json:"order_reference,omitempty"`
	// DeliveryDate is YYYY-MM-DD and defaults to the invoice date.
	DeliveryDate string           `json:"delivery_date,omitempty"`
	PeriodStart  string           `json:"period_start,omitempty"`
	PeriodEnd    string           `json:"period_end,omitempty"`
	Payment      *EInvoicePayment `json:"payment,omitempty"`
	// ZeroRateCategory is the VAT category for lines without VAT (Z, E, AE, K, G or O).
	ZeroRateCategory string `json:"zero_rate_category,omitempty"`
	// ExemptionReason says why there is no VAT (required for E).
	ExemptionReason string `json:"exemption_reason,omitempty"`
}

// InvoiceRequest is the body for Invoices.Create, CreateLink and Totals.
// See https://receiptedit.com/api/v1/openapi.json for every field.
type InvoiceRequest struct {
	// DocumentType is invoice (default), quote, estimate, proforma,
	// credit_note, purchase_order or packing_slip.
	DocumentType string `json:"document_type,omitempty"`
	// Layout is classic (default) or modern.
	Layout string `json:"layout,omitempty"`
	// Format is pdf (default) or png.
	Format string `json:"format,omitempty"`
	// Language is en, es, fr, de, pt, it, nl, hi, ar, zh or ja.
	Language string `json:"language,omitempty"`
	Title    string `json:"title,omitempty"`
	Number   string `json:"number,omitempty"`
	// Date is YYYY-MM-DD.
	Date       string `json:"date,omitempty"`
	DueDate    string `json:"due_date,omitempty"`
	ValidUntil string `json:"valid_until,omitempty"`
	// Currency is an ISO 4217 code, for example USD or EUR.
	Currency string `json:"currency,omitempty"`
	// Locale is for example en-US or de-DE.
	Locale string `json:"locale,omitempty"`
	Seller Party  `json:"seller"`
	Buyer  *Party `json:"buyer,omitempty"`
	ShipTo *Party `json:"ship_to,omitempty"`
	Items  []Item `json:"items"`
	// TaxRate in percent. Use Float(0) to send an explicit 0.
	TaxRate  *float64 `json:"tax_rate,omitempty"`
	TaxLabel string   `json:"tax_label,omitempty"`
	// Taxes puts several taxes on every line, for example CGST and SGST. Up to 3.
	Taxes            []TaxLine     `json:"taxes,omitempty"`
	PricesIncludeTax bool          `json:"prices_include_tax,omitempty"`
	Discount         float64       `json:"discount,omitempty"`
	DiscountPercent  float64       `json:"discount_percent,omitempty"`
	Shipping         float64       `json:"shipping,omitempty"`
	AmountPaid       float64       `json:"amount_paid,omitempty"`
	Notes            string        `json:"notes,omitempty"`
	Terms            string        `json:"terms,omitempty"`
	PaymentDetails   string        `json:"payment_details,omitempty"`
	CustomFields     []CustomField `json:"custom_fields,omitempty"`
	QRCode           *QRCode       `json:"qr_code,omitempty"`
	// Barcode is Code 128 barcode text.
	Barcode string `json:"barcode,omitempty"`
	// Logo is a PNG, JPEG or WebP data URL, 300 KB or smaller.
	Logo string `json:"logo,omitempty"`
	// AccentColor is #RRGGBB.
	AccentColor string `json:"accent_color,omitempty"`
	// EInvoice makes an EU e-invoice instead of a plain PDF.
	EInvoice *EInvoiceOptions `json:"einvoice,omitempty"`
}

// ReceiptRequest is the body for Receipts.Create, CreateLink and Totals.
// See https://receiptedit.com/api/v1/openapi.json for every field.
type ReceiptRequest struct {
	// DocumentType is receipt (default), donation_receipt or rent_receipt.
	DocumentType string `json:"document_type,omitempty"`
	// Layout is thermal (default) or simple.
	Layout string `json:"layout,omitempty"`
	// Format is pdf (default) or png.
	Format   string `json:"format,omitempty"`
	Language string `json:"language,omitempty"`
	Title    string `json:"title,omitempty"`
	Number   string `json:"number,omitempty"`
	// Date is YYYY-MM-DD.
	Date string `json:"date,omitempty"`
	// Time is for example 14:05.
	Time     string `json:"time,omitempty"`
	Currency string `json:"currency,omitempty"`
	Locale   string `json:"locale,omitempty"`
	Seller   Party  `json:"seller"`
	Buyer    *Party `json:"buyer,omitempty"`
	Items    []Item `json:"items"`
	// TaxRate in percent. Use Float(0) to send an explicit 0.
	TaxRate          *float64      `json:"tax_rate,omitempty"`
	TaxLabel         string        `json:"tax_label,omitempty"`
	Taxes            []TaxLine     `json:"taxes,omitempty"`
	PricesIncludeTax bool          `json:"prices_include_tax,omitempty"`
	Discount         float64       `json:"discount,omitempty"`
	DiscountPercent  float64       `json:"discount_percent,omitempty"`
	Shipping         float64       `json:"shipping,omitempty"`
	Tip              float64       `json:"tip,omitempty"`
	AmountPaid       float64       `json:"amount_paid,omitempty"`
	PaymentMethod    string        `json:"payment_method,omitempty"`
	Notes            string        `json:"notes,omitempty"`
	CustomFields     []CustomField `json:"custom_fields,omitempty"`
	QRCode           *QRCode       `json:"qr_code,omitempty"`
	Barcode          string        `json:"barcode,omitempty"`
	Logo             string        `json:"logo,omitempty"`
	AccentColor      string        `json:"accent_color,omitempty"`
}

// TaxAmount is one tax in a totals answer.
type TaxAmount struct {
	Label         string  `json:"label"`
	Rate          float64 `json:"rate"`
	Amount        float64 `json:"amount"`
	TaxableAmount float64 `json:"taxable_amount"`
}

// TotalsSummary holds the money totals of a document.
type TotalsSummary struct {
	DocumentType     string      `json:"document_type"`
	Currency         string      `json:"currency"`
	Subtotal         float64     `json:"subtotal"`
	Discount         float64     `json:"discount"`
	Tax              float64     `json:"tax"`
	Taxes            []TaxAmount `json:"taxes"`
	PricesIncludeTax bool        `json:"prices_include_tax"`
	Shipping         float64     `json:"shipping"`
	Tip              float64     `json:"tip"`
	Total            float64     `json:"total"`
	AmountPaid       float64     `json:"amount_paid"`
	BalanceDue       float64     `json:"balance_due"`
}

// TotalsLine is one worked-out line in a totals answer.
type TotalsLine struct {
	Description string    `json:"description"`
	Quantity    float64   `json:"quantity"`
	UnitPrice   float64   `json:"unit_price"`
	Discount    float64   `json:"discount"`
	Amount      float64   `json:"amount"`
	Taxes       []TaxLine `json:"taxes"`
}

// Totals is the answer of Invoices.Totals and Receipts.Totals.
type Totals struct {
	DocumentType string        `json:"document_type"`
	Currency     string        `json:"currency"`
	Totals       TotalsSummary `json:"totals"`
	Lines        []TotalsLine  `json:"lines"`
}

// Document is a made document as bytes, with the API's response headers.
type Document struct {
	// Data is the file: PDF, PNG, or XML for the xrechnung, xrechnung_cii
	// and peppol e-invoice formats.
	Data []byte
	// ContentType is application/pdf, image/png or application/xml.
	ContentType string
	// FileName is the suggested file name, when the API sent one.
	FileName string
	// DocumentID is the ID stamped into the file (X-ReceiptEdit-Document-Id).
	DocumentID string
	// Total is the document total and currency, for example "1493.85 USD".
	Total string
	// RemainingMonth is the number of documents left this month, when sent.
	RemainingMonth *int
	// Replayed is true when the answer is a stored copy for a repeated
	// Idempotency-Key.
	Replayed bool
	// IdempotencyKey is the key that was sent (yours, or one the client made).
	IdempotencyKey string
}

// LinkEInvoice describes the e-invoice behind a DocumentLink.
type LinkEInvoice struct {
	Format   string `json:"format"`
	Standard string `json:"standard"`
	Valid    bool   `json:"valid"`
}

// DocumentLink is the answer of CreateLink. DownloadURL works for 24 hours.
type DocumentLink struct {
	DocumentID  string `json:"document_id"`
	DownloadURL string `json:"download_url"`
	// PDFDownloadURL is a readable PDF copy, when the main file is an XML e-invoice.
	PDFDownloadURL string        `json:"pdf_download_url,omitempty"`
	EInvoice       *LinkEInvoice `json:"einvoice,omitempty"`
	ExpiresAt      string        `json:"expires_at"`
	FileName       string        `json:"file_name"`
	Format         string        `json:"format"`
	Totals         TotalsSummary `json:"totals"`
	// Remaining is the number of documents left this month.
	Remaining *int `json:"remaining"`

	// Total is the X-ReceiptEdit-Total header, for example "1493.85 USD".
	Total string `json:"-"`
	// RemainingMonth is the X-RateLimit-Remaining-Month header.
	RemainingMonth *int `json:"-"`
	// Replayed is true when the answer is a stored copy for a repeated
	// Idempotency-Key.
	Replayed bool `json:"-"`
	// IdempotencyKey is the key that was sent.
	IdempotencyKey string `json:"-"`
	// Raw is the full JSON answer.
	Raw json.RawMessage `json:"-"`
}

// Layout is one invoice or receipt layout.
type Layout struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Language is a document language the API can print.
type Language struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// Layouts lists the invoice and receipt layouts, document types and languages.
type Layouts struct {
	Invoice       []Layout `json:"invoice"`
	Receipt       []Layout `json:"receipt"`
	DocumentTypes struct {
		Invoice []string `json:"invoice"`
		Receipt []string `json:"receipt"`
	} `json:"document_types"`
	Languages []Language `json:"languages"`
	Docs      string     `json:"docs,omitempty"`
}

// SalesTaxStateSummary is one state in a SalesTaxIndex.
type SalesTaxStateSummary struct {
	Name                   string  `json:"name"`
	Code                   string  `json:"code"`
	Slug                   string  `json:"slug"`
	StateSalesTaxPct       float64 `json:"state_sales_tax_pct"`
	AvgCombinedSalesTaxPct float64 `json:"avg_combined_sales_tax_pct"`
	RateLabel              string  `json:"rate_label"`
	OfficialSource         string  `json:"official_source"`
	Endpoint               string  `json:"endpoint"`
}

// SalesTaxIndex lists all 50 states with base and average combined rates.
type SalesTaxIndex struct {
	API         string                 `json:"api"`
	Version     string                 `json:"version"`
	RatesAsOf   string                 `json:"rates_as_of"`
	TotalStates int                    `json:"total_states"`
	Attribution string                 `json:"attribution"`
	States      []SalesTaxStateSummary `json:"states"`
}

// SalesTaxState is the sales tax guide for one state.
type SalesTaxState struct {
	State                  string            `json:"state"`
	StateCode              string            `json:"state_code"`
	Slug                   string            `json:"slug"`
	Nickname               string            `json:"nickname,omitempty"`
	StateSalesTaxPct       float64           `json:"state_sales_tax_pct"`
	AvgCombinedSalesTaxPct float64           `json:"avg_combined_sales_tax_pct"`
	RateLabel              string            `json:"rate_label"`
	RateNote               string            `json:"rate_note,omitempty"`
	RatesAsOf              string            `json:"rates_as_of"`
	AverageRateNote        string            `json:"average_rate_note,omitempty"`
	GroceryTaxStatus       string            `json:"grocery_tax_status,omitempty"`
	GroceryTaxNote         string            `json:"grocery_tax_note,omitempty"`
	GrocerySource          string            `json:"grocery_source,omitempty"`
	LodgingTaxes           []json.RawMessage `json:"lodging_taxes"`
	LodgingTaxStatus       string            `json:"lodging_tax_status,omitempty"`
	LodgingTaxNote         string            `json:"lodging_tax_note,omitempty"`
	LodgingSource          string            `json:"lodging_source,omitempty"`
	RateReference          string            `json:"rate_reference,omitempty"`
	OfficialSource         string            `json:"official_source,omitempty"`
	TopCities              []json.RawMessage `json:"top_cities"`
	Source                 string            `json:"source,omitempty"`
	DataYear               int               `json:"data_year,omitempty"`
	LastUpdated            string            `json:"last_updated,omitempty"`
	Attribution            string            `json:"attribution"`
}

// ZipSalesTaxRate is one rate area inside a ZIP code. Nil pointers mean the
// part does not apply.
type ZipSalesTaxRate struct {
	CombinedRatePct float64  `json:"combined_rate_pct"`
	StateRatePct    float64  `json:"state_rate_pct"`
	CountyRatePct   *float64 `json:"county_rate_pct"`
	CityRatePct     *float64 `json:"city_rate_pct"`
	SpecialRatePct  *float64 `json:"special_rate_pct"`
	// LocalRatePct is Illinois only: all local taxes together.
	LocalRatePct *float64 `json:"local_rate_pct,omitempty"`
	Jurisdiction string   `json:"jurisdiction"`
	// Share is the part of the ZIP (0 to 1) at this rate.
	Share *float64 `json:"share"`
	// LandShare is for estimates: the part of the ZIP's land area.
	LandShare *float64 `json:"land_share,omitempty"`
}

// ZipSalesTax is the combined state and local sales tax for a US ZIP code.
type ZipSalesTax struct {
	Zip       string `json:"zip"`
	State     string `json:"state"`
	StateCode string `json:"state_code"`
	// RatePct is the rate for most of the ZIP (largest share).
	RatePct float64 `json:"rate_pct"`
	// Zip5RatePct is the state's official rate for the 5-digit ZIP, when the
	// state publishes one.
	Zip5RatePct *float64          `json:"zip5_rate_pct"`
	Rates       []ZipSalesTaxRate `json:"rates"`
	// Mixed is true when parts of the ZIP have different rates.
	Mixed              bool `json:"mixed"`
	LocalTaxesIncluded bool `json:"local_taxes_included"`
	// Accuracy is address, zip_plus_4, zip, estimate, statewide or state_only.
	Accuracy     string `json:"accuracy"`
	AccuracyNote string `json:"accuracy_note"`
	// AvgCombinedSalesTaxPct is only on state_only answers: the state's
	// average combined rate, as a hint.
	AvgCombinedSalesTaxPct *float64 `json:"avg_combined_sales_tax_pct,omitempty"`
	RatesAsOf              string   `json:"rates_as_of"`
	Note                   string   `json:"note"`
	Sources                []string `json:"sources"`
	Attribution            string   `json:"attribution"`
}

// EInvoiceIssue is one failed or warned rule in an e-invoice check.
type EInvoiceIssue struct {
	Rule    string `json:"rule,omitempty"`
	Message string `json:"message"`
	// Location is the XPath of the element.
	Location string `json:"location,omitempty"`
	Source   string `json:"source,omitempty"`
	Field    string `json:"field,omitempty"`
}

// EInvoiceCheck is one step of an e-invoice check.
type EInvoiceCheck struct {
	Check    string `json:"check"`
	Passed   bool   `json:"passed"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
}

// EInvoiceReport is the answer of EInvoices.Validate.
type EInvoiceReport struct {
	Valid  bool   `json:"valid"`
	Format string `json:"format"`
	// Syntax is UBL or CII, or nil when the file was not recognized.
	Syntax          *string         `json:"syntax"`
	Document        *string         `json:"document"`
	CustomizationID *string         `json:"customization_id"`
	FromPDF         bool            `json:"from_pdf"`
	Attachment      *string         `json:"attachment"`
	Checks          []EInvoiceCheck `json:"checks"`
	Errors          []EInvoiceIssue `json:"errors"`
	Warnings        []EInvoiceIssue `json:"warnings"`
	Rules           string          `json:"rules"`
	Stored          bool            `json:"stored"`
}
