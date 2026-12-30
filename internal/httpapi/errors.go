package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

// Error is an API error, rendered as {"error": {"code", "message", "fields"}}.
// Messages are in English and never contain personal data.
type Error struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
}

func (e *Error) Error() string { return fmt.Sprintf("httpapi: %d %s: %s", e.Status, e.Code, e.Message) }

// NewError builds an API error.
func NewError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// Common errors (docs/specs/fetta-1.md §3.2).
var (
	ErrUnauthenticated = NewError(http.StatusUnauthorized, "unauthenticated", "A valid session is required.")
	ErrForbidden       = NewError(http.StatusForbidden, "forbidden", "Your role does not allow this operation.")
	ErrNotFound        = NewError(http.StatusNotFound, "not_found", "Resource not found.")
)

// Fields collects validation errors keyed by field path (for example
// "school.code" or "rows[3].class.section").
type Fields map[string]string

// Add records a problem with a field; the first message for a field wins.
func (f Fields) Add(field, message string) {
	if _, ok := f[field]; !ok {
		f[field] = message
	}
}

// Err returns a 400 invalid_request error listing the fields, or nil when
// there are none.
func (f Fields) Err() error {
	if len(f) == 0 {
		return nil
	}
	return Invalid(f)
}

// Invalid returns a 400 invalid_request error with the given fields.
func Invalid(fields map[string]string) *Error {
	return &Error{Status: http.StatusBadRequest, Code: "invalid_request", Message: "The request is not valid.", Fields: fields}
}

// InvalidField returns a 400 invalid_request error for a single field.
func InvalidField(field, message string) *Error {
	return Invalid(map[string]string{field: message})
}

type errorBody struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

// WriteError writes err as an API error. Errors that are not *Error become
// 500 internal_error; their text is logged (it must not contain personal
// data) but never sent to the client.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	if !errors.As(err, &e) {
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", routePath(r), "err", err)
		e = NewError(http.StatusInternalServerError, "internal_error", "Internal error.")
	}
	WriteJSON(w, e.Status, errorBody{Error: errorPayload{Code: e.Code, Message: e.Message, Fields: e.Fields}})
}

// routePath returns the path without query string, for logs.
func routePath(r *http.Request) string { return r.URL.Path }

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// DefaultMaxBody is the default request body limit.
const DefaultMaxBody = 1 << 20

// WritePDF sends a PDF as an attachment. name must be plain ASCII.
func WritePDF(w http.ResponseWriter, name string, pdf []byte) {
	WriteFile(w, "application/pdf", name, pdf)
}

// WriteFile sends an attachment. name must be plain ASCII.
func WriteFile(w http.ResponseWriter, mediaType, name string, content []byte) {
	h := w.Header()
	h.Set("Content-Type", mediaType)
	h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
	h.Set("Content-Length", strconv.Itoa(len(content)))
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

// DecodeJSON decodes the request body into v. An empty body is treated as
// "{}". Malformed JSON gives 400 invalid_request.
func DecodeJSON(w http.ResponseWriter, r *http.Request, v any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBody
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return NewError(http.StatusRequestEntityTooLarge, "invalid_request", "The request body is too large.")
		}
		return NewError(http.StatusBadRequest, "invalid_request", "The request body could not be read.")
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		body = []byte("{}")
	}
	if err := json.Unmarshal(body, v); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) && te.Field != "" {
			return InvalidField(te.Field, "Wrong type.")
		}
		return NewError(http.StatusBadRequest, "invalid_request", "The request body is not valid JSON.")
	}
	return nil
}
