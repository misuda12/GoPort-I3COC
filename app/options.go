package app

import (
	"encoding/json"
	"fmt"
	"image/color"
	"log"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"inotia3/game"
	"inotia3/input"
	"inotia3/res"
	"inotia3/ui"
)

// Settings – nastavení: hlasitost hudby a zvuků (0–10) a ovládání.
type Settings struct {
	Music    int                    `json:"music"`
	Sound    int                    `json:"sound"` // zvuky i prostředí mapy (vítr, voda, ptáci)
	Controls map[string]input.Saved `json:"controls,omitempty"`
	HeroName string                 `json:"heroName,omitempty"`
	Language string                 `json:"language,omitempty"` // kód jazyka (res.Languages), prázdný = en
	// Weather – počasí (mraky nad mapou, WEATHERSYSTEM); výchozí vypnuto, platí pro všechny hry
	Weather bool `json:"weather"`
	// MiniMapPos – poloha minimapy (0 vpravo nahoře, 1 vpravo dole, 2 vlevo dole, 3 vlevo nahoře)
	MiniMapPos int `json:"minimapPos,omitempty"`
	// Vibration – vibrace ovladače (výbuchy, otřesy, zásahy, voda); výchozí zapnuto
	Vibration bool `json:"vibration"`
	// VSync – snímky podle obnovovací frekvence monitoru (výchozí zapnuto); zapnutá VSync limit FPS ignoruje
	VSync bool `json:"vsync"`
	// UIScale – UI size: 0 = Auto (celé násobky, výchozí), 1–6 = 50–100 % největšího možného zvětšení
	UIScale int `json:"uiScale,omitempty"`
	// FPSLimit – Frame rate: limit snímků bez VSync 10–120, 0 = bez omezení (Unlimited, výchozí)
	FPSLimit int `json:"maxFps"`
	// ControlsVersion – verze výchozího ovládání; starší uložené přiřazení se zahodí
	ControlsVersion int `json:"controlsVersion,omitempty"`
}

// controlsVersion se zvýší, když se změní výchozí klávesy.
const controlsVersion = 2

func settingsPath() string { return filepath.Join(res.ConfigDir(), "settings.json") }

func loadSettings() Settings {
	settings := Settings{Music: 6, Sound: 7, Vibration: true, VSync: true}
	if b, err := os.ReadFile(settingsPath()); err == nil {
		json.Unmarshal(b, &settings)
	}
	settings.Music = min(max(settings.Music, 0), 10)
	settings.Sound = min(max(settings.Sound, 0), 10)
	settings.MiniMapPos = min(max(settings.MiniMapPos, 0), miniMapPositions-1)
	settings.UIScale = min(max(settings.UIScale, 0), 6)
	if settings.FPSLimit != 0 {
		settings.FPSLimit = min(max(settings.FPSLimit/10*10, 10), 120)
	}
	return settings
}

func (settings Settings) save() {
	os.MkdirAll(res.ConfigDir(), 0o755)
	if b, err := json.MarshalIndent(settings, "", "  "); err == nil {
		os.WriteFile(settingsPath(), b, 0o644)
	}
}

func (app *App) applySettings() {
	app.audio.SetVolumes(float64(app.settings.Music)/10, float64(app.settings.Sound)/10, float64(app.settings.Sound)*0.06) // prostředí tišší než efekty (dřív 4 : 7)
	if ebiten.IsVsyncEnabled() != app.settings.VSync && wake.vsyncOnAfter == 0 {
		ebiten.SetVsyncEnabled(app.settings.VSync)
	}
	app.Res.Text.SetHeroName(app.heroName())
	if app.langLoaded != app.settings.Language && !res.LanguageComplete(app.settings.Language) {
		app.settings.Language = "en" // prázdný nebo nehotový překlad se nepoužije
	}
	if app.langLoaded != app.settings.Language {
		app.langLoaded = app.settings.Language
		for _, code := range res.Languages { // chybějící soubory překladů se vyexportují z originálu
			if res.LanguageFile(code) == "" && code != app.settings.Language {
				app.Res.Text.SetLanguage(code)
			}
		}
		if err := app.Res.Text.SetLanguage(app.settings.Language); err != nil {
			log.Printf("language %s: %v", app.settings.Language, err)
		}
	}
	if app.settings.ControlsVersion < controlsVersion {
		app.settings.Controls, app.settings.ControlsVersion = nil, controlsVersion
	}
	if app.settings.Controls != nil {
		input.SetBindings(input.Import(app.settings.Controls))
	}
}

// optionsMenu – nastavení: hlasitost hudby a zvuků, jazyk, počasí, vibrace (jen s ovladačem, který je umí), ovládání.
type optionsMenu struct {
	focus    int
	lang     int        // vlajka pod kurzorem v řádku Language
	langs    []language // nabízené jazyky (zjistí se při otevření)
	controls *controlsMenu
	heroName bool        // jen z hlavní nabídky: položka se jménem hrdiny
	world    *game.World // jen ve hře: položka Difficulty (obtížnost rozehrané hry)
	naming   *nameInput  // otevřené okno přejmenování
	uiDrag   int         // UI size tažené myší: hodnota se použije až po puštění tlačítka (0 = netáhne se, jinak hodnota + 1)
}

// optionKind – položka nastavení.
type optionKind int

const (
	optionMusic optionKind = iota
	optionSound
	optionLanguage
	optionWeather
	optionMiniMap
	optionVSync
	optionFPS
	optionUIScale
	optionVibration
	optionControls
	optionHeroName
	optionDifficulty
)

var optionNames = [...]string{"Music", "Sound", "Language", "Weather", "Minimap", "VSync", "Framerate", "UI size", "Vibration", "Controls", "Hero name", "Difficulty"}

// language – vlajka v nastavení; texty jazyka jsou v souboru texts_<kód>.tsv vedle settings.json.
type language struct {
	flag ui.Icon
	name string
	code string
}

// allLanguages – nabízí se jen jazyky s hotovým překladem (res.LanguageComplete).
var allLanguages = []language{{ui.ICO_FLAG_ENGLISH, "English", "en"}, {ui.ICO_FLAG_CZECH, "Czech", "cs"}}

func (menu *optionsMenu) languages() []language {
	if menu.langs == nil {
		for _, lang := range allLanguages {
			if res.LanguageComplete(lang.code) {
				menu.langs = append(menu.langs, lang)
			}
		}
	}
	return menu.langs
}

// items – viditelné položky: Vibration jen s ovladačem, který vibrovat umí, Allow DualSense jen s ovladačem PS5;
// jméno hrdiny jen z hlavní nabídky, statistiky jen ve hře.
func (menu *optionsMenu) items() []optionKind {
	items := []optionKind{optionMusic, optionSound, optionLanguage, optionWeather, optionMiniMap, optionVSync, optionFPS, optionUIScale}
	if input.CanVibrate() {
		items = append(items, optionVibration)
	}
	items = append(items, optionControls)
	if menu.world != nil {
		items = append(items, optionDifficulty)
	}
	if menu.heroName {
		items = append(items, optionHeroName)
	}
	return items
}

// optionRowH – výška řádku nastavení (až 12 položek na výšku obrazovky).
const optionRowH = 20

// volumeSlider – posuvník hlasitosti v řádku i (0–10 po 12 px).
func volumeSlider(i int) ui.Rect {
	rect := optionRect(i)
	return ui.Rect{X: rect.X + 100, Y: rect.Y + 7, W: 120, H: 6}
}

func optionRect(i int) ui.Rect {
	return ui.Rect{X: ScreenW/2 - 120, Y: 64 + optionRowH*i, W: 240, H: optionRowH - 1}
}

// fpsText – limit FPS do nastavení (0 = Unlimited).
func fpsText(limit int) string {
	if limit <= 0 {
		return "Unlimited"
	}
	return itoa(limit)
}

// fpsSlider – posuvník Frame rate v řádku i: 12 kroků 10–120 a úplně vpravo Unlimited.
func fpsSlider(i int) ui.Rect {
	rect := optionRect(i)
	return ui.Rect{X: rect.X + 96, Y: rect.Y + 8, W: 64, H: 8} // vpravo místo pro „Bez omezení“
}

// fpsIndex – poloha na posuvníku: 0–11 = 10–120, 12 = Unlimited.
func fpsIndex(limit int) int {
	if limit <= 0 {
		return 12
	}
	return min(max(limit/10-1, 0), 11)
}

// stepFPS – další limit FPS: 10–120 po 10, nad 120 Unlimited (0).
func stepFPS(limit, d int) int {
	if limit <= 0 {
		limit = 130
	}
	limit = min(max(limit+10*d, 10), 130)
	if limit > 120 {
		return 0
	}
	return limit
}

// flagRect – vlajka k v řádku Language (řádek i).
func flagRect(i, k, n int) ui.Rect {
	rect := optionRect(i)
	return ui.Rect{X: rect.X + rect.W - 12 - (n-k)*30 + 6, Y: rect.Y + 4, W: 24, H: 16}
}

// update vrátí true, když se nastavení zavře.
func (menu *optionsMenu) update(app *App) bool {
	if menu.controls != nil {
		if menu.controls.update(app) {
			menu.controls = nil
		}
		return false
	}
	if menu.naming != nil {
		if name, done := menu.naming.update(); done {
			if name != "" {
				app.settings.HeroName = name
				app.applySettings()
				app.settings.save()
			}
			menu.naming = nil
		}
		return false
	}
	items := menu.items()
	n := len(items)
	menu.focus = min(menu.focus, n-1) // ovladač se mohl odpojit (zmizí Vibration)
	if input.MenuUp() {
		menu.focus = (menu.focus + n - 1) % n
	}
	if input.MenuDown() {
		menu.focus = (menu.focus + 1) % n
	}
	if input.MouseMoved() && menu.uiDrag == 0 { // při tažení UI size zůstává řádek vybraný
		mx, my := mouse()
		for i := 0; i < n; i++ {
			if optionRect(i).Contains(mx, my) {
				menu.focus = i
			}
			if items[i] == optionLanguage {
				for k := range menu.languages() {
					if flagRect(i, k, len(menu.languages())).Contains(mx, my) {
						menu.lang = k
					}
				}
			}
		}
	}
	input.TrackMouse()
	if input.MenuBack() {
		app.settings.save()
		return true
	}
	clickedItem := -1
	for i := 0; i < n; i++ {
		if clicked(optionRect(i)) {
			menu.focus, clickedItem = i, i
		}
	}
	ok := input.MenuOK() || clickedItem == menu.focus
	toggle := ok || input.MenuLeft() || input.MenuRight()
	switch items[menu.focus] {
	case optionMusic, optionSound:
		v := &app.settings.Music
		if items[menu.focus] == optionSound {
			v = &app.settings.Sound
		}
		if input.MenuLeft() && *v > 0 {
			*v--
			app.applySettings()
			app.audio.PlaySE("UI_Menumove") // ukázka hlasitosti i při ztišení
		}
		if input.MenuRight() && *v < 10 {
			*v++
			app.applySettings()
			app.audio.PlaySE("UI_Menumove")
		}
		if bar := volumeSlider(menu.focus); input.MousePressed() && bar.Inflate(4, 6).Contains(mouse()) { // klik / tažení myší
			mx, _ := mouse()
			if nv := min(max((mx-bar.X+6)*10/bar.W, 0), 10); nv != *v {
				*v = nv
				app.applySettings()
				app.audio.PlaySE("UI_Menumove")
			}
		}
	case optionLanguage:
		if input.MenuLeft() {
			menu.lang = (menu.lang + len(menu.languages()) - 1) % len(menu.languages())
		}
		if input.MenuRight() {
			menu.lang = (menu.lang + 1) % len(menu.languages())
		}
		if menu.lang >= len(menu.languages()) {
			menu.lang = 0
		}
		if ok && app.settings.Language != menu.languages()[menu.lang].code {
			app.settings.Language = menu.languages()[menu.lang].code
			app.applySettings()
			app.settings.save()
			app.audio.PlaySE("UI_MenuOp")
		}
	case optionHeroName:
		if ok {
			menu.naming = newNameInput(app.heroName())
			app.audio.PlaySE("UI_MenuOp")
		}
	case optionWeather:
		if toggle {
			app.settings.Weather = !app.settings.Weather
			app.applySettings()
			app.settings.save()
			app.audio.PlaySE("UI_Menumove")
		}
	case optionDifficulty:
		d, n := 0, len(game.Difficulties)-1 // Hardcore jen u nové hry a nejde ho změnit
		switch {
		case menu.world.Hardcore():
		case input.MenuLeft():
			d = n - 1
		case input.MenuRight() || ok:
			d = 1
		}
		if d != 0 {
			menu.world.Difficulty = (menu.world.Difficulty + d) % n
			app.audio.PlaySE("UI_Menumove")
		}
	case optionMiniMap:
		d := 0
		switch {
		case input.MenuLeft():
			d = -1
		case input.MenuRight() || ok:
			d = 1
		}
		if d != 0 {
			app.settings.MiniMapPos = (app.settings.MiniMapPos + d + miniMapPositions) % miniMapPositions
			app.settings.save()
			app.audio.PlaySE("UI_Menumove")
		}
	case optionVSync:
		if toggle {
			app.settings.VSync = !app.settings.VSync
			app.applySettings()
			app.settings.save()
			app.audio.PlaySE("UI_Menumove")
		}
	case optionFPS:
		limit := app.settings.FPSLimit
		switch {
		case input.MenuLeft():
			limit = stepFPS(limit, -1)
		case input.MenuRight():
			limit = stepFPS(limit, 1)
		}
		if bar := fpsSlider(menu.focus); input.MousePressed() && bar.Inflate(6, 6).Contains(mouse()) { // tažení / klik
			mx, _ := mouse() // zaokrouhleně: Unlimited (12) jde i na posledním pixelu, ne až za koncem
			idx := min(max(((mx-bar.X)*12+bar.W/2)/max(bar.W, 1), 0), 12)
			if limit = (idx + 1) * 10; idx == 12 {
				limit = 0
			}
		}
		if limit != app.settings.FPSLimit {
			app.settings.FPSLimit = limit
			app.settings.save()
			app.audio.PlaySE("UI_Menumove")
		}
	case optionUIScale:
		v := app.settings.UIScale
		switch {
		case input.MenuLeft():
			v = max(v-1, 0)
		case input.MenuRight():
			v = min(v+1, 6)
		}
		if bar := fpsSlider(menu.focus); input.MousePressed() && (menu.uiDrag > 0 || bar.Inflate(6, 6).Contains(mouse())) {
			mx, _ := mouse() // táhne se: jen poloha jezdce, velikost se zatím nemění
			menu.uiDrag = min(max(((mx-bar.X)*6+bar.W/2)/max(bar.W, 1), 0), 6) + 1
		} else if menu.uiDrag > 0 { // puštěno: teprve teď nová velikost
			v, menu.uiDrag = menu.uiDrag-1, 0
		}
		if v != app.settings.UIScale {
			app.settings.UIScale = v
			app.settings.save()
			app.audio.PlaySE("UI_Menumove")
		}
	case optionVibration:
		if toggle {
			app.settings.Vibration = !app.settings.Vibration
			app.settings.save()
			app.audio.PlaySE("UI_Menumove")
			if app.settings.Vibration {
				input.Vibrate(0.4, 0.4, 150) // ukázka
			}
		}
	case optionControls:
		if ok {
			menu.controls = &controlsMenu{}
			app.audio.PlaySE("UI_MenuOp")
		}
	}
	return false
}

func (menu *optionsMenu) draw(app *App, screen *ebiten.Image) {
	gui := app.UI
	fillScreen(screen, color.RGBA{0, 0, 0, 160})
	if menu.controls != nil {
		menu.controls.draw(app, screen)
		return
	}
	defer func() {
		if menu.naming != nil {
			menu.naming.draw(gui, screen)
		}
	}()
	items := menu.items()
	ui.RoundRect(screen, ScreenW/2-130, 34, 260, 34+optionRowH*len(items))
	gui.TitleText(screen, "Options", ScreenW/2, 38, 20, ui.Yellow, ui.AlignCenter)
	tip := ""
	tipRect := ui.Rect{}
	for i, kind := range items {
		rect := optionRect(i)
		focus := i == min(menu.focus, len(items)-1)
		c := ui.White
		if focus {
			ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 50})
			c = ui.Yellow
		}
		label, size := gui.Fit(optionNames[kind], 84, 12, 9, focus) // dlouhé popisky (Snímková frekvence) nesmí pod posuvník
		gui.Text(screen, label, rect.X+10, rect.Y+3+int(12-size)/2, size, c, ui.AlignLeft, focus)
		switch kind {
		case optionMusic, optionSound:
			v := app.settings.Music
			if kind == optionSound {
				v = app.settings.Sound
			}
			bar := volumeSlider(i)
			ui.FillRect(screen, bar.X, bar.Y, bar.W, bar.H, color.NRGBA{40, 40, 40, 220})
			ui.FillRect(screen, bar.X, bar.Y, bar.W*v/10, bar.H, color.NRGBA{230, 200, 90, 255})
		case optionLanguage:
			mx, my := mouse()
			for k, lang := range menu.languages() {
				fr := flagRect(i, k, len(menu.languages()))
				ui.DrawIco(screen, lang.flag, fr.X, fr.Y, ui.IcoState{W: fr.W, H: fr.H, On: true})
				if lang.code == app.settings.Language { // vybraný jazyk
					ui.StrokeRect(screen, ui.Rect{X: fr.X - 2, Y: fr.Y - 2, W: fr.W + 4, H: fr.H + 4}, ui.Yellow)
				} else if focus && k == menu.lang {
					ui.StrokeRect(screen, ui.Rect{X: fr.X - 2, Y: fr.Y - 2, W: fr.W + 4, H: fr.H + 4}, ui.Gray)
				}
				hover := fr.Contains(mx, my) && !input.UsingGamepad()
				if (hover || focus && k == menu.lang) && tip == "" {
					tip, tipRect = lang.name, fr
				}
			}
		case optionWeather, optionVibration, optionVSync:
			state := "Off"
			if kind == optionWeather && app.settings.Weather || kind == optionVibration && app.settings.Vibration ||
				kind == optionVSync && app.settings.VSync {
				state = "On"
			}
			gui.Text(screen, "‹ "+state+" ›", rect.X+rect.W-12, rect.Y+3, 12, c, ui.AlignRight, false)
		case optionDifficulty:
			if name := game.Difficulties[menu.world.Difficulty].Name; menu.world.Hardcore() {
				gui.Text(screen, name, rect.X+rect.W-12, rect.Y+3, 12, ui.Red, ui.AlignRight, true)
			} else {
				gui.Text(screen, "‹ "+name+" ›", rect.X+rect.W-12, rect.Y+3, 12, c, ui.AlignRight, false)
			}
		case optionMiniMap:
			gui.Text(screen, "‹ "+miniMapPosNames[app.settings.MiniMapPos]+" ›", rect.X+rect.W-12, rect.Y+3, 12, c, ui.AlignRight, false)
		case optionFPS: // posuvník: 10–120, úplně vpravo Unlimited
			bar := fpsSlider(i)
			idx := fpsIndex(app.settings.FPSLimit)
			ui.FillRect(screen, bar.X, bar.Y+1, bar.W, 6, color.NRGBA{40, 40, 40, 220})
			ui.FillRect(screen, bar.X, bar.Y+1, bar.W*idx/12, 6, color.NRGBA{230, 200, 90, 255})
			knob := bar.X + bar.W*idx/12
			ui.FillRect(screen, knob-2, bar.Y-1, 4, 10, color.NRGBA{255, 240, 190, 255})
			gui.Text(screen, fpsText(app.settings.FPSLimit), rect.X+rect.W-12, rect.Y+4, 11, c, ui.AlignRight, false)
		case optionUIScale: // posuvník: vlevo Auto, pak 50–100 %
			bar := fpsSlider(i)
			v := app.settings.UIScale
			if menu.uiDrag > 0 {
				v = menu.uiDrag - 1
			}
			ui.FillRect(screen, bar.X, bar.Y+1, bar.W, 6, color.NRGBA{40, 40, 40, 220})
			ui.FillRect(screen, bar.X, bar.Y+1, bar.W*v/6, 6, color.NRGBA{230, 200, 90, 255})
			ui.FillRect(screen, bar.X+bar.W*v/6-2, bar.Y-1, 4, 10, color.NRGBA{255, 240, 190, 255})
			txt := "Auto"
			if v > 0 {
				txt = fmt.Sprintf("%d%%", 40+v*10)
			}
			gui.Text(screen, txt, rect.X+rect.W-12, rect.Y+4, 11, c, ui.AlignRight, false)
		case optionHeroName:
			gui.Text(screen, app.heroName()+"  ›", rect.X+rect.W-12, rect.Y+3, 12, c, ui.AlignRight, false)
		default:
			gui.Text(screen, "›", rect.X+rect.W-12, rect.Y+2, 12, c, ui.AlignRight, true)
		}
	}
	if tip != "" { // popisek nad vlajkou
		w := int(gui.Measure(tip, 10, false)) + 10
		x := min(max(tipRect.X+tipRect.W/2-w/2, 4), ScreenW-w-4)
		ui.FillRect(screen, x, tipRect.Y-20, w, 15, color.NRGBA{20, 20, 28, 235})
		ui.StrokeRect(screen, ui.Rect{X: x, Y: tipRect.Y - 20, W: w, H: 15}, ui.Gray)
		gui.Text(screen, tip, x+w/2, tipRect.Y-18, 10, ui.White, ui.AlignCenter, false)
	}
}

// controlsMenu – přiřazení kláves a tlačítek ovladače. Sloupce: klávesa 1, klávesa 2, ovladač.
type controlsMenu struct {
	row, col int
	top      int
	waiting  int // > 0: čeká se na novou klávesu (odpočet do zrušení)
	msg      string
}

const (
	controlsVisible = 13
	controlsWait    = 5 * 60
)

// controlRow – řádek nastavení ovládání: nadpis skupiny (header), akce, nebo poslední „Reset to defaults“.
type controlRow struct {
	header string
	action input.Action
}

// controlRows – skupiny akcí s nadpisy (input.Groups) a nakonec výchozí nastavení (action = −1).
var controlRows = func() []controlRow {
	var rows []controlRow
	for _, group := range input.Groups {
		rows = append(rows, controlRow{header: group.Name})
		for _, action := range group.Actions {
			rows = append(rows, controlRow{action: action})
		}
	}
	return append(rows, controlRow{action: -1})
}()

func (menu *controlsMenu) rows() int { return len(controlRows) }

// step – posun kurzoru o d řádků; nadpisy se přeskočí.
func (menu *controlsMenu) step(d int) {
	n := menu.rows()
	for {
		menu.row = (menu.row + d + n) % n
		if controlRows[menu.row].header == "" {
			return
		}
	}
}

func controlsCell(row, col int) ui.Rect {
	return ui.Rect{X: 200 + 86*col, Y: 50 + 18*row, W: 82, H: 16}
}

// update vrátí true, když se obrazovka zavře.
func (menu *controlsMenu) update(app *App) bool {
	if menu.waiting > 0 {
		menu.capture(app)
		return false
	}
	n := menu.rows()
	if controlRows[menu.row].header != "" { // na začátku stojí kurzor na nadpisu
		menu.step(1)
	}
	if input.MenuBack() {
		app.settings.save()
		return true
	}
	if input.MenuUp() {
		menu.step(-1)
	}
	if input.MenuDown() {
		menu.step(1)
	}
	if input.MenuLeft() {
		menu.col = (menu.col + 2) % 3
	}
	if input.MenuRight() {
		menu.col = (menu.col + 1) % 3
	}
	menu.top = min(max(menu.top, menu.row-controlsVisible+1), menu.row)
	if menu.top > 0 && controlRows[menu.top-1].header != "" && menu.row-menu.top+1 < controlsVisible {
		menu.top-- // nadpis skupiny zůstane vidět nad první akcí
	}
	ok := input.MenuOK()
	for i := 0; i < controlsVisible && menu.top+i < n; i++ {
		if controlRows[menu.top+i].header != "" {
			continue
		}
		for c := 0; c < 3; c++ {
			if clicked(controlsCell(i, c)) {
				ok = menu.row == menu.top+i && menu.col == c
				menu.row, menu.col = menu.top+i, c
			}
		}
	}
	if menu.row == n-1 {
		if ok {
			input.SetBindings(input.Defaults())
			app.storeBindings()
			menu.msg = "Default controls restored."
			app.audio.PlaySE("UI_MenuOp")
		}
		return false
	}
	if ok {
		menu.waiting = controlsWait
		if menu.col == 2 {
			menu.msg = "Press a controller button…"
		} else {
			menu.msg = "Press a key…"
		}
		return false
	}
	if input.Act(input.Option1) { // smazání přiřazení
		bindings := input.Current()
		act := controlRows[menu.row].action
		if menu.col == 2 {
			bindings[act].Pad = input.ButtonNone
		} else {
			bindings[act].Keys[menu.col] = input.KeyNone
		}
		input.SetBindings(bindings)
		app.storeBindings()
		menu.msg = ""
	}
	return false
}

// capture čeká na stisk nové klávesy nebo tlačítka a přiřadí ho.
func (menu *controlsMenu) capture(app *App) {
	menu.waiting--
	if menu.waiting == 0 || inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonRight) {
		menu.waiting, menu.msg = 0, ""
		return
	}
	bindings := input.Current()
	act := controlRows[menu.row].action
	if menu.col == 2 {
		btn, ok := input.CaptureButton()
		if !ok {
			return
		}
		bindings[act].Pad = btn
		menu.msg = act.Label() + ": " + input.ButtonName(btn)
	} else {
		key, ok := input.CaptureKey()
		if !ok {
			return
		}
		bindings[act].Keys[menu.col] = key
		menu.msg = act.Label() + ": " + input.KeyName(key)
	}
	input.SetBindings(bindings)
	input.SuppressUntilReleased()
	app.storeBindings()
	menu.waiting = 0
	app.audio.PlaySE("UI_MenuOp")
}

func (menu *controlsMenu) draw(app *App, screen *ebiten.Image) {
	gui := app.UI
	fillScreen(screen, color.RGBA{0, 0, 0, 200})
	ui.RoundRect(screen, 8, 6, ScreenW-16, ScreenH-12)
	gui.TitleText(screen, "Controls", 20, 9, 20, ui.Yellow, ui.AlignLeft)
	for c, h := range []string{"Key", "Key 2", "Controller"} {
		rect := controlsCell(0, c)
		gui.Text(screen, h, rect.X+rect.W/2, 32, 10, ui.Gray, ui.AlignCenter, true)
	}
	bindings := input.Current()
	n := menu.rows()
	for i := 0; i < controlsVisible && menu.top+i < n; i++ {
		row := menu.top + i
		y := controlsCell(i, 0).Y
		sel := row == menu.row
		lc := ui.White
		if sel {
			lc = ui.Yellow
		}
		if h := controlRows[row].header; h != "" {
			gui.Text(screen, h, 18, y+3, 10, ui.Gray, ui.AlignLeft, true)
			ui.FillRect(screen, 18+int(gui.Measure(h, 10, true))+6, y+9, ScreenW-60-int(gui.Measure(h, 10, true)), 1, color.NRGBA{120, 120, 120, 120})
			continue
		}
		if row == n-1 {
			if sel {
				ui.FillRect(screen, 18, y, ScreenW-36, 16, color.NRGBA{255, 220, 150, 50})
			}
			gui.Text(screen, "Reset to defaults", 24, y+2, 11, lc, ui.AlignLeft, sel)
			continue
		}
		act := controlRows[row].action
		gui.Text(screen, act.Label(), 24, y+2, 11, lc, ui.AlignLeft, sel)
		for c := 0; c < 3; c++ {
			rect := controlsCell(i, c)
			if sel && c == menu.col {
				col := color.NRGBA{255, 220, 150, 60}
				if menu.waiting > 0 && menu.waiting/15%2 == 0 {
					col = color.NRGBA{255, 220, 150, 120}
				}
				ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, col)
			}
			name, nc := input.ButtonName(bindings[act].Pad), ui.White
			if c < 2 {
				name = input.KeyName(bindings[act].Keys[c])
			} else if bindings[act].Pad >= 0 && !input.HasButton(bindings[act].Pad) {
				nc = ui.Gray // tento ovladač tlačítko nemá (třeba R3)
				name += " (n/a)"
			}
			gui.Text(screen, name, rect.X+rect.W/2, rect.Y+2, 11, nc, ui.AlignCenter, false)
		}
	}
	if menu.top > 0 {
		gui.Text(screen, "▲", ScreenW/2, 40, 9, ui.Gray, ui.AlignCenter, false)
	}
	if menu.top+controlsVisible < n {
		gui.Text(screen, "▼", ScreenW/2, ScreenH-36, 9, ui.Gray, ui.AlignCenter, false)
	}
	msg := menu.msg
	if msg == "" {
		msg = input.Hints(input.Hint(input.OK, "change"), input.Hint(input.Option1, "clear"))
		if !input.GamepadConnected() {
			msg += "   (no controller connected)"
		}
	}
	gui.Text(screen, msg, ScreenW/2, ScreenH-24, 10, ui.Gray, ui.AlignCenter, false)
}

// storeBindings uloží přiřazení ovládání do nastavení.
func (app *App) storeBindings() {
	app.settings.Controls = input.Current().Export()
	app.settings.save()
}
