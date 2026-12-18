package viewer

import (
	"fmt"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"inotia3/res"
)

type animView struct {
	pack    int
	anim    int
	step    int
	tick    int
	flip    bool
	costume int
	paused  bool
	canvas  *image.RGBA
	img     *ebiten.Image
}

func (view *animView) Name() string { return "Sprites" }

func (view *animView) Update(viewer *Viewer) error {
	groups := res.SpriteGroups
	if keyRepeat(ebiten.KeyUp) {
		view.pack = (view.pack + len(groups) - 1) % len(groups)
		view.anim, view.step = 0, 0
	}
	if keyRepeat(ebiten.KeyDown) {
		view.pack = (view.pack + 1) % len(groups)
		view.anim, view.step = 0, 0
	}
	pack, err := viewer.res.Pack(groups[view.pack])
	if err != nil {
		return nil
	}
	n := pack.Counts[res.ItemAnimation]
	if n == 0 {
		n = 1
	}
	if keyRepeat(ebiten.KeyRight) {
		view.anim = (view.anim + 1) % n
		view.step = 0
	}
	if keyRepeat(ebiten.KeyLeft) {
		view.anim = (view.anim + n - 1) % n
		view.step = 0
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF) {
		view.flip = !view.flip
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyC) {
		view.costume++
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyX) && view.costume > 0 {
		view.costume--
	}
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		view.paused = !view.paused
	}
	if !view.paused {
		view.tick++
		if view.tick%6 == 0 {
			view.step++
		}
	}
	return nil
}

func (view *animView) Draw(viewer *Viewer, screen *ebiten.Image) {
	screen.Fill(color.RGBA{58, 92, 62, 255})
	name := res.SpriteGroups[view.pack]
	pack, err := viewer.res.Pack(name)
	if err != nil {
		ebitenutil.DebugPrintAt(screen, err.Error(), 4, 30)
		return
	}
	for i := range view.canvas.Pix {
		view.canvas.Pix[i] = 0
	}
	info := ""
	if pack.Counts[res.ItemAnimation] > 0 {
		id := pack.Base[res.ItemAnimation] + view.anim
		an, _ := pack.Animation(id)
		frames := 0
		if an != nil {
			frames = len(an.Frames)
		}
		c := view.costume
		viewer.res.DrawAnimFrame(view.canvas, pack, id, view.step, 100, 105, view.flip, func(slot int) int { return c }, nil)
		info = fmt.Sprintf("%s  animation %d/%d  frame %d/%d", name, view.anim, pack.Counts[res.ItemAnimation]-1, view.step%max(frames, 1), frames)
	} else {
		// balík bez animací (předměty): zobraz sprity
		id := view.anim % max(pack.Counts[res.ItemSprite], 1)
		img, sprite, err := viewer.res.SpriteImage(pack, id, nil)
		if err == nil {
			res.DrawImage(view.canvas, img, sprite.OX, sprite.OY, 100, 100, res.DrawOpts{FlipH: view.flip})
		}
		info = fmt.Sprintf("%s  sprite %d/%d", name, id, pack.Counts[res.ItemSprite]-1)
	}
	if view.img == nil {
		view.img = ebiten.NewImage(200, 200)
	}
	view.img.WritePixels(view.canvas.Pix)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(2, 2)
	op.GeoM.Translate(float64(screenW/2-200), 10)
	screen.DrawImage(view.img, op)
	panel(screen, 0, screenH-44, screenW, 44)
	ebitenutil.DebugPrintAt(screen, info+fmt.Sprintf("  costume %d", view.costume), 4, screenH-42)
	ebitenutil.DebugPrintAt(screen, "Up/Down = pack  Left/Right = animation  F = flip\nC/X = costume variant  Space = pause", 4, screenH-28)
}

type mapView struct {
	id       int
	loaded   int
	ground   *ebiten.Image
	top      *ebiten.Image
	m        *res.Map
	camX     float64
	camY     float64
	dragX    int
	dragY    int
	dragging bool
	showTop  bool
	showInfo bool
	name     string
	err      string
}

func (view *mapView) Name() string { return "Maps" }

func (view *mapView) load(viewer *Viewer) {
	view.loaded = view.id
	layers, err := viewer.res.RenderMap(view.id, true)
	if layers == nil {
		view.err = fmt.Sprint(err)
		view.ground, view.top, view.m = nil, nil, nil
		return
	}
	view.err = ""
	if err != nil {
		view.err = err.Error()
	}
	view.m = layers.Map
	view.ground = ebiten.NewImageFromImage(layers.Ground)
	view.top = ebiten.NewImageFromImage(layers.Top)
	view.name = viewer.res.MapName(view.id)
	view.camX = float64(layers.Map.W*res.TileSize-screenW) / 2
	view.camY = float64(layers.Map.H*res.TileSize-screenH) / 2
	// hudba mapy (MAPINFO +8 = BGM, -1 = ticho)
	if bgm := viewer.res.Game.T("MAPINFO").S8(view.id, 8); bgm >= 0 {
		viewer.music.PlayBGM(bgm)
	}
}

func (view *mapView) Update(viewer *Viewer) error {
	n := viewer.res.Maps.Len()
	if keyRepeat(ebiten.KeyPeriod) || keyRepeat(ebiten.KeyN) {
		view.id = (view.id + 1) % n
	}
	if keyRepeat(ebiten.KeyComma) || keyRepeat(ebiten.KeyP) {
		view.id = (view.id + n - 1) % n
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyT) {
		view.showTop = !view.showTop
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyI) {
		view.showInfo = !view.showInfo
	}
	if view.loaded != view.id {
		view.load(viewer)
	}
	sp := 4.0
	if ebiten.IsKeyPressed(ebiten.KeyShift) {
		sp = 12
	}
	if ebiten.IsKeyPressed(ebiten.KeyLeft) || ebiten.IsKeyPressed(ebiten.KeyA) {
		view.camX -= sp
	}
	if ebiten.IsKeyPressed(ebiten.KeyRight) || ebiten.IsKeyPressed(ebiten.KeyD) {
		view.camX += sp
	}
	if ebiten.IsKeyPressed(ebiten.KeyUp) || ebiten.IsKeyPressed(ebiten.KeyW) {
		view.camY -= sp
	}
	if ebiten.IsKeyPressed(ebiten.KeyDown) || ebiten.IsKeyPressed(ebiten.KeyS) {
		view.camY += sp
	}
	mx, my := Cursor()
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		if view.dragging {
			view.camX -= float64(mx - view.dragX)
			view.camY -= float64(my - view.dragY)
		}
		view.dragging = true
		view.dragX, view.dragY = mx, my
	} else {
		view.dragging = false
	}
	if view.m != nil {
		maxX := float64(view.m.W*res.TileSize - screenW)
		maxY := float64(view.m.H*res.TileSize - screenH)
		view.camX = max(min(0, maxX/2), min(view.camX, max(0, maxX)))
		view.camY = max(min(0, maxY/2), min(view.camY, max(0, maxY)))
	}
	return nil
}

func (view *mapView) Draw(viewer *Viewer, screen *ebiten.Image) {
	screen.Fill(color.Black)
	if view.ground != nil {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(-float64(int(view.camX)), -float64(int(view.camY)))
		screen.DrawImage(view.ground, op)
		if view.showTop {
			screen.DrawImage(view.top, op)
		}
	}
	if view.showInfo {
		panel(screen, 0, screenH-44, screenW, 44)
		info := fmt.Sprintf("Map %d/%d: %s", view.id, viewer.res.Maps.Len()-1, view.name)
		if view.m != nil {
			info += fmt.Sprintf("  (%dx%d tiles, %d exits)", view.m.W, view.m.H, len(view.m.Links))
		}
		if view.err != "" {
			info += "  ! " + view.err
		}
		ebitenutil.DebugPrintAt(screen, info, 4, screenH-42)
		ebitenutil.DebugPrintAt(screen, ",/. = map  arrows/WASD/mouse = scroll\nT = top layer  I = info", 4, screenH-28)
	}
}
