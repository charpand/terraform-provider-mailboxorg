package client

import (
	"errors"
	"fmt"
)

// Documented mailbox.org JSON-RPC error codes.
const (
	codeAccessDenied  = 2
	codeNoPermission  = 8
	codeInvalidAuthID = 253
	// The DNS TXT record that proves ownership of a domain is missing.
	codeDNSRecordMissing = 218
	// Password login refused because the account uses two-factor authentication.
	codeTwoFactorActive   = 488
	codeAPIKeyRejected    = 493
	codeAPIKeyUnavailable = 494
)

var (
	// ErrAuthentication is returned when credentials or the session are rejected.
	ErrAuthentication = errors.New("authentication failed")
	// ErrForbidden is returned when the API refuses access to an object (code 8).
	// The API uses it both for objects the caller may not manage and for objects
	// that do not exist, so the two cannot be told apart.
	ErrForbidden = errors.New("not permitted or does not exist")
	// ErrTemporary is returned when the API says to try again later.
	ErrTemporary = errors.New("temporary API failure")
	// ErrTransport is returned when a request could not be completed or answered.
	ErrTransport = errors.New("transport error")
	// ErrDecode is returned when a response is not a valid JSON-RPC answer.
	ErrDecode = errors.New("decode error")
	// ErrAmbiguous is returned when a mutating request was sent but its outcome is unknown.
	ErrAmbiguous = errors.New("outcome of mutating request unknown")
)

// APIError is a JSON-RPC error object returned by the mailbox.org API.
// It carries the method name but never request parameters, so it is safe to log.
type APIError struct {
	Method  string
	Code    int
	Message string
	Data    any
}

func (e *APIError) Error() string {
	msg := fmt.Sprintf("mailbox.org %s: error %d: %s", e.Method, e.Code, e.Message)
	if detail, ok := e.Data.(string); ok && detail != "" {
		msg += " (" + detail + ")"
	}
	switch e.Code {
	case codeDNSRecordMissing:
		msg += txtRecordHint(e.Data)
	case codeTwoFactorActive:
		msg += ". Create an API key in the mailbox.org console and use it instead of the password"
	case codeAPIKeyRejected:
		msg += ". Check the API key in the mailbox.org console, or create a new one if it expired or was deleted"
	}
	return msg
}

// txtRecordHint names the record that error 218 asks for. Only these two
// documented, public values are printed: other data may echo request parameters.
func txtRecordHint(data any) string {
	record, _ := data.(map[string]any)
	host, _ := record["host"].(string)
	txt, _ := record["txt"].(string)
	if host == "" || txt == "" {
		return ""
	}
	return fmt.Sprintf(". Create a DNS TXT record for %s with the value %s", host, txt)
}

// Is lets errors.Is match the auth, permission and temporary codes. Messages are localised
// by the API, so only the numeric code is ever inspected.
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrAuthentication:
		return e.Code == codeAccessDenied || e.Code == codeInvalidAuthID ||
			e.Code == codeTwoFactorActive || e.Code == codeAPIKeyRejected
	case ErrTemporary:
		return e.Code == codeAPIKeyUnavailable
	case ErrForbidden:
		return e.Code == codeNoPermission
	}
	return false
}
