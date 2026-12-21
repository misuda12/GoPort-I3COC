package app

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"inotia3/game"
	"inotia3/input"
	"inotia3/res"
	"inotia3/ui"
)

// Vykreslení událostí: výplň obrazovky, dialogy s portréty (EVTSYSTEM_DrawDialog), vyprávění
// (EVTSYSTEM_DrawTellCenter), bubliny nad postavami, volby (GAMESTATE_EnterChoice) a vyskakovací zprávy.

var (
	colName = color.RGBA{58, 13, 31, 255}   // jméno mluvčího (GRP_procGetPixelFromRGB(58, 13, 31))
	colText = color.RGBA{40, 28, 20, 255}   // text dialogu
	colHi   = color.RGBA{190, 60, 20, 255}  // $A … $B
	colHiL  = color.RGBA{255, 200, 90, 255} // zvýraznění na tmavém podkladu
)

// updateEvent – ovládání během události; vrací true, pokud událost spotřebovala vstup.
func (scene *gameScene) updateEvent(app *App) bool {
	world := scene.session.World
	events := world.Events
	if !world.EVTSYSTEM_IsActive() {
		return false
	}
	if events.Cur < 0 && events.Popup == "" && scene.updateNPC(app) {
		return true
	}
	if choice := events.Choice; choice != nil && events.Popup == "" {
		if input.MenuUp() {
			world.ChoiceMove(-1)
			app.audio.PlaySE("UI_Menumove")
		}
		if input.MenuDown() {
			world.ChoiceMove(1)
			app.audio.PlaySE("UI_Menumove")
		}
		for i := range choice.Options {
			if clicked(choiceRect(choice, i)) {
				world.GAMESTATE_PressKeyChoice(i)
				app.audio.PlaySE("UI_MenuOp")
				return true
			}
		}
		if input.MenuOK() {
			world.GAMESTATE_PressKeyChoice(choice.Focus)
			app.audio.PlaySE("UI_MenuOp")
		}
		return true
	}
	if input.MenuOK() || clicked(ui.Rect{X: 0, Y: 0, W: ScreenW, H: ScreenH}) {
		world.EVTSYSTEM_PressKey()
	}
	if input.MenuBack() && world.CanSkip() {
		world.EVTSYSTEM_Skip()
	}
	return true
}

func choiceRect(choice *game.ChoiceBox, i int) ui.Rect {
	h := 22
	top := ScreenH/2 - (len(choice.Options)*h)/2 + 10
	return ui.Rect{X: ScreenW/2 - 140, Y: top + i*h, W: 280, H: h - 2}
}

// drawBubbles – bubliny nad postavami (INSTANTMSGSYSTEM typ 2) i mimo události (proměna příšery pro
// úkol, boss); kreslí se až po nádechu události, aby nezčernaly.
func (scene *gameScene) drawBubbles(app *App, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	for _, bubble := range world.Bubbles {
		if bubble.C == nil || bubble.C.Hidden() || scene.session.World.OffStage(bubble.C) {
			continue
		}
		x := bubble.C.X + int(scene.renderer.OX)
		y := bubble.C.Y + int(scene.renderer.OY) - 58
		if app.worldLayer != nil { // svět v jiném měřítku než UI: poloha postavy přepočtená do UI
			x, y = x*ViewW/WorldW, (y+58)*ViewH/WorldH-58
		}
		lines := gui.Wrap(bubble.Text, 150, 11)
		bw := 0
		for _, l := range lines {
			bw = max(bw, int(gui.Measure(l, 11, false)))
		}
		bw += 4
		bh := len(lines) * 14
		bx := min(max(x-bw/2, 9), ViewW-bw-9)
		by := max(y-bh, 9)
		gui.DrawSpeechBubble(screen, bx, by, bw, bh, ui.TailDown, min(max(x-bx, 8), bw-8))
		for i, l := range lines {
			gui.Text(screen, l, bx+2, by+14*i, 11, color.Black, ui.AlignLeft, false) // GRPX_SetFontColorFromRGB(0, 0, 0)
		}
	}
}

// drawEventWorld – části události ve světě přes celou obrazovku: bubliny nad postavami, nádech a zatmívání.
func (scene *gameScene) drawEventWorld(app *App, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	events := world.Events
	// barevný nádech a výplň (zatmívání)
	if t := events.Tint; t != nil {
		ui.FillRect(screen, 0, 0, ViewW, ViewH, *t)
	}
	if events.FillTrans < 100 {
		c := events.FillColor
		c.A = uint8((100 - max(events.FillTrans, 0)) * 255 / 100)
		ui.FillRect(screen, 0, 0, ViewW, ViewH, c)
	}
	if world.CanSkip() && events.Choice == nil {
		gui.TextShadow(screen, input.Hint(input.Cancel, "skip"), ViewW-6, 4, 10, ui.Gray, ui.AlignRight, false)
	}
}

// drawEvent – okna události v panelu: portréty, texty, vyprávění, rozhovor, volby, NPC a hlášky.
func (scene *gameScene) drawEvent(app *App, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	events := world.Events
	// EventObjectSystem: portréty (příkaz 71) a texty v mřížce 5×5 (příkaz 72, TextInfo_GetCoord)
	for _, portrait := range events.Portraits {
		portrait_Draw(app, scene, screen, portrait.Portrait, 0, portrait.Left, float32(game.EventObject_Alpha(portrait.Age, portrait.Life))/100, ScreenW, ScreenH)
	}
	for _, textObj := range events.TextObjs {
		al := game.EventObject_Alpha(textObj.Age, textObj.Life)
		if al <= 0 {
			continue
		}
		lines := gui.RichWrap(textObj.Text, 200, 12)
		h := len(lines) * 16
		cw, ch := ScreenW/5, ScreenH/5
		x := min(max(textObj.X*cw+cw/2-100, 0), ScreenW-200)
		y := min(max(textObj.Y*ch+ch/2-h/2, 0), ScreenH-h)
		a8 := uint8(al * 255 / 100)
		col := color.NRGBA{0, 0, 0, a8}
		if textObj.White {
			col = color.NRGBA{255, 255, 255, a8}
		}
		gui.RichDraw(screen, lines, x, y, 12, 16, col, color.NRGBA{255, 200, 90, a8}, -1)
	}
	// vyprávění
	if n := events.Narr; n != nil && n.Alpha > 0 {
		lines := gui.RichWrap(n.Text, ScreenW-60, 15)
		col := color.NRGBA{255, 255, 255, uint8(min(n.Alpha, 100) * 255 / 100)}
		hi := color.NRGBA{255, 200, 90, col.A}
		for i, l := range lines {
			wd := 0.0
			for _, s := range l {
				wd += gui.Measure(s.S, 15, false)
			}
			gui.RichDraw(screen, [][]ui.RichSeg{l}, ScreenW/2-int(wd)/2, ScreenH/3+i*21, 15, 21, col, hi, -1)
		}
	}
	if dialog := events.Dialog; dialog != nil && dialog.Page >= 0 && events.Popup == "" {
		tx, width := scene.drawDialogFrame(app, dialog.Speaker, dialog.Name, dialog.Expr, dialog.Pages[dialog.Page])
		lines := app.UI.RichWrap(dialog.Pages[dialog.Page], width, 12)
		app.UI.RichDraw(scene.view, lines[:min(len(lines), 3)], tx, ViewH-58, 12, 17, colText, colHi, dialog.Shown)
	}
	if choice := events.Choice; choice != nil {
		scene.drawChoice(app, screen, choice)
	}
	if events.Cur < 0 && events.Popup == "" {
		scene.drawNPC(app, screen)
	}
	if events.Popup != "" {
		lines := gui.RichWrap(events.Popup, 300, 12)
		h := len(lines)*17 + 36
		y := ScreenH/2 - h/2
		ui.RoundRect(screen, ScreenW/2-170, y, 340, h)
		for i, l := range lines {
			wd := 0.0
			for _, s := range l {
				wd += gui.Measure(s.S, 12, false)
			}
			gui.RichDraw(screen, [][]ui.RichSeg{l}, ScreenW/2-int(wd)/2, y+10+17*i, 12, 17, ui.White, colHiL, -1)
		}
		gui.Text(screen, "OK", ScreenW/2, y+h-20, 11, ui.Yellow, ui.AlignCenter, true)
	}
}

// drawDialogFrame – EVTSYSTEM_DrawDialog na celou obrazovku (scene.view): papír UI3[22] přes celou šířku,
// portrét hlavní postavy u levého okraje, cizí u pravého, štítek se jménem. Bez textu jen portrét.
// Vrací x a šířku textu.
func (scene *gameScene) drawDialogFrame(app *App, speaker *game.Char, name string, expr int, text string) (int, float64) {
	gui := app.UI
	world := scene.session.World
	screen := scene.view
	ui3 := gui.Atlas("UI3")
	H, extra := ViewH, ViewW-ScreenW // o kolik je obrazovka širší než originál
	empty := strings.TrimSpace(res.CleanText(text)) == ""
	if !empty {
		_, fh := ui3.PieceSize(22)
		ui3.DrawWide(screen, 22, 0, H-fh, ViewW, 0) // celý papír roztažený: bez viditelných švů
	}
	tx, width := 30, 420.0
	if pr := world.CHARSYSTEM_FindPortrait(speaker); pr >= 0 {
		main := world.IsMain(speaker)
		portrait_Draw(app, scene, screen, pr, expr, main, 1, ViewW, H)
		if empty {
			return tx, width
		}
		plate, px := 20, 155
		tx, width = 11, 300
		if main {
			plate, px, tx, width = 21, 86, 190, 270
		}
		// kus papíru přes portrét (UI3 20/21): přechod u portrétu zůstává na místě a v původní velikosti, zbytek
		// k okraji obrazovky doplní nezvětšené (zrcadlené) kopie jeho papíru – nic není roztažené
		pw, ph := ui3.PieceSize(plate)
		if main { // hlavní postava vlevo: od přechodu doprava k okraji
			ui3.DrawExtended(screen, plate, px, H-ph, ViewW-px, 120, false)
		} else { // cizí vpravo: od levého okraje k přechodu
			ui3.DrawExtended(screen, plate, 0, H-ph, px+pw+extra, 120, true)
		}
	}
	if empty {
		return tx, width + float64(extra)
	}
	if name != "" {
		gui.Text(screen, name, tx, H-92, 13, colName, ui.AlignLeft, true)
	}
	gui.DrawPart(screen, 6, 64, tx-3, H-71, ui.PartOpts{})
	return tx, width + float64(extra)
}

// portrait_Draw – Portrait_Draw: portrét pr s výrazem expr dole vlevo (left), nebo zrcadlově vpravo.
// w, h = rozměry plochy (portrét stojí na spodním okraji, cizí u pravého).
func portrait_Draw(app *App, scene *gameScene, screen *ebiten.Image, pr, expr int, left bool, alpha float32, w, h int) {
	if alpha <= 0 {
		return
	}
	gui := app.UI
	portrait := scene.session.World.Res.Game.T("PORTRAIT")
	x, flip := 0, false
	if !left {
		x, flip = w-1, true
	}
	file := portrait.U8(pr, 5)
	base := portrait.S8(pr, 6)
	if pr == 5 && expr == 3 { // zvláštní případ v Portrait_Draw
		file, base = 7, 2
	}
	pa := gui.Atlas("portrait" + itoa(file))
	if base < 0 {
		return
	}
	pa.Draw(screen, base, x, h, flip, alpha)
	if expr >= 1 && expr <= 3 && !(pr == 5 && expr == 3) {
		if ex := portrait.S8(pr, 7+expr); ex >= 0 {
			pa.Draw(screen, ex, x, h, flip, alpha)
		}
	}
}

func (scene *gameScene) drawChoice(app *App, screen *ebiten.Image, choice *game.ChoiceBox) {
	gui := app.UI
	top := choiceRect(choice, 0).Y
	qlines := gui.RichWrap(choice.Question, 320, 12)
	qh := len(qlines) * 17
	h := qh + len(choice.Options)*22 + 22
	y := top - qh - 14
	ui.RoundRect(screen, ScreenW/2-170, y, 340, h)
	gui.RichDraw(screen, qlines, ScreenW/2-160, y+8, 12, 17, ui.White, colHiL, -1)
	for i, o := range choice.Options {
		rect := choiceRect(choice, i)
		if i == choice.Focus {
			ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 60})
		}
		gui.RichDraw(screen, gui.RichWrap(o, float64(rect.W-12), 12), rect.X+8, rect.Y+3, 12, 16, ui.White, colHiL, -1)
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	s := ""
	for i > 0 {
		s = string(rune('0'+i%10)) + s
		i /= 10
	}
	return s
}

// Okno POPUPMSG: text a tlačítka OK nebo Yes/No. Enter/mezerník potvrdí vybrané tlačítko,
// Esc zvolí Ne (u okna OK ho zavře), šipky přepínají Yes/No, kliknutí na tlačítko.

func popupLayout(gui *ui.UI, popup *game.POPUPMSG) (box ui.Rect, lines [][]ui.RichSeg, btn []ui.Rect) {
	if popup.Quest >= 0 { // okno úkolu: tlačítko OK dole na pergamenu
		return questFrame, nil, []ui.Rect{{X: ScreenW/2 - questOK.W/2, Y: questFrame.Y + questFrame.H - 50, W: questOK.W, H: questOK.H}}
	}
	lines = gui.RichWrap(popup.Text, 300, 12)
	h := len(lines)*17 + 52
	if popup.Money > 0 {
		h += 20 // řádek s cenou
	}
	box = ui.Rect{X: ScreenW/2 - 160, Y: ScreenH/2 - h/2, W: 320, H: h}
	by := box.Y + box.H - 30
	if popup.YesNo {
		btn = []ui.Rect{{X: ScreenW/2 - 80, Y: by, W: 70, H: 22}, {X: ScreenW/2 + 10, Y: by, W: 70, H: 22}}
	} else {
		btn = []ui.Rect{{X: ScreenW/2 - 35, Y: by, W: 70, H: 22}}
	}
	return
}

func (scene *gameScene) updatePopup(app *App) {
	world := scene.session.World
	popup := world.PopupMsg
	_, _, btn := popupLayout(app.UI, popup)
	if popup.YesNo && (input.MenuLeft() || input.MenuRight()) {
		popup.Focus = 1 - popup.Focus
	}
	for i, rect := range btn {
		if clicked(rect) {
			app.audio.PlaySE("UI_MenuOp")
			world.POPUPMSG_Press(i == 0)
			return
		}
	}
	switch {
	case input.MenuOK():
		app.audio.PlaySE("UI_MenuOp")
		world.POPUPMSG_Press(popup.Focus == 0)
	case input.MenuBack():
		world.POPUPMSG_Press(false)
	}
}

func (scene *gameScene) drawPopup(app *App, screen *ebiten.Image) {
	gui := app.UI
	popup := scene.session.World.PopupMsg
	if popup.Quest >= 0 {
		scene.drawQuestPopup(app, screen, popup)
		return
	}
	box, lines, btn := popupLayout(gui, popup)
	ui.RoundRect(screen, box.X, box.Y, box.W, box.H)
	gui.RichDraw(screen, lines, box.X+10, box.Y+10, 12, 17, ui.White, colHiL, -1)
	if popup.Money > 0 { // POPUPMSG_nDisplayType 2: cena pod textem
		gui.DrawMoney(screen, popup.Money, ScreenW/2, box.Y+12+len(lines)*17, 12, ui.Yellow, ui.AlignCenter, true)
	}
	labels := []string{"OK"}
	if popup.YesNo {
		labels = []string{"Yes", "No"}
	}
	for i, rect := range btn {
		c := color.NRGBA{255, 255, 255, 30}
		if i == popup.Focus {
			c = color.NRGBA{255, 220, 150, 90}
		}
		ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, c)
		gui.Text(screen, labels[i], rect.X+rect.W/2, rect.Y+4, 12, ui.White, ui.AlignCenter, i == popup.Focus)
	}
}

// Okno úkolu (POPUPMSG_nDisplayType 1: DrawPopupFrame, DrawPopupContents, DrawQuestTitle, DrawQuestRewardAll):
// pergamen z Item2.png, štítek QUEST (nový úkol) / COMPLETE (splněný) a tlačítko OK z Quest.png.
var (
	questParchment = res.UIPiece{X: 190, Y: 190, W: 296, H: 222}                     // i se stínem
	questFrame     = ui.Rect{X: ScreenW/2 - 148, Y: ScreenH/2 - 111, W: 296, H: 222} // kam se kreslí
	questPlateNew  = res.UIPiece{X: 338, Y: 357, W: 125, H: 23}                      // QUEST
	questPlateDone = res.UIPiece{X: 340, Y: 327, W: 125, H: 23}                      // COMPLETE
	questOK        = res.UIPiece{X: 254, Y: 357, W: 76, H: 23}                       // OK (světlé)
	questInk       = color.RGBA{58, 13, 31, 255}                                     // GRPX_SetFontColorFromRGB(58, 13, 31)
)

func (scene *gameScene) drawQuestPopup(app *App, screen *ebiten.Image, popup *game.POPUPMSG) {
	gui := app.UI
	world := scene.session.World
	fillScreen(screen, color.NRGBA{0, 0, 0, 110})
	frame := questFrame
	gui.DrawRegion(screen, ui.ImgItem2, questParchment, frame.X, frame.Y, ui.PartOpts{})
	plate := questPlateNew
	if popup.Reward {
		plate = questPlateDone
	}
	gui.DrawRegion(screen, ui.ImgQuest, plate, ScreenW/2-plate.W/2, frame.Y+3, ui.PartOpts{})
	// název (DrawQuestTitle: střed, víc řádků po 15 px)
	y := frame.Y + 32
	for _, l := range gui.Wrap(res.CleanText(world.QuestTitle(popup.Quest)), 230, 14) {
		gui.Text(screen, l, ScreenW/2, y, 14, questInk, ui.AlignCenter, true)
		y += 17
	}
	y += 4
	x := frame.X + 34
	if !popup.Reward {
		for _, l := range gui.RichWrap(popup.Text, 228, 12) {
			if y > frame.Y+frame.H-70 {
				break
			}
			gui.RichDraw(screen, [][]ui.RichSeg{l}, x, y, 12, 16, questInk, color.RGBA{150, 40, 20, 255}, -1)
			y += 16
		}
	} else {
		// DrawQuestRewardAll: zkušenosti, peníze a předměty s ikonou
		q := popup.Quest
		if exp := world.QuestExp(q); exp > 0 {
			gui.Text(screen, fmt.Sprintf("EXP  %d", exp), x, y, 12, questInk, ui.AlignLeft, true)
			y += 18
		}
		money, items := world.QuestRewards(q)
		if money > 0 {
			gui.DrawMoney(screen, money, x, y, 12, questInk, ui.AlignLeft, true)
			y += 18
		}
		for _, it := range items {
			if y > frame.Y+frame.H-70 {
				break
			}
			gui.DrawIcon(screen, world.ItemIcon(it.ID), x, y-2, 1, 0)
			name := world.ITEMSYSTEM_GetSimpleNameEx(&game.Item{ID: it.ID})
			if it.Value > 1 {
				name += fmt.Sprintf(" ×%d", it.Value)
			}
			gui.Text(screen, name, x+20, y, 12, questInk, ui.AlignLeft, false)
			y += 20
		}
	}
	_, _, btn := popupLayout(gui, popup)
	gui.DrawRegion(screen, ui.ImgQuest, questOK, btn[0].X, btn[0].Y, ui.PartOpts{})
}

// Nabídka NPC (NPCBOX), rozhovor o úkolu (GAMESTATE_EnterNPCQuest) a deník úkolů.

// talkBox – společný stav pro okna s textem a volbami u NPC.
type talkBox struct {
	page int
}

func (scene *gameScene) updateNPC(app *App) bool {
	world := scene.session.World
	events := world.Events
	if box := events.NPCBox; box != nil {
		n := len(box.Tasks) + 1
		if input.MenuUp() {
			box.Focus = (box.Focus + n - 1) % n
			app.audio.PlaySE("UI_Menumove")
		}
		if input.MenuDown() {
			box.Focus = (box.Focus + 1) % n
			app.audio.PlaySE("UI_Menumove")
		}
		for i := 0; i < n; i++ {
			if clicked(npcOptRect(n, i)) {
				box.Focus = i
				scene.npcChoose(app, i)
				return true
			}
		}
		if input.MenuOK() {
			scene.npcChoose(app, box.Focus)
		}
		if input.MenuBack() {
			world.GAMESTATE_PressKeyNPC(-1)
		}
		return true
	}
	if dialog := events.QuestDlg; dialog != nil {
		pages := game.SplitPages(dialog.Text)
		last := scene.qpage >= len(pages)-1
		opts := questOptions(world, dialog)
		if !last {
			if input.MenuOK() || clicked(ui.Rect{X: 0, Y: 0, W: ScreenW, H: ScreenH}) {
				scene.qpage++
			}
			if input.MenuBack() {
				world.GAMESTATE_PressKeyNPCQuest(false)
				scene.qpage = 0
			}
			return true
		}
		if input.MenuLeft() || input.MenuUp() {
			scene.qfocus = (scene.qfocus + len(opts) - 1) % len(opts)
		}
		if input.MenuRight() || input.MenuDown() {
			scene.qfocus = (scene.qfocus + 1) % len(opts)
		}
		choose := -1
		for i := range opts {
			if clicked(questOptRect(len(opts), i)) {
				choose = i
			}
		}
		if input.MenuOK() {
			choose = scene.qfocus
		}
		if input.MenuBack() {
			choose = len(opts) - 1
		}
		if choose >= 0 {
			ok := choose == 0 && len(opts) > 1
			st := world.QUESTSYSTEM_GetState(dialog.Quest)
			if ok && st == game.QuestNone && world.QuestBagFull() { // nový úkol s plným úkolovým batohem nejde
				app.audio.PlaySE("UI_Not")
				return true
			}
			world.GAMESTATE_PressKeyNPCQuest(ok)
			if ok {
				if st == game.QuestNone {
					app.audio.PlaySE("UI_Quest")
				} else {
					app.audio.PlaySE("UI_QuestComplete")
				}
			}
			scene.qpage, scene.qfocus = 0, 0
		}
		return true
	}
	return false
}

func (scene *gameScene) npcChoose(app *App, i int) {
	world := scene.session.World
	app.audio.PlaySE("UI_MenuOp")
	world.GAMESTATE_PressKeyNPC(i)
	scene.qpage, scene.qfocus = 0, 0
}

// questOptions – tlačítka rozhovoru o úkolu podle stavu.
func questOptions(world *game.World, dialog *game.QuestDialog) []string {
	switch world.QUESTSYSTEM_GetState(dialog.Quest) {
	case game.QuestNone:
		return []string{"Accept", "Decline"}
	case game.QuestReady:
		return []string{"Complete", "Later"}
	}
	return []string{"OK"}
}

func npcOptRect(n, i int) ui.Rect {
	return ui.Rect{X: 300, Y: ScreenH - 138 - (n-i)*22, W: 170, H: 20}
}

func questOptRect(n, i int) ui.Rect {
	w := 110
	x := ScreenW/2 - (n*w+(n-1)*10)/2 + i*(w+10)
	return ui.Rect{X: x, Y: ScreenH - 160, W: w, H: 24}
}

// drawTalkFrame – rám dialogu s portrétem NPC vpravo (jako EVTSYSTEM_DrawDialog pro cizí postavu).
func (scene *gameScene) drawTalkFrame(app *App, npc *game.Char, name, text string) (int, float64) {
	return scene.drawDialogFrame(app, npc, name, 0, text)
}

func (scene *gameScene) drawNPC(app *App, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	events := world.Events
	if box := events.NPCBox; box != nil {
		tx, width := scene.drawTalkFrame(app, box.NPC, world.CHAR_GetName(box.NPC), stripPages(box.Desc))
		lines := gui.RichWrap(stripPages(box.Desc), width-10, 12)
		if len(lines) > 3 {
			lines = lines[:3]
		}
		gui.RichDraw(scene.view, lines, tx, ViewH-58, 12, 17, colText, colHi, -1)
		n := len(box.Tasks) + 1
		top := npcOptRect(n, 0)
		ui.RoundRect(screen, top.X-6, top.Y-6, top.W+12, n*22+10)
		for i := 0; i < n; i++ {
			rect := npcOptRect(n, i)
			label := "Close"
			c := ui.Gray
			if i < len(box.Tasks) {
				task := box.Tasks[i]
				label = task.Label
				c = ui.White
				if task.Kind == 0 || task.Kind >= 3 {
					c = color.RGBA{255, 220, 120, 255}
				}
			}
			if i == box.Focus {
				ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 60})
			}
			label, size := gui.Fit(label, float64(rect.W-10), 12, 9, i == box.Focus)
			gui.Text(screen, label, rect.X+6, rect.Y+3, size, c, ui.AlignLeft, i == box.Focus)
		}
		return
	}
	dialog := events.QuestDlg
	if dialog == nil {
		return
	}
	pages := game.SplitPages(dialog.Text)
	if len(pages) == 0 {
		pages = []string{""}
	}
	pg := min(scene.qpage, len(pages)-1)
	tx, width := scene.drawTalkFrame(app, dialog.NPC, world.CHAR_GetName(dialog.NPC), pages[pg])
	lines := gui.RichWrap(pages[pg], width, 12)
	if len(lines) > 3 {
		lines = lines[:3]
	}
	gui.RichDraw(scene.view, lines, tx, ViewH-58, 12, 17, colText, colHi, -1)
	// okno s úkolem: název, shrnutí, postup, odměny – výška podle obsahu, nejvýš nad tlačítka
	q := dialog.Quest
	text := gui.RichWrap(world.QuestText(q, 0), ScreenW-70, 11)
	progress := world.QuestProgress(q)
	money, items := world.QuestRewards(q)
	rw := fmt.Sprintf("Reward: %d EXP", world.QuestExp(q))
	if money > 0 {
		rw += ", " + game.MONEY_Text(money)
	}
	for _, it := range items {
		rw += ", " + world.ITEMSYSTEM_GetSimpleNameEx(&game.Item{ID: it.ID})
		if it.Value > 1 {
			rw += fmt.Sprintf(" ×%d", it.Value)
		}
	}
	reward := gui.Wrap(rw, ScreenW-70, 10)
	// postup ve dvou sloupcích, když je položek víc a vejdou se do poloviny šířky
	cols := 1
	if len(progress) > 2 {
		cols = 2
		for _, p := range progress {
			if gui.Measure(p, 10, false) > float64(ScreenW-70)/2-8 {
				cols = 1
			}
		}
	}
	progH := (len(progress) + cols - 1) / cols * 13
	maxBottom := questOptRect(1, 0).Y - 6
	textRoom := (maxBottom - 8 - 32 - progH - len(reward)*13 - 10) / 15
	if len(text) > textRoom {
		text = text[:max(textRoom, 1)]
	}
	boxH := 32 + len(text)*15 + 4 + progH + len(reward)*13 + 8
	ui.RoundRect(screen, 20, 8, ScreenW-40, min(boxH, maxBottom-8))
	title, size := gui.Fit(world.QuestTitle(q), ScreenW-60, 14, 10, true)
	gui.TextShadow(screen, title, ScreenW/2, 14, size, ui.Yellow, ui.AlignCenter, true)
	y := 36
	for _, l := range text {
		gui.RichDraw(screen, [][]ui.RichSeg{l}, 34, y, 11, 15, ui.White, colHiL, -1)
		y += 15
	}
	y += 4
	colW := (ScreenW - 70) / cols
	for i, p := range progress {
		gui.Text(screen, p, 34+(i%cols)*colW, y+(i/cols)*13, 10, color.RGBA{180, 220, 255, 255}, ui.AlignLeft, false)
	}
	y += progH
	for _, l := range reward {
		gui.Text(screen, l, 34, y, 10, ui.Yellow, ui.AlignLeft, false)
		y += 13
	}
	if scene.qpage < len(pages)-1 {
		gui.Text(screen, "▼", ScreenW-24, ScreenH-20, 10, colName, ui.AlignLeft, false)
		return
	}
	opts := questOptions(world, dialog)
	full := world.QUESTSYSTEM_GetState(q) == game.QuestNone && world.QuestBagFull()
	if full {
		top := questOptRect(len(opts), 0)
		gui.TextShadow(screen, game.QuestBagFullMsg, ScreenW/2, top.Y-14, 10, ui.Red, ui.AlignCenter, true)
	}
	for i, o := range opts {
		rect := questOptRect(len(opts), i)
		ui.RoundRect(screen, rect.X, rect.Y, rect.W, rect.H)
		c := ui.White
		if i == scene.qfocus {
			ui.FillRect(screen, rect.X+2, rect.Y+2, rect.W-4, rect.H-4, color.NRGBA{255, 220, 150, 70})
			c = ui.Yellow
		}
		if full && i == 0 {
			c = ui.Gray // Accept
		}
		label, size := gui.Fit(o, float64(rect.W-10), 12, 9, true)
		gui.Text(screen, label, rect.X+rect.W/2, rect.Y+5, size, c, ui.AlignCenter, true)
	}
}

func stripPages(s string) string {
	ps := game.SplitPages(s)
	if len(ps) == 0 {
		return ""
	}
	return ps[0]
}

// drawQuestLog – deník úkolů (karta Quests v menu postavy).
func drawQuestLog(app *App, scene *gameScene, screen *ebiten.Image, focus int) {
	gui := app.UI
	world := scene.session.World
	qs := world.ActiveQuests()
	if len(qs) == 0 {
		gui.Text(screen, "No active quests.", ScreenW/2, 120, 12, ui.Gray, ui.AlignCenter, false)
		return
	}
	const rows = 13 // řádků úkolů pod sebou (44 + 18 × 13 = 278)
	top := min(max(0, focus-rows+1), max(len(qs)-rows, 0))
	drawScrollArrows(app, screen, ui.Rect{X: 14, Y: 44, W: 170, H: 17}, ui.Rect{X: 14, Y: 44 + 18*(rows-1), W: 170, H: 17}, top, rows, len(qs))
	for i, q := range qs {
		if i < top || i >= top+rows {
			continue
		}
		rect := ui.Rect{X: 14, Y: 44 + 18*(i-top), W: 170, H: 17}
		if i == focus {
			ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 50})
		}
		c := ui.White
		if world.QUESTSYSTEM_GetState(q) == game.QuestReady {
			c = color.RGBA{120, 230, 120, 255}
		}
		name, size := gui.Fit(world.QuestTitle(q), float64(rect.W-8), 11, 9, i == focus)
		gui.Text(screen, name, rect.X+4, rect.Y+2, size, c, ui.AlignLeft, i == focus)
	}
	if focus < 0 || focus >= len(qs) {
		return
	}
	q := qs[focus]
	x, y := 196, 44
	title, size := gui.Fit(world.QuestTitle(q), float64(ScreenW-x-16), 13, 10, true)
	gui.Text(screen, title, x, y, size, ui.Yellow, ui.AlignLeft, true)
	y += 20
	if world.QUESTSYSTEM_GetState(q) == game.QuestReady {
		gui.Text(screen, "Completed – report back.", x, y, 10, color.RGBA{120, 230, 120, 255}, ui.AlignLeft, false)
		y += 14
	}
	for _, l := range gui.RichWrap(world.QuestText(q, 0), 270, 11) {
		if y > 200 {
			break
		}
		gui.RichDraw(screen, [][]ui.RichSeg{l}, x, y, 11, 15, ui.White, colHiL, -1)
		y += 15
	}
	y += 4
	for _, s := range world.QuestProgress(q) {
		gui.Text(screen, s, x, y, 10, color.RGBA{180, 220, 255, 255}, ui.AlignLeft, false)
		y += 13
	}
}

// openNPCFunc – otevře funkci NPC z nabídky (obchod, výroba, portály …).
func (scene *gameScene) openNPCFunc(app *App, f *game.NPCFuncReq) {
	world := scene.session.World
	switch f.Func {
	case 0: // Break Time: odpočinek za součet úrovní družiny (RESTSTATE_Confirm) – plné zdraví a mana
		world.RESTSTATE_Confirm(func() {
			app.audio.PlaySE("UI_Health")
			scene.say("You feel refreshed.")
		})
	case 1, 2, 3, 42: // obchody a pouliční prodavač
		scene.shop = &shopMenu{shop: world.DEALSYSTEM_MakeSaleList(f.NPC), count: 1}
		app.audio.PlaySE("UI_MenuOp")
	case 37: // Recruit Mercenary (cech)
		switch {
		case world.MercBlocked():
			scene.say(world.TextData(33))
		case len(world.MercSeals()) == 0:
			scene.say(world.TextData(24))
		case world.Newbie != nil:
			scene.say(world.TextData(26))
		default:
			scene.merc = &mercPick{}
		}
	case 38: // Recruit
		if msg := world.Recruit(f.NPC); msg != "" {
			scene.say(msg)
		}
	case 39: // Discharge
		if msg := world.Discharge(f.NPC); msg != "" {
			scene.say(msg)
		}
	case 40: // View Info
		character := f.NPC
		scene.say(fmt.Sprintf("%s (%s)  Lv %d  HP %d  MP %d  STR %d DEX %d VIT %d INT %d MEN %d", world.CHAR_GetName(character), character.ClassName(), character.Level,
			character.CHAR_GetAttr(game.AttrMaxHP), character.CHAR_GetAttr(game.AttrMaxMP), character.CHAR_GetStat(0), character.CHAR_GetStat(1), character.CHAR_GetStat(2), character.CHAR_GetStat(3), character.CHAR_GetStat(4)))
	case 36: // Spirit Healer: otázka s cenou oživení
		world.REVIVER_Process()
	case 32: // Fusion Machine
		scene.mix = &mixMenu{}
	case 41: // Legendary Sword: výsledek v okně OK (POPUPMSG_CreateOKFromTextData 34/35/36)
		if msg := world.ITEMSYSTEM_ProcessLegendSword(f.NPC); msg != "" {
			world.PopupMsg = &game.POPUPMSG{Text: msg, Quest: -1}
		}
	case 47: // Portal Stone
		if len(world.Portals()) > 0 {
			scene.portal = &portalMenu{}
		}
	default:
		scene.say("This service is not available yet.")
	}
}

// portalMenu – Portal Stone (GAMESTATE_EnterPortal): seznam ostatních portálů s cenou.
type portalMenu struct {
	focus int
	msg   string
}

func (menu *portalMenu) update(app *App, scene *gameScene) bool {
	world := scene.session.World
	ds := world.Portals()
	n := len(ds) + 1 // poslední = Exit
	if input.MenuBack() {
		return true
	}
	if input.MenuUp() {
		menu.focus = (menu.focus + n - 1) % n
	}
	if input.MenuDown() {
		menu.focus = (menu.focus + 1) % n
	}
	ok := input.MenuOK()
	for i := 0; i < n; i++ {
		if clicked(portalRow(i)) {
			ok = menu.focus == i
			menu.focus = i
		}
	}
	if !ok {
		return false
	}
	if menu.focus >= len(ds) {
		return true
	}
	if msg := world.Portal_EventMap(ds[menu.focus]); msg != "" {
		menu.msg = msg
		app.audio.PlaySE("UI_Not")
		return false
	}
	app.audio.PlaySE("UI_MenuOp")
	return true
}

func portalRow(i int) ui.Rect { return ui.Rect{X: ScreenW/2 - 120, Y: 64 + 24*i, W: 240, H: 22} }

func (menu *portalMenu) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	ds := world.Portals()
	fillScreen(screen, color.NRGBA{0, 0, 0, 170})
	h := 24*(len(ds)+1) + 70
	ui.RoundRect(screen, ScreenW/2-140, 30, 280, h)
	gui.Text(screen, "Portal Stone", ScreenW/2, 38, 13, ui.Yellow, ui.AlignCenter, true)
	for i := 0; i <= len(ds); i++ {
		rect := portalRow(i)
		if i == menu.focus {
			ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 60})
		}
		if i == len(ds) {
			gui.Text(screen, "Exit", rect.X+rect.W/2, rect.Y+4, 12, ui.White, ui.AlignCenter, true)
			continue
		}
		c := ui.White
		if ds[i].Cost > world.Inventory.Money {
			c = ui.Gray
		}
		gui.Text(screen, ds[i].Name, rect.X+6, rect.Y+4, 12, c, ui.AlignLeft, i == menu.focus)
		gui.DrawMoney(screen, ds[i].Cost, rect.X+rect.W-6, rect.Y+4, 11, ui.Yellow, ui.AlignRight, false)
	}
	gui.DrawMoney(screen, world.Inventory.Money, ScreenW/2, 30+h-22, 10, ui.Gray, ui.AlignCenter, false)
	if menu.msg != "" {
		gui.TextShadow(screen, menu.msg, ScreenW/2, 30+h+6, 11, ui.Yellow, ui.AlignCenter, true)
	}
}

// mineMenu – GAMESTATE_EnterMineLevel (stav 50): volba obtížnosti Carp Deity Dungeon (SYMBOL 131–133).
type mineMenu struct {
	focus int
}

func mineRow(i int) ui.Rect { return ui.Rect{X: ScreenW/2 - 70, Y: 110 + 30*i, W: 140, H: 24} }

func (menu *mineMenu) update(app *App, scene *gameScene) bool {
	world := scene.session.World
	if input.MenuBack() {
		world.PARTY_MoveBack()
		return true
	}
	if input.MenuUp() {
		menu.focus = (menu.focus + 3) % 4
	}
	if input.MenuDown() {
		menu.focus = (menu.focus + 1) % 4
	}
	ok := input.MenuOK()
	for i := 0; i < 4; i++ {
		if clicked(mineRow(i)) {
			ok = menu.focus == i
			menu.focus = i
		}
	}
	if !ok {
		return false
	}
	app.audio.PlaySE("UI_MenuOp")
	if menu.focus == 3 {
		world.PARTY_MoveBack()
	} else {
		world.GAMESTATE_HandleEventAfterAnimation(menu.focus)
	}
	return true
}

func (menu *mineMenu) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	fillScreen(screen, color.NRGBA{0, 0, 0, 150})
	ui.RoundRect(screen, ScreenW/2-100, 70, 200, 170)
	gui.Text(screen, "Select difficulty", ScreenW/2, 80, 13, ui.Yellow, ui.AlignCenter, true)
	for i := 0; i < 4; i++ {
		rect := mineRow(i)
		if i == menu.focus {
			ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 60})
		}
		l := "Close"
		if i < 3 {
			l = res.CleanText(world.Res.Text.Get(world.Res.Game.T("SYMBOL").U16(131+i, 0)))
		}
		gui.Text(screen, l, rect.X+rect.W/2, rect.Y+5, 12, ui.White, ui.AlignCenter, i == menu.focus)
	}
}
