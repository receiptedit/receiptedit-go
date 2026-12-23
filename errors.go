package receiptedit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Error codes the API and this client use. Error.Code can also hold other
// codes the API adds later, or HTTP_<status> when the answer had no code.
const (
	CodeInvalidInput          = "INVALID_INPUT"
	CodeEInvoiceInput         = "EINVOICE_INPUT"
	CodeEInvoiceRulesFailed   = "EINVOICE_RULES_FAILED"
	CodeKeyRequired           = "KEY_REQUIRED"
	CodeInvalidKey            = "INVALID_KEY"
	CodeKeyBlocked            = "KEY_BLOCKED"
	CodeBrandNotAllowed       = "BRAND_NOT_ALLOWED"
	CodeIdempotencyKeyReused  = "IDEMPOTENCY_KEY_REUSED"
	CodeIdempotencyInProgress = "IDEMPOTENCY_IN_PROGRESS"
	CodeRateLimited           = "RATE_LIMITED"
	CodeMonthlyLimit          = "MONTHLY_LIMIT"
	CodeBusy                  = "BUSY"
	CodeStateNotFound         = "STATE_NOT_FOUND"
	CodeZipNotFound           = "ZIP_NOT_FOUND"
	CodeNetworkError          = "NETWORK_ERROR"
	CodeTimeout               = "TIMEOUT"
)

// Error is returned by the API, or for a network failure or timeout
// (Status 0). Read it with errors.As:
//
//	var apiErr *receiptedit.Error
//	if errors.As(err, &apiErr) {
//		fmt.Println(apiErr.Status, apiErr.Code, apiErr.Field, apiErr.Message)
//	}
type Error struct {
	// Status is the HTTP status, or 0 for network errors, timeouts and
	// input the client refused before sending.
	Status int
	// Code is the API error code, for example INVALID_INPUT, INVALID_KEY,
	// BRAND_NOT_ALLOWED, EINVOICE_INPUT, EINVOICE_RULES_FAILED, RATE_LIMITED,
	// MONTHLY_LIMIT, BUSY, STATE_NOT_FOUND, ZIP_NOT_FOUND, NETWORK_ERROR or TIMEOUT.
	Code string
	// Message is the human readable message from the API.
	Message string
	// Field is the input field at fault, for example items[0].unit_price.
	Field string
	// Details lists each official rule that failed, for EINVOICE_RULES_FAILED.
	Details []EInvoiceIssue
	// RetryAfter is the Retry-After header, or nil when the answer had none.
	RetryAfter *time.Duration
	// Body is the raw answer body.
	Body []byte
	// Err is the underlying network error, for NETWORK_ERROR and TIMEOUT.
	Err error
}

// Error returns a short description with the code, status and message.
func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString("receiptedit: ")
	b.WriteString(e.Code)
	if e.Status != 0 {
		fmt.Fprintf(&b, " (HTTP %d)", e.Status)
	}
	if e.Message != "" {
		b.WriteString(": ")
		b.WriteString(e.Message)
	}
	if e.Field != "" {
		fmt.Fprintf(&b, " [field %s]", e.Field)
	}
	return b.String()
}

// Unwrap returns the underlying network error, if any.
func (e *Error) Unwrap() error { return e.Err }

func parseRetryAfter(value string, now time.Time) *time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if seconds, err := strconv.ParseFloat(value, 64); err == nil {
		if seconds < 0 {
			seconds = 0
		}
		d := time.Duration(seconds * float64(time.Second))
		return &d
	}
	if at, err := http.ParseTime(value); err == nil {
		d := at.Sub(now)
		if d < 0 {
			d = 0
		}
		return &d
	}
	return nil
}

func errorFromResponse(status int, header http.Header, body []byte) *Error {
	e := &Error{
		Status:     status,
		Code:       fmt.Sprintf("HTTP_%d", status),
		Message:    fmt.Sprintf("Request failed with HTTP %d", status),
		RetryAfter: parseRetryAfter(header.Get("Retry-After"), time.Now()),
		Body:       body,
	}
	var envelope struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if len(body) == 0 || json.Unmarshal(body, &envelope) != nil || len(envelope.Error) == 0 {
		return e
	}
	var detail struct {
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Field   string          `json:"field"`
		Details json.RawMessage `json:"details"`
	}
	var text string
	switch {
	case json.Unmarshal(envelope.Error, &text) == nil:
		// Sales tax 404s: {"error": "state_not_found" or "zip_not_found", "message": ...}
		if text != "" {
			e.Code = strings.ToUpper(text)
		}
		if envelope.Message != "" {
			e.Message = envelope.Message
		}
	case json.Unmarshal(envelope.Error, &detail) == nil:
		if detail.Code != "" {
			e.Code = detail.Code
		}
		if detail.Message != "" {
			e.Message = detail.Message
		}
		e.Field = detail.Field
		var issues []EInvoiceIssue
		if len(detail.Details) > 0 && json.Unmarshal(detail.Details, &issues) == nil {
			e.Details = issues
		}
	}
	return e
}

func inputError(field, message string) *Error {
	return &Error{Code: CodeInvalidInput, Field: field, Message: message}
}
