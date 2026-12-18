// Package app je aplikace Ebitengine: hlavní smyčka, scény (úvod, menu, hra), nabídky a okna,
// nastavení a zvuk.
package app

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"inotia3/device"
	"inotia3/game"
	"inotia3/input"
	"inotia3/res"
	"inotia3/ui"
	"inotia3/viewer"
)

const (
	ScreenW = 480
	ScreenH = 320
	// Ebitengine běží na 60 tps, herní tick je 66 ms ≈ každé 4 snímky.
	ticksPerGameTick = 4
)

// debugMode zapíná ladicí nástroje (spuštění s -debug).
var debugMode bool

// Scene – jedna obrazovka (STATE_*).
type Scene interface {
	Update(app *App) error
	Draw(app *App, screen *ebiten.Image)
}

// App – hlavní objekt aplikace.
type App struct {
	settings   Settings
	langLoaded string   // jazyk načtený do textů (Settings.Language)
	discord    *discord // Rich Presence (nil = vypnuto)
	Res        *res.Res
	UI         *ui.UI
	audio      *Audio
	scene      Scene
	next       Scene
	err        string
	shot       *autoShot
	hiFaces    []hiFace      // portréty HUD k překreslení v rozlišení okna (DrawFinalScreen)
	hiPlus     []hiPlus      // nápis SKILL+ přes portrét (kreslí se po něm)
	black      *ebiten.Image // černý pixel na okraje okna mimo UI (DrawFinalScreen)
	worldLayer *ebiten.Image // svět v rozlišení WorldW × WorldH pod UI (jen UI size ≠ Auto), jinak nil

	apkVersion string // versionName z APK (verze v rohu menu)

	sub   int // dílčí snímek v rámci herního ticku
	Frame int // g_nGlobalFrame – herní ticky od spuštění
	quit  bool
}

func (app *App) load(assets *res.Assets) error {
	resources, err := res.Load(assets)
	if err != nil {
		return err
	}
	app.Res = resources
	app.apkVersion = assets.Version()
	setWindowIcon(assets)
	app.UI = ui.New(resources)
	app.audio = NewAudio(resources)
	app.settings = loadSettings()
	app.discord = newDiscord(discordAppID)
	app.applySettings()
	app.err = ""
	app.SetScene(newTitleScene(app))
	return nil
}

// SetScene přepne obrazovku (STATE_Set) – projeví se od dalšího snímku.
func (app *App) SetScene(s Scene) { app.next = s }

func (app *App) Update() error {
	if app.quit {
		return ebiten.Termination
	}
	if app.Res == nil {
		app.waitForAPK()
		return nil
	}
	wake.update() // obnova vykreslování po uspání počítače (macOS)
	input.Update()
	app.audio.Update() // prolínání hudby
	if app.next != nil {
		app.scene, app.next = app.next, nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) && ebiten.IsKeyPressed(ebiten.KeyAlt) ||
		inpututil.IsKeyJustPressed(ebiten.KeyF) && ebiten.IsKeyPressed(ebiten.KeyMeta) && ebiten.IsKeyPressed(ebiten.KeyControl) { // F10 = cheaty (ve hře)
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	app.sub++
	if app.sub >= ticksPerGameTick {
		app.sub = 0
		app.Frame++
	}
	app.shot.update(app)
	if app.Frame%30 == 0 && app.sub == 0 && app.Res.Text.LanguageChanged() { // soubor překladů zmizel nebo se změnil
		app.langLoaded = ""
		app.applySettings()
	}
	if scene, ok := app.scene.(*gameScene); ok && scene.session.World.PLAYER_pMainPlayer != nil {
		world := scene.session.World
		hero := world.PLAYER_pMainPlayer
		app.discord.set(fmt.Sprintf("%s, Lv %d %s", world.CHAR_GetName(hero), hero.Level, hero.ClassName()),
			world.Res.MapName(world.MAP_nID)+", "+game.Difficulties[world.Difficulty].Name)
	} else {
		app.discord.set("In the main menu", "")
	}
	uiOrigin = panelCentered(false) // obrazovky mimo hru; gameScene si plochu nastavuje sám
	if _, ok := app.scene.(*viewerScene); ok {
		uiOrigin = viewSpace // prohlížeč kreslí přes celé okno
	}
	return app.scene.Update(app)
}

// GameTick – true v snímku, kdy proběhne herní tick (každých 66 ms).
func (app *App) GameTick() bool { return app.sub == 0 }

func (app *App) waitForAPK() {
	files := ebiten.DroppedFiles()
	if files == nil {
		return
	}
	fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".apk") {
			return nil
		}
		f, err := files.Open(p)
		if err != nil {
			return nil
		}
		b, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			return nil
		}
		assets, err := res.OpenBytes(b)
		if err != nil {
			app.err = err.Error()
			return fs.SkipAll
		}
		if err := app.load(assets); err != nil {
			app.err = err.Error()
			return fs.SkipAll
		}
		res.RememberAPK(b)
		log.Printf("APK dropped into the window, copy saved: %s", res.SavedAPKPath())
		return fs.SkipAll
	})
}

func (app *App) Draw(screen *ebiten.Image) {
	switch {
	case !ebiten.IsFocused() && app.shot == nil: // okno na pozadí (Alt+Tab, prohlížeč…): 12 snímků, hra běží dál
		limiter.wait(unfocusedFPS, true)
	case !ebiten.IsVsyncEnabled() && !app.settings.VSync: // VSync limit FPS ignoruje
		limiter.wait(app.settings.FPSLimit, false)
	}
	clock.tick()
	app.hiFaces, app.hiPlus, app.worldLayer = app.hiFaces[:0], app.hiPlus[:0], nil
	if app.Res == nil || app.scene == nil {
		screen.Fill(color.RGBA{20, 20, 30, 255})
		msg := "Inotia 3\n\nGame data not found.\n\nDrag the Inotia 3 .apk file into this window,\nor put it in the same folder as this program.\n"
		if app.err != "" {
			msg += "\nError: " + app.err
		}
		ebitenutil.DebugPrintAt(screen, msg, 20, 40)
		return
	}
	if play, ok := app.scene.(*gameScene); ok {
		play.Draw(app, screen) // svět přes celou obrazovku, nabídky v panelu
	} else if view, ok := app.scene.(*viewerScene); ok {
		view.Draw(app, screen) // ladicí prohlížeč přes celé okno
	} else {
		// obrazovky mimo hru: panel 1 : 1 uprostřed (ostrý), okolí z jeho okrajů
		canvas := beginPanel()
		app.scene.Draw(app, canvas)
		screen.Fill(color.Black)
		if bg, ok := app.scene.(backgroundScene); ok {
			drawSceneBackground(app, screen, bg) // pozadí roztažené přes okno, nabídka ostře
		} else {
			drawPanelBackdrop(screen)
		}
		endPanel(screen, panelCentered(false))
		if _, ok := app.scene.(*menuScene); ok { // verze hry a portu v pravém dolním rohu okna (i po změně velikosti)
			app.UI.TextShadow(screen, "v"+cmp.Or(app.apkVersion, "?")+"-r"+itoa(PortRevision), ViewW-6, ViewH-14, 9, ui.Gray, ui.AlignRight, false)
			rect := folderRect() // složka s nastavením v levém dolním rohu okna
			hover := rect.Contains(viewSpace.local(input.Cursor())) && !input.UsingGamepad()
			ui.DrawIco(screen, ui.ICO_FOLDER, rect.X+4, rect.Y+5, ui.IcoState{On: hover})
		}
	}
	if input.GamepadConnected() {
		ui.GamepadIcon(screen, 4, ViewH-24)
	}
	app.shot.after(app, screen)
}

// WorldW, WorldH – velikost pohledu na svět (jako UI size Auto). Při jiné velikosti UI se svět kreslí do
// app.worldLayer a ten až do okna (DrawFinalScreen), takže velikost UI nemění velikost hry.
var WorldW, WorldH = ScreenW, ScreenH

// hiFace / hiPlus – portrét a nápis SKILL+ v logických souřadnicích (drawPortrait, drawSkillPlus).
type hiFace struct {
	icon, x, y, size int
	dead             bool
}

type hiPlus struct {
	x, y         int
	scale, alpha float64
}

// DrawFinalScreen – obraz hry zvětšený do okna, přes něj portréty HUD v plném rozlišení okna
// (kostičkovaný zůstává jen svět a písmo, obličeje jsou hladké).
func (app *App) DrawFinalScreen(screen ebiten.FinalScreen, offscreen *ebiten.Image, geoM ebiten.GeoM) {
	if world := app.worldLayer; world != nil { // svět ve velikosti Auto pod UI jiné velikosti
		screen.Fill(color.Black)
		s := geoM.Element(0, 0) * float64(ViewW) / float64(WorldW) // pixelů okna na pixel světa
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterPixelated}
		if math.Abs(s-math.Round(s)) < 0.01 {
			s, op.Filter = math.Round(s), ebiten.FilterNearest
		}
		tx, ty := geoM.Apply(float64(ViewW)/2, float64(ViewH)/2) // středy světa a UI na sebe
		op.GeoM.Scale(s, s)
		op.GeoM.Translate(math.Round(tx-float64(WorldW)*s/2), math.Round(ty-float64(WorldH)*s/2))
		screen.DrawImage(world, op)
		// mimo plochu UI (zbytek okna menší než jeden pixel UI) černě: jinak tam svítí svět bez ztmavení
		// pauzy a menu (světlý pás u okraje)
		x0, y0 := geoM.Apply(0, 0)
		x1, y1 := geoM.Apply(float64(ViewW), float64(ViewH))
		w, h := float64(screen.Bounds().Dx()), float64(screen.Bounds().Dy())
		if app.black == nil {
			im := ebiten.NewImage(3, 3)
			im.Fill(color.Black)
			app.black = im.SubImage(image.Rect(1, 1, 2, 2)).(*ebiten.Image)
		}
		for _, r := range [4][4]float64{{0, 0, w, y0}, {0, y1, w, h}, {0, 0, x0, h}, {x1, 0, w, h}} {
			if r[2] > r[0] && r[3] > r[1] {
				op := &ebiten.DrawImageOptions{}
				op.GeoM.Scale(math.Ceil(r[2]-r[0]), math.Ceil(r[3]-r[1]))
				op.GeoM.Translate(math.Floor(r[0]), math.Floor(r[1]))
				screen.DrawImage(app.black, op)
			}
		}
	}
	ebiten.DefaultDrawFinalScreen(screen, offscreen, geoM)
	scale := geoM.Element(0, 0)
	if scale < 1.5 || app.UI == nil {
		return
	}
	for _, f := range app.hiFaces {
		px := int(math.Round(float64(f.size+4) * scale))
		img := app.UI.PartyIconHi(f.icon, f.dead, f.size, px)
		if img == nil {
			continue
		}
		x, y := geoM.Apply(float64(f.x-2), float64(f.y-2))
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(math.Round(x), math.Round(y))
		screen.DrawImage(img, op)
	}
	for _, p := range app.hiPlus {
		piece, _ := ui.Piece(ui.ImgUI, 79)
		img := app.UI.Image(ui.ImgUI)
		if img == nil {
			continue
		}
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale(p.scale, p.scale)
		op.GeoM.Translate(float64(p.x), float64(p.y))
		op.GeoM.Concat(geoM)
		op.ColorScale.ScaleAlpha(float32(p.alpha))
		screen.DrawImage(img.SubImage(image.Rect(piece.X, piece.Y, piece.X+piece.W, piece.Y+piece.H)).(*ebiten.Image), op)
	}
}

func (app *App) Layout(w, h int) (int, int) {
	worldScale := max(1, min(w/ScreenW, h/ScreenH)) // svět vždy jako Auto: celé násobky
	WorldW, WorldH = max(w/worldScale, ScreenW), max(h/worldScale, ScreenH)
	if k := app.settings.UIScale; k > 0 { // UI size: podíl největšího zvětšení, při kterém se vejde 480 × 320
		scale := min(float64(w)/ScreenW, float64(h)/ScreenH) * float64(40+k*10) / 100
		scale = max(scale, 1)
		ViewW, ViewH = max(int(float64(w)/scale), ScreenW), max(int(float64(h)/scale), ScreenH)
		return ViewW, ViewH
	}
	scale := max(1, min(w/ScreenW, h/ScreenH)) // celé násobky, zbytek okna = větší pohled
	ViewW, ViewH = max(w/scale, ScreenW), max(h/scale, ScreenH)
	return ViewW, ViewH
}

// Run otevře okno a spustí hru. path je cesta k APK hry (prázdná = hledat vedle programu),
// debug zapne ladicí nástroje, console otevře okno konzole (Windows), verbose zapíše výpisy i do inotia3.log.
func Run(path string, debug, console, verbose bool) error {
	debugMode = debug
	logPath := setupLog(console, verbose)
	ebiten.SetWindowTitle("Inotia 3: Children of Carnia")
	ebiten.SetWindowSize(ScreenW*2, ScreenH*2)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowSizeLimits(ScreenW, ScreenH, -1, -1)
	app := &App{shot: newAutoShot()}
	why := "zadané na příkazové řádce"
	if path == "" {
		path, why, _ = res.FindAPKWhy()
	}
	logDirs(path, why)
	res.ImportLanguageFiles(filepath.Dir(path)) // překlady položené vedle programu nebo APK
	if logPath != "" {
		log.Printf("Log file: %s", logPath)
	}
	if path != "" {
		if assets, err := res.Open(path); err != nil {
			app.err = err.Error()
		} else if err := app.load(assets); err != nil {
			app.err = err.Error()
		}
	}
	if f := startProfile(); f != nil { // INOTIA3_CPUPROFILE=soubor – profil CPU (vývoj)
		defer f()
	}
	if err := ebiten.RunGame(app); err != nil && err != ebiten.Termination {
		return err
	}
	return nil
}

// setWindowIcon – ikona okna z ikony původní hry (macOS bere ikonu z balíčku .app).
func setWindowIcon(assets *res.Assets) {
	var icons []image.Image
	for _, b := range assets.AppIcons() {
		if img, err := png.Decode(bytes.NewReader(b)); err == nil {
			icons = append(icons, img)
		}
	}
	if len(icons) > 0 {
		ebiten.SetWindowIcon(icons)
	}
}

// logDirs vypíše do konzole, odkud se čtou data hry a kam se ukládá nastavení a hry.
func logDirs(apk, why string) {
	if apk == "" {
		log.Printf("Game APK: not found (drop the .apk into the window)")
	} else {
		abs, err := filepath.Abs(apk)
		if err != nil {
			abs = apk
		}
		log.Printf("Game APK: %s", abs)
	}
	if exe, err := os.Executable(); err == nil {
		log.Printf("Program: %s", exe)
	}
	log.Printf("Settings folder: %s", res.ConfigDir())
	log.Printf("Settings: %s", settingsPath())
	log.Printf("Saves: %s", game.SaveDir())
}

// viewerScene – ladicí prohlížeč dat jako scéna aplikace.
type viewerScene struct{ view *viewer.Viewer }

// newViewerScene – ladicí prohlížeč (F12); po zavření se vrátí na scénu back.
func newViewerScene(app *App, back Scene) *viewerScene {
	viewer.Cursor = mouse
	viewer.SetSize(ViewW, ViewH)
	return &viewerScene{view: viewer.New(app.Res, app.audio, func() {
		if play, ok := back.(*gameScene); ok {
			play.session.World.SOUNDSYSTEM_Play_BGM_AMBIENT_CURRENT() // hudba mapy místo hudby z prohlížeče
		} else {
			app.audio.PlayBGM(0)
		}
		app.SetScene(back)
	})}
}

func (scene *viewerScene) Update(app *App) error               { return scene.view.Update() }
func (scene *viewerScene) Draw(app *App, screen *ebiten.Image) { scene.view.Draw(screen) }

// PortRevision – revize portu: počet kol úprav v naší konverzaci, která jsou v kontextu vidět (od 12. 12. 14:56;
// starší kola se nedochovala). Každé další doručení zvýší číslo o 1.
const PortRevision = 74

// setupLog – výpisy jdou do konzole (Windows: příkazová řádka, ze které se hra spustila, nebo vlastní okno
// s -console); s -verbose navíc do souboru inotia3.log ve složce nastavení (přepíše se při každém spuštění).
// Vrátí cestu k souboru, nebo "".
func setupLog(console, verbose bool) string {
	if console {
		openConsole() // Windows: vlastní okno konzole (-console); jinde nic
	}
	attachConsole() // Windows: spuštěno z příkazové řádky → výpisy do ní
	if !verbose {
		return ""
	}
	path := filepath.Join(res.ConfigDir(), "inotia3.log")
	os.MkdirAll(res.ConfigDir(), 0o755)
	f, err := os.Create(path)
	if err != nil {
		log.Printf("Cannot create log file: %v", err)
		return ""
	}
	log.SetOutput(io.MultiWriter(os.Stderr, f))
	return path
}

// startProfile – INOTIA3_CPUPROFILE=soubor: profil CPU (vývojová pomůcka), INOTIA3_CPUPROFILE_SEC=n jen
// prvních n sekund; vrací ukončení.
func startProfile() func() {
	path := os.Getenv("INOTIA3_CPUPROFILE")
	if path == "" {
		return nil
	}
	f, err := os.Create(path)
	if err != nil {
		log.Println("cpu profile:", err)
		return nil
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		log.Println("cpu profile:", err)
		f.Close()
		return nil
	}
	var once sync.Once
	stop := func() {
		once.Do(func() {
			pprof.StopCPUProfile()
			f.Close()
		})
	}
	sec, _ := strconv.Atoi(os.Getenv("INOTIA3_CPUPROFILE_SEC")) // jen prvních n sekund (autoshot končí os.Exit)
	if sec > 0 {
		time.AfterFunc(time.Duration(sec)*time.Second, stop)
	}
	return stop
}

// wakeGuard – po uspání počítače (zaklapnutý notebook) se na macOS může zaseknout vykreslování: hra běží
// a hraje hudba, ale obraz se nemění, protože CAMetalDisplayLink vázaný na displej z doby před uspáním
// přestane dodávat snímky. Velká mezera mezi Update podle nástěnných hodin (monotónní hodiny na macOS
// během spánku stojí) nebo návrat okna do popředí po delší době vypne vsync a za chvíli ho zase zapne –
// Ebitengine tím display link zruší a vytvoří znovu pro aktuální displej.
type wakeGuard struct {
	lastWall     time.Time // poslední Update (nástěnné hodiny, bez monotónní složky)
	focused      bool
	unfocusedAt  time.Time
	vsyncOnAfter int // za kolik Update znovu zapnout vsync (0 = nic)
}

var wake wakeGuard

const (
	wakeGap        = 3 * time.Second  // tak dlouhá mezera mezi Update = počítač spal
	wakeUnfocused  = 30 * time.Second // tak dlouho mimo popředí → po návratu obnovit
	wakeVsyncDelay = 20               // Update s vypnutým vsync
)

// update – jednou za Update.
func (guard *wakeGuard) update() {
	now := time.Now().Round(0)
	darwin := runtime.GOOS == "darwin" // na Windows přepnutí vsync znovu vytvoří swapchain – hra by se po Alt+Tab zasekla
	reset := darwin && !guard.lastWall.IsZero() && now.Sub(guard.lastWall) > wakeGap
	guard.lastWall = now
	focused := ebiten.IsFocused()
	switch {
	case !focused && guard.focused:
		guard.unfocusedAt = now
	case focused && !guard.focused && !guard.unfocusedAt.IsZero() && now.Sub(guard.unfocusedAt) > wakeUnfocused:
		reset = darwin
	}
	guard.focused = focused
	if reset && guard.vsyncOnAfter == 0 && ebiten.IsVsyncEnabled() {
		ebiten.SetVsyncEnabled(false)
		guard.vsyncOnAfter = wakeVsyncDelay
	}
	if guard.vsyncOnAfter > 0 {
		guard.vsyncOnAfter--
		if guard.vsyncOnAfter == 0 {
			ebiten.SetVsyncEnabled(true)
		}
	}
}

// Obrazovka a panel.
//
// Hra se kreslí přes celé okno: logická velikost ViewW × ViewH je velikost okna dělená celočíselným
// zvětšením (nejméně ScreenW × ScreenH, tedy 480 × 320 jako originál). Svět, HUD, lišta a minimapa se
// kotví k okrajům této plochy. Nabídky, okna a obrazovky mimo hru jsou navržené pro 480 × 320: kreslí
// se do panelu té velikosti, který se pak umístí 1 : 1 doprostřed (ostrý); mimo hru okolí panelu vyplní
// jeho roztažené krajní sloupce a řádky (drawPanelBackdrop).

// ViewW, ViewH – logická velikost obrazovky (mění se se zvětšením okna).
var ViewW, ViewH = ScreenW, ScreenH

// uiSpace – převod souřadnic okna do souřadnic kreslené plochy (panelu).
type uiSpace struct {
	ox, oy int
	scale  float64
}

func (space uiSpace) local(x, y int) (int, int) {
	return int(float64(x-space.ox) / space.scale), int(float64(y-space.oy) / space.scale)
}

// viewSpace – souřadnice celé obrazovky.
var viewSpace = uiSpace{scale: 1}

// uiOrigin – plocha, ke které se vztahuje myš (mouse, clicked) při právě zpracovávaném vstupu.
var uiOrigin = viewSpace

// panelCentered – panel 1 : 1 uprostřed obrazovky; bottom = přimknutý ke spodnímu okraji (rozhovory).
func panelCentered(bottom bool) uiSpace {
	space := uiSpace{ox: (ViewW - ScreenW) / 2, oy: (ViewH - ScreenH) / 2, scale: 1}
	if bottom {
		space.oy = ViewH - ScreenH
	}
	return space
}

// panel – plátno panelu a výplně celé obrazovky, které si během kreslení vyžádal (stmívání).
type panel struct {
	img   *ebiten.Image
	blur  *ebiten.Image // zmenšená kopie pro rozmazané okolí
	fills []color.Color
}

var thePanel panel

// beginPanel vrátí vyčištěné plátno panelu.
func beginPanel() *ebiten.Image {
	if thePanel.img == nil {
		thePanel.img = ebiten.NewImage(ScreenW, ScreenH)
	}
	thePanel.img.Clear()
	thePanel.fills = thePanel.fills[:0]
	return thePanel.img
}

// fillScreen – výplň přes celou obrazovku (stmívání pod nabídkou, zatmívání události). Na plátně panelu
// vyplní panel a zbytek obrazovky se dobarví při vložení panelu.
func fillScreen(dst *ebiten.Image, c color.Color) {
	if dst == thePanel.img {
		ui.FillRect(dst, 0, 0, ScreenW, ScreenH, c)
		thePanel.fills = append(thePanel.fills, c)
		return
	}
	ui.FillRect(dst, 0, 0, dst.Bounds().Dx(), dst.Bounds().Dy(), c)
}

// endPanel vloží panel na obrazovku: nejdřív výplně okolí panelu, pak plátno.
func endPanel(screen *ebiten.Image, space uiSpace) {
	pw, ph := int(ScreenW*space.scale), int(ScreenH*space.scale)
	sw, sh := screen.Bounds().Dx(), screen.Bounds().Dy()
	for _, c := range thePanel.fills {
		ui.FillRect(screen, 0, 0, sw, space.oy, c)
		ui.FillRect(screen, 0, space.oy+ph, sw, sh-space.oy-ph, c)
		ui.FillRect(screen, 0, space.oy, space.ox, ph, c)
		ui.FillRect(screen, space.ox+pw, space.oy, sw-space.ox-pw, ph, c)
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(space.scale, space.scale)
	op.GeoM.Translate(float64(space.ox), float64(space.oy))
	if space.scale != 1 {
		op.Filter = ebiten.FilterLinear
	}
	screen.DrawImage(thePanel.img, op)
}

// frameClock – měření snímků pro údaj FPS a ms (vpravo nahoře nad minimapou).
type frameClock struct {
	last  time.Time
	avgMS float64 // klouzavý průměr doby snímku
}

var clock frameClock

// tick – zavolá se jednou za snímek (App.Draw).
func (c *frameClock) tick() {
	now := time.Now()
	if !c.last.IsZero() {
		ms := float64(now.Sub(c.last).Microseconds()) / 1000
		if c.avgMS == 0 {
			c.avgMS = ms
		}
		c.avgMS += (ms - c.avgMS) * 0.05
	}
	c.last = now
}

// frameLimiter – limit FPS bez VSync (Options → FPS limit): Draw počká do dalšího snímku. Herní logika
// (Update, TPS) běží dál stejně – Ebitengine ji dožene několika Update za snímek.
type frameLimiter struct{ next time.Time }

// unfocusedFPS – snímky za sekundu, když okno nemá fokus (šetří procesor i grafiku). 12, ne 10: Ebitengine
// dohání nejvýš 5 ticků za snímek, při 10 fps (6 ticků) by hra na pozadí běžela zpomaleně.
const unfocusedFPS = 12

var limiter frameLimiter

// wait – při limitu fps (0 = bez omezení) počká, aby snímků nebylo víc.
// unfocused: čeká po kouscích a skončí hned, jak okno získá fokus (návrat Alt+Tab bez prodlevy).
func (l *frameLimiter) wait(fps int, unfocused bool) {
	if fps <= 0 {
		l.next = time.Time{}
		return
	}
	period := time.Second / time.Duration(fps)
	now := time.Now()
	if l.next.IsZero() || now.Sub(l.next) > period { // první snímek nebo velké zpoždění: nedohánět
		l.next = now
	}
	for d := l.next.Sub(now); d > 0; d = l.next.Sub(time.Now()) {
		if !unfocused {
			time.Sleep(d)
			break
		}
		if ebiten.IsFocused() {
			l.next = time.Time{}
			return
		}
		time.Sleep(min(d, 5*time.Millisecond))
	}
	l.next = l.next.Add(period)
}

// Zdroje stavu zařízení a ovladače (testy je podvrhnou).
var (
	deviceState       = device.Current
	controllerBattery = input.ControllerBattery
)

// drawFPS – snímky za sekundu a doba snímku vpravo nahoře. Vlevo od nich pevný sloupec baterií pod sebou:
// počítač (device.Current().Power, jen když baterii má) a ovladač (input.ControllerBattery). Sloupec se nehýbe
// se změnou FPS (místo podle nejširšího textu) a vyhne se minimapě (minimapLeft = její levý okraj). Vlevo od
// sloupce v prvním řádku ikony Wi-Fi, Ethernetu a Bluetooth (jen co počítač má).
func (app *App) drawFPS(screen *ebiten.Image, minimapLeft int) {
	gui := app.UI
	gui.TextShadow(screen, fmt.Sprintf("%.0f FPS  %.1f ms", ebiten.ActualFPS(), clock.avgMS), ViewW-5, 1, 9, ui.Gray, ui.AlignRight, false)
	right := min(ViewW-5-int(gui.Measure("000 FPS  00.0 ms", 9, false))-8, minimapLeft-4)
	pctW := int(gui.Measure("100%", 8, false))
	y := 1
	row := func(level int, charging, pad bool) {
		cx := right - pctW/2 // procenta na střed buňky a na střed ikony
		gui.TextShadow(screen, fmt.Sprintf("%d%%", level), cx, y, 8, ui.Gray, ui.AlignCenter, false)
		bx := right - pctW - 17
		ui.DrawIco(screen, ui.ICO_BATTERY, bx, y+2, ui.IcoState{Level: level, On: charging}) // blesk se kreslí vlevo od baterie (bx − 6)
		if pad {
			ui.DrawIco(screen, ui.ICO_PAD, bx-8-12, y+2, ui.IcoState{})
		}
		y += 10
	}
	dev := deviceState()
	x := right - pctW - 17 - 22 // vlevo od blesku a ikony ovladače
	if dev.Bluetooth.OK {
		x -= 5 + ui.DrawIco(screen, ui.ICO_BLUETOOTH, x-5, y, ui.IcoState{On: dev.Bluetooth.On})
	}
	if dev.Ethernet.OK {
		x -= 5 + ui.DrawIco(screen, ui.ICO_ETHERNET, x-9, y+1, ui.IcoState{On: dev.Ethernet.Connected})
	}
	if dev.Wifi.OK {
		ui.DrawIco(screen, ui.ICO_WIFI, x-8, y+1, ui.IcoState{Level: dev.Wifi.Bars, Color: ui.IcoGreen})
	}
	if s := dev.Power; s.OK {
		row(s.Level, s.Charging, false)
	}
	if b, ok := controllerBattery(); ok {
		row(b.Level, b.Charging, true)
	}
}

// backgroundScene – obrazovka mimo hru s vlastním pozadím: to se roztáhne přes celé okno, zbytek obrazovky
// (tlačítka, texty) se kreslí do panelu 1 : 1, aby byl ostrý.
type backgroundScene interface {
	DrawBackground(app *App, bg *ebiten.Image)
}

var sceneBG *ebiten.Image

// drawSceneBackground – pozadí scény (480 × 320) zvětšené tak, aby pokrylo celé okno.
func drawSceneBackground(app *App, screen *ebiten.Image, scene backgroundScene) {
	if sceneBG == nil {
		sceneBG = ebiten.NewImage(ScreenW, ScreenH)
	}
	sceneBG.Clear()
	scene.DrawBackground(app, sceneBG)
	sw, sh := float64(screen.Bounds().Dx()), float64(screen.Bounds().Dy())
	scale := max(sw/ScreenW, sh/ScreenH)
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate((sw-ScreenW*scale)/2, (sh-ScreenH*scale)/2)
	screen.DrawImage(sceneBG, op)
}

// drawPanelBackdrop – okolí panelu obrazovky mimo hru: panel zvětšený přes celé okno, rozmazaný (přes
// zmenšenou kopii) a ztmavený; panel sám se pak kreslí 1 : 1, aby byl ostrý.
func drawPanelBackdrop(screen *ebiten.Image) {
	const down = 8 // zmenšení kopie = míra rozmazání
	if thePanel.blur == nil {
		thePanel.blur = ebiten.NewImage(ScreenW/down, ScreenH/down)
	}
	thePanel.blur.Clear()
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(1.0/down, 1.0/down)
	thePanel.blur.DrawImage(thePanel.img, op)
	sw, sh := float64(screen.Bounds().Dx()), float64(screen.Bounds().Dy())
	scale := max(sw/ScreenW, sh/ScreenH) * down
	op = &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate((sw-ScreenW/down*scale)/2, (sh-ScreenH/down*scale)/2)
	op.ColorScale.Scale(0.45, 0.45, 0.45, 1)
	screen.DrawImage(thePanel.blur, op)
}

// Zásah myší / prstem do obdélníku v souřadnicích nabídek nebo celé obrazovky (vstup čte input).

// mouse vrátí pozici myši v logických souřadnicích.
func mouse() (int, int) {
	return uiOrigin.local(input.Cursor())
}

// clickedView – klik do obdélníku v souřadnicích celé obrazovky (HUD, lišta).
func clickedView(rect ui.Rect) bool {
	saved := uiOrigin
	uiOrigin = viewSpace
	defer func() { uiOrigin = saved }()
	return clicked(rect)
}

// clicked – levé tlačítko myši (nebo dotyk) bylo puštěno uvnitř obdélníku.
func clicked(rect ui.Rect) bool {
	for _, p := range input.Releases() {
		if x, y := uiOrigin.local(p[0], p[1]); rect.Contains(x, y) {
			return true
		}
	}
	return false
}
