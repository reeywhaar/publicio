package api

import (
	_ "embed"
	"net/http"
	"strings"
)

// openapiDoc describes /api/v1, route by route, for a script or an agent to write against.
//
//go:embed openapi.json
var openapiDoc string

// openAPI is the document, with this server's own address in it, to anybody: it says what the
// API is, and nothing of what is in it.
func (s *Server) openAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write([]byte(strings.ReplaceAll(openapiDoc, "{{base}}", s.base())))
}
