// Package app holds what this program is, as distinct from what it was told.
//
// The line against internal/config: whether an operator can change it without rebuilding.
package app

const Name = "publicio"

// ListenAddr is fixed inside the container. Remap with `docker run -p 8080:80`.
const ListenAddr = ":80"

// WebDir is where the image puts the built bundle.
const WebDir = "/srv/web"

// Meta's addresses for the Instagram API with Unified Login: the sign-in a browser is sent to,
// the code exchange, and the Graph API everything else goes through. GraphVersion is the one
// every request names; Meta keeps a version for two years, and moving it is a change of its own.
const (
	InstagramAuthorize = "https://www.facebook.com/dialog/oauth"
	InstagramToken     = "https://graph.facebook.com/" + GraphVersion + "/oauth/access_token"
	InstagramGraph     = "https://graph.facebook.com"
	GraphVersion       = "v27.0"
)

// Scopes a token is issued with: one that reads, and one that reads and writes.
const (
	ScopeRead  = "read"
	ScopeWrite = "write"
)

// Version is stamped at link time:
//
//	-ldflags "-X publicio/internal/app.Version=$(git rev-parse --short HEAD)"
var Version = "dev"
