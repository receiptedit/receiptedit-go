# Changelog

## 1.0.0 - 2026-12-23

First release.

- Invoices and receipts as file bytes (`Create`) or a 24-hour download link (`CreateLink`).
- Free totals for invoices and receipts, with the same input checks as document calls.
- Layouts, document types and languages.
- US sales tax by state (slug, name or code) and by ZIP code, with `STATE_NOT_FOUND` and `ZIP_NOT_FOUND` errors.
- EU e-invoices (Factur-X, ZUGFeRD, XRechnung UBL and CII, Peppol) and e-invoice file checks.
- Retries on `BUSY`, `RATE_LIMITED` and `IDEMPOTENCY_IN_PROGRESS` with `Retry-After`, one `Idempotency-Key` per document call.
- Typed `*Error` with status, code, field and failed e-invoice rules.
