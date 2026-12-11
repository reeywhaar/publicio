package media

import (
	"encoding/binary"
	"errors"
	"io"
)

// errNotVideo is a file that is not an MP4 or QuickTime video this can read.
var errNotVideo = errors.New("not an MP4 or MOV video")

// video is what Instagram needs to know of a video before it is sent: whether it is QuickTime
// rather than MP4, its picture's size as shown, and its length.
type video struct {
	mov        bool
	width      int
	height     int
	durationMs int64
}

// box is one box of an ISO media file: its type, and where its contents are.
type box struct {
	typ        string
	start, end int64
}

// readBox reads the box header at, within a parent that ends at limit.
func readBox(f io.ReadSeeker, at, limit int64) (box, error) {
	if _, err := f.Seek(at, io.SeekStart); err != nil {
		return box{}, err
	}
	var h [8]byte
	if _, err := io.ReadFull(f, h[:]); err != nil {
		return box{}, errNotVideo
	}
	size, head := int64(binary.BigEndian.Uint32(h[:4])), int64(8)
	switch size {
	case 1:
		var l [8]byte
		if _, err := io.ReadFull(f, l[:]); err != nil {
			return box{}, errNotVideo
		}
		size, head = int64(binary.BigEndian.Uint64(l[:])), 16
	case 0:
		size = limit - at
	}
	if size < head || at+size > limit {
		return box{}, errNotVideo
	}
	return box{typ: string(h[4:8]), start: at + head, end: at + size}, nil
}

// each visits the boxes inside from..to, in order.
func each(f io.ReadSeeker, from, to int64, visit func(box) error) error {
	for at := from; at+8 <= to; {
		b, err := readBox(f, at, to)
		if err != nil {
			return err
		}
		if err := visit(b); err != nil {
			return err
		}
		at = b.end
	}
	return nil
}

// contents reads a small box's contents whole: the headers this reads are a few dozen bytes.
func contents(f io.ReadSeeker, b box) ([]byte, error) {
	n := min(b.end-b.start, 4096)
	if _, err := f.Seek(b.start, io.SeekStart); err != nil {
		return nil, err
	}
	out := make([]byte, n)
	_, err := io.ReadFull(f, out)
	return out, err
}

// probe reads a video's file: an ftyp box saying it is MP4 or QuickTime, and in moov its length
// from mvhd and its picture's size from the video track's tkhd, turned as the track's matrix
// says it was held, as a phone records upright video sideways with a turn to show it by.
func probe(f io.ReadSeeker, size int64) (video, error) {
	var (
		v        video
		typed    bool
		found    bool
		movieLen int64
		scale    int64
	)
	err := each(f, 0, size, func(b box) error {
		switch b.typ {
		case "ftyp":
			raw, err := contents(f, b)
			if err != nil || len(raw) < 4 {
				return errNotVideo
			}
			typed, v.mov = true, string(raw[:4]) == "qt  "
		case "moov":
			return each(f, b.start, b.end, func(c box) error {
				switch c.typ {
				case "mvhd":
					raw, err := contents(f, c)
					if err != nil || len(raw) < 32 {
						return errNotVideo
					}
					if raw[0] == 1 {
						scale = int64(binary.BigEndian.Uint32(raw[20:24]))
						movieLen = int64(binary.BigEndian.Uint64(raw[24:32]))
					} else {
						scale = int64(binary.BigEndian.Uint32(raw[12:16]))
						movieLen = int64(binary.BigEndian.Uint32(raw[16:20]))
					}
				case "trak":
					if found {
						return nil
					}
					w, h, isVideo, err := track(f, c)
					if err != nil {
						return err
					}
					if isVideo && w > 0 && h > 0 {
						v.width, v.height, found = w, h, true
					}
				}
				return nil
			})
		}
		return nil
	})
	if err != nil {
		return video{}, err
	}
	if !typed || !found {
		return video{}, errNotVideo
	}
	if scale > 0 {
		v.durationMs = movieLen * 1000 / scale
	}
	return v, nil
}

// track reads one trak: its size as shown, from tkhd, and whether it is video, from mdia's hdlr.
func track(f io.ReadSeeker, t box) (int, int, bool, error) {
	var (
		w, h    int
		isVideo bool
	)
	err := each(f, t.start, t.end, func(b box) error {
		switch b.typ {
		case "tkhd":
			raw, err := contents(f, b)
			if err != nil {
				return errNotVideo
			}
			// After the version and flags, the times, the id and the duration, which version 1
			// has wider: the matrix, then the width and the height in 16.16 fixed point.
			at := 40
			if len(raw) > 0 && raw[0] == 1 {
				at = 52
			}
			if len(raw) < at+44 {
				return errNotVideo
			}
			m := func(i int) int32 { return int32(binary.BigEndian.Uint32(raw[at+4*i:])) }
			w = int(binary.BigEndian.Uint32(raw[at+36:]) >> 16)
			h = int(binary.BigEndian.Uint32(raw[at+40:]) >> 16)
			// A quarter turn either way leaves a and d nothing: what is shown is the other way up.
			if m(0) == 0 && m(4) == 0 {
				w, h = h, w
			}
		case "mdia":
			return each(f, b.start, b.end, func(c box) error {
				if c.typ != "hdlr" {
					return nil
				}
				raw, err := contents(f, c)
				if err == nil && len(raw) >= 12 && string(raw[8:12]) == "vide" {
					isVideo = true
				}
				return nil
			})
		}
		return nil
	})
	return w, h, isVideo, err
}
