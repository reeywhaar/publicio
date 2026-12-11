// Package mediatest makes media for tests: a video file of the shape a camera writes, without a
// camera or an encoder.
package mediatest

import (
	"bytes"
	"encoding/binary"
)

// atom is one box: its size, its type, and what is in it.
func atom(typ string, parts ...[]byte) []byte {
	body := bytes.Join(parts, nil)
	out := make([]byte, 8, 8+len(body))
	binary.BigEndian.PutUint32(out, uint32(8+len(body)))
	copy(out[4:], typ)
	return append(out, body...)
}

func u32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

// Movie is a video file of the shape a camera writes, with a track w by h, turned a quarter when
// sideways, as a phone records upright video, lasting duration of timescale.
func Movie(brand string, w, h int, sideways bool, timescale, duration uint32) []byte {
	matrix := []uint32{0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000}
	if sideways {
		matrix = []uint32{0, 0x10000, 0, 0xFFFF0000, 0, 0, 0, 0, 0x40000000}
	}
	var m []byte
	for _, v := range matrix {
		m = append(m, u32(v)...)
	}
	mvhd := atom("mvhd", u32(0), u32(0), u32(0), u32(timescale), u32(duration), make([]byte, 80))
	tkhd := atom("tkhd", u32(0), u32(0), u32(0), u32(1), u32(0), u32(duration), make([]byte, 16), m,
		u32(uint32(w)<<16), u32(uint32(h)<<16))
	sound := atom("trak", atom("tkhd", make([]byte, 84)), atom("mdia", atom("hdlr", u32(0), u32(0), []byte("soun"), make([]byte, 12))))
	picture := atom("trak", tkhd, atom("mdia", atom("hdlr", u32(0), u32(0), []byte("vide"), make([]byte, 12))))
	return bytes.Join([][]byte{
		atom("ftyp", []byte(brand), u32(0), []byte(brand)),
		atom("moov", mvhd, sound, picture),
		atom("mdat", make([]byte, 2048)),
	}, nil)
}
