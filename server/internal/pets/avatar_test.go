package pets

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"strconv"
	"testing"
)

func TestPrepareAvatarAppliesJPEGOrientation(t *testing.T) {
	const tile = 40
	colors := []color.RGBA{
		{R: 255, A: 255},
		{G: 255, A: 255},
		{B: 255, A: 255},
		{R: 255, G: 255, A: 255},
		{R: 255, B: 255, A: 255},
		{R: 255, G: 255, B: 255, A: 255},
	}
	source := image.NewRGBA(image.Rect(0, 0, tile*3, tile*2))
	for i, shade := range colors {
		x, y := (i%3)*tile, (i/3)*tile
		draw.Draw(source, image.Rect(x, y, x+tile, y+tile), image.NewUniform(shade), image.Point{}, draw.Src)
	}
	var original bytes.Buffer
	if err := jpeg.Encode(&original, source, nil); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		value     uint16
		order     binary.ByteOrder
		offset    uint32
		columns   int
		locations string
	}{
		{"identity", 1, binary.LittleEndian, 8, 3, "ABCDEF"},
		{"mirrored horizontally", 2, binary.BigEndian, 8, 3, "CBAFED"},
		{"rotated 180", 3, binary.LittleEndian, 8, 3, "FEDCBA"},
		{"mirrored vertically", 4, binary.BigEndian, 8, 3, "DEFABC"},
		{"transposed", 5, binary.LittleEndian, 8, 2, "ADBECF"},
		{"rotated clockwise", 6, binary.BigEndian, 8, 2, "DAEBFC"},
		{"transverse", 7, binary.LittleEndian, 8, 2, "FCEBDA"},
		{"rotated counterclockwise", 8, binary.LittleEndian, 8, 2, "CFBEAD"},
		{"invalid IFD offset", 6, binary.BigEndian, 0xffffffff, 3, "ABCDEF"},
	}
	for _, test := range tests {
		t.Run(strconv.Itoa(int(test.value))+" "+test.name, func(t *testing.T) {
			raw := jpegWithOrientation(original.Bytes(), test.order, test.offset, test.value)
			avatar, err := prepareAvatar(raw)
			if err != nil || avatar.ContentType != "image/jpeg" || bytes.Contains(avatar.Data, []byte("Exif\x00\x00")) {
				t.Fatalf("expected normalized JPEG without EXIF: %v", err)
			}
			result, err := jpeg.Decode(bytes.NewReader(avatar.Data))
			if err != nil {
				t.Fatal(err)
			}
			if want := image.Rect(0, 0, tile*test.columns, tile*len(colors)/test.columns); result.Bounds() != want {
				t.Fatalf("got %v, want %v", result.Bounds(), want)
			}
			for i, tileID := range []byte(test.locations) {
				x, y := (i%test.columns)*tile+tile/2, (i/test.columns)*tile+tile/2
				pixel := color.RGBAModel.Convert(result.At(x, y)).(color.RGBA)
				want := colors[tileID-'A']
				if (pixel.R > 127) != (want.R > 127) || (pixel.G > 127) != (want.G > 127) || (pixel.B > 127) != (want.B > 127) {
					t.Fatalf("pixel at %d,%d got %v, want close to %v", x, y, pixel, want)
				}
			}
		})
	}
}

func jpegWithOrientation(jpegData []byte, order binary.ByteOrder, offset uint32, value uint16) []byte {
	payload := make([]byte, 6+8+2+12+4)
	copy(payload, "Exif\x00\x00II")
	if order == binary.BigEndian {
		copy(payload[6:], "MM")
	}
	tiff := payload[6:]
	order.PutUint16(tiff[2:4], 42)
	order.PutUint32(tiff[4:8], offset)
	order.PutUint16(tiff[8:10], 1) // Entry count.
	entry := tiff[10:22]
	order.PutUint16(entry[:2], 0x112) // Orientation.
	order.PutUint16(entry[2:4], 3)    // SHORT.
	order.PutUint32(entry[4:8], 1)    // One value.
	order.PutUint16(entry[8:10], value)
	result := binary.BigEndian.AppendUint16([]byte{0xff, 0xd8, 0xff, 0xe1}, uint16(len(payload)+2))
	result = append(result, payload...)
	return append(result, jpegData[2:]...)
}
