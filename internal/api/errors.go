package api

import (
	"encoding/json"
	"net/http"
)

// Refusal codes. The code is the contract; the message is not, and nothing may match on it.
const (
	CodeInvalid         = "invalid"
	CodeUnauthenticated = "unauthenticated"
	CodeNotFound        = "not_found"
	CodeConflict        = "conflict"
	// CodeChanged is a conflict of one kind: a post written over a change made since it was read.
	// Writing it again with no version writes over the change.
	CodeChanged              = "changed"
	CodeForbidden            = "forbidden"
	CodeUnsupportedMediaType = "unsupported_media_type"
	CodeNotAcceptable        = "not_acceptable"
	CodeBodyTooLarge         = "body_too_large"
	CodeRateLimited          = "rate_limited"
	CodeRelayFailed          = "relay_failed"
	CodeProxyFailed          = "proxy_failed"
	CodeNotPublishable       = "not_publishable"
	CodeInstagramFailed      = "instagram_failed"
	CodeInternal             = "internal"
)

// errorBody is the shape of every refusal.
//
// Ok is for a caller reading the body without the status line, which is most tool-calling
// harnesses.
type errorBody struct {
	Ok      bool   `json:"ok"`
	Code    string `json:"code"`
	Message string `json:"message"`
	// Problems are each thing that keeps a post from being published, for not_publishable.
	Problems []string `json:"problems,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// refuse is the only place a refusal is written, so there is one spelling of the envelope.
// The message names the limit or the value; a refusal a caller cannot act on is a bug.
func refuse(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, errorBody{Code: code, Message: message})
}
