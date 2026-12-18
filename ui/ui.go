// Package ui – kreslení rozhraní: výřezy z obrázků hry (X_DrawPartEx), písmo, panely.
package ui

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/colorm"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	"inotia3/input"
	"inotia3/res"
)

// Index obrázků rozhraní (gImgUI).
const (
	ImgUI       = 0
	ImgUI2      = 1
	ImgUI1      = 2
	ImgSkill    = 3
	ImgItem1    = 4
	ImgItem2    = 5
	ImgQuest    = 6
	ImgTitle    = 7
	ImgMainMenu = 8
)

// Zarovnání (GRPX_DrawPartEx a9).
const (
	AlignLeft   = 0
	AlignRight  = 1
	AlignCenter = 2
)

// UI – sdílené prostředky rozhraní.
type UI struct {
	Res     *res.Res
	images  map[int]*ebiten.Image
	icons   map[int]*iconImg
	atlases map[string]*Atlas
	reg     *text.GoTextFaceSource
	bold    *text.GoTextFaceSource
	title   *text.GoTextFaceSource
	faces   map[string]*ebiten.Image
	hi      map[string]*ebiten.Image // PartyIconHi podle velikosti okna (při změně se zahodí)
}

// titleFont – úzké velké písmo nadpisů a tlačítek ve stylu nápisů hlavního menu (Bebas Neue, licence OFL).
//
//go:embed fonts/BebasNeue-Regular.ttf
var titleFont []byte

func New(resources *res.Res) *UI {
	gui := &UI{Res: resources, images: map[int]*ebiten.Image{}}
	var err error
	if gui.reg, err = text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF)); err != nil {
		log.Fatal(err)
	}
	if gui.bold, err = text.NewGoTextFaceSource(bytes.NewReader(gobold.TTF)); err != nil {
		log.Fatal(err)
	}
	if gui.title, err = text.NewGoTextFaceSource(bytes.NewReader(titleFont)); err != nil {
		log.Fatal(err)
	}
	return gui
}

// Image vrátí obrázek rozhraní (IMGSYS_UnitLoad).
func (gui *UI) Image(i int) *ebiten.Image {
	if im, ok := gui.images[i]; ok {
		return im
	}
	var im *ebiten.Image
	if i >= 0 && i < len(res.UIImages) {
		if b, err := gui.Res.A.Get(res.UIImages[i]); err == nil {
			if img, err := png.Decode(bytes.NewReader(b)); err == nil {
				im = ebiten.NewImageFromImage(img)
			}
		}
	}
	gui.images[i] = im
	return im
}

// PartOpts – volitelné parametry kreslení výřezu.
type PartOpts struct {
	Align    int
	Alpha    float64 // 0 = neprůhledné; jinak 0–1 (míra průhlednosti, GRP alpha)
	Scale    float64 // 0 = 1
	Rotate   float64 // stupně, kolem bodu uchycení
	Additive bool    // blend 2 (zesvětlení)
}

// Piece vrátí výřez obrázku.
func Piece(img, piece int) (res.UIPiece, bool) {
	if img < 0 || img >= len(res.UIPieces) || piece < 0 || piece >= len(res.UIPieces[img]) {
		return res.UIPiece{}, false
	}
	return res.UIPieces[img][piece], true
}

// DrawPart – nakreslí výřez (X_DrawPartEx/GRPX_DrawPartEx) na (x, y) s posunem OX/OY a zarovnáním.
func (gui *UI) DrawPart(dst *ebiten.Image, img, piece, x, y int, o PartOpts) {
	p, ok := Piece(img, piece)
	if !ok {
		return
	}
	gui.DrawRegion(dst, img, p, x, y, o)
}

// DrawRegion – nakreslí libovolnou oblast obrázku rozhraní (i mimo tabulku výřezů).
func (gui *UI) DrawRegion(dst *ebiten.Image, img int, p res.UIPiece, x, y int, o PartOpts) {
	src := gui.Image(img)
	if src == nil {
		return
	}
	switch o.Align {
	case AlignRight:
		x -= p.W
	case AlignCenter:
		x -= p.W / 2
	}
	sub := src.SubImage(imageRect(p.X, p.Y, p.W, p.H)).(*ebiten.Image)
	op := &ebiten.DrawImageOptions{}
	sc := o.Scale
	if sc == 0 {
		sc = 1
	}
	// bod uchycení je (x, y); posun OX/OY, zvětšení i otočení se počítají vůči němu (SGL_DrawTexturePartEx)
	op.GeoM.Translate(float64(p.OX), float64(p.OY))
	if sc != 1 {
		op.GeoM.Scale(sc, sc)
	}
	if o.Rotate != 0 {
		op.GeoM.Rotate(o.Rotate * math.Pi / 180)
	}
	op.GeoM.Translate(float64(x), float64(y))
	if o.Alpha > 0 {
		op.ColorScale.ScaleAlpha(float32(1 - o.Alpha))
	}
	if o.Additive {
		op.Blend = ebiten.BlendLighter
	}
	op.Filter = ebiten.FilterLinear
	dst.DrawImage(sub, op)
}

// PartSize vrátí rozměry výřezu.
func PartSize(img, piece int) (int, int) {
	p, _ := Piece(img, piece)
	return p.W, p.H
}

// Text vykreslí řetězec. size v pixelech, align = AlignLeft/Right/Center, (x, y) = levý horní roh řádku.
func (gui *UI) Text(dst *ebiten.Image, s string, x, y int, size float64, c color.Color, align int, bold bool) {
	s = gui.Res.Text.UI(s) // překlad textu portu (texts_<jazyk>.tsv)
	if hasGlyph(s) {
		gui.textWithGlyphs(dst, s, x, y, size, c, align, bold, false)
		return
	}
	src := gui.reg
	if bold {
		src = gui.bold
	}
	f := &text.GoTextFace{Source: src, Size: size}
	op := &text.DrawOptions{}
	op.GeoM.Translate(float64(x), float64(y))
	op.ColorScale.ScaleWithColor(c)
	switch align {
	case AlignCenter:
		op.PrimaryAlign = text.AlignCenter
	case AlignRight:
		op.PrimaryAlign = text.AlignEnd
	}
	op.LineSpacing = size * 1.3
	text.Draw(dst, s, f, op)
}

// TextShadow – text se stínem (čitelnější přes grafiku).
func (gui *UI) TextShadow(dst *ebiten.Image, s string, x, y int, size float64, c color.Color, align int, bold bool) {
	if hasGlyph(s) { // stín jen pod písmeny, ikony tlačítek mají vlastní obrys
		gui.textWithGlyphs(dst, s, x+1, y+1, size, color.RGBA{0, 0, 0, 200}, align, bold, true)
	} else {
		gui.Text(dst, s, x+1, y+1, size, color.RGBA{0, 0, 0, 200}, align, bold)
	}
	gui.Text(dst, s, x, y, size, c, align, bold)
}

// TitleText – nápis písmem tlačítek a nadpisů (velká písmena, se stínem).
func (gui *UI) TitleText(dst *ebiten.Image, s string, x, y int, size float64, c color.Color, align int) {
	// Bebas Neue 2.000 má i č, ř, ě (latin-ext); tučné písmo jen pro znaky, které chybí
	f, _ := text.NewMultiFace(&text.GoTextFace{Source: gui.title, Size: size}, &text.GoTextFace{Source: gui.bold, Size: size * 0.8})
	s = gui.Res.Text.UI(s)
	for _, layer := range []struct {
		dx, dy int
		c      color.Color
	}{{1, 1, color.RGBA{0, 0, 0, 220}}, {0, 0, c}} {
		op := &text.DrawOptions{}
		op.GeoM.Translate(float64(x+layer.dx), float64(y+layer.dy))
		op.ColorScale.ScaleWithColor(layer.c)
		switch align {
		case AlignCenter:
			op.PrimaryAlign = text.AlignCenter
		case AlignRight:
			op.PrimaryAlign = text.AlignEnd
		}
		text.Draw(dst, strings.ToUpper(s), f, op)
	}
}

// Fit přizpůsobí text šířce: zmenší písmo (nejvýš na minSize) a když to nestačí, zkrátí ho „…“.
func (gui *UI) Fit(s string, width, size, minSize float64, bold bool) (string, float64) {
	s = gui.Res.Text.UI(s)
	for ; size > minSize && gui.Measure(s, size, bold) > width; size -= 0.5 {
	}
	if gui.Measure(s, size, bold) <= width {
		return s, size
	}
	r := []rune(s)
	for len(r) > 1 && gui.Measure(string(r)+"…", size, bold) > width {
		r = r[:len(r)-1]
	}
	return strings.TrimRight(string(r), " ") + "…", size
}

// Measure vrátí šířku řetězce.
func (gui *UI) Measure(s string, size float64, bold bool) float64 {
	s = gui.Res.Text.UI(s)
	if hasGlyph(s) {
		return gui.measureWithGlyphs(s, size, bold)
	}
	src := gui.reg
	if bold {
		src = gui.bold
	}
	w, _ := text.Measure(s, &text.GoTextFace{Source: src, Size: size}, size*1.3)
	return w
}

// Wrap zalomí text na danou šířku (podle slov; &N a &P z dat hry = nový řádek).
func (gui *UI) Wrap(s string, width float64, size float64) []string {
	var lines []string
	s = strings.NewReplacer("&P", "\n", "&N", "\n").Replace(gui.Res.Text.UI(s))
	var plain strings.Builder // bez barevných kódů $A–$Z
	for i := 0; i < len(s); i++ {
		if s[i] == '$' && i+1 < len(s) && s[i+1] >= 'A' && s[i+1] <= 'Z' {
			i++
			continue
		}
		plain.WriteByte(s[i])
	}
	for _, para := range strings.Split(plain.String(), "\n") {
		words := strings.Fields(para)
		line := ""
		for _, w := range words {
			t := w
			if line != "" {
				t = line + " " + w
			}
			if line != "" && gui.Measure(t, size, false) > width {
				lines = append(lines, line)
				line = w
			} else {
				line = t
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// RoundRect – TouchUIView_DrawRoundRect: poloprůhledný panel se zaobleným rámečkem.
func RoundRect(dst *ebiten.Image, x, y, w, h int) {
	FillRect(dst, x+2, y, w-4, h, color.RGBA{0, 0, 0, 150})
	FillRect(dst, x, y+2, 2, h-4, color.RGBA{0, 0, 0, 150})
	FillRect(dst, x+w-2, y+2, 2, h-4, color.RGBA{0, 0, 0, 150})
	StrokeRect(dst, Rect{X: x + 1, Y: y + 1, W: w - 2, H: h - 2}, Gold) // zlatý rámeček jako minimapa
}

// StrokeRect – jednopixelový rámeček obdélníku (kurzor).
func StrokeRect(dst *ebiten.Image, rect Rect, c color.Color) {
	FillRect(dst, rect.X, rect.Y, rect.W, 1, c)
	FillRect(dst, rect.X, rect.Y+rect.H-1, rect.W, 1, c)
	FillRect(dst, rect.X, rect.Y, 1, rect.H, c)
	FillRect(dst, rect.X+rect.W-1, rect.Y, 1, rect.H, c)
}

// FillRect – vyplněný obdélník (může být průhledný).
// Kreslí se roztaženým bílým pixelem – jde do jedné dávky s ostatními obrázky (vector by kreslil přes šablonu).
func FillRect(dst *ebiten.Image, x, y, w, h int, c color.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	if whitePixel == nil {
		im := ebiten.NewImage(3, 3)
		im.Fill(color.White)
		whitePixel = im.SubImage(image.Rect(1, 1, 2, 2)).(*ebiten.Image)
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(float64(w), float64(h))
	op.GeoM.Translate(float64(x), float64(y))
	op.ColorScale.ScaleWithColor(c)
	dst.DrawImage(whitePixel, op)
}

var whitePixel *ebiten.Image

// Pomocné barvy.
var (
	White  = color.RGBA{255, 255, 255, 255}
	Gray   = color.RGBA{170, 170, 170, 255}
	Yellow = color.RGBA{255, 230, 120, 255}
	Red    = color.RGBA{220, 70, 60, 255}
	Gold   = color.NRGBA{230, 200, 120, 255} // okraj portrétů a minimapy
)

// ItemIcon – ikona předmětu ze i_item.dat (ITEMDATA_Draw / SPR_Draw skupiny 8); vrací obrázek a posun.
func (gui *UI) ItemIcon(sprite int) (*ebiten.Image, int, int) {
	if gui.icons == nil {
		gui.icons = map[int]*iconImg{}
	}
	if ic, ok := gui.icons[sprite]; ok {
		return ic.img, ic.ox, ic.oy
	}
	ic := &iconImg{}
	if pack, err := gui.Res.Pack("i_item.dat"); err == nil {
		if rgba, spr, err := gui.Res.SpriteImage(pack, sprite, nil); err == nil {
			ic.img, ic.ox, ic.oy = ebiten.NewImageFromImage(rgba), spr.OX, spr.OY
		}
	}
	gui.icons[sprite] = ic
	return ic.img, ic.ox, ic.oy
}

type iconImg struct {
	img    *ebiten.Image
	ox, oy int
}

// DrawIcon nakreslí ikonu předmětu do políčka 16×16 s levým horním rohem (x, y).
func (gui *UI) DrawIcon(dst *ebiten.Image, sprite, x, y int, scale float64, alpha float32) {
	gui.DrawIconEx(dst, sprite, x, y, scale, alpha, false)
}

// DrawIconEx – ikona předmětu v menu (ITEM_DrawEx2): obrázek 32 × 32 z Item1.png (ikony 0–224) nebo
// Item2.png (225+), mřížka 15 sloupců po 33 px; vykreslí se do čtverce 16*scale s levým horním rohem (x, y).
// gray = černobílá (nedostupná).
func (gui *UI) DrawIconEx(dst *ebiten.Image, sprite, x, y int, scale float64, alpha float32, gray bool) {
	if scale == 0 {
		scale = 1
	}
	gui.DrawItemIcon(dst, sprite, float64(x), float64(y), 16*scale, alpha, gray)
}

// DrawItemIcon – ikona předmětu z Item1/Item2.png do čtverce size × size.
func (gui *UI) DrawItemIcon(dst *ebiten.Image, icon int, x, y, size float64, alpha float32, gray bool) {
	if icon < 0 {
		return
	}
	atlas := ImgItem1
	if icon > 224 {
		atlas, icon = ImgItem2, icon-225
	}
	img := gui.Image(atlas)
	if img == nil {
		gui.drawSpriteIcon(dst, icon, int(x), int(y), size/16, alpha, gray)
		return
	}
	sx, sy := icon%15*33+1, icon/15*33+1
	sub := img.SubImage(image.Rect(sx, sy, sx+32, sy+32)).(*ebiten.Image)
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(size/32, size/32)
	op.GeoM.Translate(x, y)
	if gray {
		drawGray(dst, sub, &op.GeoM, max(alpha, 0.01))
		return
	}
	if alpha > 0 && alpha < 1 {
		op.ColorScale.ScaleAlpha(alpha)
	}
	dst.DrawImage(sub, op)
}

// drawSpriteIcon – malá ikona z i_item.dat (ITEM_DrawEx, předměty na zemi); záloha bez Item1.png.
func (gui *UI) drawSpriteIcon(dst *ebiten.Image, sprite, x, y int, scale float64, alpha float32, gray bool) {
	im, ox, oy := gui.ItemIcon(sprite)
	if im == nil {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(-ox), float64(-oy))
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(float64(x), float64(y))
	if gray {
		drawGray(dst, im, &op.GeoM, max(alpha, 0.01))
		return
	}
	if alpha > 0 && alpha < 1 {
		op.ColorScale.ScaleAlpha(alpha)
	}
	dst.DrawImage(im, op)
}

// SkillIcon – ikona dovednosti ze skillicon.png (IMGSYS skupina 3; SKILLUI_DrawItemAsSkillInfo):
// ikona idx (ACTDATA+9) je výřez 38×38 na ((idx&7)*39+1, (idx>>3)*39). size = výsledná velikost.
func (gui *UI) SkillIcon(dst *ebiten.Image, idx int, x, y, size float64, alpha float32) {
	gui.SkillIconEx(dst, idx, x, y, size, alpha, false)
}

// SkillIconEx – ikona dovednosti, gray = černobílá (nedostupná).
func (gui *UI) SkillIconEx(dst *ebiten.Image, idx int, x, y, size float64, alpha float32, gray bool) {
	src := gui.Image(3)
	if src == nil || idx < 0 {
		return
	}
	sx, sy := (idx&7)*39+1, (idx>>3)*39
	if sy+38 > src.Bounds().Dy() {
		return
	}
	sub := src.SubImage(imageRect(sx, sy, 38, 38)).(*ebiten.Image)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(size/38, size/38)
	op.GeoM.Translate(x, y)
	op.Filter = ebiten.FilterLinear
	if gray {
		drawGray(dst, sub, &op.GeoM, alpha)
		return
	}
	if alpha < 1 {
		op.ColorScale.ScaleAlpha(alpha)
	}
	dst.DrawImage(sub, op)
}

// drawGray nakreslí obrázek černobíle a ztmaveně.
func drawGray(dst, src *ebiten.Image, geo *ebiten.GeoM, alpha float32) {
	var cm colorm.ColorM
	cm.ChangeHSV(0, 0, 0.7)
	cm.Scale(1, 1, 1, float64(alpha))
	op := &colorm.DrawImageOptions{GeoM: *geo, Filter: ebiten.FilterLinear}
	colorm.DrawImage(dst, src, cm, op)
}

// GamepadIcon nakreslí ikonu připojeného ovladače na panelu (levý dolní roh obrazovky), 18 × 11 px.
func GamepadIcon(dst *ebiten.Image, x, y int) {
	if gamepadIcon == nil { // vektory jen jednou do obrázku
		gamepadIcon = ebiten.NewImage(24, 18)
		drawGamepadIcon(gamepadIcon, 0, 0)
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(x), float64(y))
	dst.DrawImage(gamepadIcon, op)
}

var gamepadIcon *ebiten.Image

func drawGamepadIcon(dst *ebiten.Image, x, y int) {
	fx, fy := float32(x)+11, float32(y)+10
	body := color.RGBA{255, 230, 120, 255}
	dark := color.RGBA{60, 50, 30, 255}
	// tělo s držadly
	vector.DrawFilledRect(dst, fx-5, fy-4, 10, 7, body, true)
	vector.DrawFilledCircle(dst, fx-5, fy, 4, body, true)
	vector.DrawFilledCircle(dst, fx+5, fy, 4, body, true)
	vector.DrawFilledCircle(dst, fx-6, fy+3, 3, body, true)
	vector.DrawFilledCircle(dst, fx+6, fy+3, 3, body, true)
	// kříž a tlačítka
	vector.DrawFilledRect(dst, fx-7.5, fy-0.75, 4.5, 1.5, dark, false)
	vector.DrawFilledRect(dst, fx-6, fy-2.25, 1.5, 4.5, dark, false)
	vector.DrawFilledCircle(dst, fx+5, fy-1.6, 0.9, dark, true)
	vector.DrawFilledCircle(dst, fx+5, fy+1.6, 0.9, dark, true)
	vector.DrawFilledCircle(dst, fx+3.4, fy, 0.9, dark, true)
	vector.DrawFilledCircle(dst, fx+6.6, fy, 0.9, dark, true)
}

// Ikony mincí (IMGSYS_GetLoc(6, 88–90)): zlatá, stříbrná, měděná.
const (
	pieceGold   = 88
	pieceSilver = 89
	pieceCopper = 90
)

// MoneyWidth vrátí šířku částky vykreslené DrawMoney.
func (gui *UI) MoneyWidth(money int, size float64, bold bool) int {
	w := 0
	for _, part := range moneyParts(money) {
		iw, _ := PartSize(ImgQuest, part[1])
		w += int(gui.Measure(itoa(part[0]), size, bold)) + 2 + iw + 3
	}
	return max(w-3, 0)
}

// DrawMoney nakreslí částku jako čísla s ikonami mincí (DrawMoney); nulové mince vynechá.
func (gui *UI) DrawMoney(dst *ebiten.Image, money, x, y int, size float64, c color.Color, align int, bold bool) {
	switch align {
	case AlignRight:
		x -= gui.MoneyWidth(money, size, bold)
	case AlignCenter:
		x -= gui.MoneyWidth(money, size, bold) / 2
	}
	for _, part := range moneyParts(money) {
		s := itoa(part[0])
		gui.Text(dst, s, x, y, size, c, AlignLeft, bold)
		x += int(gui.Measure(s, size, bold)) + 2
		iw, ih := PartSize(ImgQuest, part[1])
		gui.DrawPart(dst, ImgQuest, part[1], x, y+int(size)/2+1-ih/2, PartOpts{})
		x += iw + 3
	}
}

// moneyParts rozdělí částku na (počet, ikona); nulové mince vynechá, nula = 0 měďáků.
func moneyParts(money int) [][2]int {
	var out [][2]int
	for _, p := range [][2]int{{money / 10000, pieceGold}, {money / 100 % 100, pieceSilver}, {money % 100, pieceCopper}} {
		if p[0] > 0 {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		out = append(out, [2]int{0, pieceCopper})
	}
	return out
}

// PortraitIcon vrátí kulatý výřez obličeje z portrétu (soubor file, výřez piece) o průměru size;
// výsledek se drží v cache.
func (gui *UI) PortraitIcon(file, piece, size int) *ebiten.Image {
	key := fmt.Sprintf("face%d/%d/%d", file, piece, size)
	if img, ok := gui.faces[key]; ok {
		return img
	}
	if gui.faces == nil {
		gui.faces = map[string]*ebiten.Image{}
	}
	atlas := gui.Atlas(fmt.Sprintf("portrait%d", file))
	if atlas.Img == nil || piece < 0 || piece >= len(atlas.Pieces) {
		gui.faces[key] = nil
		return nil
	}
	p := atlas.Pieces[piece]
	// obličej je v horní třetině portrétu, mírně vlevo od středu
	cx, cy, r := float64(p.W)*0.4, float64(p.H)*0.35, float64(p.W)*0.27
	img := ebiten.NewImage(size, size)
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-(cx - r), -(cy - r))
	op.GeoM.Scale(float64(size)/(2*r), float64(size)/(2*r))
	img.DrawImage(atlas.Img.SubImage(imageRect(p.X, p.Y, p.W, p.H)).(*ebiten.Image), op)
	mask := ebiten.NewImage(size, size)
	vector.DrawFilledCircle(mask, float32(size)/2, float32(size)/2, float32(size)/2, color.White, true)
	img.DrawImage(mask, &ebiten.DrawImageOptions{Blend: ebiten.BlendDestinationIn})
	gui.faces[key] = img
	return img
}

// BuffIconPiece – výřez 9×9 ikony buffu ve skillicon.png (UI_DrawBuffInfo).
func BuffIconPiece(icon int) res.UIPiece {
	return res.UIPiece{X: icon&7*10 + 80*(icon>>5) + 73, Y: (icon>>3&3)*10 + 470, W: 9, H: 9}
}

// PartyIcon vrátí kulatou ikonu postavy (UI_CharacterDraw_Icon: skillicon.png, sloupce po 41 px,
// řádky po 46 px; mrtvá postava v hnědém odstínu o dva sloupce vpravo) o průměru size.
func (gui *UI) PartyIcon(icon int, dead bool, size int) *ebiten.Image {
	if icon < 0 || icon >= 20 {
		return nil
	}
	key := fmt.Sprintf("party%d/%v/%d", icon, dead, size)
	if img, ok := gui.faces[key]; ok {
		return img
	}
	if gui.faces == nil {
		gui.faces = map[string]*ebiten.Image{}
	}
	src := gui.Image(3)
	if src == nil {
		return nil
	}
	x, y := icon/10*41+323, icon%10*46+2
	if dead {
		x += 82
	}
	const r = 19.0 // kruh uvnitř výřezu 40×45, obličej nahoře
	img := ebiten.NewImage(size, size)
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-(20 - r), -(21 - r))
	op.GeoM.Scale(float64(size)/(2*r), float64(size)/(2*r))
	img.DrawImage(src.SubImage(imageRect(x, y, 40, 45)).(*ebiten.Image), op)
	mask := ebiten.NewImage(size, size)
	vector.DrawFilledCircle(mask, float32(size)/2, float32(size)/2, float32(size)/2, color.White, true)
	img.DrawImage(mask, &ebiten.DrawImageOptions{Blend: ebiten.BlendDestinationIn})
	gui.faces[key] = img
	return img
}

// PartyIconHi – portrét i s tmavým kruhem a zlatým okrajem v rozlišení okna: obraz px × px odpovídá
// logickému čtverci size + 4 (kreslí se až na výsledný obraz, takže není kostičkovaný). Výřez se
// zvětší 4× algoritmem Scale2x (hrany zůstanou ostré, schody zmizí) a pak plynule zmenší.
func (gui *UI) PartyIconHi(icon int, dead bool, size, px int) *ebiten.Image {
	if icon < 0 || icon >= 20 || px <= 0 {
		return nil
	}
	key := fmt.Sprintf("%d/%v/%d/%d", icon, dead, size, px)
	if img, ok := gui.hi[key]; ok {
		return img
	}
	if gui.faces == nil {
		gui.faces = map[string]*ebiten.Image{}
	}
	if gui.hi == nil || len(gui.hi) > 48 { // tažení okna: staré velikosti pryč
		for _, img := range gui.hi {
			img.Deallocate()
		}
		gui.hi = map[string]*ebiten.Image{}
	}
	big, ok := gui.faces[fmt.Sprintf("x4/%d/%v", icon, dead)]
	if !ok {
		b, err := gui.Res.A.Get(res.UIImages[3])
		if err != nil {
			return nil
		}
		src, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			return nil
		}
		x, y := icon/10*41+323, icon%10*46+2
		if dead {
			x += 82
		}
		crop := image.NewRGBA(image.Rect(0, 0, 40, 45))
		for j := 0; j < 45; j++ {
			for i := 0; i < 40; i++ {
				crop.Set(i, j, src.At(x+i, y+j))
			}
		}
		big = ebiten.NewImageFromImage(scale2x(scale2x(crop)))
		gui.faces[fmt.Sprintf("x4/%d/%v", icon, dead)] = big
	}
	k := float64(px) / float64(size+4) // pixelů okna na logický pixel
	c, r := float32(px)/2, float32(k)*float32(size)/2
	img := ebiten.NewImage(px, px)
	vector.DrawFilledCircle(img, c, c, r+float32(k), color.NRGBA{0, 0, 0, 170}, true)
	face := ebiten.NewImage(px, px)
	const fr = 19.0 * 4 // kruh obličeje ve 4× zvětšeném výřezu, střed (80, 84)
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-(80 - fr), -(84 - fr))
	op.GeoM.Scale(float64(r)/fr, float64(r)/fr)
	op.GeoM.Translate(float64(c-r), float64(c-r))
	face.DrawImage(big, op)
	mask := ebiten.NewImage(px, px)
	vector.DrawFilledCircle(mask, c, c, r, color.White, true)
	face.DrawImage(mask, &ebiten.DrawImageOptions{Blend: ebiten.BlendDestinationIn})
	img.DrawImage(face, nil)
	face.Deallocate()
	mask.Deallocate()
	vector.StrokeCircle(img, c, c, r+float32(k)*0.5, float32(k)*1.2, Gold, true)
	gui.hi[key] = img
	return img
}

// scale2x – zvětšení 2× (EPX): rohy pixelu převezmou barvu sousedů, kde na sebe navazují.
func scale2x(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w*2, h*2))
	at := func(x, y int) color.RGBA {
		return src.RGBAAt(min(max(x, 0), w-1), min(max(y, 0), h-1))
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p, a, bb, cc, d := at(x, y), at(x, y-1), at(x+1, y), at(x-1, y), at(x, y+1)
			e0, e1, e2, e3 := p, p, p, p
			if cc == a && cc != d && a != bb {
				e0 = a
			}
			if a == bb && a != cc && bb != d {
				e1 = bb
			}
			if d == cc && d != bb && cc != a {
				e2 = cc
			}
			if bb == d && bb != a && d != cc {
				e3 = d
			}
			dst.SetRGBA(2*x, 2*y, e0)
			dst.SetRGBA(2*x+1, 2*y, e1)
			dst.SetRGBA(2*x, 2*y+1, e2)
			dst.SetRGBA(2*x+1, 2*y+1, e3)
		}
	}
	return dst
}

// FadeBand – tmavý pruh bez okraje, ke stranám slábne (podklad nápisů přes hru).
func FadeBand(dst *ebiten.Image, cx, y, w, h int) { FadeBandAlpha(dst, cx, y, w, h, 1) }

// FadeBandAlpha – FadeBand s celkovým krytím alpha (0–1).
func FadeBandAlpha(dst *ebiten.Image, cx, y, w, h int, alpha float32) {
	const steps = 12
	for i := 0; i < steps; i++ {
		bw := w * (steps - i) / steps
		FillRect(dst, cx-bw/2, y, bw, h, color.NRGBA{0, 0, 0, uint8(22 * alpha)})
	}
}

// Ocásek bubliny (DrawSpeechBubble a4).
const (
	TailUp   = 0
	TailDown = 1
	TailNone = 2
)

// DrawSpeechBubble – bublina (DrawSpeechBubble, INSTANTMSG typ 2, MAPITEMSYSTEM_DrawMsg): bílá výplň 80 %,
// okraje a rohy z UI1.png (výřezy 55–58 rohy, 60 hrana otáčená po 90°) a ocásek 59 dolů/nahoru na pozici tailX.
func (gui *UI) DrawSpeechBubble(dst *ebiten.Image, x, y, w, h, tail, tailX int) {
	img := gui.Image(ImgUI1)
	if img == nil {
		FillRect(dst, x, y, w, h, color.NRGBA{255, 255, 255, 204})
		return
	}
	FillRect(dst, x, y, w, h, color.NRGBA{255, 255, 255, 204})
	edge, _ := Piece(ImgUI1, 60)
	src := img.SubImage(image.Rect(edge.X, edge.Y, edge.X+edge.W, edge.Y+edge.H)).(*ebiten.Image)
	// hrana délky n s otočením rot (0 nahoře, 90 vpravo, 180 dole, 270 vlevo)
	side := func(n int, rot float64, tx, ty float64) {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale(float64(n)/float64(edge.W), 1)
		op.GeoM.Rotate(rot * math.Pi / 180)
		op.GeoM.Translate(tx, ty)
		dst.DrawImage(src, op)
	}
	fx, fy, fw, fh, eh := float64(x), float64(y), float64(w), float64(h), float64(edge.H)
	side(w, 0, fx, fy-eh)
	side(w, 180, fx+fw, fy+fh+eh)
	side(h, 90, fx+fw+eh, fy)
	side(h, 270, fx-eh, fy+fh)
	corner := func(piece, px, py int) {
		if p, ok := Piece(ImgUI1, piece); ok {
			gui.DrawRegion(dst, ImgUI1, p, px, py, PartOpts{})
		}
	}
	corner(55, x-7, y-7)
	corner(56, x+w, y-7)
	corner(57, x-7, y+h)
	corner(58, x+w, y+h)
	piece, ok := Piece(ImgUI1, 59) // ocásek bez horních 4 řádků
	if !ok || tail == TailNone {
		return
	}
	piece.Y, piece.H = piece.Y+4, piece.H-4
	if tail == TailDown {
		gui.DrawRegion(dst, ImgUI1, piece, x+tailX-7, y+h+4, PartOpts{})
		return
	}
	// nahoru: otočený o 180° kolem bodu (x+tailX+7, y−4)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Rotate(math.Pi)
	op.GeoM.Translate(float64(x+tailX+7), float64(y-4))
	dst.DrawImage(img.SubImage(image.Rect(piece.X, piece.Y, piece.X+piece.W, piece.Y+piece.H)).(*ebiten.Image), op)
}

func imageRect(x, y, w, h int) image.Rectangle { return image.Rect(x, y, x+w, y+h) }

// Rect – klikatelná oblast.
type Rect struct{ X, Y, W, H int }

// Inflate – obdélník zvětšený o dx vlevo i vpravo a dy nahoře i dole (větší plocha pro klik).
func (rect Rect) Inflate(dx, dy int) Rect {
	return Rect{X: rect.X - dx, Y: rect.Y - dy, W: rect.W + 2*dx, H: rect.H + 2*dy}
}

func (rect Rect) Contains(x, y int) bool {
	return x >= rect.X && y >= rect.Y && x < rect.X+rect.W && y < rect.Y+rect.H
}

func itoa(n int) string { return strconv.Itoa(n) }

// Ikony tlačítek ovladače v textu: znak U+E000 + číslo ikony (input.Glyph). Ikony jsou malé pixelové
// obrázky 16 × 16 (ramenní tlačítka se žlutou výplní), kreslí se zvětšené bez vyhlazení na výšku písma.

const (
	GlyphBase   = 0xE000
	glyphPixels = input.GlyphPixels
)

func isGlyph(r rune) bool { return r >= GlyphBase && r < GlyphBase+input.GlyphCount }

func hasGlyph(s string) bool {
	for _, r := range s {
		if isGlyph(r) {
			return true
		}
	}
	return false
}

var glyphCache = map[int]*ebiten.Image{}

// glyphSize – výška ikony pro velikost písma: celé násobky 16 bodů, aby pixely zůstaly ostré.
func glyphSize(size float64) float64 {
	return float64(glyphPixels * max(1, int(size*1.25/glyphPixels+0.5)))
}

// splitGlyphs rozdělí řádek na text a ikony.
func splitGlyphs(s string) (parts []string) {
	var b strings.Builder
	for _, r := range s {
		if isGlyph(r) {
			if b.Len() > 0 {
				parts = append(parts, b.String())
				b.Reset()
			}
			parts = append(parts, string(r))
			continue
		}
		b.WriteRune(r)
	}
	if b.Len() > 0 {
		parts = append(parts, b.String())
	}
	return parts
}

func (gui *UI) measureWithGlyphs(s string, size float64, bold bool) float64 {
	widest := 0.0
	for _, line := range strings.Split(s, "\n") {
		w := 0.0
		for _, part := range splitGlyphs(line) {
			if r := []rune(part); len(r) == 1 && isGlyph(r[0]) {
				w += glyphSize(size) + 2
				continue
			}
			w += gui.Measure(part, size, bold)
		}
		widest = max(widest, w)
	}
	return widest
}

func (gui *UI) textWithGlyphs(dst *ebiten.Image, s string, x, y int, size float64, c color.Color, align int, bold, skipGlyphs bool) {
	_, _, _, a := c.RGBA()
	alpha := float32(a) / 0xffff
	for li, line := range strings.Split(s, "\n") {
		w := gui.measureWithGlyphs(line, size, bold)
		cx := float64(x)
		switch align {
		case AlignCenter:
			cx -= w / 2
		case AlignRight:
			cx -= w
		}
		ly := float64(y) + float64(li)*size*1.3
		for _, part := range splitGlyphs(line) {
			if r := []rune(part); len(r) == 1 && isGlyph(r[0]) {
				gs := glyphSize(size)
				if skipGlyphs {
					cx += gs + 2
					continue
				}
				img := glyphImage(int(r[0] - GlyphBase))
				op := &ebiten.DrawImageOptions{}
				op.GeoM.Scale(gs/glyphPixels, gs/glyphPixels)
				op.GeoM.Translate(float64(int(cx+1)), float64(int(ly+size*0.62-gs/2)))
				op.ColorScale.ScaleAlpha(alpha)
				dst.DrawImage(img, op)
				cx += gs + 2
				continue
			}
			gui.Text(dst, part, int(cx), int(ly), size, c, AlignLeft, bold)
			cx += gui.Measure(part, size, bold)
		}
	}
}

// DrawGlyph nakreslí ikonu tlačítka (číslo z input.Glyph bez GlyphBase) o výšce h.
func DrawGlyph(dst *ebiten.Image, id int, x, y int, h float64) {
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(h/glyphPixels, h/glyphPixels)
	op.GeoM.Translate(float64(x), float64(y))
	dst.DrawImage(glyphImage(id), op)
}

func glyphImage(id int) *ebiten.Image {
	if img, ok := glyphCache[id]; ok {
		return img
	}
	img := ebiten.NewImageFromImage(input.GlyphRGBA(id))
	glyphCache[id] = img
	return img
}
