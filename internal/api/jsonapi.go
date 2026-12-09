package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"publicio/internal/store"
)

// MediaType is JSON:API's, which /api/v1 speaks both ways.
const MediaType = "application/vnd.api+json"

// document is a JSON:API top-level document. Data is a resource, a slice of them, or absent.
type document struct {
	JSONAPI jsonapiObject `json:"jsonapi"`
	Data    any           `json:"data,omitempty"`
	Errors  []apiError    `json:"errors,omitempty"`
	Meta    any           `json:"meta,omitempty"`
	Links   *links        `json:"links,omitempty"`
}

type jsonapiObject struct {
	Version string `json:"version"`
}

var v11 = jsonapiObject{Version: "1.1"}

type resource struct {
	Type          string                  `json:"type"`
	ID            string                  `json:"id"`
	Attributes    any                     `json:"attributes,omitempty"`
	Relationships map[string]relationship `json:"relationships,omitempty"`
	Links         *links                  `json:"links,omitempty"`
}

// relationship is a to-one one: a resource's identifier, or null.
type relationship struct {
	Data *identifier `json:"data"`
}

type identifier struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type links struct {
	Self string `json:"self,omitempty"`
	Next string `json:"next,omitempty"`
}

// apiError is one error object. Code is the same contract as the interface's refusal codes.
type apiError struct {
	Status string `json:"status"`
	Code   string `json:"code"`
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
}

func writeDoc(w http.ResponseWriter, status int, doc document) {
	doc.JSONAPI = v11
	w.Header().Set("Content-Type", MediaType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(doc)
}

func refuseDoc(w http.ResponseWriter, status int, code string, details ...string) {
	errs := make([]apiError, len(details))
	for i, d := range details {
		errs[i] = apiError{Status: strconv.Itoa(status), Code: code, Title: http.StatusText(status), Detail: d}
	}
	writeDoc(w, status, document{Errors: errs})
}

// isV1 is whether a request is to /api/v1, whose every answer is a JSON:API document, refusals
// included.
func isV1(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/api/v1/") }

// refuseFor is a refusal in the shape of where it was asked: a JSON:API error document under
// /api/v1, and the interface's own everywhere else.
func refuseFor(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	if isV1(r) {
		refuseDoc(w, status, code, message)
		return
	}
	refuse(w, status, code, message)
}

// plainMedia is whether a media type is JSON:API's with no parameters but ext and profile, the
// only ones the spec lets a server accept.
func plainMedia(value string) bool {
	mt, params, err := mime.ParseMediaType(value)
	if err != nil || mt != MediaType {
		return false
	}
	for k := range params {
		if k != "ext" && k != "profile" {
			return false
		}
	}
	return true
}

// mediaRefusal is why JSON:API's rules on media types refuse a request, or 0.
//
// A body is in JSON:API's media type, or 415, unless the route takes another. An Accept that
// names JSON:API's only with parameters it cannot honor is 406; one that names it bare, or names
// it not at all, is answered.
func mediaRefusal(r *http.Request, bodyOwn bool) (int, string) {
	if !bodyOwn && r.ContentLength != 0 && r.Body != nil && r.Body != http.NoBody {
		if !plainMedia(r.Header.Get("Content-Type")) {
			return http.StatusUnsupportedMediaType, "Send " + MediaType + ", with no parameters but ext and profile."
		}
	}
	named, plain := false, false
	for _, v := range r.Header.Values("Accept") {
		for _, part := range strings.Split(v, ",") {
			mt, _, err := mime.ParseMediaType(strings.TrimSpace(part))
			if err != nil || mt != MediaType {
				continue
			}
			named = true
			plain = plain || plainMedia(strings.TrimSpace(part))
		}
	}
	if named && !plain {
		return http.StatusNotAcceptable, "Accept " + MediaType + " with no parameters but ext and profile."
	}
	return 0, ""
}

// in is a request's document.
type in[T any] struct {
	JSONAPI *jsonapiObject `json:"jsonapi"`
	Data    T              `json:"data"`
	Meta    map[string]any `json:"meta"`
}

// decodeDoc reads a JSON:API request document, refusing anything it does not recognize: a
// caller's typo'd field is a refusal saying so.
func decodeDoc(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, bodyMax))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var over *http.MaxBytesError
		if errors.As(err, &over) {
			refuseDoc(w, http.StatusRequestEntityTooLarge, CodeBodyTooLarge, fmt.Sprintf("That request body is over %d MB.", bodyMax>>20))
			return false
		}
		refuseDoc(w, http.StatusBadRequest, CodeInvalid, "That request body is not the JSON:API document this expects: "+err.Error())
		return false
	}
	return true
}

// failDoc is fail in JSON:API's words: the same errors, the same statuses and codes.
func (s *Server) failDoc(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		refuseDoc(w, http.StatusNotFound, CodeNotFound, sentence(err, "There is no such thing."))
	case errors.Is(err, store.ErrChanged):
		refuseDoc(w, http.StatusConflict, CodeChanged, sentence(err, "That was changed since it was read."))
	case errors.Is(err, store.ErrConflict):
		refuseDoc(w, http.StatusConflict, CodeConflict, sentence(err, "That already exists."))
	case errors.Is(err, store.ErrInvalid):
		refuseDoc(w, http.StatusBadRequest, CodeInvalid, sentence(err, "That request is not valid."))
	case errors.Is(err, context.Canceled):
	default:
		s.log.Error("request failed with an error nothing here explains", "method", r.Method, "path", r.URL.Path, "error", err.Error())
		refuseDoc(w, http.StatusInternalServerError, CodeInternal, "Something went wrong here.")
	}
}
