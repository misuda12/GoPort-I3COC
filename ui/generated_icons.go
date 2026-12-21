package ui

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Generované ikony – nakreslené v kódu, nejsou z dat hry. Vše přes DrawIco(dst, ICO_*, x, y, IcoState);
// (x, y) je levý horní roh, vrací šířku ikony.

// Icon – generovaná ikona.
type Icon int

const (
	ICO_BATTERY      Icon = iota // 14 × 7, Level 0–100 %, On = nabíjí se (blesk vlevo, x − 6)
	ICO_PAD                      // 11 × 7, malý ovladač (u baterie ovladače)
	ICO_WIFI                     // 9 × 7, Level 0–4 dílky v barvě Color (0 = celá šedá)
	ICO_ETHERNET                 // 9 × 7, On = kabel připojený (zelená), jinak šedá
	ICO_BLUETOOTH                // 5 × 9, On = zapnuto (modrá), jinak šedá
	ICO_TRASH                    // 16 × 18, koš (smazat uloženou hru), On = zvýrazněný
	ICO_ARROW_UP                 // 12 × 8, šipka seznamu, Alpha
	ICO_ARROW_DOWN               // 12 × 8
	ICO_UPGRADE                  // 6 × 5, zelený trojúhelník (lepší než nasazený)
	ICO_RING                     // W × W, tmavý kruh se zlatým okrajem pod ikonou na liště
	ICO_FLAG_ENGLISH             // W × H, vlajka jazyka, On = dostupný (jinak šedá)
	ICO_FLAG_CZECH               //
	ICO_FOLDER                   // 18 × 15, složka (otevřít složku s nastavením), On = zvýrazněná
	ICO_BLEED                    // 9 × 9, ikona buffu: krvácení (kapka krve)
	ICO_INFECTION                // 9 × 9, ikona buffu: infekce (zelený zárodek)
	ICO_SLOT_BLOCKED             // W × W, obsazené políčko výbavy (druhá ruka u obouruční zbraně): tmavé X
	ICO_GUIDE_ARROW              // 16 × 20, zlatá šipka dolů s tmavým okrajem (nápověda nad cílem na mapě), Alpha
	ICO_BURN                     // 9 × 9, ikona buffu: popálení (plamen)
	ICO_CURSE                    // 9 × 9, ikona buffu: prokletí (fialová lebka – horší léčení)
	ICO_CORROSION                // 9 × 9, ikona buffu: koroze (rozleptaný štít)
	ICO_WEB                      // 9 × 9, ikona buffu: pavučina (zpomalení)
	ICO_FROST                    // 9 × 9, ikona buffu: omrznutí (vločka)
)

// IcoState – stav ikony (co která ikona používá, je u ICO_*).
type IcoState struct {
	Level int
	On    bool
	Color color.Color
	Alpha uint8
	W, H  int
}

// Barvy generovaných ikon.
var (
	IcoGreen  = color.NRGBA{90, 210, 90, 255}
	IcoOrange = color.NRGBA{240, 150, 50, 255} // Wi-Fi s horším pingem (připraveno)
	IcoBlue   = color.NRGBA{80, 150, 255, 255}
	IcoGray   = color.NRGBA{130, 130, 130, 220}
)

var icoWifi = []string{
	"..3333..",
	".3....3.",
	"3..22..3",
	"..2..2..",
	"...11...",
	"........",
	"...00...",
}

// Ikony ran 9 × 9 ve stylu ikon buffů (zaoblené rohy): K tmavý okraj, mezera průhledná, ostatní z icoWoundColors.
var icoBleed = []string{
	" KKKKKKK ",
	"K...R...K",
	"K..RRR..K",
	"K..RRR..K",
	"K.RRHRR.K",
	"K.RRRHR.K",
	"K.DRRRD.K",
	"K..DDD..K",
	" KKKKKKK ",
}

var icoInfection = []string{
	" KKKKKKK ",
	"K.G...G.K",
	"K..GGG..K",
	"KGGYGGGGK",
	"K.GGGYG.K",
	"KGGGYGGGK",
	"K..GGG..K",
	"K.G...G.K",
	" KKKKKKK ",
}

var icoBurn = []string{
	" KKKKKKK ",
	"K...O...K",
	"K..OO.O.K",
	"K.OOYOO.K",
	"K.OYYYO.K",
	"KOOYWYOOK",
	"K.OYYYO.K",
	"K..OOO..K",
	" KKKKKKK ",
}

var icoCurse = []string{
	" KKKKKKK ",
	"K..PPP..K",
	"K.PPPPP.K",
	"K.PkPkP.K",
	"K.PPPPP.K",
	"K..PkP..K",
	"K..P.P..K",
	"K.......K",
	" KKKKKKK ",
}

var icoCorrosion = []string{
	" KKKKKKK ",
	"K.SSSSS.K",
	"K.SSASS.K",
	"K.SAASS.K",
	"K.SSSAS.K",
	"K..SAS..K",
	"K...S.A.K",
	"K.....A.K",
	" KKKKKKK ",
}

var icoWeb = []string{
	" KKKKKKK ",
	"KW..W..WK",
	"K.W.W.W.K",
	"K..WWW..K",
	"KWWWWWWWK",
	"K..WWW..K",
	"K.W.W.W.K",
	"KW..W..WK",
	" KKKKKKK ",
}

var icoFrost = []string{
	" KKKKKKK ",
	"K...B...K",
	"K.B.B.B.K",
	"K..BCB..K",
	"KBBCWCBBK",
	"K..BCB..K",
	"K.B.B.B.K",
	"K...B...K",
	" KKKKKKK ",
}

var icoWoundColors = map[byte]color.NRGBA{
	'K': {30, 22, 18, 230}, '.': {60, 45, 40, 200},
	'R': {205, 25, 25, 255}, 'H': {255, 140, 130, 255}, 'D': {120, 10, 10, 255},
	'G': {120, 175, 40, 255}, 'Y': {225, 230, 90, 255},
	'O': {240, 110, 20, 255}, 'W': {235, 235, 235, 255}, 'P': {170, 90, 220, 255}, 'k': {40, 10, 50, 255},
	'S': {150, 160, 170, 255}, 'A': {170, 220, 40, 255}, 'B': {110, 180, 255, 255}, 'C': {200, 235, 255, 255},
}

var icoEthernet = []string{ // kabelová síť (počítač a dva uzly)
	"...XXX...",
	"...XXX...",
	"....X....",
	".XXXXXXX.",
	".X.....X.",
	"XXX...XXX",
	"XXX...XXX",
}

var icoBluetooth = []string{
	"..X..",
	"..XX.",
	"X.X.X",
	".XXX.",
	"..X..",
	".XXX.",
	"X.X.X",
	"..XX.",
	"..X..",
}

var flagCache = map[[4]int]*ebiten.Image{}

// DrawIco – nakreslí generovanou ikonu na (x, y), vrátí její šířku.
func DrawIco(dst *ebiten.Image, ico Icon, x, y int, st IcoState) int {
	// vektory se kreslí jen jednou do obrázku (pro každý stav), pak už jen jako obrázek
	key := icoKey{ico: ico, st: st}
	if st.Color != nil {
		key.color, key.st.Color = color.RGBAModel.Convert(st.Color).(color.RGBA), nil
	}
	alpha := float32(1)
	if ico == ICO_ARROW_UP || ico == ICO_ARROW_DOWN || ico == ICO_GUIDE_ARROW { // blikání průhledností až při kreslení obrázku
		alpha, key.st.Alpha, st.Alpha = float32(st.Alpha)/255, 255, 255
	}
	cached, ok := icoCache[key]
	if !ok {
		if len(icoCache) > 256 {
			for _, c := range icoCache {
				c.img.Deallocate()
			}
			icoCache = map[icoKey]icoImg{}
		}
		cached.img = ebiten.NewImage(max(st.W, 48)+icoPad*2, max(st.H, 32)+icoPad*2)
		cached.w = drawIco(cached.img, ico, icoPad, icoPad, st)
		icoCache[key] = cached
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(x-icoPad), float64(y-icoPad))
	op.ColorScale.ScaleAlpha(alpha)
	dst.DrawImage(cached.img, op)
	return cached.w
}

const icoPad = 8

type icoKey struct {
	ico   Icon
	st    IcoState
	color color.RGBA
}

type icoImg struct {
	img *ebiten.Image
	w   int
}

var icoCache = map[icoKey]icoImg{}

func drawIco(dst *ebiten.Image, ico Icon, x, y int, st IcoState) int {
	fx, fy := float32(x), float32(y)
	fill := func(path *vector.Path, c color.Color) {
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(c)
		vector.FillPath(dst, path, nil, op)
	}
	bitmap := func(rows []string, c color.Color) {
		for row, line := range rows {
			for col := 0; col < len(line); col++ {
				if line[col] != '.' {
					vector.DrawFilledRect(dst, float32(x+col), float32(y+row), 1, 1, c, false)
				}
			}
		}
	}
	onOff := func(on color.Color) color.Color {
		if st.On {
			return on
		}
		return IcoGray
	}
	switch ico {
	case ICO_BATTERY:
		if st.On { // blesk
			var path vector.Path
			path.MoveTo(fx-2, fy-1.5)
			path.LineTo(fx-6, fy+4)
			path.LineTo(fx-3.5, fy+4)
			path.LineTo(fx-4.5, fy+8.5)
			path.LineTo(fx-0.5, fy+2.5)
			path.LineTo(fx-3, fy+2.5)
			path.Close()
			fill(&path, color.NRGBA{255, 225, 80, 255})
		}
		edge := color.NRGBA{200, 200, 200, 230}
		vector.StrokeRect(dst, fx+0.5, fy+0.5, 12, 6, 1, edge, false)
		vector.DrawFilledRect(dst, fx+12.5, fy+2, 1.5, 3, edge, false) // pól
		c := color.NRGBA{90, 210, 90, 255}
		switch {
		case st.Level <= 20:
			c = color.NRGBA{230, 60, 50, 255}
		case st.Level <= 50:
			c = color.NRGBA{235, 200, 60, 255}
		}
		if w := float32(min(max(st.Level, 0), 100)) * 9 / 100; w > 0 { // nejvýš 9 px: vpravo tmavý proužek
			vector.DrawFilledRect(dst, fx+2, fy+2, max(w, 1), 3, c, false)
		}
		return 15
	case ICO_PAD:
		body := color.NRGBA{200, 200, 200, 230}
		vector.DrawFilledRect(dst, fx+2, fy+1, 7, 4, body, true)
		vector.DrawFilledCircle(dst, fx+2.5, fy+3.5, 2.5, body, true)
		vector.DrawFilledCircle(dst, fx+8.5, fy+3.5, 2.5, body, true)
		dark := color.NRGBA{40, 40, 40, 255}
		vector.DrawFilledRect(dst, fx+1.5, fy+3, 2, 1, dark, false)
		vector.DrawFilledRect(dst, fx+2, fy+2.5, 1, 2, dark, false)
		vector.DrawFilledCircle(dst, fx+8.5, fy+3, 0.8, dark, true)
		return 12
	case ICO_WIFI: // číslice = dílek (0 tečka, 1–3 oblouky)
		for row, line := range icoWifi {
			for col := 0; col < len(line); col++ {
				if line[col] == '.' {
					continue
				}
				c := st.Color
				switch {
				case st.Level <= 0:
					c = IcoGray
				case int(line[col]-'0') >= st.Level:
					c = color.NRGBA{80, 80, 80, 170} // nesvítící dílek
				}
				vector.DrawFilledRect(dst, float32(x+col), float32(y+row), 1, 1, c, false)
			}
		}
		return 8
	case ICO_ETHERNET:
		bitmap(icoEthernet, onOff(IcoGreen))
		return 9
	case ICO_BLUETOOTH:
		bitmap(icoBluetooth, onOff(IcoBlue))
		return 5
	case ICO_TRASH: // ve stylu tyrkysových tlačítek hry (bílé jádro s modrozelenou září)
		cx := fx + 8
		// jedna cesta s kulatými konci a spoji – překrývající se čáry by v záři dělaly tmavší uzly
		var path vector.Path
		path.MoveTo(cx-2.5, fy+2) // úchyt (oblouček)
		path.QuadTo(cx-2.5, fy, cx, fy)
		path.QuadTo(cx+2.5, fy, cx+2.5, fy+2)
		path.MoveTo(cx-7.5, fy+3) // víko
		path.LineTo(cx+7.5, fy+3)
		path.MoveTo(cx-5.5, fy+6) // nádoba se zaoblenými spodními rohy
		path.LineTo(cx-4.8, fy+15.5)
		path.QuadTo(cx-4.6, fy+17.5, cx-2.8, fy+17.5)
		path.LineTo(cx+2.8, fy+17.5)
		path.QuadTo(cx+4.6, fy+17.5, cx+4.8, fy+15.5)
		path.LineTo(cx+5.5, fy+6)
		path.MoveTo(cx-2, fy+8.5) // rýhy
		path.LineTo(cx-1.8, fy+14.5)
		path.MoveTo(cx+2, fy+8.5)
		path.LineTo(cx+1.8, fy+14.5)
		stroke := func(width float32, c color.NRGBA) {
			op := &vector.DrawPathOptions{AntiAlias: true}
			op.ColorScale.ScaleWithColor(c)
			vector.StrokePath(dst, &path, &vector.StrokeOptions{Width: width, LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound}, op)
		}
		glow, core := uint8(50), color.NRGBA{175, 232, 232, 235}
		if st.On {
			glow, core = 95, color.NRGBA{215, 252, 252, 255}
		}
		stroke(6, color.NRGBA{40, 200, 210, glow / 2}) // záře
		stroke(3.8, color.NRGBA{70, 220, 230, glow})
		stroke(1.7, core)
		return 16
	case ICO_BLEED, ICO_INFECTION, ICO_BURN, ICO_CURSE, ICO_CORROSION, ICO_WEB, ICO_FROST:
		rows := map[Icon][]string{ICO_BLEED: icoBleed, ICO_INFECTION: icoInfection, ICO_BURN: icoBurn, ICO_CURSE: icoCurse,
			ICO_CORROSION: icoCorrosion, ICO_WEB: icoWeb, ICO_FROST: icoFrost}[ico]
		for row, line := range rows {
			for col := 0; col < len(line); col++ {
				if line[col] != ' ' {
					vector.DrawFilledRect(dst, float32(x+col), float32(y+row), 1, 1, icoWoundColors[line[col]], false)
				}
			}
		}
		return 9
	case ICO_FOLDER: // stejný styl jako koš
		var path vector.Path
		path.MoveTo(fx+1, fy+13) // obrys se záložkou vlevo nahoře
		path.LineTo(fx+1, fy+2.5)
		path.QuadTo(fx+1, fy+1, fx+2.5, fy+1)
		path.LineTo(fx+6, fy+1)
		path.LineTo(fx+8, fy+3.5)
		path.LineTo(fx+15.5, fy+3.5)
		path.QuadTo(fx+17, fy+3.5, fx+17, fy+5)
		path.LineTo(fx+17, fy+12.5)
		path.QuadTo(fx+17, fy+14, fx+15.5, fy+14)
		path.LineTo(fx+2.5, fy+14)
		path.QuadTo(fx+1, fy+14, fx+1, fy+13)
		path.Close()
		path.MoveTo(fx+1, fy+6.5) // přední díl
		path.LineTo(fx+17, fy+6.5)
		stroke := func(width float32, c color.NRGBA) {
			op := &vector.DrawPathOptions{AntiAlias: true}
			op.ColorScale.ScaleWithColor(c)
			vector.StrokePath(dst, &path, &vector.StrokeOptions{Width: width, LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound}, op)
		}
		glow, core := uint8(50), color.NRGBA{175, 232, 232, 235}
		if st.On {
			glow, core = 95, color.NRGBA{215, 252, 252, 255}
		}
		stroke(6, color.NRGBA{40, 200, 210, glow / 2})
		stroke(3.8, color.NRGBA{70, 220, 230, glow})
		stroke(1.7, core)
		return 18
	case ICO_SLOT_BLOCKED:
		w, m := float32(st.W), float32(st.W)/5
		var path vector.Path
		path.MoveTo(fx+m, fy+m)
		path.LineTo(fx+w-m, fy+w-m)
		path.MoveTo(fx+w-m, fy+m)
		path.LineTo(fx+m, fy+w-m)
		for _, s := range []struct {
			width float32
			c     color.NRGBA
		}{{4, color.NRGBA{0, 0, 0, 150}}, {2, color.NRGBA{150, 60, 45, 230}}} {
			op := &vector.DrawPathOptions{AntiAlias: true}
			op.ColorScale.ScaleWithColor(s.c)
			vector.StrokePath(dst, &path, &vector.StrokeOptions{Width: s.width, LineCap: vector.LineCapRound}, op)
		}
		return st.W
	case ICO_ARROW_UP, ICO_ARROW_DOWN:
		var path vector.Path
		if ico == ICO_ARROW_UP {
			path.MoveTo(fx, fy+8)
			path.LineTo(fx+12, fy+8)
			path.LineTo(fx+6, fy)
		} else {
			path.MoveTo(fx, fy)
			path.LineTo(fx+12, fy)
			path.LineTo(fx+6, fy+8)
		}
		path.Close()
		fill(&path, color.NRGBA{255, 220, 120, st.Alpha})
		return 12
	case ICO_GUIDE_ARROW:
		var path vector.Path // dřík a hrot
		path.MoveTo(fx+5, fy)
		path.LineTo(fx+11, fy)
		path.LineTo(fx+11, fy+10)
		path.LineTo(fx+16, fy+10)
		path.LineTo(fx+8, fy+20)
		path.LineTo(fx, fy+10)
		path.LineTo(fx+5, fy+10)
		path.Close()
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(color.NRGBA{40, 25, 5, 230})
		vector.StrokePath(dst, &path, &vector.StrokeOptions{Width: 3, LineJoin: vector.LineJoinRound}, op)
		fill(&path, color.NRGBA{255, 205, 60, 255})
		return 16
	case ICO_UPGRADE:
		var path vector.Path
		path.MoveTo(fx, fy+5)
		path.LineTo(fx+6, fy+5)
		path.LineTo(fx+3, fy)
		path.Close()
		fill(&path, color.RGBA{120, 230, 110, 255})
		return 6
	case ICO_RING:
		r := float32(st.W) / 2
		cx, cy := fx+r, fy+r
		vector.DrawFilledCircle(dst, cx, cy, r, color.NRGBA{0, 0, 0, 140}, true)
		vector.StrokeCircle(dst, cx, cy, r-0.5, 1.5, color.NRGBA{20, 15, 10, 230}, true)
		vector.StrokeCircle(dst, cx, cy, r-2, 1, color.NRGBA{210, 180, 110, 220}, true)
		return st.W
	case ICO_FLAG_ENGLISH, ICO_FLAG_CZECH:
		dim := 0
		if !st.On {
			dim = 1
		}
		key := [4]int{int(ico), st.W, st.H, dim}
		img := flagCache[key]
		if img == nil {
			img = ebiten.NewImageFromImage(flagImage(ico, st.W, st.H, !st.On))
			flagCache[key] = img
		}
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(float64(x), float64(y))
		dst.DrawImage(img, op)
		return st.W
	}
	return 0
}

// flagImage – vlajka w × h po pixelech s vyhlazením 4 × 4 (poměr 3 : 2); dim = šedá (nedostupný jazyk).
func flagImage(ico Icon, w, h int, dim bool) *image.RGBA {
	white, red := color.RGBA{255, 255, 255, 255}, color.RGBA{215, 20, 26, 255}
	// barva vlajky v bodě (u, v) 0–1
	colorAt := func(u, v float64) color.RGBA {
		switch ico {
		case ICO_FLAG_CZECH: // bílá nad červenou, modrý klín k polovině délky
			if u < 0.5*(1-math.Abs(2*v-1)) {
				return color.RGBA{17, 69, 126, 255}
			}
			if v < 0.5 {
				return white
			}
			return red
		}
		// Spojené království: modrá, bílý a červený šikmý kříž, bílý a červený kříž (souřadnice 60 × 30)
		x, y := u*60, v*30
		switch {
		case math.Abs(x-30) < 3 || math.Abs(y-15) < 3:
			return color.RGBA{200, 16, 46, 255}
		case math.Abs(x-30) < 5 || math.Abs(y-15) < 5:
			return white
		}
		d1 := math.Abs(30*x-60*y) / 67.08
		d2 := math.Abs(30*x+60*y-1800) / 67.08
		switch {
		case d1 < 1.2 || d2 < 1.2:
			return color.RGBA{200, 16, 46, 255}
		case d1 < 3 || d2 < 3:
			return white
		}
		return color.RGBA{1, 33, 105, 255}
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	const ss = 4
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			var r, g, b float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					c := colorAt((float64(px)+(float64(sx)+0.5)/ss)/float64(w), (float64(py)+(float64(sy)+0.5)/ss)/float64(h))
					r, g, b = r+float64(c.R), g+float64(c.G), b+float64(c.B)
				}
			}
			c := color.RGBA{uint8(r / ss / ss), uint8(g / ss / ss), uint8(b / ss / ss), 255}
			if dim { // šedá a tmavší
				l := uint8((0.3*float64(c.R) + 0.59*float64(c.G) + 0.11*float64(c.B)) * 0.8)
				c = color.RGBA{l, l, l, 255}
			}
			img.SetRGBA(px, py, c)
		}
	}
	return img
}
