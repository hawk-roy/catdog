package pets

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
)

const (
	MaxAvatarBytes       = 4 << 20
	maxAvatarInputEdge   = 8192
	maxAvatarInputPixels = 16_000_000
	avatarOutputEdge     = 512
)

var (
	ErrInvalidAvatar  = errors.New("invalid avatar image")
	ErrAvatarTooLarge = errors.New("avatar image exceeds upload limit")
	ErrAvatarNotFound = errors.New("pet avatar not found")
)

type AvatarImage struct {
	ContentType string
	Data        []byte
}

func prepareAvatar(raw []byte) (AvatarImage, error) {
	if len(raw) > MaxAvatarBytes {
		return AvatarImage{}, ErrAvatarTooLarge
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png") ||
		config.Width <= 0 || config.Height <= 0 || config.Width > maxAvatarInputEdge ||
		config.Height > maxAvatarInputEdge || config.Width*config.Height > maxAvatarInputPixels {
		return AvatarImage{}, ErrInvalidAvatar
	}
	source, decodedFormat, err := image.Decode(bytes.NewReader(raw))
	if err != nil || decodedFormat != format || source.Bounds().Dx() != config.Width || source.Bounds().Dy() != config.Height {
		return AvatarImage{}, ErrInvalidAvatar
	}
	var encoded bytes.Buffer
	contentType := "image/png"
	if format == "jpeg" {
		source = orientJPEG(source, jpegOrientation(raw))
		contentType = "image/jpeg"
		err = jpeg.Encode(&encoded, resizeAvatar(source), &jpeg.Options{Quality: 86})
	} else {
		err = png.Encode(&encoded, resizeAvatar(source))
	}
	if err != nil {
		return AvatarImage{}, ErrInvalidAvatar
	}
	return AvatarImage{ContentType: contentType, Data: encoded.Bytes()}, nil
}

func resizeAvatar(source image.Image) image.Image {
	bounds := source.Bounds()
	longest := max(bounds.Dx(), bounds.Dy())
	if longest <= avatarOutputEdge {
		return source
	}
	width := max(1, (bounds.Dx()*avatarOutputEdge+longest/2)/longest)
	height := max(1, (bounds.Dy()*avatarOutputEdge+longest/2)/longest)
	result := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		top := bounds.Min.Y + y*bounds.Dy()/height
		bottom := bounds.Min.Y + (y+1)*bounds.Dy()/height
		for x := range width {
			left := bounds.Min.X + x*bounds.Dx()/width
			right := bounds.Min.X + (x+1)*bounds.Dx()/width
			result.SetRGBA(x, y, averageColor(source, image.Rect(left, top, right, bottom)))
		}
	}
	return result
}

func averageColor(source image.Image, region image.Rectangle) color.RGBA {
	var red, green, blue, alpha uint64
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			r, g, b, a := source.At(x, y).RGBA()
			red += uint64(r)
			green += uint64(g)
			blue += uint64(b)
			alpha += uint64(a)
		}
	}
	count := uint64(region.Dx() * region.Dy())
	return color.RGBA{
		R: uint8((red / count) >> 8),
		G: uint8((green / count) >> 8),
		B: uint8((blue / count) >> 8),
		A: uint8((alpha / count) >> 8),
	}
}
