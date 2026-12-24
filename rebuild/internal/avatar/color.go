package avatar

import (
	"fmt"
	"math"
)

type rgb struct{ r, g, b uint8 }

func hex(s string) (c rgb) {
	if _, err := fmt.Sscanf(s, "#%02x%02x%02x", &c.r, &c.g, &c.b); err != nil {
		panic("avatar: bad hex colour " + s + ": " + err.Error())
	}
	return c
}

func (c rgb) hex() string { return fmt.Sprintf("#%02X%02X%02X", c.r, c.g, c.b) }

func (c rgb) luminance() float64 {
	return (0.299*float64(c.r) + 0.587*float64(c.g) + 0.114*float64(c.b)) / 255
}

func hsl(h, s, l float64) rgb {
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	p := [6][3]float64{{c, x, 0}, {x, c, 0}, {0, c, x}, {0, x, c}, {x, 0, c}, {c, 0, x}}[int(h/60)]
	m := l - c/2
	return rgb{clamp((p[0] + m) * 255), clamp((p[1] + m) * 255), clamp((p[2] + m) * 255)}
}

func mix(a, b rgb, t float64) rgb {
	at := func(a, b uint8) uint8 { return clamp(float64(a)*(1-t) + float64(b)*t) }
	return rgb{at(a.r, b.r), at(a.g, b.g), at(a.b, b.b)}
}

func clamp(v float64) uint8 {
	return uint8(min(max(v+0.5, 0), 255))
}

// lab is a CIE L*a*b* colour; the distance between two is how different they look.
type lab [3]float64

func toLab(c rgb) lab {
	linear := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	r, g, b := linear(c.r), linear(c.g), linear(c.b)
	f := func(t float64) float64 {
		if t > 216.0/24389.0 {
			return math.Cbrt(t)
		}
		return (24389.0/27.0*t + 16) / 116
	}
	x := f((r*0.4124564 + g*0.3575761 + b*0.1804375) / 0.95047)
	y := f(r*0.2126729 + g*0.7151522 + b*0.0721750)
	z := f((r*0.0193339 + g*0.1191920 + b*0.9503041) / 1.08883)
	return lab{116*y - 16, 500 * (x - y), 200 * (y - z)}
}

func (a lab) distance(b lab) float64 {
	sum := 0.0
	for i := range a {
		sum += (a[i] - b[i]) * (a[i] - b[i])
	}
	return math.Sqrt(sum)
}
