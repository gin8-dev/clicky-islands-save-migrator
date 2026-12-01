// Command mkicon draws the application icon (an island in the sea with a transfer arrow) from one
// geometry definition, both as an anti-aliased .ico with all Windows sizes and as an SVG for the
// documentation. Original artwork; no game assets. Maintainer tool:
//
//	go run ./internal/tools/mkicon -o assets/icon
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/winres"
)

// Geometry is defined on a 256×256 canvas.
const canvas = 256.0

type shape interface {
	inside(x, y float64) bool
	svg() string
}

type circle struct{ cx, cy, r float64 }

func (c circle) inside(x, y float64) bool { return math.Hypot(x-c.cx, y-c.cy) <= c.r }
func (c circle) svg() string              { return fmt.Sprintf(`<circle cx="%g" cy="%g" r="%g"`, c.cx, c.cy, c.r) }

// ellipse, optionally rotated (degrees) and cut off below maxY (for a hill sitting on sand).
type ellipse struct{ cx, cy, rx, ry, rot, maxY float64 }

func (e ellipse) inside(x, y float64) bool {
	if e.maxY != 0 && y > e.maxY {
		return false
	}
	a := -e.rot * math.Pi / 180
	dx, dy := x-e.cx, y-e.cy
	u, v := dx*math.Cos(a)-dy*math.Sin(a), dx*math.Sin(a)+dy*math.Cos(a)
	return (u*u)/(e.rx*e.rx)+(v*v)/(e.ry*e.ry) <= 1
}

func (e ellipse) svg() string {
	s := fmt.Sprintf(`<ellipse cx="%g" cy="%g" rx="%g" ry="%g"`, e.cx, e.cy, e.rx, e.ry)
	if e.rot != 0 {
		s += fmt.Sprintf(` transform="rotate(%g %g %g)"`, e.rot, e.cx, e.cy)
	}
	if e.maxY != 0 {
		s += fmt.Sprintf(` clip-path="url(#above%g)"`, e.maxY)
	}
	return s
}

type polygon []([2]float64)

func (p polygon) inside(x, y float64) bool {
	in := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		xi, yi, xj, yj := p[i][0], p[i][1], p[j][0], p[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}

func (p polygon) svg() string {
	var pts []string
	for _, q := range p {
		pts = append(pts, fmt.Sprintf("%.1f,%.1f", q[0], q[1]))
	}
	return fmt.Sprintf(`<polygon points="%s"`, strings.Join(pts, " "))
}

type layer struct {
	s    shape
	fill color.NRGBA
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 255}
}

// polar returns the canvas point at radius r and angle deg (counter-clockwise, y up) around the centre.
func polar(r, deg float64) [2]float64 {
	a := deg * math.Pi / 180
	return [2]float64{128 + r*math.Cos(a), 128 - r*math.Sin(a)}
}

// arrow is a thick arc over the island, sweeping clockwise from the upper left to the right, with
// a head pointing onwards: "from the demo to the full game".
func arrow() polygon {
	const inner, outer, from, to = 74, 96, 158, 40
	var p polygon
	for d := from; d >= to; d -= 4 {
		p = append(p, polar(outer, float64(d)))
	}
	p = append(p, polar(outer+12, to), polar((inner+outer)/2, to-30), polar(inner-12, to))
	for d := to; d <= from; d += 4 {
		p = append(p, polar(inner, float64(d)))
	}
	return p
}

func layers() []layer {
	return []layer{
		{circle{128, 128, 122}, rgb(0x15609C)},                                   // sea rim
		{circle{128, 128, 112}, rgb(0x2E9AD8)},                                   // sea
		{ellipse{128, 186, 82, 30, 0, 0}, rgb(0xF4D27C)},                         // sand
		{ellipse{120, 182, 58, 34, 0, 182}, rgb(0x46A84A)},                       // hill
		{polygon{{142, 176}, {152, 176}, {156, 112}, {149, 110}}, rgb(0x8A5A3C)}, // palm trunk
		{ellipse{134, 106, 26, 9, -25, 0}, rgb(0x2E7D32)},                        // palm leaves
		{ellipse{172, 106, 26, 9, 25, 0}, rgb(0x2E7D32)},
		{ellipse{153, 98, 9, 22, 0, 0}, rgb(0x388E3C)},
		{arrow(), rgb(0xFFFFFF)},
	}
}

// render rasterises the layers at size×size with 8×8 supersampling.
func render(size int) *image.NRGBA {
	const ss = 8
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ls := layers()
	scale := canvas / float64(size)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss) * scale
					y := (float64(py) + (float64(sy)+0.5)/ss) * scale
					for i := len(ls) - 1; i >= 0; i-- {
						if ls[i].s.inside(x, y) {
							c := ls[i].fill
							r, g, b, a = r+float64(c.R), g+float64(c.G), b+float64(c.B), a+1
							break
						}
					}
				}
			}
			if a > 0 {
				img.SetNRGBA(px, py, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(255 * a / (ss * ss))})
			}
		}
	}
	return img
}

func svg() string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="256" height="256">` + "\n")
	b.WriteString(`<defs><clipPath id="above182"><rect x="0" y="0" width="256" height="182"/></clipPath></defs>` + "\n")
	for _, l := range layers() {
		fmt.Fprintf(&b, `  %s fill="#%02X%02X%02X"/>`+"\n", l.s.svg(), l.fill.R, l.fill.G, l.fill.B)
	}
	b.WriteString("</svg>\n")
	return b.String()
}

func main() {
	out := flag.String("o", "", "output directory")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "mkicon:", err)
		os.Exit(1)
	}
}

func run(dir string) error {
	if dir == "" {
		return fmt.Errorf("-o is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var imgs []image.Image
	for _, s := range []int{16, 20, 24, 32, 40, 48, 64, 128, 256} {
		imgs = append(imgs, render(s))
	}
	ico, err := winres.EncodeICO(imgs)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "app.ico"), ico, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "app.svg"), []byte(svg()), 0o644); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(dir, "icon-256.png"))
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, imgs[len(imgs)-1])
}
