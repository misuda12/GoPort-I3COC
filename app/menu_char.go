package app

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"inotia3/game"
	"inotia3/input"
	"inotia3/ui"
)

// skillNextColor – nová hodnota dovednosti po zvýšení úrovně.
var skillNextColor = color.RGBA{120, 230, 110, 255}

// charMenu – postava: rozdělování bodů statistik a učení dovedností (CHARACTERMENU + SKILLMENU).
type charMenu struct {
	tab   int // 0 = statistiky, 1 = dovednosti, 2 = předměty
	focus int
	msg   string
	inv   invMenu

	discharge bool // potvrzení propuštění (karta Party)
	aiEdit    bool // úprava AI vybraného společníka
	aiFocus   int
}

var charTabs = []string{"Status", "Skills", "Items", "Quests", "Party"}

var statNames = []string{"STR", "DEX", "VIT", "INT", "MEN", "LCK"}

// shownStats – stavová obrazovka ukazuje jen prvních pět statistik; LUK se dá zjistit
// jen lektvarem štěstí (předmět 949, CHAR_ProcessLuckPotion) a nedají se do něj dávat body.
var shownStats = statNames[:5]

// mainStatColor – zelená: hlavní statistiky třídy, do kterých patří body (game.ClassMainStats).
var mainStatColor = color.RGBA{110, 230, 110, 255}

// statColor – barva názvu statistiky st postavy.
func statColor(character *game.Char, st int) color.Color {
	if character.IsMainStat(st) {
		return mainStatColor
	}
	return ui.White
}

func (menu *charMenu) update(app *App, scene *gameScene) (close bool) {
	world := scene.session.World
	player := scene.menuChar()
	if menu.tab == 4 && menu.aiEdit {
		menu.updateParty(app, scene)
		return false
	}
	if menu.tab == 2 && menu.inv.applying && input.MenuBack() {
		menu.inv.applying, menu.msg = false, ""
		return false
	}
	if input.MenuBack() || (menu.tab == 0 && input.Act(input.Character)) || (menu.tab == 2 && input.Act(input.Inventory)) || (menu.tab == 3 && input.Act(input.Quests)) {
		return true
	}
	// klávesy karet přepnou na svou kartu
	for _, k := range []struct {
		a   input.Action
		tab int
	}{{input.Character, 0}, {input.Inventory, 2}, {input.Quests, 3}} {
		if input.Act(k.a) && menu.tab != k.tab {
			menu.tab, menu.focus, menu.msg = k.tab, 0, ""
			return false
		}
	}
	if input.Act(input.NextMember) || input.Act(input.PrevMember) {
		n := len(world.PartyMembers())
		if input.Act(input.PrevMember) {
			scene.member = (scene.member + n - 1) % max(n, 1)
		} else {
			scene.member = (scene.member + 1) % max(n, 1)
		}
		menu.focus, menu.msg = 0, ""
		return false
	}
	if input.Act(input.NextTab) || input.Act(input.PrevTab) {
		if input.Act(input.PrevTab) {
			menu.tab = (menu.tab + len(charTabs) - 1) % len(charTabs)
		} else {
			menu.tab = (menu.tab + 1) % len(charTabs)
		}
		menu.focus, menu.msg = 0, ""
		return false
	}
	for i := range charTabs {
		if clicked(ui.Rect{X: 14 + 72*i, Y: 18, W: 68, H: 18}) { // záložka
			menu.tab, menu.focus, menu.msg = i, 0, ""
			return false
		}
	}
	if menu.tab == 2 {
		menu.inv.update(app, scene, menu)
		return false
	}
	if menu.tab == 4 {
		menu.updateParty(app, scene)
		return false
	}
	if menu.tab == 3 {
		n := len(world.ActiveQuests())
		if n > 0 {
			if input.MenuUp() {
				menu.focus = (menu.focus + n - 1) % n
			}
			if input.MenuDown() {
				menu.focus = (menu.focus + 1) % n
			}
		}
		return false
	}
	n := len(shownStats)
	skills := world.ClassSkills(player.Class)
	if menu.tab == 1 {
		n = len(skills)
	}
	if input.MenuUp() {
		menu.focus = (menu.focus + n - 1) % n
	}
	if input.MenuDown() {
		menu.focus = (menu.focus + 1) % n
	}
	if input.MouseMoved() {
		mx, my := mouse()
		for i := 0; i < n; i++ {
			if menu.rowRect(i).Contains(mx, my) {
				menu.focus = i
			}
		}
	}
	input.TrackMouse()
	ok := input.MenuOK()
	for i := 0; i < n; i++ {
		if clicked(menu.rowRect(i)) {
			menu.focus, ok = i, true
		}
	}
	if menu.tab == 0 && input.Act(input.Option1) && world.IsMercenary(player) {
		menu.msg = world.Discharge(player)
		scene.member = 0
		return false
	}
	if menu.tab == 0 {
		if ok {
			if player.CHAR_UseStatusPoint(menu.focus) { // i společníci (originál: text 74, jen hrdina)
				app.audio.PlaySE("UI_MenuOp")
				menu.msg = ""
			} else {
				menu.msg = "No status points."
			}
		}
		return false
	}
	if menu.focus >= len(skills) {
		return false
	}
	skill := skills[menu.focus]
	if ok {
		if can, why := player.CanLearn(skill); can {
			player.SKILLMENU_LearnSkill(skill)
			app.audio.PlaySE("UI_Skill")
			menu.msg = "Learned " + world.ActName(skill.Act) + "."
		} else {
			menu.msg = why
		}
	}
	// přiřazení na lištu dovedností
	if !skill.Passive && player.SkillLevel(skill.Act) > 0 {
		if msg := assignShortcut(player, skill.Act, world.ActName(skill.Act)); msg != "" {
			menu.msg = msg
		}
	}
	return false
}

func (menu *charMenu) rowRect(i int) ui.Rect {
	if menu.tab == 0 {
		return ui.Rect{X: 24, Y: 96 + 22*i, W: 200, H: 20}
	}
	return ui.Rect{X: 14, Y: 44 + 15*i, W: 216, H: 15}
}

func (menu *charMenu) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	player := scene.menuChar()
	fillScreen(screen, color.NRGBA{0, 0, 0, 215})
	ui.RoundRect(screen, 6, 14, ScreenW-12, ScreenH-28)
	for i, t := range charTabs {
		c := ui.Gray
		if i == menu.tab {
			c = ui.Yellow
		}
		gui.Text(screen, t, 48+72*i, 18, 13, c, ui.AlignCenter, true)
	}
	gui.Text(screen, fmt.Sprintf("%s  Lv %d", world.CHAR_GetName(player), player.Level), ScreenW-16, 19, 11, ui.White, ui.AlignRight, true)
	if len(world.PartyMembers()) > 1 {
		gui.Text(screen, input.Name(input.PrevMember)+" / "+input.Hint(input.NextMember, "party member"), ScreenW-16, 31, 8, ui.Gray, ui.AlignRight, false)
	}
	if menu.tab == 4 {
		menu.drawParty(app, scene, screen)
	} else if menu.tab == 3 {
		drawQuestLog(app, scene, screen, menu.focus)
	} else if menu.tab == 2 {
		menu.inv.draw(app, scene, screen)
	} else if menu.tab == 0 {
		gui.Text(screen, fmt.Sprintf("Status points: %d", player.StatPoints), 24, 44, 12, ui.Yellow, ui.AlignLeft, false)
		gui.Text(screen, fmt.Sprintf("EXP %d / %d", player.Exp, player.CHAR_GetNextExperience()), 24, 62, 11, ui.Gray, ui.AlignLeft, false)
		for i, n := range shownStats {
			rect := menu.rowRect(i)
			if i == menu.focus {
				ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 50})
			}
			gui.Text(screen, n, rect.X+6, rect.Y+2, 13, statColor(player, i), ui.AlignLeft, true)
			gui.Text(screen, fmt.Sprint(player.CHAR_GetStat(i)), rect.X+120, rect.Y+2, 13, ui.Yellow, ui.AlignRight, false)
			if b := player.CHAR_GetStat(i) - player.CHAR_GetStatWithoutSub(i); b != 0 {
				gui.Text(screen, fmt.Sprintf("(%+d)", b), rect.X+124, rect.Y+4, 9, color.RGBA{120, 180, 255, 255}, ui.AlignLeft, false)
			}
			if player.StatPoints > 0 {
				gui.Text(screen, "[+]", rect.X+160, rect.Y+2, 13, ui.White, ui.AlignLeft, true)
			}
		}
		rows := []struct {
			n string
			v string
		}{
			{"HP", fmt.Sprintf("%d / %d", player.HP, player.CHAR_GetAttr(game.AttrMaxHP))},
			{"MP", fmt.Sprintf("%d / %d", player.MP, player.CHAR_GetAttr(game.AttrMaxMP))},
			{"Damage", fmt.Sprintf("%d – %d", player.CHAR_GetAttr(game.AttrMinDamage)+player.CHAR_GetAttr(game.AttrDamageBonus), player.CHAR_GetAttr(game.AttrDamage)+player.CHAR_GetAttr(game.AttrDamageBonus))},
			{"Defense", fmt.Sprint(player.CHAR_GetAttr(game.AttrDefense))},
			{"Hit / Evade", fmt.Sprintf("%d / %d", player.CHAR_GetAttr(game.AttrHitRating), player.CHAR_GetAttr(game.AttrEvadeRating))},
			{"Dodge", fmt.Sprintf("%d.%d %%", player.CHAR_GetAttr(game.AttrDodge)/10, player.CHAR_GetAttr(game.AttrDodge)%10)},
			{"Critical", fmt.Sprintf("%d.%d %%", (player.CHAR_GetAttr(game.AttrCritBonus)+player.CHAR_GetAttr(game.AttrCritRating))/10, (player.CHAR_GetAttr(game.AttrCritBonus)+player.CHAR_GetAttr(game.AttrCritRating))%10)},
			{"Magic resist", fmt.Sprintf("%d.%d %%", player.CHAR_GetAttr(16)/10, player.CHAR_GetAttr(16)%10)},
		}
		for i, r := range rows {
			gui.Text(screen, r.n, 270, 50+22*i, 12, ui.Gray, ui.AlignLeft, false)
			gui.Text(screen, r.v, 456, 50+22*i, 12, ui.White, ui.AlignRight, true)
		}
	} else {
		skills := world.ClassSkills(player.Class)
		gui.Text(screen, fmt.Sprintf("Skill points: %d", player.SkillPoints), 240, 40, 12, ui.Yellow, ui.AlignLeft, false)
		for i, skill := range skills {
			rect := menu.rowRect(i)
			if i == menu.focus {
				ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 50})
			}
			lvl := player.SkillLevel(skill.Act)
			c := ui.White
			if !player.CHAR_IsSkillOpen(skill.Train) {
				gui.SkillIcon(screen, world.ACTDATA_GetIcon(skill.Act), float64(rect.X+2), float64(rect.Y+1), 13, 0.35)
				locked, ls := gui.Fit(world.ActName(skill.Act)+"  (locked)", float64(rect.W-22), 11, 8, false)
				gui.Text(screen, locked, rect.X+18, rect.Y+1+int(11-ls)/2, ls, color.RGBA{110, 110, 110, 255}, ui.AlignLeft, false)
				continue
			}
			if lvl == 0 {
				c = ui.Gray
				if player.Level < world.CHAR_GetNeededLevelForSkill(skill.Act, 1) {
					c = color.RGBA{120, 120, 120, 255}
				}
			}
			name := world.ActName(skill.Act)
			if skill.Passive {
				name += " (P)"
			}
			ia := float32(1)
			if lvl == 0 {
				ia = 0.45 // SKILLUI: nenaučená dovednost průsvitně
			}
			gui.SkillIcon(screen, world.ACTDATA_GetIcon(skill.Act), float64(rect.X+2), float64(rect.Y+1), 13, ia)
			lv := fmt.Sprintf("%d/%d", lvl, skill.MaxLevel)
			name, ns := gui.Fit(name, float64(rect.W-26)-gui.Measure(lv, 11, false), 11, 8, lvl > 0) // dlouhé názvy se zmenší
			gui.Text(screen, name, rect.X+18, rect.Y+1+int(11-ns)/2, ns, c, ui.AlignLeft, lvl > 0)
			gui.Text(screen, lv, rect.X+rect.W-4, rect.Y+1, 11, ui.Yellow, ui.AlignRight, false)
		}
		if menu.focus < len(skills) {
			skill := skills[menu.focus]
			lvl := player.SkillLevel(skill.Act)
			x := 240
			gui.SkillIcon(screen, world.ACTDATA_GetIcon(skill.Act), float64(ScreenW-58), 38, 38, 1)
			title, ts := gui.Fit(world.ActName(skill.Act), float64(ScreenW-62-x), 14, 9, true) // vlevo od ikony
			gui.Text(screen, title, x, 58+int(14-ts)/2, ts, ui.Yellow, ui.AlignLeft, true)
			info := fmt.Sprintf("Level %d/%d", lvl, skill.MaxLevel)
			if lvl < skill.MaxLevel {
				info += fmt.Sprintf("   next requires Lv %d", world.CHAR_GetNeededLevelForSkill(skill.Act, lvl+1))
			}
			gui.Text(screen, info, x, 78, 11, ui.White, ui.AlignLeft, false)
			if !skill.Passive {
				// mana na této a příští úrovni (šipka k nové hodnotě)
				mp := fmt.Sprint(world.ACTDATA_GetMana(skill.Act, max(lvl, 1)))
				if next := world.ACTDATA_GetMana(skill.Act, lvl+1); lvl > 0 && lvl < skill.MaxLevel && fmt.Sprint(next) != mp {
					mp += fmt.Sprintf("$A→%d$B", next)
				}
				line := gui.RichWrap(fmt.Sprintf("MP %s   cooldown %d s", mp, world.SkillCooldown(skill.Act)/15), 220, 11)
				gui.RichDraw(screen, line, x, 92, 11, 14, ui.Gray, skillNextColor, -1)
			}
			// popis: hodnoty, které příští úroveň změní, mají šipku a novou hodnotu zeleně
			lines := gui.RichWrap(world.SkillDescriptionNext(skill.Act, lvl, skill.MaxLevel), 220, 11)
			if len(lines) > 10 {
				lines = lines[:10]
			}
			gui.RichDraw(screen, lines, x, 112, 11, 14, ui.White, skillNextColor, -1)
		}
		hints := []string{input.Hint(input.OK, "learn")}
		if menu.focus < len(skills) && !skills[menu.focus].Passive { // pasivní dovednost na lištu nejde
			hints = append(hints, input.Hint(input.Shortcut, "put on skill bar"))
		}
		gui.Text(screen, input.Hints(hints...), ScreenW/2, ScreenH-32, 10, ui.Gray, ui.AlignCenter, false)
	}
	if menu.msg != "" {
		gui.TextShadow(screen, menu.msg, ScreenW/2, ScreenH-46, 11, ui.Yellow, ui.AlignCenter, true)
	}
}

// assignShortcut dá dovednost nebo předmět v na lištu: klávesou dovednosti 1–6 přímo na dané
// místo, akcí Shortcut postupně na další místo (za posledním z lišty zmizí). Vrací zprávu.
func assignShortcut(player *game.Char, v int, name string) string {
	cur := -1
	for k, s := range player.Shortcuts {
		if s == v {
			cur = k
		}
	}
	slot := -2
	for i := 0; i < game.NumShortcuts; i++ {
		if input.JustPressedKey(input.Skill1 + input.Action(i)) {
			slot = i
		}
	}
	if input.Act(input.Shortcut) {
		slot = cur + 1
		if slot >= game.NumShortcuts {
			slot = -1
		}
	}
	if slot == -2 {
		return ""
	}
	if cur >= 0 {
		player.Shortcuts[cur] = -1
	}
	if slot < 0 {
		return name + " removed from the skill bar."
	}
	player.Shortcuts[slot] = v
	return fmt.Sprintf("%s assigned to slot %d.", name, slot+1)
}

// Karta „Party“ – Mercenary Manager (MERCENARYMANAGERMENU): společníci v družině i mimo ni.

func partyRow(i int) ui.Rect { return ui.Rect{X: 14, Y: 44 + 18*i, W: 220, H: 17} }

func (menu *charMenu) updateParty(app *App, scene *gameScene) {
	world := scene.session.World
	list := world.ManagerList()
	n := len(list)
	if n == 0 {
		return
	}
	if menu.aiEdit {
		menu.updateAIConfig(app, scene, list[min(menu.focus, n-1)])
		return
	}
	if input.MenuUp() {
		menu.focus, menu.discharge = (menu.focus+n-1)%n, false
	}
	if input.MenuDown() {
		menu.focus, menu.discharge = (menu.focus+1)%n, false
	}
	menu.focus = min(menu.focus, n-1)
	ok := input.MenuOK()
	for i := 0; i < n; i++ {
		if clicked(partyRow(i)) {
			ok = menu.focus == i
			menu.focus, menu.discharge = i, false
		}
	}
	character := list[menu.focus]
	opt := world.MERCENARYMANAGERMENU_UpdateMenuInfo(character)
	if input.Act(input.Option2) { // nastavení AI vybraného společníka
		menu.aiEdit, menu.aiFocus = true, 0
		app.audio.PlaySE("UI_MenuOp")
		return
	}
	switch {
	case ok && opt&1 != 0:
		menu.msg = world.MERCENARYMANAGERMENU_IncludeParty(character)
		app.audio.PlaySE("UI_MenuOp")
	case ok && opt&2 != 0:
		menu.msg = world.MERCENARYMANAGERMENU_ExcludeParty(character)
		app.audio.PlaySE("UI_MenuOp")
		scene.member = 0
	case ok:
		menu.msg = "This character cannot leave the party."
	case input.Act(input.Option1) && opt&8 != 0:
		if !menu.discharge {
			menu.discharge = true
			menu.msg = "Once discharged, the character is not returnable. Press " + input.Name(input.Option1) + " again to discharge."
		} else {
			menu.discharge = false
			menu.msg = world.DischargeMerc(character)
			menu.focus = 0
		}
	}
}

func (menu *charMenu) drawParty(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	list := world.ManagerList()
	gui.Text(screen, fmt.Sprintf("Companions %d / %d", len(list), game.MaxRoster), 14, 40, 10, ui.Gray, ui.AlignLeft, false)
	if len(list) == 0 {
		gui.Text(screen, "You have no companions yet.", ScreenW/2, 110, 12, ui.Gray, ui.AlignCenter, false)
		gui.Text(screen, "Warrior Emblems let you hire mercenaries.", ScreenW/2, 130, 11, ui.Gray, ui.AlignCenter, false)
	}
	for i, character := range list {
		rect := partyRow(i)
		rect.Y += 10
		if i == menu.focus {
			ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, color.NRGBA{255, 220, 150, 50})
		}
		st, sc := "Waiting", ui.Gray
		switch {
		case character.Dead(): // mimo družinu není na mapě, ale mrtvá není
			st, sc = "Dead", color.RGBA{255, 110, 110, 255}
		case world.MERCENARYMANAGERMENU_UpdateMenuInfo(character)&1 == 0:
			st, sc = "In party", color.RGBA{120, 230, 120, 255}
		}
		gui.Text(screen, fmt.Sprintf("%s  Lv %d", world.CHAR_GetName(character), character.Level), rect.X+4, rect.Y+2, 11, ui.White, ui.AlignLeft, i == menu.focus)
		gui.Text(screen, st, rect.X+rect.W-4, rect.Y+2, 10, sc, ui.AlignRight, false)
	}
	if menu.focus < len(list) {
		character := list[menu.focus]
		x, y := 250, 50
		gui.Text(screen, world.CHAR_GetName(character), x, y, 14, ui.Yellow, ui.AlignLeft, true)
		y += 20
		gui.Text(screen, fmt.Sprintf("%s   Lv %d", character.ClassName(), character.Level), x, y, 11, ui.White, ui.AlignLeft, false)
		y += 16
		gui.Text(screen, fmt.Sprintf("HP %d / %d   MP %d / %d", character.HP, character.CHAR_GetAttr(game.AttrMaxHP), character.MP, character.CHAR_GetAttr(game.AttrMaxMP)), x, y, 11, ui.White, ui.AlignLeft, false)
		y += 18
		for i, n := range shownStats {
			gui.Text(screen, fmt.Sprintf("%s %d", n, character.CHAR_GetStat(i)), x+(i%3)*72, y+(i/3)*16, 11, statColor(character, i), ui.AlignLeft, false)
		}
		y += 40
		opt := world.MERCENARYMANAGERMENU_UpdateMenuInfo(character)
		var acts []string
		if opt&1 != 0 {
			acts = append(acts, input.Hint(input.OK, "join party"))
		}
		if opt&2 != 0 {
			acts = append(acts, input.Hint(input.OK, "leave party"))
		}
		if opt&8 != 0 {
			acts = append(acts, input.Hint(input.Option1, "discharge"))
		}
		if menu.aiEdit {
			acts = append(acts, input.Hint(input.Cancel, "done"))
		} else {
			acts = append(acts, input.Hint(input.Option2, "AI settings"))
		}
		for _, s := range acts {
			gui.Text(screen, s, x, y, 10, color.RGBA{180, 220, 255, 255}, ui.AlignLeft, false)
			y += 14
		}
		menu.drawAIConfig(app, scene, screen, character, x, y+4)
	}
}

// updateAIConfig – úprava AI společníka: nahoru/dolů řádek, vlevo/vpravo/potvrzení změní hodnotu.
func (menu *charMenu) updateAIConfig(app *App, scene *gameScene, character *game.Char) {
	world := scene.session.World
	skills := world.AIConfig_Skills(character)
	n := 2 + len(skills)
	if input.MenuBack() || input.Act(input.Option2) {
		menu.aiEdit = false
		return
	}
	if input.MenuUp() {
		menu.aiFocus = (menu.aiFocus + n - 1) % n
	}
	if input.MenuDown() {
		menu.aiFocus = (menu.aiFocus + 1) % n
	}
	if !(input.MenuOK() || input.MenuLeft() || input.MenuRight()) {
		return
	}
	switch {
	case menu.aiFocus == 0:
		character.CHAR_SetSkillUsage(1 - character.CHAR_GetSkillUsage())
	case menu.aiFocus == 1:
		character.CHAR_SetAutoAttack(1 - character.CHAR_GetAutoAttack())
	case character.CHAR_GetSkillUsage() == 1:
		character.AIConfig_EventSkillAI(skills[menu.aiFocus-2])
	default:
		return
	}
	app.audio.PlaySE("UI_MenuOp")
}

// drawAIConfig – AIConfig: „Use Skill“, „Auto Counterattack“ a úroveň použití každé dovednosti.
func (menu *charMenu) drawAIConfig(app *App, scene *gameScene, screen *ebiten.Image, character *game.Char, x, y int) {
	gui := app.UI
	world := scene.session.World
	on := color.RGBA{255, 255, 128, 255}
	off := color.RGBA{150, 150, 150, 255}
	mark := func(i int) {
		if menu.aiEdit && menu.aiFocus == i {
			ui.FillRect(screen, x-3, y-1, 200, 13, color.NRGBA{255, 220, 150, 50})
		}
	}
	row := func(i int, title, val string, active bool) {
		mark(i)
		gui.Text(screen, title, x, y, 10, ui.White, ui.AlignLeft, false)
		c := off
		if active {
			c = on
		}
		gui.Text(screen, val, x+130, y, 10, c, ui.AlignLeft, false)
		y += 13
	}
	usage := character.CHAR_GetSkillUsage() == 1
	row(0, world.AIConfig_Title(0), world.AIConfig_UsageLabel(usage), usage)
	row(1, world.AIConfig_Title(1), world.AIConfig_UsageLabel(character.CHAR_GetAutoAttack() == 1), character.CHAR_GetAutoAttack() == 1)
	skills := world.AIConfig_Skills(character)
	if len(skills) == 0 {
		return
	}
	gui.Text(screen, world.AIConfig_Title(2), x, y+2, 10, ui.Yellow, ui.AlignLeft, false)
	y += 15
	for i, act := range skills {
		if y > ScreenH-48 {
			break
		}
		mark(i + 2)
		gui.SkillIcon(screen, world.ACTDATA_GetIcon(act), float64(x), float64(y-1), 12, 1)
		name, _ := gui.Fit(world.ActName(act), 110, 10, 10, false)
		gui.Text(screen, name, x+15, y, 10, ui.White, ui.AlignLeft, false)
		v := character.CHAR_GetSkillAI(act)
		gui.Text(screen, world.AIConfig_SkillLabel(v), x+130, y, 10, map[bool]color.RGBA{true: on, false: off}[usage && v > 0], ui.AlignLeft, false)
		y += 13
	}
}

// mercPick – NPC funkce 37 „Recruit Mercenary“ (GAMESTATE_EnterMercenary): výběr Warrior Emblemu,
// z něhož vznikne nováček v Mercenary Lobby (MERCENARYSYSTEM_MakeNewbie).
type mercPick struct {
	focus int
}

func (menu *mercPick) update(app *App, scene *gameScene) bool {
	world := scene.session.World
	seals := world.MercSeals()
	if input.MenuBack() || len(seals) == 0 {
		return true
	}
	n := len(seals)
	if input.MenuUp() {
		menu.focus = (menu.focus + n - 1) % n
	}
	if input.MenuDown() {
		menu.focus = (menu.focus + 1) % n
	}
	menu.focus = min(menu.focus, n-1)
	ok := input.MenuOK()
	top := max(0, menu.focus-shopRows+1)
	for r := 0; r < shopRows && top+r < n; r++ {
		if clicked(shopRowRect(r)) {
			ok = menu.focus == top+r
			menu.focus = top + r
		}
	}
	if ok {
		scene.say(world.MERCENARYSYSTEM_MakeNewbie(seals[menu.focus]))
		app.audio.PlaySE("UI_MenuOp")
		return true
	}
	return false
}

func (menu *mercPick) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	fillScreen(screen, color.NRGBA{0, 0, 0, 200})
	ui.RoundRect(screen, 6, 14, ScreenW-12, ScreenH-28)
	gui.Text(screen, "Recruit Mercenary", 80, 18, 14, ui.Yellow, ui.AlignCenter, true)
	gui.Text(screen, world.TextData(25), ScreenW/2+60, 21, 11, ui.White, ui.AlignCenter, false)
	seals := world.MercSeals()
	top := max(0, menu.focus-shopRows+1)
	drawScrollArrows(app, screen, shopRowRect(0), shopRowRect(shopRows-1), top, shopRows, len(seals))
	for r := 0; r < shopRows && top+r < len(seals); r++ {
		i := top + r
		rowRect := shopRowRect(r)
		if i == menu.focus {
			ui.FillRect(screen, rowRect.X, rowRect.Y, rowRect.W, rowRect.H, color.NRGBA{255, 220, 150, 50})
		}
		gui.DrawIcon(screen, world.ITEM_GetIconImage(seals[i]), rowRect.X+2, rowRect.Y+1, 1, 0)
		gui.Text(screen, world.ITEMSYSTEM_GetSimpleNameEx(seals[i]), rowRect.X+22, rowRect.Y+3, 11, ui.White, ui.AlignLeft, false)
	}
	if menu.focus < len(seals) {
		item := seals[menu.focus]
		x, y := 278, 50
		gui.Text(screen, world.ITEMSYSTEM_GetSimpleNameEx(item), x, y, 12, ui.Yellow, ui.AlignLeft, true)
		y += 18
		for _, l := range world.ItemStats(item) {
			gui.Text(screen, l, x, y, 10, color.RGBA{180, 220, 255, 255}, ui.AlignLeft, false)
			y += 13
		}
		for _, l := range gui.Wrap(world.ITEMSYSTEM_FindDescID(item.ID), 180, 10) {
			gui.Text(screen, l, x, y, 10, ui.White, ui.AlignLeft, false)
			y += 13
		}
	}
}

var _ = game.MaxRoster

// diceMenu – obrazovka kostek (STATUSDICE, GAMESTATE_PressKeyDice): „Roll“ spotřebuje kostku a ukáže nové
// základní statistiky, „Apply“ je nastaví (CHAR_SetStatBase). Odejít bez použití lze (hod propadne).
type diceMenu struct {
	c       *game.Char
	id      int // 811 Dice / 812 Dice of Chaos
	index   int // 0 = Roll, 1 = Apply
	rolled  bool
	v       [6]int
	msg     string
	confirm bool // odchod bez použití
}

func (menu *diceMenu) update(app *App, scene *gameScene) bool {
	world := scene.session.World
	if menu.confirm {
		if input.MenuOK() {
			return true
		}
		if input.MenuBack() {
			menu.confirm = false
		}
		return false
	}
	if input.MenuBack() {
		if menu.rolled {
			menu.confirm = true
			return false
		}
		return true
	}
	if input.MenuLeft() || input.MenuRight() || input.MenuUp() || input.MenuDown() {
		menu.index ^= 1
		app.audio.PlaySE("UI_Menumove")
	}
	for i := 0; i < 2; i++ {
		if clicked(diceButton(i)) {
			menu.index = i
			menu.activate(app, world)
			return false
		}
	}
	if input.MenuOK() {
		menu.activate(app, world)
	}
	return false
}

func (menu *diceMenu) activate(app *App, world *game.World) {
	if menu.index == 0 {
		v, msg := world.RollDice(menu.c, menu.id)
		if msg != "" {
			menu.msg = msg
			app.audio.PlaySE("UI_Not")
			return
		}
		menu.v, menu.rolled, menu.msg = v, true, ""
		return
	}
	if !menu.rolled {
		menu.msg = "You must roll the dice first."
		app.audio.PlaySE("UI_Not")
		return
	}
	world.STATUSDICE_Apply(menu.c, menu.v)
	menu.rolled = false
	menu.msg = "Applied."
	app.audio.PlaySE("UI_MenuOp")
}

func diceButton(i int) ui.Rect { return ui.Rect{X: ScreenW/2 - 110 + i*120, Y: 222, W: 100, H: 22} }

func (menu *diceMenu) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	fillScreen(screen, color.NRGBA{0, 0, 0, 210})
	ui.RoundRect(screen, 60, 24, ScreenW-120, ScreenH-60)
	gui.Text(screen, world.ITEMSYSTEM_GetSimpleNameEx(&game.Item{ID: menu.id}), ScreenW/2, 30, 14, ui.Yellow, ui.AlignCenter, true)
	gui.Text(screen, fmt.Sprintf("%s  Lv %d      dice left: %d", world.CHAR_GetName(menu.c), menu.c.Level, world.INVEN_GetItemCount(menu.id)), ScreenW/2, 50, 11, ui.White, ui.AlignCenter, false)
	base := menu.c.CHAR_GetStatBase()
	gui.Text(screen, "Current", 210, 74, 10, ui.Gray, ui.AlignCenter, false)
	gui.Text(screen, "Rolled", 300, 74, 10, ui.Gray, ui.AlignCenter, false)
	for i := 0; i < 6; i++ {
		y := 92 + i*20
		gui.Text(screen, statNames[i], 130, y, 12, statColor(menu.c, i), ui.AlignLeft, true)
		gui.Text(screen, fmt.Sprint(base[i]), 210, y, 12, ui.White, ui.AlignCenter, false)
		if menu.rolled {
			c := ui.White
			switch {
			case menu.v[i] > base[i]:
				c = color.RGBA{120, 230, 120, 255}
			case menu.v[i] < base[i]:
				c = color.RGBA{255, 120, 120, 255}
			}
			gui.Text(screen, fmt.Sprint(menu.v[i]), 300, y, 12, c, ui.AlignCenter, true)
		} else {
			gui.Text(screen, "–", 300, y, 12, ui.Gray, ui.AlignCenter, false)
		}
	}
	for i, l := range []string{"Roll", "Apply"} {
		rect := diceButton(i)
		bg := color.NRGBA{40, 40, 60, 220}
		if i == menu.index {
			bg = color.NRGBA{120, 90, 40, 230}
		}
		ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, bg)
		gui.Text(screen, l, rect.X+rect.W/2, rect.Y+4, 12, ui.White, ui.AlignCenter, true)
	}
	if menu.confirm {
		gui.TextShadow(screen, "The rolled stats have not been applied. Exit anyway? (Y/N)", ScreenW/2, 252, 11, ui.Yellow, ui.AlignCenter, true)
	} else if menu.msg != "" {
		gui.TextShadow(screen, menu.msg, ScreenW/2, 252, 11, ui.Yellow, ui.AlignCenter, true)
	}
}

// drawStats – statistiky rozehrané hry (pauza → Statistics).
func (scene *gameScene) drawStats(app *App, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	stats := &world.Stats
	t := scene.session.PlayTime()
	lines := [][2]string{
		{"Play time", fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)},
		{"Distance travelled", fmt.Sprintf("%d m", stats.Walked/16)},
		{"Monsters defeated", fmt.Sprint(stats.TotalKills())},
		{"Monster kinds (Bestiary)", fmt.Sprint(len(world.BestiaryList()))},
		{"Bosses defeated", fmt.Sprint(len(stats.Bosses))},
		{"Strongest hit", fmt.Sprint(stats.StrongestHit)},
		{"Damage dealt", fmt.Sprint(stats.DamageDealt)},
		{"Damage taken", fmt.Sprint(stats.DamageTaken)},
		{"Quests completed", fmt.Sprint(stats.Quests)},
		{"Money picked up", fmt.Sprint(stats.Money)},
		{"Party members fallen", fmt.Sprint(stats.Deaths)},
		{"Game overs", fmt.Sprint(stats.GameOvers)},
	}
	h := 42 + 20*len(lines)
	top := (ScreenH - h) / 2
	ui.FillRect(screen, ScreenW/2-128, top+2, 256, h-4, color.NRGBA{12, 10, 16, 235}) // pauza pod oknem neprosvítá
	ui.RoundRect(screen, ScreenW/2-130, top, 260, h)
	gui.TitleText(screen, "Statistics", ScreenW/2, top+4, 20, ui.Yellow, ui.AlignCenter)
	for i, line := range lines {
		y := top + 36 + 20*i
		gui.Text(screen, line[0], ScreenW/2-115, y, 12, ui.White, ui.AlignLeft, false)
		gui.Text(screen, line[1], ScreenW/2+115, y, 12, ui.Yellow, ui.AlignRight, false)
	}
}
