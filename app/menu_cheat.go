package app

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"inotia3/game"
	"inotia3/input"
	"inotia3/ui"
)

// cheatMenu – okno cheatů (F10): předměty, postava, teleport, příběh a přepínače. Hledá se psaním,
// pohyb šipkami (písmena patří do hledání), Tab / L1 R1 přepíná karty, Esc / F10 zavře.
type cheatMenu struct {
	tab    int
	focus  int
	scroll int
	search [cheatTabs]string
	count  int // počet kusů předmětu (index do cheatCounts)
	level  int // úroveň nastavovaná na kartě Character (0 = podle postavy)
	member int
	msg    string
}

const (
	cheatItems = iota
	cheatChar
	cheatTeleport
	cheatStory
	cheatToggles
	cheatTabs
)

var cheatTabNames = [cheatTabs]string{"Items", "Character", "Teleport", "Story", "Toggles"}

var cheatCounts = []int{1, 5, 10, 50, 99}

const cheatRows = 13

func cheatRow(i int) ui.Rect { return ui.Rect{X: 20, Y: 76 + 16*i, W: ScreenW - 40, H: 15} }
func cheatTabRect(i int) ui.Rect {
	return ui.Rect{X: 20 + (ScreenW-40)/cheatTabs*i, Y: 30, W: (ScreenW-40)/cheatTabs - 4, H: 18}
}

// Pohyb jen šipkami a ovladačem – písmena (W, A, S, D …) se píšou do hledání.
func cheatKey(key ebiten.Key) bool {
	d := inpututil.KeyPressDuration(key)
	return d == 1 || d > 20 && d%4 == 0
}

// cheatEntry – jeden řádek seznamu: popis, vpravo hodnota, akce po potvrzení a změna vlevo/vpravo.
type cheatEntry struct {
	label, value string
	color        color.Color
	icon         int // ikona předmětu (ITEM_DrawEx2), 0 = bez ikony
	ok           func() string
	adjust       func(d int)
	alt          func() string // Backspace (Del): druhá akce
}

func (menu *cheatMenu) hasSearch() bool {
	return menu.tab == cheatItems || menu.tab == cheatTeleport || menu.tab == cheatStory
}

func (menu *cheatMenu) entries(app *App, scene *gameScene) []cheatEntry {
	world := scene.session.World
	var out []cheatEntry
	switch menu.tab {
	case cheatItems:
		n := cheatCounts[menu.count]
		for _, item := range world.CheatFindItems(menu.search[cheatItems]) {
			id := item.ID
			out = append(out, cheatEntry{label: item.Name, value: fmt.Sprintf("#%d", id), color: world.DESC_GetItemColor(&game.Item{ID: id}),
				icon: world.ITEM_GetIconImage(&game.Item{ID: id}) + 1, ok: func() string { return world.CheatAddItem(id, n) }})
		}
	case cheatChar:
		members := world.PartyMembers()
		if len(members) == 0 {
			return nil
		}
		menu.member = min(max(menu.member, 0), len(members)-1)
		character := members[menu.member]
		if menu.level == 0 {
			menu.level = character.Level
		}
		out = append(out,
			cheatEntry{label: "Party member to edit", value: fmt.Sprintf("< %s  (%s Lv %d) >", world.CHAR_GetName(character), character.ClassName(), character.Level), adjust: func(d int) {
				menu.member = (menu.member + d + len(members)) % len(members)
				menu.level = 0
			}},
			cheatEntry{label: "Set level", value: fmt.Sprintf("< %d >  (now %d)", menu.level, character.Level),
				adjust: func(d int) { menu.level = min(max(menu.level+d, 1), 99) },
				ok: func() string {
					world.CheatSetLevel(character, menu.level)
					return fmt.Sprintf("%s is now level %d.", world.CHAR_GetName(character), character.Level)
				}},
			cheatEntry{label: "Add skill points", value: fmt.Sprintf("+5  (now %d)", character.SkillPoints), ok: func() string {
				character.SkillPoints += 5
				return "+5 skill points."
			}},
			cheatEntry{label: "Unlock all skills", ok: func() string {
				world.CheatUnlockSkills(character)
				return "All skills unlocked."
			}},
			cheatEntry{label: "Max all unlocked skills", ok: func() string {
				world.CheatMaxSkills(character)
				return "Skills maxed."
			}},
			cheatEntry{label: "Heal and revive the party", ok: func() string {
				world.CheatHealAll()
				return "The party is fully healed."
			}},
			cheatEntry{label: "Money", value: fmt.Sprintf("+10,000  (now %s)", game.MONEY_Text(world.Inventory.Money)), ok: func() string {
				world.Inventory.Money += 10000
				return "+10,000 money."
			}},
			cheatEntry{label: "Money", value: "+1,000,000", ok: func() string {
				world.Inventory.Money += 1000000
				return "+1,000,000 money."
			}},
		)
		stat := cheatEntry{label: "Add stat points", value: fmt.Sprintf("+5  (now %d)", character.StatPoints), ok: func() string {
			character.StatPoints += 5
			return "+5 stat points."
		}}
		out = append(out[:4], append([]cheatEntry{stat}, out[4:]...)...)
		out = append(out, cheatEntry{label: "Reset skills and stat points", value: "to level " + fmt.Sprint(character.Level), ok: func() string {
			return world.CheatResetPoints(character)
		}})
		for _, id := range game.CheatCompanionIDs { // přidat společníka (i dosud nehraného); kdo je v družině, chybí
			if !world.CheatCompanionAvailable(id) {
				continue
			}
			out = append(out, cheatEntry{label: "Add companion", value: world.CheatCompanionLabel(id), color: ui.Yellow,
				ok: func() string { return world.CheatAddCompanion(id) }})
		}
	case cheatTeleport:
		for _, m := range world.CheatMaps(menu.search[cheatTeleport]) {
			id := m.ID
			c := color.Color(ui.White)
			if id == world.MAP_nID {
				c = ui.Yellow
			}
			out = append(out, cheatEntry{label: m.Name, value: fmt.Sprintf("map %d", id), color: c, ok: func() string {
				msg := world.CheatTeleport(id)
				scene.cheat = nil
				scene.say(msg)
				return msg
			}})
		}
	case cheatStory:
		if world.EVTSYSTEM_IsActive() {
			out = append(out, cheatEntry{label: "Skip the running event", color: ui.Yellow, ok: func() string {
				if world.EVTSYSTEM_Skip() {
					return "Event skipped."
				}
				return "This event cannot be skipped."
			}})
		}
		if menu.search[cheatStory] == "" {
			out = append(out, cheatEntry{label: "Repair story (restore quests from finished events)", color: ui.Yellow,
				ok: func() string { return world.CheatRepairStory() }})
			for i, cp := range game.StoryCheckpoints { // body příběhu: úroveň, výbava a předměty zůstanou
				out = append(out, cheatEntry{label: "Checkpoint: " + cp.Title, color: ui.Yellow,
					ok: func() string {
						msg := world.CheatCheckpoint(i)
						scene.cheat = nil
						scene.say(msg)
						return msg
					}})
			}
		}
		for _, q := range world.CheatQuests(menu.search[cheatStory]) {
			id := q.ID
			c := color.Color(ui.Gray)
			switch q.State {
			case game.QuestActive:
				c = ui.White
			case game.QuestReady:
				c = color.RGBA{120, 230, 120, 255}
			}
			value := game.CheatQuestStateName(q.State)
			if q.Next {
				value, c = "not completed (available now)", ui.Yellow
			}
			out = append(out, cheatEntry{label: q.Title, value: value, color: c,
				ok:  func() string { return world.CheatNextQuestState(id) },
				alt: func() string { return world.CheatResetQuest(id) }})
		}
	case cheatToggles:
		onOff := func(b bool) string {
			if b {
				return "ON"
			}
			return "off"
		}
		out = append(out,
			cheatEntry{label: "God mode (the party takes no damage)", value: onOff(world.CheatGod), ok: func() string {
				world.CheatGod = !world.CheatGod
				return "God mode " + onOff(world.CheatGod) + "."
			}},
			cheatEntry{label: "One-hit kills", value: onOff(world.CheatOneHit), ok: func() string {
				world.CheatOneHit = !world.CheatOneHit
				return "One-hit kills " + onOff(world.CheatOneHit) + "."
			}},
		)
		for _, t := range []struct {
			label string
			flag  *bool
		}{
			{"Infinite mana (skills cost no MP)", &world.CheatMana},
			{"No skill cooldowns", &world.CheatNoCooldown},
			{"Triple experience from monsters", &world.CheatExp},
			{"Five times the item drop chance", &world.CheatDrops},
			{"Fortifying and Artisan Anvil always succeed", &world.CheatSureUpgrade},
		} {
			out = append(out, cheatEntry{label: t.label, value: onOff(*t.flag), ok: func() string {
				*t.flag = !*t.flag
				return t.label + ": " + onOff(*t.flag) + "."
			}})
		}
	}
	return out
}

// update vrátí true, když se okno zavírá.
func (menu *cheatMenu) update(app *App, scene *gameScene) bool {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeyF10) || input.PadJustPressed(input.Cancel) {
		return true
	}
	world := scene.session.World
	// karty
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyTab) && ebiten.IsKeyPressed(ebiten.KeyShift), input.PadJustPressed(input.PrevTab):
		menu.tab, menu.focus, menu.scroll = (menu.tab+cheatTabs-1)%cheatTabs, 0, 0
	case inpututil.IsKeyJustPressed(ebiten.KeyTab), input.PadJustPressed(input.NextTab):
		menu.tab, menu.focus, menu.scroll = (menu.tab+1)%cheatTabs, 0, 0
	}
	for i := 0; i < cheatTabs; i++ {
		if clicked(cheatTabRect(i)) {
			menu.tab, menu.focus, menu.scroll = i, 0, 0
		}
	}
	// hledání
	backUsed := false // Backspace smazal znak hledání, nemá zároveň resetovat
	if menu.hasSearch() {
		old := menu.search[menu.tab]
		for _, r := range ebiten.AppendInputChars(nil) {
			if len(menu.search[menu.tab]) < 24 && r >= 32 && r < 127 {
				menu.search[menu.tab] += string(r)
			}
		}
		if cheatKey(ebiten.KeyBackspace) && menu.search[menu.tab] != "" {
			menu.search[menu.tab] = menu.search[menu.tab][:len(menu.search[menu.tab])-1]
			backUsed = true
		}
		if menu.search[menu.tab] != old {
			menu.focus, menu.scroll = 0, 0
		}
	}
	entries := menu.entries(app, scene)
	n := len(entries)
	if n == 0 {
		return false
	}
	switch {
	case cheatKey(ebiten.KeyArrowUp) || input.PadRepeat(input.Up):
		menu.focus = (menu.focus + n - 1) % n
	case cheatKey(ebiten.KeyArrowDown) || input.PadRepeat(input.Down):
		menu.focus = (menu.focus + 1) % n
	case cheatKey(ebiten.KeyPageUp):
		menu.focus = max(menu.focus-cheatRows, 0)
	case cheatKey(ebiten.KeyPageDown):
		menu.focus = min(menu.focus+cheatRows, n-1)
	}
	menu.focus = min(menu.focus, n-1)
	if input.MouseMoved() {
		mx, my := mouse()
		for r := 0; r < cheatRows && menu.scroll+r < n; r++ {
			if cheatRow(r).Contains(mx, my) {
				menu.focus = menu.scroll + r
			}
		}
	}
	if _, wy := ebiten.Wheel(); wy != 0 {
		menu.scroll = min(max(menu.scroll-int(wy), 0), max(n-cheatRows, 0))
	}
	if menu.focus < menu.scroll {
		menu.scroll = menu.focus
	}
	if menu.focus >= menu.scroll+cheatRows {
		menu.scroll = menu.focus - cheatRows + 1
	}
	entry := entries[menu.focus]
	d := 0
	if cheatKey(ebiten.KeyArrowLeft) || input.PadRepeat(input.Left) {
		d = -1
	}
	if cheatKey(ebiten.KeyArrowRight) || input.PadRepeat(input.Right) {
		d = 1
	}
	if d != 0 && ebiten.IsKeyPressed(ebiten.KeyShift) {
		d *= 10
	}
	switch {
	case d != 0 && menu.tab == cheatItems: // počet kusů
		menu.count = min(max(menu.count+map[bool]int{true: 1, false: -1}[d > 0], 0), len(cheatCounts)-1)
	case d != 0 && entry.adjust != nil:
		entry.adjust(d)
	}
	ok := inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) || input.PadJustPressed(input.OK)
	for r := 0; r < cheatRows && menu.scroll+r < n; r++ {
		if clicked(cheatRow(r)) {
			ok = true
			menu.focus = menu.scroll + r
			entry = entries[menu.focus]
		}
	}
	reset := inpututil.IsKeyJustPressed(ebiten.KeyBackspace) && !backUsed || inpututil.IsKeyJustPressed(ebiten.KeyDelete)
	if reset && entry.alt != nil {
		menu.msg = entry.alt()
		app.audio.PlaySE("UI_MenuOp")
	}
	if ok && entry.ok != nil {
		menu.msg = entry.ok()
		app.audio.PlaySE("UI_MenuOp")
		world.PARTY_ResetAttrUpdatedAll()
		if scene.cheat == nil { // teleport okno zavřel
			return true
		}
	}
	return false
}

func (menu *cheatMenu) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	fillScreen(screen, color.NRGBA{0, 0, 0, 200})
	ui.RoundRect(screen, 10, 8, ScreenW-20, ScreenH-16)
	gui.TitleText(screen, "Cheats", 22, 10, 16, ui.Yellow, ui.AlignLeft)
	gui.Text(screen, "F10 / "+input.Hint(input.Cancel, "close"), ScreenW-22, 13, 9, ui.Gray, ui.AlignRight, false)
	for i, name := range cheatTabNames {
		rect := cheatTabRect(i)
		c := ui.Gray
		if i == menu.tab {
			ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 50})
			c = ui.Yellow
		}
		gui.Text(screen, name, rect.X+rect.W/2, rect.Y+2, 11, c, ui.AlignCenter, i == menu.tab)
	}
	y := 54
	switch {
	case menu.hasSearch():
		text := menu.search[menu.tab]
		if app.Frame/8%2 == 0 {
			text += "_"
		}
		ui.FillRect(screen, 20, y, ScreenW-40, 17, color.NRGBA{10, 8, 5, 230})
		gui.Text(screen, "Search: "+text, 26, y+2, 11, ui.White, ui.AlignLeft, false)
		if menu.tab == cheatItems {
			gui.Text(screen, fmt.Sprintf("count < %d >", cheatCounts[menu.count]), ScreenW-26, y+2, 11, ui.Yellow, ui.AlignRight, false)
		}
	case menu.tab == cheatChar:
		gui.Text(screen, "Left / Right Change value (Shift ×10)", 26, y+2, 10, ui.Gray, ui.AlignLeft, false)
	}
	entries := menu.entries(app, scene)
	for r := 0; r < cheatRows && menu.scroll+r < len(entries); r++ {
		i := menu.scroll + r
		entry := entries[i]
		rect := cheatRow(r)
		if i == menu.focus {
			ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 60})
		}
		c := entry.color
		if c == nil {
			c = ui.White
		}
		x := rect.X + 6
		if entry.icon > 0 {
			gui.DrawItemIcon(screen, entry.icon-1, float64(rect.X+3), float64(rect.Y)+0.5, 14, 0, false)
			x += 16
		}
		room := rect.X + rect.W - 170 - x
		if entry.value == "" { // bez hodnoty vpravo smí popisek přes celý řádek
			room = rect.X + rect.W - 10 - x
		}
		label, size := gui.Fit(entry.label, float64(room), 11, 9, false)
		gui.Text(screen, label, x, rect.Y+1, size, c, ui.AlignLeft, i == menu.focus)
		gui.Text(screen, entry.value, rect.X+rect.W-6, rect.Y+1, 10, ui.Gray, ui.AlignRight, false)
	}
	if len(entries) == 0 {
		gui.Text(screen, "Nothing found.", ScreenW/2, 120, 12, ui.Gray, ui.AlignCenter, false)
	}
	if len(entries) > cheatRows {
		gui.Text(screen, fmt.Sprintf("%d–%d / %d", menu.scroll+1, min(menu.scroll+cheatRows, len(entries)), len(entries)), ScreenW-22, ScreenH-44, 9, ui.Gray, ui.AlignRight, false)
	}
	help := map[int]string{
		cheatItems:    "Type to search   ↑↓ Choose   ←→ Count   Enter Add to the inventory",
		cheatChar:     "First row: ←→ Party member the other rows apply to   Enter Apply",
		cheatTeleport: "Type to search   ↑↓ Choose   Enter Travel (not during an event)",
		cheatStory:    "Quests: Enter In progress → completed   Backspace Delete   Checkpoints keep level & items",
		cheatToggles:  "Enter Switch on / off",
	}[menu.tab]
	if strings.TrimSpace(menu.msg) != "" {
		help = menu.msg
	}
	help, size := gui.Fit(help, ScreenW-44, 10, 8, false)
	gui.Text(screen, help, ScreenW/2, ScreenH-30, size, ui.Yellow, ui.AlignCenter, false)
}
