package game

import (
	"fmt"
	"image/color"
	"slices"

	"inotia3/res"
)

// Druhy postav (CHAR.field_7).
const (
	KindPlayer  = 0
	KindMonster = 1
	KindNPC     = 2
)

// Směry (CHAR.field_6): 0 dolů, 1 vlevo, 2 nahoru, 3 vpravo (podle CHAR_Move).
const (
	DirDown  = 0
	DirLeft  = 1
	DirUp    = 2
	DirRight = 3
)

// Akce (ANIMATIONDEFINE +0).
const (
	ActStand = 0
	ActWalk  = 1
)

// Sloty výbavy (ITEMCLASS +4 / CHARACTERCOSTUMEGROUP +0).
const (
	EquipWeapon  = 6
	EquipOffhand = 7
	NumEquip     = 12
)

const NumCostumeSlots = 20

// UTIL_GetDirectionFrame: směr -> posun animace (vlevo = zrcadlené vpravo).
var dirFrame = [4]int{0, 1, 2, 1}

// Char – postava (hráč, NPC, příšera); struktura CHAR (628 B).
type Char struct {
	Kind  int // KindPlayer/KindMonster/KindNPC
	Data  int // index v NPCINFO/MONDATA
	Class int // field_b: třída hráče (CHARCLASS), u NPC 2
	Level int

	X, Y   int // pozice v pixelech (střed postavy na mapě)
	PX, PY int // vykreslená pozice v předchozím ticku (pro plynulé vykreslení)
	// drawX, drawY – vykreslená pozice na konci ticku: dohání X, Y rychlostí postavy, takže krok po 8 px
	// v pomalejší chůzi (voda, zpomalení) se rozloží do plynulého pohybu
	drawX, drawY int
	drawOK       bool
	Dir          int
	Action       int
	Frame        int // field_1d9

	Equip [NumEquip]int // ID z ITEMDATA, -1 = nic
	// instance nasazených předmětů (kvalita, vlastnosti) – jen u hráče; nil = obyčejný kus
	equipItems [NumEquip]*Item

	// boj a statistiky
	HP, MP      int
	Exp         int
	StatPoints  int
	SkillPoints int
	SkillOpen   int    // CHAR field_24c: otevřené dovednosti (bit = SKILLTRAIN+8), 0xffff = všechny
	merc        bool   // vytvořený žoldnéř (Warrior Emblem)
	bossState   int    // CHARBOSS_GetBossState (sesílání; Silver Dragon 9 = poslední útok před smrtí)
	bossDelay   int    // field_251: kolik kol AI boss ještě nepoužije zvláštní dovednost (MONSKILLTYPE+3)
	bossKiller  *Char  // kdo bosse srazil (zkušenosti po posledním útoku Silver Dragona)
	bossSpirit  bool   // Dark Devil: v této levitaci už jednou ovládl člena družiny (112)
	uid         int    // jednoznačné číslo (tělo padlého, uložení)
	stat        [6]int // CHAR_GetStatBase + CHAR_GetStatMain (základ + přidělené body)
	statMain    [6]int // přidělené body (CHAR_SetStatMain), aby šly vrátit a kostky měnily jen základ
	autoStats   int    // kolik bodů StatMain už rozdal CHAR_InitializeFromLevel (úrovně při vzniku postavy)
	statBonus   [6]int // CHAR_GetStatBonus: trvalé bonusy z elixírů (Supreme Elixir)
	attr        [numAttrs]int
	attrOK      bool
	combat      combatState

	Skills      map[int]int // naučené dovednosti: akce → úroveň
	Shortcuts   [NumShortcuts]int
	buffs       []*buff
	stateList   []*CHARSTATE // CHAR +0x1ec: aktivní stavy
	onWater     bool         // field_1f5: postava je ve vodě (poloviční rychlost)
	stateFlags  uint32       // field_1e8: bity aktivních stavů
	controlTeam int          // strana před ovládnutím mysli (stav 11)
	skillCD     map[int]int  // akce → zbývající odpočet

	displayType int
	displayInfo int
	costume     [NumCostumeSlots]int
	costumeOK   bool

	defCache map[int]int
	world    *World

	// události a týmy
	Team      int      // field_211: 0 hráčova strana, 1 nepřítel, 2 neutrální NPC
	hidden    bool     // vytvořená, ale neumístěná postava (EVTSYSTEM_FindCharacter)
	removed   bool     // odstraněná z mapy
	event     bool     // vytvořená událostí
	path      [][2]int // cesta při chůzi v události (CHAR_SearchPathAsLocation), body v pixelech
	situation int      // CHAR_SetSituation: 4 = objevování, 5 = mizení
	sitTicks  int
	oneShot   bool  // akce z události: po dokončení zpět do stoje
	summoner  *Char // vyvolaná postava: kdo ji vyvolal
	evMarked  bool  // příkaz 53 události (pojmenovaná příšera scény: Candace, ogří elita, Faye)

	effects    []*EFFECT   // seznam efektů postavy (CHAR +0x1f0)
	dmgSlot    int         // field_216: střídání pozice čísel poškození
	hitFlash   bool        // field_24f bit0: zásah – jeden snímek zesvětlení
	controller *Char       // stav 12: kdo postavu ovládá (cíl typu 10)
	attrSet    map[int]int // CHAR_SetAttribute: dočasně nastavené atributy
	aiFlags    int         // field_24b: bity 0–3 používání dovedností, 4–7 automatický protiútok
	skillAI    map[int]int // field_7 akce: 0 nepoužívat, 1 normálně, 2 přednostně (AIConfig)
}

// Týmy (field_211).
const (
	TeamPlayer = 0
	TeamEnemy  = 1
	TeamNPC    = 2
)

// Situace (CHAR_SetSituation).
const (
	sitAppear = 4
	sitVanish = 5
)

// Hidden – postava není na mapě vidět.
func (character *Char) Hidden() bool { return character.hidden || character.removed }

// CHAR_IsAlpha – průhlednost při objevování/mizení (0–1); postava v úkrytu (stav 6) je průsvitná.
func (character *Char) CHAR_IsAlpha() float32 {
	switch character.situation {
	case sitAppear:
		return min(float32(character.sitTicks+1)/8, 1)
	case sitVanish:
		return max(1-float32(character.sitTicks)/8, 0)
	}
	if character.HasState(StateHiding) {
		return 0.5
	}
	return 1
}

// HiddenFromPlayer – nepřítel v úkrytu (StateHiding): hráč ho bez True Vision nevidí vůbec (originál ho kreslí
// průsvitně jako spojence – úprava portu), nekreslí se ani ukazatel života a panel cíle.
func (character *Char) HiddenFromPlayer() bool {
	main := character.world.PLAYER_pMainPlayer
	return character.HasState(StateHiding) && main != nil && character.CHAR_IsHostile(main) && !main.HasState(StateTrueVision)
}

// CHAR_MakeDisplayInfo
func (character *Char) CHAR_MakeDisplayInfo() {
	gameData := character.world.Res.Game
	switch character.Kind {
	case KindMonster:
		character.displayType = gameData.T("MONDATA").S8(character.Data, 23)
		character.displayInfo = gameData.T("MONDATA").U8(character.Data, 24)
	case KindNPC:
		character.displayType = gameData.T("NPCINFO").S8(character.Data, 3)
		character.displayInfo = gameData.T("NPCINFO").U8(character.Data, 4)
	default:
		character.displayType, character.displayInfo = 4, 0
	}
}

// Name – jméno postavy.
func (character *Char) Name() string {
	gameData := character.world.Res.Game
	switch character.Kind {
	case KindNPC:
		return res.CleanText(character.world.Res.Text.Get(gameData.T("NPCINFO").U16(character.Data, 0)))
	case KindMonster:
		return res.CleanText(character.world.Res.Text.Get(gameData.T("MONDATA").U16(character.Data, 0)))
	}
	return res.CleanText(character.world.Res.Text.Get(gameData.T("CHARCLASS").U16(character.Class, 0)))
}

// CHAR_GetAnimationType – druh animace postavy (ANIMATIONTYPE).
func (character *Char) CHAR_GetAnimationType() int {
	gameData := character.world.Res.Game
	switch character.Kind {
	case KindPlayer:
		return 0
	case KindMonster:
		return gameData.T("MONDATA").U16(character.Data, 25)
	case KindNPC:
		return gameData.T("NPCINFO").U16(character.Data, 5)
	}
	return -2
}

// CHAR_CheckCondition – platí podmínka z tabulky CONDITION?
func (character *Char) CHAR_CheckCondition(idx int) bool {
	gameData := character.world.Res.Game
	condition := gameData.T("CONDITION")
	typ := condition.S8(idx, 0)
	mask := uint32(condition.U32(idx, 1))
	items := gameData.T("ITEMDATA")
	switch typ {
	case 0:
		return true
	case 1:
		return mask>>uint(character.Class&31)&1 != 0
	case 2, 3:
		slot := EquipWeapon
		if typ == 3 {
			slot = EquipOffhand
		}
		if it := character.Equip[slot]; it >= 0 {
			return mask>>uint(items.U8(it, 2)&31)&1 != 0
		}
		if character.displayType == 4 && character.displayInfo >= 0 {
			off := 8
			if typ == 2 {
				off = 6
			}
			if v := gameData.T("CHARACTERCOSTUME").S16(character.displayInfo, off); v != -1 {
				return mask>>uint(items.U8(v, 2)&31)&1 != 0
			}
		}
		return mask == 0
	case 4: // stav postavy (bit field_1e8)
		return character.stateFlags>>(mask&31)&1 != 0
	}
	return false
}

// CHAR_FindAnimationDefine – první záznam ANIMATIONDEFINE pro akci, jehož podmínky platí.
func (character *Char) CHAR_FindAnimationDefine(action int) int {
	if d, ok := character.defCache[action]; ok {
		return d
	}
	gameData := character.world.Res.Game
	at := character.CHAR_GetAnimationType()
	types := gameData.T("ANIMATIONTYPE")
	animationDefine := gameData.T("ANIMATIONDEFINE")
	res := -2
	if at >= 0 && at < types.Count {
		first, n := types.U16(at, 0), types.U8(at, 2)
		for d := first; d < first+n; d++ {
			if animationDefine.U8(d, 0) != action {
				continue
			}
			ok := true
			for k := 0; k < 2 && ok; k++ {
				m := animationDefine.U16(d, 1+2*k)
				if m == 0 {
					continue
				}
				any := false
				for bit := 0; m != 0; bit, m = bit+1, m>>1 {
					if m&1 != 0 && character.CHAR_CheckCondition(bit) {
						any = true
						break
					}
				}
				ok = any
			}
			if ok {
				res = d
				break
			}
		}
	}
	character.defCache[action] = res
	return res
}

// CHAR_GetCostumePartsIndex – index dílu kostýmu pro vrstvu (s výpočtem CHAR_CalculateCostumePartsIndex).
func (character *Char) CHAR_GetCostumePartsIndex(slot int) int {
	if !character.costumeOK {
		for i := range character.costume {
			character.costume[i] = character.CHAR_CalculateCostumePartsIndex(i)
		}
		character.costumeOK = true
	}
	if slot < 0 || slot >= NumCostumeSlots {
		return -1
	}
	return character.costume[slot]
}

// CHAR_CalculateCostumePartsIndex – spočítá díl kostýmu podle výbavy a druhu postavy.
func (character *Char) CHAR_CalculateCostumePartsIndex(slot int) int {
	gameData := character.world.Res.Game
	info := character.displayInfo
	if info < 0 {
		return -1
	}
	switch character.displayType {
	case 1:
		return info
	case 3:
		monsterCostume := gameData.T("MONSTERCOSTUME")
		switch {
		case slot == 0:
			return monsterCostume.S8(info, 2)
		case slot == 1:
			return monsterCostume.S8(info, 1)
		case slot == 2:
			return monsterCostume.S8(info, 0)
		case slot == 3:
			if monsterCostume.S8(info, 2) != -1 {
				return 5
			}
			return -1
		case slot <= 10:
			return monsterCostume.S8(info, 1)
		}
		return -1
	}
	characterCostume := gameData.T("CHARACTERCOSTUME")
	items := gameData.T("ITEMDATA")
	groups := gameData.T("CHARACTERCOSTUMEGROUP")
	flags := characterCostume.U8(info, 0)
	const showHelmet = true // char+0x24E
	helmet := func() int {  // GetEquipItem(char, 0)
		return character.Equip[0]
	}
	generic := func() int {
		eq := groups.S8(slot, 0)
		if eq < 0 {
			return -1
		}
		mask := uint32(groups.U32(slot, 1))
		if eq < NumEquip && character.Equip[eq] >= 0 {
			it := character.Equip[eq]
			cls := items.U8(it, 2)
			if cls >= 32 || mask>>uint(cls)&1 == 0 {
				return -1
			}
			if slot == 1 {
				return items.U8(it, 14)
			}
			return items.U8(it, 13)
		}
		switch slot {
		case 2:
			if v := characterCostume.S8(info, 3); v != -1 {
				return v
			}
			return characterCostume.S8(info, 2)
		case 0, 1:
			v := characterCostume.S16(info, 4)
			if v == -1 {
				return 0
			}
			if slot == 1 {
				return items.U8(v, 14)
			}
			return items.U8(v, 13)
		}
		var v int
		switch eq {
		case 6:
			v = characterCostume.S16(info, 6)
		case 7:
			v = characterCostume.S16(info, 8)
		default:
			return -1
		}
		if v == -1 {
			return -1
		}
		cls := items.U8(v, 2)
		if cls >= 32 || mask>>uint(cls)&1 == 0 {
			return -1
		}
		return items.U8(v, 13)
	}
	switch slot {
	case 0, 1:
		if flags&2 != 0 {
			v := characterCostume.S16(info, 4)
			if v == -1 {
				return 0
			}
			if slot == 1 {
				return items.U8(v, 14)
			}
			return items.U8(v, 13)
		}
		return generic()
	case 2:
		hair := func() int {
			if v := characterCostume.S8(info, 3); v != -1 {
				return v
			}
			return characterCostume.S8(info, 2)
		}
		if flags&1 != 0 {
			return hair()
		}
		if !showHelmet {
			return characterCostume.S8(info, 2)
		}
		h := helmet()
		if h < 0 {
			return generic()
		}
		if items.S8(h, 16) == 1 {
			return hair()
		}
		return generic()
	case 3:
		if flags&1 != 0 || !showHelmet {
			return -1
		}
		h := helmet()
		if h < 0 || items.S8(h, 16) != 1 {
			return -1
		}
		return items.U8(h, 13)
	case 4, 13:
		if flags&1 != 0 || !showHelmet {
			return characterCostume.U8(info, 1)
		}
		h := helmet()
		if h >= 0 && items.S8(h, 16) == 2 {
			return -1
		}
		return characterCostume.U8(info, 1)
	}
	return generic()
}

// CHAR_GetAreaRect – kolizní obdélník postavy kolem bodu (x, y).
func (character *Char) CHAR_GetAreaRect(x, y int) Rect {
	gameData := character.world.Res.Game
	at := character.CHAR_GetAnimationType()
	if at < 0 || at >= gameData.T("ANIMATIONTYPE").Count {
		return Rect{x - 8, y - 8, x + 8, y + 8}
	}
	animationType := gameData.T("ANIMATIONTYPE")
	return Rect{x - animationType.S8(at, 5), y - animationType.S8(at, 7), x + animationType.S8(at, 6), y + animationType.S8(at, 8)}
}

// CHAR_GetPaletteID – globální index palety v balíku spritů (-1 = vlastní paleta).
func (character *Char) CHAR_GetPaletteID() int {
	gameData := character.world.Res.Game
	switch character.Kind {
	case KindMonster:
		return gameData.T("MONDATA").S16(character.Data, 29)
	case KindNPC:
		return gameData.T("NPCINFO").S16(character.Data, 7)
	}
	return -1
}

// ClassName – jméno třídy postavy (CHARCLASS+0).
func (character *Char) ClassName() string {
	if character.Kind == KindMonster || character.Class < 0 || character.Class > 5 {
		return ""
	}
	return res.CleanText(character.world.Res.Text.Get(character.world.Res.Game.T("CHARCLASS").U16(character.Class, 0)))
}

func spriteGroups() []string { return res.SpriteGroups }

func (character *Char) Dead() bool { return character.combat.dead || character.HP <= 0 } // padlá (ne jen mimo mapu)

// Alive – postava je na mapě a žije.
func (character *Char) Alive() bool {
	return !character.combat.dead && !character.removed && ((character.Kind == KindNPC && character.Team == TeamNPC) || character.HP > 0)
}

// Target vrátí aktuální cíl útoku.
func (character *Char) Target() *Char { return character.combat.target }

// CHAR_SetDirectionTo – CHAR_GetDirectionForCharacter.
func (character *Char) CHAR_SetDirectionTo(target *Char) {
	dx, dy := target.X-character.X, target.Y-character.Y
	if MATH_Abs(dx) > MATH_Abs(dy) {
		if dx < 0 {
			character.Dir = DirLeft
		} else {
			character.Dir = DirRight
		}
	} else if dy < 0 {
		character.Dir = DirUp
	} else {
		character.Dir = DirDown
	}
}

// CHAR_GetAnimationFrame – počet snímků animace aktuální akce.
func (character *Char) CHAR_GetAnimationFrame(action int) int {
	d := character.CHAR_FindAnimationDefine(action)
	if d < 0 {
		return 0
	}
	gameData := character.world.Res.Game
	animationDefine := gameData.T("ANIMATIONDEFINE")
	group := animationDefine.U8(d, 5)
	if group >= len(spriteGroups()) {
		return 0
	}
	pack, err := character.world.Res.Pack(spriteGroups()[group])
	if err != nil {
		return 0
	}
	anim, err := pack.Animation(animationDefine.U16(d, 6) + character.world.animDirOffset(d, character.Dir))
	if err != nil {
		return 0
	}
	return len(anim.Frames)
}

// CHAR_GetName – jméno postavy (se skrytými jmény NAMEHIDESYSTEM).
func (world *World) CHAR_GetName(character *Char) string {
	if character == nil {
		return ""
	}
	if character == world.PLAYER_pMainPlayer {
		return world.HeroName
	}
	if world.Events.NameHide[[2]int{character.Kind, character.Data}] {
		return "???"
	}
	return character.Name()
}

// CHAR_IsSpecialNPC – příběhová postava (ne žoldnéř), kterou nelze vyřadit.
func (world *World) CHAR_IsSpecialNPC(character *Char) bool {
	return character == world.PLAYER_pMainPlayer || character.Kind == KindNPC && !character.merc && !world.IsMercNPC(character.Data)
}

// CHAR_UpdateInfoState – stav značky nad NPC (nejvyšší z úkolů):
// 1 nic, 2 úkol rozběhnutý u tohoto NPC, 3 nový úkol k zadání, 4 rozhovor / předání předmětu
// pro úkol, 5 úkol k odevzdání.
func (world *World) CHAR_UpdateInfoState(npc *Char) int {
	if npc == nil || npc.Kind != KindNPC {
		return 0
	}
	return world.npcInfoState(npc.Data, npc.Team == TeamNPC)
}

// npcInfoState – CHAR_UpdateInfoState podle ID NPC (i pro NPC na jiné mapě); quests = počítat úkoly.
func (world *World) npcInfoState(data int, quests bool) int {
	st := 1
	if quests {
		table := world.qinfo()
		for q := 0; q < table.Count; q++ {
			if world.QUESTSYSTEM_GetState(q) == QuestDone {
				continue
			}
			v := world.CHARSYSTEM_GetInfoStateFromQuest(data, q)
			st = max(st, v)
			if v == 5 {
				return 5
			}
		}
	}
	if world.EVTSYSTEM_GetTalkEvent(data) >= 0 || slices.ContainsFunc(world.QUESTSYSTEM_pPool, func(progress *QuestProg) bool {
		return world.QUESTSYSTEM_GetUseItemCompleteIndex(progress, data) >= 0 // NPC, na kterém se použije předmět úkolu
	}) {
		st = max(st, 4)
	}
	return st
}

// charInfoAnim – animace značky nad NPC (g_51fc52) pro stavy 2–5.
var charInfoAnim = [4]int{1548, 1546, 1556, 1547}

// CHAR_GetFeatureBlock – pohyb, který by zvětšil překryv s objektem mapy, je zakázán.
func (world *World) CHAR_GetFeatureBlock(character *Char, nx, ny int) bool {
	a, b := character.CHAR_GetAreaRect(character.X, character.Y), character.CHAR_GetAreaRect(nx, ny)
	mapFeatureInfo := world.Res.Game.T("MAPFEATUREINFO")
	for _, feature := range world.Map.Features[0] {
		rect := Rect{feature.X - mapFeatureInfo.S8(feature.ID, 0), feature.Y - mapFeatureInfo.S8(feature.ID, 2), feature.X + mapFeatureInfo.S8(feature.ID, 1), feature.Y + mapFeatureInfo.S8(feature.ID, 3)}
		if a.UTIL_GetIntersectionArea(rect) < b.UTIL_GetIntersectionArea(rect) {
			return true
		}
	}
	return false
}

// CHAR_Move – posune postavu. Vrací 0 = pohnula se, 1 = zeď/objekt, 2 = postava, 3 = nemůže se hýbat.
// test=true: jen zkouška (pozice se změní, ale volající ji vrací zpět; bez posunu kamery).
func (world *World) CHAR_Move(character *Char, dir, speed int, test bool) int {
	nx, ny := character.X, character.Y
	switch dir {
	case DirDown:
		ny += speed
	case DirLeft:
		nx -= speed
	case DirUp:
		ny -= speed
	case DirRight:
		nx += speed
	}
	if world.MAP_IsBlockingByPixel(nx, ny) || world.CHAR_GetFeatureBlock(character, nx, ny) {
		return 1
	}
	if blocker := world.CHARSYSTEM_GetCharacterBlock(character, nx, ny); blocker != nil {
		// CHAR_Move (mimo události): ovládaná postava narazí do člena družiny – ten uhne (CHAR_StepAside)
		// a ona jde dál (krátce se překryjí). Originál ji zablokuje, když člen uhnout nemůže (dveře, úzká
		// chodba); na přání hráče společník nikdy neblokuje – projde se skrz něj.
		if test || character != world.PLAYER_pActivePlayer || world.EVTSYSTEM_IsActive() || !world.inParty(blocker) {
			return 2
		}
		// stojí a ještě se nepřekrývají: uhne; když už jde (uhýbá, vrací se), nebo se s ní postava už překrývá
		// (prochází skrz), jen se projde – jinak by ho každý další krok postrčil dál
		overlap := character.CHAR_GetAreaRect(character.X, character.Y).UTIL_GetIntersectionArea(blocker.CHAR_GetAreaRect(blocker.X, blocker.Y)) > 0
		if len(blocker.path) == 0 && !overlap {
			world.CHAR_StepAside(blocker, dir)
		}
	}
	character.X, character.Y = nx, ny
	if !test && character == world.PLAYER_pActivePlayer {
		world.MAP_SetFocus(nx, ny)
	}
	return 0
}

// CHAR_StepAside – člen družiny uhne z cesty postavě jdoucí směrem dir: zkusí kolmo vpravo, pak vlevo
// (směr + 1, směr + 3, jako originál), o dvojnásobek své rychlosti (atribut 37), a vydá se tam po cestě
// (CHAR_SearchPathAsLocationAndNotify). Když jsou po stranách zdi (dveře), prohodí se s postavou (za ni),
// nebo ustoupí dopředu. Jen na blízké místo s přímou cestou (nejvýš 2 dlaždice) – dlouhá oklika by ho
// odvedla pryč (pak by se k hráči přenesl). false = nikam nemůže.
func (world *World) CHAR_StepAside(character *Char, dir int) bool {
	dist := max(character.CHAR_GetAttr(AttrMoveSpeed), 1) * 2
	for i, side := range [4]int{(dir + 1) % 4, (dir + 3) % 4, (dir + 2) % 4, dir} {
		if i >= 2 {
			dist = 16 // dopředu nebo za postavu o celou dlaždici, aby jí uhnul z cesty
		}
		tx, ty := character.X, character.Y
		switch side {
		case DirDown:
			ty += dist
		case DirLeft:
			tx -= dist
		case DirUp:
			ty -= dist
		case DirRight:
			tx += dist
		}
		if world.MAP_IsBlockingByPixel(tx, ty) || world.CHAR_GetFeatureBlock(character, tx, ty) {
			continue
		}
		if world.findPath(character, tx, ty) {
			if len(character.path) > 2 { // oklika přes jiné dlaždice
				character.path = nil
				continue
			}
			character.combat.target = nil
			character.Action, character.Frame = ActWalk, 0
			return true
		}
	}
	return false
}

// CHAR_MoveAsBlock – při nárazu zkusí obejít překážku do strany (max 4 kroky).
func (world *World) CHAR_MoveAsBlock(character *Char) bool {
	dir := character.Dir
	side := [2]int{(dir + 1) % 4, (dir + 3) % 4}
	x0, y0 := character.X, character.Y
	for _, s := range side {
		character.X, character.Y = x0, y0
		for i := 0; i < 4; i++ {
			if world.CHAR_Move(character, s, moveSpeed, true) != 0 {
				break
			}
			sx, sy := character.X, character.Y
			if world.CHAR_Move(character, dir, moveSpeed, true) == 0 {
				character.X, character.Y = x0, y0
				character.Dir = s
				return world.CHAR_Move(character, s, moveSpeed, false) == 0
			}
			character.X, character.Y = sx, sy
		}
	}
	character.X, character.Y = x0, y0
	return false
}

// CHAR_GetDirectionForCharacter – směr k jiné postavě.
func CHAR_GetDirectionForCharacter(actor, other *Char) int {
	dx, dy := other.X-actor.X, other.Y-actor.Y
	if MATH_Abs(dx) > MATH_Abs(dy) {
		if dx < 0 {
			return DirLeft
		}
		return DirRight
	}
	if dy < 0 {
		return DirUp
	}
	return DirDown
}

// CHAR_GetAreaType – CHAR_SetAreaType/CHAR_GetAreaType: u postav kreslených jedním spritem
// (typ zobrazení 0) řádek ANIMATIONAREA s animací postavy, jinak typ animace (ANIMATIONTYPE).
func (character *Char) CHAR_GetAreaType() int {
	at := character.CHAR_GetAnimationType()
	if character.displayType != 0 {
		return at
	}
	animationArea := character.world.Res.Game.T("ANIMATIONAREA")
	for i := 0; i < animationArea.Count; i++ {
		if animationArea.U16(i, 0) == at {
			return i
		}
	}
	return -2
}

// CHAR_GetFaceOffset – posun hlavy od nohou (pro ukazatele a efekty u hlavy).
func (character *Char) CHAR_GetFaceOffset() (int, int) {
	a := character.CHAR_GetAreaType()
	if a < 0 {
		return 0, 10
	}
	gameData := character.world.Res.Game
	if character.displayType == 0 {
		animationArea := gameData.T("ANIMATIONAREA")
		if a >= animationArea.Count {
			return 0, 10
		}
		return animationArea.U8(a, 2), animationArea.U8(a, 3)
	}
	animationType := gameData.T("ANIMATIONTYPE")
	if a >= animationType.Count {
		return 0, 10
	}
	return animationType.U8(a, 3), animationType.U8(a, 4)
}

// CHAR_GetTargetColor – barva jména cíle podle rozdílu úrovní d = cíl − hráč: nad 7 fialová, nad 4
// červená, nad 1 oranžová, od −1 bílá, od −4 zelená, od −7 modrá, jinak šedá (téměř bez zkušeností).
func CHAR_GetTargetColor(player, target *Char) color.RGBA {
	if player == nil || target == nil {
		return color.RGBA{255, 255, 255, 255}
	}
	switch d := target.Level - player.Level; {
	case d > 7:
		return color.RGBA{168, 0, 255, 255}
	case d > 4:
		return color.RGBA{255, 0, 0, 255}
	case d > 1:
		return color.RGBA{255, 198, 0, 255}
	case d >= -1:
		return color.RGBA{255, 255, 255, 255}
	case d >= -4:
		return color.RGBA{0, 255, 102, 255}
	case d >= -7:
		return color.RGBA{0, 168, 255, 255}
	}
	return color.RGBA{128, 128, 128, 255}
}

// dirDelta – jednotkový posun pro směr (0 dolů, 1 vlevo, 2 nahoru, 3 vpravo).
func dirDelta(dir int) (int, int) {
	switch dir {
	case DirDown:
		return 0, 1
	case DirLeft:
		return -1, 0
	case DirUp:
		return 0, -1
	case DirRight:
		return 1, 0
	}
	return 0, 0
}

// animDirOffset – posun animace podle směru (UTIL_GetDirectionFrame). Akce, které mají v datech jen jednu
// animaci (padnutí ActDead u NPC jako Kundin: hned za ní začíná animace jiné akce), se kreslí bez posunu –
// jinak by se vzal cizí snímek (ležící Kundin otočený doleva byl jen hlava).
func (world *World) animDirOffset(d, dir int) int {
	off := dirFrame[dir&3]
	if off == 0 {
		return 0
	}
	if world.animStarts == nil {
		world.animStarts = map[[2]int]bool{}
		animationDefine := world.Res.Game.T("ANIMATIONDEFINE")
		for i := 0; i < animationDefine.Count; i++ {
			world.animStarts[[2]int{animationDefine.U8(i, 5), animationDefine.U16(i, 6)}] = true
		}
	}
	animationDefine := world.Res.Game.T("ANIMATIONDEFINE")
	group, base := animationDefine.U8(d, 5), animationDefine.U16(d, 6)
	for k := 1; k <= off; k++ {
		if world.animStarts[[2]int{group, base + k}] {
			return 0
		}
	}
	return off
}

// CHARSYSTEM_GetDefaultAttributeValue – výchozí hodnota atributu podle druhu postavy (ATTRINIT: atribut, maska druhů, hodnota).
func (character *Char) CHARSYSTEM_GetDefaultAttributeValue(id int) int {
	attrInit := character.world.Res.Game.T("ATTRINIT")
	mask := 1 << uint(character.Kind)
	for i := 0; i < attrInit.Count; i++ {
		if attrInit.U8(i, 0) == id && attrInit.U8(i, 1)&mask != 0 {
			return attrInit.S16(i, 2)
		}
	}
	return 0
}

func newChar(world *World, kind, data int) *Char {
	character := &Char{Kind: kind, Data: data, world: world, Level: 1, defCache: map[int]int{},
		Skills: map[int]int{}, skillCD: map[int]int{}, SkillOpen: SkillOpenAll}
	for i := range character.Equip {
		character.Equip[i] = -1
	}
	for i := range character.Shortcuts {
		character.Shortcuts[i] = -1
	}
	character.combat.pendingSkill, character.combat.skill = -1, -1
	character.CHAR_SetSkillUsage(1) // CHAR_Initialize: dovednosti ano, automatický protiútok ne
	character.CHAR_SetAutoAttack(0)
	switch kind {
	case KindMonster:
		character.Team = TeamEnemy
	case KindNPC:
		character.Team = TeamNPC
	}
	character.CHAR_MakeDisplayInfo()
	return character
}

// NewPlayer – vytvoří hrdinu třídy (CHARSYSTEM_Produce(0, třída)) se startovní zbraní z CHARCLASS+12.
func (world *World) NewPlayer(class int) *Char {
	character := newChar(world, KindPlayer, 0)
	character.Class = class
	gameData := world.Res.Game
	for i := 0; i < 6; i++ {
		character.stat[i] = gameData.T("CHARCLASS").U8(class, 4+i)
	}
	if item := gameData.T("CHARCLASS").U16(class, 12); item > 0 {
		character.SetEquip(item)
	}
	// CHARSYSTEM_Produce(0): CHAR_OpenAllSkill a CHAR_LearnAction(CHARCLASS+14, 1) – první dovednost třídy
	// je hned naučená (a na liště), bodů je 0 (celkem bodů = úroveň, jako po CHAR_InitializeSkill)
	if act := gameData.T("CHARCLASS").U8(class, 14); act > 0 {
		character.Skills[act] = 1
		character.CHAR_AddShortcut(act)
	}
	character.HP, character.MP = character.CHAR_GetAttr(AttrMaxHP), character.CHAR_GetAttr(AttrMaxMP)
	return character
}

// NewMonster – CHARSYSTEM_Produce(1, id): úroveň z MONDATA+2 (CHARSYSTEM_GetMonsterLevel).
func (world *World) NewMonster(id int) *Char {
	character := newChar(world, KindMonster, id)
	monData := world.Res.Game.T("MONDATA")
	character.Level = max(monData.U8(id, 2), 1)
	// dovednosti příšery (MONDATA+28 → MONSKILLTYPE → MONSKILL)
	if k := monData.S8(id, 28); k >= 0 {
		monSkillType, monSkill := world.Res.Game.T("MONSKILLTYPE"), world.Res.Game.T("MONSKILL")
		if k < monSkillType.Count {
			for j := monSkillType.U16(k, 0); j < monSkillType.U16(k, 0)+monSkillType.U8(k, 2) && j < monSkill.Count; j++ {
				character.Skills[monSkill.U8(j, 0)] = max(monSkill.U8(j, 1), 1)
			}
			character.bossDelay = monSkillType.U8(k, 3) // CHARBOSS_LearnAction: field_251
		}
	}
	// port (přání hráče): hadi a trnité úponky otráví – Poisoning jako Aela's Snake (akce 151); v datech jed nemají
	if lvl, ok := map[int]int{39: 1, 41: 2, 157: 1, 158: 1, 211: 2, 260: 2, 394: 3}[id]; ok {
		character.Skills[151] = lvl
	}
	character.HP = character.CHAR_GetAttr(AttrMaxHP)
	return character
}

// NewNPC – CHARSYSTEM_Produce(2, id) + CHARSYSTEM_ApplyNPCInfo.
func (world *World) NewNPC(id int) *Char {
	character := newChar(world, KindNPC, id)
	character.Class = 2
	character.CHARSYSTEM_ApplyNPCInfo()
	character.CHAR_ResetAttrUpdatedAll()
	character.HP, character.MP = max(character.CHAR_GetAttr(AttrMaxHP), 1), character.CHAR_GetAttr(AttrMaxMP)
	return character
}

// CHARSYSTEM_ApplyNPCInfo – tabulka NPCABILITY (6 B: u16 NPC, typ, parametr, u16 hodnota).
// Typ 0 = třída a úroveň (CHAR_SetLevel z úrovně 1 → úroveň − 1 bodů), 1 = statistika, 2 = výbava do slotu,
// 3 = otevřená dovednost (s úrovní > 0 i naučená a na liště).
func (character *Char) CHARSYSTEM_ApplyNPCInfo() {
	npcAbility := character.world.Res.Game.T("NPCABILITY")
	actData := character.world.Res.Game.T("ACTDATA")
	lvl := 1
	// CHAR_Initialize: úroveň 1, CHAR_CloseAllSkill – NPC má otevřené jen dovednosti z NPCABILITY
	character.Level, character.SkillOpen = 1, 0
	defer func() {
		// CHAR_SetLevel(úroveň) z úrovně 1: bodů dovedností o jeden méně, než je úroveň
		character.CHAR_SetLevel(lvl)
	}()
	for i := 0; i < npcAbility.Count; i++ {
		if npcAbility.U16(i, 0) != character.Data {
			continue
		}
		param, val := npcAbility.U8(i, 3), npcAbility.U16(i, 4)
		switch npcAbility.U8(i, 2) {
		case 0:
			character.Class, lvl = param, max(val, 1)
		case 1: // statistika
			if param < 6 { // CHAR_SetStatBase
				character.stat[param] = val + character.statMain[param]
			}
		case 2:
			character.EquipSlot(param, val)
		case 3: // dovednost: CHAR_SetSkillOpenOn(SKILLTRAIN+8 řádku ACTDATA+0x16), úroveň > 0 → CHAR_LearnAction
			if param >= actData.Count {
				continue
			}
			if tr := actData.S8(param, 0x16); tr >= 0 {
				if slot := character.world.Res.Game.T("SKILLTRAIN").U8(tr, 8); slot < 16 {
					character.SkillOpen |= 1 << slot
				}
			}
			if val > 0 {
				character.Skills[param] = val
				character.CHAR_AddShortcut(param) // CHAR_AddAction → CHAR_AddShortcut (aktivní dovednost)
			}
		}
	}
}

// CHARSYSTEM_Die – zkušenosti (PARTY_AddExperience), uvolnění generátoru.
func (world *World) CHARSYSTEM_Die(target, killer *Char) {
	if target.Kind == KindMonster && CHARBOSS_IsBoss(target.Data) != "" && !world.CHARBOSS_SetBossDying(target, killer) {
		return // Silver Dragon ještě vychrlí poslední útok
	}
	if !target.combat.dead {
		world.countKill(target)
	}
	target.HP = 0
	target.combat.dead = true
	target.combat.attacking = false
	target.combat.target = nil
	target.Action, target.Frame = ActDead, 0
	if target.Kind == KindMonster && target.Data == 313 { // God of Darkness padl: družině zmizí jed a ostatní efekty (port)
		for _, member := range append([]*Char{world.PLAYER_pActivePlayer}, world.PARTY_pChar...) {
			if member != nil && member.Alive() {
				member.buffs = nil
				world.CHAR_RemoveStateAll(member)
				member.CHAR_ResetAttrUpdatedAll()
			}
		}
	}
	defer func() {
		// CHARSYSTEM_Die: úkoly a události reagují na smrt postavy
		if target.Kind == KindMonster {
			world.QUESTSYSTEM_OnEvent(1, target.Data, target.X, target.Y)
		}
		world.Events.objType, world.Events.objID = target.Kind, target.Data
		world.EVTSYSTEM_DoCheckAllEvent(TrigDie)
	}()
	if target.Kind != KindMonster || target.Team != TeamEnemy {
		member := world.inParty(target) || target == world.PLAYER_pActivePlayer
		switch {
		case target.Team == TeamPlayer && world.PARTY_IsWipeout():
			world.SOUNDSYSTEM_Play(61) // Common_GameOver
			world.Stats.GameOvers++
		case member:
			world.CHAR_RemoveStateAll(target)
			if target == world.PLAYER_pActivePlayer && !world.PARTY_SetNextActivePlayer() && !world.mercBlock {
				world.PARTY_SetNextActivePlayerAnyway()
			}
		}
		return
	}
	world.SOUNDSYSTEM_Play(world.Res.Game.T("MONDATA").S16(target.Data, 35))
	for _, character := range world.CHARSYSTEM_pPool {
		if character.combat.target == target {
			character.combat.target = nil
		}
	}
	// CHARSYSTEM_Die: kořist jen na mapách bez MAPINFO+2 bit1 a od příšer bez MONDATA+27 bit4
	if world.Res.Game.T("MAPINFO").U8(world.MAP_nID, 2)&2 == 0 && world.Res.Game.T("MONDATA").U8(target.Data, 27)&0x10 == 0 {
		world.CHARSYSTEM_DropItem(target)
	}
	if player := world.PLAYER_pActivePlayer; player != nil && target.Data != 462 { // příšera 462 nedává zkušenosti
		gameData := world.Res.Game
		ex := 11
		if gameData.T("MONDATA").U8(target.Data, 3) > 0 {
			ex = 12
		}
		exp := world.express(ex, target.CHAR_GetAttr(AttrDamage), target.CHAR_GetAttr(AttrMaxHP))
		// PARTY_AddExp: ×(120 − 21*velikost družiny)/100, každý živý člen podle rozdílu úrovní
		members := world.PartyMembers()
		exp = (120 - 21*len(members)) * exp / 100
		for _, member := range members {
			if !member.Alive() || (member.Kind == KindNPC && member != world.PLAYER_pMainPlayer && member.Data == 283) {
				continue
			}
			v := (target.Level - member.Level + 10) * exp / 10
			if a := member.CHAR_GetAttr(86); a > 0 {
				v = (a + 100) * v / 100
			}
			v = v * Difficulties[world.Difficulty].Exp / 100
			if world.CheatExp {
				v *= 3
			}
			if v > 0 && member.CHAR_AddExperience(v) > 0 {
				world.SOUNDSYSTEM_Play(62)
				if member == world.PLAYER_pMainPlayer {
					world.Say(fmt.Sprintf("Level up! Level %d", member.Level))
				}
			}
		}
	}
}

// ---------- postavy v událostech ----------

// CHARSYSTEM_Find – postava na mapě (druh, ID); u hrdiny 0 = hrdina, 1/2 = hlavní postava.
func (world *World) CHARSYSTEM_Find(o, id int) *Char {
	if o == ObjHero {
		if id == 0 {
			return world.PLAYER_pMainPlayer
		}
		return world.PLAYER_pActivePlayer
	}
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == o && character.Data == id && !character.removed {
			return character
		}
	}
	return nil
}

// CHARSYSTEM_Add – postava se stane součástí mapy (pokud ještě není).
func (world *World) CHARSYSTEM_Add(character *Char) {
	if character == nil {
		return
	}
	character.removed = false
	for _, other := range world.CHARSYSTEM_pPool {
		if other == character {
			return
		}
	}
	world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, character)
}

// CHARSYSTEM_IsInPool – je postava na aktuální mapě?
func (world *World) CHARSYSTEM_IsInPool(character *Char) bool {
	for _, other := range world.CHARSYSTEM_pPool {
		if other == character {
			return true
		}
	}
	return false
}

// CHARSYSTEM_Remove – odstraní postavu z mapy.
func (world *World) CHARSYSTEM_Remove(character *Char) {
	if character == nil {
		return
	}
	character.removed = true
	character.path = nil
	keep := world.CHARSYSTEM_pPool[:0]
	for _, other := range world.CHARSYSTEM_pPool {
		if other != character {
			keep = append(keep, other)
		}
		if other.combat.target == character {
			other.combat.target = nil
		}
	}
	world.CHARSYSTEM_pPool = keep
	if world.camChar == character {
		world.camChar = nil
	}
}

// CHARSYSTEM_FindPortrait – řádek tabulky PORTRAIT pro postavu (−1 = bez portrétu).
func (world *World) CHARSYSTEM_FindPortrait(character *Char) int {
	if character == nil {
		return -1
	}
	o, id := character.Kind, character.Data
	if character == world.PLAYER_pMainPlayer {
		o, id = ObjHero, 0
	}
	return world.CHARSYSTEM_FindPortraitByID(o, id)
}

// CHARSYSTEM_FindPortraitByID – řádek PORTRAIT podle druhu a ID postavy (příkaz události 71).
func (world *World) CHARSYSTEM_FindPortraitByID(o, id int) int {
	portrait := world.Res.Game.T("PORTRAIT")
	for i := 0; i < portrait.Count; i++ {
		if portrait.U8(i, 0) == o && portrait.U16(i, 1) == id {
			return i
		}
	}
	return -1
}

// dropRow – řádek DROPINFO podle druhu příšery (CHARSYSTEM_DropItem).
func (world *World) dropRow(monster *Char) int {
	switch monster.Data {
	case 0x101:
		return 3
	case 0x102:
		return 5
	case 0x103:
		return 6
	}
	monData := world.Res.Game.T("MONDATA")
	switch monData.U8(monster.Data, 3) {
	case 1:
		return 1
	case 2:
		if monData.S8(monster.Data, 32) >= 0 {
			return 8
		}
		return 2
	case 3:
		return 9
	case 4:
		return 10
	case 5:
		return 11
	}
	return 0
}

// CHARSYSTEM_DropItem – kořist po zabití příšery. DROPINFO (13 B): pět šancí
// v desetitisícinách (peníze, výbava, různé, unikát, pevná kořist), +10 první řádek DROPMISC, +12 počet.
func (world *World) CHARSYSTEM_DropItem(monster *Char) {
	dropInfo := world.Res.Game.T("DROPINFO")
	row := world.dropRow(monster)
	typ := world.Res.Game.T("MONDATA").U8(monster.Data, 3)
	chance := 0
	if player := world.PLAYER_pActivePlayer; player != nil {
		chance = player.CHAR_GetAttr(AttrItemChance) // PARTY_GetItemChance
	}
	n := 0
	for i := 0; i < 5; i++ {
		if i == 0 && typ >= 3 && typ <= 5 {
			continue
		}
		c := dropInfo.U16(row, 2*i)
		switch diff := Difficulties[world.Difficulty]; i { // obtížnost (port)
		case 1, 2, 4:
			c = c * diff.Drop / 100
		case 3:
			c = c * diff.Unique / 100
		}
		if world.CheatDrops {
			c *= 5
		}
		if c == 0 || (chance+1000)*c/1000 <= MATH_GetRandom(1, 9999) {
			continue
		}
		var item *Item
		switch i {
		case 0:
			item = world.ITEMSYSTEM_MakeMoney(world.MONSYSTEM_GetMoney(monster) * Difficulties[world.Difficulty].Money / 100)
		case 1:
			item = world.ITEMSYSTEM_MakeEquip(monster.Level)
			world.ITEMSYSTEM_ApplyGrade(item, 0)
			if item != nil && MATH_GetRandom(0, 99) <= 19 { // ITEMSYSTEM_ApplyBroken
				item.Broken = true
			}
		case 2:
			item = world.ITEMSYSTEM_MakeMisc(row, monster.Level)
		case 3:
			item = world.ITEMSYSTEM_MakeUnique(monster.Level)
		case 4:
			item = world.ITEMSYSTEM_MakeFixedItem(monster.Data)
		}
		if item != nil {
			// více předmětů z jedné příšery trochu rozprostřeme, ať jsou vidět
			off := [][2]int{{0, 0}, {8, 4}, {-8, 4}, {6, -6}, {-6, -6}}[n%5]
			world.MAPITEMSYSTEM_Add(item, monster.X+off[0], monster.Y+off[1])
			n++
		}
	}
	if MAPSYSTEM_IsDifficulty(world.MAP_nID) { // CHARSYSTEM_DropItemInMine
		chance := world.express(28, monster.Level, world.MINELEVEL_nGrade)
		if world.CheatDrops {
			chance *= 5
		}
		if chance > MATH_GetRandom(1, 99) {
			id := -1
			switch r := MATH_GetRandom(0, 100); {
			case r <= 49:
				id = 645
			case r <= 64:
				id = 861
			case r <= 79:
				id = 862
			case r <= 94:
				id = 863
			}
			if id >= 0 {
				world.MAPITEMSYSTEM_Add(world.ITEMSYSTEM_CreateItem(id), monster.X, monster.Y-6)
			}
		}
	}
}

// CHARSYSTEM_CreateSkillOpen – dovednosti s SKILLTRAIN+6 ≠ 0 se náhodně otevřou.
func (world *World) CHARSYSTEM_CreateSkillOpen(character *Char) {
	k := 100/MATH_GetRandom(2, 10) + 1
	v := k
	skillTrain := world.Res.Game.T("SKILLTRAIN")
	character.SkillOpen = SkillOpenAll
	for slot := 0; slot < 16; slot++ {
		tr := world.ACTSYSTEM_FindTrainID(character.Class, slot)
		if tr < 0 || skillTrain.U8(tr, 6) == 0 {
			continue
		}
		if v > MATH_GetRandom(1, 99) {
			character.SkillOpen |= 1 << slot
			if v < k {
				v = 0
			} else {
				v -= k
			}
		} else {
			character.SkillOpen &^= 1 << slot
			v += k
		}
	}
}

// CHARSYSTEM_Revive – oživení u hlavní postavy s pct % HP/MP.
func (world *World) CHARSYSTEM_Revive(character *Char, pct int) {
	x, y := character.X, character.Y
	if player := world.PLAYER_pActivePlayer; player != nil && player != character {
		x, y = player.X, player.Y
	}
	character.combat = combatState{pendingSkill: -1, skill: -1}
	character.buffs = nil
	world.CHAR_RemoveStateAll(character)
	character.CHAR_ResetAttrUpdatedAll()
	character.X, character.Y, character.PX, character.PY = x, y, x, y
	character.HP = max(character.CHAR_GetAttr(AttrMaxHP)*pct/100, 1)
	character.MP = character.CHAR_GetAttr(AttrMaxMP) * pct / 100
	character.Action, character.Frame = ActStand, 0
	character.removed, character.hidden = false, false
	character.situation, character.sitTicks = 0, 0
	world.CHARSYSTEM_Add(character)
	world.CHAR_AddActEffect(character, character, 43)
}

// CHARSYSTEM_ProduceRandomBoss – vytvoří náhodného bosse (příkaz události 70; MONDATA+27 bit6,
// stupeň +32 ≤ obtížnost) na pozici.
func (world *World) CHARSYSTEM_ProduceRandomBoss(x, y int) *Char {
	monData := world.Res.Game.T("MONDATA")
	var c []int
	for i := 0; i < monData.Count; i++ {
		if monData.U8(i, 27)&64 != 0 && monData.S8(i, 32) >= 0 && monData.S8(i, 32) <= world.MINELEVEL_nGrade {
			c = append(c, i)
		}
	}
	if len(c) == 0 {
		return nil
	}
	monster := world.NewMonster(c[MATH_GetRandom(0, len(c)-1)])
	monster.X, monster.Y, monster.PX, monster.PY = x, y, x, y
	monster.combat.homeX, monster.combat.homeY = x, y
	world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, monster)
	return monster
}

// CHARSYSTEM_GetInfoStateFromQuest – 3 = NPC má úkol k zadání, 5 = k odevzdání.
func (world *World) CHARSYSTEM_GetInfoStateFromQuest(npc, q int) int {
	table := world.qinfo()
	switch world.QUESTSYSTEM_GetState(q) {
	case QuestNone:
		if table.S16(q, 4) == npc && world.QUESTSYSTEM_IsReadyToBegin(q) {
			return 3
		}
	case QuestActive:
		if table.S16(q, 6) == npc {
			return 2
		}
	case QuestReady:
		if table.S16(q, 6) == npc {
			return 5
		}
	}
	return 1
}

// dropChest – CHARSYSTEM_DropItem pro truhlu (NPC 0xA0): řádek DROPINFO 4, úroveň mapy.
func (world *World) dropChest(character *Char) {
	dropInfo := world.Res.Game.T("DROPINFO")
	lvl := max(character.Level, 1)
	for i := 0; i < 5; i++ {
		ch := dropInfo.U16(4, 2*i)
		if ch == 0 || ch <= MATH_GetRandom(1, 9999) {
			continue
		}
		var item *Item
		switch i {
		case 0:
			item = world.ITEMSYSTEM_MakeMoney(MATH_GetRandom(50, 100) * world.express(16, lvl) / 100)
		case 1:
			item = world.ITEMSYSTEM_MakeEquip(lvl)
			world.ITEMSYSTEM_ApplyGrade(item, 0)
		case 2:
			item = world.ITEMSYSTEM_MakeMisc(4, lvl)
		case 3:
			item = world.ITEMSYSTEM_MakeUnique(lvl)
		}
		if item != nil {
			world.MAPITEMSYSTEM_Add(item, character.X+MATH_GetRandom(-8, 8), character.Y+MATH_GetRandom(-4, 8))
		}
	}
}

// CHARSYSTEM_GetCharacterBlock – postava, která stojí v cestě.
func (world *World) CHARSYSTEM_GetCharacterBlock(character *Char, nx, ny int) *Char {
	a, b := character.CHAR_GetAreaRect(character.X, character.Y), character.CHAR_GetAreaRect(nx, ny)
	for _, other := range world.CHARSYSTEM_pPool {
		if other == character || other.combat.dead {
			continue
		}
		rect := other.CHAR_GetAreaRect(other.X, other.Y)
		if a.UTIL_GetIntersectionArea(rect) < b.UTIL_GetIntersectionArea(rect) {
			return other
		}
	}
	return nil
}

// CHARSYSTEM_Process – odstraní postavy, které zmizely (situace 5).
func (world *World) CHARSYSTEM_Process() {
	if world.Tick > world.CHECKTIME_nLifeTick { // CHECKTIME_nLifeTick: každé 2 s
		world.CHECKTIME_nLifeTick = world.Tick + 30
		world.HATESYSTEM_Process()
	}
	world.PLAYER_ProcessHate()
	keep := world.CHARSYSTEM_pPool[:0]
	for _, character := range world.CHARSYSTEM_pPool {
		if character.removed {
			world.HATESYSTEM_RemoveCharacter(character)
			if world.camChar == character {
				world.camChar = nil
			}
			continue
		}
		keep = append(keep, character)
	}
	world.CHARSYSTEM_pPool = keep
}

// CHAR_GetPortraitIcon – ikona postavy v družině (PORTRAIT+3, výřez 40×45 ve skillicon.png).
// Žoldnéř bez vlastního portrétu dostane ikonu své třídy (řádky s PORTRAIT+7 = třída).
func (world *World) CHAR_GetPortraitIcon(character *Char) int {
	portrait := world.Res.Game.T("PORTRAIT")
	if row := world.CHARSYSTEM_FindPortrait(character); row >= 0 {
		if icon := portrait.U8(row, 3); icon != 0xff {
			return icon
		}
		return -1
	}
	if character == nil || !character.merc {
		return -1
	}
	for i := 0; i < portrait.Count; i++ {
		if portrait.U8(i, 6) == 0xff && portrait.U8(i, 7) == character.Class {
			return portrait.U8(i, 3)
		}
	}
	return -1
}

// CHAR_AddShortcut – aktivní dovednost (ACTDATA+10 bit0, ne bit1) na první volné místo lišty.
func (character *Char) CHAR_AddShortcut(act int) {
	actData := character.world.Res.Game.T("ACTDATA")
	if act < 0 || act >= actData.Count || actData.U8(act, 10)&2 != 0 || actData.U8(act, 10)&1 == 0 {
		return
	}
	for i := range character.Shortcuts {
		if character.Shortcuts[i] == act {
			return
		}
	}
	for i := range character.Shortcuts {
		if character.Shortcuts[i] < 0 {
			character.Shortcuts[i] = act
			return
		}
	}
}

// CHARSYSTEM_Change – postava se nahradí NPC id na stejném místě (proměna příšery pro úkol).
func (world *World) CHARSYSTEM_Change(old *Char, id int) *Char {
	if old == nil || id < 0 || id >= world.Res.Game.T("NPCINFO").Count {
		return nil
	}
	changed := world.NewNPC(id)
	changed.X, changed.Y, changed.PX, changed.PY, changed.Dir = old.X, old.Y, old.PX, old.PY, old.Dir
	changed.Team = TeamNPC
	world.HATESYSTEM_RemoveCharacter(old)
	world.CHARSYSTEM_Remove(old)
	world.CHARSYSTEM_Add(changed)
	for _, character := range world.EveryChar() { // nikdo už na proměněnou příšeru neútočí
		if character.combat.target == old || character.combat.skillTarget == old {
			world.CHAR_StopCombat(character)
		}
	}
	// nabídka NPC se otevře až dalším stiskem, ne útokem, který proměnu způsobil
	world.talkBlockTick = world.Tick + 15
	return changed
}

// CharLoc – CHARLOCSYSTEM (10 B): kde se postava objeví na mapě.
type CharLoc struct {
	Type   int `json:"t"`
	ID     int `json:"id"`
	Map    int `json:"map"`
	X      int `json:"x"`
	Y      int `json:"y"`
	Action int `json:"a,omitempty"`
}

// ---------- CHARLOCSYSTEM ----------

func (world *World) CHARLOCSYSTEM_Add(loc CharLoc) {
	for i := range world.Events.CharLoc {
		if world.Events.CharLoc[i].Type == loc.Type && world.Events.CharLoc[i].ID == loc.ID {
			world.Events.CharLoc[i] = loc
			return
		}
	}
	world.Events.CharLoc = append(world.Events.CharLoc, loc)
}

func (world *World) CHARLOCSYSTEM_Remove(o, id int) {
	for i, loc := range world.Events.CharLoc {
		if loc.Type == o && loc.ID == id {
			world.Events.CharLoc = append(world.Events.CharLoc[:i], world.Events.CharLoc[i+1:]...)
			return
		}
	}
}

// CHARLOCSYSTEM_Load – rozmístí postavy na mapu podle uložených pozic.
func (world *World) CHARLOCSYSTEM_Load() {
	if world.EVTSYSTEM_GetEventState(395) {
		world.CHARLOCSYSTEM_Remove(2, -1)
	}
	monData := world.Res.Game.T("MONDATA")
	for _, loc := range world.Events.CharLoc {
		if loc.Map != world.MAP_nID {
			continue
		}
		if loc.Type == ObjMonster && loc.ID < monData.Count && monData.U8(loc.ID, 3) != 2 {
			world.GENSYSTEM_Add(loc.ID, loc.X, loc.Y)
			continue
		}
		character := world.EVTSYSTEM_FindCharacter(loc.Type, loc.ID)
		if character == nil {
			continue
		}
		character.hidden = false
		character.X, character.Y = loc.X*16+8, loc.Y*16+8
		character.PX, character.PY = character.X, character.Y
		character.Dir = DirDown
		character.Action, character.Frame = loc.Action, 0
		switch {
		case loc.Type == ObjHero:
			character.Team = TeamPlayer
		case loc.Type == ObjMonster && loc.ID >= 0xee && loc.ID <= 0xf1:
			character.Team = TeamPlayer
		case loc.Type == ObjMonster:
			character.Team = TeamEnemy
		default:
			character.Team = TeamNPC
		}
	}
}

// PLAYER_SetMainPlayer – nastaví hlavní ovládanou postavu.
func (world *World) PLAYER_SetMainPlayer(character *Char) {
	world.PLAYER_pActivePlayer = character
	world.registerCompanion(character) // hraná postava z NPC (Lasiel, Ameli) se už nikdy neztratí
	if character != nil {
		character.Team = TeamPlayer
		character.situation = 0
		world.CHARSYSTEM_Add(character)
		world.camChar = character
		character.fillShortcuts()
	}
}

// fillShortcuts – postava z NPC (Lasiel, Ameli) s prázdnými zkratkami: naučené aktivní
// dovednosti (kromě základního útoku) se dají na zkratky.
func (character *Char) fillShortcuts() {
	if character.Kind != KindNPC {
		return
	}
	for _, s := range character.Shortcuts {
		if s >= 0 {
			return
		}
	}
	k := 0
	for _, skill := range character.world.ClassSkills(character.Class) {
		if !skill.Passive && character.SkillLevel(skill.Act) > 0 && skill.Act != character.CHAR_GetDefaultAttack() && k < NumShortcuts {
			character.Shortcuts[k] = skill.Act
			k++
		}
	}
}

// IsMain – je postava hlavní (portrét vlevo).
func (world *World) IsMain(character *Char) bool {
	return character != nil && character == world.PLAYER_pActivePlayer
}

// NumShortcuts – počet zkratek dovedností (klávesy 1–6).
const NumShortcuts = 6

// NearNPC – PLAYER_pNearNPC: nejbližší NPC do 3 dlaždic (přednostně před hráčem).
func (world *World) NearNPC() *Char {
	player := world.PLAYER_pActivePlayer
	if player == nil {
		return nil
	}
	var best *Char
	bd := 1 << 30
	for _, character := range world.CHARSYSTEM_pPool {
		if character == player || character.Kind != KindNPC || character.Team != TeamNPC || character.Hidden() || world.inParty(character) {
			continue
		}
		dx, dy := character.X-player.X, character.Y-player.Y
		d := max(MATH_Abs(dx), MATH_Abs(dy))
		// před hráčem má přednost
		fx, fy := dirStep(0, 0, player.Dir, 1)
		if dx*fx+dy*fy > 0 {
			d -= 8
		}
		if max(MATH_Abs(dx), MATH_Abs(dy)) <= 3*tile && d < bd {
			best, bd = character, d
		}
	}
	return best
}

// PLAYER_DoCheckNearNPC – NPC (tým 2, mimo družinu) do vzdálenosti 24 px (|dx| + |dy|).
func (world *World) PLAYER_DoCheckNearNPC() *Char {
	player := world.PLAYER_pActivePlayer
	if player == nil {
		return nil
	}
	for _, character := range world.CHARSYSTEM_pPool {
		if character == player || character.Kind != KindNPC || character.Team != TeamNPC || character.Hidden() || world.inParty(character) || character.situation == sitVanish {
			continue
		}
		if MATH_Abs(character.X-player.X)+MATH_Abs(character.Y-player.Y) <= 24 {
			return character
		}
	}
	return nil
}

// IsMercNPC – NPCINFO+2 bit3 (žoldnéř).
func (world *World) IsMercNPC(id int) bool {
	npcInfo := world.Res.Game.T("NPCINFO")
	return id >= 0 && id < npcInfo.Count && npcInfo.U8(id, 2)&8 != 0
}

// Recruit – NPC funkce 38: žoldnéř (NPC s NPCINFO+2 bit3) se přidá do družiny.
func (world *World) Recruit(npc *Char) string {
	if npc != nil && npc == world.Newbie {
		return world.MERCENARYSYSTEM_JoinNewbie()
	}
	if world.inParty(npc) {
		return ""
	}
	if len(world.PARTY_pChar) >= MaxParty-1 {
		return "Your party is full."
	}
	defer world.because("hired NPC")()
	if !world.PARTY_IncludeEvent(npc) {
		return world.textData(33)
	}
	if world.recruited == nil {
		world.recruited = map[int]bool{}
	}
	world.recruited[npc.Data] = true
	return fmt.Sprintf("%s has joined your party.", world.CHAR_GetName(npc))
}

// Discharge – NPC funkce 39: propuštění žoldnéře (nevrací se).
func (world *World) Discharge(npc *Char) string {
	if npc != nil && npc == world.Newbie {
		return world.MERCENARYSYSTEM_Release()
	}
	if !world.inParty(npc) {
		return world.textData(33)
	}
	defer world.because("discharged")()
	world.PARTY_ExcludeEvent(npc)
	world.releaseHeld(npc) // propuštěný se nevrací
	npc.situation, npc.sitTicks = sitVanish, 0
	return fmt.Sprintf("%s has left your party.", world.CHAR_GetName(npc))
}

// NPCTask – položka nabídky NPC (NPCTASKLIST).
type NPCTask struct {
	Kind  int // 0 úkol, 1 funkce NPC (NPCFUNC), 3 úkol typu 3 přes událost, 4 QUESTOBJECTCHANGE (ID = řádek)
	ID    int
	Label string
}

// NPCSYSTEM_MakeFunctionList – úkol k odevzdání/zadání má přednost, jinak úkoly a funkce NPC.
func (world *World) NPCSYSTEM_MakeFunctionList(npcChar *Char) (desc string, tasks []NPCTask, direct bool) {
	npc := npcChar.Data
	table := world.qinfo()
	for _, progress := range world.QUESTSYSTEM_pPool {
		if world.QUESTSYSTEM_GetState(progress.ID) == QuestReady && table.S16(progress.ID, 6) == npc {
			return "", []NPCTask{{0, progress.ID, world.QuestTitle(progress.ID)}}, true
		}
	}
	for q := 0; q < table.Count; q++ {
		if table.U8(q, 13)&1 == 0 && world.CHARSYSTEM_GetInfoStateFromQuest(npc, q) == 3 {
			return "", []NPCTask{{0, q, world.QuestTitle(q)}}, true
		}
	}
	if d := world.NPCDesc(npc); len(d) > 0 {
		desc = d[0]
	}
	// QUESTSYSTEM_GetUseItemCompleteIndex: úkol typu 3, kde je toto NPC požadavkem; s řádkem
	// QUESTOBJECTCHANGE úloha 4 (chycení, uspání …), jinak 3 (událost se spouštěčem 5)
	for _, progress := range world.QUESTSYSTEM_pPool {
		if world.QUESTSYSTEM_GetUseItemCompleteIndex(progress, npc) < 0 {
			continue
		}
		if row := world.QUESTSYSTEM_GetObjectChangeIndex(progress.ID, npc); row >= 0 {
			tasks = append(tasks, NPCTask{4, row, world.QuestTitle(progress.ID)})
		} else {
			tasks = append(tasks, NPCTask{3, progress.ID, world.QuestTitle(progress.ID)})
		}
	}
	for q := 0; q < table.Count; q++ {
		if table.U8(q, 13)&1 != 0 && world.CHARSYSTEM_GetInfoStateFromQuest(npc, q) == 3 {
			tasks = append(tasks, NPCTask{0, q, world.QuestTitle(q)})
		}
	}
	for _, progress := range world.QUESTSYSTEM_pPool {
		if world.QUESTSYSTEM_GetState(progress.ID) == QuestActive && table.S16(progress.ID, 4) == npc {
			tasks = append(tasks, NPCTask{0, progress.ID, world.QuestTitle(progress.ID)})
		}
	}
	id := npc
	if world.Res.Game.T("NPCINFO").U8(npc, 2)&8 != 0 {
		id = 323
	}
	npcFuncLink, npcFunc := world.Res.Game.T("NPCFUNCLINK"), world.Res.Game.T("NPCFUNC")
	for i := 0; i < npcFuncLink.Count; i++ {
		if npcFuncLink.U16(i, 0) == id {
			f := npcFuncLink.U8(i, 2)
			switch f { // podporované funkce NPC (ostatní se v nabídce nezobrazí)
			case 0, 1, 2, 3, 32, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 47, 49, 50, 51, 52, 53, 54, 55, 56, 57:
			default:
				continue
			}
			tasks = append(tasks, NPCTask{1, f, world.Res.Text.Get(npcFunc.U16(f, 0))})
		}
	}
	return
}

// NPCFuncReq – požadavek na funkci NPC (obchod, odpočinek…), obsluhuje rozhraní.
type NPCFuncReq struct {
	NPC  *Char
	Func int
}

// NPCDesc – texty rozhovoru NPC (NPCDESC: u16 NPC, u16 text).
func (world *World) NPCDesc(npc int) []string {
	npcDesc := world.Res.Game.T("NPCDESC")
	var out []string
	for i := 0; i < npcDesc.Count; i++ {
		if npcDesc.U16(i, 0) == npc {
			out = append(out, world.Res.Text.Get(npcDesc.U16(i, 2)))
		}
	}
	return out
}

// Talk – obyčejný rozhovor s NPC (okno s portrétem mimo událost).
func (world *World) Talk(npc *Char, text string) {
	world.Events.Dialog = &Dialog{Speaker: npc, Name: world.CHAR_GetName(npc), Pages: SplitPages(text), Talk: true}
}
