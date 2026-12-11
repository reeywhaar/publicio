package standin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Proxio is a proxio server as far as publicio uses one: /proxy, with a token, nonced or not, and
// the address to fetch, whose answer it hands back. See https://github.com/reeywhaar/proxio.
type Proxio struct {
	*httptest.Server
	key string
	// Relayed is how many requests it passed on.
	Relayed atomic.Int64
	// Down makes it fail every request as proxio does when it cannot reach a target.
	Down atomic.Bool
}

// NewProxio starts one that takes token.
func NewProxio(token string) *Proxio {
	sum := sha256.Sum256([]byte(token))
	p := &Proxio{key: hex.EncodeToString(sum[:])}
	p.Server = httptest.NewServer(http.HandlerFunc(p.serve))
	return p
}

func proxioError(w http.ResponseWriter, status int, kind, msg string) {
	w.Header().Set("X-Proxio-Error", kind)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// takes checks a token as proxio does: the raw one, or pxc_<ts>.<id>.<sha256(ts.id.key)> within
// five minutes.
func (p *Proxio) takes(token string) bool {
	if strings.HasPrefix(token, "px_") {
		sum := sha256.Sum256([]byte(token))
		return hex.EncodeToString(sum[:]) == p.key
	}
	parts := strings.Split(strings.TrimPrefix(token, "pxc_"), ".")
	if !strings.HasPrefix(token, "pxc_") || len(parts) != 3 || parts[1] != p.key[:8] {
		return false
	}
	ts, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Since(time.Unix(ts, 0)).Abs() > 5*time.Minute {
		return false
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1] + "." + p.key))
	return hex.EncodeToString(sum[:]) == parts[2]
}

func (p *Proxio) serve(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch {
	case r.URL.Path != "/proxy":
		http.NotFound(w, r)
		return
	case !p.takes(q.Get("token")):
		proxioError(w, http.StatusUnauthorized, "auth", "token missing or unknown")
		return
	case q.Get("url") == "":
		proxioError(w, http.StatusBadRequest, "request", "url is required")
		return
	case p.Down.Load():
		proxioError(w, http.StatusBadGateway, "upstream", "dial tcp: connection refused")
		return
	}
	out, err := http.NewRequestWithContext(r.Context(), r.Method, q.Get("url"), r.Body)
	if err != nil {
		proxioError(w, http.StatusBadRequest, "request", err.Error())
		return
	}
	out.Header = r.Header.Clone()
	resp, err := http.DefaultClient.Do(out)
	if err != nil {
		proxioError(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}
	defer resp.Body.Close()
	p.Relayed.Add(1)
	for k, v := range resp.Header {
		w.Header()[k] = v
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}
