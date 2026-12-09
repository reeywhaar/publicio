package media

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"publicio/internal/media/mediatest"
	"publicio/internal/store"
)

func TestAVideoIsKeptAsItCameWithItsSizeAsShownAndItsLength(t *testing.T) {
	l := library(t)
	ctx := context.Background()
	// Recorded upright on a phone: stored 1920 by 1080, with a quarter turn to show it by.
	m, err := l.AddVideo(ctx, 0, bytes.NewReader(mediatest.Movie("isom", 1920, 1080, true, 600, 600*12+300)))
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != store.MediaVideo || m.Mime != "video/mp4" || m.Width != 1080 || m.Height != 1920 || m.DurationMs != 12500 {
		t.Fatalf("video: %+v", m)
	}
	mov, err := l.AddVideo(ctx, 0, bytes.NewReader(mediatest.Movie("qt  ", 1080, 1920, false, 1000, 4000)))
	if err != nil || mov.Mime != "video/quicktime" || mov.File() != mov.ID+".mov" || mov.Width != 1080 {
		t.Fatalf("a QuickTime one: %+v %v", mov, err)
	}

	// Served whole, and in a range, as Instagram and a browser playing it ask.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/media/"+m.File(), nil)
	req.Header.Set("Range", "bytes=0-99")
	l.ServeFile(rec, req, m.File())
	if rec.Code != http.StatusPartialContent || rec.Header().Get("Content-Type") != "video/mp4" || rec.Body.Len() != 100 {
		t.Fatalf("a range: %d %q %d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
	rec = httptest.NewRecorder()
	l.ServeFile(rec, httptest.NewRequest(http.MethodGet, "/media/x", nil), "../publicio.db")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("a path out of the directory: %d", rec.Code)
	}

	if _, err := l.AddVideo(ctx, 0, bytes.NewReader([]byte("not a video at all, only words"))); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("not a video: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(l.dir, "upload-*")); len(left) != 0 {
		t.Fatalf("an upload refused was left: %v", left)
	}
	if _, err := os.Stat(filepath.Join(l.dir, m.File())); err != nil {
		t.Fatal(err)
	}
}
