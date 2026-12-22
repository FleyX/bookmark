package siteicons

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"strings"

	"golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var decoders = make(chan struct{}, workers)

// Inline accepts a client-supplied icon without letting a bookmark owner
// populate the shared network cache for an arbitrary domain.
func Inline(value string) string {
	if value == "" || len(value) > base64.StdEncoding.EncodedLen(maxIcon)+128 {
		return ""
	}
	mime := ""
	if prefix, payload, ok := strings.Cut(value, ","); ok {
		prefix = strings.ToLower(prefix)
		if !strings.HasPrefix(prefix, "data:image/") || !strings.HasSuffix(prefix, ";base64") {
			return ""
		}
		mime = strings.TrimSuffix(strings.TrimPrefix(prefix, "data:image/"), ";base64")
		value = payload
	}
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(data) > maxIcon {
		return ""
	}
	if icon := normalizedImage(data, mime, true); len(icon) > 0 {
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(icon)
	}
	return ""
}

// Never publish downloaded bytes directly. Bound decoded dimensions before
// allocating pixels, fully decode, and publish a small, single-frame PNG.
func normalize(data []byte) []byte {
	return normalizedImage(data, "", false)
}

func normalizedImage(data []byte, mime string, inline bool) []byte {
	decoders <- struct{}{}
	defer func() { <-decoders }()
	var img image.Image
	if bytes.HasPrefix(data, []byte{0, 0, 1, 0}) {
		if mime != "" && mime != "x-icon" && mime != "vnd.microsoft.icon" && mime != "ico" {
			return nil
		}
		img = ico(data)
	} else {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || (mime != "" && mime != format) {
			return nil
		}
		if format != "png" && format != "jpeg" && format != "webp" && !(inline && format == "gif") {
			return nil
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 1024 || cfg.Height > 1024 {
			return nil
		}
		img, _, err = image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil
		}
	}
	if img == nil {
		return nil
	}
	icon := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	draw.ApproxBiLinear.Scale(icon, icon.Bounds(), img, img.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if png.Encode(&out, icon) != nil {
		return nil
	}
	return out.Bytes()
}

func ico(data []byte) image.Image {
	if len(data) < 6 {
		return nil
	}
	le := binary.LittleEndian
	count := int(le.Uint16(data[4:]))
	if count > 64 || len(data) < 6+16*count {
		return nil
	}
	for i := 0; i < count; i++ {
		entry := data[6+16*i:]
		size, off := int64(le.Uint32(entry[8:])), int64(le.Uint32(entry[12:]))
		if off < int64(6+16*count) || size < 8 || off+size > int64(len(data)) {
			continue
		}
		raw := data[off : off+size]
		w, h := int(entry[0]), int(entry[1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		if cfg, err := png.DecodeConfig(bytes.NewReader(raw)); err == nil && cfg.Width == w && cfg.Height == h {
			if img, err := png.Decode(bytes.NewReader(raw)); err == nil {
				return img
			}
		} else if img := dib(raw, w, h); img != nil {
			return img
		}
	}
	return nil
}

// ICO BITMAPINFOHEADER stores twice the height (color rows + 1-bit mask).
// Reconstruct the BMP header for x/image and restore ICO transparency.
func dib(raw []byte, w, h int) image.Image {
	le := binary.LittleEndian
	if len(raw) < 40 || le.Uint32(raw) != 40 || le.Uint32(raw[4:]) != uint32(w) || le.Uint32(raw[8:]) != uint32(2*h) || le.Uint16(raw[12:]) != 1 || le.Uint32(raw[16:]) != 0 {
		return nil
	}
	bits := int(le.Uint16(raw[14:]))
	start := 40
	switch bits {
	case 1, 2, 4, 8:
		start += 4 << bits
	case 24, 32:
	default:
		return nil
	}
	stride, maskStride := (w*bits+31)/32*4, (w+31)/32*4
	end := start + h*stride
	if len(raw) < end || (bits != 32 && len(raw) < end+h*maskStride) {
		return nil
	}
	file := make([]byte, 14+end)
	copy(file, "BM")
	le.PutUint32(file[2:], uint32(len(file)))
	le.PutUint32(file[10:], uint32(start+14))
	copy(file[14:], raw[:end])
	le.PutUint32(file[22:], uint32(h))
	img, err := bmp.Decode(bytes.NewReader(file))
	if err != nil {
		return nil
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, image.Point{}, draw.Src)
	alpha := false
	if bits == 32 {
		for i := start + 3; i < end; i += 4 {
			if raw[i] != 0 {
				alpha = true
				break
			}
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := &out.Pix[out.PixOffset(x, h-y-1)+3]
			if alpha {
				*a = raw[start+y*stride+4*x+3]
			} else if len(raw) >= end+h*maskStride && raw[end+y*maskStride+x/8]&(128>>(x%8)) != 0 {
				*a = 0
			}
		}
	}
	return out
}
