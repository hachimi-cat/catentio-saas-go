package catentio

import "fmt"

// Error is the typed error returned on Forjio API envelope failures
// (`{data: null, error: {...}, meta: {...}}`) and non-2xx HTTP responses
// from the saas-catentio control plane. Branch on `.Code` to react to
// specific failure modes.
//
// Mirrors the Node + Python SDKs' `CatentioError`.
type Error struct {
	Code      string
	Message   string
	Status    int
	RequestID string
	Details   map[string]any
}

func (e *Error) Error() string {
	return fmt.Sprintf("catentio: %s: %s (HTTP %d)", e.Code, e.Message, e.Status)
}

// NetworkError is returned on transport failures (DNS, connect refused,
// TLS, body read errors).
type NetworkError struct {
	Message string
}

func (e *NetworkError) Error() string {
	return "catentio: network: " + e.Message
}

// RefreshError is returned when refreshing an OIDC access token fails.
type RefreshError struct {
	Code    string
	Message string
}

func (e *RefreshError) Error() string {
	return fmt.Sprintf("catentio: refresh: %s: %s", e.Code, e.Message)
}

func newErr(code, message string, status int) *Error {
	return &Error{Code: code, Message: message, Status: status}
}
