package game

import (
	"fmt"
	"image/color"
	"strings"

	"inotia3/res"
)

// Předměty – ITEMSYSTEM_*, INVEN_*, MAPITEMSYSTEM_* a CHARSYSTEM_DropItem.
//
// ITEMDATA (17 B): +0 jméno, +2 třída (ITEMCLASS), +4 úroveň, +5 příznaky (bit0 skládá se,
// bit1 pevné vlastnosti z ITEMSTATICOPT, bit2 úroveň schopnosti +10, bit3 unikát (+5),
// bit7 léčivý lektvar), +6 příznaky (bit0 posilující lektvar, bit4 nepadá náhodně,
// bit5 nelze nasadit), +7 ikona (i_item.dat), +9 cena, +13/+14 kostým, +15 index
// v ITEMWEAPON/ITEMDEFENSE, +16 typ přilby.
//
// ITEMCLASS (14 B): +0 jméno, +2 příznaky (bit0 výbava, bit1 zbraň, bit2 zbroj, bit3 úkolový,
// bit5 jednoruční, bit6 štít), +3 kategorie (2 = doplněk), +4 slot výbavy, +5 maska tříd.
const (
	NumBags      = 5     // INVEN_pBagSlot[5]
	BagSlots     = 16    // INVEN_pItem: 5 × 16 políček
	MaxStack     = 99    // INVEN_GetCumulateSaveSlotEx
	QuestBag     = 4     // úkolové předměty jdou jen do tašky 4
	QuestSlots   = 24    // úkolový batoh: 3 řady po 8 (originál 16)
	ShortcutItem = 10000 // zkratka >= ShortcutItem = předmět (ID − ShortcutItem), jinak dovednost
	GradeNormal  = 2     // ITEMGRADE: 0 Worn-Out, 1 Cheap, 2 (běžný), 3 Supreme, 4 Artisan, 5 Legendary
	MaxMapItems  = 16    // MAPITEMSYSTEM_AllocateSlot

	ItemMoney       = 0
	ItemInfBag      = 4   // Infinity Bag (16 políček)
	ItemPotionS     = 5   // Healing Potion (S)
	ItemResPrayer   = 880 // Resurrection Prayer
	ItemRestoration = 878 // Restoration Potion (CHAR_ProcessFreeWill)

	potionCooldown = 180 // CHECKTIME_nPotionTick (ticky)
	reviveCooldown = 180 // port: svitky oživení 347/647 mají vlastní odpočet (originál žádný)
	buffCooldown   = 15  // CHECKTIME_nBuffItemTick

	AttrMagicDefense = 15
	AttrItemChance   = 27 // „Item Drop Chance“ (PARTY_GetItemChance)
)

// Inventory – INVEN: tašky, jejich obsah a peníze.
type Inventory struct {
	Bags  [NumBags]*Item
	Slots [NumBags][QuestSlots]*Item // běžné tašky využijí jen BagSlots
	Money int
}

// INVEN_GetBagSize – počet políček v tašce.
func (inventory *Inventory) INVEN_GetBagSize(b int) int {
	if b < 0 || b >= NumBags || inventory.Bags[b] == nil {
		return 0
	}
	if b == QuestBag {
		return QuestSlots
	}
	return min(inventory.Bags[b].Value, BagSlots)
}

// QuestBagFull – v úkolovém batohu není volné místo: nový úkol od NPC nejde přijmout.
func (world *World) QuestBagFull() bool {
	for k := 0; k < world.Inventory.INVEN_GetBagSize(QuestBag); k++ {
		if world.Inventory.Slots[QuestBag][k] == nil {
			return false
		}
	}
	return true
}

// ---------- inventář ----------

// INVEN_Initialize – GAME_StartNewGame: Resurrection Prayer a lektvar. Všechny tašky jsou hned Infinity Bag
// (originál začíná s jednou, další se kupují): hlavní batoh má 4 × 16 = 64 míst, úkolový 16.
func (world *World) INVEN_Initialize() {
	world.Inventory = &Inventory{}
	world.INVEN_FillBags()
	world.INVEN_SaveItem(world.ITEMSYSTEM_CreateItem(ItemResPrayer))
	world.INVEN_SaveItem(world.ITEMSYSTEM_CreateItem(ItemPotionS))
}

// ITEMSYSTEM_IsBagItem – taška (ITEMCLASS 35) nebo recept na ni (639–641): s 64místným batohem nejsou potřeba,
// v obchodech se nenabízí, z příšer a odměn nepadají a z inventáře se při načtení odstraní. Totéž
// Recipe Book (32): recepty se otevírají tlačítkem z inventáře (akce Recipes), kniha jako předmět není.
func (world *World) ITEMSYSTEM_IsBagItem(id int) bool {
	return world.validItem(id) && (world.ItemClass(id) == 35 || id >= 639 && id <= 641 || id == ItemRecipeBook)
}

// ItemRecipeBook – Recipe Book (ITEMSYSTEM_IsRecipeBook): v originálu otevírá recepty, tady tlačítko v inventáři.
const ItemRecipeBook = 32

// INVEN_RemoveBagItems – odstraní tašky a recepty na ně z inventáře.
func (world *World) INVEN_RemoveBagItems() {
	for b := range world.Inventory.Slots {
		for s, item := range world.Inventory.Slots[b] {
			if item != nil && world.ITEMSYSTEM_IsBagItem(item.ID) {
				world.Inventory.Slots[b][s] = nil
			}
		}
	}
}

// INVEN_FillBags – prázdná nebo menší místa tašek dostanou Infinity Bag (16 míst); předměty zůstávají.
func (world *World) INVEN_FillBags() {
	for b := 0; b < NumBags; b++ {
		if bag := world.Inventory.Bags[b]; bag == nil || bag.Value < BagSlots {
			world.Inventory.Bags[b] = world.ITEMSYSTEM_CreateItem(ItemInfBag)
		}
	}
}

// bagRange – INVEN_FindSaveSlot: úkolové předměty (ITEMCLASS+2 bit3) do tašky 4, ostatní do tašek 0–3.
func (world *World) bagRange(id int) (int, int) {
	if world.ITEMSYSTEM_IsQuestItem(id) {
		return QuestBag, QuestBag
	}
	return 0, QuestBag - 1
}

// INVEN_SaveItem – peníze se přičtou, skládané předměty se doplní do existujících balíků.
func (world *World) INVEN_SaveItem(item *Item) (ok bool) {
	if item == nil || world.Inventory == nil {
		return false
	}
	inventory := world.Inventory
	if item.ID == ItemMoney {
		inventory.Money += item.Count
		if !world.InSolo() {
			world.Stats.Money += item.Count
		}
		return true
	}
	if world.ITEMSYSTEM_IsBagItem(item.ID) {
		return true // tašky už nejsou potřeba (zahodí se)
	}
	from, to := world.bagRange(item.ID)
	defer func() {
		if ok {
			world.QUESTSYSTEM_OnEvent(0, item.ID, 0, 0)
		}
	}()
	if world.ITEMSYSTEM_IsStackable(item.ID) {
		need := max(item.Count, 1)
		room := 0
		for b := from; b <= to; b++ {
			for s := 0; s < inventory.INVEN_GetBagSize(b); s++ {
				if other := inventory.Slots[b][s]; other == nil {
					room += MaxStack
				} else if other.ID == item.ID {
					room += MaxStack - other.Count
				}
			}
		}
		if room < need {
			return false
		}
		for b := from; b <= to && need > 0; b++ {
			for s := 0; s < inventory.INVEN_GetBagSize(b) && need > 0; s++ {
				if other := inventory.Slots[b][s]; other != nil && other.ID == item.ID && other.Count < MaxStack {
					k := min(MaxStack-other.Count, need)
					other.Count += k
					need -= k
				}
			}
		}
		for b := from; b <= to && need > 0; b++ {
			for s := 0; s < inventory.INVEN_GetBagSize(b) && need > 0; s++ {
				if inventory.Slots[b][s] == nil {
					k := min(MaxStack, need)
					other := item.ITEMSYSTEM_Copy()
					other.Count = k
					inventory.Slots[b][s] = other
					need -= k
				}
			}
		}
		return true
	}
	if b, s := world.INVEN_FindEmptySlot(item.ID); b >= 0 {
		inventory.Slots[b][s] = item
		return true
	}
	return false
}

// INVEN_FindEmptySlot – první volné políčko pro předmět (−1, −1 = plno).
func (world *World) INVEN_FindEmptySlot(id int) (int, int) {
	from, to := world.bagRange(id)
	for b := from; b <= to; b++ {
		for s := 0; s < world.Inventory.INVEN_GetBagSize(b); s++ {
			if world.Inventory.Slots[b][s] == nil {
				return b, s
			}
		}
	}
	return -1, -1
}

// INVEN_GetItemCount – kolik kusů předmětu má hráč.
func (world *World) INVEN_GetItemCount(id int) int {
	n := 0
	for b := 0; b < NumBags; b++ {
		for _, item := range world.Inventory.Slots[b] {
			if item != nil && item.ID == id {
				n += max(item.Count, 1)
			}
		}
	}
	return n
}

// INVEN_FindItemSlot – první políčko s daným předmětem.
func (world *World) INVEN_FindItemSlot(id int) (int, int) {
	for b := 0; b < NumBags; b++ {
		for s := 0; s < world.Inventory.INVEN_GetBagSize(b); s++ {
			if item := world.Inventory.Slots[b][s]; item != nil && item.ID == id {
				return b, s
			}
		}
	}
	return -1, -1
}

// INVEN_RemoveItem – odebere n kusů z políčka (n <= 0 = vše).
func (world *World) INVEN_RemoveItem(b, s, n int) {
	item := world.Inventory.Slots[b][s]
	if item == nil {
		return
	}
	defer world.QUESTSYSTEM_OnEvent(3, item.ID, 0, 0)
	if n <= 0 || !world.ITEMSYSTEM_IsStackable(item.ID) || item.Count <= n {
		world.Inventory.Slots[b][s] = nil
		return
	}
	item.Count -= n
}

// INVEN_RemoveItemData – odebere n kusů předmětu odkudkoli (pro úkoly a obchody).
func (world *World) INVEN_RemoveItemData(id, n int) bool {
	if world.INVEN_GetItemCount(id) < n {
		return false
	}
	for b := NumBags - 1; b >= 0 && n > 0; b-- {
		for s := world.Inventory.INVEN_GetBagSize(b) - 1; s >= 0 && n > 0; s-- {
			if item := world.Inventory.Slots[b][s]; item != nil && item.ID == id {
				k := min(max(item.Count, 1), n)
				world.INVEN_RemoveItem(b, s, k)
				n -= k
			}
		}
	}
	return true
}

// INVEN_MoveItem – přesun/výměna mezi políčky (stejné skládané předměty se sloučí).
func (world *World) INVEN_MoveItem(b1, s1, b2, s2 int) bool {
	inventory := world.Inventory
	if s1 >= inventory.INVEN_GetBagSize(b1) || s2 >= inventory.INVEN_GetBagSize(b2) || (b1 == b2 && s1 == s2) {
		return false
	}
	a, item := inventory.Slots[b1][s1], inventory.Slots[b2][s2]
	if a == nil {
		return false
	}
	// úkolové předměty jen v úkolové tašce
	if world.ITEMSYSTEM_IsQuestItem(a.ID) && b2 != QuestBag {
		return false
	}
	if item != nil && world.ITEMSYSTEM_IsQuestItem(item.ID) && b1 != QuestBag {
		return false
	}
	if item != nil && item.ID == a.ID && world.ITEMSYSTEM_IsStackable(a.ID) {
		k := min(MaxStack-item.Count, a.Count)
		item.Count += k
		a.Count -= k
		if a.Count <= 0 {
			inventory.Slots[b1][s1] = nil
		}
		return true
	}
	inventory.Slots[b1][s1], inventory.Slots[b2][s2] = item, a
	return true
}

// findItemPtr – políčko s daným předmětem.
func (world *World) findItemPtr(item *Item) (int, int) {
	for b := range world.Inventory.Slots {
		for s, other := range world.Inventory.Slots[b] {
			if other == item {
				return b, s
			}
		}
	}
	return -1, -1
}

// freeSlots – počet volných políček v taškách.
func (world *World) freeSlots() int {
	n := 0
	for b := 0; b < QuestBag; b++ {
		for k := 0; k < world.Inventory.INVEN_GetBagSize(b); k++ {
			if world.Inventory.Slots[b][k] == nil {
				n++
			}
		}
	}
	return n
}

// INVEN_SaveItemData – n kusů předmětu do inventáře, co se nevejde, padne na zem.
func (world *World) INVEN_SaveItemData(id, n int) {
	if id == ItemMoney {
		world.Inventory.Money += n
		return
	}
	n = max(n, 1)
	for n > 0 {
		item := world.ITEMSYSTEM_CreateItem(id)
		if item == nil {
			return
		}
		k := 1
		if world.ITEMSYSTEM_IsStackable(id) {
			k = min(n, MaxStack)
			item.Count = k
		}
		n -= k
		if !world.INVEN_SaveItem(item) && world.PLAYER_pActivePlayer != nil {
			world.MAPITEMSYSTEM_Add(item, world.PLAYER_pActivePlayer.X, world.PLAYER_pActivePlayer.Y)
		}
	}
}

// EquipSlot – CHAR_SetEquipItem: předmět (ID z ITEMDATA) do konkrétního slotu.
func (character *Char) EquipSlot(slot, item int) {
	if slot >= 0 && slot < NumEquip {
		character.Equip[slot] = item
		character.costumeOK = false
		character.defCache = map[int]int{}
		character.CHAR_ResetAttrUpdatedAll()
	}
}

// SetEquip nasadí předmět (ID z ITEMDATA) do slotu podle ITEMCLASS+4.
func (character *Char) SetEquip(item int) {
	gameData := character.world.Res.Game
	cls := gameData.T("ITEMDATA").U8(item, 2)
	slot := gameData.T("ITEMCLASS").U8(cls, 4)
	if slot >= 0 && slot < NumEquip {
		character.EquipSlot(slot, item)
	}
}

// CHAR_GetEquipItem – instance předmětu ve slotu (u NPC vytvořená z ID).
func (character *Char) CHAR_GetEquipItem(slot int) *Item {
	if slot < 0 || slot >= NumEquip || character.Equip[slot] < 0 {
		return nil
	}
	if item := character.equipItems[slot]; item != nil && item.ID == character.Equip[slot] {
		return item
	}
	item := &Item{ID: character.Equip[slot], Count: 1}
	if character.world.ITEMSYSTEM_IsWeapon(item.ID) || character.world.ITEMSYSTEM_IsArmor(item.ID) {
		item.Grade = GradeNormal
	}
	character.equipItems[slot] = item
	return item
}

// CHAR_SetEquipItem – nasadí instanci předmětu do slotu (nil = sundat).
func (character *Char) CHAR_SetEquipItem(slot int, item *Item) {
	if slot < 0 || slot >= NumEquip {
		return
	}
	id := -1
	if item != nil {
		id = item.ID
	}
	character.EquipSlot(slot, id)
	character.equipItems[slot] = item
}

// CHAR_FindReviveTarget – první mrtvý člen družiny (svitek oživení, Resurrection Prayer).
func (world *World) CHAR_FindReviveTarget() *Char {
	if dead := world.DeadMembers(); len(dead) > 0 {
		return dead[0]
	}
	return nil
}

// CHAR_GetReviveCost – Spirit Healer: 20 × úroveň.
func (world *World) CHAR_GetReviveCost(character *Char) int { return 20 * character.Level }

// ApplyPrompt – UseItem: předmět se musí použít na jiný předmět (rozhraní vyzve k výběru cíle).
const ApplyPrompt = "\x00apply"

// DicePrompt – UseItem: kostky (811/812) otevírají obrazovku hodu (STATUSDICE).
const DicePrompt = "\x00dice"

// CHAR_PickItemAll – hráč sebere vše v okruhu ±16 px (při každém kroku).
func (world *World) CHAR_PickItemAll(player *Char) { world.CHAR_PickItemNear(player, 16) }

// recentPickups – kolik jmen sebraných předmětů ještě čerstvě visí nad hráčem: další se posune o řádek výš,
// aby se nepřekrývaly.
func (world *World) recentPickups() int {
	n := 0
	for _, effect := range world.Effects {
		if effect.Small && effect.Icon > 0 && effect.Age < 8 {
			n++
		}
	}
	return n
}

// CHAR_InitializeSkill – předmět 830: naučené dovednosti (ACTDATA+10 bit0) pryč, bodů = úroveň (+ požehnaný
// žoldnéř), dovednosti zmizí z lišty. Otevřené dovednosti (SkillOpen, Awakening Emblem) zůstávají otevřené.
func (world *World) CHAR_InitializeSkill(target *Char) {
	actData := world.Res.Game.T("ACTDATA")
	for act := range target.Skills {
		if act >= 0 && act < actData.Count && actData.U8(act, 10)&1 != 0 {
			delete(target.Skills, act)
		}
	}
	target.SkillPoints = target.Level
	if target.Kind == KindNPC && target.Data >= 493 && target.Data <= 504 { // MERCENARYSYSTEM_IsBlessed (NPC 493–504)
		target.SkillPoints += world.Res.Game.T("CONST").S16(25, 0) & 0xff
	}
	for k, sc := range target.Shortcuts { // PLAYER_RemoveShortcutType(1)
		if sc >= 0 && sc < ShortcutItem {
			target.Shortcuts[k] = -1
		}
	}
	target.CHAR_ResetAttrUpdatedAll()
}

// CHAR_InitializeStatus – předmět 831: přidělené body pryč (základ i hozený kostkami zůstává), bodů = úroveň − 1.
func (character *Char) CHAR_InitializeStatus() {
	for i := 0; i < 6; i++ {
		character.stat[i] -= character.statMain[i]
		character.statMain[i] = 0
	}
	character.StatPoints = character.Level - 1
	character.CHAR_ResetAttrUpdatedAll()
}

// CHAR_PickItemNear – hráč sebere vše v okruhu ±r px; vrací true, když tam něco leželo.
// Sebraný předmět vyskočí nad hráčem jako jméno barvou předmětu s ikonou vlevo.
func (world *World) CHAR_PickItemNear(player *Char, r int) bool {
	if len(world.MAPITEMSYSTEM_pPool) == 0 || player == nil {
		return false
	}
	found, picked, full := false, false, false
	keep := world.MAPITEMSYSTEM_pPool[:0]
	for _, mapItem := range world.MAPITEMSYSTEM_pPool {
		if MATH_Abs(mapItem.X-player.X) <= r && MATH_Abs(mapItem.Y-player.Y) <= r {
			found = true
			if world.INVEN_SaveItem(mapItem.It) {
				picked = true
				name := world.ITEMSYSTEM_GetSimpleNameEx(mapItem.It)
				if mapItem.It.ID == ItemMoney {
					name = MONEY_Text(mapItem.It.Count)
				}
				world.Effects = append(world.Effects, Effect{X: player.X, Y: player.Y - 30 - 12*world.recentPickups(), Text: name,
					Color: world.DESC_GetItemColor(mapItem.It), TTL: 15, Small: true, Icon: world.ITEM_GetIconImage(mapItem.It) + 1})
				continue
			}
			full = true
		}
		keep = append(keep, mapItem)
	}
	world.MAPITEMSYSTEM_pPool = keep
	if picked {
		world.SOUNDSYSTEM_Play(7)
	}
	if full && world.msgTime == 0 {
		world.Say(world.textData(1))
	}
	return found
}

// ---------- výbava ----------

// CHAR_CanEquipItem – výbava, úroveň, třída (ITEMCLASS+5).
func (world *World) CHAR_CanEquipItem(character *Char, item *Item) (bool, string) {
	if item == nil || !world.ITEMSYSTEM_IsEquipment(item.ID) {
		return false, "This item cannot be equipped."
	}
	if world.itemT().U8(item.ID, 6)&0x20 != 0 && !(character != nil && character.Kind == KindNPC && !character.merc && character == world.PLAYER_pActivePlayer) {
		return false, "This item cannot be equipped."
	}
	if world.ITEM_IsRealBroken(item) {
		return false, "This item must be appraised first."
	}
	if character.Level < world.ITEM_GetEquipLevel(item) {
		return false, fmt.Sprintf("Requires level %d.", world.ITEM_GetEquipLevel(item))
	}
	if world.classT().U8(world.ItemClass(item.ID), 5)>>uint(min(character.Class, 31))&1 == 0 {
		return false, "Your class cannot use this item."
	}
	return true, ""
}

// CHAR_FindEquipSlot – druhá jednoruční zbraň jde do levé ruky (třídy 0 a 2).
func (world *World) CHAR_FindEquipSlot(character *Char, item *Item) int {
	f := world.ClassFlags(item.ID)
	if (character.Class == 0 || character.Class == 2) && f&0x20 != 0 && f&2 != 0 {
		if cur := character.Equip[EquipWeapon]; cur >= 0 && world.ClassFlags(cur)&0x20 != 0 && world.ITEMSYSTEM_IsWeapon(cur) {
			if off := character.Equip[EquipOffhand]; off < 0 || world.ITEMSYSTEM_IsWeapon(off) {
				return EquipOffhand
			}
		}
	}
	return world.classT().U8(world.ItemClass(item.ID), 4)
}

// CHAR_EquipItemFromInven – CHAR_EquipItemFromInvenToSlot: nasadí předmět z políčka. Obouruční zbraň
// (ITEMCLASS+2 bit4) sundá zbraň i štít/druhou zbraň, štít k obouruční zbrani sundá tu zbraň; první sundaný
// předmět jde na uvolněné políčko, druhý do volného místa v taškách.
func (world *World) CHAR_EquipItemFromInven(character *Char, b, s int) (bool, string) {
	item := world.Inventory.Slots[b][s]
	if ok, why := world.CHAR_CanEquipItem(character, item); !ok {
		return false, why
	}
	slot := world.CHAR_FindEquipSlot(character, item)
	if slot < 0 || slot >= NumEquip {
		return false, "This item cannot be equipped."
	}
	var remove []int
	switch {
	case world.ITEMCLASS_IsTwoHanded(item.ID):
		for _, k := range []int{EquipWeapon, EquipOffhand} {
			if character.Equip[k] >= 0 {
				remove = append(remove, k)
			}
		}
	case slot == EquipOffhand && character.Equip[EquipWeapon] >= 0 && world.ITEMCLASS_IsTwoHanded(character.Equip[EquipWeapon]):
		remove = []int{EquipWeapon}
	case character.Equip[slot] >= 0:
		remove = []int{slot}
	}
	for _, k := range remove { // pevnou výbavu z příběhu (ITEMDATA+6 bit5) nelze ani přepsat jiným předmětem
		if world.itemT().U8(character.Equip[k], 6)&0x20 != 0 {
			return false, "This item cannot be removed."
		}
	}
	if len(remove) == 2 && world.freeSlots() == 0 {
		return false, world.textData(7)
	}
	world.Inventory.Slots[b][s] = nil
	for i, k := range remove {
		old := character.CHAR_GetEquipItem(k)
		character.CHAR_SetEquipItem(k, nil)
		if i == 0 {
			world.Inventory.Slots[b][s] = old
		} else {
			world.INVEN_SaveItem(old)
		}
	}
	character.CHAR_SetEquipItem(slot, item)
	if world.ITEMSYSTEM_IsWeapon(item.ID) {
		world.playSE("UI_Item_Weapon")
	} else {
		world.playSE("UI_Item_Armor")
	}
	return true, ""
}

// ITEMCLASS_IsTwoHanded – obouruční zbraň (ITEMCLASS+2 bit4): s ní nejde štít ani druhá zbraň.
func (world *World) ITEMCLASS_IsTwoHanded(id int) bool {
	return id >= 0 && world.ClassFlags(id)&0x10 != 0
}

// CHAR_FixTwoHanded – starší uložení mohla mít obouruční zbraň se štítem (postava se pak nevykreslí):
// štít nebo druhá zbraň se vrátí do inventáře.
func (world *World) CHAR_FixTwoHanded(character *Char) {
	if world.ITEMCLASS_IsTwoHanded(character.Equip[EquipWeapon]) && character.Equip[EquipOffhand] >= 0 {
		if world.INVEN_SaveItem(character.CHAR_GetEquipItem(EquipOffhand)) {
			character.CHAR_SetEquipItem(EquipOffhand, nil)
		}
	}
}

// CHAR_UnequipItemToInven – sundá předmět ze slotu do inventáře.
func (world *World) CHAR_UnequipItemToInven(character *Char, slot int) (bool, string) {
	item := character.CHAR_GetEquipItem(slot)
	if item == nil {
		return false, ""
	}
	if world.itemT().U8(item.ID, 6)&0x20 != 0 { // pevná výbava postavy z příběhu (???) se nesundává
		return false, "This item cannot be removed."
	}
	if !world.INVEN_SaveItem(item) {
		return false, world.textData(7)
	}
	character.CHAR_SetEquipItem(slot, nil)
	return true, ""
}

// ---------- použití ----------

// UseItem – CHAR_UseItem pro předmět v políčku; vrací hlášku (prázdná = v pořádku).
func (world *World) UseItem(b, s int) string {
	return world.CHAR_UseItem(world.PLAYER_pActivePlayer, b, s)
}

// CHAR_UseItem – použití předmětu na postavu z nabídky (PARTY_GetMenuCharacter).
func (world *World) CHAR_UseItem(target *Char, b, s int) string {
	player := world.PLAYER_pActivePlayer
	item := world.Inventory.Slots[b][s]
	if target == nil {
		target = player
	}
	if item == nil || player == nil {
		return ""
	}
	if world.ITEMSYSTEM_IsEquipment(item.ID) {
		if ok, why := world.CHAR_EquipItemFromInven(player, b, s); !ok {
			return why
		}
		return ""
	}
	if !player.Alive() {
		return ""
	}
	d := world.itemT()
	if world.ITEMSYSTEM_IsApplyStuff(item.ID) {
		return ApplyPrompt
	}
	if item.ID == 811 || item.ID == 812 {
		return DicePrompt
	}
	if world.ITEMSYSTEM_IsSealed(item.ID) {
		return world.ITEMSYSTEM_ReleaseSealed(b, s)
	}
	if world.ITEMSYSTEM_IsPackItem(item.ID) {
		return world.ITEMSYSTEM_OpenPack(b, s)
	}
	if ITEMSYSTEM_IsMercenarySeal(item.ID) {
		return world.MERCENARYSYSTEM_UseItem(b, s)
	}
	if world.IsSkillSeal(item.ID) {
		return world.SKILLSEAL_Use(target, b, s)
	}
	if r := world.ITEMSYSTEM_GetRecipeID(item.ID); r >= 0 { // naučit se recept
		if !world.MIXSYSTEM_AddRecipe(r) {
			return "You already know this recipe."
		}
		world.INVEN_RemoveItem(b, s, 1)
		return "You learned how to make " + res.CleanText(world.Res.Text.Get(world.mixT().U16(r, 0))) + "."
	}
	switch item.ID {
	case 366: // CHAR_ProcessSkillBook
		return world.CHAR_ProcessSkillBook(target, b, s)
	case 830: // CHAR_InitializeSkill
		world.CHAR_InitializeSkill(target)
		world.INVEN_RemoveItem(b, s, 1)
		return "Skills have been reset."
	case 831: // CHAR_InitializeStatus
		target.CHAR_InitializeStatus()
		world.INVEN_RemoveItem(b, s, 1)
		return "Status points have been reset."
	case 347, 647: // svitek oživení (10 % / 100 %) – CHAR_ProcessReviveScroll
		if world.Tick < world.CHECKTIME_nReviveTick {
			return "You cannot use a scroll yet."
		}
		dead := world.CHAR_FindReviveTarget()
		if dead == nil {
			return res.CleanText(world.Res.Text.Get(world.Res.Game.T("SYMBOL").U16(113, 0)))
		}
		pct := 10
		if item.ID == 647 {
			pct = 100
		}
		world.CHARSYSTEM_Revive(dead, pct)
		world.CHECKTIME_nReviveTick = world.Tick + reviveCooldown
		world.INVEN_RemoveItem(b, s, 1)
		return ""
	case 949: // CHAR_ProcessLuckPotion: odhalí štěstí (LUK se jinak nikde neukazuje)
		world.INVEN_RemoveItem(b, s, 1)
		world.PopupMsg = &POPUPMSG{Text: strings.Replace(res.CleanText(world.TextData(99)), "%d", fmt.Sprint(player.CHAR_GetStat(5)), 1), Quest: -1}
		return ""
	case 878: // CHAR_ProcessFreeWill: celé družině zruší špatné stavy, pak 180 ticků čeká
		if world.Tick <= world.CHECKTIME_nFreeWillTick {
			return "It is not ready yet."
		}
		for _, member := range world.PartyMembers() {
			if member.Alive() {
				world.CHAR_RemoveDebuff(member)
				world.CHAR_AddActEffect(player, member, 59)
			}
		}
		world.CHECKTIME_nFreeWillTick = world.Tick + 180
		world.INVEN_RemoveItem(b, s, 1)
		return ""
	case 879: // CHAR_ProcessSiegeBomb: nepřátelé kolem dostanou 10000, pak 450 ticků čeká
		if world.Tick <= world.CHECKTIME_nSiegeItemTick {
			return "It is not ready yet."
		}
		targets := world.CHAR_MakeTargetList(player, player, player.X, player.Y, 3, 10)
		if len(targets) == 0 {
			return "There is no target."
		}
		for _, target := range targets {
			world.CHAR_AddDamage(player, target, 10000, 0, false)
		}
		world.CHECKTIME_nSiegeItemTick = world.Tick + 450
		world.INVEN_RemoveItem(b, s, 1)
		return ""
	case 1075: // CHAR_UseSkillPointAdd
		player.SkillPoints++
		world.INVEN_RemoveItem(b, s, 1)
		return "You gained a skill point."
	case 943, 944, 945, 946, 947: // CHAR_ProcessSuperPotion: trvalý bonus ke statistice
		st := item.ID - 943
		constants := world.Res.Game.T("CONST")
		cur := player.statBonus[st]
		if cur >= constants.S16(18, 0) {
			return "This status cannot be raised any further."
		}
		chance := 100
		if cur > constants.S16(19, 0) {
			chance = world.express(14, cur)
		}
		world.INVEN_RemoveItem(b, s, 1)
		if chance <= MATH_GetRandom(1, 99) {
			return "The elixir had no effect."
		}
		player.statBonus[st]++
		player.CHAR_ResetAttrUpdatedAll()
		return fmt.Sprintf("%s has increased by 1.", res.CleanText(world.Res.Text.Get(world.Res.Game.T("STATUSINFO").U16(st, 2))))
	}
	switch {
	case d.U8(item.ID, 5)&0x80 != 0: // léčivý lektvar (ITEMRECOVER)
		if world.Tick < world.CHECKTIME_nPotionTick {
			return "You cannot use a potion yet."
		}
		itemRecover := world.Res.Game.T("ITEMRECOVER")
		for i := 0; i < itemRecover.Count; i++ {
			if itemRecover.U16(i, 0) != item.ID {
				continue
			}
			v := MATH_GetRandom(itemRecover.U16(i, 3), itemRecover.U16(i, 5))
			if v == 0 {
				v = 0xffff
			}
			hp, mp := 0, 0
			if itemRecover.U8(i, 2)&1 != 0 {
				hp = v
			}
			if itemRecover.U8(i, 2)&2 != 0 {
				mp = v
			}
			if !world.PARTY_AddHPMP(hp, mp) { // lektvar léčí celou družinu
				return "HP and MP are already full."
			}
			world.CHECKTIME_nPotionTick = world.Tick + potionCooldown
			world.SOUNDSYSTEM_Play(5)
			world.INVEN_RemoveItem(b, s, 1)
			return ""
		}
	case d.U8(item.ID, 6)&1 != 0: // posilující lektvar (ITEMBUFF)
		if world.Tick < world.CHECKTIME_nBuffItemTick {
			return "You cannot use this yet."
		}
		itemBuff := world.Res.Game.T("ITEMBUFF")
		for i := 0; i < itemBuff.Count; i++ {
			if itemBuff.U16(i, 0) == item.ID {
				for _, member := range world.PartyMembers() { // posílení pro celou živou družinu
					if member != nil && member.Alive() {
						world.CHAR_CreateBuff(player, member, itemBuff.U8(i, 2), 1)
					}
				}
				world.CHECKTIME_nBuffItemTick = world.Tick + buffCooldown
				world.SOUNDSYSTEM_Play(5)
				world.INVEN_RemoveItem(b, s, 1)
				return ""
			}
		}
	}
	return "This item cannot be used here."
}

// CHAR_ProcessShortcut – použití ze zkratky (první nalezený kus).
func (world *World) CHAR_ProcessShortcut(id int) string {
	b, s := world.INVEN_FindItemSlot(id)
	if b < 0 {
		return "You don't have this item."
	}
	return world.UseItem(b, s)
}

// ItemCooldown – zbývající ticky, než jde předmět znovu použít: léčivé lektvary sdílejí CHECKTIME_nPotionTick,
// svitky oživení mají vlastní odpočet, ostatní žádný.
func (world *World) ItemCooldown(id int) int {
	switch {
	case world.ITEMSYSTEM_IsPotion(id):
		return max(world.CHECKTIME_nPotionTick-world.Tick, 0)
	case id == 347 || id == 647:
		return max(world.CHECKTIME_nReviveTick-world.Tick, 0)
	}
	return 0
}

// CHAR_ProcessSkillBook – zvýší zvládnutou dovednost nad maximum (až o SKILLTRAIN+6 úrovní).
func (world *World) CHAR_ProcessSkillBook(character *Char, b, s int) string {
	item := world.Inventory.Slots[b][s]
	tr := item.ITEM_GetSkillSealID()
	skillTrain := world.Res.Game.T("SKILLTRAIN")
	if tr < 0 || tr >= skillTrain.Count || skillTrain.U8(tr, 6) == 0 {
		return world.textData(8)
	}
	if skillTrain.U8(tr, 0) != character.Class || character.Kind == KindMonster {
		return world.textData(49)
	}
	act := skillTrain.U8(tr, 1)
	l := character.Skills[act]
	if l == 0 || l < skillTrain.U8(tr, 5) {
		return world.textData(60)
	}
	if l >= skillTrain.U8(tr, 5)+skillTrain.U8(tr, 6) {
		return world.textData(61)
	}
	character.Skills[act] = l + 1
	character.CHAR_ResetAttrUpdatedAll()
	world.INVEN_RemoveItem(b, s, 1)
	world.playSE("UI_Skill")
	cls := res.CleanText(world.Res.Text.Get(world.Res.Game.T("CHARCLASS").U16(character.Class, 0)))
	return fmt.Sprintf("%s (%s) has learned %s %d (lvl).", world.CHAR_GetName(character), cls, world.ActName(act), l+1)
}

// ---------- truhly a prameny ----------

// CHAR_OpenTreasureBox – klíč (předmět 348) otevře truhlu, z ní vypadne kořist (DROPINFO řádek 4).
func (world *World) CHAR_OpenTreasureBox(character *Char) {
	b, s := world.INVEN_FindItemSlot(348)
	if b < 0 {
		world.Say(world.Res.Text.Get(world.Res.Game.T("SYMBOL").U16(110, 0)))
		return
	}
	world.INVEN_RemoveItem(b, s, 1)
	world.dropChest(character)
	character.situation, character.sitTicks = sitVanish, 0
	world.SOUNDSYSTEM_Play(21)
}

// CHAR_DrinkSpring – prameny (NPC 74 Pure, 163 Cool, 164 Mysterious, 165 Demonic,
// 166 Chaos). Hod 0–9999 proti vahám řádků DROPEVT (+0 druh 2, +1 NPC, +3 účinek, +4 hodnota, +6 váha):
// 0 život i mana o hodnota %, 1 jen život, 2 jen mana (efekt 59), 3 předmět (ITEMSYSTEM_CreatePerfectItem),
// 4 buff, jinak „*Gulp Gulp*“ (SYMBOL 90). Po napití pramen vyschne (NPC 287).
func (world *World) CHAR_DrinkSpring(character *Char) {
	actor := world.PLAYER_pActivePlayer
	if character == nil || actor == nil {
		return
	}
	dropEvt := world.Res.Game.T("DROPEVT")
	roll, sum := MATH_GetRandom(0, 9999), 0
	row := -1
	for i := 0; i < dropEvt.Count; i++ {
		if dropEvt.U8(i, 0) != 2 || dropEvt.U16(i, 1) != character.Data {
			continue
		}
		sum += dropEvt.U16(i, 6)
		if roll < sum {
			row = i
			break
		}
	}
	if row < 0 {
		return
	}
	v := dropEvt.U16(row, 4)
	snd := 24
	switch dropEvt.U8(row, 3) {
	case 0:
		world.PARTY_AddHPAsRate(v)
		world.PARTY_AddMPAsRate(v)
		world.CHAR_AddActEffect(actor, actor, 59)
	case 1:
		world.PARTY_AddHPAsRate(v)
		world.CHAR_AddActEffect(actor, actor, 59)
	case 2:
		world.PARTY_AddMPAsRate(v)
		world.CHAR_AddActEffect(actor, actor, 59)
	case 3:
		if item := world.ITEMSYSTEM_CreatePerfectItem(v, character.Level); item != nil {
			if !world.INVEN_SaveItem(item) {
				world.MAPITEMSYSTEM_Add(item, actor.X, actor.Y)
			} else {
				world.Say(fmt.Sprintf(res.CleanText(world.TextData(22)), world.ITEMSYSTEM_GetSimpleNameEx(item)))
			}
		}
	case 4:
		world.CHAR_CreateBuff(actor, actor, v, 1)
	case 7:
	default:
		world.INSTANTMSGSYSTEM_Add(actor, world.symbol(90), color.RGBA{255, 255, 255, 255})
		snd = 25
	}
	world.SOUNDSYSTEM_Play(snd)
	character.Data = 287 // vyschlý pramen
	character.CHAR_MakeDisplayInfo()
}

// PARTY_AddHPAsRate – každému členu družiny přidá rate % maximálního života.
func (world *World) PARTY_AddHPAsRate(rate int) {
	for _, member := range world.PartyMembers() {
		if member.Alive() {
			member.CHAR_AddLife(member.CHAR_GetAttr(AttrMaxHP) * rate / 100)
		}
	}
}

// PARTY_AddMPAsRate – každému členu družiny přidá rate % maximální many.
func (world *World) PARTY_AddMPAsRate(rate int) {
	for _, member := range world.PartyMembers() {
		if member.Alive() {
			member.MP = min(member.MP+member.CHAR_GetAttr(AttrMaxMP)*rate/100, member.CHAR_GetAttr(AttrMaxMP))
		}
	}
}

// NumPotionSlots – počet rychlých lektvarů (R, T).
const NumPotionSlots = 2

// UsePotionSlot vypije lektvar z rychlého místa i; vrací zprávu pro hráče.
func (world *World) UsePotionSlot(i int) string {
	if i < 0 || i >= NumPotionSlots || world.PotionSlots[i] <= 0 {
		return "The quick slot is empty – set a consumable in Equipment."
	}
	return world.CHAR_ProcessShortcut(world.PotionSlots[i])
}

// SetPotionSlot dá lektvar na rychlé místo i (opakovaně = odebere).
func (world *World) SetPotionSlot(i, id int) {
	for k := range world.PotionSlots {
		if world.PotionSlots[k] == id {
			world.PotionSlots[k] = 0
			if k == i {
				return
			}
		}
	}
	world.PotionSlots[i] = id
}

// HolyLevels – kolik úrovní svěcení je k dispozici (PMENU 19/20: Holy Water 832, + Holy Powder 968).
func (world *World) HolyLevels() int {
	switch {
	case world.INVEN_GetItemCount(832) > 0 && world.INVEN_GetItemCount(968) > 0:
		return 2
	case world.INVEN_GetItemCount(832) > 0:
		return 1
	}
	return 0
}

// INVENMENU_ProcessApplyStuff – holy: 1 = se svěcenou vodou, 2 = s vodou a práškem (INVEN_nEnchantInfo, INVENTASK).
func (world *World) INVENMENU_ProcessApplyStuff(b, s int, item *Item, holy int) string {
	if b < 0 || b >= len(world.Inventory.Slots) || s < 0 || s >= len(world.Inventory.Slots[b]) {
		return ""
	}
	stack := world.Inventory.Slots[b][s]
	if stack == nil || item == nil || stack == item {
		return ""
	}
	weapon, armor := world.ITEMSYSTEM_IsWeapon(item.ID), world.ITEMSYSTEM_IsArmor(item.ID)
	switch stack.ID {
	case 23, 24, 971, 972: // ITEMSYSTEM_EnchantItem
		if (stack.ID == 23 || stack.ID == 971) && !weapon || (stack.ID == 24 || stack.ID == 972) && !armor {
			return "This item cannot be fortified with it."
		}
		constants := world.Res.Game.T("CONST")
		if item.Ench >= constants.S16(7, 0) {
			return "This item cannot be fortified any further."
		}
		holy = min(holy, world.HolyLevels())
		ok := true
		if item.Ench >= constants.S16(5, 0) {
			chance := world.express(2, item.Ench)
			if stack.ID >= 971 || holy >= 1 {
				chance += constants.S16(22, 0)
			}
			if holy >= 2 {
				chance += 10
			}
			ok = MATH_GetRandom(1, 98) < chance || world.CheatSureUpgrade
		}
		world.INVEN_RemoveItem(b, s, 1)
		if holy >= 1 {
			world.INVEN_RemoveItemData(832, 1)
		}
		if holy >= 2 {
			world.INVEN_RemoveItemData(968, 1)
		}
		if !ok {
			item.Ench = 0
			world.PARTY_ResetAttrUpdatedAll()
			world.playSE("UI_Not")
			return "The fortification failed. The item lost its fortification."
		}
		item.Ench++
		world.PARTY_ResetAttrUpdatedAll()
		world.playSE("UI_Enchant")
		return fmt.Sprintf("Fortification succeeded: +%d.", item.Ench)
	case 833: // ITEMSYSTEM_UpgradeGrade (Artisan Anvil)
		if !weapon && !armor {
			return "This item cannot be upgraded."
		}
		itemGrade := world.Res.Game.T("ITEMGRADE")
		if item.Grade >= itemGrade.Count-1 || item.Grade > 4 {
			return "This item cannot be upgraded any further."
		}
		world.INVEN_RemoveItem(b, s, 1)
		if itemGrade.U8(item.Grade+1, 7) <= MATH_GetRandom(1, 99) && !world.CheatSureUpgrade {
			world.playSE("UI_Not")
			return "The upgrade failed."
		}
		item.Grade++
		world.PARTY_ResetAttrUpdatedAll()
		world.playSE("UI_Enchant")
		return "The item's grade has increased."
	case 834: // ITEMSYSTEM_ChangeOption (Mana Exchange Rune)
		if !world.ITEMSYSTEM_IsEquipment(item.ID) || world.itemT().U8(item.ID, 6)&0x20 != 0 || world.itemT().U8(item.ID, 5)&2 != 0 {
			return "The options of this item cannot be replaced."
		}
		var keep *ItemOpt
		for _, option := range item.Opts {
			if option.Kind != 0 {
				k := option
				keep = &k
				break
			}
		}
		item.Opts = nil
		world.ITEMSYSTEM_MakeOption(item)
		if len(item.Opts) == 0 {
			world.ITEMSYSTEM_MakeOptionEx(item, UTIL_PlayDice(1, 3))
		}
		if keep != nil {
			item.ITEM_AddOptionEx(keep.ID, keep.Value)
		}
		world.INVEN_RemoveItem(b, s, 1)
		world.PARTY_ResetAttrUpdatedAll()
		world.playSE("UI_Enchant")
		return "The item's options have been replaced."
	case 720: // ITEMSYSTEM_Repair (Item Appraisal Scroll)
		if !world.ITEMSYSTEM_Repair(item) {
			return "This item does not need to be appraised."
		}
		world.INVEN_RemoveItem(b, s, 1)
		world.playSE("UI_Enchant")
		return "The item has been appraised: " + world.ITEMSYSTEM_GetSimpleNameEx(item) + "."
	case 835: // ITEMSYSTEM_RestoreChaos (Purification Gem)
		if item.Chaos == 0 || !weapon && !armor {
			return "This is not a Chaos item."
		}
		item.Chaos, item.CRate, item.CLvl = 0, 0, 0
		world.INVEN_RemoveItem(b, s, 1)
		world.PARTY_ResetAttrUpdatedAll()
		world.playSE("UI_Enchant")
		return "The Chaos Mana has been removed."
	}
	if world.ITEMSYSTEM_IsEther(stack.ID) { // ITEMSYSTEM_PutEther
		if !world.ITEMSYSTEM_IsEquipment(item.ID) || stack.Ether <= 0 {
			return "Ether can only be used on equipment."
		}
		lo, hi := 10, 30
		switch stack.ID {
		case 26:
			lo, hi = 31, 50
		case 27:
			lo, hi = 51, 70
		case 28:
			lo, hi = 71, 90
		case 29:
			lo, hi = 51, world.Res.Game.T("CONST").S16(17, 0)+10
		}
		opt := stack.Ether - 1
		v := max(CAL_Calculate(world.formula(world.Res.Game.T("ITEMOPTINFO").U16(opt, 4)), UTIL_PlayDice(lo, hi))>>1, 1)
		item.ITEM_AddOptionEx(opt, v)
		world.INVEN_RemoveItem(b, s, 1)
		world.PARTY_ResetAttrUpdatedAll()
		world.playSE("UI_Enchant")
		return "The item gained " + world.OptionText(ItemOpt{ID: opt, Value: v}) + "."
	}
	return ""
}
