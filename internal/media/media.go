// Package media is the pictures posts carry: taken in whatever a camera or a screenshot made,
// kept as the JPEG every platform takes, and served from an address a platform can fetch.
//
// It writes the files; internal/store keeps what is known of them.
package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	// Each format a picture may come in registers itself with image.Decode.
	_ "image/gif"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"publicio/internal/store"
)

// UploadMax is the most an upload may be: a phone's full-size photo with room to spare.
const UploadMax = 40 << 20

// pixelsMax refuses a picture whose size alone would take the process's memory to decode.
const pixelsMax = 80_000_000

// WidthMax is as wide as a picture is kept: Instagram scales anything wider down to it.
const WidthMax = 1440

// quality is the JPEG quality a picture is written at.
const quality = 90

// Library is the pictures, in a directory of their own under the data directory.
type Library struct {
	dir   string
	store *store.Store
}

// Open makes the directory if it is not there: the data directory is the mount, and this is
// inside it.
func Open(dataDir string, st *store.Store) (*Library, error) {
	dir := filepath.Join(dataDir, "media")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("make the pictures' directory: %w", err)
	}
	return &Library{dir: dir, store: st}, nil
}

// ids are 32 random bytes in base64url: the address of a picture is public, so it cannot be
// guessed.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// namePattern is a file's name: a picture's id, or a crop of it, its id and its size.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}(-[0-9]+x[0-9]+)?$`)

// ValidID is whether id is shaped like a picture's.
func ValidID(id string) bool { return idPattern.MatchString(id) }

func (l *Library) path(id string) string { return filepath.Join(l.dir, id+".jpg") }

// Add takes a picture, turned as the camera that took it said, no wider than WidthMax, and
// written as a JPEG without whatever else the file carried: where it was taken, and the camera.
func (l *Library) Add(ctx context.Context, userID int64, body io.Reader) (store.Media, error) {
	raw, err := io.ReadAll(io.LimitReader(body, UploadMax+1))
	if err != nil {
		return store.Media{}, fmt.Errorf("read the picture: %w", err)
	}
	if len(raw) > UploadMax {
		return store.Media{}, store.Invalid("A picture is at most %d MB.", UploadMax>>20)
	}
	img, err := decode(raw)
	if err != nil {
		return store.Media{}, err
	}
	out, err := encode(img)
	if err != nil {
		return store.Media{}, err
	}

	id := newID()
	if err := write(l.path(id), out); err != nil {
		return store.Media{}, err
	}
	b := img.Bounds()
	m, err := l.store.AddMedia(ctx, store.Media{
		ID: id, UserID: userID, Width: b.Dx(), Height: b.Dy(), Bytes: int64(len(out)),
	})
	if err != nil {
		os.Remove(l.path(id))
		return store.Media{}, err
	}
	return m, nil
}

// decode reads a picture, turned upright and scaled down to WidthMax.
func decode(raw []byte) (image.Image, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, store.Invalid("That is not a picture this reads: JPEG, PNG, WebP and GIF are.")
	}
	if cfg.Width*cfg.Height > pixelsMax {
		return nil, store.Invalid("That picture is %d by %d, and at most %d million pixels are taken.", cfg.Width, cfg.Height, pixelsMax/1_000_000)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, store.Invalid("That %s could not be read: %v.", format, err)
	}
	if format == "jpeg" {
		img = orient(img, orientation(raw))
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > WidthMax {
		h = max(1, h*WidthMax/w)
		w = WidthMax
	}
	// Drawn onto white whatever its size: a transparent PNG would otherwise come out black.
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	return dst, nil
}

func encode(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("write the picture as a JPEG: %w", err)
	}
	return buf.Bytes(), nil
}

func newID() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// write puts a file in place whole: beside it, and then over it.
func write(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return fmt.Errorf("write a picture: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("write a picture: %w", err)
	}
	return nil
}

// Open is a picture's file, or a crop's, by its name.
func (l *Library) Open(name string) (*os.File, error) {
	if !namePattern.MatchString(name) {
		return nil, os.ErrNotExist
	}
	return os.Open(l.path(name))
}

// Crop is a picture cut to width by height about its middle, for a platform that takes only some
// shapes: made once, kept beside the picture, which stays as it was uploaded. It says the crop's
// name, which is served as a picture's id is.
func (l *Library) Crop(id string, width, height int) (string, error) {
	if !ValidID(id) {
		return "", os.ErrNotExist
	}
	name := fmt.Sprintf("%s-%dx%d", id, width, height)
	if _, err := os.Stat(l.path(name)); err == nil {
		return name, nil
	}
	f, err := os.Open(l.path(id))
	if err != nil {
		return "", fmt.Errorf("crop a picture: %w", err)
	}
	img, err := jpeg.Decode(f)
	f.Close()
	if err != nil {
		return "", fmt.Errorf("crop a picture: %w", err)
	}
	b := img.Bounds()
	if width < 1 || height < 1 || width > b.Dx() || height > b.Dy() {
		return "", fmt.Errorf("crop a picture: %d by %d is not inside %d by %d", width, height, b.Dx(), b.Dy())
	}
	at := image.Pt(b.Min.X+(b.Dx()-width)/2, b.Min.Y+(b.Dy()-height)/2)
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(dst, dst.Bounds(), img, at, draw.Src)
	out, err := encode(dst)
	if err != nil {
		return "", err
	}
	return name, write(l.path(name), out)
}

// Serve answers with a picture, or a crop, cached for good: a name is never given to another.
func (l *Library) Serve(w http.ResponseWriter, r *http.Request, name string) {
	f, err := l.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Robots-Tag", "noindex")
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// Keep is how long a picture no post has is kept: long enough to be put in the post it was
// uploaded for.
const Keep = 24 * time.Hour

// Sweep deletes the pictures no post has, uploaded more than Keep ago, and says how many.
func (l *Library) Sweep(ctx context.Context) (int, error) {
	ids, err := l.store.UnusedMedia(ctx, l.store.Now().Add(-Keep))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		if err := l.store.DeleteMedia(ctx, id); err != nil {
			return n, err
		}
		crops, _ := filepath.Glob(filepath.Join(l.dir, id+"-*.jpg"))
		for _, path := range append(crops, l.path(id)) {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return n, fmt.Errorf("delete a picture: %w", err)
			}
		}
		n++
	}
	return n, nil
}
