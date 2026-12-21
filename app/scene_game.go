package app

import (
	"fmt"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/colorm"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"inotia3/game"
	"inotia3/input"
	"inotia3/ui"
)

// gameScene – hra (STATE_EnterGame / GAMESTATE_Play): procházení světa, pauza, ukládání.
type gameScene struct {
	frozen   bool // autoshot: zastavený svět
	mini     miniMapView
	session  *game.Session
	renderer *game.Renderer
	tapDir   int
	action   bool
	attack   bool
	paused   bool
	pfocus   int
	lastMap  int
	hcFocus  int  // Hardcore po porážce: vybraná volba
	hcGone   bool // Hardcore: uložená hra už je smazaná
	qpage    int  // stránka textu úkolu
	shop     *shopMenu
	member   int // člen družiny zobrazený v menu postavy
	options  *optionsMenu
	mix      *mixMenu
	bestiary *bestiaryMenu // bestiář (z inventáře)
	tickSeen int           // world.Tick při posledním herním ticku aplikace
	stalled  bool          // na posledním herním ticku svět nepokročil (okno, volba, popup) – kreslit bez dohánění
	stats    bool          // pauza → statistiky
	dice     *diceMenu
	merc     *mercPick
	portal   *portalMenu
	mine     *mineMenu
	wmap     *worldMap
	cheat    *cheatMenu // F10
	gray     *ebiten.Image
	layer    *ebiten.Image // svět při UI size ≠ Auto (app.worldLayer)
	qfocus   int
	view     *ebiten.Image // obrazovka v tomto snímku (okno rozhovoru se kreslí na ni, ne do panelu)
	banner   string        // jméno mapy při vstupu (INSTANTMSGSYSTEM_Add v příkazu změny mapy)
	bannerT  int
	note     string
	noteT    int
	skill    int
	potion   int // rychlý lektvar 1–2 (0 = žádný)
	menu     *charMenu
}

var pauseItems = []string{"Resume", "Save game", "Statistics", "Options", "Main menu", "Quit game"}

func newGameScene(app *App, session *game.Session) *gameScene {
	scene := &gameScene{session: session, tapDir: -1, lastMap: -1, skill: -1, mini: miniMapView{on: true}}
	session.World.OnBGM = func(i int) {
		if i < 0 {
			app.audio.StopBGM()
		} else {
			app.audio.PlayBGM(i)
		}
	}
	session.World.OnBanner = func(name string) { scene.banner, scene.bannerT = name, 30 }
	session.World.OnAmbient = app.audio.PlayAmbient
	session.World.SOUNDSYSTEM_Play_BGM_AMBIENT_CURRENT() // ProcessSoundResume: hudba načtené hry
	session.World.OnQuestMsg = func(m string) { scene.say(m) }
	session.World.OnMineLevel = func() { scene.mine = &mineMenu{} }
	session.World.OnQuestChange = func(q, st int) {
		switch st {
		case game.QuestActive: // okno úkolu (QUESTSYSTEM_MakeBeginPopup)
			app.audio.PlaySE("UI_Quest")
		case game.QuestReady:
			scene.banner, scene.bannerT = "Quest Completed: "+session.World.QuestTitle(q), 45
			app.audio.PlaySE("UI_QuestComplete")
		}
	}
	session.World.OnSound = app.audio.PlaySE
	session.World.OnSoundVol = app.audio.PlaySEVol
	scene.renderer = game.NewRenderer(session.World)
	return scene
}

// inputDir vrátí směr pohybu; při více držených směrech platí naposledy stisknutý.
func (scene *gameScene) inputDir() int {
	dirs := []struct {
		a   input.Action
		dir int
	}{{input.Down, game.DirDown}, {input.Left, game.DirLeft}, {input.Up, game.DirUp}, {input.Right, game.DirRight}}
	best, bestDur := -1, 1<<30
	for _, e := range dirs {
		if d := input.Duration(e.a); d > 0 && d < bestDur {
			best, bestDur = e.dir, d
		}
	}
	return best
}

func (scene *gameScene) say(s string) { scene.note, scene.noteT = s, 45 }

func (scene *gameScene) Update(app *App) error {
	world := scene.session.World
	if app.GameTick() { // běží svět? (jinak by dohánění pozic mezi ticky postavy roztřáslo)
		defer func() { scene.stalled, scene.tickSeen = world.Tick == scene.tickSeen, world.Tick }()
	}
	if app.settings.UIScale > 0 { // stejný pohled jako v Draw (svět ve velikosti Auto), jinak kamera přeskakuje
		world.SetViewSize(WorldW, WorldH)
	} else {
		world.SetViewSize(ViewW, ViewH)
	}
	world.WeatherOn = app.settings.Weather
	for _, h := range world.TakeHaptics() { // vibrace ovladače (input)
		input.Rumble(h.Strong, h.Weak, h.Ms, h.DelayMs)
	}
	input.UpdateHaptics(app.settings.Vibration)
	if player := world.PLAYER_pActivePlayer; player != nil { // světelná lišta podle postavy
		r, g, b := player.LightColor()
		input.SetLight(r, g, b)
	}
	uiOrigin = scene.panelSpace() // nabídky a okna; HUD a lišta používají clickedView
	if scene.frozen {             // autoshot: svět stojí, aby šly vyfotit rozpracované efekty
		return nil
	}
	if scene.cheat != nil { // okno cheatů má přednost i před událostí
		if scene.cheat.update(app, scene) {
			scene.cheat = nil
		}
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF10) && !scene.paused {
		scene.cheat = &cheatMenu{}
		app.audio.PlaySE("UI_MenuOp")
		return nil
	}
	if scene.paused {
		return scene.updatePause(app)
	}
	// běžící událost, volba nebo rozhovor (GAMESTATE 13)
	if scene.updateEvent(app) {
		if app.GameTick() {
			if world.Events.Cur < 0 {
				world.GAMESTATE_ProcessDialog() // rozhovor s NPC: svět stojí
			} else {
				world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
			}
			scene.tickTimers(app)
		}
		return nil
	}
	if scene.shop != nil {
		if scene.shop.update(app, scene) {
			scene.shop = nil
		}
		return nil
	}
	if scene.mix != nil {
		if scene.mix.update(app, scene) {
			scene.mix = nil
		}
		return nil
	}
	if scene.bestiary != nil {
		if scene.bestiary.update(app, scene) {
			scene.bestiary = nil
		}
		return nil
	}
	if scene.wmap != nil {
		if scene.wmap.update(app, scene) {
			scene.wmap = nil
		}
		return nil
	}
	// konec hry (příkaz 75): závěrečný text, pak volba pokračovat
	if world.Events.EndText != "" {
		if input.MenuOK() {
			world.Events.EndText = ""
			scene.session.SAVE_Save()
		} else if input.MenuBack() {
			world.Events.EndText = ""
			scene.session.SAVE_Save()
			app.audio.PlayAmbient("")
			app.SetScene(newMenuScene(app))
		}
		return nil
	}
	if scene.dice != nil {
		if scene.dice.update(app, scene) {
			scene.dice = nil
		}
		return nil
	}
	if scene.merc != nil {
		if scene.merc.update(app, scene) {
			scene.merc = nil
		}
		return nil
	}
	if world.PopupMsg != nil {
		scene.updatePopup(app)
		return nil
	}
	if scene.portal != nil {
		if scene.portal.update(app, scene) {
			scene.portal = nil
		}
		return nil
	}
	if scene.mine != nil {
		if scene.mine.update(app, scene) {
			scene.mine = nil
		}
		return nil
	}
	if scene.menu != nil {
		if scene.menu.update(app, scene) {
			scene.menu = nil
		}
		return nil
	}
	if input.Act(input.Character) {
		scene.menu = &charMenu{}
		return nil
	}
	if f := world.Events.NPCFunc; f != nil {
		world.Events.NPCFunc = nil
		scene.openNPCFunc(app, f)
		return nil
	}
	if input.Act(input.WorldMap) {
		scene.wmap = newWorldMap(scene)
		return nil
	}
	if input.Act(input.MiniMap) {
		scene.mini.on = !scene.mini.on
	}
	if input.Act(input.Quests) {
		scene.menu = &charMenu{tab: 3}
		return nil
	}
	if input.Act(input.Inventory) {
		scene.menu = &charMenu{tab: 2}
		app.audio.PlaySE("UI_Bag_open")
		return nil
	}
	for i := 0; i < game.NumShortcuts; i++ {
		if input.Act(input.Skill1+input.Action(i)) || clickedView(hotbarRect(scene, i)) {
			scene.skill = i
		}
	}
	if input.Act(input.Menu) {
		scene.paused, scene.pfocus = true, 0
		return nil
	}
	if world.PLAYER_pActivePlayer == nil {
		if app.GameTick() {
			world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
		}
		return nil
	}
	if world.PLAYER_pActivePlayer.Dead() { // jen skutečná smrt – ne postava, kterou událost odebrala z mapy
		if world.Hardcore() { // Hardcore: uložená hra se smaže hned, Resurrection Prayer jen dovolí hrát dál
			if !scene.hcGone {
				game.DeleteSlot(scene.session.Slot)
				scene.hcGone = true
			}
			choices := scene.hardcoreChoices(world)
			scene.hcFocus = min(scene.hcFocus, len(choices)-1)
			if input.MenuUp() || input.MenuDown() {
				scene.hcFocus = (scene.hcFocus + 1) % len(choices)
				app.audio.PlaySE("UI_Menumove")
			}
			sel := -1
			if input.MenuOK() {
				sel = scene.hcFocus
			}
			for i := range choices {
				if clickedView(hardcoreRect(i)) {
					sel = i
				}
			}
			if sel >= 0 && choices[sel] == hardcoreRevive && world.WIPEOUT_UseItem() { // uloží se při přechodu na jinou mapu
				app.audio.PlaySE("UI_Health")
				scene.hcFocus, scene.hcGone = 0, false
			} else if sel >= 0 {
				app.SetScene(newMenuScene(app))
			}
			if app.GameTick() {
				world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
			}
			return nil
		}
		// porážka (GAMESTATE 33): Resurrection Prayer, nebo pokračovat od posledního uložení
		if input.Act(input.Option2) && world.WIPEOUT_UseItem() {
			app.audio.PlaySE("UI_Health")
			return nil
		}
		if input.MenuOK() || clickedView(ui.Rect{X: 0, Y: 0, W: ViewW, H: ViewH}) {
			if sess, err := game.LoadGame(app.Res, scene.session.Slot); err == nil {
				app.SetScene(newGameScene(app, sess))
			} else {
				world.Revive()
			}
		}
		if app.GameTick() {
			world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
		}
		return nil
	}
	if input.MenuOK() {
		scene.action = true
	}
	if input.Act(input.Attack) {
		scene.attack = true
	}
	if input.Act(input.QuickSave) {
		scene.save()
	}
	if input.Act(input.SwitchCharacter) && world.PARTY_SetNextActivePlayer() {
		app.audio.PlaySE("UI_MenuOp")
	}
	for k, a := range []input.Action{input.Potion1, input.Potion2} {
		if input.Act(a) || world.PotionSlots[k] > 0 && clickedView(potionRect(k)) {
			scene.potion = k + 1
		}
	}
	for i, member := range world.PARTY_pChar { // klik na společníka v rohu = převzít ovládání
		if clickedView(hudMemberRect(i)) && world.CHAR_CanBeActive(member) {
			world.PARTY_SetActivePlayer(member)
			app.audio.PlaySE("UI_MenuOp")
			break
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF12) { // ladicí prohlížeč dat (mapy, sprity, hudba, texty)
		app.SetScene(newViewerScene(app, scene))
		return nil
	}
	if d := scene.inputDir(); d >= 0 && scene.tapDir < 0 {
		scene.tapDir = d // krátké ťuknutí mezi dvěma ticky nesmí zapadnout
	}
	if app.GameTick() {
		dir := scene.inputDir()
		if dir < 0 {
			dir = scene.tapDir
		}
		world.GAMESTATE_ProcessPlay(game.Input{Dir: dir, Action: scene.action, Attack: scene.attack, Skill: scene.skill, Potion: scene.potion})
		scene.action, scene.attack, scene.tapDir, scene.skill, scene.potion = false, false, -1, -1, 0
		scene.tickTimers(app)
	}
	return nil
}

// tickTimers – odpočty nápisů a automatické uložení po změně mapy (ne během události).
func (scene *gameScene) tickTimers(app *App) {
	world := scene.session.World
	if scene.bannerT > 0 {
		scene.bannerT--
	}
	if scene.noteT > 0 {
		scene.noteT--
	}
	if world.MAP_nID != scene.lastMap && !world.EVTSYSTEM_IsActive() && world.PLAYER_pActivePlayer != nil {
		if scene.lastMap >= 0 {
			scene.session.SAVE_Save() // automatické uložení při přechodu na jinou mapu
		}
		// název mapy při každém přechodu (port; originál jen u některých – příkaz 10 události, portál),
		// pokud už ho neukázala událost
		if name := app.Res.MapName(world.MAP_nID); name != "" && scene.banner != name {
			scene.banner, scene.bannerT = name, 30
		}
		scene.lastMap = world.MAP_nID
	}
}

// Volby po porážce v Hardcore.
const (
	hardcoreRevive = iota
	hardcoreLeave
)

// hardcoreChoices – oživení jen s Resurrection Prayer v inventáři.
func (scene *gameScene) hardcoreChoices(world *game.World) []int {
	if world.INVEN_GetItemCount(game.ItemResPrayer) > 0 {
		return []int{hardcoreRevive, hardcoreLeave}
	}
	return []int{hardcoreLeave}
}

// hardcoreRect – tlačítko volby i na obrazovce porážky.
func hardcoreRect(i int) ui.Rect {
	return ui.Rect{X: ViewW/2 - 180, Y: ViewH/2 + 14 + 30*i, W: 360, H: 26}
}

func (scene *gameScene) save() {
	if err := scene.session.SAVE_Save(); err == game.ErrNoSave {
		scene.say("The game cannot be saved on this map.")
	} else if err != nil {
		scene.say("Save failed: " + err.Error())
	} else {
		scene.say("Game saved.")
	}
}

func pauseRect(i int) ui.Rect { return ui.Rect{X: ScreenW/2 - 80, Y: 96 + 30*i, W: 160, H: 26} }

func (scene *gameScene) updatePause(app *App) error {
	if scene.options != nil {
		if scene.options.update(app) {
			scene.options = nil
		}
		return nil
	}
	if scene.stats { // statistiky: zavře je jakákoli volba nebo klik
		if input.MenuBack() || input.MenuOK() || input.Act(input.Menu) || clicked(ui.Rect{W: ScreenW, H: ScreenH}) {
			scene.stats = false
		}
		return nil
	}
	n := len(pauseItems)
	if input.MenuUp() {
		scene.pfocus = (scene.pfocus + n - 1) % n
	}
	if input.MenuDown() {
		scene.pfocus = (scene.pfocus + 1) % n
	}
	if input.MouseMoved() {
		mx, my := mouse()
		for i := 0; i < n; i++ {
			if pauseRect(i).Contains(mx, my) {
				scene.pfocus = i
			}
		}
	}
	input.TrackMouse()
	sel := -1
	if input.MenuOK() {
		sel = scene.pfocus
	}
	for i := 0; i < n; i++ {
		if clicked(pauseRect(i)) {
			sel = i
		}
	}
	if input.MenuBack() || input.Act(input.Menu) {
		sel = 0
	}
	switch sel {
	case 0:
		scene.paused = false
	case 1:
		scene.save()
		scene.paused = false
	case 2:
		scene.stats = true
		app.audio.PlaySE("UI_MenuOp")
	case 3:
		scene.options = &optionsMenu{world: scene.session.World}
	case 4:
		scene.session.SAVE_Save()
		app.audio.PlayAmbient("")
		app.SetScene(newMenuScene(app))
	case 5:
		scene.session.SAVE_Save()
		app.quit = true
	}
	return nil
}

func (scene *gameScene) Draw(app *App, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	// svět: při UI size Auto přímo na obrazovku, jinak do vrstvy velikosti Auto (velikost hry se nemění)
	dst := screen
	uiW, uiH := ViewW, ViewH
	if app.settings.UIScale > 0 && (WorldW != ViewW || WorldH != ViewH) {
		if scene.layer == nil || scene.layer.Bounds().Dx() != WorldW || scene.layer.Bounds().Dy() != WorldH {
			if scene.layer != nil {
				scene.layer.Deallocate()
			}
			scene.layer = ebiten.NewImage(WorldW, WorldH)
		}
		dst, ViewW, ViewH = scene.layer, WorldW, WorldH
		app.worldLayer = scene.layer
	}
	world.SetViewSize(ViewW, ViewH)
	dst.Fill(color.Black)
	alpha := float64(app.sub) / ticksPerGameTick // podíl mezi herními ticky
	if scene.paused || scene.menu != nil || scene.shop != nil || scene.mix != nil || scene.bestiary != nil {
		alpha = 0
	}
	if world.EVTSYSTEM_IsActive() && world.Events.Cur < 0 || scene.stalled {
		alpha = 1 // rozhovor s NPC, okno volby, popup: svět stojí na aktuálních pozicích
	}
	if world.MapEffect {
		// MAP_SetEffect(1): šedý tón světa (GRP_AddColorTone → GRP_ApplyGray), např. sen v prologu
		if scene.gray == nil || scene.gray.Bounds().Dx() != ViewW || scene.gray.Bounds().Dy() != ViewH {
			scene.gray = ebiten.NewImage(ViewW, ViewH)
		}
		scene.gray.Clear()
		scene.renderer.Draw(scene.gray, alpha)
		var cm colorm.ColorM
		cm.ChangeHSV(0, 0, 1)
		colorm.DrawImage(dst, scene.gray, cm, &colorm.DrawImageOptions{})
	} else {
		scene.renderer.Draw(dst, alpha)
	}
	scene.drawEffects(app, dst)
	inEvent := world.EVTSYSTEM_IsActive()
	// jména předmětů na zemi (menším písmem, barva podle kvality) a jména padlých členů družiny
	if !inEvent {
		for _, member := range world.DeadMembers() {
			if world.CHARSYSTEM_IsInPool(member) {
				x, y := member.X+int(scene.renderer.OX), member.Y+int(scene.renderer.OY)
				gui.TextShadow(dst, world.CHAR_GetName(member), x, y-30, 9, color.RGBA{255, 180, 160, 255}, ui.AlignCenter, true)
			}
		}
		if machine := world.TutorialFusionTarget(); machine != nil { // nápověda úkolu Handmade Item 2: k Fusion Machine
			bob := int(4 * tutorialPulse(app))
			x, y := machine.X+int(scene.renderer.OX), machine.Y+int(scene.renderer.OY)
			ui.DrawIco(dst, ui.ICO_GUIDE_ARROW, x-8, y-58+bob, ui.IcoState{Alpha: 255})
		}
		for _, mapItem := range world.MAPITEMSYSTEM_pPool {
			x, y := mapItem.X+int(scene.renderer.OX), mapItem.Y+int(scene.renderer.OY)
			if mapItem.It != nil {
				name := world.ITEMSYSTEM_GetSimpleNameEx(mapItem.It)
				if mapItem.It.ID == game.ItemMoney {
					name = game.MONEY_Text(mapItem.It.Count)
				}
				gui.TextShadow(dst, name, x, y-16, 8, itemColor(world, mapItem.It), ui.AlignCenter, false)
			}
		}
	}
	if gm := world.GammaNow(); gm > 0 { // CHARBOSS_AddGammaFilter
		ui.FillRect(dst, 0, 0, ViewW, ViewH, color.NRGBA{0, 0, 0, uint8(gm * 2)})
	}
	if dst != screen { // dál už UI v souřadnicích obrazovky
		ViewW, ViewH = uiW, uiH
		screen.Clear()
	}
	if !inEvent && world.PLAYER_pActivePlayer != nil {
		scene.drawHUD(app, screen)
		scene.mini.draw(app, scene, screen)
		app.drawFPS(screen, scene.mini.left)
	}
	if a := world.NPCName.Alpha(); a > 0 && !inEvent { // jméno NPC při přiblížení (INSTANTMSG_DrawNPCName, y = 38)
		w := int(gui.Measure(world.NPCName.Text, 12, true)) + 30
		y := 30
		if player := world.PLAYER_pActivePlayer; player != nil && player.Target() != nil && player.Target().Alive() {
			y = 56 // pod ukazatelem cíle (boss), aby se nepřekrývaly
		}
		ui.FadeBandAlpha(screen, ViewW/2, y, w+50, 18, a)
		gui.TextShadow(screen, world.NPCName.Text, ViewW/2, y+2, 12, color.NRGBA{255, 255, 255, uint8(255 * a)}, ui.AlignCenter, true)
	}
	if scene.bannerT > 0 {
		// šířka pruhu podle textu (dlouhé názvy úkolů)
		w := min(max(int(gui.Measure(scene.banner, 14, true))+30, 220), ViewW-40)
		banner, size := gui.Fit(scene.banner, float64(w-20), 14, 10, true)
		ui.FadeBand(screen, ViewW/2, 52, w+60, 26)
		gui.TextShadow(screen, banner, ViewW/2, 57+int(14-size)/2, size, ui.White, ui.AlignCenter, true)
	}
	if world.Message != "" { // nápověda (návod): zalomí se podle šířky okna, roste nahoru
		lines := gui.Wrap(world.Message, float64(ViewW-60), 10) // tučné písmo je o kousek širší
		for i, line := range lines {
			gui.TextShadow(screen, line, ViewW/2, ViewH-50-13*(len(lines)-1-i), 10, ui.Yellow, ui.AlignCenter, true)
		}
	}
	if scene.noteT > 0 {
		gui.TextShadow(screen, scene.note, ViewW-6, 6, 12, ui.Yellow, ui.AlignRight, true)
	}
	if inEvent {
		scene.drawEventWorld(app, screen)
	}
	scene.drawBubbles(app, screen)
	if player := world.PLAYER_pActivePlayer; !inEvent && player != nil {
		scene.drawHotbar(app, screen)
		if player.Dead() {
			ui.FillRect(screen, 0, 0, ViewW, ViewH, color.NRGBA{60, 0, 0, 110})
			cy := ViewH/2 - 40
			gui.TextShadow(screen, "You have been defeated", ViewW/2, cy, 20, ui.Red, ui.AlignCenter, true)
			if world.Hardcore() {
				gui.TextShadow(screen, "Hardcore: your save has been deleted", ViewW/2, cy+28, 12, ui.Red, ui.AlignCenter, false)
				for i, choice := range scene.hardcoreChoices(world) {
					rect := hardcoreRect(i)
					c := ui.White
					if i == scene.hcFocus {
						ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 50})
						c = ui.Yellow
					}
					ui.StrokeRect(screen, rect, ui.Gold)
					label := "Leave and lose this world"
					if choice == hardcoreRevive {
						label = fmt.Sprintf("Revive with a Resurrection Prayer and keep playing (%d left)", world.INVEN_GetItemCount(game.ItemResPrayer))
					}
					gui.TextShadow(screen, label, rect.X+rect.W/2, rect.Y+6, 12, c, ui.AlignCenter, i == scene.hcFocus)
				}
			} else {
				gui.TextShadow(screen, "Press "+input.Name(input.OK)+" to continue from your last save", ViewW/2, cy+32, 13, ui.White, ui.AlignCenter, false)
			}
			if n := world.INVEN_GetItemCount(game.ItemResPrayer); n > 0 && !world.Hardcore() {
				gui.TextShadow(screen, fmt.Sprintf("Press %s to use a Resurrection Prayer (%d left)", input.Name(input.Option2), n), ViewW/2, cy+52, 13, ui.Yellow, ui.AlignCenter, false)
			}
		}
	}
	// hladké portréty přes výsledný obraz jen tehdy, když přes HUD nic neleží (nabídky, okna, pauza, smrt)
	if player := world.PLAYER_pActivePlayer; player == nil || player.Dead() || scene.paused || scene.menu != nil || scene.shop != nil ||
		scene.mix != nil || scene.bestiary != nil || scene.wmap != nil || scene.dice != nil || scene.merc != nil || scene.portal != nil ||
		scene.mine != nil || scene.cheat != nil || world.PopupMsg != nil || world.Events.EndText != "" {
		app.hiFaces, app.hiPlus = app.hiFaces[:0], app.hiPlus[:0]
	}
	// nabídky a okna v panelu 480 × 320
	panel := beginPanel()
	scene.view = screen // okno rozhovoru se kreslí přímo na obrazovku (přes celou šířku)
	scene.drawPanel(app, panel, inEvent)
	endPanel(screen, scene.panelSpace())
	if scene.menu != nil && scene.menu.tab == 2 && !inEvent && !scene.paused { // stavy a buffy vlevo od inventáře
		scene.menu.inv.drawBuffList(app, scene, screen, scene.panelSpace())
	}
}

// panelSpace – kde leží panel nabídek: rozhovory u spodního okraje, ostatní uprostřed.
func (scene *gameScene) panelSpace() uiSpace {
	return panelCentered(scene.session.World.EVTSYSTEM_IsActive() && scene.menu == nil && !scene.paused)
}

// drawPanel – okna události, nabídky, hlášky, konec hry a pauza (souřadnice 480 × 320).
func (scene *gameScene) drawPanel(app *App, screen *ebiten.Image, inEvent bool) {
	gui := app.UI
	world := scene.session.World
	if scene.cheat != nil {
		defer scene.cheat.draw(app, scene, screen) // nahoře přes všechno
	}
	if inEvent {
		scene.drawEvent(app, screen)
		return
	}
	if world.PLAYER_pActivePlayer == nil {
		return
	}
	if scene.menu != nil {
		scene.menu.draw(app, scene, screen)
	}
	if scene.shop != nil {
		scene.shop.draw(app, scene, screen)
	}
	if scene.mix != nil {
		scene.mix.draw(app, scene, screen)
	}
	if scene.bestiary != nil {
		scene.bestiary.draw(app, scene, screen)
	}
	if scene.wmap != nil {
		scene.wmap.draw(app, scene, screen)
	}
	if scene.dice != nil {
		scene.dice.draw(app, scene, screen)
	}
	if scene.merc != nil {
		scene.merc.draw(app, scene, screen)
	}
	if scene.portal != nil {
		scene.portal.draw(app, scene, screen)
	}
	if scene.mine != nil {
		scene.mine.draw(app, scene, screen)
	}
	if scene.session.World.PopupMsg != nil {
		scene.drawPopup(app, screen)
	}
	if t := world.Events.EndText; t != "" {
		fillScreen(screen, color.Black)
		lines := gui.RichWrap(t, ScreenW-80, 14)
		for i, l := range lines {
			gui.RichDraw(screen, [][]ui.RichSeg{l}, 40, 80+20*i, 14, 20, ui.White, colHiL, -1)
		}
		gui.Text(screen, "THE END", ScreenW/2, 40, 18, ui.Yellow, ui.AlignCenter, true)
		gui.Text(screen, input.Hints(input.Hint(input.OK, "keep playing"), input.Hint(input.Cancel, "return to the main menu")), ScreenW/2, ScreenH-30, 11, ui.Gray, ui.AlignCenter, false)
	}
	if scene.paused {
		fillScreen(screen, color.RGBA{0, 0, 0, 140})
		ui.RoundRect(screen, ScreenW/2-100, 60, 200, 30*len(pauseItems)+56)
		gui.TextShadow(screen, "Paused", ScreenW/2, 70, 15, ui.Yellow, ui.AlignCenter, true)
		for i, it := range pauseItems {
			rect := pauseRect(i)
			c := ui.White
			if i == scene.pfocus {
				ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 50})
				c = ui.Yellow
			}
			if i == 1 && !world.SAVE_IsOK() { // tady se nedá ukládat (dungeon, hraní za ???)
				c = ui.Gray
			}
			gui.Text(screen, it, ScreenW/2, rect.Y+5, 14, c, ui.AlignCenter, i == scene.pfocus)
		}
		if scene.options != nil {
			scene.options.draw(app, screen)
		}
		if scene.stats {
			scene.drawStats(app, screen)
		}
	}
}

// drawEffects – plovoucí čísla poškození (CHAR_AddDamageEffect): stoupají a mizí.
func (scene *gameScene) drawEffects(app *App, screen *ebiten.Image) {
	for _, effect := range scene.session.World.Effects {
		x := float64(effect.X) + scene.renderer.OX
		y := float64(effect.Y) + scene.renderer.OY - float64(effect.Age)*1.5
		c := effect.Color
		if effect.TTL-effect.Age < 5 {
			c.A = uint8(int(c.A) * (effect.TTL - effect.Age) / 5)
			c.R, c.G, c.B = uint8(int(c.R)*int(c.A)/255), uint8(int(c.G)*int(c.A)/255), uint8(int(c.B)*int(c.A)/255)
		}
		if effect.Small {
			if effect.Icon > 0 { // sebraný předmět: ikona vlevo od jména
				w := int(app.UI.Measure(effect.Text, 10, false))
				app.UI.DrawIcon(screen, effect.Icon-1, int(x)-w/2-18, int(y)-3, 1, float32(c.A)/255)
			}
			app.UI.TextShadow(screen, effect.Text, int(x), int(y), 10, c, ui.AlignCenter, false)
			continue
		}
		app.UI.TextShadow(screen, effect.Text, int(x), int(y), 13, c, ui.AlignCenter, true)
	}
}

// drawHUD – portrét, zdraví, mana, zkušenosti, úroveň, buffy, družina a cíl útoku.
func (scene *gameScene) drawHUD(app *App, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	player := world.PLAYER_pActivePlayer
	// kulatý portrét v rohu, vedle jméno, úroveň, malé ukazatele a buffy
	const faceSize = 36
	scene.drawPortrait(app, screen, player, 4, 4, faceSize)
	x := 4 + faceSize + 5
	gui.TextShadow(screen, world.CHAR_GetName(player), x, 2, 12, ui.Yellow, ui.AlignLeft, true)
	const barW = 64
	bar := func(y int, cur, maxv int, col color.NRGBA) {
		ui.FillRect(screen, x, y, barW, 5, color.NRGBA{20, 20, 20, 200})
		ui.FillRect(screen, x, y, gaugeWidth(cur, maxv, barW), 5, col)
		gui.TextShadow(screen, fmt.Sprintf("%d/%d", min(max(cur, 0), maxv), maxv), x+barW+4, y-3, 9, ui.White, ui.AlignLeft, false)
	}
	bar(19, player.HP, player.CHAR_GetAttr(game.AttrMaxHP), hpColor)
	bar(29, player.MP, player.CHAR_GetAttr(game.AttrMaxMP), mpColor)
	if need := player.CHAR_GetNextExperience(); need > 0 {
		ui.FillRect(screen, x, 37, barW, 3, color.NRGBA{20, 20, 20, 200})
		ui.FillRect(screen, x, 37, gaugeWidth(player.Exp, need, barW), 3, expColor)
	}
	buffX := x
	if player.SkillPoints > 0 {
		buffX = 4 + faceSize - 20 + 52 // za nápisem SKILL+
	}
	scene.drawBuffs(app, screen, player, buffX, 43)
	if player.SkillPoints > 0 {
		scene.drawSkillPlus(app, screen, 4+faceSize-20, 4+faceSize+9, 1.3)
	}
	// společníci (PARTY_DrawMember): portrét, zdraví a mana bez čísel, buffy
	for i, character := range world.PARTY_pChar {
		rect := hudMemberRect(i)
		scene.drawPortrait(app, screen, character, rect.X+2, rect.Y+1, 18)
		bx := rect.X + 23
		ui.FillRect(screen, bx, rect.Y+6, memberBarW, 3, color.NRGBA{20, 20, 20, 200})
		ui.FillRect(screen, bx, rect.Y+6, gaugeWidth(character.HP, character.CHAR_GetAttr(game.AttrMaxHP), memberBarW), 3, hpColor)
		ui.FillRect(screen, bx, rect.Y+11, memberBarW, 3, color.NRGBA{20, 20, 20, 200})
		ui.FillRect(screen, bx, rect.Y+11, gaugeWidth(character.MP, character.CHAR_GetAttr(game.AttrMaxMP), memberBarW), 3, mpColor)
		if need := character.CHAR_GetNextExperience(); need > 0 {
			ui.FillRect(screen, bx, rect.Y+15, memberBarW, 2, color.NRGBA{20, 20, 20, 200})
			ui.FillRect(screen, bx, rect.Y+15, gaugeWidth(character.Exp, need, memberBarW), 2, expColor)
		}
		scene.drawBuffs(app, screen, character, bx+memberBarW+3, rect.Y+5)
		if character.SkillPoints > 0 && character.Alive() {
			scene.drawSkillPlus(app, screen, rect.X+2+18-10, rect.Y+1+18+3, 0.65)
		}
	}
	if target := player.Target(); target != nil && target.Alive() && !target.HiddenFromPlayer() {
		scene.drawTarget(app, screen, player, target)
	}
}

// drawTarget – cíl nahoře uprostřed (GAMEPLAY_DrawUI): pruh UI2 výřez 44, u silnějších příšer (MONDATA+3)
// ozdoby 65/66, „LV.n“ vlevo od ukazatele života (UI výřezy 76/77), jméno barvou CHAR_GetTargetColor.
func (scene *gameScene) drawTarget(app *App, screen *ebiten.Image, player, target *game.Char) {
	gui := app.UI
	world := scene.session.World
	ox := ViewW/2 - ScreenW/2 // souřadnice originálu (obrazovka 480 px)
	drawGoldPart(app, screen, 44, ox+138, 1)
	if target.Kind == game.KindMonster && world.Res.Game.T("MONDATA").U8(target.Data, 3) != 0 {
		w65, _ := ui.PartSize(ui.ImgUI2, 65)
		w66, _ := ui.PartSize(ui.ImgUI2, 66)
		drawGoldPart(app, screen, 65, ViewW/2-w65/2, 1)
		drawGoldPart(app, screen, 66, ViewW/2-w66/2, 36)
	}
	nameColor := color.Color(game.CHAR_GetTargetColor(player, target)) // SCROLLTEXT_SetTarget
	if target.CHAR_IsObject() {
		nameColor = ui.White // keř, džbán, ruda
	}
	name, size := gui.Fit(target.Name(), 170, 13, 9, true)
	gui.TextShadow(screen, name, ox+240, 5, size, nameColor, ui.AlignCenter, true)
	// ukazatel života na středu pod jménem, „LV.n“ vlevo od něj (svisle na středu ukazatele)
	bg, _ := ui.Piece(ui.ImgUI, 76)
	lv := ""
	if !target.CHAR_IsObject() {
		lv = fmt.Sprintf("LV.%d", target.Level)
	}
	gx := ox + 240 - bg.W/2
	if lv != "" {
		gui.TextShadow(screen, lv, gx-4, 26+bg.H/2-5, 10, ui.White, ui.AlignRight, true) // písmena (7 px) na středu ukazatele
	}
	// GAMEPLAY_DrawGauge: podklad 76, výplň 77 v poměru života
	gui.DrawPart(screen, ui.ImgUI, 76, gx, 26, ui.PartOpts{})
	if mh := target.CHAR_GetAttr(game.AttrMaxHP); mh > 0 {
		p, _ := ui.Piece(ui.ImgUI, 77)
		p.W = gaugeWidth(target.HP, mh, p.W)
		if p.W > 0 {
			gui.DrawRegion(screen, ui.ImgUI, p, gx, 26, ui.PartOpts{})
		}
	}
}

// drawGoldPart – výřez UI2 panelu cíle přebarvený z tyrkysové do zlaté jako zbytek UI portu
// (R ← G, G ← 0,85 G, B ← 0,7 R − 0,15 G: tyrkys → zlatá, bílé linky → světle zlaté); kopie se dělá jednou.
func drawGoldPart(app *App, screen *ebiten.Image, piece, x, y int) {
	img, ok := goldParts[piece]
	if !ok {
		p, _ := ui.Piece(ui.ImgUI2, piece)
		if src := app.UI.Image(ui.ImgUI2); src != nil && p.W > 0 {
			img = ebiten.NewImage(p.W, p.H)
			var cm colorm.ColorM
			cm.SetElement(0, 0, 0)
			cm.SetElement(0, 1, 1)
			cm.SetElement(1, 1, 0.85)
			cm.SetElement(2, 0, 0.7)
			cm.SetElement(2, 1, -0.15)
			cm.SetElement(2, 2, 0)
			colorm.DrawImage(img, src.SubImage(image.Rect(p.X, p.Y, p.X+p.W, p.Y+p.H)).(*ebiten.Image), cm, &colorm.DrawImageOptions{})
		}
		goldParts[piece] = img
	}
	if img != nil {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(float64(x), float64(y))
		screen.DrawImage(img, op)
	}
}

var goldParts = map[int]*ebiten.Image{}

var (
	hpColor  = color.NRGBA{200, 40, 40, 255}
	mpColor  = color.NRGBA{50, 110, 230, 255}
	expColor = color.NRGBA{230, 200, 60, 255}
)

// memberBarW – délka ukazatelů společníka.
const memberBarW = 28

// hudMemberRect – řádek společníka pod hlavním portrétem (klepnutím se přepne postava).
func hudMemberRect(i int) ui.Rect { return ui.Rect{X: 2, Y: 56 + 22*i, W: 23 + memberBarW, H: 20} }

// drawPortrait – kulatá ikona postavy se zlatým okrajem (UI_CharacterDraw_Icon).
func (scene *gameScene) drawPortrait(app *App, screen *ebiten.Image, character *game.Char, x, y, size int) {
	world := scene.session.World
	ring, ok := portraitRings[size] // tmavý kruh pod a zlatý okraj nad portrétem: vektory jen jednou do obrázků
	if !ok {
		c, r := float32(size)/2+2, float32(size)/2
		ring[0], ring[1] = ebiten.NewImage(size+4, size+4), ebiten.NewImage(size+4, size+4)
		vector.DrawFilledCircle(ring[0], c, c, r+1, color.NRGBA{0, 0, 0, 170}, true)
		vector.StrokeCircle(ring[1], c, c, r+0.5, 1.2, ui.Gold, true)
		portraitRings[size] = ring
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(x-2), float64(y-2))
	screen.DrawImage(ring[0], op)
	if face := app.UI.PartyIcon(world.CHAR_GetPortraitIcon(character), !character.Alive(), size); face != nil {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(float64(x), float64(y))
		screen.DrawImage(face, op)
	}
	screen.DrawImage(ring[1], op)
	app.hiFaces = append(app.hiFaces, hiFace{icon: world.CHAR_GetPortraitIcon(character), x: x, y: y, size: size, dead: !character.Alive()})
}

var portraitRings = map[int][2]*ebiten.Image{}

// drawSkillPlus – nápis SKILL+ (UI výřez 79) vpravo dole u portrétu, když má postava nerozdělené body
// dovedností (UI_DrawSkillPoint: v cyklu 6 ticků 3 ticky slabší). (x, y) = levý dolní roh nápisu.
func (scene *gameScene) drawSkillPlus(app *App, screen *ebiten.Image, x, y int, scale float64) {
	_, h := ui.PartSize(ui.ImgUI, 79)
	opts := ui.PartOpts{Scale: scale}
	if app.Frame%6 <= 2 {
		opts.Alpha = 0.2
	}
	app.UI.DrawPart(screen, ui.ImgUI, 79, x, y-int(float64(h)*scale), opts)
	app.hiPlus = append(app.hiPlus, hiPlus{x: x, y: y - int(float64(h)*scale), scale: scale, alpha: 1 - opts.Alpha})
}

// drawBuffs – ikony aktivních buffů a stavů v řadě (UI_DrawBuffInfo); poslední 3 s blikají.
func (scene *gameScene) drawBuffs(app *App, screen *ebiten.Image, character *game.Char, x, y int) {
	if !character.Alive() {
		return
	}
	blinkOff := scene.session.World.Tick&2 != 0
	for _, buff := range character.UI_GetBuffInfo() {
		if buff.Left > 45 || !blinkOff {
			if ico, ok := woundIcons[buff.Wound]; ok {
				ui.DrawIco(screen, ico, x, y, ui.IcoState{})
			} else {
				app.UI.DrawRegion(screen, 3, ui.BuffIconPiece(buff.Icon), x, y, ui.PartOpts{})
			}
		}
		x += 10
	}
}

// woundIcons – ikony ran (port) u portrétu a v seznamu buffů.
var woundIcons = map[int]ui.Icon{
	game.WoundBleed: ui.ICO_BLEED, game.WoundInfection: ui.ICO_INFECTION, game.WoundBurn: ui.ICO_BURN,
	game.WoundCurse: ui.ICO_CURSE, game.WoundCorrosion: ui.ICO_CORROSION, game.WoundWeb: ui.ICO_WEB, game.WoundFrost: ui.ICO_FROST,
}

// gaugeWidth vrátí délku ukazatele hodnoty cur z maxv při plné délce full, vždy v mezích 0..full.
func gaugeWidth(cur, maxv, full int) int {
	if maxv <= 0 {
		return 0
	}
	return full * min(max(cur, 0), maxv) / maxv
}

// hotbarRect – políčko zkratky dovednosti i.
// potionRect – rychlé místo k vlevo od lišty dovedností: mezi místy je stejná mezera jako mezi
// dovednostmi, od dovedností dvojnásobná.
func potionRect(k int) ui.Rect {
	first := hotbarRect(nil, 0)
	return ui.Rect{X: first.X - 2*hotbarGap - 32 - (game.NumPotionSlots-1-k)*(32+hotbarGap), Y: first.Y, W: 32, H: 32}
}

// hotbarGap – mezera mezi místy lišty.
const hotbarGap = 8

func hotbarRect(scene *gameScene, i int) ui.Rect {
	return ui.Rect{X: ViewW/2 - 3*(32+hotbarGap) + (32+hotbarGap)*i + hotbarGap/2, Y: ViewH - 34, W: 32, H: 32}
}

// drawHotbar – lišta zkratek dovedností 1–6 s odpočtem (TouchUIView shortcut).
func (scene *gameScene) drawHotbar(app *App, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	player := world.PLAYER_pActivePlayer
	manaColor := color.RGBA{110, 170, 255, 255}
	countColor := color.RGBA{120, 230, 110, 255} // počet kusů zeleně (jako mana modře)
	timer := func(rect ui.Rect, ticks int) {
		gui.TextShadow(screen, fmt.Sprint((ticks+14)/15), rect.X+rect.W/2, rect.Y+rect.H/2-7, 12, ui.Yellow, ui.AlignCenter, true)
	}
	// slotKey – klávesa nebo ikona tlačítka ovladače vlevo nahoře u místa lišty
	slotKey := func(i int) {
		rect := hotbarRect(scene, i)
		gui.TextShadow(screen, input.SlotName(input.Skill1+input.Action(i)), rect.X+1, rect.Y-2, 8, ui.Yellow, ui.AlignLeft, true)
	}
	for i, act := range player.Shortcuts {
		rect := hotbarRect(scene, i)
		if act < 0 {
			continue // prázdné místo se nekreslí
		}
		ui.DrawIco(screen, ui.ICO_RING, rect.X, rect.Y, ui.IcoState{W: rect.W})
		if act >= game.ShortcutItem {
			id := act - game.ShortcutItem
			n := world.INVEN_GetItemCount(id)
			cd := world.ItemCooldown(id)
			gui.DrawIconEx(screen, world.ItemIcon(id), rect.X+rect.W/2-11, rect.Y+rect.H/2-11, 1.4, 1, n == 0 || cd > 0)
			gui.TextShadow(screen, fmt.Sprint(n), rect.X+rect.W, rect.Y+rect.H-10, 8, countColor, ui.AlignRight, true)
			slotKey(i)
			if cd > 0 {
				timer(rect, cd)
			}
			continue
		}
		slotKey(i)
		mana := world.ACTDATA_GetMana(act, player.SkillLevel(act))
		cd := player.SkillCooldownLeft(act)
		gray := player.MP < mana || cd > 0 // bez many nebo během odpočtu je ikona šedá
		gui.SkillIconEx(screen, world.ACTDATA_GetIcon(act), float64(rect.X+6), float64(rect.Y+6), 20, 1, gray)
		if mana > 0 {
			gui.TextShadow(screen, fmt.Sprint(mana), rect.X+rect.W, rect.Y+rect.H-10, 8, manaColor, ui.AlignRight, true)
		}
		if cd > 0 {
			timer(rect, cd)
		}
	}
	// rychlé lektvary (R, T)
	for k, id := range world.PotionSlots {
		if id <= 0 {
			continue
		}
		rect := potionRect(k)
		ui.DrawIco(screen, ui.ICO_RING, rect.X, rect.Y, ui.IcoState{W: rect.W})
		n := world.INVEN_GetItemCount(id)
		cd := world.ItemCooldown(id)
		gui.DrawIconEx(screen, world.ItemIcon(id), rect.X+rect.W/2-11, rect.Y+rect.H/2-11, 1.4, 1, n == 0 || cd > 0)
		gui.TextShadow(screen, fmt.Sprint(n), rect.X+rect.W, rect.Y+rect.H-10, 8, countColor, ui.AlignRight, true)
		gui.TextShadow(screen, input.SlotName(input.Potion1+input.Action(k)), rect.X+1, rect.Y-2, 8, ui.Yellow, ui.AlignLeft, true)
		if cd > 0 {
			timer(rect, cd)
		}
	}
}

// menuChar – člen družiny vybraný v menu postavy.
func (scene *gameScene) menuChar() *game.Char {
	ms := scene.session.World.PartyMembers()
	if len(ms) == 0 {
		return scene.session.World.PLAYER_pActivePlayer
	}
	if scene.member >= len(ms) || scene.member < 0 {
		scene.member = 0
	}
	return ms[scene.member]
}

// miniMapView – MiniMap_Draw: textura gMinimap v pravém horním rohu (na místě tlačítka
// mapy, které ji přepíná) a značky ze skillicon.png (IMGSYS skupina 3, výřezy 0–5).
type miniMapView struct {
	left int // levý okraj při posledním kreslení (baterie vedle FPS se mu vyhnou)
	on   bool
	ver  int
	tex  *ebiten.Image
}

// Polohy minimapy (Options → Minimap).
const (
	miniMapTopRight = iota
	miniMapBottomRight
	miniMapBottomLeft
	miniMapTopLeft
	miniMapPositions
)

var miniMapPosNames = [miniMapPositions]string{"Top right", "Bottom right", "Bottom left", "Top left"}

// miniMapPos – levý horní roh minimapy w × h: nahoře pod řádkem FPS, vpravo dole nad okrajem (lišta je uprostřed),
// vlevo nahoře pod portréty družiny.
func miniMapPos(pos, w, h int) (int, int) {
	switch pos {
	case miniMapBottomRight:
		return ViewW - w - 5, ViewH - h - 8
	case miniMapBottomLeft: // nad rychlými místy lektvarů (R / T)
		return 7, ViewH - h - 46
	case miniMapTopLeft:
		return 7, 104
	}
	return ViewW - w - 5, 15
}

// miniMapBob – poskakování šipek přechodů (9 snímků).
var miniMapBob = [10]int{1, 1, 2, 3, 3, 2, 1, 1, 1, 0}

func (v *miniMapView) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	world := scene.session.World
	miniMap := world.MiniMap
	v.left = ViewW
	if !v.on || miniMap == nil || world.PLAYER_pActivePlayer == nil {
		return
	}
	if v.tex == nil || v.ver != miniMap.Ver {
		// 1 px průhledný okraj navíc, aby se při zmenšení neztratil krajní sloupec a řádek
		b := miniMap.Img.Bounds()
		v.tex = ebiten.NewImage(b.Dx()+2, b.Dy()+2)
		src := ebiten.NewImageFromImage(miniMap.Img)
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(1, 1)
		v.tex.DrawImage(src, op)
		src.Deallocate()
		v.ver = miniMap.Ver
	}
	// poloha podle Options (výchozí vpravo nahoře, zarovnaná k pravému okraji i u úzké mapy)
	ox, oy := miniMapPos(app.settings.MiniMapPos, miniMap.DW, miniMap.DH)
	if app.settings.MiniMapPos == miniMapTopRight {
		v.left = ox // FPS a baterie se vyhnou jen minimapě nahoře
	}
	o := &ebiten.DrawImageOptions{}
	sc := float64(miniMap.Scale) / 100
	o.GeoM.Translate(-1, -1)
	o.GeoM.Scale(sc, sc)
	o.GeoM.Translate(float64(ox), float64(oy))
	o.Filter = ebiten.FilterLinear
	screen.DrawImage(v.tex, o)
	// zlatý okraj jako u portrétů družiny (drawPortrait): zlatá linka těsně kolem, tmavá vně
	ui.StrokeRect(screen, ui.Rect{X: ox - 2, Y: oy - 2, W: miniMap.DW + 4, H: miniMap.DH + 4}, color.NRGBA{0, 0, 0, 170})
	ui.StrokeRect(screen, ui.Rect{X: ox - 1, Y: oy - 1, W: miniMap.DW + 2, H: miniMap.DH + 2}, ui.Gold)
	pos := func(px, py int) (int, int) { // pixel mapy → minimapa
		return (px>>4)*miniMap.Cell*miniMap.Scale/100 + ox, (py>>4)*miniMap.Cell*miniMap.Scale/100 + oy
	}
	gui := app.UI
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind != game.KindNPC || character.Hidden() {
			continue
		}
		if p := game.MiniMap_GetNpcState(world.CHAR_UpdateInfoState(character)); p >= 0 {
			x, y := pos(character.X, character.Y)
			gui.DrawPart(screen, 3, p, x, y, ui.PartOpts{})
		}
	}
	x, y := pos(world.PLAYER_pActivePlayer.X, world.PLAYER_pActivePlayer.Y)
	gui.DrawPart(screen, 3, 0, x, y, ui.PartOpts{})
	f := world.Tick % 9
	for i, rect := range miniMap.Links {
		x := rect.X0*miniMap.Cell*miniMap.Scale/100 + ox + (rect.X1-rect.X0)*miniMap.Cell/2*miniMap.Scale/100
		y := rect.Y0*miniMap.Cell*miniMap.Scale/100 + oy + (rect.Y1-rect.Y0)*miniMap.Cell/2*miniMap.Scale/100
		gui.DrawPart(screen, 3, 1, x, y+miniMapBob[(i+f)%9], ui.PartOpts{})
	}
	for _, mark := range miniMap.Marks { // co čeká na sousední mapě: žlutý otazník, bublina, šedý otazník
		gui.DrawPart(screen, 3, mark.Part, mark.X*miniMap.Cell*miniMap.Scale/100>>4+ox, mark.Y*miniMap.Cell*miniMap.Scale/100>>4+oy, ui.PartOpts{})
	}
}

// worldMap – mapa světa (GAMESTATE_DrawWorldMap): WORLDMAP (9 B): mapa, sousedé nahoru/dolů/vlevo/vpravo
// (indexy WORLDMAP, −1 = nic), u16 x, u16 y na obrázku worldmap.png.
type worldMap struct {
	focus int
}

func newWorldMap(scene *gameScene) *worldMap {
	worldMapTable := scene.session.World.Res.Game.T("WORLDMAP")
	world := scene.session.World
	view := &worldMap{}
	// výběr začíná na oblasti, kde hráč stojí (MAPINFO+9 – stejně jako hlava hrdiny), ne na první položce
	if region := world.Res.Game.T("MAPINFO").S8(world.MAP_nID, 9); region >= 0 && region < worldMapTable.Count {
		view.focus = region
	}
	for i := 0; i < worldMapTable.Count; i++ {
		if worldMapTable.U8(i, 0) == world.MAP_nID {
			view.focus = i
		}
	}
	return view
}

func (view *worldMap) update(app *App, scene *gameScene) bool {
	if input.MenuBack() || input.MenuOK() || input.Act(input.WorldMap) {
		return true
	}
	worldMapTable := scene.session.World.Res.Game.T("WORLDMAP")
	move := func(off int) {
		if n := worldMapTable.S8(view.focus, off); n >= 0 && n < worldMapTable.Count {
			view.focus = n
			app.audio.PlaySE("UI_Menumove")
		}
	}
	switch {
	case input.MenuUp():
		move(1)
	case input.MenuDown():
		move(2)
	case input.MenuLeft():
		move(3)
	case input.MenuRight():
		move(4)
	}
	return false
}

func (view *worldMap) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	fillScreen(screen, color.Black)
	at := gui.Atlas("worldmap")
	if at.Img == nil {
		return
	}
	screen.DrawImage(at.Img, nil)
	// vybraná oblast: barevný výřez s obrysem z worldmap_focus.png (výřez = index WORLDMAP)
	focus := gui.Atlas("worldmap_focus")
	focus.Draw(screen, view.focus, 0, 0, false, 1)
	// hlava hrdiny uprostřed oblasti aktuální mapy (MAPINFO+9), bliká výřezy 60/61
	if region := world.Res.Game.T("MAPINFO").S8(world.MAP_nID, 9); region >= 0 && region < len(focus.Pieces) {
		r := focus.Pieces[region]
		head, ok := ui.Piece(6, 60+(world.Tick>>1)&1)
		if ok {
			head.OX, head.OY = 0, 0
			gui.DrawRegion(screen, 6, head, r.OX+r.W/2-head.W/2, r.OY+r.H/2-head.H/2, ui.PartOpts{})
		}
	}
	// název mapy na štítku vlevo nahoře (74, 77), barva 58,13,31
	worldMapTable := world.Res.Game.T("WORLDMAP")
	mapID := world.MAP_nID
	if view.focus < worldMapTable.Count {
		mapID = worldMapTable.U8(view.focus, 0)
	}
	lines := gui.Wrap(world.Res.MapName(mapID), 90, 11)
	y := 77 - (len(lines)*13-2)/2
	for _, line := range lines {
		gui.Text(screen, line, 74, y, 11, color.NRGBA{58, 13, 31, 255}, ui.AlignCenter, true)
		y += 13
	}
}
