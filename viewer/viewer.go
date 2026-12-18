// Package viewer je ladicí prohlížeč dat hry: mapy, sprity, texty a hudba (spuštění s -debug, F12).
package viewer

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"inotia3/res"
)

// Velikost plochy prohlížeče – celé okno (nastaví Draw podle obrazovky).
var (
	screenW = 480
	screenH = 320
)

// Cursor – pozice myši v souřadnicích prohlížeče (aplikace ji přepočítá na zvětšené okno).
var Cursor = ebiten.CursorPosition

// Music přehrává hudbu hry.
type Music interface {
	PlayBGM(i int)
	StopBGM()
	Current() int
	Err() string
}

type mode interface {
	Update(viewer *Viewer) error
	Draw(viewer *Viewer, screen *ebiten.Image)
	Name() string
}

// Viewer přepíná mezi prohlížeči jednotlivých druhů dat.
type Viewer struct {
	res   *res.Res
	music Music
	back  func()
	modes []mode
	cur   int
}

// New vytvoří prohlížeč; back se zavolá při odchodu (Esc nebo F12).
func New(r *res.Res, music Music, back func()) *Viewer {
	return &Viewer{res: r, music: music, back: back,
		modes: []mode{&mapView{loaded: -1, showTop: true, showInfo: true, id: 2}, &animView{canvas: image.NewRGBA(image.Rect(0, 0, 200, 200))}, &textView{}, &musicView{}}}
}

// SetSize – velikost plochy (okno v logických bodech), než se poprvé vykreslí.
func SetSize(w, h int) { screenW, screenH = w, h }

// Update zpracuje vstup.
func (viewer *Viewer) Update() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeyF12) {
		viewer.back()
		return nil
	}
	for i := range viewer.modes {
		if inpututil.IsKeyJustPressed(ebiten.Key1 + ebiten.Key(i)) {
			viewer.cur = i
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		viewer.cur = (viewer.cur + 1) % len(viewer.modes)
	}
	return viewer.modes[viewer.cur].Update(viewer)
}

// Draw vykreslí aktuální prohlížeč a lištu karet.
func (viewer *Viewer) Draw(screen *ebiten.Image) {
	screenW, screenH = screen.Bounds().Dx(), screen.Bounds().Dy()
	viewer.modes[viewer.cur].Draw(viewer, screen)
	var tabs []string
	for i, m := range viewer.modes {
		s := fmt.Sprintf("%d %s", i+1, m.Name())
		if i == viewer.cur {
			s = "[" + s + "]"
		}
		tabs = append(tabs, s)
	}
	bar := ebiten.NewImage(screenW, 16)
	bar.Fill(color.RGBA{0, 0, 0, 170})
	screen.DrawImage(bar, nil)
	ebitenutil.DebugPrintAt(screen, strings.Join(tabs, "  ")+"   Esc = back", 4, 0)
}

func panel(screen *ebiten.Image, x, y, w, h int) {
	p := ebiten.NewImage(w, h)
	p.Fill(color.RGBA{0, 0, 0, 160})
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(x), float64(y))
	screen.DrawImage(p, op)
}

// keyRepeat – klávesa stisknutá nebo držená s opakováním (ladicí prohlížeč pracuje přímo s klávesami).
func keyRepeat(k ebiten.Key) bool {
	d := inpututil.KeyPressDuration(k)
	return d == 1 || (d > 20 && d%5 == 0)
}

type textView struct {
	top    int
	search string
	typing bool
}

func (view *textView) Name() string { return "Texts" }

func (view *textView) Update(viewer *Viewer) error {
	n := viewer.res.Text.Len()
	if view.typing {
		view.search += string(ebiten.AppendInputChars(nil))
		if keyRepeat(ebiten.KeyBackspace) && len(view.search) > 0 {
			view.search = view.search[:len(view.search)-1]
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
			view.typing = false
			q := strings.ToLower(view.search)
			for i := 1; i <= n; i++ {
				k := (view.top + i) % n
				if strings.Contains(strings.ToLower(viewer.res.Text.Get(k)), q) {
					view.top = k
					break
				}
			}
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			view.typing = false
		}
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeySlash) || inpututil.IsKeyJustPressed(ebiten.KeyF3) {
		view.typing, view.search = true, ""
	}
	if keyRepeat(ebiten.KeyDown) {
		view.top++
	}
	if keyRepeat(ebiten.KeyUp) {
		view.top--
	}
	if keyRepeat(ebiten.KeyRight) {
		view.top += 18
	}
	if keyRepeat(ebiten.KeyLeft) {
		view.top -= 18
	}
	_, wy := ebiten.Wheel()
	view.top -= int(wy * 3)
	view.top = max(0, min(view.top, n-1))
	return nil
}

func (view *textView) Draw(viewer *Viewer, screen *ebiten.Image) {
	screen.Fill(color.RGBA{24, 24, 40, 255})
	y := 20
	for i := view.top; i < viewer.res.Text.Len() && y < screenH-30; i++ {
		s := res.CleanText(viewer.res.Text.Get(i))
		if len(s) > 72 {
			s = s[:72] + "..."
		}
		ebitenutil.DebugPrintAt(screen, fmt.Sprintf("%5d %s", i, s), 4, y)
		y += 15
	}
	panel(screen, 0, screenH-18, screenW, 18)
	if view.typing {
		ebitenutil.DebugPrintAt(screen, "Search: "+view.search+"_  (Enter = find, Esc = cancel)", 4, screenH-16)
	} else {
		ebitenutil.DebugPrintAt(screen, fmt.Sprintf("%d texts  Up/Down/Left/Right/wheel = scroll  / = search", viewer.res.Text.Len()), 4, screenH-16)
	}
}

type musicView struct {
	sel int
}

func (view *musicView) Name() string { return "Music" }

func (view *musicView) Update(viewer *Viewer) error {
	n := len(res.BGMNames)
	if keyRepeat(ebiten.KeyDown) {
		view.sel = (view.sel + 1) % n
	}
	if keyRepeat(ebiten.KeyUp) {
		view.sel = (view.sel + n - 1) % n
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		viewer.music.PlayBGM(view.sel)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		viewer.music.StopBGM()
	}
	return nil
}

func (view *musicView) Draw(viewer *Viewer, screen *ebiten.Image) {
	screen.Fill(color.RGBA{30, 20, 36, 255})
	for i, n := range res.BGMNames {
		s := "  "
		if i == view.sel {
			s = "> "
		}
		if viewer.music.Current() == i {
			s += "(playing) "
		}
		ebitenutil.DebugPrintAt(screen, s+n, 20, 24+i*16)
	}
	if e := viewer.music.Err(); e != "" {
		ebitenutil.DebugPrintAt(screen, "Audio error: "+e, 20, screenH-40)
	}
	panel(screen, 0, screenH-18, screenW, 18)
	ebitenutil.DebugPrintAt(screen, "Up/Down = select  Enter = play  Space = stop", 4, screenH-16)
}
