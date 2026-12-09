package media

import (
	"encoding/binary"
	"image"
	"image/draw"
)

// orientation is the EXIF Orientation of a JPEG, 1 to 8, and 1 when it says none.
//
// A phone writes its pixels as the sensor read them and says in EXIF which way up they go. The
// picture is written again without EXIF, so the turn has to be made here or it is lost.
func orientation(jpg []byte) int {
	if len(jpg) < 4 || jpg[0] != 0xFF || jpg[1] != 0xD8 {
		return 1
	}
	at := 2
	for at+4 <= len(jpg) {
		if jpg[at] != 0xFF {
			return 1
		}
		marker := jpg[at+1]
		// The scan starts: the segments that carry EXIF come before it.
		if marker == 0xDA || marker == 0xD9 {
			return 1
		}
		size := int(binary.BigEndian.Uint16(jpg[at+2:]))
		if size < 2 || at+2+size > len(jpg) {
			return 1
		}
		seg := jpg[at+4 : at+2+size]
		if marker == 0xE1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			return fromTIFF(seg[6:])
		}
		at += 2 + size
	}
	return 1
}

// fromTIFF reads tag 0x0112 from the first directory of EXIF's TIFF structure.
func fromTIFF(t []byte) int {
	var order binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	ifd := int(order.Uint32(t[4:]))
	if ifd+2 > len(t) {
		return 1
	}
	count := int(order.Uint16(t[ifd:]))
	for i := range count {
		e := ifd + 2 + i*12
		if e+12 > len(t) {
			return 1
		}
		if order.Uint16(t[e:]) == 0x0112 {
			o := int(order.Uint16(t[e+8:]))
			if o < 1 || o > 8 {
				return 1
			}
			return o
		}
	}
	return 1
}

// orient turns and flips img as EXIF orientation o says, so it stands as it was taken.
func orient(img image.Image, o int) image.Image {
	if o == 1 {
		return img
	}
	b := img.Bounds()
	src := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	w, h := b.Dx(), b.Dy()
	// 5 to 8 swap the sides.
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			i, j := src.PixOffset(x, y), dst.PixOffset(dx, dy)
			copy(dst.Pix[j:j+4], src.Pix[i:i+4])
		}
	}
	return dst
}
