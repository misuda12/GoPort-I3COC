package res

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// Barva, kterou hra používá jako průhlednou (COLOR_nValue[2] = RGB(32,144,32)) v RGB565.
const transparentKey565 = 0x2484

// Palette je paleta barev RGB565.
type Palette struct {
	Colors []uint16
}

// ParsePalette čte položku palety z balíku: u8 (počet-1), pak RGB565.
func ParsePalette(b []byte) (*Palette, error) {
	if len(b) < 1 {
		return nil, fmt.Errorf("prázdná paleta")
	}
	n := int(b[0]) + 1
	if 1+2*n > len(b) {
		n = (len(b) - 1) / 2
	}
	p := &Palette{Colors: make([]uint16, n)}
	for i := 0; i < n; i++ {
		p.Colors[i] = uint16(u16(b, 1+2*i))
	}
	return p, nil
}

// Sprite odpovídá struktuře SPR z původního kódu (SPR_Create).
type Sprite struct {
	Flags     byte
	W, H      int
	OX, OY    int // bod uchycení: sprite se kreslí na (x-OX, y-OY)
	NColors   int
	Palette   []uint16 // vlastní paleta (RGB565), nil = používá sdílenou
	Trans     int      // index průhledné barvy, -1 = žádná
	Pixels    []byte   // zabalené indexy (MSB první), řádky zarovnané na bajt
	Direct    []uint16 // u spritů bez palety přímo RGB565
	SharedPal bool
}

// ParseSprite načte sprite (SPR_Create).
func ParseSprite(b []byte) (*Sprite, error) {
	if len(b) < 8 {
		return nil, fmt.Errorf("sprite: krátká data (%d B)", len(b))
	}
	sprite := &Sprite{
		Flags: b[0], W: int(b[1]), H: int(b[2]),
		OX: s16(b, 3), OY: s16(b, 5), Trans: -1,
	}
	ncol := int(b[7])
	p := 8
	if sprite.Flags&1 == 0 {
		// sprite bez palety: přímo pixely RGB565
		n := sprite.W * sprite.H
		sprite.Direct = make([]uint16, n)
		for i := 0; i < n && p+2*i+1 < len(b); i++ {
			sprite.Direct[i] = uint16(u16(b, p+2*i))
		}
		return sprite, nil
	}
	ncol++
	if ncol == 256+1 || ncol == 0 {
		ncol = 256
	}
	sprite.NColors = ncol
	if sprite.Flags&2 != 0 {
		sprite.SharedPal = true
		if sprite.Flags&0x80 != 0 {
			sprite.Trans = 0
		}
	} else {
		cnt := ncol
		if cnt > 256 {
			cnt = 256
		}
		if p+2*cnt > len(b) {
			return nil, fmt.Errorf("sprite: paleta mimo data")
		}
		sprite.Palette = make([]uint16, cnt)
		for i := 0; i < cnt; i++ {
			sprite.Palette[i] = uint16(u16(b, p+2*i))
		}
		p += 2 * cnt
		if sprite.Flags&0x80 != 0 {
			for i, c := range sprite.Palette {
				if c == transparentKey565 {
					sprite.Trans = i
					break
				}
			}
		}
	}
	sprite.Pixels = b[p:]
	return sprite, nil
}

// BitsPerPixel podle GRP_GetMaskAndShift.
func bitsFor(ncol int) int {
	switch {
	case ncol <= 2:
		return 1
	case ncol <= 4:
		return 2
	case ncol <= 16:
		return 4
	}
	return 8
}

// RGB565 -> RGBA
func Color565(c uint16) color.RGBA {
	r := uint8(c>>11) & 0x1f
	g := uint8(c>>5) & 0x3f
	b := uint8(c) & 0x1f
	return color.RGBA{r<<3 | r>>2, g<<2 | g>>4, b<<3 | b>>2, 255}
}

// Image převede sprite na RGBA obrázek. pal přepíše paletu (u sdílených palet povinné).
func (sprite *Sprite) Image(pal *Palette) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, sprite.W, sprite.H))
	if sprite.W == 0 || sprite.H == 0 {
		return img
	}
	if sprite.Direct != nil {
		for y := 0; y < sprite.H; y++ {
			for x := 0; x < sprite.W; x++ {
				c := sprite.Direct[y*sprite.W+x]
				if c == transparentKey565 {
					continue
				}
				img.SetRGBA(x, y, Color565(c))
			}
		}
		return img
	}
	colors := sprite.Palette
	trans := sprite.Trans
	if pal != nil {
		colors = pal.Colors
		if sprite.Palette == nil && sprite.Flags&0x80 != 0 {
			trans = 0
		}
	}
	if colors == nil {
		// chybí paleta: odstíny šedi, ať je aspoň něco vidět
		colors = make([]uint16, 256)
		for i := range colors {
			v := uint16(i * 31 / 255)
			colors[i] = v<<11 | (v*2)<<5 | v
		}
	}
	bpp := bitsFor(sprite.NColors)
	mask := (1 << bpp) - 1
	stride := (sprite.W*bpp + 7) &^ 7 // v bitech
	for y := 0; y < sprite.H; y++ {
		bit := y * stride
		for x := 0; x < sprite.W; x++ {
			byteIdx := bit >> 3
			if byteIdx >= len(sprite.Pixels) {
				return img
			}
			shift := 8 - (bit & 7) - bpp
			idx := int(sprite.Pixels[byteIdx]>>uint(shift)) & mask
			bit += bpp
			if idx == trans || idx >= len(colors) {
				continue
			}
			img.SetRGBA(x, y, Color565(colors[idx]))
		}
	}
	return img
}

// Blend – způsob míchání (odpovídá GRP filtrům z původního kódu).
type Blend int

const (
	BlendNormal   Blend = iota
	BlendMultiply       // filtr 1 – stíny
	BlendScreen         // filtr 5
)

// DrawOpts – parametry kreslení spritu.
type DrawOpts struct {
	FlipH, FlipV bool
	Rot          int // stupně ve směru hodinových ručiček
	Alpha        int // 0–100, 0 = výchozí (neprůhledné)
	Blend        Blend
}

// DrawImage nakreslí sprite s bodem uchycení (ox, oy) na pozici (x, y) do dst
// (SPR_Draw / SPR_DrawFlip / SPR_DrawRotate, nejbližší soused).
func DrawImage(dst *image.RGBA, src *image.RGBA, ox, oy, x, y int, o DrawOpts) {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if w == 0 || h == 0 {
		return
	}
	alpha := 256
	if o.Alpha > 0 && o.Alpha < 100 {
		alpha = o.Alpha * 256 / 100
	}
	// levý horní roh bez rotace
	left := x - ox
	if o.FlipH {
		left = x + ox + 1 - w
	}
	top := y - oy
	if o.FlipV {
		top = y + oy + 1 - h
	}
	if o.Rot%360 == 0 {
		for sy := 0; sy < h; sy++ {
			dy := top + sy
			if dy < dst.Rect.Min.Y || dy >= dst.Rect.Max.Y {
				continue
			}
			ry := sy
			if o.FlipV {
				ry = h - 1 - sy
			}
			for sx := 0; sx < w; sx++ {
				dx := left + sx
				if dx < dst.Rect.Min.X || dx >= dst.Rect.Max.X {
					continue
				}
				rx := sx
				if o.FlipH {
					rx = w - 1 - sx
				}
				c := src.RGBAAt(rx, ry)
				if c.A == 0 {
					continue
				}
				blendPixel(dst, dx, dy, c, alpha, o.Blend)
			}
		}
		return
	}
	// rotace kolem bodu uchycení (x, y)
	rad := float64(o.Rot) * math.Pi / 180
	cs, sn := math.Cos(rad), math.Sin(rad)
	r := int(math.Ceil(math.Hypot(float64(w), float64(h)))) + 1
	for dy := y - r; dy <= y+r; dy++ {
		if dy < dst.Rect.Min.Y || dy >= dst.Rect.Max.Y {
			continue
		}
		for dx := x - r; dx <= x+r; dx++ {
			if dx < dst.Rect.Min.X || dx >= dst.Rect.Max.X {
				continue
			}
			fx, fy := float64(dx-x)+0.5, float64(dy-y)+0.5
			// inverzní rotace
			ux := fx*cs + fy*sn
			uy := -fx*sn + fy*cs
			sx := int(math.Floor(ux)) + x - left
			sy := int(math.Floor(uy)) + y - top
			if sx < 0 || sy < 0 || sx >= w || sy >= h {
				continue
			}
			if o.FlipH {
				sx = w - 1 - sx
			}
			if o.FlipV {
				sy = h - 1 - sy
			}
			c := src.RGBAAt(sx, sy)
			if c.A == 0 {
				continue
			}
			blendPixel(dst, dx, dy, c, alpha, o.Blend)
		}
	}
}

func blendPixel(dst *image.RGBA, x, y int, c color.RGBA, alpha int, b Blend) {
	d := dst.RGBAAt(x, y)
	var r, g, bl int
	switch b {
	case BlendMultiply:
		r, g, bl = int(c.R)*int(d.R)/255, int(c.G)*int(d.G)/255, int(c.B)*int(d.B)/255
	case BlendScreen:
		r = 255 - (255-int(c.R))*(255-int(d.R))/255
		g = 255 - (255-int(c.G))*(255-int(d.G))/255
		bl = 255 - (255-int(c.B))*(255-int(d.B))/255
	default:
		r, g, bl = int(c.R), int(c.G), int(c.B)
	}
	if alpha < 256 {
		r = (r*alpha + int(d.R)*(256-alpha)) >> 8
		g = (g*alpha + int(d.G)*(256-alpha)) >> 8
		bl = (bl*alpha + int(d.B)*(256-alpha)) >> 8
	}
	dst.SetRGBA(x, y, color.RGBA{uint8(r), uint8(g), uint8(bl), 255})
}
