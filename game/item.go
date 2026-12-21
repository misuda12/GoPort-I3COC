package game

import (
	"fmt"
	"image/color"
	"math/rand"
	"regexp"
	"strings"

	"inotia3/res"
)

// ItemOpt – vlastnost předmětu (ITEM_AddOptionEx: index ITEMOPTINFO + hodnota).
type ItemOpt struct {
	ID    int `json:"id"`
	Value int `json:"v"`
	Kind  int `json:"k,omitempty"` // bity 6–7: 0 = běžná, 1 = z éteru (zachová se při výměně vlastností)
}

// Item – instance předmětu (struktura ITEM).
type Item struct {
	ID    int       `json:"id"`
	Count int       `json:"n,omitempty"`   // počet v balíku; u peněz (ID 0) částka
	Grade int       `json:"g,omitempty"`   // ITEMGRADE (bity 2–5 field_8)
	Ench  int       `json:"e,omitempty"`   // úroveň zesílení (bity 20–24 field_c)
	Value int       `json:"val,omitempty"` // ITEMSTATIC (např. velikost tašky)
	Opts  []ItemOpt `json:"opt,omitempty"`
	Ether int       `json:"x,omitempty"`  // éter: druh vlastnosti + 1 (bity 16–23 field_c)
	Chaos int       `json:"c,omitempty"`  // bity 0–1 field_8: 1 = epický chaos, 2 = chaos
	CRate int       `json:"cr,omitempty"` // chaos: násobek hodnot v % (bity 8–15 field_c)
	CLvl  int       `json:"cl,omitempty"` // chaos: změna požadované úrovně (bity 0–7, se znaménkem)
	// Broken – neidentifikovaná výbava (výdrž < 100, bity 25–31 field_c): ITEMSYSTEM_ApplyBroken dá 20 %
	// výbavy z příšer; jméno a ikona jen podle třídy, nelze nasadit, odhalí ji Item Appraisal Scroll (720).
	Broken bool `json:"b,omitempty"`
	MClass int  `json:"mc,omitempty"` // Warrior Emblem: třída žoldnéře + 1 (bity 0–7 field_c)
}

// ITEM_GetEquipLevel – u chaos předmětů se k úrovni přičte úroveň chaosu (0–100).
func (world *World) ITEM_GetEquipLevel(item *Item) int {
	l := world.itemT().U8(item.ID, 4)
	if item.Chaos != 0 {
		l = min(max(l+item.CLvl, 0), 100)
	}
	if m := world.Res.Game.T("CONST").S16(17, 0); m > 0 && l > m {
		l = m
	}
	return l
}

// ITEM_IsRealBroken – výbava s výdrží < 100.
func (world *World) ITEM_IsRealBroken(item *Item) bool {
	return item != nil && item.Broken && world.ITEMSYSTEM_IsEquipment(item.ID)
}

// ITEM_GetIconImage – neidentifikovaný předmět má ikonu třídy (ITEMCLASS+6).
func (world *World) ITEM_GetIconImage(item *Item) int {
	if world.ITEM_IsRealBroken(item) {
		return world.classT().U16(world.ItemClass(item.ID), 6)
	}
	return world.ItemIcon(item.ID)
}

// ITEMSYSTEM_Copy – kopie předmětu.
func (item *Item) ITEMSYSTEM_Copy() *Item {
	other := *item
	other.Opts = append([]ItemOpt(nil), item.Opts...)
	return &other
}

// ITEM_AddOption – ITEM_AddOptionEx(typ 0): stejná vlastnost se přepíše.
func (item *Item) ITEM_AddOption(id, v int) {
	if id < 0 {
		return
	}
	for i := range item.Opts {
		if item.Opts[i].ID == id {
			item.Opts[i].Value = v
			return
		}
	}
	item.Opts = append(item.Opts, ItemOpt{ID: id, Value: v})
}

// ITEM_AddOptionEx – přidá vlastnost z éteru (předmět má nejvýš jednu).
func (item *Item) ITEM_AddOptionEx(id, v int) {
	for i := range item.Opts {
		if item.Opts[i].Kind == 1 {
			item.Opts[i] = ItemOpt{ID: id, Value: v, Kind: 1}
			return
		}
	}
	item.Opts = append(item.Opts, ItemOpt{ID: id, Value: v, Kind: 1})
}

// ITEM_GetAbilityLevel – úroveň schopnosti předmětu.
func (world *World) ITEM_GetAbilityLevel(item *Item) int {
	return world.ITEMSYSTEM_GetAbilityLevel(item.ID)
}

// ITEM_GetSellPrice – ITEM_GetPrice × 4/17 (cena pro výkup).
func (world *World) ITEM_GetSellPrice(item *Item) int {
	return world.ITEM_GetPrice(item) * 4 / 17
}

// ITEM_GetPrice – zbraně podle poškození, zbroje podle obrany, ostatní ITEMDATA+9.
func (world *World) ITEM_GetPrice(item *Item) int {
	if item == nil || !world.validItem(item.ID) {
		return 0
	}
	ab := world.ITEM_GetAbilityLevel(item)
	switch {
	case world.ITEMSYSTEM_IsWeapon(item.ID):
		return (len(item.Opts) + 10) * 10 * world.ITEM_GetDamage(item) * ab / 10
	case world.ITEMSYSTEM_IsArmor(item.ID):
		return (len(item.Opts) + 10) * world.ITEM_GetDefense(item) * ab / 10
	case world.ITEMSYSTEM_IsEquipment(item.ID):
		return (len(item.Opts) + 10) * ab * ab / 10
	}
	return world.itemT().U32(item.ID, 9)
}

// ITEM_GetDamage – poškození zbraně (bez kouzlení a chaosu).
func (world *World) ITEM_GetDamage(item *Item) int {
	idx := world.itemT().S8(item.ID, 15)
	if idx < 0 || !world.ITEMSYSTEM_IsWeapon(item.ID) {
		return 0
	}
	v := CAL_Calculate(world.formula(world.Res.Game.T("ITEMWEAPON").U16(idx, 5)), world.ITEM_GetAbilityLevel(item))
	if world.ITEM_IsRealBroken(item) {
		return v
	}
	return max(world.ITEMSYSTEM_GetEnchantValue(world.ITEMSYSTEM_GetGradeValue(v, item.Grade), item.Ench)*world.ITEM_GetChaosValueRate(item)/100, 1)
}

// ITEM_GetDefense – obrana výbavy.
func (world *World) ITEM_GetDefense(item *Item) int {
	idx := world.itemT().S8(item.ID, 15)
	if idx < 0 || !world.ITEMSYSTEM_IsArmor(item.ID) {
		return 0
	}
	v := CAL_Calculate(world.formula(world.Res.Game.T("ITEMDEFENSE").U16(idx, 2)), world.ITEM_GetAbilityLevel(item))
	if world.ITEM_IsRealBroken(item) {
		return v
	}
	return world.ITEMSYSTEM_GetEnchantValue(world.ITEMSYSTEM_GetGradeValue(v, item.Grade), item.Ench) * world.ITEM_GetChaosValueRate(item) / 100
}

// ITEM_GetMagicDefense – magická obrana výbavy.
func (world *World) ITEM_GetMagicDefense(item *Item) int {
	idx := world.itemT().S8(item.ID, 15)
	if idx < 0 || !world.ITEMSYSTEM_IsArmor(item.ID) {
		return 0
	}
	v := CAL_Calculate(world.formula(world.Res.Game.T("ITEMDEFENSE").U16(idx, 4)), world.ITEM_GetAbilityLevel(item))
	return world.ITEMSYSTEM_GetEnchantValue(world.ITEMSYSTEM_GetGradeValue(v, item.Grade), item.Ench) * world.ITEM_GetChaosValueRate(item) / 100
}

// ITEM_GetChaosValueRate – síla chaosu v předmětu.
func (world *World) ITEM_GetChaosValueRate(item *Item) int {
	if item.Chaos != 0 {
		return item.CRate
	}
	return 100
}

// ITEM_GetSkillSealID – řádek SKILLTRAIN z vlastnosti 29 (kniha dovedností, probouzecí znak) nebo -1.
func (item *Item) ITEM_GetSkillSealID() int {
	for _, option := range item.Opts {
		if option.ID == 29 && option.Kind == 0 {
			return option.Value
		}
	}
	return -1
}

// ITEM_ApplyMercenaryClass – třídní znaky 980–985 mají pevnou třídu, ostatní náhodnou.
func (world *World) ITEM_ApplyMercenaryClass(item *Item) {
	if item.ID >= 980 && item.ID <= 985 {
		item.MClass = item.ID - 980 + 1
	} else {
		item.MClass = rand.Intn(6) + 1
	}
}

// ITEM_GetBuyPrice – ITEM_GetPrice.
func (world *World) ITEM_GetBuyPrice(item *Item) int { return max(world.ITEM_GetPrice(item), 1) }

// DESC_GetItemColor – barva jména předmětu (DESC_GetItemTextCtrlColorID → TEXTCTRL2 barvy): běžný bílá,
// s vlastnostmi modrá (S), unikát žlutá (Y), ITEMDATA+5 bit2 fialová (V), chaos oranžová (O), epický chaos
// růžová (P), neoceněná výbava šedá (G). Předměty, které nejsou výbava, jsou bílé.
func (world *World) DESC_GetItemColor(item *Item) color.RGBA {
	white := color.RGBA{255, 255, 255, 255}
	if item == nil || !world.ITEMSYSTEM_IsEquipment(item.ID) {
		return white
	}
	d := world.itemT()
	switch {
	case world.ITEM_IsRealBroken(item):
		return color.RGBA{128, 128, 128, 255} // G
	case item.Chaos&1 != 0:
		return color.RGBA{255, 0, 192, 255} // P
	case item.Chaos&2 != 0:
		return color.RGBA{255, 108, 0, 255} // O
	case d.U8(item.ID, 5)&4 != 0:
		return color.RGBA{156, 0, 255, 255} // V
	case d.U8(item.ID, 5)&8 != 0:
		return color.RGBA{252, 255, 0, 255} // Y
	case len(item.Opts) > 0:
		return color.RGBA{0, 180, 255, 255} // S
	}
	return white
}

// ---------- údaje z tabulek ----------

func (world *World) itemT() *res.Table  { return world.Res.Game.T("ITEMDATA") }
func (world *World) classT() *res.Table { return world.Res.Game.T("ITEMCLASS") }

func (world *World) validItem(id int) bool { return id >= 0 && id < world.itemT().Count }

// ItemClass – ITEMDATA+2.
func (world *World) ItemClass(id int) int { return world.itemT().U8(id, 2) }

// ClassFlags – ITEMCLASS+2 třídy předmětu.
func (world *World) ClassFlags(id int) int { return world.classT().U8(world.ItemClass(id), 2) }

// ITEMDATA_IsAccessory – je předmět doplněk (náhrdelník, prsten)?
func (world *World) ITEMDATA_IsAccessory(id int) bool {
	return world.classT().U8(world.ItemClass(id), 3) == 2
}

// ItemIcon – ITEMDATA+7: sprite v i_item.dat.
func (world *World) ItemIcon(id int) int { return world.itemT().U16(id, 7) }

// ClassName – jméno třídy předmětu (ITEMCLASS+0).
func (world *World) ClassName(id int) string {
	return res.CleanText(world.Res.Text.Get(world.classT().U16(world.ItemClass(id), 0)))
}

// ITEM_ClassNames – jména tříd, které předmět smějí nosit (ITEMCLASS+5 maska tříd 0–5).
func (world *World) ITEM_ClassNames(id int) []string {
	mask := world.classT().U8(world.ItemClass(id), 5)
	var out []string
	for c := 0; c < 6; c++ {
		if mask>>c&1 != 0 {
			out = append(out, res.CleanText(world.Res.Text.Get(world.Res.Game.T("CHARCLASS").U16(c, 0))))
		}
	}
	return out
}

// ITEMDATABASE_IsNoSell – předmět nejde prodat: třída 38 nebo ITEMDATA+5 bit5 (tlačítko Sell je pak vypnuté).
// ITEMDATA+6 bit6 je jiný příznak – předmět se nenabízí v obchodech (DEALSYSTEM_MakeSale).
func (world *World) ITEMDATABASE_IsNoSell(id int) bool {
	return world.ItemClass(id) == 38 || world.itemT().U8(id, 5)&0x20 != 0
}

// ITEMSYSTEM_GetAbilityLevel – úroveň schopnosti předmětu podle ID.
func (world *World) ITEMSYSTEM_GetAbilityLevel(item int) int {
	itemData := world.Res.Game.T("ITEMDATA")
	v := itemData.U8(item, 4)
	f := itemData.U8(item, 5)
	switch {
	case f&4 != 0:
		return v + 10
	case f&8 != 0:
		return v + 5
	}
	return v
}

func (world *World) ITEMSYSTEM_IsEquipment(id int) bool { return world.ClassFlags(id)&1 != 0 }
func (world *World) ITEMSYSTEM_IsWeapon(id int) bool    { return world.ClassFlags(id)&2 != 0 }
func (world *World) ITEMSYSTEM_IsArmor(id int) bool     { return world.ClassFlags(id)&4 != 0 }
func (world *World) ITEMSYSTEM_IsQuestItem(id int) bool { return world.ClassFlags(id)&8 != 0 }

// ITEMSYSTEM_IsUnique – ITEMDATA+5 bit3.
func (world *World) ITEMSYSTEM_IsUnique(id int) bool { return world.itemT().U8(id, 5)&8 != 0 }

// ITEMSYSTEM_IsStackable – ITEMDATA+5 bit0.
func (world *World) ITEMSYSTEM_IsStackable(id int) bool { return world.itemT().U8(id, 5)&1 != 0 }

// ITEMSYSTEM_GetEquipLevel – ITEM_GetEquipLevel (omezené CONST[17]).
func (world *World) ITEMSYSTEM_GetEquipLevel(id int) int {
	l := world.itemT().U8(id, 4)
	if m := world.Res.Game.T("CONST").S16(17, 0); m > 0 && l > m {
		l = m
	}
	return l
}

// ITEMSYSTEM_GetSimpleNameEx – u zbraní a zbrojí s předponou kvality.
func (world *World) ITEMSYSTEM_GetSimpleNameEx(item *Item) string {
	if item == nil || !world.validItem(item.ID) {
		return ""
	}
	n := res.CleanText(world.Res.Text.Get(world.itemT().U16(item.ID, 0)))
	if world.ITEM_IsRealBroken(item) { // ITEM_GetName: „třída (Unidentified)“
		return world.ClassName(item.ID) + " " + res.CleanText(world.Res.Text.Get(world.Res.Game.T("SYMBOL").U16(63, 0)))
	}
	if item.ID == ItemMoney {
		return MONEY_Text(item.Count)
	}
	if (world.ITEMSYSTEM_IsWeapon(item.ID) || world.ITEMSYSTEM_IsArmor(item.ID)) && item.Grade != GradeNormal {
		if g := res.CleanText(world.Res.Text.Get(world.Res.Game.T("ITEMGRADE").U16(item.Grade, 0))); g != "" {
			if lang := world.Res.Text.Lang(); lang != "" && lang != "en" && n != "" { // „Nejvyšší páska“, ne „Nejvyšší Páska“
				r := []rune(n)
				n = strings.ToLower(string(r[0])) + string(r[1:])
			}
			n = g + " " + n
		}
	}
	if item.Ench > 0 {
		n = fmt.Sprintf("+%d %s", item.Ench, n)
	}
	switch {
	case item.Chaos&1 != 0:
		n = "Epic Chaos " + n
	case item.Chaos&2 != 0:
		n = "Chaos " + n
	}
	return n
}

// ITEMSYSTEM_FindDescID – popis z ITEMDESC (u2 předmět, u2 text).
func (world *World) ITEMSYSTEM_FindDescID(id int) string {
	itemDesc := world.Res.Game.T("ITEMDESC")
	for i := 0; i < itemDesc.Count; i++ {
		if itemDesc.U16(i, 0) == id {
			return res.CleanText(world.Res.Text.Get(itemDesc.U16(i, 2)))
		}
	}
	return ""
}

// OptionText – popis vlastnosti jako v DESC_MakeItem: "Strength: +3", u vlastností
// v ‰ (ITEMOPTINFO+6 bit0) "Increase Defense: 0.5%", View LUK bez nositele "??".
func (world *World) OptionText(option ItemOpt) string {
	itemOptInfo := world.Res.Game.T("ITEMOPTINFO")
	if option.ID < 0 || option.ID >= itemOptInfo.Count {
		return ""
	}
	name := res.CleanText(world.Res.Text.Get(itemOptInfo.U16(option.ID, 0)))
	switch {
	case option.ID == 28:
		return name + ": ??"
	case itemOptInfo.U8(option.ID, 6)&1 != 0:
		return fmt.Sprintf("%s: %d.%d%%", name, option.Value/10, option.Value%10)
	}
	return fmt.Sprintf("%s: +%d", name, option.Value)
}

// ---------- vytváření předmětů ----------

// ITEMSYSTEM_CreateItem – vytvoří předmět.
func (world *World) ITEMSYSTEM_CreateItem(id int) *Item {
	if !world.validItem(id) {
		return nil
	}
	if id == 22 { // Supreme Elixir: náhodný z pěti druhů
		id = 943 + rand.Intn(5)
	}
	item := &Item{ID: id, Count: 1}
	itemStatic := world.Res.Game.T("ITEMSTATIC")
	for i := 0; i < itemStatic.Count; i++ {
		if itemStatic.U16(i, 0) == id {
			item.Value = itemStatic.U16(i, 2)
			break
		}
	}
	if f := world.ClassFlags(id); f&1 != 0 && f&6 != 0 {
		item.Grade = GradeNormal
	}
	if world.ITEMSYSTEM_IsEther(id) {
		world.ITEMSYSTEM_MakeEther(item)
	}
	if id == 34 { // Worn-Out Dagger: výdrž 50
		item.Broken = true
	}
	if ITEMSYSTEM_IsMercenarySeal(id) {
		world.ITEM_ApplyMercenaryClass(item)
	}
	if world.itemT().U8(id, 5)&2 != 0 { // pevné vlastnosti
		itemStaticOpt := world.Res.Game.T("ITEMSTATICOPT")
		for i := 0; i < itemStaticOpt.Count; i++ {
			if itemStaticOpt.U16(i, 0) == id {
				item.ITEM_AddOption(itemStaticOpt.S8(i, 2), MATH_GetRandom(itemStaticOpt.U16(i, 3), itemStaticOpt.U16(i, 5)))
			}
		}
	}
	return item
}

// ITEMSYSTEM_CreatePerfectItem – obecný recept (33) se změní na recept do úrovně.
// Éter dostane náhodnou vlastnost, pečeť žoldnéře třídu.
func (world *World) ITEMSYSTEM_CreatePerfectItem(id, level int) *Item {
	if id == 33 {
		r := world.ITEMSYSTEM_CreateRecipeItemID(level)
		if r < 0 {
			return nil // všechny recepty té úrovně už hráč zná
		}
		id = r
	}
	item := world.ITEMSYSTEM_CreateItem(id)
	if item == nil {
		return nil
	}
	if world.ITEMSYSTEM_IsEther(id) {
		world.ITEMSYSTEM_MakeEther(item)
	} else if ITEMSYSTEM_IsMercenarySeal(id) {
		world.ITEM_ApplyMercenaryClass(item)
	}
	return item
}

// ITEMSYSTEM_MakeMoney – peníze jako předmět na zemi.
func (world *World) ITEMSYSTEM_MakeMoney(v int) *Item {
	if v <= 0 {
		return nil
	}
	return &Item{ID: ItemMoney, Count: v}
}

// ITEMSYSTEM_MakeOption – počet vlastností podle ITEMOPTIONDECISION (počet, šance, min. úroveň).
func (world *World) ITEMSYSTEM_MakeOption(item *Item) {
	ab := world.ITEM_GetAbilityLevel(item)
	itemOptionDecision := world.Res.Game.T("ITEMOPTIONDECISION")
	roll, cum, n := MATH_GetRandom(0, 99), 0, 0
	for i := 0; i < itemOptionDecision.Count; i++ {
		if ab < itemOptionDecision.U8(i, 2) {
			break
		}
		cum += itemOptionDecision.U8(i, 1)
		if cum > roll {
			n = itemOptionDecision.U8(i, 0)
			break
		}
	}
	if n <= 0 {
		if !world.ITEMDATA_IsAccessory(item.ID) {
			return
		}
		n = 1
	}
	world.ITEMSYSTEM_MakeOptionEx(item, n)
}

// ITEMSYSTEM_MakeOptionEx – náhodné vlastnosti z ITEMOPTINFO podle masky tříd (+7).
func (world *World) ITEMSYSTEM_MakeOptionEx(item *Item, n int) {
	ab := world.ITEM_GetAbilityLevel(item)
	cls := world.ItemClass(item.ID)
	itemOptInfo := world.Res.Game.T("ITEMOPTINFO")
	var cands []int
	for i := 0; i < itemOptInfo.Count && len(cands) < 32; i++ {
		if cls < 32 && itemOptInfo.U32(i, 7)&(1<<uint(cls)) != 0 && CAL_Calculate(world.formula(itemOptInfo.U16(i, 4)), ab) > 0 {
			cands = append(cands, i)
		}
	}
	if len(cands) == 0 {
		return
	}
	n = min(n, len(cands))
	stack := ab > 40 && MATH_GetRandom(1, 100) > 60
	var ids, lv []int
	for k := 0; k < n; k++ {
		pick := cands[rand.Intn(len(cands))]
		found := -1
		for j, id := range ids {
			if id == pick {
				found = j
			}
		}
		switch {
		case found < 0:
			ids, lv = append(ids, pick), append(lv, 1)
		case stack:
			lv[found]++
		default:
			k--
		}
	}
	for j, id := range ids {
		item.ITEM_AddOption(id, world.ITEMSYSTEM_GetOptionValue(id, ab, lv[j]))
	}
}

// ITEMSYSTEM_GetOptionValue – hodnota vlastnosti předmětu.
func (world *World) ITEMSYSTEM_GetOptionValue(opt, ab, lvl int) int {
	itemOptInfo := world.Res.Game.T("ITEMOPTINFO")
	v := CAL_Calculate(world.formula(itemOptInfo.U16(opt, 4)), ab)
	if lvl != 1 {
		v = (100 - 11*lvl) * v / 100
	}
	return MATH_GetRandom(1, max(v, 1))
}

// ITEMSYSTEM_ApplyGrade – kvalita zbraně/zbroje podle sloupce šancí ITEMGRADE+3+col.
func (world *World) ITEMSYSTEM_ApplyGrade(item *Item, col int) {
	if item == nil || !(world.ITEMSYSTEM_IsWeapon(item.ID) || world.ITEMSYSTEM_IsArmor(item.ID)) || col < 0 || col > 3 {
		return
	}
	itemGrade := world.Res.Game.T("ITEMGRADE")
	roll, cum := MATH_GetRandom(0, 99), 0
	for i := 0; i < itemGrade.Count; i++ {
		cum += itemGrade.U8(i, 3+col)
		if cum > roll {
			item.Grade = i
			return
		}
	}
}

// ITEMSYSTEM_GetGradeValue – bonus z kvality předmětu.
func (world *World) ITEMSYSTEM_GetGradeValue(v, grade int) int {
	d := world.Res.Game.T("ITEMGRADE").S8(grade, 2) * v / 100
	if g := grade - 2; (d > g && d < 0) || (g > d && d >= 0) {
		d = g
	}
	return v + d
}

// ITEMSYSTEM_GetEquipMinLevel – nejnižší úroveň pro nasazení.
func ITEMSYSTEM_GetEquipMinLevel(level int) (lo, hi int) {
	v := (MATH_GetRandom(level-10, level) + MATH_GetRandom(level-10, level)) / 2 // UTIL_PlayDice(…, 2)
	lo = v - 10
	if lo <= 0 {
		lo = 1
	}
	hi = max(v+level/10, lo)
	return
}

// ITEMSYSTEM_MakeEquip – 20 % zbraň, 55 % zbroj, 25 % doplněk.
func (world *World) ITEMSYSTEM_MakeEquip(level int) *Item {
	lo, hi := ITEMSYSTEM_GetEquipMinLevel(level)
	typ := 0
	switch r := MATH_GetRandom(0, 99); {
	case r > 74:
		typ = 2
	case r > 19:
		typ = 1
	}
	return world.ITEMSYSTEM_MakeEquipDetail(typ, lo, hi)
}

// ITEMSYSTEM_MakeEquipDetail – vytvoří výbavu s kvalitou a vlastnostmi.
func (world *World) ITEMSYSTEM_MakeEquipDetail(typ, lo, hi int) *Item {
	table := world.itemT()
	var cands []int
	for i := 0; i < table.Count && len(cands) < 64; i++ {
		l := table.U8(i, 4)
		if l < lo || l > hi || table.U8(i, 6)&0x10 != 0 || table.U8(i, 5)&2 != 0 {
			continue
		}
		f := world.ClassFlags(i)
		ok := false
		switch typ {
		case 0:
			ok = f&2 != 0
		case 1:
			ok = f&4 != 0
		case 2:
			ok = f&1 != 0 && world.ITEMDATA_IsAccessory(i)
		}
		if ok {
			cands = append(cands, i)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	item := world.ITEMSYSTEM_CreateItem(cands[rand.Intn(len(cands))])
	world.ITEMSYSTEM_MakeOption(item)
	return item
}

// ITEMSYSTEM_MakeUnique – unikátní předmět do úrovně level.
func (world *World) ITEMSYSTEM_MakeUnique(level int) *Item {
	table := world.itemT()
	var cands []int
	for i := 0; i < table.Count; i++ {
		if table.U8(i, 5)&8 != 0 && table.U8(i, 6)&0x10 == 0 && table.U8(i, 4) <= level {
			cands = append(cands, i)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	return world.ITEMSYSTEM_CreateItem(cands[rand.Intn(len(cands))])
}

// ITEMSYSTEM_MakeMisc – vážený výběr z DROPMISC (u2 předmět, u2 váha, u1 min. úroveň,
// u1 příznaky: bit0 začátek skupiny, bit1 konec). Ve skupině stačí, aby úrovni vyhověl
// jeden předmět, další se pak počítají bez kontroly.
func (world *World) ITEMSYSTEM_MakeMisc(row, level int) *Item {
	dropInfo := world.Res.Game.T("DROPINFO")
	if row < 0 || row >= dropInfo.Count {
		return nil
	}
	dropMisc := world.Res.Game.T("DROPMISC")
	first, n := dropInfo.U16(row, 10), dropInfo.U8(row, 12)
	roll, cum := MATH_GetRandom(0, 10000), 0
	inGroup, active := false, false
	for k := 0; k < n; k++ {
		e := first + k
		if e >= dropMisc.Count {
			break
		}
		fl := dropMisc.U8(e, 5)
		check := func() {
			inGroup = true
			if level >= dropMisc.U8(e, 4) {
				cum += dropMisc.U16(e, 2)
				active = true
			} else {
				active = false
			}
		}
		switch {
		case !inGroup && fl&1 == 0:
			cum += dropMisc.U16(e, 2)
		case !inGroup:
			check()
		case active: // skupina už má vybraný stupeň – nižší stupně nic nepřidají (originál)
		default:
			check()
		}
		if cum > roll {
			if level < dropMisc.U8(e, 4) {
				return nil
			}
			return world.ITEMSYSTEM_CreatePerfectItem(dropMisc.U16(e, 0), level)
		}
		if inGroup && fl&2 != 0 {
			inGroup, active = false, false
		}
	}
	return nil
}

// ITEMSYSTEM_MakeFixedItem – MONSTERDROP (u2 příšera, u2 předmět, u1 % kumulativně).
func (world *World) ITEMSYSTEM_MakeFixedItem(mon int) *Item {
	monsterDrop := world.Res.Game.T("MONSTERDROP")
	roll, cum := MATH_GetRandom(0, 99), 0
	for i := 0; i < monsterDrop.Count; i++ {
		if monsterDrop.U16(i, 0) != mon {
			continue
		}
		cum += monsterDrop.U8(i, 4)
		if cum > roll {
			return world.ITEMSYSTEM_CreateItem(monsterDrop.U16(i, 2))
		}
	}
	return nil
}

// ITEMSYSTEM_IsShortcutUse – dá se předmět dát na lištu (lektvary)?
func (world *World) ITEMSYSTEM_IsShortcutUse(id int) bool {
	d := world.itemT()
	return world.validItem(id) && (d.U8(id, 5)&0x80 != 0 || d.U8(id, 6)&1 != 0)
}

// IsQuickSlotItem – smí předmět na rychlé místo: spotřební (lektvary) a svitky oživení (347 10 %, 647 100 %).
func (world *World) IsQuickSlotItem(id int) bool {
	return world.ITEMSYSTEM_IsShortcutUse(id) || id == 347 || id == 647
}

// ITEMSYSTEM_IsPotion – léčivý lektvar (ITEMDATA+5 bit7), sdílí odpočet CHECKTIME_nPotionTick.
func (world *World) ITEMSYSTEM_IsPotion(id int) bool {
	return world.validItem(id) && world.itemT().U8(id, 5)&0x80 != 0
}

// ---------- vylepšování předmětů (INVENMENU_ApplyStuff) ----------

// ITEMSYSTEM_GetEnchantValue – každá úroveň ×(CONST[8] + 100)/100, nejméně +úroveň.
func (world *World) ITEMSYSTEM_GetEnchantValue(v, ench int) int {
	if ench <= 0 {
		return v
	}
	k := world.Res.Game.T("CONST").S16(8, 0)
	x := v
	for i := 0; i < ench; i++ {
		x = x * (k + 100) / 100
	}
	return v + max(x-v, ench)
}

// ITEMSYSTEM_IsApplyStuff – předmět se používá na jiný předmět (zesílení, kovadlina, runa).
func (world *World) ITEMSYSTEM_IsApplyStuff(id int) bool {
	switch id {
	case 23, 24, 971, 972, 833, 834, 720, 835:
		return true
	}
	return world.ITEMSYSTEM_IsEther(id)
}

// ITEMSYSTEM_IsEther – je předmět éter (25–29)?
func (world *World) ITEMSYSTEM_IsEther(id int) bool { return id >= 25 && id <= 29 }

// ITEMSYSTEM_MakeEther – náhodný druh vlastnosti (ITEMOPTINFO s maskou tříd a typem 0/1).
func (world *World) ITEMSYSTEM_MakeEther(item *Item) {
	itemOptInfo := world.Res.Game.T("ITEMOPTINFO")
	var c []int
	for i := 0; i < itemOptInfo.Count; i++ {
		if itemOptInfo.U32(i, 7) != 0 && (itemOptInfo.S8(i, 2) == 0 || itemOptInfo.S8(i, 2) == 1) {
			c = append(c, i)
		}
	}
	if len(c) > 0 {
		item.Ether = c[rand.Intn(len(c))] + 1
	}
}

// ITEMSYSTEM_MakeChaos – udělá z předmětu Chaos (recepty 594 / 595).
func (world *World) ITEMSYSTEM_MakeChaos(item *Item, epic bool) bool {
	if item == nil || !world.ITEMSYSTEM_IsWeapon(item.ID) && !world.ITEMSYSTEM_IsArmor(item.ID) {
		return false
	}
	constants := world.Res.Game.T("CONST")
	lvl := world.itemT().U8(item.ID, 4)
	rate, cl := world.ITEM_GetChaosValueRate(item), 0
	if item.Chaos != 0 {
		cl = item.CLvl
	}
	c, e, flag := [4]int{9, 10, 11, 12}, [4]int{3, 4, 5, 6}, 2
	if epic {
		c, e, flag = [4]int{13, 14, 15, 16}, [4]int{7, 8, 9, 10}, 1
	}
	item.Chaos |= flag
	r := rate + UTIL_PlayDice(constants.S16(c[0], 0), constants.S16(c[1], 0))
	if lo, hi := constants.S16(c[2], 0), constants.S16(c[3], 0); r < lo {
		r = lo
	} else if r > hi {
		r = hi
	}
	l := cl + UTIL_PlayDice(world.express(e[0], lvl), world.express(e[1], lvl))
	if lo, hi := world.express(e[2], lvl), world.express(e[3], lvl); l < lo {
		l = lo
	} else if l > hi {
		l = hi
	}
	item.CRate, item.CLvl = r, int(int8(l))
	world.PARTY_ResetAttrUpdatedAll()
	return true
}

// ITEMSYSTEM_IsEnchantScroll – je předmět svitek vylepšení?
func (world *World) ITEMSYSTEM_IsEnchantScroll(id int) bool {
	return id == 23 || id == 24 || id == 971 || id == 972
}

// ITEMSYSTEM_IsSealed – je předmět zapečetěný?
func (world *World) ITEMSYSTEM_IsSealed(id int) bool {
	return id == 813 || id >= 836 && id <= 839 || id >= 974 && id <= 979
}

// ITEMSYSTEM_ReleaseSealed – zapečetěný předmět se změní na jiný.
func (world *World) ITEMSYSTEM_ReleaseSealed(b, s int) string {
	stack := world.Inventory.Slots[b][s]
	constants := world.Res.Game.T("CONST")
	var item *Item
	switch id := stack.ID; {
	case id == 813: // Sealed Dice → Dice (nebo Dice of Chaos)
		nid := 812
		if MATH_GetRandom(1, 99) >= constants.S16(20, 0) {
			nid = 811
		}
		item = world.ITEMSYSTEM_CreateItem(nid)
	case id == 836: // Sealed Ether → Supreme (nebo Chaos) Ether s náhodnou vlastností
		nid := 29
		if MATH_GetRandom(1, 99) >= constants.S16(21, 0) {
			nid = 28
		}
		item = world.ITEMSYSTEM_CreateItem(nid)
	case id == 837: // Sealed Warrior Emblem
		nid := 857
		if MATH_GetRandom(1, 99) >= constants.S16(23, 0) {
			nid = 30
		}
		item = world.ITEMSYSTEM_CreateItem(nid)
	case id == 838: // Sealed Awakening Emblem → 719 s náhodnou dovedností
		item = world.ITEMSYSTEM_CreateItem(719)
		if item != nil {
			item.ITEM_AddOption(29, MATH_GetRandom(0, world.Res.Game.T("SKILLTRAIN").Count-1))
		}
	case id == 839: // Sealed Skill Book → kniha libovolné třídy
		item = world.newSkillBook(-1)
	case id >= 974 && id <= 979: // zapečetěná kniha dovedností dané třídy
		item = world.newSkillBook(id - 974)
	}
	if item == nil {
		return world.textData(8)
	}
	world.INVEN_RemoveItem(b, s, 1)
	if !world.INVEN_SaveItem(item) {
		world.INVEN_SaveItem(stack.ITEMSYSTEM_Copy()) // vrátit
		return world.textData(7)
	}
	world.playSE("UI_Item")
	return "You obtained " + world.ITEMSYSTEM_GetSimpleNameEx(item) + "."
}

// newSkillBook – ITEMSYSTEM_CreateItem(366) + ITEMSYSTEM_MakeSkillBook: vlastnost 29 = řádek SKILLTRAIN
// s nenulovým +6 (pro třídu cls, -1 = libovolnou).
func (world *World) newSkillBook(cls int) *Item {
	item := world.ITEMSYSTEM_CreateItem(366)
	if item == nil {
		return nil
	}
	world.ITEMSYSTEM_MakeSkillBook(item, cls)
	return item
}

func (world *World) ITEMSYSTEM_MakeSkillBook(item *Item, cls int) {
	skillTrain := world.Res.Game.T("SKILLTRAIN")
	var c []int
	for i := 0; i < skillTrain.Count; i++ {
		if skillTrain.U8(i, 6) != 0 && (cls < 0 || skillTrain.U8(i, 0) == cls) {
			c = append(c, i)
		}
	}
	if len(c) > 0 {
		item.ITEM_AddOption(29, c[rand.Intn(len(c))])
	}
}

// ITEMSYSTEM_IsPackItem – je předmět balíček (ITEMPACK: u16 balíček, u16 předmět, u8 počet)?
func (world *World) ITEMSYSTEM_IsPackItem(id int) bool {
	itemPack := world.Res.Game.T("ITEMPACK")
	for i := 0; i < itemPack.Count; i++ {
		if itemPack.U16(i, 0) == id {
			return true
		}
	}
	return false
}

// ITEMSYSTEM_OpenPack – obsah balíčku do inventáře.
func (world *World) ITEMSYSTEM_OpenPack(b, s int) string {
	stack := world.Inventory.Slots[b][s]
	itemPack := world.Res.Game.T("ITEMPACK")
	var items []*Item
	for i := 0; i < itemPack.Count; i++ {
		if itemPack.U16(i, 0) != stack.ID {
			continue
		}
		id, n := itemPack.U16(i, 2), itemPack.U8(i, 4)
		if world.ITEMSYSTEM_IsStackable(id) {
			if item := world.ITEMSYSTEM_CreateItem(id); item != nil {
				item.Count = n
				items = append(items, item)
			}
			continue
		}
		for k := 0; k < n; k++ {
			if item := world.ITEMSYSTEM_CreateItem(id); item != nil {
				items = append(items, item)
			}
		}
	}
	free := world.freeSlots()
	if free+1 < len(items) {
		return world.textData(7)
	}
	world.INVEN_RemoveItem(b, s, 1)
	for _, item := range items {
		world.INVEN_SaveItem(item)
	}
	world.playSE("UI_Item")
	return "The package has been opened."
}

// ITEMSYSTEM_IsMercenarySeal – je předmět pečeť žoldnéře?
func ITEMSYSTEM_IsMercenarySeal(id int) bool {
	return id == 30 || id == 31 || id == 857 || id >= 980 && id <= 985
}

// ITEMSYSTEM_IsBlessedMercenarySeal – je předmět posvěcená pečeť žoldnéře?
func ITEMSYSTEM_IsBlessedMercenarySeal(id int) bool { return id == 857 || id >= 980 && id <= 985 }

// ITEMSYSTEM_GetRecipeID – recept, který předmět učí (−1 = není recept).
func (world *World) ITEMSYSTEM_GetRecipeID(item int) int {
	table := world.mixT()
	for i := 0; i < table.Count; i++ {
		if table.U16(i, 2) == item {
			return i
		}
	}
	return -1
}

// ITEMSYSTEM_CreateRecipeItemID – ID receptu pro danou úroveň: jen z receptů, které hráč ještě nezná a nemá
// v inventáři (originál bere ze všech; −1 = žádný takový, recept nepadne).
func (world *World) ITEMSYSTEM_CreateRecipeItemID(level int) int {
	table := world.mixT()
	var c []int
	for i := 0; i < table.Count; i++ {
		id := table.U16(i, 2)
		if world.MIXSYSTEM_IsLearned(i) || world.Inventory != nil && world.INVEN_GetItemCount(id) > 0 {
			continue
		}
		if level >= table.U8(i, 7) && world.validItem(id) && world.itemT().U8(id, 6)&0x10 == 0 {
			c = append(c, id)
		}
	}
	if len(c) == 0 {
		return -1
	}
	return c[MATH_GetRandom(0, len(c)-1)]
}

// ITEMSYSTEM_ProcessLegendSword – pokus vytáhnout meč z kamene (NPC 420, funkce 41).
// Šance EXPRESS[13](a = STR/DEX/INT náhodně, b = úroveň mapy MAPINFO+5, c = LUK) > rand(1,99) → výbava
// úrovně mapy s kvalitou podle sloupce 3 tabulky ITEMGRADE. Meč pak zmizí.
func (world *World) ITEMSYSTEM_ProcessLegendSword(npc *Char) string {
	player := world.PLAYER_pActivePlayer
	if npc == nil || player == nil {
		return ""
	}
	if world.freeSlots() == 0 {
		return world.textData(7)
	}
	npc.situation, npc.sitTicks = sitVanish, 0
	stat := []int{0, 1, 3}[MATH_GetRandom(0, 2)]
	lvl := world.Res.Game.T("MAPINFO").U8(world.MAP_nID, 5)
	chance := world.express(13, player.CHAR_GetStat(stat), lvl, player.CHAR_GetStat(5))
	if chance > MATH_GetRandom(1, 99) {
		lo, hi := ITEMSYSTEM_GetEquipMinLevel(lvl)
		if item := world.ITEMSYSTEM_MakeEquipDetail(0, lo, hi); item != nil {
			world.ITEMSYSTEM_ApplyGrade(item, 3)
			if !world.INVEN_SaveItem(item) {
				world.MAPITEMSYSTEM_Add(item, npc.X, npc.Y)
			}
			world.SOUNDSYSTEM_Play(8)
			if item.Grade == 5 {
				return fmt.Sprintf("%s (%s)", world.textData(36), world.ITEMSYSTEM_GetSimpleNameEx(item))
			}
			return fmt.Sprintf("%s (%s)", world.textData(35), world.ITEMSYSTEM_GetSimpleNameEx(item))
		}
	}
	world.SOUNDSYSTEM_Play(9)
	return world.textData(34)
}

// ITEMSYSTEM_Repair identifikuje neoceněný předmět; ze zrezivělé dýky (34) se stane Tanning Knife (35).
func (world *World) ITEMSYSTEM_Repair(item *Item) bool {
	if !world.ITEM_IsRealBroken(item) {
		return false
	}
	item.Broken = false
	if item.ID == 34 {
		item.ID = 35
		world.QUESTSYSTEM_OnEvent(0, item.ID, 0, 0)
	}
	return true
}

// ---------- porovnání vybavení ----------
//
// Popis předmětu v inventáři: hodnoty vybraného předmětu obarvené proti nasazenému předmětu ve stejném slotu
// (lepší zeleně, horší červeně, bez porovnání – i hodnota, kterou nasazený nemá – modře) a hodnoty, o které by postava přišla, červeně.
// Jen když ho postava může nasadit; jinak je popis jako dřív.

// StatCmp – výsledek porovnání jedné hodnoty.
type StatCmp int

const (
	CmpNone   StatCmp = iota // není s čím porovnat / stejné
	CmpBetter                // vybraný předmět má víc
	CmpWorse                 // vybraný předmět má méně (nebo hodnotu ztratí)
)

// StatLine – řádek hodnoty předmětu: název a hodnota zvlášť (hodnota se zarovná vpravo).
type StatLine struct {
	Name, Value string
	Cmp         StatCmp
	sep         string // oddělovač v celém řádku (" " nebo ": ")
	key         string // druh hodnoty pro porovnání ("" = neporovnává se)
	v           int
	added       bool // nasazený předmět tuhle hodnotu nemá (modře, ale do šipky v batohu se počítá)
}

// Text – řádek celý (jako ItemStats).
func (line StatLine) Text() string {
	if line.Value == "" {
		return line.Name
	}
	if line.sep == "" {
		return line.Name + " " + line.Value
	}
	return line.Name + line.sep + line.Value
}

// itemStatLines – hodnoty předmětu s klíči pro porovnání (stejné pořadí a texty jako ItemStats).
func (world *World) itemStatLines(item *Item) []StatLine {
	var out []StatLine
	if item == nil {
		return nil
	}
	if world.ITEM_IsRealBroken(item) { // po ocenění je to jiný předmět s jinými hodnotami – žádné nezobrazovat
		return []StatLine{{Name: "Appraisable"}}
	}
	if world.ITEMSYSTEM_IsWeapon(item.ID) {
		idx := world.itemT().S8(item.ID, 15)
		dmg := world.ITEM_GetDamage(item)
		mn := max(world.Res.Game.T("ITEMWEAPON").U8(idx, 12)*dmg/100, 1)
		out = append(out, StatLine{Name: "Damage", Value: fmt.Sprintf("%d – %d", mn, dmg), key: "dmg", v: mn + dmg})
	}
	if world.ITEMSYSTEM_IsArmor(item.ID) {
		def := world.ITEM_GetDefense(item)
		out = append(out, StatLine{Name: "Defense", Value: fmt.Sprint(def), key: "def", v: def})
		if md := world.ITEM_GetMagicDefense(item); md > 0 {
			out = append(out, StatLine{Name: "Magic defense", Value: fmt.Sprint(md), key: "mdef", v: md})
		}
	}
	if sk, ok := world.SkillOfItem(item); ok {
		return append(out, StatLine{Name: "Skill:", Value: sk})
	}
	for _, option := range item.Opts {
		if s := world.OptionText(option); s != "" {
			name, value, _ := strings.Cut(s, ": ")
			out = append(out, StatLine{Name: name, Value: value, sep: ": ", key: fmt.Sprint("opt", option.ID), v: option.Value})
		}
	}
	if item.Chaos != 0 {
		rate := world.ITEM_GetChaosValueRate(item)
		out = append(out, StatLine{Name: "Chaos power", Value: fmt.Sprintf("%d%%", rate), key: "chaos", v: rate})
	}
	if world.ITEMSYSTEM_IsEther(item.ID) && item.Ether > 0 {
		itemOptInfo := world.Res.Game.T("ITEMOPTINFO")
		out = append(out, StatLine{Name: "Adds:", Value: res.CleanText(world.Res.Text.Get(itemOptInfo.U16(item.Ether-1, 0)))})
	}
	return out
}

// ItemCompareTarget – předmět, který by vybraný předmět na postavě nahradil (stejný slot), a zda se dá
// nasadit. Nenasaditelný předmět se neporovnává.
func (world *World) ItemCompareTarget(character *Char, item *Item) (equipped *Item, slot int, ok bool) {
	if character == nil || item == nil {
		return nil, -1, false
	}
	if can, _ := world.CHAR_CanEquipItem(character, item); !can {
		return nil, -1, false
	}
	slot = world.CHAR_FindEquipSlot(character, item)
	if slot < 0 || slot >= NumEquip {
		return nil, -1, false
	}
	return character.CHAR_GetEquipItem(slot), slot, true
}

// ItemStatsCompared – hodnoty předmětu obarvené proti nasazenému předmětu postavy (character nil = bez
// porovnání). Hodnoty nasazeného předmětu, které vybraný nemá, jsou na konci jako CmpWorse.
func (world *World) ItemStatsCompared(character *Char, item *Item) []StatLine {
	lines := world.itemStatLines(item)
	equipped, _, ok := world.ItemCompareTarget(character, item)
	if !ok || equipped == nil || equipped == item {
		return lines
	}
	old := map[string]int{}
	for _, line := range world.itemStatLines(equipped) {
		if line.key != "" {
			old[line.key] += line.v
		}
	}
	seen := map[string]bool{}
	for i, line := range lines {
		if line.key == "" {
			continue
		}
		seen[line.key] = true
		if v, has := old[line.key]; has {
			switch {
			case line.v > v:
				lines[i].Cmp = CmpBetter
			case line.v < v:
				lines[i].Cmp = CmpWorse
			}
		} else {
			lines[i].added = true // není s čím porovnat – zůstane modře
		}
	}
	for _, line := range world.itemStatLines(equipped) {
		if line.key != "" && !seen[line.key] {
			seen[line.key] = true
			line.Cmp = CmpWorse // o tuhle hodnotu by postava přišla
			lines = append(lines, line)
		}
	}
	return lines
}

// ItemIsUpgrade – zelená šipka v batohu: postava předmět může nasadit a je lepší než nasazený (zbraň podle
// poškození, zbroj podle obrany, ostatní podle počtu lepších a horších hodnot); prázdný slot = vždy lepší.
func (world *World) ItemIsUpgrade(character *Char, item *Item) bool {
	equipped, slot, ok := world.ItemCompareTarget(character, item)
	if !ok {
		return false
	}
	if slot == EquipOffhand { // k obouruční zbrani nic do druhé ruky; štít místo druhé zbraně není „lepší“
		if world.ITEMCLASS_IsTwoHanded(character.Equip[EquipWeapon]) ||
			(equipped != nil && world.ITEMSYSTEM_IsWeapon(equipped.ID) != world.ITEMSYSTEM_IsWeapon(item.ID)) {
			return false
		}
	}
	if equipped == nil {
		return true
	}
	score := 0
	for _, line := range world.ItemStatsCompared(character, item) {
		weight := 1
		if line.key == "dmg" || line.key == "def" {
			weight = 100 // hlavní hodnota rozhoduje
		}
		switch {
		case line.Cmp == CmpBetter || line.added:
			score += weight
		case line.Cmp == CmpWorse:
			score -= weight
		}
	}
	return score > 0
}

// ItemStats – řádky se základními hodnotami předmětu (pro popis v inventáři); hodnoty viz itemStatLines.
func (world *World) ItemStats(item *Item) []string {
	var out []string
	for _, line := range world.itemStatLines(item) {
		out = append(out, line.Text())
	}
	return out
}

// SkillOfItem – název dovednosti a třídy u knihy dovedností / probouzecího znaku.
func (world *World) SkillOfItem(item *Item) (string, bool) {
	if item == nil || (item.ID != 366 && world.itemT().U8(item.ID, 6)&8 == 0) {
		return "", false
	}
	tr := item.ITEM_GetSkillSealID()
	if tr < 0 {
		return "Unlocks a random skill.", true
	}
	skillTrain := world.Res.Game.T("SKILLTRAIN")
	if tr >= skillTrain.Count {
		return "", false
	}
	cls := res.CleanText(world.Res.Text.Get(world.Res.Game.T("CHARCLASS").U16(skillTrain.U8(tr, 0), 0)))
	return fmt.Sprintf("%s (%s)", world.ActName(skillTrain.U8(tr, 1)), cls), true
}

// SkillDescription – popis dovednosti (DESC_MakeSkill) s hodnotami ze vzorců SKILLDESC.
func (world *World) SkillDescription(act, lvl int) string {
	skillDesc := world.Res.Game.T("SKILLDESC")
	d := -1
	for k := 0; k < skillDesc.Count; k++ {
		if skillDesc.U8(k, 0) == act {
			d = k
			break
		}
	}
	if d < 0 {
		return ""
	}
	// DESC_MakeSkill: SKILLDESC +1 text s %d, +3 příznaky (bit k = hodnotu k dělit 10),
	// +4/+6/+8 vzorce (EText) hodnot pro úroveň a základní úroveň (DESC_GetSkillAbility)
	text := world.Res.Text.Get(skillDesc.U16(d, 1))
	if lvl <= 0 {
		lvl = 1
	}
	cur := world.skillDescValues(act, d, lvl)
	i := 0
	text = descRe.ReplaceAllStringFunc(text, func(string) string {
		v := 0
		if i < len(cur) {
			v = cur[i]
		}
		i++
		return fmt.Sprint(v)
	})
	text = strings.ReplaceAll(text, "%%", "%")
	return res.CleanText(text)
}

// SkillDescriptionNext – popis dovednosti na úrovni lvl, u hodnot, které se další úrovní změní,
// „stará → nová“ (nová zvýrazněná značkou $A…$B pro RichWrap). lvl 0 = popis první úrovně.
func (world *World) SkillDescriptionNext(act, lvl, maxLvl int) string {
	if lvl >= maxLvl {
		return world.SkillDescription(act, lvl)
	}
	d := world.skillDescRow(act)
	if d < 0 {
		return ""
	}
	text := world.Res.Text.Get(world.Res.Game.T("SKILLDESC").U16(d, 1))
	cur, next := world.skillDescValues(act, d, max(lvl, 1)), world.skillDescValues(act, d, lvl+1)
	i := 0
	text = descRe.ReplaceAllStringFunc(text, func(m string) string {
		defer func() { i++ }()
		if i >= len(cur) {
			return "0"
		}
		if lvl == 0 || cur[i] == next[i] {
			return fmt.Sprint(next[i])
		}
		return fmt.Sprintf("%d$A→%d$B", cur[i], next[i])
	})
	text = strings.ReplaceAll(text, "%%", "%")
	return text // značky $X necháme pro RichWrap ($A…$B = zvýraznění)
}

// skillDescRow – řádek SKILLDESC akce (−1 = žádný).
func (world *World) skillDescRow(act int) int {
	skillDesc := world.Res.Game.T("SKILLDESC")
	for k := 0; k < skillDesc.Count; k++ {
		if skillDesc.U8(k, 0) == act {
			return k
		}
	}
	return -1
}

// skillDescValues – DESC_GetSkillAbility: hodnoty vzorců SKILLDESC +4/+6/+8 pro úroveň lvl
// (a = úroveň, b = SKILLTRAIN+4), bit k příznaků +3 = dělit 10.
func (world *World) skillDescValues(act, d, lvl int) [3]int {
	skillDesc := world.Res.Game.T("SKILLDESC")
	b := world.baseLevel(act)
	flags := skillDesc.U8(d, 3)
	var vals [3]int
	for k := range vals {
		vals[k] = CAL_Calculate(world.formula(skillDesc.U16(d, 4+2*k)), lvl, b)
		if flags>>k&1 != 0 {
			vals[k] /= 10
		}
	}
	return vals
}

var descRe = regexp.MustCompile(`%d`)

// EquipOptionTotals – součty vlastností (ITEMOPTINFO typ 0 a 1) ze všech nasazených předmětů
// postavy, seřazené podle čísla vlastnosti (pro přehled v okně Items).
func (world *World) EquipOptionTotals(character *Char) []ItemOpt {
	itemOptInfo := world.Res.Game.T("ITEMOPTINFO")
	sum := make([]int, itemOptInfo.Count)
	used := make([]bool, itemOptInfo.Count)
	for slot := 0; slot < NumEquip; slot++ {
		item := character.CHAR_GetEquipItem(slot)
		if item == nil {
			continue
		}
		for _, option := range item.Opts {
			if option.ID >= 0 && option.ID < itemOptInfo.Count && itemOptInfo.S8(option.ID, 2) <= 1 {
				sum[option.ID] += option.Value
				used[option.ID] = true
			}
		}
	}
	var out []ItemOpt
	for id, ok := range used {
		if ok {
			out = append(out, ItemOpt{ID: id, Value: sum[id]})
		}
	}
	return out
}
