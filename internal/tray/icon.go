package tray

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	"image/png"
)

// ICO is a Windows .ico holding src at each size in sizes, largest first, as 32-bit bitmaps with alpha: the
// format every Windows version's LoadImage reads. Each size is src averaged down by a whole factor, so sizes
// must divide src's width; src must be square.
func ICO(src []byte, sizes ...int) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, fmt.Errorf("icon: %w", err)
	}
	b := img.Bounds()
	full := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(full, full.Bounds(), img, b.Min, draw.Src)
	if b.Dx() != b.Dy() {
		return nil, fmt.Errorf("icon: %dx%d isn't square", b.Dx(), b.Dy())
	}

	var images [][]byte
	for _, size := range sizes {
		if size <= 0 || size > 256 || b.Dx()%size != 0 {
			return nil, fmt.Errorf("icon: can't make %d px from %d px", size, b.Dx())
		}
		images = append(images, bitmap(shrink(full, b.Dx()/size)))
	}

	var out bytes.Buffer
	le := binary.LittleEndian
	_ = binary.Write(&out, le, [3]uint16{0, 1, uint16(len(sizes))}) //nolint:gosec // a few sizes, never 65536
	offset := 6 + 16*len(sizes)
	for i, size := range sizes {
		dim := byte(size) //nolint:gosec // checked 1..256 above; 256 is written as 0, as .ico wants
		out.Write([]byte{dim, dim, 0, 0})
		_ = binary.Write(&out, le, [2]uint16{1, 32})                                  // planes, bits per pixel
		_ = binary.Write(&out, le, [2]uint32{uint32(len(images[i])), uint32(offset)}) //nolint:gosec // under 1 MB
		offset += len(images[i])
	}
	for _, im := range images {
		out.Write(im)
	}
	return out.Bytes(), nil
}

// shrink averages each f×f block of src into one pixel, weighting colour by alpha so edges don't darken.
func shrink(src *image.NRGBA, f int) *image.NRGBA {
	n := src.Bounds().Dx() / f
	dst := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			var r, g, b, a int
			for dy := range f {
				for dx := range f {
					p := src.PixOffset(x*f+dx, y*f+dy)
					pa := int(src.Pix[p+3])
					r += int(src.Pix[p]) * pa
					g += int(src.Pix[p+1]) * pa
					b += int(src.Pix[p+2]) * pa
					a += pa
				}
			}
			q := dst.PixOffset(x, y)
			if a > 0 {
				// Averages of bytes, so bytes.
				dst.Pix[q], dst.Pix[q+1], dst.Pix[q+2] = byte(r/a), byte(g/a), byte(b/a) //nolint:gosec // see above
			}
			dst.Pix[q+3] = byte(a / (f * f)) //nolint:gosec // an average of bytes
		}
	}
	return dst
}

// bitmap is one .ico image: a BITMAPINFOHEADER (its height doubled, for the mask), the pixels as BGRA rows from
// the bottom up, then the 1-bit AND mask, all zero since the alpha channel does its job.
func bitmap(img *image.NRGBA) []byte {
	n := int32(img.Bounds().Dx()) //nolint:gosec // at most 256: ICO checks
	maskRow := (n + 31) / 32 * 4
	var out bytes.Buffer
	le := binary.LittleEndian
	_ = binary.Write(&out, le, struct {
		Size                  uint32
		Width, Height         int32
		Planes, BitCount      uint16
		Compression, SizeImg  uint32
		XPels, YPels          int32
		ClrUsed, ClrImportant uint32
	}{
		Size: 40, Width: n, Height: 2 * n, Planes: 1, BitCount: 32,
		SizeImg: uint32(n*n*4 + maskRow*n), //nolint:gosec // n is 1..256, so this is positive and small
	})
	for y := n - 1; y >= 0; y-- {
		for x := range n {
			p := img.PixOffset(int(x), int(y))
			out.Write([]byte{img.Pix[p+2], img.Pix[p+1], img.Pix[p], img.Pix[p+3]})
		}
	}
	out.Write(make([]byte, maskRow*n))
	return out.Bytes()
}
