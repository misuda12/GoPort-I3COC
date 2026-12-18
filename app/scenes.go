package app

import (
	"fmt"
	"image/color"
	"log"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"inotia3/device"
	"inotia3/game"
	"inotia3/input"
	"inotia3/res"
	"inotia3/ui"
)

// titleScene – úvodní obrazovka (STATE_EnterTitle / TITLE_Draw).
type titleScene struct{}

func newTitleScene(app *App) *titleScene {
	app.audio.PlayBGM(0) // SOUNDSYSTEM_PlayBGM_IPHONE(0) = Title
	return &titleScene{}
}

func (scene *titleScene) Update(app *App) error {
	if input.AnyInput() {
		app.audio.PlaySE("UI_MenuOp")
		app.SetScene(newMenuScene(app))
	}
	return nil
}

func (scene *titleScene) Draw(app *App, screen *ebiten.Image) {
	gui := app.UI
	f := app.Frame
	gui.DrawPart(screen, ui.ImgTitle, 0, 240, 5, ui.PartOpts{}) // DrawTitleTitle
	ang := float64((f%144)*5-90) * math.Pi / 180                // DrawTitleEffectLighten
	gx := int(math.Cos(ang)*24) + 214
	gy := int(math.Sin(ang)*24) + 149
	gui.DrawPart(screen, ui.ImgTitle, 1, gx, gy, ui.PartOpts{Additive: true})
	// DrawTitleLabelFrame / DrawTitleLabel („Touch to Start“) se nekreslí – stačí stisknout cokoli
}

// DrawBackground – DrawTitleBackground (roztahuje se přes celé okno).
func (scene *titleScene) DrawBackground(app *App, bg *ebiten.Image) {
	app.UI.DrawPart(bg, ui.ImgMainMenu, 0, 0, 0, ui.PartOpts{})
}

// menuScene – hlavní menu (STATE_EnterMenu / DrawMainMenu): pozadí a logo, textová tlačítka.
// Jméno hrdiny se mění v Options (jen odsud).
type menuScene struct {
	options *optionsMenu
	focus   int
	enter   int // mainMenuFrameCnt – snímky od vstupu (animace nástupu)
}

const (
	menuNewGame = iota
	menuContinue
	menuLocked // „???“ – zašedlé, zatím bez funkce, nejde vybrat
	menuOptions
	menuQuit
)

var menuTexts = []string{"New Game", "Continue", "???", "Options", "Quit"}

// menuEnabled – tlačítko jde vybrat (??? zatím ne).
func menuEnabled(i int) bool { return i != menuLocked }

func newMenuScene(app *App) *menuScene {
	app.audio.PlayBGM(0)
	input.TrackMouse()
	return &menuScene{}
}

// Desky tlačítek hlavního menu v MainMenu.png (mimo tabulku výřezů): tmavá a světlá, 229 × 47.
var (
	menuPlateDark  = res.UIPiece{X: 4, Y: 327, W: 229, H: 47}
	menuPlateLight = res.UIPiece{X: 5, Y: 381, W: 229, H: 47}
)

// menuPlateScale – zmenšení desek, aby se pět vešlo pod logo.
const menuPlateScale = 0.72

// folderRect – ikona v levém dolním rohu okna (i po změně velikosti, vedle ikony ovladače): otevře složku
// s nastavením, uloženými hrami a překlady. Souřadnice celého okna.
func folderRect() ui.Rect {
	x := 2
	if input.GamepadConnected() {
		x = 26
	}
	return ui.Rect{X: x, Y: ViewH - 26, W: 26, H: 24}
}

func menuRect(i int) ui.Rect {
	w, h := int(float64(menuPlateDark.W)*menuPlateScale), int(float64(menuPlateDark.H)*menuPlateScale)
	return ui.Rect{X: ScreenW/2 - w/2, Y: 124 + 37*i, W: w, H: h}
}

func (scene *menuScene) Update(app *App) error {
	if app.GameTick() {
		scene.enter++
	}
	if scene.options != nil {
		if scene.options.update(app) {
			scene.options = nil
		}
		return nil
	}
	n := len(menuTexts)
	if input.MenuUp() {
		scene.focus = (scene.focus + n - 1) % n
		if !menuEnabled(scene.focus) { // zašedlé tlačítko se přeskočí
			scene.focus = (scene.focus + n - 1) % n
		}
		app.audio.PlaySE("UI_Menumove")
	}
	if input.MenuDown() {
		scene.focus = (scene.focus + 1) % n
		if !menuEnabled(scene.focus) {
			scene.focus = (scene.focus + 1) % n
		}
		app.audio.PlaySE("UI_Menumove")
	}
	if input.MouseMoved() {
		mx, my := mouse()
		for i := 0; i < n; i++ {
			if menuRect(i).Contains(mx, my) && menuEnabled(i) {
				scene.focus = i
			}
		}
	}
	input.TrackMouse()
	sel := -1
	if input.MenuOK() {
		sel = scene.focus
	}
	for i := 0; i < n; i++ {
		if clicked(menuRect(i)) && menuEnabled(i) {
			sel = i
		}
	}
	if clickedView(folderRect()) {
		app.audio.PlaySE("UI_MenuOp")
		if err := device.OpenFolder(res.ConfigDir()); err != nil {
			log.Println("open folder:", err)
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF12) { // ladicí prohlížeč dat
		app.SetScene(newViewerScene(app, scene))
	}
	if input.MenuBack() {
		app.SetScene(newTitleScene(app))
	}
	switch sel {
	case menuNewGame:
		app.audio.PlaySE("UI_MenuOp")
		app.SetScene(newSlotScene(app, true))
	case menuContinue:
		app.audio.PlaySE("UI_MenuOp")
		app.SetScene(newSlotScene(app, false))
	case menuOptions:
		app.audio.PlaySE("UI_MenuOp")
		scene.options = &optionsMenu{heroName: true}
	case menuQuit:
		app.quit = true
	}
	return nil
}

func (scene *menuScene) Draw(app *App, screen *ebiten.Image) {
	gui := app.UI
	f := scene.enter

	// DrawMainMenuEffectCircle: kruh se otáčí (200 ticků na otáčku) a při vstupu se rozsvítí
	circleAlpha := 0.0
	if f <= 9 {
		circleAlpha = float64(100-5*f) / 100
	}
	gui.DrawPart(screen, ui.ImgTitle, 2, ScreenW/2+101, 71, ui.PartOpts{Align: ui.AlignCenter,
		Rotate: float64(360*(app.Frame%200)) / 200, Alpha: circleAlpha})

	// DrawMainMenuTitle: logo se při vstupu zmenší na 50 %
	scale, dy := 50, -11
	if f <= 8 {
		switch {
		case f <= 4:
			scale = (50 - f) * 2
		case f <= 6:
			scale = (27 - f) * 4
		default:
			scale = (6-f)*8 + 84
		}
		dy = f / -11
	}
	gui.DrawPart(screen, ui.ImgTitle, 0, ScreenW/2+152, dy+5, ui.PartOpts{Align: ui.AlignCenter, Scale: float64(scale) / 100})

	// tlačítka: desky z MainMenu.png, vybrané tmavé se světlým textem, ostatní světlé s hnědým
	for i, label := range menuTexts {
		rect := menuRect(i)
		focus := i == scene.focus
		plate, text := menuPlateLight, color.Color(color.NRGBA{70, 52, 40, 255})
		if focus {
			plate, text = menuPlateDark, color.Color(color.NRGBA{255, 226, 150, 255})
		}
		transparency := 0.0
		if !menuEnabled(i) { // zašedlé: poloprůhledná deska a šedý text
			transparency, text = 0.55, color.NRGBA{120, 112, 104, 200}
		}
		gui.DrawRegion(screen, ui.ImgMainMenu, plate, rect.X, rect.Y, ui.PartOpts{Scale: menuPlateScale, Alpha: transparency})
		gui.TitleText(screen, label, rect.X+rect.W/2, rect.Y+rect.H/2-11, 21, text, ui.AlignCenter)
	}
	if scene.options != nil {
		scene.options.draw(app, screen)
	}
}

// DrawBackground – DrawMainMenuBackground (roztahuje se přes celé okno).
func (scene *menuScene) DrawBackground(app *App, bg *ebiten.Image) {
	app.UI.DrawPart(bg, ui.ImgMainMenu, 0, 0, 0, ui.PartOpts{})
}

// slotScene – výběr pozice pro uložení (STATEMAINMENU_*SaveSlot): nová hra nebo pokračování.
type slotScene struct {
	newGame bool
	focus   int
	saves   [game.NumSlots]*game.SaveData
	errs    [game.NumSlots]error
	confirm int // -1 = žádný dotaz; jinak index pozice (přepsat / smazat)
	delete  bool
	world   *game.World // jen kvůli kreslení postav
	rend    *game.Renderer
	chars   [game.NumSlots]*game.Char
	msg     string
}

func newSlotScene(app *App, newGame bool) *slotScene {
	scene := &slotScene{newGame: newGame, confirm: -1}
	scene.world = game.NewWorld(app.Res)
	scene.rend = game.NewMenuRenderer(scene.world)
	scene.reload()
	if !newGame {
		for i, save := range scene.saves {
			if save != nil {
				scene.focus = i
				break
			}
		}
	}
	input.TrackMouse()
	return scene
}

func (scene *slotScene) reload() {
	for i := 0; i < game.NumSlots; i++ {
		scene.saves[i], scene.errs[i] = game.LoadSlot(i)
		scene.chars[i] = nil
		if save := scene.saves[i]; save != nil {
			character := scene.world.NewPlayer(save.Class)
			for k := range character.Equip {
				character.Equip[k] = -1
			}
			for k, it := range save.Equip {
				if k < len(character.Equip) {
					character.Equip[k] = it
				}
			}
			scene.chars[i] = character
		}
	}
}

func slotRect(i int) ui.Rect { return ui.Rect{X: 50, Y: 52 + 78*i, W: 380, H: 70} }

// trashRect – tlačítko koše (smazání uložené hry) vpravo na pozici.
func trashRect(i int) ui.Rect {
	rect := slotRect(i)
	return ui.Rect{X: rect.X + rect.W - 34, Y: rect.Y + rect.H/2 - 14, W: 28, H: 28}
}

func (scene *slotScene) Update(app *App) error {
	if scene.confirm >= 0 {
		yes := input.MenuOK() || clicked(ui.Rect{X: 150, Y: 180, W: 80, H: 28})
		no := input.MenuBack() || clicked(ui.Rect{X: 250, Y: 180, W: 80, H: 28})
		if yes {
			slot := scene.confirm
			scene.confirm = -1
			if scene.delete {
				game.DeleteSlot(slot)
				scene.reload()
			} else {
				app.SetScene(newClassScene(app, slot))
			}
			app.audio.PlaySE("UI_MenuOp")
		} else if no {
			scene.confirm = -1
		}
		return nil
	}
	if input.MenuUp() {
		scene.focus = (scene.focus + game.NumSlots - 1) % game.NumSlots
		app.audio.PlaySE("UI_Menumove")
	}
	if input.MenuDown() {
		scene.focus = (scene.focus + 1) % game.NumSlots
		app.audio.PlaySE("UI_Menumove")
	}
	if input.MouseMoved() {
		mx, my := mouse()
		for i := 0; i < game.NumSlots; i++ {
			if slotRect(i).Contains(mx, my) {
				scene.focus = i
			}
		}
	}
	input.TrackMouse()
	if input.MenuBack() { // dotykové tlačítko Zpět (UI2 29) vpravo nahoře není – Esc / Circle / B
		app.SetScene(newMenuScene(app))
		return nil
	}
	if input.Act(input.Option1) && scene.saves[scene.focus] != nil {
		scene.confirm, scene.delete = scene.focus, true
		return nil
	}
	for i := 0; i < game.NumSlots; i++ {
		if scene.saves[i] != nil && clicked(trashRect(i)) {
			scene.focus, scene.confirm, scene.delete = i, i, true
			return nil
		}
	}
	sel := -1
	if input.MenuOK() {
		sel = scene.focus
	}
	for i := 0; i < game.NumSlots; i++ {
		if clicked(slotRect(i)) {
			sel = i
		}
	}
	if sel < 0 {
		return nil
	}
	if scene.newGame {
		if scene.saves[sel] != nil {
			scene.confirm, scene.delete = sel, false
		} else {
			app.audio.PlaySE("UI_MenuOp")
			app.SetScene(newClassScene(app, sel))
		}
		return nil
	}
	if scene.saves[sel] == nil {
		scene.msg = "This slot is empty."
		return nil
	}
	sess, err := game.LoadGame(app.Res, sel)
	if err != nil {
		scene.msg = err.Error()
		return nil
	}
	app.audio.PlaySE("UI_MenuOp")
	app.SetScene(newGameScene(app, sess))
	return nil
}

func (scene *slotScene) Draw(app *App, screen *ebiten.Image) {
	gui := app.UI
	fillScreen(screen, color.RGBA{0, 0, 0, 90})
	title := "Continue"
	if scene.newGame {
		title = "New Game – choose a slot"
	}
	gui.DrawPart(screen, ui.ImgUI2, 44, ScreenW/2, 2, ui.PartOpts{Align: ui.AlignCenter})
	gui.TextShadow(screen, title, ScreenW/2, 12, 14, ui.White, ui.AlignCenter, true)

	for i := 0; i < game.NumSlots; i++ {
		rect := slotRect(i)
		ui.RoundRect(screen, rect.X, rect.Y, rect.W, rect.H)
		if i == scene.focus {
			ui.FillRect(screen, rect.X+2, rect.Y+2, rect.W-4, rect.H-4, color.NRGBA{255, 220, 150, 40})
		}
		gui.Text(screen, fmt.Sprintf("SLOT %d", i+1), rect.X+10, rect.Y+6, 11, ui.Yellow, ui.AlignLeft, true)
		save := scene.saves[i]
		switch {
		case scene.errs[i] != nil:
			gui.Text(screen, "Damaged save", rect.X+90, rect.Y+26, 13, ui.Red, ui.AlignLeft, false)
		case save == nil:
			gui.Text(screen, "Empty", rect.X+90, rect.Y+26, 13, ui.Gray, ui.AlignLeft, false)
		default:
			if character := scene.chars[i]; character != nil {
				scene.rend.DrawChar(screen, character, float64(rect.X+45), float64(rect.Y+60), 1)
			}
			className := res.CleanText(app.Res.Text.Get(app.Res.Game.T("CHARCLASS").U16(save.Class, 0)))
			gui.Text(screen, fmt.Sprintf("%s  Lv %d", className, save.Level), rect.X+90, rect.Y+8, 13, ui.White, ui.AlignLeft, true)
			gui.Text(screen, app.Res.MapName(save.Map), rect.X+90, rect.Y+28, 12, ui.Gray, ui.AlignLeft, false)
			t := save.PlayTime
			gui.Text(screen, fmt.Sprintf("Play time %d:%02d   Saved %s", t/3600, t/60%60, save.SavedAt.Local().Format("2006-01-02 15:04")),
				rect.X+90, rect.Y+46, 11, ui.Gray, ui.AlignLeft, false)
		}
	}
	for i := 0; i < game.NumSlots; i++ {
		if scene.saves[i] != nil {
			mx, my := mouse()
			ui.DrawIco(screen, ui.ICO_TRASH, trashRect(i).X+trashRect(i).W/2-8, trashRect(i).Y+4, ui.IcoState{On: i == scene.focus || trashRect(i).Contains(mx, my)})
		}
	}
	if scene.msg != "" {
		gui.TextShadow(screen, scene.msg, ScreenW/2, ScreenH-20, 11, ui.Gray, ui.AlignCenter, false)
	}
	if scene.confirm >= 0 {
		fillScreen(screen, color.RGBA{0, 0, 0, 120})
		ui.RoundRect(screen, 110, 120, 260, 100)
		q := fmt.Sprintf("Overwrite slot %d with a new game?", scene.confirm+1)
		if scene.delete {
			q = fmt.Sprintf("Delete the save in slot %d?", scene.confirm+1)
		}
		gui.Text(screen, q, ScreenW/2, 140, 13, ui.White, ui.AlignCenter, false)
		ui.RoundRect(screen, 150, 180, 80, 28)
		ui.RoundRect(screen, 250, 180, 80, 28)
		gui.Text(screen, "Yes", 190, 186, 13, ui.Yellow, ui.AlignCenter, true)
		gui.Text(screen, "No", 290, 186, 13, ui.White, ui.AlignCenter, true)
	}
}

// DrawBackground – pozadí hlavního menu (roztahuje se přes celé okno).
func (scene *slotScene) DrawBackground(app *App, bg *ebiten.Image) {
	app.UI.DrawPart(bg, ui.ImgMainMenu, 0, 0, 0, ui.PartOpts{})
}

// classScene – výběr třídy (STATEMAINMENU_EnterSelectClass, SELECTCLASS_*, CREATECHARACTER_*).
// Pozadí je mapa 134 (Chosen Land), třídy předvádějí NPC z CHARCLASS+15.
type classScene struct {
	slot   int
	focus  int
	world  *game.World
	rend   *game.Renderer
	chars  []*game.Char
	big    *game.Char // velká postava uprostřed (CREATECHARACTER_nPosition)
	posY   int
	limitY int
	posX   int
	desc   []string
	diff   int // obtížnost (game.Difficulties), port
}

// diffRect – volba obtížnosti pod statistikami třídy.
var diffRect = ui.Rect{X: 378, Y: 182, W: 100, H: 32}

func newClassScene(app *App, slot int) *classScene {
	scene := &classScene{slot: slot}
	scene.world = game.NewWorld(app.Res)
	scene.world.MAP_Load(134)
	scene.world.CHARSYSTEM_pPool = nil // NPC z mapy nepotřebujeme
	scene.rend = game.NewRenderer(scene.world)
	charClass := app.Res.Game.T("CHARCLASS")
	for i := 0; i < charClass.Count; i++ {
		character := scene.world.NewNPC(charClass.U16(i, 15))
		scene.chars = append(scene.chars, character)
	}
	scene.setFocus(app, 0)
	input.TrackMouse()
	return scene
}

func (scene *classScene) setFocus(app *App, i int) {
	scene.focus = i
	// CREATECHARACTER_InitPosition: postava spadne z dlaždice (9, 5) na (9, 10)
	gameMap := scene.world.Map
	bx := (ScreenW - gameMap.W*res.TileSize) / 2
	if bx < 0 {
		bx = 0
	}
	by := (ScreenH - gameMap.H*res.TileSize) / 2
	if by < 0 {
		by = 0
	}
	scene.posX = 9*16 + bx + 8
	scene.posY = 5*16 + by + 8
	scene.limitY = 10*16 + by + 8
	scene.big = scene.world.NewNPC(app.Res.Game.T("CHARCLASS").U16(i, 15))
	scene.big.Action = game.ActWalk
	// SELECTCLASS_SetDescScroll: popis třídy (CHARCLASS+2) zalomený na 140 px
	scene.desc = app.UI.Wrap(app.Res.Text.Get(app.Res.Game.T("CHARCLASS").U16(i, 2)), 150, 11)
}

var continueRect = ui.Rect{X: ScreenW/2 - 60, Y: 196, W: 120, H: 30}

func (scene *classScene) Update(app *App) error {
	n := len(scene.chars)
	if input.MenuLeft() {
		scene.setFocus(app, (scene.focus+n-1)%n)
		app.audio.PlaySE("UI_Menumove")
	}
	if input.MenuRight() {
		scene.setFocus(app, (scene.focus+1)%n)
		app.audio.PlaySE("UI_Menumove")
	}
	for i := 0; i < n; i++ {
		if w := ScreenW / 7; clicked(ui.Rect{X: w*(i+1) - w/2, Y: ScreenH - 82, W: w, H: 80}) && i != scene.focus {
			scene.setFocus(app, i)
			app.audio.PlaySE("UI_Menumove")
		}
	}
	if input.MenuBack() { // dotykové tlačítko Zpět (UI2 29) vpravo nahoře není – Esc / Circle / B
		app.SetScene(newSlotScene(app, true))
		return nil
	}
	if d := len(game.Difficulties); input.MenuUp() || input.MenuDown() || clicked(diffRect) {
		step := 1
		if input.MenuUp() {
			step = d - 1
		}
		scene.diff = (scene.diff + step) % d
		app.audio.PlaySE("UI_Menumove")
	}
	if input.MenuOK() || clicked(continueRect) {
		sess, err := game.GAME_StartNewGame(app.Res, scene.slot, scene.focus)
		if err != nil {
			return err
		}
		sess.World.Difficulty = scene.diff
		sess.SAVE_Save()
		app.audio.PlaySE("UI_MenuOp")
		app.SetScene(newGameScene(app, sess))
		return nil
	}
	if app.GameTick() {
		// CREATECHARACTER_ProcessPosition: pád o 4 px za tick
		if scene.posY < scene.limitY {
			scene.posY += 4
			if scene.posY >= scene.limitY {
				scene.posY = scene.limitY
				scene.big.Action = game.ActStand
				scene.big.Frame = 0
			}
		}
		scene.big.Frame++
		for _, character := range scene.chars {
			character.Frame++
		}
	}
	return nil
}

func (scene *classScene) Draw(app *App, screen *ebiten.Image) {
	gui := app.UI
	fillScreen(screen, color.Black)
	scene.rend.Draw(screen, 0) // STATEMAINMENU_DrawMap
	charClass := app.Res.Game.T("CHARCLASS")

	// SELECTCLASS_DrawGRP: třídy v řadě dole, tmavý pruh, zvolená třída zvýrazněná
	w := ScreenW / 7
	ui.FillRect(screen, 0, ScreenH-100, ScreenW, 113, color.RGBA{0, 0, 0, 102})
	for i, character := range scene.chars {
		x := float64(w * (i + 1))
		alpha := float32(0.55)
		if i == scene.focus {
			alpha = 1
		}
		scene.rend.DrawChar(screen, character, x, float64(ScreenH-37), alpha)
	}
	// velká postava uprostřed se stínem (sprite 154 ze skupiny UI)
	scene.rend.DrawChar(screen, scene.big, float64(scene.posX), float64(scene.posY), 1)

	// DrawSelectClassTitle
	ui.FillRect(screen, 151, 7, 180, 30, color.RGBA{0, 0, 0, 100})
	gui.DrawPart(screen, ui.ImgUI2, 44, ScreenW/2, 2, ui.PartOpts{Align: ui.AlignCenter})
	gui.TextShadow(screen, res.CleanText(app.Res.Text.Get(app.Res.Game.T("SYMBOL").U16(144, 0))), ScreenW/2, 13, 14, ui.White, ui.AlignCenter, true)

	// SELECTCLASS_DrawName + DrawDesc
	ui.RoundRect(screen, 2, 37, 170, 30+len(scene.desc)*14+18)
	gui.TextShadow(screen, res.CleanText(app.Res.Text.Get(charClass.U16(scene.focus, 0))), 12, 44, 15, ui.Yellow, ui.AlignLeft, true)
	for i, l := range scene.desc {
		gui.Text(screen, l, 12, 68+i*14, 11, ui.White, ui.AlignLeft, false)
	}

	// DrawSelectClassStatus + SELECTCLASS_DrawStat: STR DEX VIT INT MEN LUK
	ui.RoundRect(screen, 378, 53, 100, 124)
	statusInfo := app.Res.Game.T("STATUSINFO")
	for i := 0; i < 6; i++ {
		name := app.Res.EText.Get(statusInfo.U16(i, 0))
		val := "??"
		if i < 5 {
			val = fmt.Sprint(charClass.U8(scene.focus, 4+i))
		}
		y := 64 + 18*i
		gui.Text(screen, name, 392, y, 12, ui.White, ui.AlignLeft, true)
		gui.Text(screen, val, 462, y, 12, ui.Yellow, ui.AlignRight, false)
	}

	// obtížnost (port): šipky nahoru/dolů nebo klik
	ui.RoundRect(screen, diffRect.X, diffRect.Y, diffRect.W, diffRect.H)
	diffLabel, diffColor := "Difficulty", ui.Yellow
	if game.Difficulties[scene.diff].Hardcore {
		diffLabel, diffColor = "Defeat deletes the save", ui.Red
	}
	gui.Text(screen, diffLabel, diffRect.X+diffRect.W/2, diffRect.Y+3, 9, ui.Gray, ui.AlignCenter, false)
	gui.Text(screen, "‹ "+game.Difficulties[scene.diff].Name+" ›", diffRect.X+diffRect.W/2, diffRect.Y+15, 12, diffColor, ui.AlignCenter, true)

	// DrawSelectClassLowerFrame, ContinueButton, BackIcon
	gui.DrawPart(screen, ui.ImgMainMenu, 16, 0, 216, ui.PartOpts{})
	gui.DrawPart(screen, ui.ImgMainMenu, 16, 0, 303, ui.PartOpts{})
	gui.DrawPart(screen, ui.ImgUI1, 63, ScreenW/2, 200, ui.PartOpts{Align: ui.AlignCenter})
}

// maxNameLen je nejdelší jméno hrdiny.
const maxNameLen = 12

// validName – jméno smí obsahovat jen písmena a–z, A–Z, číslice a podtržítko.
func validName(name string) bool {
	if name == "" || len(name) > maxNameLen {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

// heroName vrátí nastavené jméno hrdiny (výchozí Lucio).
func (app *App) heroName() string {
	if validName(app.settings.HeroName) {
		return app.settings.HeroName
	}
	return res.HeroName
}

// nameInput – okno pro zadání jména hrdiny: textové pole, tlačítka OK a Cancel, výchozí jméno.
type nameInput struct {
	text  string
	blink int
	focus int // 0 OK, 1 Cancel, 2 Default
}

func newNameInput(name string) *nameInput { return &nameInput{text: name} }

var nameButtons = []string{"OK", "Cancel", "Default"}

func nameButtonRect(i int) ui.Rect { return ui.Rect{X: ScreenW/2 - 129 + 88*i, Y: 192, W: 82, H: 26} }

// update vrátí (jméno, true) po potvrzení, ("", true) po zrušení.
func (field *nameInput) update() (string, bool) {
	field.blink++
	for _, r := range ebiten.AppendInputChars(nil) {
		if len(field.text) < maxNameLen && validName(string(r)) {
			field.text += string(r)
			field.blink = 0
		}
	}
	if d := inpututil.KeyPressDuration(ebiten.KeyBackspace); (d == 1 || d > 20 && d%4 == 0) && field.text != "" {
		field.text = field.text[:len(field.text)-1]
		field.blink = 0
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyLeft) {
		field.focus = (field.focus + 2) % 3
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRight) || inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		field.focus = (field.focus + 1) % 3
	}
	press := -1
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) {
		press = field.focus
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		press = 1
	}
	for i := range nameButtons {
		if clicked(nameButtonRect(i)) {
			press = i
		}
	}
	switch press {
	case 0:
		if validName(field.text) {
			return field.text, true
		}
	case 1:
		return "", true
	case 2:
		field.text = res.HeroName
	}
	return "", false
}

func (field *nameInput) draw(gui *ui.UI, screen *ebiten.Image) {
	fillScreen(screen, color.RGBA{0, 0, 0, 170})
	ui.RoundRect(screen, ScreenW/2-140, 96, 280, 134)
	gui.TitleText(screen, "Hero name", ScreenW/2, 100, 22, ui.Yellow, ui.AlignCenter)
	// pole
	fx, fy, fw, fh := ScreenW/2-110, 132, 220, 28
	ui.FillRect(screen, fx, fy, fw, fh, color.NRGBA{10, 8, 5, 230})
	ui.StrokeRect(screen, ui.Rect{X: fx, Y: fy, W: fw, H: fh}, color.NRGBA{200, 170, 100, 255})
	gui.Text(screen, field.text, fx+8, fy+5, 15, ui.White, ui.AlignLeft, true)
	if field.blink/20%2 == 0 { // kurzor
		cx := fx + 9 + int(gui.Measure(field.text, 15, true))
		ui.FillRect(screen, cx, fy+5, 2, 18, ui.Yellow)
	}
	gui.Text(screen, fmt.Sprintf("%d/%d", len(field.text), maxNameLen), fx+fw-6, fy+8, 10, ui.Gray, ui.AlignRight, false)
	gui.Text(screen, "Letters, digits and _", ScreenW/2, 166, 10, ui.Gray, ui.AlignCenter, false)
	for i, label := range nameButtons {
		rect := nameButtonRect(i)
		ui.RoundRect(screen, rect.X, rect.Y, rect.W, rect.H)
		c := ui.White
		if i == field.focus {
			ui.FillRect(screen, rect.X+2, rect.Y+2, rect.W-4, rect.H-4, color.NRGBA{255, 220, 150, 60})
			c = ui.Yellow
		}
		if i == 0 && !validName(field.text) {
			c = ui.Gray
		}
		gui.TitleText(screen, label, rect.X+rect.W/2, rect.Y+3, 18, c, ui.AlignCenter)
	}
}
