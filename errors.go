package toutye

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// ErrorKind says what sort of failure an Error is.
type ErrorKind string

const (
	KindValidation     ErrorKind = "validation"     // 400, 422
	KindAuthentication ErrorKind = "authentication" // 401
	KindPermission     ErrorKind = "permission"     // 403
	KindNotFound       ErrorKind = "not_found"      // 404
	KindConflict       ErrorKind = "conflict"       // 409
	KindRateLimit      ErrorKind = "rate_limit"     // 429
	KindServer         ErrorKind = "server"         // 5xx
	KindConnection     ErrorKind = "connection"     // the request did not get an answer
	KindAPI            ErrorKind = "api"            // any other answer (402, 413, ...)
)

// Error is a failed call. Use errors.As to read it, or the Is* helpers.
type Error struct {
	Kind       ErrorKind
	StatusCode int           // 0 when there was no answer
	Code       string        // the API's error.code, like "not_found"
	Message    string        // the API's error.message, plain words
	Field      string        // the field at fault, when the API names one
	RequestID  string        // X-Request-Id of the answer, when sent
	RetryAfter time.Duration // from Retry-After on a 429, else 0
	Err        error         // the cause of a connection error
}

func (e *Error) Error() string {
	if e.StatusCode == 0 {
		return fmt.Sprintf("toutye: %s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("toutye: %d %s: %s", e.StatusCode, e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.Err }

func kindOf(err error, k ErrorKind) bool {
	var e *Error
	return errors.As(err, &e) && e.Kind == k
}

// IsValidation reports a refused request (400 or 422).
func IsValidation(err error) bool { return kindOf(err, KindValidation) }

// IsAuthentication reports a missing or wrong API key (401).
func IsAuthentication(err error) bool { return kindOf(err, KindAuthentication) }

// IsPermission reports a key that may not do this (403).
func IsPermission(err error) bool { return kindOf(err, KindPermission) }

// IsNotFound reports an item that is not in the account (404).
func IsNotFound(err error) bool { return kindOf(err, KindNotFound) }

// IsConflict reports an item not in a state that allows this (409).
func IsConflict(err error) bool { return kindOf(err, KindConflict) }

// IsRateLimit reports too many requests (429).
func IsRateLimit(err error) bool { return kindOf(err, KindRateLimit) }

// IsServer reports a failure on Toutye's side (5xx).
func IsServer(err error) bool { return kindOf(err, KindServer) }

// IsConnection reports a request that got no answer.
func IsConnection(err error) bool { return kindOf(err, KindConnection) }

func kindForStatus(status int) ErrorKind {
	switch {
	case status == 400 || status == 422:
		return KindValidation
	case status == 401:
		return KindAuthentication
	case status == 403:
		return KindPermission
	case status == 404:
		return KindNotFound
	case status == 409:
		return KindConflict
	case status == 429:
		return KindRateLimit
	case status >= 500:
		return KindServer
	}
	return KindAPI
}

func errorFromResponse(status int, header http.Header, body []byte) *Error {
	e := &Error{Kind: kindForStatus(status), StatusCode: status, RequestID: header.Get("X-Request-Id")}
	var parsed struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Field   string `json:"field"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Error != nil && parsed.Error.Code != "" {
		e.Code, e.Message, e.Field = parsed.Error.Code, parsed.Error.Message, parsed.Error.Field
	} else {
		e.Code, e.Message = "http_error", fmt.Sprintf("HTTP %d", status)
		if t := strings.TrimSpace(string(body)); t != "" {
			if len(t) > 200 {
				t = t[:200]
			}
			e.Message += ": " + t
		}
	}
	if status == 429 {
		if d, ok := parseRetryAfter(header.Get("Retry-After")); ok {
			e.RetryAfter = d
		}
	}
	return e
}

// SignatureError is a webhook delivery that failed verification.
type SignatureError struct {
	Reason string
}

func (e *SignatureError) Error() string { return "toutye: invalid_signature: " + e.Reason }

// Code is always "invalid_signature".
func (e *SignatureError) Code() string { return "invalid_signature" }
