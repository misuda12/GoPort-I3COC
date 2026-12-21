package game

import (
	"image/color"
)

// Atributy postavy (CHAR+0x20+4*id).
const (
	AttrHitRating    = 0  // přesnost (útočník)
	AttrEvadeRating  = 1  // obranné hodnocení (cíl)
	AttrDamage       = 2  // max. poškození zbraně
	AttrDamageBonus  = 3  // bonus k poškození (STR/2)
	AttrBlockPierce  = 4  // ITEMWEAPON+3, výchozí 950
	AttrDodge        = 6  // úhyb (DEX)
	AttrDefense      = 7  // obrana (zbroj)
	AttrDefensePct   = 8  // ‰ bonus k obraně
	AttrCritRating   = 10 // ITEMWEAPON+4
	AttrCritBonus    = 11 // DEX*2
	AttrDamagePct    = 12 // ‰ bonus k poškození
	AttrMinDamage    = 19 // min. poškození
	AttrMaxHP        = 21
	AttrMaxMP        = 22
	AttrHPRegen      = 23
	AttrMPRegen      = 24
	AttrSureHit      = 25 // jistý zásah (LUK*2)
	AttrAbsEvade     = 26 // absolutní úhyb (LUK*2)
	AttrLuckyEvade   = 28
	AttrSight        = 29 // dohled (dlaždice)
	AttrAttackSpeed  = 31 // ticků mezi útoky
	AttrDamageReduce = 32 // ‰ snížení poškození
	AttrParry        = 34 // vykrytí zbraní (STR)
	AttrShieldBlock  = 35
	AttrMoveSpeed    = 37
	numAttrs         = 100
)

// Ostatní atributy (CHAR_GetAttr) – včetně těch, které se počítají, ale nikde nečtou.
// Hodnoty v ‰ tam, kde je uvedeno; „šance“ se hází proti MATH_GetRandom(1, 999).
const (
	AttrAttrib5         = 5  // (dočasně měněn dovednostmi, např. Arrow Shower)
	AttrAttrib9         = 9  // (bez čtení)
	AttrAttrib13        = 13 // (bez čtení)
	AttrAttrib14        = 14 // (bez čtení)
	AttrAttrib15        = 15 // (bez čtení)
	AttrMagicResist     = 16 // magická odolnost ‰
	AttrMagicCrit       = 17 // šance na magický kritický zásah
	AttrMagicDamagePct  = 18 // ‰ bonus magického poškození
	AttrStateResist     = 20 // odolnost proti stavům ‰ (CHAR_Act_State)
	AttrAttrib27        = 27 // (bez čtení)
	AttrAttackAnimSpeed = 30 // zkrácení animace běžného útoku ‰ (CHAR_GetAnimationFrame)
	AttrAttrib33        = 33 // (bez čtení)
	AttrShieldReduce    = 36 // snížení poškození štítem (CHAR_SuccessOnShieldBlock)
	AttrCritDamageFlat  = 38 // + poškození kritického zásahu
	AttrCritDamagePct   = 39 // ‰ poškození kritického zásahu
	AttrCritResist      = 40 // odolnost proti kritickým zásahům ‰ (cíl)
	AttrDoubleAttack    = 41 // šance, že běžný útok bude Double Attack (CHAR_SetAction)
	AttrExtraStrike     = 42 // šance na úder navíc (CHAR_SuccessOnPhysicAttack)
	AttrAttrib43        = 43 // (bez čtení)
	AttrResetCoolTime   = 44 // šance vynulovat odpočty dovedností po zásahu
	AttrLifeSteal       = 45 // vysátí života ‰ poškození (efekt 59)
	AttrManaOnSteal     = 46 // mana při vysátí života
	AttrExtraStrikePct  = 47 // ‰ síla úderu navíc
	AttrSecondHit       = 48 // šance na druhý úder (ACTUNIT 0)
	AttrShieldReflect   = 49 // ‰ odraženého poškození při bloku štítem
	AttrExtraStrikeArea = 50 // šance, že úder navíc zasáhne okolí
	AttrDamageFlat      = 51 // + poškození
	AttrCritBuff        = 52 // úroveň buffu 19 po kritickém zásahu
	AttrEvadeBuff       = 53 // úroveň buffu 20 po úhybu
	AttrCritTakenBuff   = 54 // úroveň buffu 21, když postavu zasáhne kritický zásah
	AttrStunChance      = 55 // šance omráčit (stav 3)
	AttrStunTime        = 56 // trvání omráčení (s)
	AttrAttrib57        = 57 // (bez čtení; mění ho úkryt)
	AttrCritHide        = 58 // šance na úkryt po kritickém zásahu
	AttrCritMana        = 59 // mana po kritickém zásahu (efekt 17)
	AttrKnockback       = 60 // šance odhodit cíl
	AttrRangeBonus      = 61 // + dosah dovedností a dohled
	AttrAttrib62        = 62 // (bez čtení)
	AttrHealPower       = 63 // síla léčení ‰
	AttrSpellBonus      = 64 // ‰ bonus kouzel 87 a 103
	AttrHealBuffChance  = 65 // šance na buff 29 po léčení
	AttrHealBuffLevel   = 66 // úroveň buffu 29
	AttrHitBuff30Chance = 67 // šance na buff 30 po zásahu (cíl)
	AttrHitBuff30Level  = 68
	AttrAttrib69        = 69 // (bez čtení)
	AttrHitBuff44Chance = 70 // šance na buff 44 po zásahu (cíl)
	AttrHitBuff44Level  = 71
	AttrArrowBonus      = 72 // ‰ bonus Multi Shot a Arrow Shower
	AttrAttrib73        = 73 // (bez čtení)
	AttrRepeatChance    = 74 // šance zopakovat soustředěné kouzlo (akce 94–99)
	AttrPartyBuffLevel  = 75 // úroveň buffů 6/7 pro družinu po zásahu
	AttrCounterChance   = 76 // šance na buff 9 po zásahu (cíl)
	AttrCounterLevel    = 77
	AttrHatePct         = 78 // ‰ vyvolané nenávisti
	AttrHitBuff15Chance = 79 // šance na buff 15 po zásahu (cíl)
	AttrHitBuff15Level  = 80
	AttrShotCount       = 81 // počet výstřelů Multi Shot / Missile Storm
	AttrDrainLife       = 82 // vysátí života ‰ (CHAR_Act_DD)
	AttrDrainMana       = 83 // vysátí many ‰ (CHAR_Act_DD)
	AttrFixedCoolTime   = 84 // pevný odpočet dovedností (s)
	AttrLifeStealPct    = 85 // vysátí života % poškození (CHAR_AddDamage)
	AttrExpBonus        = 86 // bonus zkušeností (PARTY_AddExp)
)

// CHAR_GetStat – STR, DEX, VIT, INT, MEN, LUK (0–5).
func (character *Char) CHAR_GetStat(i int) int {
	if i < 0 || i >= 6 {
		return 0
	}
	return character.stat[i] + character.statBonus[i] + character.CHAR_CalculateStatusFromEquip(i)
}

// CHAR_GetAttr – hodnota atributu (počítá se při změně, pak se drží v cache).
func (character *Char) CHAR_GetAttr(id int) int {
	if id < 0 || id >= numAttrs {
		return 0
	}
	if v, ok := character.attrSet[id]; ok {
		return v
	}
	if !character.attrOK {
		character.CHAR_UpdateAttr()
		// život a mana nesmí přesáhnout nové maximum
		character.HP = min(character.HP, character.attr[AttrMaxHP])
		character.MP = min(character.MP, character.attr[AttrMaxMP])
	}
	return character.attr[id]
}

// CHAR_SetAttribute – dočasně pevná hodnota atributu (ACTUNIT druh 10, např. Giant Strike).
func (character *Char) CHAR_SetAttribute(id, v int) {
	if character.attrSet == nil {
		character.attrSet = map[int]int{}
	}
	character.attrSet[id] = v
}

// CHAR_ResetAttrUpdated – zruší dočasnou hodnotu atributu, příště se přepočítá.
func (character *Char) CHAR_ResetAttrUpdated(id int) {
	delete(character.attrSet, id)
	character.attrOK = false
}

// CHAR_ResetAttrUpdatedAll – atributy se při příštím dotazu přepočítají.
func (character *Char) CHAR_ResetAttrUpdatedAll() { character.attrOK = false }

// CHAR_UpdateAttr – přepočítá všechny atributy.
func (character *Char) CHAR_UpdateAttr() {
	character.attrOK = true
	for id := 0; id < numAttrs; id++ {
		character.attr[id] = character.CHARSYSTEM_GetDefaultAttributeValue(id)
	}
	shield := character.Equip[EquipOffhand] >= 0 && character.world.ClassFlags(character.Equip[EquipOffhand])&0x40 != 0
	if shield { // štít (ITEMCLASS+2 bit 6) dává +50 (5 %) k bloku
		character.attr[35] += 50
	}
	if character.Kind == KindMonster {
		character.CHAR_UpdateAttrFromMonster()
	} else {
		character.CHAR_UpdateAttrFromEquip()
		character.CHAR_UpdateAttrFromStat()
		character.CHAR_UpdateAttrFromSkill()
	}
	character.CHAR_UpdateAttrFromBuff()
	if character.HasState(StateSniping) { // CHAR_GetAttr(37): míření zpomalí na polovinu
		character.attr[AttrMoveSpeed] >>= 1
	}
	if character.onWater { // CHAR_UpdateAttr(37): ve vodě poloviční rychlost
		character.attr[AttrMoveSpeed] >>= 1
	}
	// CHAR_GetAttr(2): minimální poškození podle zbraně (ITEM_GetMinDamage)
	if it := character.Equip[EquipWeapon]; it >= 0 && character.Kind != KindMonster {
		gameData := character.world.Res.Game
		wi := gameData.T("ITEMDATA").S8(it, 15)
		if wi >= 0 {
			character.attr[AttrMinDamage] = max(gameData.T("ITEMWEAPON").U8(wi, 12)*character.attr[AttrDamage]/100, 1)
		} else {
			character.attr[AttrMinDamage] = 1
		}
	} else {
		character.attr[AttrMinDamage] = character.attr[AttrDamage]
	}
	if !shield { // CHAR_GetAttr: bez štítu ve slotu 7 není blok (35) ani snížení štítem (36)
		character.attr[35], character.attr[36] = 0, 0
	}
	character.woundAttr()
	for id := range character.attr {
		if id != 32 && id != 30 && character.attr[id] < 0 {
			character.attr[id] = 0
		}
	}
}

// CHAR_UpdateAttrFromMonster – atributy příšery z MONDATA.
func (character *Char) CHAR_UpdateAttrFromMonster() {
	monData := character.world.Res.Game.T("MONDATA")
	d := character.Data
	character.attr[AttrCritRating] = monData.U8(d, 20) * 10
	character.attr[AttrMaxHP] = monData.U32(d, 7)
	character.attr[AttrDamage] = monData.U16(d, 11)
	character.attr[AttrAttackSpeed] = monData.U8(d, 5)
	character.attr[16] = monData.U8(d, 19) * 10
	character.attr[AttrDodge] = monData.U8(d, 21) * 10
	character.attr[AttrHitRating] = monData.U16(d, 13)
	character.attr[AttrMoveSpeed] = monData.U8(d, 6)
	if monData.U8(d, 3) == 2 {
		character.attr[20] = 800
	} else {
		character.attr[20] = 0
	}
	character.attr[AttrDefense] = monData.U16(d, 17)
	character.attr[AttrEvadeRating] = monData.U16(d, 15)
	// úpravy podle úrovně hráče (konec CHAR_UpdateAttrFromMonster): dohled roste s rozdílem úrovní
	pl := 1
	if player := character.world.PLAYER_pActivePlayer; player != nil {
		pl = player.Level
	}
	sight := character.CHARSYSTEM_GetDefaultAttributeValue(AttrSight) + character.Level - pl
	if sight <= 3 {
		sight = 4
	}
	character.attr[AttrSight] = min(sight, character.CHARSYSTEM_GetDefaultAttributeValue(AttrSight)+8)
	if character.world.MAP_nID == 213 {
		character.attr[AttrSight] += 20
	}
	if character.summoner != nil {
		return
	}
	// CHAR_GetAttrFromDifficultyMap (Carp Deity Dungeon a další mapy s obtížností)
	if MAPSYSTEM_IsDifficulty(character.world.MAP_nID) {
		g := character.world.MINELEVEL_nGrade
		character.attr[AttrDamage] = character.attr[AttrDamage] * (g + 2) / 2
		character.attr[AttrMaxHP] *= g + 1
	}
	// větší družina = silnější příšery: HP +50 %, poškození +10 % za každého dalšího člena
	if n := len(character.world.PartyMembers()); n > 1 {
		character.attr[AttrMaxHP] += (n - 1) * 50 * character.attr[AttrMaxHP] / 100
		character.attr[AttrDamage] += (n - 1) * 10 * character.attr[AttrDamage] / 100
	}
	if character.Level > pl && character.attr[AttrMoveSpeed] < 8 {
		character.attr[AttrMoveSpeed]++
	}
}

// CHAR_UpdateAttrFromEquip – atributy z výbavy a jejích vlastností.
func (character *Char) CHAR_UpdateAttrFromEquip() {
	world := character.world
	gameData := world.Res.Game
	items := gameData.T("ITEMDATA")
	if character.Equip[EquipWeapon] < 0 {
		character.attr[AttrAttackSpeed] = 10
	}
	for slot := 0; slot < NumEquip; slot++ {
		item := character.CHAR_GetEquipItem(slot)
		if item == nil {
			continue
		}
		// vlastnosti typu 1 (atributy); typ 0 (statistiky) řeší Stat
		itemOptInfo := gameData.T("ITEMOPTINFO")
		for _, option := range item.Opts {
			if option.ID >= 0 && option.ID < itemOptInfo.Count && itemOptInfo.S8(option.ID, 2) == 1 {
				if id := itemOptInfo.S8(option.ID, 3); id >= 0 && id < numAttrs {
					character.attr[id] += option.Value
				}
			}
		}
		if slot >= 8 {
			continue
		}
		idx := items.S8(item.ID, 15)
		if idx < 0 {
			continue
		}
		switch {
		case world.ITEMSYSTEM_IsWeapon(item.ID):
			itemWeapon := gameData.T("ITEMWEAPON")
			if slot == EquipWeapon {
				character.attr[AttrBlockPierce] += itemWeapon.S8(idx, 3)
				character.attr[AttrDamage] += world.ITEM_GetDamage(item)
				character.attr[AttrCritRating] += itemWeapon.U8(idx, 4)
				character.attr[AttrAttackSpeed] = itemWeapon.U8(idx, 2)
			} else if slot == EquipOffhand && (character.Class == 0 || character.Class == 2) {
				character.attr[41] += itemWeapon.U16(idx, 10) // druhá zbraň
			}
		case world.ITEMSYSTEM_IsArmor(item.ID):
			itemDefense := gameData.T("ITEMDEFENSE")
			character.attr[AttrDodge] += itemDefense.S8(idx, 6)
			def := world.ITEM_GetDefense(item)
			character.attr[AttrDefense] += def
			character.attr[AttrMagicDefense] += world.ITEM_GetMagicDefense(item)
			if slot == EquipOffhand && world.ClassFlags(item.ID)&0x40 != 0 {
				character.attr[36] += def // štít
			}
		}
	}
}

// statBonus – CHAR_CalculateStatusFromEquip: statistiky z vlastností výbavy (ITEMOPTINFO typ 0).
func (character *Char) CHAR_CalculateStatusFromEquip(i int) int {
	if character.Kind != KindPlayer {
		return 0
	}
	itemOptInfo := character.world.Res.Game.T("ITEMOPTINFO")
	n := 0
	for slot := 0; slot < NumEquip; slot++ {
		if character.Equip[slot] < 0 || character.equipItems[slot] == nil {
			continue
		}
		for _, option := range character.equipItems[slot].Opts {
			if option.ID >= 0 && option.ID < itemOptInfo.Count && itemOptInfo.S8(option.ID, 2) == 0 && itemOptInfo.S8(option.ID, 3) == i {
				n += option.Value
			}
		}
	}
	return n
}

// CHAR_GetStatWithoutSub – statistika bez bonusů z výbavy.
func (character *Char) CHAR_GetStatWithoutSub(i int) int {
	if i < 0 || i >= 6 {
		return 0
	}
	return character.stat[i] + character.statBonus[i]
}

// CHAR_UpdateAttrFromStat – atributy ze statistik (STATUS: statistika, atribut, operace, vzorec, podmínka).
func (character *Char) CHAR_UpdateAttrFromStat() {
	status := character.world.Res.Game.T("STATUS")
	for i := 0; i < status.Count; i++ {
		id := status.U8(i, 1)
		if id >= numAttrs || !character.CHAR_CheckCondition(status.U8(i, 5)) {
			continue
		}
		a := 0
		if s := status.U8(i, 0) & 127; s <= 5 {
			a = character.CHAR_GetStat(s)
		}
		v := CAL_Calculate(character.world.formula(status.U16(i, 3)), a, character.Level)
		character.attr[id] = UTIL_Calculate(status.U8(i, 2), character.attr[id], v)
	}
}

// CHAR_GetNextExperience – zkušenosti potřebné na další úroveň (EXPRESS[0]).
func (character *Char) CHAR_GetNextExperience() int {
	return character.world.express(0, character.Level)
}

// MaxLevel – CONST[0].
func (world *World) MaxLevel() int { return world.Res.Game.T("CONST").S16(0, 0) }

// CHAR_AddExperience – přidá zkušenosti; vrací počet získaných úrovní.
func (character *Char) CHAR_AddExperience(v int) int {
	if character.Level >= character.world.MaxLevel() {
		return 0
	}
	exp := character.Exp + v
	if v < 0 {
		character.Exp = max(exp, 0)
		return 0
	}
	ups := 0
	for character.Level < character.world.MaxLevel() {
		need := character.world.express(0, character.Level)
		if exp < need {
			break
		}
		exp -= need
		character.CHAR_SetLevel(character.Level + 1)
		ups++
	}
	if character.Level >= character.world.MaxLevel() { // CHAR_AddExperience: na nejvyšší úrovni se zbytek zahodí
		exp = 0
	}
	if ups > 0 && character.world.MAP_nID >= 0 {
		character.world.CHAR_AddActEffect(character, character, 77) // nápis LEVEL UP s efektem
	}
	character.Exp = exp
	return ups
}

// CHAR_SetLevel – nová úroveň, body dovedností (a hrdinovi na statistiky), doplnění HP a MP.
func (character *Char) CHAR_SetLevel(l int) {
	if l < character.Level {
		return
	}
	diff := l - character.Level
	character.Level = l
	character.SkillPoints += diff
	switch {
	case character.Kind == KindPlayer: // hrdina (field_248 == CHARSYSTEM_nHeroMercenarySlot)
		character.StatPoints += diff
	case character.world != nil && character.world.companionJoined(character):
		// společník, který už s hráčem je (družina, Mercenary Manager, odpojený událostí): body si rozdělí
		// hráč sám – na přání hráče místo automatického rozdělení originálu
		character.StatPoints += diff
		character.autoStats = max(character.autoStats, l)
	default: // postava teprve vzniká (žoldnéř, NPC z NPCINFO): statistiky podle úrovně jako v originálu
		character.CHAR_InitializeFromLevel(l)
	}
	character.CHAR_ResetAttrUpdatedAll()
	if !character.combat.dead { // mrtvého nový level neoživí
		character.HP, character.MP = character.CHAR_GetAttr(AttrMaxHP), character.CHAR_GetAttr(AttrMaxMP)
	}
}

// CHAR_InitializeFromLevel – statistiky z úrovně: body StatMain rozdané dokola podle STATUSASSIGN (řádky
// CHARCLASS+10 až +10 + CHARCLASS+11), jeden za úroveň. Originál je přepočítává při každém novém levelu; u nás
// jen při vzniku postavy a přidává jen chybějící (autoStats), takže ručně rozdělené body zůstanou. Hrdina
// a společníci s hráčem dostávají za level body k rozdělení (CHAR_SetLevel).
func (character *Char) CHAR_InitializeFromLevel(level int) {
	if character.Kind != KindNPC || character.Class < 0 || character.world == nil {
		return
	}
	charClass, statusAssign := character.world.Res.Game.T("CHARCLASS"), character.world.Res.Game.T("STATUSASSIGN")
	if character.Class >= charClass.Count {
		return
	}
	start, count := charClass.U8(character.Class, 10), charClass.U8(character.Class, 11)
	for i := character.autoStats; i < level && count > 0; i++ {
		if row := start + i%count; row < statusAssign.Count {
			if st := statusAssign.S8(row, 0); st >= 0 && st < 6 {
				character.stat[st]++ // stat = základ + StatMain
				character.statMain[st]++
			}
		}
	}
	character.autoStats = max(character.autoStats, level)
}

// CHAR_AddLife – přidá život (v mezích 0..max); mrtvá postava se léčením neoživí.
func (character *Char) CHAR_AddLife(v int) {
	if v > 0 && character.combat.dead {
		return
	}
	if world := character.world; v < 0 && world != nil {
		switch { // cheaty z okna F11
		case world.CheatGod && character.Team == TeamPlayer:
			return
		case world.CheatOneHit && character.Team == TeamEnemy:
			v = -character.HP
		}
	}
	if v > 0 && character.wounded(woundCurse) { // port: prokletí léčí jen napůl
		v = max(v/2, 1)
	}
	old := character.HP
	mx := character.CHAR_GetAttr(AttrMaxHP)
	character.HP = min(max(character.HP+v, 0), mx)
	if world := character.world; world != nil && v < 0 {
		if loss := old - character.HP; character == world.PLAYER_pActivePlayer && loss > 0 && mx > 0 {
			// zásah ovládané postavy: krátký úder úměrný ztrátě (polovina života = plná síla)
			f := min(float64(loss)/float64(mx), 0.5) * 2
			world.Rumble(0.15+0.65*f, 0.1+0.3*f, 70+int(130*f), 0)
		}
	}
	// CHAR_AddLife: pokles pod 30 % – příšera pro úkol se promění v NPC (QUESTSYSTEM_CheckQuestObjectChange),
	// jinak se zkusí událost (bossové); když se něco stalo, postava nepadne (život aspoň 1)
	world := character.world
	if th := mx * 3 / 10; v < 0 && old > th && character.HP <= th && world != nil && world.Events != nil {
		if world.QUESTSYSTEM_CheckQuestObjectChange(character) {
			character.HP = max(character.HP, 1)
			return
		}
		world.Events.pObject = character
		if world.EVTSYSTEM_DoCheckAllEvent(TrigHP) >= 0 {
			character.HP = max(character.HP, 1)
		} else {
			world.Events.pObject = nil
		}
	}
}

// ClassMainStats – dvě hlavní statistiky třídy (do nich patří body): ty, které hra při automatickém
// rozdělování (STATUSASSIGN, CHAR_InitializeFromLevel) přidává nejčastěji; při shodě ta, která v pořadí
// přijde dřív. Barbarian STR+VIT, Templar VIT+STR, Rogue STR+DEX, Shadow Hunter DEX+STR, Priest a Arch Mage INT+MEN.
func (world *World) ClassMainStats(class int) [2]int {
	charClass, statusAssign := world.Res.Game.T("CHARCLASS"), world.Res.Game.T("STATUSASSIGN")
	if class < 0 || class >= charClass.Count {
		return [2]int{-1, -1}
	}
	var count, first [6]int
	for i := range first {
		first[i] = 1 << 30
	}
	start, n := charClass.U8(class, 10), charClass.U8(class, 11)
	for k := 0; k < n && start+k < statusAssign.Count; k++ {
		if st := statusAssign.S8(start+k, 0); st >= 0 && st < 6 {
			count[st]++
			first[st] = min(first[st], k)
		}
	}
	better := func(a, b int) bool { return count[a] > count[b] || count[a] == count[b] && first[a] < first[b] }
	out := [2]int{-1, -1}
	for st := 0; st < 6; st++ {
		switch {
		case count[st] == 0:
		case out[0] < 0 || better(st, out[0]):
			out[0], out[1] = st, out[0]
		case out[1] < 0 || better(st, out[1]):
			out[1] = st
		}
	}
	return out
}

// IsMainStat – je statistika st hlavní pro třídu postavy?
func (character *Char) IsMainStat(st int) bool {
	if character.world == nil {
		return false
	}
	main := character.world.ClassMainStats(character.Class)
	return st >= 0 && (main[0] == st || main[1] == st)
}

// CHAR_GetStatBase – statistika bez přidělených bodů.
func (character *Char) CHAR_GetStatBase() [6]int {
	var out [6]int
	for i := range out {
		out[i] = character.stat[i] - character.statMain[i]
	}
	return out
}

// CHAR_GetNeededLevelForSkill – úroveň postavy potřebná pro danou úroveň dovednosti.
func (world *World) CHAR_GetNeededLevelForSkill(act, skillLevel int) int {
	tr := world.trainOf(act)
	if tr < 0 {
		return 0
	}
	skillTrain := world.Res.Game.T("SKILLTRAIN")
	return skillTrain.U8(tr, 4) + skillTrain.U8(tr, 7)*(skillLevel-1)
}

// CHAR_UseStatusPoint – +1 ke statistice za bod.
func (character *Char) CHAR_UseStatusPoint(i int) bool {
	if character.StatPoints <= 0 || i < 0 || i >= 6 {
		return false
	}
	character.stat[i]++
	character.statMain[i]++
	character.StatPoints--
	character.CHAR_ResetAttrUpdatedAll()
	return true
}

// CHAR_UpdateAttrFromSkill – pasivní dovednosti (jednotky typu 4).
func (character *Char) CHAR_UpdateAttrFromSkill() {
	gameData := character.world.Res.Game
	actData, actUnit := gameData.T("ACTDATA"), gameData.T("ACTUNIT")
	for act, lvl := range character.Skills {
		// jen dovednosti (ACTDATA+10 bit0), jejichž podmínka (ACTDATA+6) platí
		if lvl <= 0 || actData.U8(act, 10)&1 == 0 || !character.CHAR_CheckCondition(actData.U8(act, 6)) {
			continue
		}
		b := character.world.baseLevel(act)
		first, n := actData.U16(act, 16), actData.U8(act, 18)
		for u := first; u < first+n; u++ {
			// podmínka jednotky (ACTUNIT+2): úkryt (Hiding, Killer's Vibe, Deadly Blow), míření, druh zbraně, štít…
			if actUnit.S8(u, 0) != UnitPassive || !character.CHAR_CheckCondition(actUnit.U8(u, 2)) {
				continue
			}
			id := actUnit.S8(u, 3)
			if id < 0 || id >= numAttrs {
				continue
			}
			v := CAL_Calculate(character.world.formula(actUnit.U16(u, 5)), lvl, b)
			character.attr[id] = UTIL_Calculate(actUnit.S8(u, 4), character.attr[id], v)
		}
	}
}

// CHAR_UpdateAttrFromBuff – atributy z buffů (BUFFUNIT druhu 0).
func (character *Char) CHAR_UpdateAttrFromBuff() {
	gameData := character.world.Res.Game
	buffData, buffUnit := gameData.T("BUFFDATA"), gameData.T("BUFFUNIT")
	for _, activeBuff := range character.buffs {
		first, n := buffData.U8(activeBuff.id, 4), buffData.U8(activeBuff.id, 5)
		for u := first; u < first+n; u++ {
			if buffUnit.S8(u, 0) != 0 {
				continue
			}
			id := buffUnit.S8(u, 1)
			if id < 0 || id >= numAttrs {
				continue
			}
			v := CAL_Calculate(character.world.formula(buffUnit.U16(u, 3)), activeBuff.level) * activeBuff.stack
			character.attr[id] = UTIL_Calculate(buffUnit.S8(u, 2), character.attr[id], v)
		}
	}
}

// CHAR_AddMana – přidá (nebo ubere) manu v mezích 0 až maximum.
func (character *Char) CHAR_AddMana(v int) {
	character.MP = min(max(character.MP+v, 0), character.CHAR_GetAttr(AttrMaxMP))
}

// ---------- stavy postav (CHARACTERSTATE, CHARSTATEPOOL) ----------
//
// Každý aktivní stav je položka CHARSTATE v seznamu postavy (CHAR +0x1ec) a zároveň bit ve
// field_1e8 (stav id = bit id). CHARACTERSTATE (5 B): +0 s8 efekt (EFFECTINFO, kreslí se smyčkou na
// postavě), +1 počet a +2 začátek atributů v CHARACTERSTATECHANGE, které stav mění (přepočtou se),
// +3 příznaky (bit0 bossové jsou imunní, bit1 „špatný“ stav – odstraní ho CHAR_RemoveDebuff),
// +4 ikona. Skupiny stavů (masky bitů) určují, co postava nemůže.

// Stavy (bit ve field_1e8). Jména podle dovedností, které je způsobují.
const (
	StateCelestial   = 0  // Celestial Hammer: omráčení úderem shora
	StatePoison      = 1  // otrava (efekt; poškození dávají buffy)
	StateSleep       = 2  // spánek – probudí ho zásah
	StateStun        = 3  // omráčení
	StateFear        = 4  // strach – postava bezhlavě pobíhá
	StateConfusion   = 5  // zmatení (Solar Ray, Strike of Darkness) – náhodné cíle
	StateHiding      = 6  // úkryt – průsvitná, nepřátelé ji nevidí
	StateTrueVision  = 7  // pravé vidění
	StateOblivion    = 8  // zapomnění – nelze použít aktivní dovednosti (ACTDATA+10 bit0)
	StateInvincible  = 9  // nezranitelnost vůči nepřátelům (CHAR_ProcessActUnit)
	StateSniping     = 10 // míření – poloviční rychlost pohybu
	StateMindControl = 11 // ovládnutí mysli – postava přejde na stranu sesilatele
	StateSummoned    = 12 // vyvolaná postava (konec = zmizí)
	StateProvoke     = 13 // vyprovokování – útočí jen na provokatéra
	StateToxic       = 14 // jed (zelený nádech)
	StateFreeze      = 15 // zmrazení
	StateBlood       = 16 // krvavé pouto (léčení při úderu)
	StateDestruction = 17 // zničení (zpětný úder do sebe)
	StateDying       = 18 // umírající boss
	State19          = 19 // ovládnutí duchem (Mind Control Boha temnoty, BUFFDATA 39): jako 11, předá vedení družiny
	StateDarkness    = 20 // vnitřní temnota (Dark Devil)
)

// Skupiny stavů (masky field_1e8).
const (
	StateGroupStopAction = 559165 // CHAR_SetCharState: přeruší rozdělanou akci
	StateGroupNoMove     = 557069 // CHAR_IsNoMove
	StateGroupNoAI       = 557068 // CHAR_ProcessAI: nejedná
	StateGroupNoSkill    = 559164 // CHAR_ProcessShortcut: nelze sesílat
	StateGroupNoAISkill  = 2080   // CHAR_ProcessAIOnCombat: AI nesesílá
	StateGroupSwapPlayer = 0x80800
	StateGroupControlled = 0x1800 // ovládnutá nebo vyvolaná postava
	StateGroupWakeOnHit  = 4      // CHAR_AddDamage: zásah ruší
	StateGroupBreakOnHit = 48     // CHAR_AddDamage: zásah ruší s šancí 20 %
)

// CHARSTATE – položka CHARSTATEPOOL.
type CHARSTATE struct {
	ID      int   // +0
	Time    int   // +2: trvání v ticích
	Elapsed int   // +4
	Src     *Char // +8: kdo stav způsobil
}

// CHAR_FindCharState – stav id na postavě, jinak nil.
func (character *Char) CHAR_FindCharState(id int) *CHARSTATE {
	for _, state := range character.stateList {
		if state.ID == id {
			return state
		}
	}
	return nil
}

// CHAR_IsInStateGroup – má postava některý ze stavů masky.
func (character *Char) CHAR_IsInStateGroup(mask uint32) bool { return character.stateFlags&mask != 0 }

// HasState – stav id je aktivní (bit field_1e8).
func (character *Char) HasState(id int) bool {
	return id >= 0 && id < 32 && character.stateFlags>>uint(id)&1 != 0
}

// CHAR_IsNoMove – nehybná příšera (MONDATA+27 bit1), nulová rychlost nebo stav.
func (character *Char) CHAR_IsNoMove() bool {
	if character.Kind == KindMonster && character.world.Res.Game.T("MONDATA").U8(character.Data, 27)&2 != 0 {
		return true
	}
	if character.CHAR_GetAttr(AttrMoveSpeed) <= 0 {
		return true
	}
	return character.CHAR_IsInStateGroup(StateGroupNoMove)
}

// CHAR_ResetAttributeFromCharState – přepočet atributů, které stav mění (CHARACTERSTATECHANGE).
func (character *Char) CHAR_ResetAttributeFromCharState(id int) {
	gameData := character.world.Res.Game
	characterState, characterStateChange := gameData.T("CHARACTERSTATE"), gameData.T("CHARACTERSTATECHANGE")
	if id < 0 || id >= characterState.Count {
		return
	}
	n, f := characterState.U8(id, 1), characterState.U8(id, 2)
	for i := f; i < f+n; i++ {
		character.CHAR_ResetAttrUpdated(characterStateChange.U8(i, 0))
	}
	character.defCache = map[int]int{} // podmínky animací (CONDITION typ 4) závisí na stavech
}

// CHAR_SetCharStateOn – nastaví bit stavu.
func (character *Char) CHAR_SetCharStateOn(id int) {
	character.CHAR_ResetAttributeFromCharState(id)
	if id >= 0 && id < 32 {
		character.stateFlags |= 1 << uint(id)
	}
}

// CHAR_SetCharStateOff – konec stavu (vyvolaný zmizí, ovládnutý se vrátí).
func (world *World) CHAR_SetCharStateOff(character *Char, id int) {
	if character == nil {
		return
	}
	switch id {
	case StateSummoned:
		world.CHARSYSTEM_Remove(character) // CHAR_SetSituation(5)
	case StateDarkness:
		world.CHARBOSS_SetDisappear(character)
	case StateMindControl, State19:
		character.Team = character.controlTeam
		character.controller = nil
		world.CHAR_StopCombat(character)
		world.CHARSYSTEM_ForgetMeAsTarget(character, false)
	}
	character.CHAR_ResetAttributeFromCharState(id)
	if id >= 0 && id < 32 {
		character.stateFlags &^= 1 << uint(id)
	}
}

// CHAR_Act_State – šance (‰) snížená odolností cíle (atribut 20), u nepřítele
// navíc nenávist (atribut 78*úroveň*CONST[4] / 1000).
func (world *World) CHAR_Act_State(actor, target *Char, state, seconds, chance int) bool {
	if target == nil || actor == nil || !target.Alive() {
		return false
	}
	if actor.CHAR_IsHostile(target) {
		chance = (1000 - target.CHAR_GetAttr(20)) * chance / 1000
		if chance <= MATH_GetRandom(1, 999) {
			return false
		}
	}
	if chance != 1000 && chance <= MATH_GetRandom(1, 999) {
		return false
	}
	if !world.CHAR_SetCharState(actor, target, state, seconds) {
		return false
	}
	if actor.CHAR_IsHostile(target) {
		k := world.Res.Game.T("CONST").S16(4, 0)
		world.HATESYSTEM_Add(target, actor, actor.CHAR_GetAttr(78)*actor.Level*k/1000)
	}
	return true
}

// CHAR_SetCharState – bossové (MONDATA+3 = 2) jsou imunní (CHARACTERSTATE+3
// bit0), jinak polovina trvání; elitní (3) imunní nebo čtvrtina; MONDATA+4 = 10 vždy imunní.
// Ovládnutá/vyvolaná postava nemůže ovládat. Stav přeruší akci (skupina), úkryt a ovládnutí
// zruší pronásledování, provokace donutí útočit na provokatéra.
func (world *World) CHAR_SetCharState(actor, target *Char, state, seconds int) bool {
	gameData := world.Res.Game
	characterState, monData := gameData.T("CHARACTERSTATE"), gameData.T("MONDATA")
	if target == nil || state < 0 || state > 20 || state >= characterState.Count {
		return false
	}
	if target.Kind == KindMonster {
		immune := characterState.U8(state, 3)&1 != 0
		switch monData.U8(target.Data, 3) {
		case 2:
			if immune {
				return false
			}
			seconds >>= 1
		case 3:
			if immune {
				return false
			}
			seconds >>= 2
		}
		if monData.U8(target.Data, 4) == 10 {
			return false
		}
	}
	if state == StateMindControl && actor != nil && actor.CHAR_IsInStateGroup(StateGroupControlled) {
		return false
	}
	// CHAR_CreateCharState: stejný stav se nahradí
	for i, charState := range target.stateList {
		if charState.ID == state {
			target.stateList = append(target.stateList[:i], target.stateList[i+1:]...)
			break
		}
	}
	charState := &CHARSTATE{ID: state, Time: seconds * 15, Src: actor}
	target.CHAR_SetCharStateOn(state)
	target.stateList = append([]*CHARSTATE{charState}, target.stateList...)
	bit := uint32(1) << uint(state)
	if bit&StateGroupStopAction != 0 {
		world.CHAR_SetActionStand(target)
	}
	if bit&StateGroupSwapPlayer != 0 && target == world.PLAYER_pActivePlayer {
		world.PARTY_SetNextActivePlayer()
	}
	switch state {
	case StateConfusion:
		world.CHAR_SetActionStand(target)
	case StateHiding:
		world.CHAR_SetActionStand(target)
		world.CHARSYSTEM_ForgetMeAsTarget(target, true)
	case StateMindControl, State19:
		world.CHAR_SetActionStand(target)
		world.CHARSYSTEM_ForgetMeAsTarget(target, false)
		if target.controller == nil {
			target.controlTeam = target.Team
		}
		if actor != nil {
			target.Team = actor.Team
			target.controller = actor
		}
	case StateProvoke:
		if actor != nil {
			if target == world.PLAYER_pActivePlayer && target.combat.target != actor {
				world.INSTANTMSGSYSTEM_Add(target, "Provoked!", color.RGBA{255, 160, 120, 255}) // SCROLLTEXT_SetTarget
			}
			target.combat.target = actor
			world.CHAR_StartAction(target, actor)
		}
	case StateStun:
		world.INSTANTMSGSYSTEM_Add(target, "Stun", color.RGBA{255, 230, 120, 255})
	}
	return true
}

// CHAR_SetActionStand – CHAR_SetActionID(stát): přeruší rozdělanou akci.
func (world *World) CHAR_SetActionStand(character *Char) {
	combat := &character.combat
	combat.attacking = false
	combat.skill, combat.skillTarget = -1, nil
	combat.nextSkill = 0
	character.path = nil
	character.Action, character.Frame = ActStand, 0
}

// CHAR_RemoveState – zruší stav.
func (world *World) CHAR_RemoveState(character *Char, id int) {
	for i, state := range character.stateList {
		if state.ID == id {
			character.stateList = append(character.stateList[:i], character.stateList[i+1:]...)
			break
		}
	}
	world.CHAR_SetCharStateOff(character, id)
}

// CHAR_RemoveStateAll – zruší všechny stavy.
func (world *World) CHAR_RemoveStateAll(character *Char) {
	list := character.stateList
	character.stateList = nil
	for _, state := range list {
		world.CHAR_SetCharStateOff(character, state.ID)
	}
	character.stateFlags = 0
}

// CHAR_CancelStateGroup – zruší všechny stavy masky.
func (world *World) CHAR_CancelStateGroup(character *Char, mask uint32) {
	for id := 0; mask != 0 && id < 32; id++ {
		if mask&1 != 0 && character.HasState(id) {
			world.CHAR_RemoveState(character, id)
		}
		mask >>= 1
	}
}

// CHAR_RemoveDebuff – zruší „špatné“ stavy (CHARACTERSTATE+3 bit1).
func (world *World) CHAR_RemoveDebuff(character *Char) {
	characterState := world.Res.Game.T("CHARACTERSTATE")
	keep := character.stateList[:0]
	var off []int
	for _, state := range character.stateList {
		if characterState.U8(state.ID, 3)&2 != 0 {
			off = append(off, state.ID)
			continue
		}
		keep = append(keep, state)
	}
	character.stateList = keep
	for _, id := range off {
		world.CHAR_SetCharStateOff(character, id)
	}
}

// CHAR_ProcessCharState – část CHAR_Process: odpočet trvání stavů.
func (world *World) CHAR_ProcessCharState(character *Char) {
	var off []int
	keep := character.stateList[:0]
	for _, state := range character.stateList {
		if state.Elapsed > state.Time {
			off = append(off, state.ID)
			continue
		}
		state.Elapsed++
		keep = append(keep, state)
	}
	character.stateList = keep
	for _, id := range off {
		world.CHAR_SetCharStateOff(character, id)
	}
}

// CHARSYSTEM_ForgetMeAsTarget – ostatní přestanou mít c za cíl (a zapomenou nenávist k ní).
func (world *World) CHARSYSTEM_ForgetMeAsTarget(character *Char, onlyHostile bool) {
	for _, other := range world.CHARSYSTEM_pPool {
		if other == character || other.combat.target != character {
			continue
		}
		if onlyHostile && !other.CHAR_IsHostile(character) {
			continue
		}
		other.combat.target = nil
		if other.combat.skillTarget == character {
			world.CHAR_SetActionStand(other)
		}
	}
	world.HATESYSTEM_RemoveCharacter(character)
}

// CHAR_Knockback – odhodí cíl o jednu osmipixelovou buňku od útočníka.
func (world *World) CHAR_Knockback(actor, target *Char) {
	if actor == nil || target == nil || target.CHAR_IsNoMove() {
		return
	}
	dx, dy := 0, 0
	ax, ay, tx, ty := actor.X>>3, actor.Y>>3, target.X>>3, target.Y>>3
	switch {
	case ax == tx && ay == ty:
		dx, dy = dirStep(0, 0, actor.Dir, 1)
	default:
		if tx > ax {
			dx = 1
		} else if tx < ax {
			dx = -1
		}
		if ty > ay {
			dy = 1
		} else if ty < ay {
			dy = -1
		}
	}
	for k := 16; k >= 8; k -= 8 {
		x, y := target.X+dx*k, target.Y+dy*k
		if !world.MAP_IsBlockingByPixel(x, y) {
			target.X, target.Y = x, y
			return
		}
	}
}

// ---------- HATESYSTEM: nenávist příšer ----------
//
// Tabulka (nejvýše 64 záznamů) „kdo – koho – kolik“. Příšera útočí na toho, ke komu má největší
// nenávist (HATESYSTEM_GetMaxHateSlot); současný cíl drží, dokud ho jiný nepřeroste o 10 %.
// Nenávist přibývá zásahem (atribut 78*poškození / 1000), stavem, léčením nepřítele a spatřením
// (úroveň + 10). Každé 2 s se nenávist k postavám mimo dohled sníží na polovinu − 10, nulová zmizí.
// Útoky na hráčovu stranu jen počítají „napětí“ družiny (PLAYER_nHate, 0–3).

// HATE – záznam HATESYSTEM_pPool (16 B).
type HATE struct {
	Who   *Char // +0: příšera
	Whom  *Char // +4: na koho má zlost
	Value int   // +8
	Time  int   // +c: poslední přírůstek (g_nGlobalCoolTimeCount)
}

const hateMax = 64

// HATESYSTEM_Initialize – vyprázdní tabulku (nová mapa, nová hra).
func (world *World) HATESYSTEM_Initialize() {
	world.HATESYSTEM_pPool = nil
	world.PLAYER_InitializeHate()
}

// HATESYSTEM_Find – záznam (who, whom), jinak -1.
func (world *World) HATESYSTEM_Find(who, whom *Char) int {
	for i, hate := range world.HATESYSTEM_pPool {
		if hate.Who == who && hate.Whom == whom {
			return i
		}
	}
	return -1
}

// HATESYSTEM_RemoveSlot – odebere záznam i.
func (world *World) HATESYSTEM_RemoveSlot(i int) {
	if i < 0 || i >= len(world.HATESYSTEM_pPool) {
		return
	}
	world.HATESYSTEM_pPool = append(world.HATESYSTEM_pPool[:i], world.HATESYSTEM_pPool[i+1:]...)
}

// HATESYSTEM_GetOldestSlot – záznam s nejstarším přírůstkem.
func (world *World) HATESYSTEM_GetOldestSlot() int {
	best := -1
	for i, hate := range world.HATESYSTEM_pPool {
		if best < 0 || hate.Time < world.HATESYSTEM_pPool[best].Time {
			best = i
		}
	}
	return best
}

// HATESYSTEM_Add – zásah/stav/léčení zvýší nenávist postavy t k a.
func (world *World) HATESYSTEM_Add(target, actor *Char, v int) {
	if target == nil || actor == nil {
		return
	}
	if player := world.PLAYER_pActivePlayer; player != nil && target.CHAR_IsFriendly(player) {
		if target.CHAR_IsHostile(actor) {
			world.PLAYER_AddHate()
		}
		return
	}
	i := world.HATESYSTEM_Find(target, actor)
	if i < 0 {
		if len(world.HATESYSTEM_pPool) >= hateMax {
			world.HATESYSTEM_RemoveSlot(world.HATESYSTEM_GetOldestSlot())
		}
		world.HATESYSTEM_pPool = append(world.HATESYSTEM_pPool, &HATE{Who: target, Whom: actor})
		i = len(world.HATESYSTEM_pPool) - 1
	}
	target.combat.inCombat = true // field_a bit2
	hate := world.HATESYSTEM_pPool[i]
	hate.Time = world.Tick
	hate.Value += v
}

// HATESYSTEM_RemoveCharacter – postava zmizela: pryč všechny její záznamy (obě strany).
func (world *World) HATESYSTEM_RemoveCharacter(character *Char) {
	keep := world.HATESYSTEM_pPool[:0]
	for _, hate := range world.HATESYSTEM_pPool {
		if hate.Who != character && hate.Whom != character {
			keep = append(keep, hate)
		}
	}
	world.HATESYSTEM_pPool = keep
}

// HATESYSTEM_RemoveWho – příšera přestala bojovat: zapomene všechnu nenávist.
func (world *World) HATESYSTEM_RemoveWho(character *Char) {
	keep := world.HATESYSTEM_pPool[:0]
	for _, hate := range world.HATESYSTEM_pPool {
		if hate.Who != character {
			keep = append(keep, hate)
		}
	}
	world.HATESYSTEM_pPool = keep
}

// HATESYSTEM_Process – každých 30 ticků oslabí nenávist k postavám mimo dohled.
func (world *World) HATESYSTEM_Process() {
	keep := world.HATESYSTEM_pPool[:0]
	for _, hate := range world.HATESYSTEM_pPool {
		if world.CHAR_GetDistance(hate.Who, hate.Whom) > hate.Who.CHAR_GetSight() {
			hate.Value = hate.Value>>1 - 10
		}
		if hate.Value > 0 {
			keep = append(keep, hate)
		}
	}
	world.HATESYSTEM_pPool = keep
}

// HATESYSTEM_GetMaxHateSlot – největší nenávist příšery c k postavě, kterou může napadnout.
func (world *World) HATESYSTEM_GetMaxHateSlot(character *Char) int {
	best := -1
	for i, hate := range world.HATESYSTEM_pPool {
		if hate.Who == character && world.CHAR_CanCatchTarget(character, hate.Whom, 0, -2, 0, 0) && (best < 0 || hate.Value > world.HATESYSTEM_pPool[best].Value) {
			best = i
		}
	}
	return best
}

// HATESYSTEM_CalculateAll – všechny záznamy příšery c přepočte operací UTIL_Calculate(op, v).
func (world *World) HATESYSTEM_CalculateAll(character *Char, op, v int) {
	for _, hate := range world.HATESYSTEM_pPool {
		if hate.Who == character {
			hate.Value = UTIL_Calculate(op, hate.Value, v)
		}
	}
}

// ---------- napětí družiny (PLAYER_nHate) ----------

// PLAYER_InitializeHate – vynuluje napětí družiny.
func (world *World) PLAYER_InitializeHate() { world.PLAYER_nHate, world.PLAYER_nHateWaitFrame = 0, 0 }

// PLAYER_AddHate – zásah hráčovy strany: napětí +1 (max. 3), 20 ticků čekání.
func (world *World) PLAYER_AddHate() {
	if world.PLAYER_nHate <= 2 {
		world.PLAYER_nHate++
		world.PLAYER_nHateWaitFrame = 20
	}
}

// PLAYER_ProcessHate – po uplynutí čekání napětí klesá o 1 za tick.
func (world *World) PLAYER_ProcessHate() {
	switch {
	case world.PLAYER_nHate == 0:
	case world.PLAYER_nHateWaitFrame == 0:
		world.PLAYER_nHate--
	default:
		world.PLAYER_nHateWaitFrame--
	}
}

// PLAYER_IsHateOn – družina je napadena (napětí 3): společníci s „Auto Counterattack“ se brání.
func (world *World) PLAYER_IsHateOn() bool { return world.PLAYER_nHate == 3 }

// CHAR_GetSight – dohled v osmipixelech (atribut 29 + 61).
func (character *Char) CHAR_GetSight() int {
	return character.CHAR_GetAttr(AttrSight) + character.CHAR_GetAttr(61)
}

// HATESYSTEM_RemoveCharacterFrom – příšera who zapomene nenávist k whom (cíl utekl z dosahu).
func (world *World) HATESYSTEM_RemoveCharacterFrom(who, whom *Char) {
	if i := world.HATESYSTEM_Find(who, whom); i >= 0 {
		world.HATESYSTEM_RemoveSlot(i)
	}
}

// ---------- kostky, zapečetěné předměty a balíčky ----------

// STATUSDICE_Roll – hod kostkou statistik (třída, režim): STATUSDICE má po šesti řádcích (statistiky) pro režim
// 0 (nový žoldnéř), 1 (Dice of Chaos 812) a 2 (Dice 811 / požehnaný žoldnéř); sloupec = třída (u32):
// základ×10000 + stěny×100 + počet hodů.
func (world *World) STATUSDICE_Roll(class, mode int) ([6]int, bool) {
	var out [6]int
	statusDice := world.Res.Game.T("STATUSDICE")
	if class < 0 || class > 5 || mode < 0 || mode > 2 {
		return out, false
	}
	for k := 0; k < 6; k++ {
		v := statusDice.U32(mode*6+k, class*4)
		faces, n := v/100%100, v%100
		if faces <= 0 || n <= 0 {
			return out, false
		}
		s := 0
		for i := 0; i < n; i++ {
			s += MATH_GetRandom(1, faces)
		}
		out[k] = s + v/10000
	}
	return out, true
}

// RollDice – GAMESTATE_ProcessDice: spotřebuje kostku a hodí nové základní statistiky.
func (world *World) RollDice(character *Char, id int) ([6]int, string) {
	if world.INVEN_GetItemCount(id) <= 0 {
		return [6]int{}, world.textData(51)
	}
	mode := 2      // Dice 811 / požehnaný žoldnéř
	if id == 812 { // Dice of Chaos
		mode = 1
	}
	v, ok := world.STATUSDICE_Roll(character.Class, mode)
	if !ok {
		return v, "These dice cannot be used by this character."
	}
	world.INVEN_RemoveItemData(id, 1)
	world.playSE("UI_Item")
	return v, ""
}

// STATUSDICE_Apply – CHAR_SetStatBase pro všech šest statistik.
func (world *World) STATUSDICE_Apply(character *Char, v [6]int) {
	for i := 0; i < 6; i++ {
		character.stat[i] = v[i] + character.statMain[i]
	}
	character.CHAR_ResetAttrUpdatedAll()
}
