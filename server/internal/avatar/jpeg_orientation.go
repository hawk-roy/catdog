package avatar

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
)

func jpegOrientation(data []byte) uint16 {
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		return 1
	}
	data = data[2:]
	// EXIF is stored in APP1 before the compressed scan. Lengths include the
	// two bytes of the length field, but exclude the marker itself.
	for len(data) > 0 && data[0] == 0xff {
		for len(data) > 0 && data[0] == 0xff {
			data = data[1:]
		}
		if len(data) == 0 {
			break
		}
		marker := data[0]
		data = data[1:]
		if marker == 0xda || marker == 0xd9 {
			break
		}
		if marker == 0x01 || (marker >= 0xd0 && marker <= 0xd8) {
			continue
		}
		if len(data) < 2 {
			break
		}
		size := int(binary.BigEndian.Uint16(data))
		if size < 2 || size > len(data) {
			break
		}
		if marker == 0xe1 {
			if value := exifOrientation(data[2:size]); value != 0 {
				return value
			}
		}
		data = data[size:]
	}
	return 1
}

func exifOrientation(segment []byte) uint16 {
	const header = "Exif\x00\x00"
	if len(segment) < len(header)+8 || !bytes.HasPrefix(segment, []byte(header)) {
		return 0
	}
	tiff := segment[len(header):]
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	offset := order.Uint32(tiff[4:8])
	if order.Uint16(tiff[2:4]) != 42 || offset < 8 || offset > uint32(len(tiff)-2) {
		return 0
	}
	directory := tiff[offset:]
	count := int(order.Uint16(directory[:2]))
	entries := directory[2:]
	const entrySize = 12
	if count > len(entries)/entrySize {
		return 0
	}
	for i := range count {
		entry := entries[i*entrySize : (i+1)*entrySize]
		// IFD0 orientation is a single inline TIFF SHORT value.
		if order.Uint16(entry[:2]) == 0x0112 && order.Uint16(entry[2:4]) == 3 && order.Uint32(entry[4:8]) == 1 {
			value := order.Uint16(entry[8:10])
			if value >= 1 && value <= 8 {
				return value
			}
		}
	}
	return 0
}

// An oriented view maps reads back to the decoded pixels without a full-size copy.
type orientedJPEG struct {
	image.Image
	value  uint16
	source image.Rectangle
	bounds image.Rectangle
}

func orientJPEG(source image.Image, value uint16) image.Image {
	if value <= 1 || value > 8 {
		return source
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if value >= 5 {
		width, height = height, width
	}
	return orientedJPEG{Image: source, value: value, source: bounds, bounds: image.Rect(0, 0, width, height)}
}

func (m orientedJPEG) Bounds() image.Rectangle {
	return m.bounds
}

func (m orientedJPEG) At(x, y int) color.Color {
	if !image.Pt(x, y).In(m.bounds) {
		return color.RGBA{}
	}
	right, bottom := m.source.Dx()-1, m.source.Dy()-1
	switch m.value {
	case 2:
		x = right - x
	case 3:
		x, y = right-x, bottom-y
	case 4:
		y = bottom - y
	case 5:
		x, y = y, x
	case 6:
		x, y = y, bottom-x
	case 7:
		x, y = right-y, bottom-x
	case 8:
		x, y = right-y, x
	}
	return m.Image.At(m.source.Min.X+x, m.source.Min.Y+y)
}
