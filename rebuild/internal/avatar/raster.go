package avatar

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var identityFont = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(goregular.TTF) })

func canvas(size int) *image.RGBA { return image.NewRGBA(image.Rect(0, 0, size, size)) }

func draw(dst *image.RGBA, svg string) error {
	icon, err := oksvg.ReadIconStream(strings.NewReader(svg))
	if err != nil {
		return fmt.Errorf("parse svg: %w", err)
	}
	size := dst.Bounds().Dx()
	icon.SetTarget(0, 0, float64(size), float64(size))
	icon.Draw(rasterx.NewDasher(size, size, rasterx.NewScannerGV(size, size, dst, dst.Bounds())), 1)
	return nil
}

func (t tile) png(size int) ([]byte, error) {
	img := canvas(size)
	if err := draw(img, wrap(t.base())); err != nil {
		return nil, err
	}
	identity := t.drawInitials
	if len(t.avatar) > 0 {
		identity = t.drawPicture
	}
	if err := identity(img); err != nil {
		return nil, err
	}
	if err := draw(img, wrap(t.mainGlyph())); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err := png.Encode(&out, img)
	return out.Bytes(), err
}

func (t tile) drawInitials(dst *image.RGBA) error {
	if t.initials == "" {
		return nil
	}
	f, err := identityFont()
	if err != nil {
		return fmt.Errorf("parse identity font: %w", err)
	}
	size := dst.Bounds().Dx()
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 176.0 * float64(size) / 512.0, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return fmt.Errorf("identity face: %w", err)
	}
	defer face.Close()
	c, m := t.identColor(), face.Metrics()
	d := font.Drawer{Dst: dst, Src: image.NewUniform(color.RGBA{c.r, c.g, c.b, 0xFF}), Face: face}
	d.Dot = fixed.Point26_6{X: (fixed.I(size) - d.MeasureString(t.initials)) / 2, Y: fixed.I(size)/2 + (m.Ascent-m.Descent)/2}
	d.DrawString(t.initials)
	return nil
}

// drawPicture lays the uploaded picture over the middle in two tones, faintly.
func (t tile) drawPicture(dst *image.RGBA) error {
	src, err := png.Decode(bytes.NewReader(t.avatar))
	if err != nil {
		return fmt.Errorf("decode uploaded avatar: %w", err)
	}
	size, from := dst.Bounds().Dx(), src.Bounds()
	side := max(int(0.62*float64(size)), 1)
	offset := (size - side) / 2
	for y := range side {
		for x := range side {
			r, g, b, a := src.At(from.Min.X+x*from.Dx()/side, from.Min.Y+y*from.Dy()/side).RGBA()
			if a == 0 {
				continue
			}
			tone := hex(bodyDark)
			if (0.299*float64(r)+0.587*float64(g)+0.114*float64(b))/65535 >= 0.5 {
				tone = hex(glyphLite)
			}
			old := dst.RGBAAt(offset+x, offset+y)
			c := mix(rgb{old.R, old.G, old.B}, tone, 0.30)
			dst.SetRGBA(offset+x, offset+y, color.RGBA{c.r, c.g, c.b, 0xFF})
		}
	}
	return nil
}

const (
	proofSize      = 20
	proofDistance  = 25.0
	proofOverlap   = 0.6
	proofLuminance = 0.60
)

// ProofError names the pairs that look alike at 20 pixels.
type ProofError struct{ Collisions []string }

func (e *ProofError) Error() string {
	return "avatar 20px proof failed — indistinguishable pair(s): " + strings.Join(e.Collisions, "; ")
}

// prove refuses two tiles that share both their mean colour and their silhouette.
func prove(tiles []tile) error {
	means := make([]lab, len(tiles))
	shapes := make([][proofSize * proofSize]bool, len(tiles))
	for i, t := range tiles {
		whole, glyph := canvas(proofSize), canvas(proofSize)
		if err := draw(whole, wrap(t.base(), t.mainGlyph())); err != nil {
			return err
		}
		if err := draw(glyph, wrap(t.mainGlyph())); err != nil {
			return err
		}
		var sum [3]float64
		for p := range shapes[i] {
			w, g := whole.Pix[p*4:], glyph.Pix[p*4:]
			for c := range sum {
				sum[c] += float64(w[c])
			}
			shapes[i][p] = g[3] >= 128 && rgb{g[0], g[1], g[2]}.luminance() > proofLuminance
		}
		n := float64(proofSize * proofSize)
		means[i] = toLab(rgb{clamp(sum[0] / n), clamp(sum[1] / n), clamp(sum[2] / n)})
	}
	var bad []string
	for i := range tiles {
		for j := i + 1; j < len(tiles); j++ {
			both, either := 0.0, 0.0
			for p := range shapes[i] {
				a, b := shapes[i][p], shapes[j][p]
				if a && b {
					both++
				}
				if a || b {
					either++
				}
			}
			distance, overlap := means[i].distance(means[j]), both/max(either, 1)
			if distance < proofDistance && overlap > proofOverlap {
				bad = append(bad, fmt.Sprintf("%s / %s (ΔE=%.1f, IoU=%.2f)", tiles[i].app, tiles[j].app, distance, overlap))
			}
		}
	}
	if len(bad) > 0 {
		return &ProofError{bad}
	}
	return nil
}
