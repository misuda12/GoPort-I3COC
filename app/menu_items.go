package app

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"inotia3/game"
	"inotia3/input"
	"inotia3/res"
	"inotia3/ui"
)

// invMenu – výbava a inventář (EQUIPMENU + INVENMENU): vlevo nasazené předměty,
// uprostřed tašky (4 × 16 políček + úkolový batoh 24), pod nimi tlačítko Recipes, vpravo popis vybraného předmětu.
type invMenu struct {
	area     int // 0 = výbava, 1 = tašky
	eq       int // index v eqOrder, numEquip + k = rychlé místo k (R, T)
	row, col int // řádek 0–10 (0–7 hlavní batoh, 8–10 úkolový), invRecipeRow = tlačítko Recipes; sloupec 0–7
	moving   bool
	mb, ms   int  // přesouvaný předmět
	discard  bool // první stisk Discard čeká na potvrzení
	sealing  bool // potvrzení Awakening Emblem (SKILLSEAL_Enter)
	applying bool
	ab, as   int // předmět použitý na jiný (svitek zesílení, kovadlina, runa)
	holy     int // 0 / 1 Holy Water / 2 Holy Water + Holy Powder
}

// pořadí slotů výbavy na obrazovce (sloupec 1: zbraň, tělo, hlava, nohy; sloupec 2: levá ruka, ruce, krk, prst)
var eqOrder = []int{game.EquipWeapon, 4, 0, 5, game.EquipOffhand, 1, 2, 3}

var eqNames = map[int]string{0: "Head", 1: "Hands", 2: "Neck", 3: "Ring", 4: "Body", 5: "Feet", 6: "Weapon", 7: "Off-hand"}

const (
	invGridX = 200
	invGridY = 44
	invCell  = 19
	invInfoX = 360
	invInfoW = 106 // šířka popisu (vpravo zůstane okraj rámečku)

	invRows      = 2*game.QuestBag + game.QuestSlots/8 // 8 řad hlavního batohu + 3 úkolového
	invRecipeRow = invRows                             // řada pod taškami: tlačítko Recipes
)

// numEquip – sloty výbavy; za nimi rychlá místa spotřebních předmětů (game.NumPotionSlots).
const numEquip = 8

// eqSlots – výbava + rychlá místa.
const eqSlots = numEquip + game.NumPotionSlots

// eqCell – sloupec a řádek slotu výbavy (rychlá místa jsou v páté řadě).
func eqCell(i int) (int, int) {
	if i >= numEquip {
		return i - numEquip, 4
	}
	return i / 4, i % 4
}

// eqAt – slot na sloupci a řádku.
func eqAt(col, row int) int {
	if row == 4 {
		return numEquip + col
	}
	return col*4 + row
}

func (menu *invMenu) eqRect(i int) ui.Rect {
	col, row := eqCell(i)
	return ui.Rect{X: 16 + col*80, Y: 44 + row*30, W: 22, H: 22}
}

// cellRect – políčko: řádky 0–7 jsou hlavní batoh (tašky 0–3 jako jedna mřížka 8 × 8), 8–10 úkolový.
func (menu *invMenu) cellRect(r, c int) ui.Rect {
	y := invGridY + r*invCell
	if r >= 2*game.QuestBag {
		y += 6 // mezera před úkolovým batohem
	}
	return ui.Rect{X: invGridX + c*invCell, Y: y, W: invCell - 1, H: invCell - 1}
}

// cur vrátí taška/políčko pod kurzorem v taškách.
func (menu *invMenu) cur() (int, int) {
	if menu.row < 2*game.QuestBag {
		return menu.row / 2, (menu.row%2)*8 + menu.col
	}
	return game.QuestBag, (menu.row-2*game.QuestBag)*8 + menu.col // řada tlačítka → mimo tašku (nic)
}

// selected – předmět pod kurzorem (a zda je ve výbavě).
func (menu *invMenu) selected(scene *gameScene, world *game.World) (*game.Item, bool) {
	if menu.area == 0 {
		if menu.eq >= numEquip {
			if id := world.PotionSlots[menu.eq-numEquip]; id > 0 {
				return &game.Item{ID: id, Count: world.INVEN_GetItemCount(id)}, true
			}
			return nil, true
		}
		return scene.menuChar().CHAR_GetEquipItem(eqOrder[menu.eq]), true
	}
	b, s := menu.cur()
	if s >= world.Inventory.INVEN_GetBagSize(b) {
		return nil, false
	}
	return world.Inventory.Slots[b][s], false
}

// recipesRect / bestiaryRect – tlačítka pod taškami, každé přes půl šířky mřížky (Recipe Book jako předmět není).
var (
	recipesRect  = ui.Rect{X: invGridX, Y: invGridY + invRows*invCell + 9, W: 4*invCell - 2, H: 15}
	bestiaryRect = ui.Rect{X: invGridX + 4*invCell, Y: invGridY + invRows*invCell + 9, W: 4*invCell - 1, H: 15}
)

// openRow – tlačítko v řadě pod taškami: sloupce 0–3 Recipes, 4–7 Bestiary.
func (menu *invMenu) openRow(app *App, scene *gameScene) {
	if menu.col < 4 {
		scene.mix = &mixMenu{view: true}
	} else {
		scene.bestiary = &bestiaryMenu{}
	}
	app.audio.PlaySE("UI_MenuOp")
}

func (menu *invMenu) update(app *App, scene *gameScene, cm *charMenu) {
	world := scene.session.World
	player := scene.menuChar()
	if !menu.moving && clicked(recipesRect) { // recepty (dřív předmět Recipe Book); jen tlačítko
		menu.col = 0
		menu.openRow(app, scene)
		return
	}
	if !menu.moving && clicked(bestiaryRect) {
		menu.col = 4
		menu.openRow(app, scene)
		return
	}
	// pohyb kurzoru
	if menu.area == 0 {
		col, row := eqCell(menu.eq)
		switch {
		case input.MenuUp():
			menu.eq = eqAt(col, (row+4)%5)
		case input.MenuDown():
			menu.eq = eqAt(col, (row+1)%5)
		case input.MenuLeft() && col > 0:
			menu.eq = eqAt(0, row)
		case input.MenuRight():
			if col == 0 {
				menu.eq = eqAt(1, row)
			} else {
				menu.area, menu.row, menu.col = 1, min(row*2, 9), 0
			}
		}
	} else {
		switch {
		case input.MenuUp():
			menu.row = (menu.row + invRows) % (invRows + 1)
		case input.MenuDown():
			menu.row = (menu.row + 1) % (invRows + 1)
		case input.MenuLeft():
			switch {
			case menu.row == invRecipeRow && menu.col >= 4:
				menu.col = 0
			case menu.col == 0 || menu.row == invRecipeRow:
				menu.area, menu.eq = 0, eqAt(1, min(menu.row/2, 4))
			default:
				menu.col--
			}
		case input.MenuRight():
			if menu.row != invRecipeRow {
				menu.col = (menu.col + 1) % 8
			} else if menu.col < 4 {
				menu.col = 4
			}
		}
	}
	ok := input.Act(input.ItemUse) // použít / nasadit / potvrdit (přenastavitelné, skupina Inventory)
	// myš
	mx, my := mouse()
	if input.MouseMoved() {
		for i := 0; i < eqSlots; i++ {
			if menu.eqRect(i).Contains(mx, my) {
				menu.area, menu.eq = 0, i
			}
		}
		for r := 0; r < invRows; r++ {
			for c := 0; c < 8; c++ {
				if menu.cellRect(r, c).Contains(mx, my) {
					menu.area, menu.row, menu.col = 1, r, c
				}
			}
		}
		if recipesRect.Contains(mx, my) {
			menu.area, menu.row, menu.col = 1, invRecipeRow, 0
		}
		if bestiaryRect.Contains(mx, my) {
			menu.area, menu.row, menu.col = 1, invRecipeRow, 4
		}
	}
	for i := 0; i < eqSlots; i++ {
		if clicked(menu.eqRect(i)) {
			ok = menu.area == 0 && menu.eq == i || menu.moving
			menu.area, menu.eq = 0, i
		}
	}
	for r := 0; r < invRows; r++ {
		for c := 0; c < 8; c++ {
			if clicked(menu.cellRect(r, c)) {
				ok = menu.area == 1 && menu.row == r && menu.col == c || menu.moving
				menu.area, menu.row, menu.col = 1, r, c
			}
		}
	}
	input.TrackMouse()
	if ok && menu.area == 1 && menu.row == invRecipeRow && !menu.moving && !menu.applying { // tlačítko pod kurzorem
		menu.openRow(app, scene)
		return
	}

	item, equipped := menu.selected(scene, world)
	if !input.Act(input.ItemDiscard) && menu.discard {
		if input.MenuUp() || input.MenuDown() || input.MenuLeft() || input.MenuRight() || ok {
			menu.discard = false
		}
	}
	if menu.sealing && (input.MenuUp() || input.MenuDown() || input.MenuLeft() || input.MenuRight() || input.MenuBack()) {
		menu.sealing, cm.msg = false, ""
	}
	if menu.applying && input.MenuBack() {
		menu.applying, cm.msg = false, ""
		return
	}
	switch {
	case menu.applying && ok:
		menu.applying = false
		if item == nil {
			cm.msg = ""
			break
		}
		if b, s := menu.cur(); !equipped && b == menu.ab && s == menu.as {
			cm.msg = ""
			break
		}
		cm.msg = world.INVENMENU_ProcessApplyStuff(menu.ab, menu.as, item, menu.holy)
	case menu.applying && input.Act(input.Option2) && world.HolyLevels() > 0:
		if stack := world.Inventory.Slots[menu.ab][menu.as]; stack != nil && world.ITEMSYSTEM_IsEnchantScroll(stack.ID) {
			menu.holy = (menu.holy + 1) % (world.HolyLevels() + 1)
			cm.msg = []string{"Without Holy Water.", "With Holy Water (higher success chance).", "With Holy Water and Holy Powder (highest success chance)."}[menu.holy]
		}
	case menu.moving && ok:
		// dokončení přesunu
		menu.moving = false
		if menu.area == 0 && menu.eq >= numEquip { // spotřební předmět na rychlé místo
			if moved := world.Inventory.Slots[menu.mb][menu.ms]; moved != nil && world.IsQuickSlotItem(moved.ID) {
				world.PotionSlots[menu.eq-numEquip] = 0
				world.SetPotionSlot(menu.eq-numEquip, moved.ID)
				app.audio.PlaySE("UI_Item")
				cm.msg = ""
			} else {
				cm.msg = "Only consumables and resurrection scrolls can go to a quick slot."
			}
		} else if menu.area == 1 {
			b, s := menu.cur()
			if world.INVEN_MoveItem(menu.mb, menu.ms, b, s) {
				app.audio.PlaySE("UI_Item")
				cm.msg = ""
			} else {
				cm.msg = "The item cannot be moved there."
			}
		} else {
			cm.msg = ""
		}
	case ok && item != nil && menu.area == 0 && menu.eq >= numEquip:
		world.PotionSlots[menu.eq-numEquip] = 0 // vyjmutí z rychlého místa
		app.audio.PlaySE("UI_Item")
		cm.msg = ""
	case ok && item != nil:
		if equipped {
			if done, why := world.CHAR_UnequipItemToInven(player, eqOrder[menu.eq]); done {
				app.audio.PlaySE("UI_Item")
				cm.msg = ""
			} else {
				cm.msg = why
			}
		} else {
			b, s := menu.cur()
			var msg string
			if q := world.QuestOfItem(item.ID); q >= 0 { // úkolový předmět: otevře jeho úkol v deníku
				cm.tab, cm.focus, cm.msg = 3, max(slices.Index(world.ActiveQuests(), q), 0), ""
				app.audio.PlaySE("UI_MenuOp")
				break
			}
			if world.ITEMSYSTEM_IsEquipment(item.ID) {
				if ok, why := world.CHAR_EquipItemFromInven(player, b, s); !ok {
					msg = why
				}
			} else if world.IsSkillSeal(item.ID) && !menu.sealing {
				// SKILLSEAL_Enter: nejdřív otázka, druhé potvrzení znak použije
				menu.sealing = true
				cm.msg = world.SKILLSEAL_Enter(player, item) + " (" + input.Hint(input.ItemUse, "yes") + ")"
				app.audio.PlaySE("UI_MenuOp")
				break
			} else {
				menu.sealing = false
				msg = world.CHAR_UseItem(player, b, s)
				if msg == game.DicePrompt {
					scene.dice = &diceMenu{c: player, id: item.ID}
					cm.msg = ""
					break
				}
				if msg == game.ApplyPrompt {
					menu.applying, menu.ab, menu.as, menu.holy = true, b, s, 0
					cm.msg = "Choose the item to use " + world.ITEMSYSTEM_GetSimpleNameEx(item) + " on (" + input.Hint(input.Cancel, "cancel") + ")."
					if world.ITEMSYSTEM_IsEnchantScroll(item.ID) && world.HolyLevels() > 0 {
						cm.msg = "Choose the item to fortify (" + input.Hint(input.Option2, "Holy Water") + ", " + input.Hint(input.Cancel, "cancel") + ")."
					}
					app.audio.PlaySE("UI_MenuOp")
					break
				}
			}
			if msg != "" {
				cm.msg = msg
				app.audio.PlaySE("UI_Not")
			} else {
				cm.msg = ""
			}
		}
	case input.Act(input.ItemMove) && item != nil && !equipped:
		menu.moving = true
		menu.mb, menu.ms = menu.cur()
		cm.msg = "Choose where to move " + world.ITEMSYSTEM_GetSimpleNameEx(item) + "."
	case input.Act(input.ItemDiscard) && item != nil && !equipped:
		if world.ITEMSYSTEM_IsQuestItem(item.ID) {
			cm.msg = "Quest items cannot be discarded."
		} else if !menu.discard {
			menu.discard = true
			cm.msg = "Press " + input.Name(input.ItemDiscard) + " again to discard " + world.ITEMSYSTEM_GetSimpleNameEx(item) + "."
		} else {
			b, s := menu.cur()
			world.INVEN_RemoveItem(b, s, 0)
			menu.discard = false
			cm.msg = "Discarded."
		}
	}
	// lektvar na rychlé místo (na lištu dovedností předměty nejdou – ta je jen pro dovednosti)
	if item != nil && !equipped && world.IsQuickSlotItem(item.ID) {
		for k, a := range []input.Action{input.ItemQuick1, input.ItemQuick2} { // rychlé místo (R, T)
			if input.Act(a) {
				world.SetPotionSlot(k, item.ID)
				name := world.ITEMSYSTEM_GetSimpleNameEx(&game.Item{ID: item.ID})
				if world.PotionSlots[k] == item.ID {
					cm.msg = name + " set to quick slot " + input.Name(a) + "."
				} else {
					cm.msg = name + " removed from the quick slot."
				}
			}
		}
	}
}

// itemColor – barva jména předmětu jako v originále (DESC_GetItemColor).
func itemColor(world *game.World, item *game.Item) color.Color {
	return world.DESC_GetItemColor(item)
}

func (menu *invMenu) drawSlot(app *App, screen *ebiten.Image, world *game.World, rect ui.Rect, item *game.Item, focus, enabled bool) {
	bg := color.NRGBA{20, 20, 30, 200}
	if !enabled {
		bg = color.NRGBA{40, 40, 40, 90}
	}
	ui.FillRect(screen, rect.X, rect.Y, rect.W, rect.H, bg)
	if item != nil {
		size := float64(min(min(rect.W, rect.H)-2, 32))
		cd := world.ItemCooldown(item.ID) // lektvary a svitky oživení: odpočet jako na liště
		app.UI.DrawItemIcon(screen, world.ITEM_GetIconImage(item), float64(rect.X)+(float64(rect.W)-size)/2, float64(rect.Y)+(float64(rect.H)-size)/2, size, 0, cd > 0)
		if world.ITEMSYSTEM_IsStackable(item.ID) && item.Count > 1 {
			app.UI.TextShadow(screen, fmt.Sprint(item.Count), rect.X+rect.W, rect.Y+rect.H-9, 8, ui.White, ui.AlignRight, true)
		}
		if cd > 0 {
			app.UI.TextShadow(screen, fmt.Sprint((cd+14)/15), rect.X+rect.W/2, rect.Y+rect.H/2-7, 12, ui.Yellow, ui.AlignCenter, true)
		}
	}
	if focus {
		ui.StrokeRect(screen, rect, ui.Yellow)
	}
	if item != nil && world.TutorialAppraise(item) {
		drawTutorialFrame(app, screen, rect)
	}
}

func (menu *invMenu) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	player := scene.menuChar()
	for i, b := range []struct {
		rect  ui.Rect
		label string
	}{{recipesRect, "Recipes"}, {bestiaryRect, "Bestiary"}} {
		ui.FillRect(screen, b.rect.X, b.rect.Y, b.rect.W, b.rect.H, color.NRGBA{60, 45, 25, 220})
		gui.Text(screen, b.label, b.rect.X+b.rect.W/2, b.rect.Y+3, 9, ui.Yellow, ui.AlignCenter, false)
		if menu.area == 1 && menu.row == invRecipeRow && (menu.col >= 4) == (i == 1) {
			ui.StrokeRect(screen, b.rect, ui.Yellow)
		}
	}
	// výbava
	for i, slot := range eqOrder {
		rect := menu.eqRect(i)
		item := player.CHAR_GetEquipItem(slot)
		menu.drawSlot(app, screen, world, rect, item, menu.area == 0 && menu.eq == i, true)
		gui.Text(screen, eqNames[slot], rect.X+26, rect.Y+1, 9, ui.Gray, ui.AlignLeft, false)
		if item != nil {
			n, size := gui.Fit(world.ITEMSYSTEM_GetSimpleNameEx(item), 80-26-2, 9, 7, false) // do sloupce (80 px), menší písmo, až pak „…“
			gui.Text(screen, n, rect.X+26, rect.Y+11+int(9-size)/2, size, itemColor(world, item), ui.AlignLeft, false)
		} else if w := player.Equip[game.EquipWeapon]; slot == game.EquipOffhand && w >= 0 && world.ITEMCLASS_IsTwoHanded(w) {
			ui.DrawIco(screen, ui.ICO_SLOT_BLOCKED, rect.X+3, rect.Y+3, ui.IcoState{W: rect.W - 6, H: rect.W - 6}) // obouruční zbraň drží i druhou ruku
		}
	}
	// rychlá místa spotřebních předmětů (klávesy R, T)
	for k := 0; k < game.NumPotionSlots; k++ {
		i := numEquip + k
		rect := menu.eqRect(i)
		var item *game.Item
		if id := world.PotionSlots[k]; id > 0 {
			item = &game.Item{ID: id, Count: world.INVEN_GetItemCount(id)}
		}
		menu.drawSlot(app, screen, world, rect, item, menu.area == 0 && menu.eq == i, true)
		gui.Text(screen, "Quick "+input.SlotName(input.Potion1+input.Action(k)), rect.X+26, rect.Y+1, 9, ui.Gray, ui.AlignLeft, false)
		if item != nil {
			n, size := gui.Fit(world.ITEMSYSTEM_GetSimpleNameEx(item), 52, 9, 7, false)
			gui.Text(screen, n, rect.X+26, rect.Y+11, size, ui.White, ui.AlignLeft, false)
		}
	}
	gui.DrawMoney(screen, world.Inventory.Money, 18, 196, 12, ui.Yellow, ui.AlignLeft, true)
	bonus := player.CHAR_GetAttr(game.AttrDamageBonus)
	gui.Text(screen, fmt.Sprintf("Damage %d – %d", player.CHAR_GetAttr(game.AttrMinDamage)+bonus, player.CHAR_GetAttr(game.AttrDamage)+bonus), 18, 212, 10, ui.White, ui.AlignLeft, false)
	// obrana včetně ‰ bonusu (Increase Defense), jak ji počítá zásah
	def := (player.CHAR_GetAttr(game.AttrDefensePct) + 1000) * player.CHAR_GetAttr(game.AttrDefense) / 1000
	gui.Text(screen, fmt.Sprintf("Defense %d", def), 98, 212, 10, ui.White, ui.AlignLeft, false)
	// vlastnosti z výbavy ve dvou sloupcích
	for i, option := range world.EquipOptionTotals(player) {
		if i >= 12 {
			break
		}
		name, value, _ := strings.Cut(world.OptionText(option), ": ")
		name = strings.TrimPrefix(name, "Increase ") // „Increase Defense“ → „Defense“, aby se vešlo
		x, y := 18+i%2*86, 228+i/2*11
		gui.Text(screen, value, x+80, y, 8, ui.White, ui.AlignRight, false)
		name, size := gui.Fit(name, 78-gui.Measure(value, 8, false), 8, 6.5, false)
		gui.Text(screen, name, x, y, size, color.RGBA{180, 220, 255, 255}, ui.AlignLeft, false)
	}
	// tašky: hlavní batoh (64 míst) a pod ním úkolový (označený Q)
	qr := menu.cellRect(2*game.QuestBag, 0)
	gui.Text(screen, "Q", qr.X-10, qr.Y+qr.H/2-6, 10, ui.Gray, ui.AlignLeft, true) // na střed první řady úkolů
	for b := 0; b < game.NumBags; b++ {
		size := world.Inventory.INVEN_GetBagSize(b)
		for k := 0; k < max(size, game.BagSlots); k++ {
			r, c := b*2+k/8, k%8
			var item *game.Item
			if k < size {
				item = world.Inventory.Slots[b][k]
			}
			menu.drawSlot(app, screen, world, menu.cellRect(r, c), item, menu.area == 1 && menu.row == r && menu.col == c, k < size)
			if item != nil && b != game.QuestBag && world.ItemIsUpgrade(player, item) { // lepší než nasazený
				cr := menu.cellRect(r, c)
				ui.DrawIco(screen, ui.ICO_UPGRADE, cr.X+cr.W-7, cr.Y+1, ui.IcoState{})
			}
			if (menu.moving && menu.mb == b && menu.ms == k) || (menu.applying && menu.ab == b && menu.as == k) {
				cr := menu.cellRect(r, c)
				ui.FillRect(screen, cr.X, cr.Y, cr.W, cr.H, color.NRGBA{255, 220, 120, 70})
			}
		}
	}
	// popis
	item, equipped := menu.selected(scene, world)
	x, y := invInfoX, 42
	cmpChar := player // porovnání s nasazeným jen u předmětu z batohu
	if equipped || menu.area == 0 {
		cmpChar = nil
	}
	if _, slot, ok := world.ItemCompareTarget(cmpChar, item); ok { // slot, který se po nasazení vymění
		for i, s := range eqOrder {
			if s == slot && i < numEquip {
				rect := menu.eqRect(i)
				ui.StrokeRect(screen, ui.Rect{X: rect.X - 2, Y: rect.Y - 2, W: 78, H: rect.H + 4}, compareFrame)
			}
		}
	}
	if item == nil {
		switch {
		case menu.area == 0 && menu.eq >= numEquip:
			for _, l := range gui.Wrap("Quick slot "+input.Name(input.Potion1+input.Action(menu.eq-numEquip))+": empty. Move a potion, consumable or resurrection scroll here, or press "+
				input.Name(input.ItemQuick1)+"/"+input.Name(input.ItemQuick2)+" on it in your bags.", 110, 9) {
				gui.Text(screen, l, x, y, 9, ui.Gray, ui.AlignLeft, false)
				y += 11
			}
		case menu.area == 0:
			gui.Text(screen, eqNames[eqOrder[menu.eq]]+": empty", x, y, 10, ui.Gray, ui.AlignLeft, false)
		}
	} else {
		for _, l := range gui.Wrap(world.ITEMSYSTEM_GetSimpleNameEx(item), invInfoW, 11) {
			gui.Text(screen, l, x, y, 11, itemColor(world, item), ui.AlignLeft, true)
			y += 14
		}
		class, cs := gui.Fit(world.ClassName(item.ID), invInfoW, 9, 7, false)
		gui.Text(screen, class, x, y, cs, ui.Gray, ui.AlignLeft, false)
		y += 13
		if world.ITEMSYSTEM_IsEquipment(item.ID) {
			y = drawEquipInfo(gui, screen, world, item, x, y, invInfoW, 9)
		}
		y = drawStatLines(gui, screen, world.ItemStatsCompared(cmpChar, item), x, y, invInfoW, 9, 12)
		if q := world.QuestOfItem(item.ID); q >= 0 { // úkol, ke kterému předmět patří
			title, ts := gui.Fit("Quest: "+res.CleanText(world.QuestTitle(q)), invInfoW, 9, 7, false)
			gui.Text(screen, title, x, y, ts, ui.Yellow, ui.AlignLeft, false)
			y += 12
		}
		if d := world.ITEMSYSTEM_FindDescID(item.ID); d != "" {
			y += 2
			drawFitText(gui, screen, d, x, y, invInfoW, 240-y, 9, ui.White)
		}
		if pr := world.ITEM_GetSellPrice(item); pr > 0 && y < 244 {
			gui.Text(screen, "Sells for", x, 244, 9, ui.Yellow, ui.AlignLeft, false)
			gui.DrawMoney(screen, pr, x+44, 244, 9, ui.Yellow, ui.AlignLeft, false)
		}
	}
	help := input.Hints(input.Hint(input.ItemUse, "use / equip"), input.Hint(input.ItemMove, "move"), input.Hint(input.ItemDiscard, "discard"),
		input.Name(input.ItemQuick1)+"/"+input.Hint(input.ItemQuick2, "quick slot"))
	switch {
	case menu.area == 1 && menu.row == invRecipeRow && menu.col >= 4:
		help = input.Hint(input.ItemUse, "open bestiary")
	case menu.area == 1 && menu.row == invRecipeRow:
		help = input.Hint(input.ItemUse, "open recipes")
	case menu.area == 1 && item != nil && world.QuestOfItem(item.ID) >= 0:
		help = input.Hints(input.Hint(input.ItemUse, "show quest"), input.Hint(input.ItemMove, "move"))
	case menu.area == 0 && menu.eq >= numEquip:
		help = input.Hint(input.ItemUse, "clear quick slot")
	case menu.area == 0:
		help = input.Hint(input.ItemUse, "unequip")
	}
	gui.Text(screen, help, ScreenW/2, ScreenH-32, 9, ui.Gray, ui.AlignCenter, false)
}

// shopMenu – obchod NPC (STOREMENU): karta Buy (zboží) a Sell (inventář), vpravo popis předmětu.
type shopMenu struct {
	shop   *game.Shop
	sell   bool
	focus  int
	scroll int
	count  int
	msg    string
}

const shopRows = 11

type sellRef struct{ b, s int }

func (menu *shopMenu) sellList(world *game.World) []sellRef {
	var out []sellRef
	for b := 0; b < game.NumBags; b++ {
		for s := 0; s < world.Inventory.INVEN_GetBagSize(b); s++ {
			if item := world.Inventory.Slots[b][s]; item != nil && !world.ITEMSYSTEM_IsQuestItem(item.ID) {
				out = append(out, sellRef{b, s})
			}
		}
	}
	return out
}

func (menu *shopMenu) n(world *game.World) int {
	if menu.sell {
		return len(menu.sellList(world))
	}
	return len(menu.shop.Items)
}

func (menu *shopMenu) item(world *game.World, i int) *game.Item {
	if menu.sell {
		l := menu.sellList(world)
		if i < 0 || i >= len(l) {
			return nil
		}
		return world.Inventory.Slots[l[i].b][l[i].s]
	}
	if i < 0 || i >= len(menu.shop.Items) {
		return nil
	}
	return menu.shop.Items[i].It
}

func shopRowRect(i int) ui.Rect { return ui.Rect{X: 14, Y: 46 + 20*i, W: 250, H: 19} }

// tutorialPulse – fáze pulzování nápověd pro nové hráče: 0 → 1 → 0 za 50 snímků.
func tutorialPulse(app *App) float64 {
	return (1 - math.Cos(2*math.Pi*float64(app.Frame%50)/50)) / 2
}

// tutorialGold – barva od from ke zlaté podle fáze p.
func tutorialGold(from color.Color, p float64) color.NRGBA {
	c := color.NRGBAModel.Convert(from).(color.NRGBA)
	mix := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*p) }
	return color.NRGBA{mix(c.R, 255), mix(c.G, 205), mix(c.B, 60), 255}
}

// drawTutorialFrame – pulzující zlatý rámeček kolem předmětu, který má hráč použít (nápověda úkolu).
func drawTutorialFrame(app *App, screen *ebiten.Image, rect ui.Rect) {
	p := tutorialPulse(app)
	c := color.NRGBA{255, 205, 60, uint8(120 + 135*p)}
	grow := int(2 * p)
	ui.StrokeRect(screen, ui.Rect{X: rect.X - 1 - grow, Y: rect.Y - 1 - grow, W: rect.W + 2 + 2*grow, H: rect.H + 2 + 2*grow}, c)
	ui.StrokeRect(screen, ui.Rect{X: rect.X - grow, Y: rect.Y - grow, W: rect.W + 2*grow, H: rect.H + 2*grow}, c)
}

// drawScrollArrows – blikající šipky nad prvním a pod posledním řádkem seznamu, když jsou nad nebo pod
// viditelnou částí (top = první zobrazená položka, rows viditelných z n) další položky.
func drawScrollArrows(app *App, screen *ebiten.Image, first, last ui.Rect, top, rows, n int) {
	ax, blink := first.X+first.W/2-6, ui.IcoState{Alpha: uint8(160 + 95*(app.Frame/4%2))}
	if top > 0 {
		ui.DrawIco(screen, ui.ICO_ARROW_UP, ax, first.Y-10, blink)
	}
	if top+rows < n {
		ui.DrawIco(screen, ui.ICO_ARROW_DOWN, ax, last.Y+last.H+1, blink)
	}
}

func (menu *shopMenu) update(app *App, scene *gameScene) bool {
	world := scene.session.World
	if world.PopupMsg != nil {
		scene.updatePopup(app)
		return false
	}
	if input.MenuBack() {
		return true
	}
	if input.Act(input.NextTab) || input.Act(input.PrevTab) || clicked(ui.Rect{X: 14, Y: 18, W: 70, H: 18}) || clicked(ui.Rect{X: 90, Y: 18, W: 70, H: 18}) {
		menu.sell = !menu.sell
		menu.focus, menu.scroll, menu.count, menu.msg = 0, 0, 1, ""
	}
	n := menu.n(world)
	if n > 0 {
		if input.MenuUp() {
			menu.focus = (menu.focus + n - 1) % n
			menu.count = 1
		}
		if input.MenuDown() {
			menu.focus = (menu.focus + 1) % n
			menu.count = 1
		}
	}
	item := menu.item(world, menu.focus)
	if item != nil && world.ITEMSYSTEM_IsStackable(item.ID) {
		maxN := 99
		if menu.sell || menu.shop.Items[menu.focus].Static { // prodej / zásoba prodavače: nejvýš, kolik je
			maxN = max(item.Count, 1)
		}
		if input.MenuRight() {
			menu.count = min(menu.count+1, maxN)
		}
		if input.MenuLeft() {
			menu.count = max(menu.count-1, 1)
		}
	} else {
		menu.count = 1
	}
	if menu.count < 1 {
		menu.count = 1
	}
	if menu.focus < menu.scroll {
		menu.scroll = menu.focus
	}
	if menu.focus >= menu.scroll+shopRows {
		menu.scroll = menu.focus - shopRows + 1
	}
	ok := input.MenuOK()
	for r := 0; r < shopRows; r++ {
		if clicked(shopRowRect(r)) && menu.scroll+r < n {
			ok = menu.focus == menu.scroll+r
			menu.focus = menu.scroll + r
		}
	}
	if menu.sell && item != nil && world.ITEM_IsRealBroken(item) && input.Act(input.Option2) { // ocenění (Investigate)
		world.POPUPMSG_CreateYesNOFromTextData(5, func() {
			world.POPUPMSG_CreateOKFromTextData(world.STORE_RepairItem(item), nil)
			scene.session.SAVE_Save()
		})
		return false
	}
	if ok && item != nil {
		var msg string
		if menu.sell {
			l := menu.sellList(world)
			msg = world.STORE_SellItem(l[menu.focus].b, l[menu.focus].s, menu.count)
			if menu.focus >= menu.n(world) {
				menu.focus = max(menu.n(world)-1, 0)
			}
		} else {
			msg = world.STORE_BuyItem(menu.shop, menu.focus, menu.count)
		}
		if msg != "" {
			menu.msg = msg
			app.audio.PlaySE("UI_Not")
		} else {
			menu.msg = ""
		}
		menu.count = 1
	}
	return false
}

func (menu *shopMenu) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	fillScreen(screen, color.NRGBA{0, 0, 0, 200})
	ui.RoundRect(screen, 6, 14, ScreenW-12, ScreenH-28)
	for i, t := range []string{"Buy", "Sell"} {
		var c color.Color = ui.Gray
		if (i == 1) == menu.sell {
			c = ui.Yellow
		}
		size, y := 14.0, 18.0
		if i == 1 && !menu.sell && world.TutorialAppraise(nil) { // nápověda: neoceněná dýka se oceňuje v Sell
			p := tutorialPulse(app)
			size, c = 14*(1+0.25*p), tutorialGold(c, p)
			y -= 2 * p // zvětšuje se kolem středu
		}
		gui.Text(screen, t, 48+76*i, int(y), size, c, ui.AlignCenter, true)
	}
	gui.Text(screen, world.CHAR_GetName(menu.shop.NPC), ScreenW-16, 19, 11, ui.White, ui.AlignRight, true)
	if m := menu.shop.Markup; m != 0 && m != 100 && !menu.sell { // pouliční prodavač: jeho ceny proti městu
		label, c := fmt.Sprintf("Prices +%d%%", m-100), statRed
		if m < 100 {
			label, c = fmt.Sprintf("Prices −%d%%", 100-m), statGreen
		}
		gui.Text(screen, label, 200, 21, 9, c, ui.AlignLeft, false)
	}
	n := menu.n(world)
	for r := 0; r < shopRows && menu.scroll+r < n; r++ {
		i := menu.scroll + r
		item := menu.item(world, i)
		rowRect := shopRowRect(r)
		if i == menu.focus {
			ui.FillRect(screen, rowRect.X, rowRect.Y, rowRect.W, rowRect.H, color.NRGBA{255, 220, 150, 50})
		}
		if menu.sell && world.TutorialAppraise(item) { // nápověda: tuhle dýku ocenit
			drawTutorialFrame(app, screen, rowRect)
		}
		gui.DrawIcon(screen, world.ITEM_GetIconImage(item), rowRect.X+2, rowRect.Y+1, 1, 0)
		name := world.ITEMSYSTEM_GetSimpleNameEx(item)
		if world.ITEMSYSTEM_IsStackable(item.ID) && (menu.sell || menu.shop.Items[i].Static) && item.Count > 1 {
			name += fmt.Sprintf(" ×%d", item.Count)
		}
		name, _ = gui.Fit(name, float64(rowRect.W-22-80), 11, 11, false) // místo pro cenu
		gui.Text(screen, name, rowRect.X+22, rowRect.Y+3, 11, itemColor(world, item), ui.AlignLeft, false)
		price := world.STORE_GetBuyPrice(menu.shop, item)
		if menu.sell {
			price = world.ITEM_GetSellPrice(item)
		}
		pc := ui.Yellow
		if !menu.sell && price > world.Inventory.Money {
			pc = color.RGBA{255, 110, 110, 255}
		}
		if menu.sell && world.ITEMDATABASE_IsNoSell(item.ID) { // tlačítko Sell by bylo vypnuté
			gui.Text(screen, "Not for sale", rowRect.X+rowRect.W-4, rowRect.Y+3, 10, ui.Gray, ui.AlignRight, false)
			continue
		}
		gui.DrawMoney(screen, price, rowRect.X+rowRect.W-4, rowRect.Y+3, 11, pc, ui.AlignRight, false)
	}
	if n == 0 {
		gui.Text(screen, "Nothing here.", 140, 120, 12, ui.Gray, ui.AlignCenter, false)
	}
	drawScrollArrows(app, screen, shopRowRect(0), shopRowRect(shopRows-1), menu.scroll, shopRows, n)
	// popis
	x, y := 278, 46
	if item := menu.item(world, menu.focus); item != nil {
		for _, l := range gui.Wrap(world.ITEMSYSTEM_GetSimpleNameEx(item), 186, 12) {
			gui.Text(screen, l, x, y, 12, itemColor(world, item), ui.AlignLeft, true)
			y += 15
		}
		gui.Text(screen, world.ClassName(item.ID), x, y, 10, ui.Gray, ui.AlignLeft, false)
		y += 14
		if world.ITEMSYSTEM_IsEquipment(item.ID) {
			y = drawEquipInfo(gui, screen, world, item, x, y, 186, 10)
		}
		y = drawStatLines(gui, screen, world.ItemStatsCompared(nil, item), x, y, 186, 10, 13)
		if d := world.ITEMSYSTEM_FindDescID(item.ID); d != "" {
			drawFitText(gui, screen, d, x, y, 186, 228-y, 10, ui.White)
		}
		if world.ITEMSYSTEM_IsStackable(item.ID) {
			price := world.STORE_GetBuyPrice(menu.shop, item)
			if menu.sell {
				price = world.ITEM_GetSellPrice(item)
			}
			gui.Text(screen, fmt.Sprintf("Quantity  < %d >   =", menu.count), x, 232, 11, ui.Yellow, ui.AlignLeft, true)
			gui.DrawMoney(screen, price*menu.count, x+110, 232, 11, ui.Yellow, ui.AlignLeft, true)
		}
	}
	if item := menu.item(world, menu.focus); menu.sell && item != nil && world.ITEM_IsRealBroken(item) {
		gui.Text(screen, fmt.Sprintf("%s (%s)", input.Hint(input.Option2, "investigate"), game.MONEY_Text(game.ITEM_GetRepairPrice())), x, 238, 11, color.RGBA{180, 220, 255, 255}, ui.AlignLeft, true)
	}
	gui.DrawMoney(screen, world.Inventory.Money, x, 254, 13, ui.Yellow, ui.AlignLeft, true)
	if menu.msg != "" {
		gui.TextShadow(screen, menu.msg, ScreenW/2, ScreenH-46, 11, ui.Yellow, ui.AlignCenter, true)
	}
}

// drawEquipInfo – požadovaná úroveň, třídy, které předmět smějí nosit, a pro každého člena družiny,
// zda si ho může nasadit (zeleně ano, červeně ne). Vrací další y.
func drawEquipInfo(gui *ui.UI, screen *ebiten.Image, world *game.World, item *game.Item, x, y int, width, size float64) int {
	lineH := int(size) + 3
	gui.Text(screen, fmt.Sprintf("Required level %d", world.ITEM_GetEquipLevel(item)), x, y, size, ui.White, ui.AlignLeft, false)
	y += lineH
	if names := world.ITEM_ClassNames(item.ID); len(names) > 0 && len(names) < 6 {
		for _, l := range gui.Wrap("Class: "+strings.Join(names, ", "), width, size) {
			gui.Text(screen, l, x, y, size, ui.Gray, ui.AlignLeft, false)
			y += lineH
		}
	}
	for _, member := range world.PartyMembers() {
		ok, _ := world.CHAR_CanEquipItem(member, item)
		label, c := "Equippable", color.Color(statGreen)
		if !ok {
			label, c = "Not equippable", statRed
		}
		label, ls := gui.Fit(label, width*0.58, size, size-3, false)
		lw := int(gui.Measure(label, ls, false))
		name, ns := gui.Fit(world.CHAR_GetName(member), width-float64(lw)-6, size, size-3, false)
		gui.Text(screen, name, x, y, ns, ui.White, ui.AlignLeft, false)
		gui.Text(screen, label, x+int(width), y, ls, c, ui.AlignRight, false)
		y += lineH
	}
	return y
}

// Barvy porovnání vybavení: bez porovnání modře (jako dřív), lepší zeleně, horší / ztracené červeně.
var (
	statBlue     = color.RGBA{180, 220, 255, 255}
	statGreen    = color.RGBA{120, 230, 110, 255}
	statRed      = color.RGBA{255, 110, 110, 255}
	compareFrame = color.RGBA{120, 220, 255, 255}
)

// drawStatLines – hodnoty předmětu: název vlevo (zmenší se, aby se vešel), hodnota vpravo, barva podle
// porovnání. Vrací y pod posledním řádkem.
func drawStatLines(gui *ui.UI, screen *ebiten.Image, lines []game.StatLine, x, y int, width, size float64, lineH int) int {
	for _, line := range lines {
		c := statBlue
		switch line.Cmp {
		case game.CmpBetter:
			c = statGreen
		case game.CmpWorse:
			c = statRed
		}
		if line.Value == "" || gui.Measure(line.Value, size, false) > width*0.6 { // dlouhý text (dovednost, éter) celý
			for _, l := range gui.Wrap(line.Text(), width, size) {
				gui.Text(screen, l, x, y, size, c, ui.AlignLeft, false)
				y += lineH
			}
			continue
		}
		vw := gui.Measure(line.Value, size, false)
		name, ns := gui.Fit(strings.TrimPrefix(line.Name, "Increase "), width-vw-5, size, size-2.5, false)
		gui.Text(screen, name, x, y, ns, c, ui.AlignLeft, false)
		gui.Text(screen, line.Value, x+int(width), y, size, c, ui.AlignRight, false)
		y += lineH
	}
	return y
}

// drawFitText – zalomený text do výšky maxH: když se nevejde, písmo se zmenší (nejvýš o 2 body),
// pak se zkrátí třemi tečkami.
func drawFitText(gui *ui.UI, screen *ebiten.Image, s string, x, y int, width float64, maxH int, size float64, c color.Color) {
	lines := gui.Wrap(s, width, size)
	for floor := size - 2; len(lines)*int(size+2) > maxH && size > floor; {
		size -= 0.5
		lines = gui.Wrap(s, width, size)
	}
	lineH := int(size + 2)
	if n := max(maxH/lineH, 1); len(lines) > n {
		lines = lines[:n]
		last, _ := gui.Fit(lines[n-1]+"…", width, size, size, false)
		lines[n-1] = last
	}
	for _, l := range lines {
		gui.Text(screen, l, x, y, size, c, ui.AlignLeft, false)
		y += lineH
	}
}

// mixMenu – výroba (Fusion Machine): seznam naučených receptů, suroviny a cena.
type mixMenu struct {
	focus  int
	scroll int
	msg    string
	pick   bool // výběr zbraně/zbroje pro zvláštní recept (Chaos)
	pfocus int
	view   bool // jen prohlížení (z inventáře): vyrábí se u Fusion Machine
}

func (menu *mixMenu) update(app *App, scene *gameScene) bool {
	world := scene.session.World
	if menu.pick {
		return menu.updatePick(app, scene)
	}
	if input.MenuBack() {
		return true
	}
	rs := world.KnownRecipes()
	n := len(rs)
	if n > 0 {
		if input.MenuUp() {
			menu.focus = (menu.focus + n - 1) % n
		}
		if input.MenuDown() {
			menu.focus = (menu.focus + 1) % n
		}
	}
	if menu.focus < menu.scroll {
		menu.scroll = menu.focus
	}
	if menu.focus >= menu.scroll+shopRows {
		menu.scroll = menu.focus - shopRows + 1
	}
	ok := input.MenuOK()
	for r := 0; r < shopRows; r++ {
		if clicked(shopRowRect(r)) && menu.scroll+r < n {
			ok = menu.focus == menu.scroll+r
			menu.focus = menu.scroll + r
		}
	}
	if ok && menu.view {
		menu.msg = "Items are made at a Fusion Machine."
		ok = false
	}
	if ok && menu.focus < n {
		r := rs[menu.focus]
		switch {
		case world.RecipeSpecial(r) >= 0 && !world.MIXSYSTEM_CanMake(r):
			menu.msg = "You don't have the required materials."
		case world.RecipeSpecial(r) >= 0:
			if len(world.SpecialCandidates()) == 0 {
				menu.msg = "You have no weapon or armor in your bags."
			} else {
				menu.pick, menu.pfocus, menu.msg = true, 0, ""
				app.audio.PlaySE("UI_MenuOp")
			}
		default:
			menu.msg = world.MIXSYSTEM_MakeItem(r, nil)
		}
	}
	return false
}

func (menu *mixMenu) updatePick(app *App, scene *gameScene) bool {
	world := scene.session.World
	cs := world.SpecialCandidates()
	if input.MenuBack() || len(cs) == 0 {
		menu.pick = false
		return false
	}
	n := len(cs)
	if input.MenuUp() {
		menu.pfocus = (menu.pfocus + n - 1) % n
	}
	if input.MenuDown() {
		menu.pfocus = (menu.pfocus + 1) % n
	}
	menu.pfocus = min(menu.pfocus, n-1)
	ok := input.MenuOK()
	top := max(0, menu.pfocus-shopRows+1)
	for r := 0; r < shopRows; r++ {
		if clicked(shopRowRect(r)) && top+r < n {
			ok = menu.pfocus == top+r
			menu.pfocus = top + r
		}
	}
	if ok {
		rs := world.KnownRecipes()
		if menu.focus < len(rs) {
			menu.msg = world.MIXSYSTEM_MakeItem(rs[menu.focus], cs[menu.pfocus])
		}
		menu.pick = false
	}
	return false
}

func (menu *mixMenu) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	fillScreen(screen, color.NRGBA{0, 0, 0, 200})
	ui.RoundRect(screen, 6, 14, ScreenW-12, ScreenH-28)
	title := "Fusion"
	if menu.view {
		title = "Recipes"
	}
	gui.Text(screen, title, 48, 18, 14, ui.Yellow, ui.AlignCenter, true)
	rs := world.KnownRecipes()
	if len(rs) == 0 {
		gui.Text(screen, "You don't know any recipes yet.", ScreenW/2, 120, 12, ui.Gray, ui.AlignCenter, false)
		gui.Text(screen, "Recipes are learned by using recipe items.", ScreenW/2, 140, 11, ui.Gray, ui.AlignCenter, false)
	}
	if menu.pick {
		menu.drawPick(app, scene, screen)
		return
	}
	drawScrollArrows(app, screen, shopRowRect(0), shopRowRect(shopRows-1), menu.scroll, shopRows, len(rs))
	for r := 0; r < shopRows && menu.scroll+r < len(rs); r++ {
		i := menu.scroll + r
		rowRect := shopRowRect(r)
		if i == menu.focus {
			ui.FillRect(screen, rowRect.X, rowRect.Y, rowRect.W, rowRect.H, color.NRGBA{255, 220, 150, 50})
		}
		id, _ := world.RecipeResult(rs[i])
		gui.DrawIcon(screen, world.ItemIcon(id), rowRect.X+2, rowRect.Y+1, 1, 0)
		c := ui.Gray
		if world.MIXSYSTEM_CanMake(rs[i]) {
			c = ui.White
		}
		gui.Text(screen, world.ITEMSYSTEM_GetSimpleNameEx(&game.Item{ID: id}), rowRect.X+22, rowRect.Y+3, 11, c, ui.AlignLeft, false)
	}
	if menu.focus < len(rs) {
		r := rs[menu.focus]
		id, n := world.RecipeResult(r)
		x, y := 278, 46
		name := world.ITEMSYSTEM_GetSimpleNameEx(&game.Item{ID: id})
		if n > 1 {
			name += fmt.Sprintf(" ×%d", n)
		}
		gui.Text(screen, name, x, y, 12, ui.Yellow, ui.AlignLeft, true)
		y += 20
		gui.Text(screen, "Materials:", x, y, 10, ui.Gray, ui.AlignLeft, false)
		y += 14
		for _, stuff := range world.MIXSYSTEM_GetStuffItem(r) {
			have := world.INVEN_GetItemCount(stuff.ID)
			c := color.RGBA{180, 220, 255, 255}
			if have < stuff.Need {
				c = color.RGBA{255, 110, 110, 255}
			}
			gui.DrawIcon(screen, world.ItemIcon(stuff.ID), x, y-2, 1, 0)
			gui.Text(screen, fmt.Sprintf("%s  %d/%d", world.ITEMSYSTEM_GetSimpleNameEx(&game.Item{ID: stuff.ID}), have, stuff.Need), x+20, y, 10, c, ui.AlignLeft, false)
			y += 18
		}
		if world.RecipeSpecial(r) >= 0 {
			gui.DrawIcon(screen, world.ItemIcon(world.RecipeSpecial(r)), x, y-2, 1, 0)
			gui.Text(screen, "Weapon or armor (chosen when making)", x+20, y, 10, color.RGBA{180, 220, 255, 255}, ui.AlignLeft, false)
			y += 18
		}
		if cost := world.RecipeCost(r); cost > 0 {
			gui.Text(screen, "Cost:", x, y+4, 10, ui.Yellow, ui.AlignLeft, false)
			gui.DrawMoney(screen, cost, x+32, y+4, 10, ui.Yellow, ui.AlignLeft, false)
		}
	}
	if !menu.view { // peníze jen u výroby (Fusion), v přehledu receptů ne
		gui.DrawMoney(screen, world.Inventory.Money, 278, 254, 13, ui.Yellow, ui.AlignLeft, true)
	}
	if menu.msg != "" {
		gui.TextShadow(screen, menu.msg, ScreenW/2, ScreenH-46, 11, ui.Yellow, ui.AlignCenter, true)
	}
}

func (menu *mixMenu) drawPick(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	cs := world.SpecialCandidates()
	top := max(0, menu.pfocus-shopRows+1)
	gui.Text(screen, "Choose the weapon or armor to imbue with Chaos Mana", ScreenW/2+40, 21, 11, ui.White, ui.AlignCenter, false)
	drawScrollArrows(app, screen, shopRowRect(0), shopRowRect(shopRows-1), top, shopRows, len(cs))
	for r := 0; r < shopRows && top+r < len(cs); r++ {
		i := top + r
		rowRect := shopRowRect(r)
		if i == menu.pfocus {
			ui.FillRect(screen, rowRect.X, rowRect.Y, rowRect.W, rowRect.H, color.NRGBA{255, 220, 150, 50})
		}
		gui.DrawIcon(screen, world.ITEM_GetIconImage(cs[i]), rowRect.X+2, rowRect.Y+1, 1, 0)
		gui.Text(screen, world.ITEMSYSTEM_GetSimpleNameEx(cs[i]), rowRect.X+22, rowRect.Y+3, 11, itemColor(world, cs[i]), ui.AlignLeft, false)
	}
	if menu.pfocus < len(cs) {
		item := cs[menu.pfocus]
		x, y := 278, 66
		gui.Text(screen, world.ITEMSYSTEM_GetSimpleNameEx(item), x, y, 11, itemColor(world, item), ui.AlignLeft, true)
		y += 16
		gui.Text(screen, fmt.Sprintf("Required level %d", world.ITEM_GetEquipLevel(item)), x, y, 9, ui.White, ui.AlignLeft, false)
		y += 13
		for _, l := range world.ItemStats(item) {
			gui.Text(screen, l, x, y, 9, color.RGBA{180, 220, 255, 255}, ui.AlignLeft, false)
			y += 12
		}
	}
}

// bestiaryMenu – bestiář (z inventáře): zabité příšery, kde žijí a co z nich padá.
type bestiaryMenu struct {
	focus, scroll int
	dropScroll    int
	rend          *game.Renderer
	preview       map[int]*game.Char // náhled příšery (postava se vytvoří jednou)
	entries       map[int]game.BestiaryEntry
}

const bestiaryDropRows = 9

func (menu *bestiaryMenu) entry(world *game.World, id int) game.BestiaryEntry {
	if menu.entries == nil {
		menu.entries = map[int]game.BestiaryEntry{}
	}
	e, ok := menu.entries[id]
	if !ok {
		e = world.Bestiary(id)
		menu.entries[id] = e
	}
	return e
}

func (menu *bestiaryMenu) update(app *App, scene *gameScene) bool {
	world := scene.session.World
	if input.MenuBack() {
		return true
	}
	ids := world.BestiaryList()
	n := len(ids)
	old := menu.focus
	if n > 0 {
		if input.MenuUp() {
			menu.focus = (menu.focus + n - 1) % n
		}
		if input.MenuDown() {
			menu.focus = (menu.focus + 1) % n
		}
		if input.MenuLeft() {
			menu.dropScroll = max(menu.dropScroll-1, 0)
		}
		if input.MenuRight() {
			menu.dropScroll++
		}
	}
	for r := 0; r < shopRows; r++ {
		if clicked(shopRowRect(r)) && menu.scroll+r < n {
			menu.focus = menu.scroll + r
		}
	}
	if _, dy := ebiten.Wheel(); dy != 0 && n > 0 {
		mx, _ := mouse()
		if mx < 270 {
			menu.focus = max(0, min(menu.focus-int(dy), n-1))
		} else {
			menu.dropScroll = max(menu.dropScroll-int(dy), 0)
		}
	}
	if menu.focus != old {
		menu.dropScroll = 0
	}
	if menu.focus < menu.scroll {
		menu.scroll = menu.focus
	}
	if menu.focus >= menu.scroll+shopRows {
		menu.scroll = menu.focus - shopRows + 1
	}
	return false
}

func (menu *bestiaryMenu) draw(app *App, scene *gameScene, screen *ebiten.Image) {
	gui := app.UI
	world := scene.session.World
	fillScreen(screen, color.NRGBA{0, 0, 0, 240})
	ui.RoundRect(screen, 6, 14, ScreenW-12, ScreenH-28)
	gui.Text(screen, "Bestiary", 48, 18, 14, ui.Yellow, ui.AlignCenter, true)
	ids := world.BestiaryList()
	gui.Text(screen, fmt.Sprintf("%d / %d kills", len(ids), world.Stats.TotalKills()), ScreenW-20, 21, 9, ui.Gray, ui.AlignRight, false)
	if len(ids) == 0 {
		gui.Text(screen, "No monsters defeated yet.", ScreenW/2, 120, 12, ui.Gray, ui.AlignCenter, false)
		gui.Text(screen, "Each defeated monster is recorded here.", ScreenW/2, 140, 11, ui.Gray, ui.AlignCenter, false)
		return
	}
	menu.focus = min(menu.focus, len(ids)-1)
	drawScrollArrows(app, screen, shopRowRect(0), shopRowRect(shopRows-1), menu.scroll, shopRows, len(ids))
	for r := 0; r < shopRows && menu.scroll+r < len(ids); r++ {
		i := menu.scroll + r
		rowRect := shopRowRect(r)
		if i == menu.focus {
			ui.FillRect(screen, rowRect.X, rowRect.Y, rowRect.W, rowRect.H, color.NRGBA{255, 220, 150, 50})
		}
		e := menu.entry(world, ids[i])
		c := ui.White
		if e.Boss {
			c = color.RGBA{255, 140, 90, 255}
		}
		gui.Text(screen, fmt.Sprintf("Lv %d", e.Level), rowRect.X+4, rowRect.Y+4, 9, ui.Gray, ui.AlignLeft, false)
		gui.Text(screen, e.Name, rowRect.X+40, rowRect.Y+3, 11, c, ui.AlignLeft, false)
		gui.Text(screen, fmt.Sprintf("×%d", e.Kills), rowRect.X+rowRect.W-4, rowRect.Y+4, 9, ui.Gray, ui.AlignRight, false)
	}
	// detail
	e := menu.entry(world, ids[menu.focus])
	x, y := 278, 40
	if menu.rend == nil {
		menu.rend, menu.preview = game.NewRenderer(world), map[int]*game.Char{}
	}
	monster := menu.preview[e.ID]
	if monster == nil {
		monster = world.NewMonster(e.ID)
		monster.Dir = 2
		menu.preview[e.ID] = monster
	}
	if app.GameTick() {
		monster.Frame++ // animace stání
	}
	ui.FillRect(screen, x, y, 64, 64, color.NRGBA{0, 0, 0, 90})
	sub := screen.SubImage(image.Rect(x, y, x+64, y+64)).(*ebiten.Image)
	menu.rend.DrawChar(sub, monster, float64(x+32), float64(y+56), 1)
	tx := x + 72
	gui.Text(screen, e.Name, tx, y, 12, ui.Yellow, ui.AlignLeft, true)
	kind := "Monster"
	if e.Boss {
		kind = "Boss"
	}
	gui.Text(screen, fmt.Sprintf("%s, Level %d", kind, e.Level), tx, y+18, 9, ui.White, ui.AlignLeft, false)
	gui.Text(screen, fmt.Sprintf("Defeated: %d", e.Kills), tx, y+31, 9, ui.White, ui.AlignLeft, false)
	where := "Unknown"
	if len(e.Maps) > 0 {
		where = strings.Join(e.Maps[:min(len(e.Maps), 3)], ", ")
		if len(e.Maps) > 3 {
			where += fmt.Sprintf(" +%d", len(e.Maps)-3)
		}
	}
	gui.Text(screen, "Found in:", tx, y+44, 9, ui.Gray, ui.AlignLeft, false)
	for i, line := range gui.Wrap(where, float64(ScreenW-20-tx), 9) {
		if i < 2 {
			gui.Text(screen, line, tx, y+56+i*11, 9, color.RGBA{180, 220, 255, 255}, ui.AlignLeft, false)
		}
	}
	y += 84
	gui.Text(screen, "Drops (chance per kill):", x, y, 10, ui.Gray, ui.AlignLeft, false)
	y += 14
	menu.dropScroll = min(menu.dropScroll, max(len(e.Drops)-bestiaryDropRows, 0))
	for i := menu.dropScroll; i < len(e.Drops) && i < menu.dropScroll+bestiaryDropRows; i++ {
		d := e.Drops[i]
		c := color.RGBA{180, 220, 255, 255}
		name := d.Name
		if d.Quest {
			c, name = color.RGBA{255, 220, 120, 255}, name+" (quest)"
		}
		gui.Text(screen, name, x, y, 9, c, ui.AlignLeft, false)
		gui.Text(screen, pctText(d.Pct), ScreenW-20, y, 9, ui.White, ui.AlignRight, false)
		y += 12
	}
	if len(e.Drops) > bestiaryDropRows {
		gui.Text(screen, fmt.Sprintf("%d–%d / %d", menu.dropScroll+1, min(menu.dropScroll+bestiaryDropRows, len(e.Drops)), len(e.Drops)), ScreenW-20, y+2, 8, ui.Gray, ui.AlignRight, false)
	}
	gui.Text(screen, "Up/Down: monster   Left/Right: drops", ScreenW/2, ScreenH-32, 9, ui.Gray, ui.AlignCenter, false)
}

// pctText – šance v procentech s rozumnou přesností.
func pctText(p float64) string {
	switch {
	case p >= 10:
		return fmt.Sprintf("%.0f%%", p)
	case p >= 1:
		return fmt.Sprintf("%.1f%%", p)
	case p >= 0.1:
		return fmt.Sprintf("%.2f%%", p)
	}
	return fmt.Sprintf("%.3f%%", p)
}

// drawBuffList – stavy a buffy postavy vlevo od okna inventáře (jako efekty v Minecraftu): ikona, jméno,
// účinky a odpočet, **:** u trvalých. Kreslí se na obrazovku po vložení panelu, ikona u okraje okna.
func (menu *invMenu) drawBuffList(app *App, scene *gameScene, screen *ebiten.Image, space uiSpace) {
	gui := app.UI
	list := scene.menuChar().UI_GetBuffDetails()
	if len(list) == 0 || space.ox < 22 {
		return
	}
	clock := func(d game.BuffDetail) string {
		if d.Permanent {
			return "**:**"
		}
		sec := (d.Left + 14) / 15 // ticky po 66 ms
		return fmt.Sprintf("%d:%02d", sec/60, sec%60)
	}
	icon := func(d game.BuffDetail, x, y int) { // ikona 18 × 18 (výřez 9 × 9 dvojnásobně)
		switch d.Wound {
		case game.WoundBleed, game.WoundInfection:
			if buffIconTmp == nil {
				buffIconTmp = ebiten.NewImage(9, 9)
			}
			buffIconTmp.Clear()
			ico := ui.ICO_BLEED
			if d.Wound == game.WoundInfection {
				ico = ui.ICO_INFECTION
			}
			ui.DrawIco(buffIconTmp, ico, 0, 0, ui.IcoState{})
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Scale(2, 2)
			op.GeoM.Translate(float64(x), float64(y))
			screen.DrawImage(buffIconTmp, op)
		default:
			gui.DrawRegion(screen, 3, ui.BuffIconPiece(d.Icon), x, y, ui.PartOpts{Scale: 2})
		}
	}
	// ikona hned u okraje okna, jméno a čas zprava doleva vedle ní, účinky pod tím (zarovnané doprava, nic se nezkracuje).
	// Když se text vlevo od panelu nevejde (Auto UI size – úzký okraj), zalomí se na víc řádků; seznam smí
	// pokračovat až ke spodnímu okraji obrazovky, ne jen panelu.
	ix := space.ox - 4 - 18
	width := float64(ix - 5 - 3)
	y := space.oy + 14
	effect := color.NRGBA{190, 200, 170, 255}
	for _, d := range list {
		name := gui.Wrap(d.Name, width-4, 10) // tučné písmo je o něco širší
		var lines []string
		for _, l := range d.Lines {
			lines = append(lines, gui.Wrap(l, width+20, 8)...) // účinky končí až u pravého okraje ikony
		}
		h := 19 + 13*len(name) + 10*len(lines)
		if y+h > ViewH-4 {
			break
		}
		icon(d, ix, y+6)
		for i, l := range name {
			gui.TextShadow(screen, l, ix-5, y+4+13*i, 10, ui.White, ui.AlignRight, true)
		}
		gui.TextShadow(screen, clock(d), ix-5, y+4+13*len(name), 9, ui.Gray, ui.AlignRight, false)
		for i, l := range lines {
			gui.TextShadow(screen, l, ix+18, y+16+13*len(name)+10*i, 8, effect, ui.AlignRight, false)
		}
		y += h + 3
	}
}

var buffIconTmp *ebiten.Image
