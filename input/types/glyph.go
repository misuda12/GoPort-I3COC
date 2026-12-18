package types

import (
	"image"
	"image/color"
	"math"
)

// ---------- ikony tlačítek ovladače (pixelové obrázky 16 × 16) ----------
//
// Číslo ikony = posun sady (GlyphSet: PlayStation 0, Xbox 32, Nintendo 64, Steam Deck 96) + tlačítko
// (pořadí ebiten.StandardGamepadButton, 17 = touchpad). ui je kreslí v textu jako znaky U+E000 + číslo.
// Společné tvary (ramenní tlačítka, páčky, D-pad, touchpad) kreslí Canvas.common, každý druh dodá popisky
// a čelní tlačítka ve svém souboru (DrawGlyph).

const (
	GlyphPixels = 16
	glyphSetLen = 32

	glyphSetPlayStation = 0 * glyphSetLen
	glyphSetXbox        = 1 * glyphSetLen
	glyphSetNintendo    = 2 * glyphSetLen
	glyphSetSteamDeck   = 3 * glyphSetLen

	glyphExtra = 18 // ikona dalších tlačítek v každé sadě (ButtonExtra …)
)

// GlyphIndex – číslo ikony tlačítka b v sadě (další tlačítka mají jednu společnou ikonu).
func GlyphIndex(b Button) int {
	if _, ok := Extra(b); ok {
		return glyphExtra
	}
	return int(b)
}

// glyphDevices – druhy se sadou ikon (index × 32 = GlyphSet).
var glyphDevices = []Device{PlayStation{}, Xbox{}, Nintendo{}, SteamDeck{}}

// GlyphCount – počet ikon všech sad (len(glyphDevices) × 32).
const GlyphCount = 4 * glyphSetLen

// GlyphRGBA nakreslí ikonu id (GlyphSet + tlačítko) jako obrázek 16 × 16.
func GlyphRGBA(id int) *image.RGBA {
	c := Canvas{image.NewRGBA(image.Rect(0, 0, GlyphPixels, GlyphPixels))}
	if id >= 0 && id < GlyphCount {
		glyphDevices[id/glyphSetLen].DrawGlyph(c, Button(id%glyphSetLen))
	}
	return c.img
}

var (
	glyphDark    = color.RGBA{34, 34, 42, 255}
	glyphEdge    = color.RGBA{210, 210, 220, 255}
	glyphYellow  = color.RGBA{255, 208, 52, 255}
	glyphYellowE = color.RGBA{120, 84, 10, 255}
	glyphInk     = color.RGBA{40, 30, 10, 255}
	glyphWhite   = color.RGBA{240, 240, 245, 255}
	psCross      = color.RGBA{124, 178, 255, 255}
	psCircle     = color.RGBA{255, 96, 96, 255}
	psSquare     = color.RGBA{240, 130, 230, 255}
	psTriangle   = color.RGBA{70, 226, 160, 255}
)

// Pixelové písmo 3 × 5 pro popisky ikon.
var glyphFont = map[rune][5]string{
	'L': {"#..", "#..", "#..", "#..", "###"}, 'R': {"##.", "#.#", "##.", "#.#", "#.#"},
	'1': {".#.", "##.", ".#.", ".#.", "###"}, '2': {"##.", "..#", ".#.", "#..", "###"},
	'3': {"##.", "..#", ".#.", "..#", "##."}, 'B': {"##.", "#.#", "##.", "#.#", "##."},
	'T': {"###", ".#.", ".#.", ".#.", ".#."}, 'A': {".#.", "#.#", "###", "#.#", "#.#"},
	'X': {"#.#", "#.#", ".#.", "#.#", "#.#"}, 'Y': {"#.#", "#.#", ".#.", ".#.", ".#."},
	'P': {"##.", "#.#", "##.", "#..", "#.."}, 'S': {".##", "#..", ".#.", "..#", "##."},
	'O': {".#.", "#.#", "#.#", "#.#", ".#."}, 'H': {"#.#", "#.#", "###", "#.#", "#.#"},
	'E': {"###", "#..", "##.", "#..", "###"}, 'N': {"#.#", "###", "###", "#.#", "#.#"},
	'K': {"#.#", "#.#", "##.", "#.#", "#.#"}, 'M': {"#.#", "###", "#.#", "#.#", "#.#"},
	'Z': {"###", "..#", ".#.", "#..", "###"}, 'V': {"#.#", "#.#", "#.#", "#.#", ".#."},
	'W': {"#.#", "#.#", "#.#", "###", "#.#"}, '-': {"...", "...", "###", "...", "..."},
	'+': {"...", ".#.", "###", ".#.", "..."},
}

// Canvas – plátno ikony tlačítka.
type Canvas struct{ img *image.RGBA }

func (g Canvas) set(x, y int, c color.RGBA) {
	if x >= 0 && y >= 0 && x < GlyphPixels && y < GlyphPixels {
		g.img.SetRGBA(x, y, c)
	}
}

// disc – kruh se středem (7.5, 7.5): výplň a obrys.
func (g Canvas) disc(fill, edge color.RGBA) {
	for y := 0; y < GlyphPixels; y++ {
		for x := 0; x < GlyphPixels; x++ {
			dx, dy := float64(x)-7.5, float64(y)-7.5
			d := dx*dx + dy*dy
			switch {
			case d <= 6.2*6.2:
				g.set(x, y, fill)
			case d <= 7.6*7.6:
				g.set(x, y, edge)
			}
		}
	}
}

// pill – zaoblený obdélník přes celou šířku, výška od y0 do y1.
func (g Canvas) pill(y0, y1 int, fill, edge color.RGBA) {
	for y := y0; y <= y1; y++ {
		for x := 0; x < GlyphPixels; x++ {
			corner := (y == y0 || y == y1) && (x == 0 || x == GlyphPixels-1)
			if corner {
				continue
			}
			c := fill
			if y == y0 || y == y1 || x == 0 || x == GlyphPixels-1 {
				c = edge
			}
			g.set(x, y, c)
		}
	}
}

// label – text pixelovým písmem uprostřed (řádek y).
func (g Canvas) label(s string, y int, c color.RGBA) {
	w := len(s)*4 - 1
	x := (GlyphPixels-w)/2 + 1 // o pixel doprava – opticky na střed
	for _, r := range s {
		if rows, ok := glyphFont[r]; ok {
			for ry, row := range rows {
				for rx, ch := range row {
					if ch == '#' {
						g.set(x+rx, y+ry, c)
					}
				}
			}
		}
		x += 4
	}
}

// bigLetter – písmeno pixelového písma zvětšené 2× (6 × 10) uprostřed ikony.
func (g Canvas) bigLetter(r rune, c color.RGBA) {
	rows, ok := glyphFont[r]
	if !ok {
		return
	}
	for ry, row := range rows {
		for rx, ch := range row {
			if ch == '#' {
				for dy := 0; dy < 2; dy++ {
					for dx := 0; dx < 2; dx++ {
						g.set(5+rx*2+dx, 3+ry*2+dy, c)
					}
				}
			}
		}
	}
}

// outline – tmavý obrys kolem nakreslených pixelů (symbol bez podkladového kruhu je čitelný na mapě).
func (g Canvas) outline(c color.RGBA) {
	src := image.NewRGBA(g.img.Bounds())
	copy(src.Pix, g.img.Pix)
	for y := 0; y < GlyphPixels; y++ {
		for x := 0; x < GlyphPixels; x++ {
			if src.RGBAAt(x, y).A != 0 {
				continue
			}
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if p := src.RGBAAt(x+d[0], y+d[1]); p.A != 0 && p != c {
					g.set(x, y, c)
					break
				}
			}
		}
	}
}

func (g Canvas) line(x0, y0, x1, y1 int, c color.RGBA, thick int) {
	n := max(x1-x0, x0-x1, y1-y0, y0-y1) // delší z |dx|, |dy|
	for i := 0; i <= n; i++ {
		x := x0 + (x1-x0)*i/max(n, 1)
		y := y0 + (y1-y0)*i/max(n, 1)
		for t := 0; t < thick; t++ {
			g.set(x+t, y, c)
		}
	}
}

// common – společné tvary; labels: L1 R1 L2 R2, malé levé a pravé tlačítko, L3 R3, domů, další tlačítko;
// face(0–3) čelní tlačítka.
func (g Canvas) common(b Button, labels [10]string, face func(int)) {
	shoulder := func(s string) {
		g.pill(2, 13, glyphYellow, glyphYellowE)
		g.label(s, 5, glyphInk)
	}
	small := func(s string) { // malé tlačítko uprostřed (Share/Options, View/Menu, −/+)
		g.pill(4, 11, glyphDark, glyphEdge)
		g.label(s, 6, glyphWhite)
	}
	stick := func(s string) {
		g.disc(glyphDark, glyphEdge)
		g.label(s, 5, glyphWhite)
	}
	switch b {
	case 0, 1, 2, 3: // spodní / pravé / levé / horní tlačítko
		face(int(b))
	case 4, 5, 6, 7:
		shoulder(labels[b-4])
	case 8, 9:
		small(labels[b-4])
	case 10, 11, 16: // páčky, PS / Guide / Home / Steam
		stick(labels[min(int(b)-4, 8)])
	case 12, 13, 14, 15: // D-pad
		for y := 0; y < GlyphPixels; y++ {
			for x := 0; x < GlyphPixels; x++ {
				if (x >= 5 && x <= 10 && y >= 1 && y <= 14) || (y >= 5 && y <= 10 && x >= 1 && x <= 14) {
					g.set(x, y, glyphDark)
				}
			}
		}
		hot := map[Button][2]int{12: {6, 2}, 13: {6, 10}, 14: {2, 6}, 15: {10, 6}}[b]
		for y := hot[1]; y < hot[1]+4; y++ {
			for x := hot[0]; x < hot[0]+4; x++ {
				g.set(x, y, glyphWhite)
			}
		}
	case glyphExtra: // další tlačítko (zadní tlačítka Steam Decku, pádla)
		g.pill(2, 13, glyphDark, glyphYellow)
		g.label(labels[9], 5, glyphYellow)
	case ButtonTouchpad:
		g.pill(3, 12, glyphDark, glyphEdge)
		for y := 5; y <= 10; y += 2 {
			for x := 3; x <= 12; x += 2 {
				g.set(x, y, color.RGBA{120, 120, 135, 255})
			}
		}
	}
}

// face – písmeno čelního tlačítka: velké, bez kruhu, s obrysem.
func (g Canvas) face(s string, c color.RGBA) {
	g.bigLetter([]rune(s)[0], c)
	g.outline(glyphDark)
}

// psFace – křížek, kolečko, čtverec, trojúhelník.
func (g Canvas) psFace(b int) {
	switch b {
	case 0:
		g.line(2, 2, 12, 12, psCross, 2)
		g.line(12, 2, 2, 12, psCross, 2)
	case 1:
		for y := 0; y < GlyphPixels; y++ {
			for x := 0; x < GlyphPixels; x++ {
				dx, dy := float64(x)-7.5, float64(y)-7.5
				if d := dx*dx + dy*dy; d >= 4.2*4.2 && d <= 6.2*6.2 {
					g.set(x, y, psCircle)
				}
			}
		}
	case 2:
		for i := 2; i <= 13; i++ {
			for t := 0; t < 2; t++ {
				g.set(i, 2+t, psSquare)
				g.set(i, 12+t, psSquare)
				g.set(2+t, i, psSquare)
				g.set(12+t, i, psSquare)
			}
		}
	case 3: // souměrný trojúhelník: vrchol mezi pixely 7 a 8, strany silné 2 px, základna 2 řádky
		for y := 2; y <= 13; y++ {
			half := float64(y-2)*6.0/11 + 1 // polovina šířky řádku od středu 8.0
			for x := 0; x < GlyphPixels; x++ {
				d := math.Abs(float64(x) + 0.5 - 8)
				if d < half && (d > half-2.2 || y >= 12) {
					g.set(x, y, psTriangle)
				}
			}
		}
	}
	g.outline(glyphDark)
}
