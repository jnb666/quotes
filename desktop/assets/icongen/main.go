// Command icongen renders the Quotes app icon: a rising price chart on a
// dark rounded square, as a 1024x1024 PNG. Regenerate it from desktop/ with
//
//	go run ./assets/icongen assets/appicon.png
package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"

	"golang.org/x/image/vector"
)

const size = 1024

type pt struct{ x, y float64 }

// polygon adds a closed polygon to r, always counter-clockwise (in image
// coordinates) so overlapping shapes accumulate instead of cancelling.
func polygon(r *vector.Rasterizer, p []pt) {
	area := 0.0
	for i := range p {
		j := (i + 1) % len(p)
		area += p[i].x*p[j].y - p[j].x*p[i].y
	}
	if area < 0 {
		for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
			p[i], p[j] = p[j], p[i]
		}
	}
	r.MoveTo(float32(p[0].x), float32(p[0].y))
	for _, q := range p[1:] {
		r.LineTo(float32(q.x), float32(q.y))
	}
	r.ClosePath()
}

func circle(c pt, radius float64) []pt {
	const n = 64
	p := make([]pt, n)
	for i := range p {
		a := 2 * math.Pi * float64(i) / n
		p[i] = pt{c.x + radius*math.Cos(a), c.y + radius*math.Sin(a)}
	}
	return p
}

func roundRect(x0, y0, x1, y1, rad float64) []pt {
	var p []pt
	corners := []struct {
		c     pt
		start float64
	}{
		{pt{x1 - rad, y0 + rad}, -math.Pi / 2},
		{pt{x1 - rad, y1 - rad}, 0},
		{pt{x0 + rad, y1 - rad}, math.Pi / 2},
		{pt{x0 + rad, y0 + rad}, math.Pi},
	}
	for _, k := range corners {
		for i := 0; i <= 16; i++ {
			a := k.start + math.Pi/2*float64(i)/16
			p = append(p, pt{k.c.x + rad*math.Cos(a), k.c.y + rad*math.Sin(a)})
		}
	}
	return p
}

// stroke adds a polyline of width w with round joins and caps.
func stroke(r *vector.Rasterizer, line []pt, w float64) {
	h := w / 2
	for i := 0; i+1 < len(line); i++ {
		a, b := line[i], line[i+1]
		dx, dy := b.x-a.x, b.y-a.y
		l := math.Hypot(dx, dy)
		nx, ny := -dy/l*h, dx/l*h
		polygon(r, []pt{{a.x + nx, a.y + ny}, {b.x + nx, b.y + ny}, {b.x - nx, b.y - ny}, {a.x - nx, a.y - ny}})
	}
	for _, p := range line {
		polygon(r, circle(p, h))
	}
}

// vgradient is a vertical linear gradient between two colours.
type vgradient struct {
	y0, y1 float64
	c0, c1 color.NRGBA
}

func (g vgradient) ColorModel() color.Model { return color.NRGBAModel }
func (g vgradient) Bounds() image.Rectangle { return image.Rect(-1e9, -1e9, 1e9, 1e9) }
func (g vgradient) At(x, y int) color.Color {
	t := math.Max(0, math.Min(1, (float64(y)-g.y0)/(g.y1-g.y0)))
	mix := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
	return color.NRGBA{mix(g.c0.R, g.c1.R), mix(g.c0.G, g.c1.G), mix(g.c0.B, g.c1.B), mix(g.c0.A, g.c1.A)}
}

func fill(dst draw.Image, src image.Image, shape func(r *vector.Rasterizer)) {
	r := vector.NewRasterizer(size, size)
	shape(r)
	mask := image.NewAlpha(image.Rect(0, 0, size, size))
	r.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	draw.DrawMask(dst, dst.Bounds(), src, image.Point{}, mask, image.Point{}, draw.Over)
}

func main() {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	// macOS-style tile: 824px rounded square centred in the 1024px canvas.
	const x0, y0, x1, y1 = 100.0, 100.0, 924.0, 924.0
	fill(img, vgradient{y0, y1, color.NRGBA{0x24, 0x3b, 0x5e, 0xff}, color.NRGBA{0x0e, 0x18, 0x29, 0xff}}, func(r *vector.Rasterizer) {
		polygon(r, roundRect(x0, y0, x1, y1, 185))
	})

	// Faint horizontal grid lines.
	grid := image.NewUniform(color.NRGBA{0xff, 0xff, 0xff, 0x22})
	fill(img, grid, func(r *vector.Rasterizer) {
		for _, y := range []float64{330, 480, 630, 780} {
			polygon(r, []pt{{190, y - 3}, {834, y - 3}, {834, y + 3}, {190, y + 3}})
		}
	})

	line := []pt{{205, 720}, {300, 650}, {385, 690}, {480, 560}, {570, 610}, {660, 470}, {745, 505}, {820, 330}}
	green := color.NRGBA{0x3f, 0xd6, 0x8f, 0xff}

	// Shaded area under the line, fading out towards the bottom.
	const base = 830.0
	area := append([]pt{{line[0].x, base}}, line...)
	area = append(area, pt{line[len(line)-1].x, base})
	fill(img, vgradient{330, base, color.NRGBA{green.R, green.G, green.B, 0x80}, color.NRGBA{green.R, green.G, green.B, 0x00}}, func(r *vector.Rasterizer) {
		polygon(r, area)
	})

	fill(img, image.NewUniform(green), func(r *vector.Rasterizer) { stroke(r, line, 40) })

	// Marker on the latest price.
	last := line[len(line)-1]
	fill(img, image.NewUniform(green), func(r *vector.Rasterizer) { polygon(r, circle(last, 44)) })
	fill(img, image.NewUniform(color.NRGBA{0xff, 0xff, 0xff, 0xff}), func(r *vector.Rasterizer) { polygon(r, circle(last, 20)) })

	f, err := os.Create(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}
