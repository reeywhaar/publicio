package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"testing"
	"time"

	"publicio/internal/store"
)

func library(t *testing.T) *Library {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	lib, err := Open(dir, st)
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

// withOrientation is a JPEG of w by h, saying in EXIF that it is to be turned as o says.
func withOrientation(t *testing.T, w, h, o int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	// TIFF, big-endian: the header, then one directory holding one entry, Orientation.
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, byte(o), 0, 0, 0, 0, 0, 0}
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(app1[2:], uint16(len(seg)+2))
	raw := buf.Bytes()
	out := append([]byte{}, raw[:2]...)
	out = append(out, app1...)
	out = append(out, seg...)
	return append(out, raw[2:]...)
}

func TestAPhotoTakenSidewaysIsKeptUpright(t *testing.T) {
	lib := library(t)
	m, err := lib.Add(context.Background(), 0, bytes.NewReader(withOrientation(t, 400, 300, 6)))
	if err != nil {
		t.Fatal(err)
	}
	if m.Width != 300 || m.Height != 400 {
		t.Fatalf("kept %d by %d, want 300 by 400", m.Width, m.Height)
	}
}

func TestATransparentPNGIsKeptAsAJPEGOnWhite(t *testing.T) {
	lib := library(t)
	var buf bytes.Buffer
	png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 10, 10)))
	m, err := lib.Add(context.Background(), 0, &buf)
	if err != nil {
		t.Fatal(err)
	}
	f, err := lib.Open(m.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		t.Fatalf("not kept as a JPEG: %v", err)
	}
	if r, g, b, _ := img.At(5, 5).RGBA(); r < 0xf000 || g < 0xf000 || b < 0xf000 {
		t.Fatalf("a transparent pixel came out %v", color.RGBAModel.Convert(img.At(5, 5)))
	}
}

func TestAWidePictureIsScaledToTheWidthInstagramTakes(t *testing.T) {
	lib := library(t)
	var buf bytes.Buffer
	jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3000, 2000)), nil)
	m, err := lib.Add(context.Background(), 0, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if m.Width != WidthMax || m.Height != 960 {
		t.Fatalf("kept %d by %d", m.Width, m.Height)
	}
}

func TestSomethingThatIsNotAPictureIsRefusedInASentence(t *testing.T) {
	lib := library(t)
	_, err := lib.Add(context.Background(), 0, bytes.NewReader([]byte("%PDF-1.7")))
	if err == nil || !bytes.Contains([]byte(err.Error()), []byte("JPEG")) {
		t.Fatalf("got %v", err)
	}
	entries, _ := os.ReadDir(lib.dir)
	if len(entries) != 0 {
		t.Fatalf("left %d files behind", len(entries))
	}
}

func TestACropIsCutAboutTheMiddleAndSweptWithItsPicture(t *testing.T) {
	lib := library(t)
	var buf bytes.Buffer
	jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1000, 2000)), nil)
	m, err := lib.Add(context.Background(), 0, &buf)
	if err != nil {
		t.Fatal(err)
	}
	name, err := lib.Crop(m.ID, 1000, 1250)
	if err != nil {
		t.Fatal(err)
	}
	f, err := lib.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(f)
	f.Close()
	if err != nil || cfg.Width != 1000 || cfg.Height != 1250 {
		t.Fatalf("the crop is %d by %d, %v", cfg.Width, cfg.Height, err)
	}
	if again, err := lib.Crop(m.ID, 1000, 1250); err != nil || again != name {
		t.Fatalf("cropped again: %q, %v", again, err)
	}
	if _, err := lib.Crop(m.ID, 1200, 1250); err == nil {
		t.Fatal("a crop wider than its picture was made")
	}
	lib.store.SetClock(func() time.Time { return time.Now().Add(Keep + time.Hour) })
	if n, err := lib.Sweep(context.Background()); err != nil || n != 1 {
		t.Fatalf("swept %d, %v", n, err)
	}
	entries, _ := os.ReadDir(lib.dir)
	if len(entries) != 0 {
		t.Fatalf("left %d files behind", len(entries))
	}
}
