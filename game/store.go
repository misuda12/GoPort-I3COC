package game

import (
	"fmt"

	"inotia3/res"
)

// STORE_BuyItem – n kusů (u skládaných předmětů).
func (world *World) STORE_BuyItem(shop *Shop, i, n int) string {
	if i < 0 || i >= len(shop.Items) {
		return ""
	}
	entry := shop.Items[i]
	switch {
	case !world.ITEMSYSTEM_IsStackable(entry.It.ID):
		n = 1
	case entry.Static: // zásoba (suroviny pouličního prodavače): nejvýš tolik, kolik má
		n = min(max(n, 1), max(entry.It.Count, 1))
	}
	cost := world.STORE_GetBuyPrice(shop, entry.It) * n
	if world.Inventory.Money < cost {
		return world.textData(6) // You don't have enough money.
	}
	item := entry.It.ITEMSYSTEM_Copy()
	if world.ITEMSYSTEM_IsStackable(item.ID) {
		item.Count = n
	}
	if !world.INVEN_SaveItem(item) {
		return world.textData(7) // not enough space
	}
	world.Inventory.Money -= cost
	if entry.Static && world.ITEMSYSTEM_IsStackable(entry.It.ID) && entry.It.Count > n {
		entry.It.Count -= n // zbytek zásoby zůstává
	} else if entry.Static {
		world.removeStatic(shop, entry)
	} else {
		entry.It = world.ITEMSYSTEM_CreateItem(entry.It.ID) // nový kus se znovu vytvoří (CreatePerfectItem)
		if entry.It == nil {
			entry.It = item.ITEMSYSTEM_Copy()
		}
	}
	world.playSE("UI_Item")
	return ""
}

func (world *World) removeStatic(shop *Shop, entry *ShopEntry) {
	for i, shopEntry := range shop.Items {
		if shopEntry == entry {
			shop.Items = append(shop.Items[:i], shop.Items[i+1:]...)
			break
		}
	}
	st := world.shopStatic[shop.NPC.Data]
	for i, shopEntry := range st {
		if shopEntry == entry {
			world.shopStatic[shop.NPC.Data] = append(st[:i], st[i+1:]...)
			break
		}
	}
}

// STORE_SellItem – prodá n kusů z políčka inventáře za ITEM_GetSellPrice.
func (world *World) STORE_SellItem(b, s, n int) string {
	item := world.Inventory.Slots[b][s]
	if item == nil {
		return ""
	}
	if world.ITEMDATABASE_IsNoSell(item.ID) {
		return "This item cannot be sold."
	}
	if !world.ITEMSYSTEM_IsStackable(item.ID) {
		n = 1
	}
	n = min(max(n, 1), max(item.Count, 1))
	world.Inventory.Money += world.ITEM_GetSellPrice(item) * n
	world.INVEN_RemoveItem(b, s, n)
	world.playSE("UI_Item")
	return ""
}

// ITEM_GetRepairPrice vrátí cenu ocenění předmětu v obchodě.
func ITEM_GetRepairPrice() int { return 50 }

// STORE_RepairItem ocení (identifikuje) předmět v obchodě za ITEM_GetRepairPrice a vrátí
// číslo hlášky TEXTDATA.
func (world *World) STORE_RepairItem(item *Item) int {
	price := ITEM_GetRepairPrice()
	if world.Inventory.Money < price {
		return 6
	}
	if !world.ITEMSYSTEM_Repair(item) {
		return 8
	}
	world.Inventory.Money -= price
	world.PARTY_ResetAttrUpdatedAll()
	world.playSE("UI_Enchant")
	return 40
}

// Obchody NPC – DEALSYSTEM_* a STORE_* (jen za herní zlato).
//
// DEALINFO (8 B): +0 u16 NPC, +2 kategorie (1 zbraně, 2 zbroje, 3 ostatní), +3 typ, +4 u16 a, +6 u16 b.
// Typ 0 = předmět a; 1 = všechny předměty kategorie s úrovní a…b (bez ITEMDATA+6 bit6);
// 3 = b náhodných kusů výbavy pro úroveň mapy (MAPINFO+5) + a; 4 = b náhodných „různých“ předmětů (DROPMISC řádek 7);
// 5 = vzácné zboží pro úroveň hlavní postavy + a. Typy 3–5 jsou „statické“: drží se, dokud se nevyprodají
// nebo se nezmění mapa (DEALSYSTEM_AddStatic).

// ShopEntry – zboží (DEALSALE).
type ShopEntry struct {
	It     *Item
	Static bool // jediný kus
}

// Shop – otevřený obchod.
type Shop struct {
	NPC    *Char
	Items  []*ShopEntry
	Markup int // přirážka v % (100 = běžná cena; pouliční prodavač 75–145, lektvary a svitky vždy 100)
}

// NPCStreetVendor – Street Vendor (NPC 421): obchodník v divočině (produceRandomObjects, 9 % na mapě).
// Proti originálu má dvojnásob výbavy a různých předmětů, suroviny k výrobě (dražší vzácněji, Mithril jen
// občas), svitky jako ve městě a vlastní ceny: výbava a suroviny dražší nebo levnější než ve městě,
// lektvary a svitky (ITEMCLASS 25, 27, 29) za běžnou cenu.
const NPCStreetVendor = 421

// basicGoods – lektvary a svitky: u všech obchodníků za stejnou cenu.
func (world *World) basicGoods(id int) bool {
	cls := world.ItemClass(id)
	return cls == 25 || cls == 27 || cls == 29
}

// STORE_GetBuyPrice – cena v obchodě (ITEM_GetBuyPrice s přirážkou obchodu).
func (world *World) STORE_GetBuyPrice(shop *Shop, item *Item) int {
	price := world.ITEM_GetBuyPrice(item)
	if shop == nil || shop.Markup == 0 || shop.Markup == 100 || world.basicGoods(item.ID) {
		return price
	}
	return max(price*shop.Markup/100, 1)
}

// vendorMaterials – suroviny pouličního prodavače: suroviny receptů (ITEMCLASS 30) do úrovně lvl + 10;
// váha 1000 / cena (Ore a fragmenty běžně, Mithril a krystaly vzácně); 5–8 druhů, levné po 1–3 kusech.
func (world *World) vendorMaterials(lvl int) []*ShopEntry {
	mixture := world.mixT()
	seen := map[int]bool{}
	var pool []int
	var weights []int
	total := 0
	for r := 0; r < mixture.Count; r++ {
		for _, o := range []int{10, 13, 16, 19} {
			id := mixture.U16(r, o)
			if id == 0xffff || seen[id] || !world.validItem(id) || world.ItemClass(id) != 30 || world.itemT().U8(id, 4) > lvl+10 {
				continue
			}
			seen[id] = true
			price := world.ITEM_GetPrice(&Item{ID: id})
			if price <= 0 { // úkolové suroviny (Frost Wind Flower) se neprodávají
				continue
			}
			w := max(1000/price, 1)
			pool, weights, total = append(pool, id), append(weights, w), total+w
		}
	}
	var out []*ShopEntry
	for k := MATH_GetRandom(5, 8); k > 0 && total > 0; k-- { // víc druhů, každý po malém množství
		roll := MATH_GetRandom(0, total-1)
		i := 0
		for ; roll >= weights[i]; i++ {
			roll -= weights[i]
		}
		item := world.ITEMSYSTEM_CreateItem(pool[i])
		if item == nil {
			continue
		}
		price := world.ITEM_GetPrice(item)
		switch {
		case price < 200:
			item.Count = MATH_GetRandom(1, 3)
		case price < 1000:
			item.Count = MATH_GetRandom(1, 2)
		default:
			item.Count = 1
		}
		out = append(out, &ShopEntry{It: item, Static: true})
		total -= weights[i] // každá surovina jednou
		pool, weights = append(pool[:i], pool[i+1:]...), append(weights[:i], weights[i+1:]...)
	}
	return out
}

// DEALSYSTEM_MakeSaleList – sestaví zboží obchodu.
func (world *World) DEALSYSTEM_MakeSaleList(npc *Char) *Shop {
	shop := &Shop{NPC: npc}
	if world.shopStatic == nil {
		world.shopStatic = map[int][]*ShopEntry{}
	}
	static, have := world.shopStatic[npc.Data]
	vendor := npc.Data == NPCStreetVendor
	if world.shopMarkup == nil {
		world.shopMarkup = map[int]int{}
	}
	if vendor && !have {
		world.shopMarkup[npc.Data] = 75 + 5*MATH_GetRandom(0, 14) // 75–145 %
	}
	shop.Markup = world.shopMarkup[npc.Data]
	dealInfo := world.Res.Game.T("DEALINFO")
	it := world.itemT()
	for i := 0; i < dealInfo.Count; i++ {
		if dealInfo.U16(i, 0) != npc.Data {
			continue
		}
		cat, typ, a, b := dealInfo.U8(i, 2), dealInfo.U8(i, 3), dealInfo.U16(i, 4), dealInfo.U16(i, 6)
		switch typ {
		case 0:
			if item := world.ITEMSYSTEM_CreateItem(a); item != nil {
				shop.Items = append(shop.Items, &ShopEntry{It: item})
			}
			// Life Potion S/M/L hned za Healing Potion stejné velikosti (přání hráče – v DEALINFO
			// originálu je žádný obchod nemá, dají se jen najít nebo vyrobit)
			if a >= 5 && a <= 7 {
				if item := world.ITEMSYSTEM_CreateItem(a + 8); item != nil {
					shop.Items = append(shop.Items, &ShopEntry{It: item})
				}
			}
		case 1:
			for id := 0; id < it.Count; id++ {
				if it.U8(id, 6)&0x40 != 0 || it.U8(id, 4) < a || it.U8(id, 4) > b {
					continue
				}
				f := world.ClassFlags(id)
				if (cat == 1 && f&2 != 0) || (cat == 2 && f&4 != 0) {
					if item := world.ITEMSYSTEM_CreateItem(id); item != nil {
						shop.Items = append(shop.Items, &ShopEntry{It: item})
					}
				}
			}
		case 3, 4, 5:
			if have {
				continue
			}
			lvl := world.Res.Game.T("MAPINFO").U8(max(world.MAP_nID, 0), 5) + a
			if typ == 5 && world.PLAYER_pActivePlayer != nil {
				lvl = world.PLAYER_pActivePlayer.Level + a
			}
			if vendor && typ != 5 {
				b *= 3 // pouliční prodavač má víc zboží
			}
			for k := 0; k < b; k++ {
				var item *Item
				switch typ {
				case 3:
					if MATH_GetRandom(1, 0x63) <= 0 {
						item = world.ITEMSYSTEM_MakeUnique(lvl)
					} else if item = world.ITEMSYSTEM_MakeEquip(lvl); item != nil {
						world.ITEMSYSTEM_ApplyGrade(item, 0)
						if len(item.Opts) == 0 {
							world.ITEMSYSTEM_MakeOptionEx(item, 1)
						}
					}
				case 4:
					item = world.ITEMSYSTEM_MakeMisc(7, lvl)
				case 5:
					if MATH_GetRandom(1, 99) <= 1 {
						item = world.ITEMSYSTEM_MakeUnique(lvl)
					} else if item = world.ITEMSYSTEM_MakeEquip(lvl); item != nil {
						world.ITEMSYSTEM_ApplyGrade(item, 0)
						if len(item.Opts) == 0 {
							world.ITEMSYSTEM_MakeOptionEx(item, (MATH_GetRandom(1, 3)+MATH_GetRandom(1, 3))/2)
						}
					}
				}
				if item != nil {
					static = append(static, &ShopEntry{It: item, Static: true})
				}
			}
		}
	}
	if vendor {
		for _, id := range []int{347, 720} { // svitky jako u městských obchodníků
			if item := world.ITEMSYSTEM_CreateItem(id); item != nil {
				shop.Items = append(shop.Items, &ShopEntry{It: item})
			}
		}
		if !have {
			static = append(static, world.vendorMaterials(max(world.Res.Game.T("MAPINFO").U8(max(world.MAP_nID, 0), 5), npc.Level))...)
			// suroviny rozházené mezi výbavu (ne všechny na konci); ostatní zboží zůstává na svém místě
			var slots []int
			for i, entry := range static {
				if world.ClassFlags(entry.It.ID)&1 != 0 || world.ItemClass(entry.It.ID) == 30 {
					slots = append(slots, i)
				}
			}
			for i := len(slots) - 1; i > 0; i-- {
				j := MATH_GetRandom(0, i)
				static[slots[i]], static[slots[j]] = static[slots[j]], static[slots[i]]
			}
		}
	}
	world.shopStatic[npc.Data] = static
	shop.Items = append(shop.Items, static...)
	keep := shop.Items[:0]
	for _, entry := range shop.Items {
		if !world.ITEMSYSTEM_IsBagItem(entry.It.ID) {
			keep = append(keep, entry)
		}
	}
	shop.Items = keep
	return shop
}

// Výroba – MIXSYSTEM_* (Fusion Machine, NPC funkce 32).
//
// MIXTURE (29 B): +0 jméno, +2 u16 předmět receptu, +4 u16 výsledek, +6 počet, +7 úroveň receptu,
// +10, +13, +16, +19 suroviny (u16 předmět, u8 počet; 0xffff = nic), +22 s16 zvláštní surovina (593 „Equipment
// Item“ = hráč vybere zbraň/zbroj, na kterou se výsledek použije – MIXSYSTEM_MakeSepcialItem: 594 Chaos,
// 595 Epic Chaos → ITEMSYSTEM_MakeChaos; vybraný předmět se nespotřebuje), +25 u32 cena. Recepty se učí použitím předmětu receptu (bitová mapa
// MIXSYSTEM_pRecipeBook); obecný předmět „Recipe“ (33) se při vzniku změní na náhodný recept do úrovně
// (ITEMSYSTEM_CreateRecipeItemID).

// MixStuff – surovina receptu.
type MixStuff struct {
	ID, Need int
}

func (world *World) mixT() *res.Table { return world.Res.Game.T("MIXTURE") }

// MIXSYSTEM_IsLearned – recept je v knize receptů.
func (world *World) MIXSYSTEM_IsLearned(r int) bool {
	return r >= 0 && r/8 < len(world.MIXSYSTEM_pRecipeBook) && world.MIXSYSTEM_pRecipeBook[r/8]>>(uint(r)&7)&1 != 0
}

// MIXSYSTEM_AddRecipe – přidá recept do knihy receptů.
func (world *World) MIXSYSTEM_AddRecipe(r int) bool {
	if r < 0 || r >= world.mixT().Count || world.MIXSYSTEM_IsLearned(r) {
		return false
	}
	for len(world.MIXSYSTEM_pRecipeBook) <= r/8 {
		world.MIXSYSTEM_pRecipeBook = append(world.MIXSYSTEM_pRecipeBook, 0)
	}
	world.MIXSYSTEM_pRecipeBook[r/8] |= 1 << (uint(r) & 7)
	return true
}

// KnownRecipes – naučené recepty.
func (world *World) KnownRecipes() []int {
	var out []int
	for r := 0; r < world.mixT().Count; r++ {
		if world.MIXSYSTEM_IsLearned(r) {
			out = append(out, r)
		}
	}
	return out
}

// RecipeResult – výsledek receptu (předmět, počet).
func (world *World) RecipeResult(r int) (int, int) {
	return world.mixT().U16(r, 4), max(world.mixT().U8(r, 6), 1)
}

// RecipeCost – cena výroby.
func (world *World) RecipeCost(r int) int { return world.mixT().U32(r, 25) }

// MIXSYSTEM_GetStuffItem – suroviny receptu (MIXSYSTEM_GetStuffItem/Count).
func (world *World) MIXSYSTEM_GetStuffItem(r int) []MixStuff {
	table := world.mixT()
	var out []MixStuff
	for _, off := range []int{10, 13, 16, 19} {
		id := table.S16(r, off)
		if id < 0 {
			continue
		}
		out = append(out, MixStuff{id, max(table.U8(r, off+2), 1)})
	}
	return out
}

// RecipeSpecial – zvláštní surovina (593 = libovolná zbraň/zbroj) nebo -1.
func (world *World) RecipeSpecial(r int) int { return world.mixT().S16(r, 22) }

// SpecialCandidates – předměty v taškách použitelné jako zvláštní surovina.
func (world *World) SpecialCandidates() []*Item {
	var out []*Item
	for b := range world.Inventory.Slots {
		for _, item := range world.Inventory.Slots[b] {
			if item != nil && (world.ITEMSYSTEM_IsWeapon(item.ID) || world.ITEMSYSTEM_IsArmor(item.ID)) {
				out = append(out, item)
			}
		}
	}
	return out
}

// MIXSYSTEM_CanMake – jsou suroviny a peníze.
func (world *World) MIXSYSTEM_CanMake(r int) bool {
	for _, stuff := range world.MIXSYSTEM_GetStuffItem(r) {
		if world.INVEN_GetItemCount(stuff.ID) < stuff.Need {
			return false
		}
	}
	return world.Inventory.Money >= world.RecipeCost(r)
}

// MIXSYSTEM_MakeItem – vyrobí předmět podle receptu a spotřebuje suroviny; target = zvláštní surovina.
func (world *World) MIXSYSTEM_MakeItem(r int, target *Item) string {
	if !world.MIXSYSTEM_CanMake(r) {
		return "You don't have the required materials."
	}
	id, n := world.RecipeResult(r)
	if world.RecipeSpecial(r) >= 0 {
		if target == nil || !world.ITEMSYSTEM_MakeChaos(target, id == 595) {
			return "Choose a weapon or armor."
		}
		for _, stuff := range world.MIXSYSTEM_GetStuffItem(r) {
			world.INVEN_RemoveItemData(stuff.ID, stuff.Need)
		}
		world.Inventory.Money -= world.RecipeCost(r)
		world.playSE("UI_Craft")
		return fmt.Sprintf("%s is now %s (power %d%%, required level %d).", world.ITEMSYSTEM_GetSimpleNameEx(&Item{ID: target.ID}), world.ITEMSYSTEM_GetSimpleNameEx(target), target.CRate, world.ITEM_GetEquipLevel(target))
	}
	item := world.ITEMSYSTEM_CreateItem(id)
	if item == nil {
		return ""
	}
	if world.ITEMSYSTEM_IsStackable(id) {
		item.Count = n
	}
	if !world.INVEN_SaveItem(item) {
		return world.textData(7)
	}
	for _, stuff := range world.MIXSYSTEM_GetStuffItem(r) {
		world.INVEN_RemoveItemData(stuff.ID, stuff.Need)
	}
	world.Inventory.Money -= world.RecipeCost(r)
	world.playSE("UI_Craft")
	return fmt.Sprintf("%s has been made.", world.ITEMSYSTEM_GetSimpleNameEx(item))
}
