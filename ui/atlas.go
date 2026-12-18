package ui

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"inotia3/res"
)

// Atlas – obrázek s tabulkou výřezů .pngi (GRPI_LoadImage): u32 počet, u16 velikost záznamu,
// záznamy u16 x, y, w, h, s16 ox, oy.
type Atlas struct {
	Img    *ebiten.Image
	Pieces []res.UIPiece
}

// Atlas načte obrázek s výřezy (např. "UI3", "portrait0"); výsledek se drží v cache.
func (gui *UI) Atlas(name string) *Atlas {
	if gui.atlases == nil {
		gui.atlases = map[string]*Atlas{}
	}
	if atlas, ok := gui.atlases[name]; ok {
		return atlas
	}
	atlas := &Atlas{}
	gui.atlases[name] = atlas
	b, err := gui.Res.A.Get(name + ".png")
	if err != nil {
		return atlas
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return atlas
	}
	atlas.Img = ebiten.NewImageFromImage(img)
	if pi, err := gui.Res.A.Get(name + ".pngi"); err == nil && len(pi) >= 6 {
		n := int(binary.LittleEndian.Uint32(pi))
		sz := int(binary.LittleEndian.Uint16(pi[4:]))
		if sz >= 12 && 6+n*sz <= len(pi) {
			for i := 0; i < n; i++ {
				r := pi[6+i*sz:]
				atlas.Pieces = append(atlas.Pieces, res.UIPiece{
					X: int(binary.LittleEndian.Uint16(r)), Y: int(binary.LittleEndian.Uint16(r[2:])),
					W: int(binary.LittleEndian.Uint16(r[4:])), H: int(binary.LittleEndian.Uint16(r[6:])),
					OX: int(int16(binary.LittleEndian.Uint16(r[8:]))), OY: int(int16(binary.LittleEndian.Uint16(r[10:]))),
				})
			}
		}
	}
	return atlas
}

// Draw – GRPI_DrawEx: výřez na (x + OX, y + OY); flip = zrcadlově (GRPI_DrawFlip, x je pravý okraj).
func (atlas *Atlas) Draw(dst *ebiten.Image, piece, x, y int, flip bool, alpha float32) {
	if atlas == nil || atlas.Img == nil || piece < 0 || piece >= len(atlas.Pieces) {
		return
	}
	p := atlas.Pieces[piece]
	sub := atlas.Img.SubImage(imageRect(p.X, p.Y, p.W, p.H)).(*ebiten.Image)
	op := &ebiten.DrawImageOptions{}
	if flip {
		op.GeoM.Scale(-1, 1)
		op.GeoM.Translate(float64(x-p.OX), float64(y+p.OY))
	} else {
		op.GeoM.Translate(float64(x+p.OX), float64(y+p.OY))
	}
	if alpha > 0 && alpha < 1 {
		op.ColorScale.ScaleAlpha(alpha)
	}
	op.Filter = ebiten.FilterLinear
	dst.DrawImage(sub, op)
}

// PieceSize – rozměry výřezu.
func (atlas *Atlas) PieceSize(piece int) (int, int) {
	if atlas == nil || piece < 0 || piece >= len(atlas.Pieces) {
		return 0, 0
	}
	return atlas.Pieces[piece].W, atlas.Pieces[piece].H
}

// RichSeg – úsek textu se zvýrazněním ($A … $B v datech hry).
type RichSeg struct {
	S  string
	Hi bool
}

// RichWrap zalomí text s barevnými značkami a řádky (\n) na danou šířku.
func (gui *UI) RichWrap(s string, width, size float64) [][]RichSeg {
	var lines [][]RichSeg
	for _, para := range strings.Split(s, "\n") {
		// rozdělit na slova se zachováním zvýraznění
		type word struct {
			segs []RichSeg
		}
		var words []word
		hi := false
		cur := word{}
		flushSeg := func(b *strings.Builder) {
			if b.Len() > 0 {
				cur.segs = append(cur.segs, RichSeg{b.String(), hi})
				b.Reset()
			}
		}
		var b strings.Builder
		for i := 0; i < len(para); i++ {
			c := para[i]
			if (c == '$' || c == '&') && i+1 < len(para) && para[i+1] >= 'A' && para[i+1] <= 'Z' {
				flushSeg(&b)
				if c == '$' {
					switch para[i+1] {
					case 'A':
						hi = true
					case 'B':
						hi = false
					}
				}
				i++
				continue
			}
			if c == ' ' {
				flushSeg(&b)
				if len(cur.segs) > 0 {
					words = append(words, cur)
				}
				cur = word{}
				continue
			}
			b.WriteByte(c)
		}
		flushSeg(&b)
		if len(cur.segs) > 0 {
			words = append(words, cur)
		}
		var line []RichSeg
		lw := 0.0
		sp := gui.Measure(" ", size, false)
		for _, wd := range words {
			ww := 0.0
			for _, sg := range wd.segs {
				ww += gui.Measure(sg.S, size, false)
			}
			if len(line) > 0 && lw+sp+ww > width {
				lines = append(lines, line)
				line, lw = nil, 0
			}
			if len(line) > 0 {
				line = append(line, RichSeg{" ", line[len(line)-1].Hi && wd.segs[0].Hi})
				lw += sp
			}
			line = append(line, wd.segs...)
			lw += ww
		}
		lines = append(lines, line)
	}
	return lines
}

// RichDraw vykreslí zalomené řádky; limit = max. počet znaků (psací stroj, −1 = vše).
func (gui *UI) RichDraw(dst *ebiten.Image, lines [][]RichSeg, x, y int, size, lineH float64, normal, hi color.Color, limit int) {
	n := 0
	for li, line := range lines {
		cx := float64(x)
		for _, sg := range line {
			s := sg.S
			if limit >= 0 {
				r := []rune(s)
				if n+len(r) > limit {
					s = string(r[:max(limit-n, 0)])
				}
				n += len(r)
			}
			c := normal
			if sg.Hi {
				c = hi
			}
			if s != "" && hasGlyph(s) { // tlačítko ovladače v textu
				gui.Text(dst, s, int(cx), y+int(float64(li)*lineH), size, c, AlignLeft, false)
			} else if s != "" {
				f := &text.GoTextFace{Source: gui.reg, Size: size}
				op := &text.DrawOptions{}
				op.GeoM.Translate(cx, float64(y)+float64(li)*lineH)
				op.ColorScale.ScaleWithColor(c)
				text.Draw(dst, s, f, op)
			}
			cx += gui.Measure(sg.S, size, false)
			if limit >= 0 && n >= limit {
				return
			}
		}
	}
}

// DrawWide – výřez roztažený na šířku w: okraje (edge px vlevo a vpravo) beze změny, střed se roztáhne;
// edge 0 = roztáhne se celý.
// DrawExtended – výřez v původní velikosti a zbytek šířky w doplněný nezvětšenými kopiemi jeho okraje
// (pruh solid px, střídavě zrcadlený, aby navazoval bez švu). fadeRight = výřez má přechod vpravo (doplňuje se
// vlevo), jinak vlevo (doplňuje se vpravo). Papír pod portrétem tak není roztažený.
func (atlas *Atlas) DrawExtended(dst *ebiten.Image, piece, x, y, w, solid int, fadeRight bool) {
	if atlas == nil || atlas.Img == nil || piece < 0 || piece >= len(atlas.Pieces) {
		return
	}
	p := atlas.Pieces[piece]
	solid = min(solid, p.W)
	strip := func(sx, dx int, flip bool, cut int) { // pruh zdroje sx..sx+solid na dx, oříznutý na cut px
		sub := atlas.Img.SubImage(imageRect(p.X+sx, p.Y, cut, p.H)).(*ebiten.Image)
		op := &ebiten.DrawImageOptions{}
		if flip {
			sub = atlas.Img.SubImage(imageRect(p.X+sx+solid-cut, p.Y, cut, p.H)).(*ebiten.Image)
			op.GeoM.Scale(-1, 1)
			op.GeoM.Translate(float64(cut), 0)
		}
		op.GeoM.Translate(float64(x+p.OX+dx), float64(y+p.OY))
		dst.DrawImage(sub, op)
	}
	if fadeRight {
		px := w - p.W // výřez u pravého konce
		atlas.Draw(dst, piece, x+px, y, false, 0)
		for dx, k := px, 1; dx > 0; k++ { // doleva: zrcadlo, originál, zrcadlo …
			cut := min(solid, dx)
			if k%2 == 1 {
				strip(0, dx-cut, true, cut) // zrcadlo levého okraje navazuje na okraj výřezu
			} else {
				strip(solid-cut, dx-cut, false, cut)
			}
			dx -= cut
		}
		return
	}
	atlas.Draw(dst, piece, x, y, false, 0)
	for dx, k := p.W, 1; dx < w; k++ { // doprava
		cut := min(solid, w-dx)
		if k%2 == 1 {
			strip(p.W-solid, dx, true, cut)
		} else {
			strip(p.W-solid, dx, false, cut)
		}
		dx += cut
	}
}

func (atlas *Atlas) DrawWide(dst *ebiten.Image, piece, x, y, w, edge int) {
	if atlas == nil || atlas.Img == nil || piece < 0 || piece >= len(atlas.Pieces) {
		return
	}
	p := atlas.Pieces[piece]
	if w <= p.W || (edge > 0 && 2*edge >= p.W) {
		atlas.Draw(dst, piece, x, y, false, 0)
		return
	}
	part := func(sx, sw int, dx, dw float64) {
		sub := atlas.Img.SubImage(imageRect(p.X+sx, p.Y, sw, p.H)).(*ebiten.Image)
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Scale(dw/float64(sw), 1)
		op.GeoM.Translate(float64(x+p.OX)+dx, float64(y+p.OY))
		dst.DrawImage(sub, op)
	}
	if edge <= 0 { // celý výřez roztažený (bez švů mezi částmi)
		part(0, p.W, 0, float64(w))
		return
	}
	part(0, edge, 0, float64(edge))
	part(edge, p.W-2*edge, float64(edge), float64(w-2*edge))
	part(p.W-edge, edge, float64(w-edge), float64(edge))
}
