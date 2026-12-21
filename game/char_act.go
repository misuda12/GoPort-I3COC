package game

import (
	"fmt"
	"image/color"
	"math/rand"
	"slices"
	"strings"
)

// Akce (index v ACTDATA = ANIMATIONDEFINE +0).
const (
	ActAttack      = 2
	ActFall        = 3
	ActDead        = 4
	ActBowAttack   = 6
	ActXBowAttack  = 7
	ActPriestAtk   = 8
	ActWizardAtk   = 9
	ActSummonGolem = 95
)

// Výsledek zásahu (CHAR_Act_DD, proměnná v9).
const (
	HitNormal   = 0
	HitCritical = 1
	HitAbsEvade = 2
	HitSure     = 3
	HitEvade    = 4
	HitDodge    = 5
	HitParry    = 6
	HitBlock    = 7
)

// combatState – bojový stav postavy (CHAR+0x1cc…0x210).
type combatState struct {
	target    *Char
	cooldown  int // ticků do dalšího útoku
	attacking bool
	dead      bool
	deadTicks int
	homeX     int
	homeY     int
	wander    int
	wanderTo  [2]int // cíl toulání (px), wanderGo = jde tam
	wanderGo  bool
	wanderIdl int // ticky bez pohybu při toulání (zablokovaná cesta)
	detour    int // ticky obcházení postavy, která zatarasila cestu (CHAR_MoveToTarget)
	detourDir int // směr posledního kroku obcházení + 1 (0 = žádný)
	moveAcc   int
	inCombat  bool // field_a bit2: příšera bojuje (HATESYSTEM_Add)
	flee      int  // +0x26d: kolik kroků ještě utíkat od hráče (CHAR_Flee)
	blocked   int  // kolikrát po sobě se nepodařilo k cíli udělat krok
	gen       *generator
	regen     int
	wounds    [numWounds]wound // port: rány od příšer (woundMonsters), index = druh

	skill        int // právě sesílaná dovednost (-1 = běžný útok)
	skillTarget  *Char
	pendingSkill int // dovednost, ke které se postava teprve přibližuje
	nextSkill    int // CHAR_SetNextAction: dovednost zadaná během útoku, spustí se po jeho konci (0 = nic, jinak act+1)
	skillLevel   int // úroveň právě prováděné akce (ACTTRANS field_e)

	active     int  // ACTIVEANIMATION právě hrané animace (-1 = žádná)
	activeDone bool // CHAR_ProcessAction už proběhl
	eff1Done   bool // efekt švihu ACTIVEANIMATION+1 přidán
	eff2Done   bool // efekt švihu ACTIVEANIMATION+4 přidán
	shots      int  // field_1db: počet provedení akce (Multi Shot, Missile Storm)

	rushFromX, rushFromY int  // field_20c: odkud vyrazil Raging Charge
	rushToX, rushToY     int  // field_208: kam doskočí
	rushFail             bool // Raging Charge nemá kam doskočit – nezasáhne
}

// CHAR_IsHostile – nepřítel (tým 1) bojuje s hráčovou stranou (tým 0) a naopak; neutrální NPC s nikým.
func (character *Char) CHAR_IsHostile(other *Char) bool {
	return (character.Team == TeamPlayer && other.Team == TeamEnemy) || (character.Team == TeamEnemy && other.Team == TeamPlayer)
}

// classPriest – třída Priest (CHARCLASS 4).
const classPriest = 4

// CHAR_GetDefaultAttack – CHAR_MakeDefaultAttack: akce útoku podle třídy zbraně.
func (character *Char) CHAR_GetDefaultAttack() int {
	if character.Kind == KindMonster {
		return ActAttack
	}
	gameData := character.world.Res.Game
	it := character.Equip[EquipWeapon]
	if it < 0 && character.displayType == 4 && character.displayInfo >= 0 {
		// společník bez výbavy: zbraň z kostýmu (CHARACTERCOSTUME+6)
		it = gameData.T("CHARACTERCOSTUME").S16(character.displayInfo, 6)
	}
	if it < 0 {
		return ActAttack
	}
	cls := gameData.T("ITEMDATA").U8(it, 2)
	if gameData.T("ITEMCLASS").U8(cls, 2)&2 != 0 {
		switch cls {
		case 9, 10: // hůl/žezlo: kdo umí akci 87 (Holy Arrow) nebo je kněz, útočí svatým světlem, jinak magickou střelou
			// (kněz bez Holy Arrow – Lydia při připojení – střílel magickou střelu mága)
			if character.Skills[87] > 0 || character.Class == classPriest && character.Skills[103] == 0 {
				return ActPriestAtk
			}
			return ActWizardAtk
		case 11:
			return ActBowAttack
		case 12:
			return ActXBowAttack
		}
	}
	return ActAttack
}

// CHAR_GetActDistance – dosah běžného útoku (ACTDATA+5 zbraně + atribut 61) v jednotkách CHAR_GetDistance.
func (character *Char) CHAR_GetActDistance() int {
	return character.CHAR_GetActDistanceID(character.CHAR_GetDefaultAttack())
}

// CHAR_GetActDistanceID – dosah akce act: ACTDATA+5 + atribut 61 (CHAR_GetActDistance originálu).
func (character *Char) CHAR_GetActDistanceID(act int) int {
	return character.world.Res.Game.T("ACTDATA").U8(act, 5) + character.CHAR_GetAttr(AttrRangeBonus)
}

// UTIL_GetRectDistance – mezera mezi obdélníky po 8 px: vodorovná + svislá, 0 při překryvu.
func UTIL_GetRectDistance(a, b Rect) int {
	if a.X0 <= b.X1 && b.X0 <= a.X1 && a.Y0 <= b.Y1 && b.Y0 <= a.Y1 { // RECT_IsIntersect
		return 0
	}
	dx, dy := 0, 0
	if a.X0 > b.X1 {
		dx = a.X0 - b.X1
	} else if b.X0 > a.X1 {
		dx = b.X0 - a.X1
	}
	if a.Y0 > b.Y1 {
		dy = a.Y0 - b.Y1
	} else if b.Y0 > a.Y1 {
		dy = b.Y0 - a.Y1
	}
	return dx>>3 + dy>>3
}

// CHAR_GetRectDistance – CHAR_GetDistance originálu: mezera mezi obrysy postav (CHAR_GetAreaRect) + 2.
// Velké příšery jsou tak dosažitelné od okraje, ne až od středu.
func CHAR_GetRectDistance(character, other *Char) int {
	if character == nil || other == nil {
		return 0
	}
	return UTIL_GetRectDistance(character.CHAR_GetAreaRect(character.X, character.Y), other.CHAR_GetAreaRect(other.X, other.Y)) + 2
}

// inActRange – CHAR_BeginAction: cíl je v dosahu akce act, když CHAR_GetDistance ≤ dosah. Útoky na
// blízko (ACTDATA+5 ≤ 3) navíc nedosáhnou přes zeď.
func (character *Char) inActRange(target *Char, act int) bool {
	if target == character {
		return true
	}
	if CHAR_GetRectDistance(character, target) > character.CHAR_GetActDistanceID(act) {
		return false
	}
	if act == 14 { // Raging Charge: jen když vede cesta k doskoku (přes útes ne – postava dojde blíž)
		_, ok := character.world.rushLanding(character, target)
		return ok
	}
	return character.world.Res.Game.T("ACTDATA").U8(act, 5) > 3 || character.world.MAP_IsLineClear(character.X, character.Y, target.X, target.Y)
}

// rushLanding – Raging Charge (CHAR_SearchPathAsTarget): místo doskoku dvě buňky (16 px) před cílem na průchozí
// cestě nejvýš ACTDATA+5 + 2 kroků po 8 px. Cíl na dosah (≤ 3) s volnou přímkou = bez skoku, na místě.
// false = skok nevede (cíl za útesem nebo zdí, cesta je delší).
func (world *World) rushLanding(character, target *Char) ([2]int, bool) {
	if world.CHAR_GetDistance(character, target) <= 3 {
		return [2]int{character.X, character.Y}, world.MAP_IsLineClear(character.X, character.Y, target.X, target.Y)
	}
	path := world.ASTAR_FindPath(character, target.X, target.Y)
	if n := len(path); n >= 3 && n <= world.Res.Game.T("ACTDATA").U8(14, 5)+2 {
		return path[n-3], true
	}
	return [2]int{}, false
}

// inRange – cíl v dosahu běžného útoku.
func (character *Char) inRange(target *Char) bool {
	return character.inActRange(target, character.CHAR_GetDefaultAttack())
}

// CHAR_StartAction – CHAR_StartActionID(útok): běžný útok je také akce (ACTDATA podle zbraně),
// takže luk a hůlky střílí střely přes ACTTRANSSYSTEM stejně jako dovednosti.
func (world *World) CHAR_StartAction(character *Char, target *Char) {
	character.CHAR_SetDirectionTo(target)
	act := character.CHAR_GetDefaultAttack()
	character.combat.target = target
	// CHAR_SetAction: se zbraní v druhé ruce může běžný útok být Double Attack (atribut 41)
	if l := character.Skills[11]; l > 0 && world.CHAR_IsDoubleAttackOn(character) && character.CHAR_GetAttr(AttrDoubleAttack) > MATH_GetRandom(1, 999) {
		if character.CHAR_FindAnimationDefine(11) >= 0 {
			n := world.CHAR_BeginActionEx(character, target, 11, 11, l)
			character.combat.cooldown = character.CHAR_GetAttackCycle(n)
			return
		}
	}
	n := world.CHAR_BeginActionEx(character, target, act, act, 1) // CHAR_LearnAction(útok, úroveň 1)
	character.combat.cooldown = character.CHAR_GetAttackCycle(n)
}

// CHAR_RepeatChannelAction – část CHAR_StartActionNext: soustředěné dovednosti 94, 96, 98 a 99
// (ACTDATA+10 bit 0) se s pravděpodobností atributu 74 (%) hned zopakují na stejný cíl (CHAR_SetAction).
func (world *World) CHAR_RepeatChannelAction(character *Char) bool {
	combat := &character.combat
	act, target := combat.skill, combat.skillTarget
	if act < 94 || act > 99 || (53>>(act-94))&1 == 0 || target == nil || !target.Alive() {
		return false
	}
	if world.Res.Game.T("ACTDATA").U8(act, 10)&1 == 0 {
		return false
	}
	if p := character.CHAR_GetAttr(AttrRepeatChance); p <= 0 || p <= MATH_GetRandom(1, 99) {
		return false
	}
	world.CHAR_BeginActionEx(character, target, act, character.Action, combat.skillLevel)
	return true
}

// CHAR_GetAttackCycle – délka cyklu běžného útoku podle CHAR_GetAnimationFrame: atribut 31 (ticky mezi
// útoky) zkrácený o atribut 30 v promile (hodnota 1000 se nepočítá), nejméně délka animace n.
func (character *Char) CHAR_GetAttackCycle(n int) int {
	cyc := character.CHAR_GetAttr(AttrAttackSpeed)
	if r := character.CHAR_GetAttr(AttrAttackAnimSpeed); r != 1000 {
		cyc -= r * cyc / 1000
	}
	return max(cyc, n)
}

// CHAR_Act_DD – fyzický (CHAR_Act_DD) nebo magický (CHAR_Act_M_DD) zásah: tabulka zásahu (hod 0–999),
// obrana / odolnost, kritický zásah, poškození. dmg = poškození akce před obranou. Vrací true při zásahu.
func (world *World) CHAR_Act_DD(actor, target *Char, act, dmg int, magic bool) bool {
	if !target.Alive() {
		return false
	}
	r := MATH_GetRandom(0, 999)
	acc := 0
	res := -1
	if v := target.CHAR_GetAttr(AttrAbsEvade); v > 0 {
		acc = v
		if r < acc {
			res = HitAbsEvade
		}
	}
	if res < 0 {
		if v := actor.CHAR_GetAttr(AttrSureHit); v > 0 {
			acc += v
			if r < acc {
				res = HitSure
			}
		}
	}
	if res < 0 {
		v := target.CHAR_GetAttr(AttrEvadeRating) - actor.CHAR_GetAttr(AttrHitRating) - actor.CHAR_GetAttr(AttrBlockPierce) + 1000
		switch act { // úprava úhybu u některých akcí útočníka (atribut 73 u 62/68, 57 u 47)
		case 62, 68:
			v += actor.CHAR_GetAttr(73)
		case 47:
			v += actor.CHAR_GetAttr(57)
		}
		if v > 0 {
			if actor.CHAR_GetAttr(AttrLuckyEvade) > MATH_GetRandom(1, 999) {
				v >>= 1
			}
			acc += v
			if r < acc {
				res = HitEvade
			}
		}
	}
	if res < 0 && !magic {
		if v := target.CHAR_GetAttr(AttrParry) + target.CHAR_GetAttr(AttrEvadeRating) - actor.CHAR_GetAttr(AttrHitRating); v > 0 {
			if target.CHAR_GetAttr(AttrLuckyEvade) > MATH_GetRandom(1, 999) {
				v *= 2
			}
			acc += v
			if r < acc {
				res = HitParry
			}
		}
	}
	if res < 0 {
		v := target.CHAR_GetAttr(AttrDodge) + target.CHAR_GetAttr(AttrEvadeRating) - actor.CHAR_GetAttr(AttrHitRating)
		if magic {
			v >>= 1
		}
		if v > 0 {
			acc += v
			if r < acc {
				res = HitDodge
			}
		}
	}
	if res < 0 {
		if sb := target.CHAR_GetAttr(AttrShieldBlock); sb > 0 {
			if v := sb + target.CHAR_GetAttr(AttrEvadeRating) - actor.CHAR_GetAttr(AttrHitRating); v > 0 {
				acc += v
				if r < acc {
					res = HitBlock
				}
			}
		}
	}
	if res < 0 {
		res = HitNormal
		crit := AttrCritBonus
		if magic {
			crit = 17
		}
		if v := actor.CHAR_GetAttr(crit) + actor.CHAR_GetAttr(AttrCritRating) + actor.CHAR_GetAttr(AttrHitRating) - target.CHAR_GetAttr(AttrEvadeRating); v > 0 && r < acc+v {
			res = HitCritical
		}
	}
	world.CHAR_PlayHitSound(actor, target, res, magic)
	switch res {
	case HitAbsEvade, HitEvade, HitDodge:
		world.CHAR_SuccessOnEvasion(actor, target)
		return false
	case HitParry:
		world.CHAR_SuccessOnWeaponBlock(actor, target)
		return false
	}
	if magic {
		return world.CHAR_Act_M_DD_Hit(actor, target, act, dmg, res)
	}
	// CHAR_Act_DD: fyzický zásah
	dmg += actor.CHAR_GetAttr(51)
	switch res {
	case HitSure:
	case HitBlock:
		dmg = world.CHAR_SuccessOnShieldBlock(actor, target, dmg)
		dmg = world.CHAR_SuccessOnDefense(target, dmg)
	default:
		dmg = world.CHAR_SuccessOnDefense(target, dmg)
		if res == HitCritical {
			dmg = world.CHAR_SuccessOnPhysicCritical(actor, target, world.CHAR_GetCriticalDamage(actor, target, dmg))
		}
	}
	pct := actor.CHAR_GetAttr(AttrDamagePct)
	if act == 62 || act == 68 { // Multi Shot, Arrow Shower: atribut 72
		pct += actor.CHAR_GetAttr(72)
	}
	if pct != 0 {
		dmg = (pct + 1000) * dmg / 1000
	}
	if v := target.CHAR_GetAttr(AttrDamageReduce); v != 0 {
		dmg = (1000 - v) * dmg / 1000
	}
	dmg = max(world.CHAR_SuccessOnPhysicAttack(actor, target, dmg), 1)
	if v := actor.CHAR_GetAttr(82); v != 0 { // vysátí života ‰ poškození
		actor.CHAR_AddLife(v * dmg / 1000)
	}
	if v := actor.CHAR_GetAttr(83); v != 0 { // vysátí many ‰ poškození
		actor.CHAR_AddMana(v * dmg / 1000)
	}
	world.CHAR_AddDamage(actor, target, dmg, res, world.Res.Game.T("ACTDATA").U8(act, 10)&1 != 0)
	actor.combat.inCombat = true
	world.woundOnHit(actor, target, dmg)
	return true
}

// Rány a zvláštní účinky příšer (port): zásah příšery z woundMonsters s šancí poraní člena družiny.
// Rány trvají a mají ikonu u portrétu; omráčení, umlčení a vysátí života působí hned.
const (
	woundBleed     = iota + 1 // krvácení: poškození za sekundu
	woundInfection            // infekce: poškození za sekundu, bez regenerace HP
	woundBurn                 // popálení: krátce, ale silněji než krvácení
	woundCurse                // prokletí: léčení na polovinu
	woundCorrosion            // koroze: obrana −20 %
	woundWeb                  // pavučina: poloviční rychlost pohybu
	woundFrost                // omrznutí: poloviční pohyb a o 30 % pomalejší útok
	numWounds
	effStun    // omráčení na 1 s (těžký úder)
	effSilence // umlčení na 3 s (stav 8 zapomnění – žádné aktivní dovednosti)
	effDrain   // vysátí života: 30 % poškození vyléčí útočníka
)

type wound struct {
	left, dmg int // zbývající ticky, poškození za sekundu
	src       *Char
}

// woundRule – šance %, trvání v sekundách, poškození za sekundu = base + perLvl/10 × úroveň příšery.
var woundRule = map[int]struct{ chance, secs, base, perLvl int }{
	woundBleed:     {15, 8, 2, 6},
	woundInfection: {20, 10, 1, 3},
	woundBurn:      {15, 4, 4, 12},
	woundCurse:     {15, 8, 0, 0},
	woundCorrosion: {15, 6, 0, 0},
	woundWeb:       {15, 3, 0, 0},
	woundFrost:     {15, 4, 0, 0},
	effStun:        {8, 1, 0, 0},
	effSilence:     {10, 3, 0, 0},
	effDrain:       {100, 0, 0, 0},
}

// woundMonsters – účinek zásahu podle MONDATA: vlci, medvědi, pantery, pekelný pes, vlkodlaci, banditi a vrazi
// s čepelí, ještěři (krvácení); červi (infekce); ohniví mefiti, lávoví obři a ohnivé víly (popálení); nemrtví,
// duchové a nekromanti (prokletí); mízoví a bažinní tvorové, ropuchy, baziliškové (koroze); pavouci (pavučina);
// ledoví a vodní tvorové (omrznutí); ogři a golemi (omráčení); mágové a šamani (umlčení); netopýři a upíři (vysátí).
var woundMonsters = map[int]int{
	4: woundBleed, 148: woundBleed, 225: woundBleed, 248: woundBleed,
	34: woundBleed, 220: woundBleed, 237: woundBleed, 244: woundBleed, 300: woundBleed,
	104: woundBleed, 105: woundBleed, 123: woundBleed, 124: woundBleed, 191: woundBleed, 221: woundBleed, 377: woundBleed,
	183: woundBleed,
	364: woundBleed, 365: woundBleed, 366: woundBleed, 367: woundBleed, 369: woundBleed, 370: woundBleed, 371: woundBleed, 471: woundBleed,
	125: woundBleed, 126: woundBleed, 127: woundBleed, 128: woundBleed,
	81: woundBleed, 214: woundBleed, 418: woundBleed, 420: woundBleed,
	407: woundBleed, 408: woundBleed,
	42: woundInfection, 174: woundInfection, 329: woundInfection,
	130: woundBurn, 180: woundBurn, 181: woundBurn, 182: woundBurn, 252: woundBurn, 304: woundBurn, 185: woundBurn,
	343: woundBurn, 348: woundBurn, 353: woundBurn, 354: woundBurn, 486: woundBurn,
	1: woundCurse, 35: woundCurse, 36: woundCurse, 37: woundCurse, 46: woundCurse, 47: woundCurse, 48: woundCurse,
	49: woundCurse, 53: woundCurse, 56: woundCurse, 80: woundCurse, 113: woundCurse, 114: woundCurse, 115: woundCurse,
	116: woundCurse, 117: woundCurse, 118: woundCurse, 119: woundCurse, 120: woundCurse, 121: woundCurse, 122: woundCurse,
	268: woundCurse, 293: woundCurse, 396: woundCurse, 397: woundCurse, 413: woundCurse, 414: woundCurse,
	415: woundCurse, 416: woundCurse, 428: woundCurse, 429: woundCurse, 434: woundCurse, 451: woundCurse, 461: woundCurse,
	464: woundCurse, 470: woundCurse, 476: woundCurse,
	16: woundCorrosion, 109: woundCorrosion, 168: woundCorrosion, 208: woundCorrosion, 308: woundCorrosion,
	137: woundCorrosion, 207: woundCorrosion, 242: woundCorrosion, 243: woundCorrosion, 305: woundCorrosion,
	390: woundCorrosion, 391: woundCorrosion,
	20: woundWeb, 22: woundWeb, 111: woundWeb, 164: woundWeb, 176: woundWeb, 177: woundWeb, 246: woundWeb,
	374: woundWeb, 438: woundWeb,
	31: woundFrost, 50: woundFrost, 51: woundFrost, 52: woundFrost, 131: woundFrost, 28: woundFrost,
	344: woundFrost, 349: woundFrost, 355: woundFrost, 356: woundFrost, 481: woundFrost,
	160: effStun, 238: effStun, 239: effStun, 240: effStun, 241: effStun, 136: effStun, 215: effStun, 219: effStun,
	338: effStun, 341: effStun, 427: effStun, 453: effStun,
	70: effSilence, 73: effSilence, 76: effSilence, 79: effSilence, 162: effSilence, 171: effSilence, 190: effSilence,
	194: effSilence, 198: effSilence, 202: effSilence, 204: effSilence, 213: effSilence, 217: effSilence,
	302: effSilence, 368: effSilence, 400: effSilence, 406: effSilence, 409: effSilence, 479: effSilence,
	43: effDrain, 44: effDrain, 378: effDrain, 379: effDrain, 380: effDrain, 381: effDrain,
}

// woundOnHit – zásah příšery z woundMonsters za dmg poškození: s šancí podle woundRule přidá ránu (nová
// rána stejného druhu jen obnoví trvání), omráčí, umlčí, nebo vysaje život.
func (world *World) woundOnHit(actor, target *Char, dmg int) {
	kind := 0
	if actor.Kind == KindMonster {
		kind = woundMonsters[actor.Data]
	}
	if kind == 0 || target.Team != TeamPlayer || !target.Alive() {
		return
	}
	rule := woundRule[kind]
	if rand.Intn(100) >= rule.chance {
		return
	}
	switch kind {
	case effStun:
		world.CHAR_SetCharState(actor, target, StateStun, rule.secs)
	case effSilence:
		world.CHAR_SetCharState(actor, target, StateOblivion, rule.secs)
	case effDrain:
		if heal := dmg * 3 / 10; heal > 0 && actor.Alive() {
			actor.CHAR_AddLife(heal)
		}
	default:
		target.combat.wounds[kind] = wound{left: rule.secs * 15, dmg: rule.base + actor.Level*rule.perLvl/10, src: actor}
		target.CHAR_ResetAttrUpdatedAll() // koroze, pavučina a omrznutí mění atributy
	}
}

// Wounded – postava má ránu daného druhu.
func (character *Char) wounded(kind int) bool { return character.combat.wounds[kind].left > 0 }

// woundAttr – úpravy atributů ranami (volá CHAR_UpdateAttr).
func (character *Char) woundAttr() {
	if character.wounded(woundCorrosion) {
		character.attr[AttrDefense] = character.attr[AttrDefense] * 8 / 10
	}
	if character.wounded(woundWeb) || character.wounded(woundFrost) {
		character.attr[AttrMoveSpeed] = max(character.attr[AttrMoveSpeed]/2, 1)
	}
	if character.wounded(woundFrost) {
		character.attr[31] = character.attr[31] * 13 / 10
	}
}

// CHAR_Act_M_DD_Hit – druhá polovina CHAR_Act_M_DD (magický zásah po hodu na zásah).
func (world *World) CHAR_Act_M_DD_Hit(actor, target *Char, act, dmg, res int) bool {
	if act == 87 || act == 103 { // atribut 64: bonus těchto kouzel
		dmg = (actor.CHAR_GetAttr(64) + 1000) * dmg / 1000
	}
	base := dmg
	dmg += actor.CHAR_GetAttr(51)
	switch res {
	case HitSure:
	case HitBlock:
		dmg = world.CHAR_SuccessOnShieldBlockEx(actor, target, dmg, base)
		fallthrough
	default:
		if v := min(target.CHAR_GetAttr(16), 1000); v > 0 { // magická odolnost
			dmg = (1000 - v) * dmg / 1000
		}
		if res == HitCritical {
			dmg = world.CHAR_SuccessOnMagicCritical(actor, target, world.CHAR_GetCriticalDamage(actor, target, dmg), act)
		}
	}
	if v := actor.CHAR_GetAttr(18); v != 0 {
		dmg = (v + 1000) * dmg / 1000
	}
	if v := target.CHAR_GetAttr(AttrDamageReduce); v != 0 {
		dmg = (1000 - v) * dmg / 1000
	}
	dmg = max(world.CHAR_SuccessOnMagicAttack(actor, target, dmg), 1)
	world.CHAR_AddDamage(actor, target, dmg, res, world.Res.Game.T("ACTDATA").U8(act, 10)&1 != 0)
	actor.combat.inCombat = true
	world.woundOnHit(actor, target, dmg) // i magické zásahy (mágové, ohnivé víly)
	return true
}

// CHAR_GetCriticalDamage – + (1000 − atribut 40 cíle)*(atribut 39 ‰ + 38).
func (world *World) CHAR_GetCriticalDamage(actor, target *Char, dmg int) int {
	return dmg + max(1000-target.CHAR_GetAttr(40), 0)*(actor.CHAR_GetAttr(39)*dmg/1000+actor.CHAR_GetAttr(38))/1000
}

// CHAR_SuccessOnShieldBlock – štít sníží poškození (atribut 36, výraz
// EXPRESS[1]) a s atributem 49 vrátí část útočníkovi (efekt 36).
func (world *World) CHAR_SuccessOnShieldBlock(actor, target *Char, dmg int) int {
	return world.CHAR_SuccessOnShieldBlockEx(actor, target, dmg, dmg)
}

func (world *World) CHAR_SuccessOnShieldBlockEx(actor, target *Char, dmg, base int) int {
	out := dmg
	if v := target.CHAR_GetAttr(36); v > 0 {
		k := world.Res.Game.T("CONST").S16(3, 0)
		r := (target.CHAR_GetAttr(AttrDefensePct) + 1000) * v * k / 1000
		out = (100 - world.express(1, r, target.Level)) * dmg / 100
		if out < 0 {
			out = 1
		}
	}
	if v := target.CHAR_GetAttr(49); v > 0 {
		back := max(v*(dmg-out)/1000, 1)
		world.CHAR_AddDamage(target, actor, back, HitNormal, false)
		world.CHAR_AddActEffect(target, target, 36)
	}
	return out
}

// CHAR_SuccessOnPhysicAttack – účinky pasivních atributů po zásahu.
//
//	útočník: 45 vysátí života ‰ (+46 many), 75 buffy 6/7 pro družinu, 44 šance vynulovat odpočty,
//	42 šance na úder navíc (50 = plošně kolem cíle; síla (18+47)*max. poškození), 55/56 omráčení,
//	60 odhození; cíl: 76/77 buff 9, 79/80 buff 15, 67/68 buff 30, 70/71 buff 44.
func (world *World) CHAR_SuccessOnPhysicAttack(actor, target *Char, dmg int) int {
	if v := actor.CHAR_GetAttr(45); v > 0 {
		actor.CHAR_AddLife(max(v*dmg/1000, 1))
		world.CHAR_AddActEffect(actor, actor, 59)
		if m := actor.CHAR_GetAttr(46); m > 0 {
			actor.CHAR_AddMana(m)
		}
	}
	if v := actor.CHAR_GetAttr(75); v > 0 {
		world.CHAR_CreateBuff(actor, actor, 6, v)
		for _, member := range world.PartyMembers() {
			world.CHAR_CreateBuff(actor, member, 7, v)
		}
	}
	if v := actor.CHAR_GetAttr(44); v > 0 && v > MATH_GetRandom(1, 999) {
		actor.skillCD = map[int]int{} // CHAR_InitCoolTime
		world.CHAR_AddActEffect(actor, actor, 47)
	}
	if v := actor.CHAR_GetAttr(42); v > 0 && v > MATH_GetRandom(1, 999) {
		list := []*Char{target}
		if s := actor.CHAR_GetAttr(50); s > 0 && s > MATH_GetRandom(1, 999) {
			list = world.CHAR_MakeTargetList(actor, target, target.X, target.Y, TgtAreaSelf, 8)
			world.CHAR_AddActEffect(actor, target, 35)
		} else {
			world.CHAR_AddActEffect(actor, target, 34)
		}
		extra := (actor.CHAR_GetAttr(18) + actor.CHAR_GetAttr(47)) * actor.CHAR_GetAttr(AttrDamage) / 1000
		for _, other := range list {
			world.CHAR_AddDamage(actor, other, extra, HitNormal, false)
		}
	}
	if v := actor.CHAR_GetAttr(55); v > 0 && v > MATH_GetRandom(1, 999) {
		world.CHAR_SetCharState(actor, target, StateStun, actor.CHAR_GetAttr(56))
	}
	if v := actor.CHAR_GetAttr(60); v > 0 && v > MATH_GetRandom(1, 999) {
		world.CHAR_Knockback(actor, target)
	}
	world.CHAR_SuccessOnDefendBuffs(target)
	return dmg
}

// CHAR_SuccessOnDefendBuffs – společná část CHAR_SuccessOnPhysicAttack/MagicAttack: buffy cíle.
func (world *World) CHAR_SuccessOnDefendBuffs(target *Char) {
	for _, r := range [][3]int{{76, 77, 9}, {79, 80, 15}, {67, 68, 30}, {70, 71, 44}} {
		if v := target.CHAR_GetAttr(r[0]); v > 0 && v > MATH_GetRandom(1, 999) {
			world.CHAR_CreateBuff(target, target, r[2], target.CHAR_GetAttr(r[1]))
		}
	}
}

// CHAR_SuccessOnMagicAttack – buffy cíle po magickém zásahu.
func (world *World) CHAR_SuccessOnMagicAttack(actor, target *Char, dmg int) int {
	world.CHAR_SuccessOnDefendBuffs(target)
	return dmg
}

// CHAR_SuccessOnPhysicCritical – 52 buff 19, 58 šance na úkryt
// (efekt 44, stav 6 na 3 s), 59 mana (efekt 17); cíl s atributem 54 dostane buff 21.
func (world *World) CHAR_SuccessOnPhysicCritical(actor, target *Char, dmg int) int {
	if v := actor.CHAR_GetAttr(52); v > 0 {
		world.CHAR_CreateBuff(actor, actor, 19, v)
	}
	if v := actor.CHAR_GetAttr(58); v > 0 && v > MATH_GetRandom(1, 999) {
		world.CHAR_AddActEffect(actor, actor, 44)
		world.CHAR_SetCharState(actor, actor, StateHiding, 3)
	}
	if v := actor.CHAR_GetAttr(59); v > 0 {
		actor.CHAR_AddMana(v)
		world.CHAR_AddActEffect(actor, actor, 17)
	}
	if v := target.CHAR_GetAttr(54); v > 0 {
		world.CHAR_CreateBuff(target, target, 21, v)
	}
	return dmg
}

// CHAR_SuccessOnMagicCritical – frost Bolt (79) omráčí na 2 s,
// atribut 59 doplní manu.
func (world *World) CHAR_SuccessOnMagicCritical(actor, target *Char, dmg, act int) int {
	if act == 79 {
		world.CHAR_SetCharState(actor, target, StateStun, 2)
	}
	if v := actor.CHAR_GetAttr(59); v > 0 {
		actor.CHAR_AddMana(v)
		world.CHAR_AddActEffect(actor, actor, 17)
	}
	return dmg
}

// CHAR_SuccessOnEvasion – úhyb: efekt „Miss“ (EFFECTINFO 3) a buff 20 z atributu 53.
func (world *World) CHAR_SuccessOnEvasion(actor, target *Char) {
	world.CHAR_AddActEffect(actor, target, 3)
	if v := target.CHAR_GetAttr(53); v > 0 {
		world.CHAR_CreateBuff(target, target, 20, v)
	}
}

// CHAR_SuccessOnWeaponBlock – vykrytí zbraní: efekt pro hráče a protiútok bránícího.
func (world *World) CHAR_SuccessOnWeaponBlock(actor, target *Char) {
	if actor == world.PLAYER_pActivePlayer {
		world.CHAR_AddActEffect(actor, target, 3)
	}
	if target.Action == 1 {
		return
	}
	world.CHAR_AddDamage(target, actor, world.CHAR_GetAttackDamage(target, false), HitNormal, false)
}

// CHAR_SuccessOnDefense – snížení o EXPRESS[1] = 100*a/(a + (úroveň+3)*20) procent.
func (world *World) CHAR_SuccessOnDefense(target *Char, dmg int) int {
	def := target.CHAR_GetAttr(AttrDefense)
	if def <= 0 {
		return dmg
	}
	a := (target.CHAR_GetAttr(AttrDefensePct) + 1000) * def / 1000
	red := world.express(1, a, target.Level)
	return max((100-red)*dmg/100, 1)
}

// CHAR_AddDamage – odečtení života, krádež života (atribut 85 %), nenávist,
// jiskra zásahu (EFFECTINFO 0), kritický zásah (EFFECTINFO 1 + otřes obrazovky, je-li útočníkem
// hráč, a vibrace), efekt 2 u akcí s ACTDATA+10 bit0, záblesk zasažené postavy, číslo poškození,
// probuzení ze spánku (skupina stavů 4) a 20% šance zrušit skupinu 48.
func (world *World) CHAR_AddDamage(actor, target *Char, dmg, res int, eff2 bool) {
	if dmg <= 0 || target == nil {
		return
	}
	if target.Team == TeamPlayer && (actor == nil || actor.Team != TeamPlayer) { // obtížnost: přijaté poškození družiny
		dmg = max(dmg*Difficulties[world.Difficulty].DamageTaken/100, 1)
		if !world.InSolo() {
			world.Stats.DamageTaken += int64(min(dmg, target.HP))
		}
	} else if actor != nil && actor.Team == TeamPlayer && target.Team != TeamPlayer && !world.InSolo() {
		world.Stats.DamageDealt += int64(min(dmg, target.HP)) // jen skutečně ubrané životy
	}
	target.CHAR_AddLife(-dmg)
	if actor != nil && actor.Team == TeamPlayer && dmg > world.Stats.StrongestHit && !world.InSolo() {
		world.Stats.StrongestHit = dmg // nejsilnější zásah družiny
	}
	if actor != nil {
		if v := actor.CHAR_GetAttr(85); v > 0 {
			actor.CHAR_AddLife(v * dmg / 100)
		}
		world.HATESYSTEM_Add(target, actor, actor.CHAR_GetAttr(78)*dmg/1000)
		switch res {
		case HitNormal:
			world.CHAR_AddActEffect(actor, target, 0)
		case HitCritical:
			if APPINFO_GetCriticalEffect() {
				world.CHAR_AddActEffect(actor, target, 1)
				if actor == world.PLAYER_pActivePlayer {
					world.MAP_SetShake(1)
				}
			} else {
				world.CHAR_AddActEffect(actor, target, 0)
			}
			VIBRATION_Play(3)
		}
		if eff2 {
			world.CHAR_AddActEffect(actor, target, 2)
		}
	}
	target.hitFlash = true
	if target.CHAR_IsInStateGroup(StateGroupWakeOnHit) { // spánek zásah ukončí
		world.CHAR_CancelStateGroup(target, StateGroupWakeOnHit)
	} else if target.CHAR_IsInStateGroup(StateGroupBreakOnHit) && MATH_GetRandom(1, 99) < 20 {
		world.CHAR_CancelStateGroup(target, StateGroupBreakOnHit)
	}
	if world.CHAR_IsActivePlayerGroup(actor) || world.CHAR_IsActivePlayerGroup(target) {
		world.CHAR_AddDamageEffect(target, dmg, res == HitCritical)
	}
	if target.HP <= 0 {
		world.CHARSYSTEM_Die(target, actor)
	}
}

// APPINFO_bCriticalEffect – nastavení „efekt kritického zásahu“ (otřes obrazovky).
var APPINFO_bCriticalEffect = true

// APPINFO_GetCriticalEffect – třese se obrazovka při kritickém zásahu?
func APPINFO_GetCriticalEffect() bool { return APPINFO_bCriticalEffect }

// stepToward – jeden krok k cíli (po ose s větší vzdáleností, při nárazu zkusí druhou osu).
func (world *World) stepToward(character *Char, tx, ty, speed int) bool {
	dx, dy := tx-character.X, ty-character.Y
	if dx == 0 && dy == 0 {
		return false
	}
	var first, second int
	hx, vy := DirRight, DirDown
	if dx < 0 {
		hx = DirLeft
	}
	if dy < 0 {
		vy = DirUp
	}
	if MATH_Abs(dx) >= MATH_Abs(dy) {
		first, second = hx, vy
	} else {
		first, second = vy, hx
	}
	for _, d := range []int{first, second} {
		if (d == hx && dx == 0) || (d == vy && dy == 0) {
			continue
		}
		character.Dir = d
		if world.CHAR_Move(character, d, speed, false) == 0 {
			return true
		}
	}
	return false
}

// CHAR_Process – jeden tick postavy: stavy, útok, pronásledování, toulání (CHAR_Process + CHAR_ProcessAI).
func (world *World) CHAR_Process(character *Char) {
	combat := &character.combat
	if combat.cooldown > 0 {
		combat.cooldown--
	}
	if combat.dead {
		combat.deadTicks++
		return
	}
	if character.Kind == KindNPC && character.Team != TeamPlayer && character.Action == ActDead {
		return // NPC položené událostí (příkaz 23, CHARLOC akce 4) leží
	}
	world.CHAR_ProcessCharState(character)
	world.processBuffs(character)
	if !character.Alive() {
		return
	}
	if character.Stunned() {
		if character.Action != ActStand && !combat.attacking {
			character.Action, character.Frame = ActStand, 0
		}
		return
	}
	if character.HasState(StateFear) && !combat.attacking { // CHAR_ProcessAI: strach – náhodné pobíhání
		if character != world.PLAYER_pActivePlayer || world.Tick%2 == 0 {
			d := MATH_GetRandom(0, 3)
			for k := 0; k < 4; k++ {
				if world.CHAR_Move(character, (d+k)%4, moveSpeed, false) == 0 {
					character.Dir = (d + k) % 4
					break
				}
			}
			if character.Action != ActWalk {
				character.Action, character.Frame = ActWalk, 0
			}
		}
		return
	}
	// regenerace HP a MP každé 2 s i v boji (CHARSYSTEM_ProcessAttributeRegen: všem postavám, bez ohledu na cíl)
	combat.regen++
	for kind := range combat.wounds {
		w := &combat.wounds[kind]
		if w.left <= 0 {
			continue
		}
		if w.left--; w.left%15 == 0 && w.dmg > 0 && character.HP > 1 { // jednou za sekundu, nezabije
			world.CHAR_AddDamage(w.src, character, min(w.dmg, character.HP-1), 8, false)
		}
		if w.left == 0 {
			character.CHAR_ResetAttrUpdatedAll() // konec koroze, pavučiny, omrznutí
		}
	}
	if combat.regen >= 30 && character.HP > 0 {
		combat.regen = 0
		infected := character.wounded(woundInfection)
		// Hardcore a infekce: bez regenerace HP; v části bez hrdiny (???, šedá obrazovka) Hardcore regeneraci nebere
		if (character.Team != TeamPlayer || !world.Hardcore() || world.mercBlock || world.MapEffect) && !infected {
			character.CHAR_AddLife(max(character.CHAR_GetAttr(AttrHPRegen), 1))
		}
		character.CHAR_AddMana(max(character.CHAR_GetAttr(AttrMPRegen), 1))
	}
	if combat.attacking {
		world.CHAR_ProcessActiveAnimation(character)
		if character.Frame+1 >= max(character.CHAR_GetAnimationFrame(character.Action), 1) {
			if world.CHAR_RepeatChannelAction(character) {
				return
			}
			combat.attacking = false
			combat.skill, combat.skillTarget = -1, nil
			character.Action, character.Frame = ActStand, 0
			if character.bossState == 9 { // Silver Dragon: po posledním útoku padne
				world.CHARBOSS_FinishDying(character)
				return
			}
			if n := combat.nextSkill; n > 0 { // CHAR_StartActionNext
				combat.nextSkill = 0
				if world.CHAR_StartActionID(character, n-1) == CastOK && combat.attacking && character.Frame == 0 {
					character.Frame = -1 // snímek se na konci ticku posune na 0, akce začne od začátku
				}
			}
		}
		return
	}
	if character.Kind == KindMonster && (character.Team != TeamPlayer || character.controller != nil || character.evMarked && !world.inParty(character)) ||
		character == world.PLAYER_pActivePlayer && character.CHAR_IsInStateGroup(StateGroupSwapPlayer) { // ovládaný hráč bez náhradníka
		world.CHAR_ProcessAIOnCombat(character)
	} else if world.inParty(character) || (character.summoner != nil && character.Team == TeamPlayer) {
		world.partyAI(character)
	}
}

// CHAR_ProcessAIOnCombat – příšera: když hráč přijde na dohled, pronásleduje ho a útočí; jinak se toulá kolem místa zrodu.
func (world *World) CHAR_ProcessAIOnCombat(character *Char) {
	if character.CHAR_IsObject() { // keř, džbán, ruda: jen stojí
		return
	}
	combat := &character.combat
	target := world.CHAR_FindTargetAsAI(character)
	if target == nil && !combat.inCombat && combat.flee > 0 {
		combat.flee--
		world.CHAR_Flee(character, world.PLAYER_pActivePlayer)
		return
	}
	if target == nil && !combat.inCombat {
		// CHAR_ProcessAI: rozhlédnout se (CHAR_LookAroundEnemy), spatřený dostane nenávist úroveň + 10
		if other := world.CHAR_LookAroundEnemy(character); other != nil {
			world.HATESYSTEM_Add(character, other, character.Level+10)
			target = other
		}
	}
	if target != nil && (!target.Alive() || target.Hidden() || MATH_Abs(target.X-character.X) > 14*tile || MATH_Abs(target.Y-character.Y) > 14*tile) {
		world.HATESYSTEM_RemoveCharacterFrom(character, target)
		target = nil
	}
	combat.target = target
	if target == nil && combat.inCombat {
		world.CHAR_StopCombat(character)
	}
	speed := max(character.CHAR_GetAttr(AttrMoveSpeed), 1)
	walk := func(tx, ty int, chase bool) {
		combat.moveAcc += speed
		moved := false
		for combat.moveAcc >= 8 {
			combat.moveAcc -= 8
			if chase && world.CHAR_MoveToTarget(character, tx, ty, 8) || !chase && world.stepToward(character, tx, ty, 8) {
				moved = true
			}
		}
		if moved {
			if character.Action != ActWalk {
				character.Action, character.Frame = ActWalk, 0
			}
		}
	}
	if target != nil {
		// CHARBOSS_ProcessAIOnCombat: bossové mají vlastní skripty
		if combat.cooldown == 0 && CHARBOSS_IsBoss(character.Data) != "" {
			if world.CHARBOSS_ProcessAIOnCombat(character, target) {
				combat.target = target
				return
			}
		} else if combat.cooldown == 0 && len(character.Skills) > 0 && !character.CHAR_IsInStateGroup(StateGroupNoAISkill) && MATH_GetRandom(1, 99) < 30 {
			// CHAR_ProcessAIOnCombat: příšera s dovednostmi je občas použije
			for act := range character.Skills {
				tt := world.Res.Game.T("ACTDATA").U8(act, 2)
				if character.skillCD[act] > 0 || tt == TgtNone {
					continue
				}
				if ACTDATA_NeedTarget(tt) {
					if !world.inSkillRange(character, target, act) {
						continue
					}
					world.CHAR_BeginAction(character, target, act)
				} else {
					world.CHAR_BeginAction(character, character, act)
				}
				combat.target = target
				return
			}
		}
		if character.inRange(target) {
			if combat.cooldown == 0 {
				world.CHAR_StartAction(character, target)
				combat.target = target
			} else {
				character.CHAR_SetDirectionTo(target)
				if character.Action != ActStand {
					character.Action, character.Frame = ActStand, 0
				}
			}
			return
		}
		if px, py := character.X, character.Y; true {
			walk(target.X, target.Y, true)
			// když se k cíli 8× po sobě nedá udělat krok, nepřítel boj vzdá a 3 kroky utíká
			if character.X != px || character.Y != py {
				combat.blocked = 0
			} else if combat.moveAcc < speed && character.Team == TeamEnemy && character.controller == nil {
				if combat.blocked++; combat.blocked >= 8 {
					combat.blocked = 0
					world.CHAR_StopCombat(character)
					combat.flee = 3
				}
			}
		}
		return
	}
	// toulání (CHAR_ProcessFreeWill)
	if combat.wanderGo { // krok za krokem k cíli toulání, pak stát
		x, y := character.X, character.Y
		walk(combat.wanderTo[0], combat.wanderTo[1], false)
		if character.X == x && character.Y == y {
			combat.wanderIdl++
		} else {
			combat.wanderIdl = 0
		}
		if MATH_Abs(character.X-combat.wanderTo[0]) <= 4 && MATH_Abs(character.Y-combat.wanderTo[1]) <= 4 || combat.wanderIdl > 3 {
			combat.wanderGo = false
			character.Action, character.Frame = ActStand, 0
		}
		return
	}
	if combat.wander > 0 {
		combat.wander--
		return
	}
	if character.Action == ActWalk {
		character.Action, character.Frame = ActStand, 0
	}
	// CHAR_Wander (po skončení akce, tj. jednou za cyklus animace stání): 30 % – s 50% šancí se pootočí
	// a zkusí ujít 8–32 px (průměr dvou hodů 1–4 × 8) daným směrem; jinak 30 % – jen se pootočí
	dir := character.Dir
	if MATH_GetRandom(0, 100) <= 29 {
		if MATH_GetRandom(0, 100) <= 49 {
			dir = (dir + 1) & 3
		}
		dist := (MATH_GetRandom(1, 4) + MATH_GetRandom(1, 4)) / 2 * 8
		dx, dy := dirDelta(dir)
		if x, y := character.X+dx*dist, character.Y+dy*dist; world.MAP_IsLineClear(character.X, character.Y, x, y) &&
			!world.MAP_IsBlockingByPixel(x, y) {
			combat.wanderTo = [2]int{x, y}
			combat.wanderGo, combat.wanderIdl = true, 0
			character.Dir = dir
			combat.wander = 0
			return
		}
	} else if MATH_GetRandom(0, 100) <= 29 {
		dir = (dir + 1) & 3
	}
	character.Action, character.Frame = ActStand, 0
	character.Dir = dir
	combat.wander = max(character.CHAR_GetAnimationFrame(ActStand), 4)
}

// CHAR_Flee – krok 8 px směrem od postavy a (obvykle aktivní hráč).
func (world *World) CHAR_Flee(character, actor *Char) {
	if actor == nil {
		return
	}
	dx, dy := character.X-actor.X, character.Y-actor.Y
	if MATH_Abs(dx) >= MATH_Abs(dy) {
		dx, dy = 8*sign(dx), 0
	} else {
		dx, dy = 0, 8*sign(dy)
	}
	if dx == 0 && dy == 0 {
		dx = 8
	}
	if world.stepToward(character, character.X+dx, character.Y+dy, 8) {
		if character.Action != ActWalk {
			character.Action, character.Frame = ActWalk, 0
		}
	} else if character.Action != ActStand {
		character.Action, character.Frame = ActStand, 0
	}
}

// CHAR_PlayHitSound – zvuk zásahu podle třídy zbraně (ITEMCLASS +8 zásah, +10 kritický, +12 minutí),
// příšery MONDATA+33; blok štítem 56, vykrytí 57, bez zbraně 45/44.
func (world *World) CHAR_PlayHitSound(actor, target *Char, res int, magic bool) {
	if actor.Team != TeamPlayer && target.Team != TeamPlayer {
		return
	}
	if actor.Kind == KindMonster {
		if res != HitAbsEvade && res != HitEvade && res != HitDodge {
			world.SOUNDSYSTEM_Play(world.Res.Game.T("MONDATA").S16(actor.Data, 33))
		} else {
			world.SOUNDSYSTEM_Play(55)
		}
		return
	}
	if magic {
		return
	}
	cls := -1
	if it := actor.Equip[EquipWeapon]; it >= 0 {
		cls = world.ItemClass(it)
	}
	itemClass := world.Res.Game.T("ITEMCLASS")
	switch res {
	case HitAbsEvade, HitEvade, HitDodge:
		if cls >= 0 {
			world.SOUNDSYSTEM_Play(itemClass.S16(cls, 12))
		} else {
			world.SOUNDSYSTEM_Play(55)
		}
	case HitParry:
		world.SOUNDSYSTEM_Play(57)
	case HitBlock:
		world.SOUNDSYSTEM_Play(56)
	case HitCritical:
		if cls >= 0 {
			world.SOUNDSYSTEM_Play(itemClass.S16(cls, 10))
		} else {
			world.SOUNDSYSTEM_Play(44)
		}
	default:
		if cls >= 0 {
			world.SOUNDSYSTEM_Play(itemClass.S16(cls, 8))
		} else {
			world.SOUNDSYSTEM_Play(45)
		}
	}
}

// CHAR_IsSkillOpen – je dovednost z řádku SKILLTRAIN odemčená?
func (character *Char) CHAR_IsSkillOpen(train int) bool {
	slot := character.world.Res.Game.T("SKILLTRAIN").U8(train, 8)
	return slot >= 16 || character.SkillOpen>>slot&1 != 0
}

// SkillLevel vrátí úroveň naučené dovednosti (0 = nenaučená).
func (character *Char) SkillLevel(act int) int { return character.Skills[act] }

// ---------- stavy a buffy ----------

// buff – aktivní buff (BUFFDATA): úroveň, zbývající ticky, počet vrstev.
type buff struct {
	id, level, ticks, stack int
	src                     *Char
	tick                    int
}

// CHAR_CreateBuff – trvání = vzorec BUFFDATA+2 (a = úroveň) × 15 ticků.
func (world *World) CHAR_CreateBuff(src, target *Char, id, level int) {
	buffData := world.Res.Game.T("BUFFDATA")
	if target == nil || id < 0 || id >= buffData.Count || !target.Alive() {
		return
	}
	if id == 64 && target.Level > 99 { // CHAR_CreateBuff: posílení 64 ne nad úroveň 99
		return
	}
	if target.Kind == KindMonster && world.Res.Game.T("MONDATA").U8(target.Data, 4) == 10 { // imunní příšery
		return
	}
	maxStack := buffData.U8(id, 0) >> 2
	stack := 0
	for i, activeBuff := range target.buffs {
		if activeBuff.id == id {
			if level < activeBuff.level { // slabší posílení silnější nepřepíše
				return
			}
			stack = activeBuff.stack
			target.buffs = append(target.buffs[:i], target.buffs[i+1:]...)
			break
		}
	}
	if maxStack > stack {
		stack++
	}
	stack = max(stack, 1)
	dur := CAL_Calculate(world.formula(buffData.U16(id, 2)), level) * 15
	target.buffs = append(target.buffs, &buff{id: id, level: level, ticks: dur, stack: stack, src: src})
	target.CHAR_ResetAttrUpdatedAll()
	// BUFFUNIT druh 4: posílení nastaví stav na dobu svého trvání (Mind Control Boha temnoty → stav 19,
	// Inner Darkness → 17); dřív se nedělo nic a druhá fáze bosse hned skončila
	buffUnit := world.Res.Game.T("BUFFUNIT")
	first, n := buffData.U8(id, 4), buffData.U8(id, 5)
	for u := first; u < first+n; u++ {
		switch buffUnit.S8(u, 0) {
		case 4:
			world.CHAR_SetCharState(src, target, buffUnit.S8(u, 1), max(dur/15, 1))
		case 2: // CHAR_InitializeFromBuff: posílení bez opakování (BUFFDATA+0 bez bitu 1) změní život hned
			if buffData.U8(id, 0)&2 != 0 || !target.Alive() {
				continue
			}
			cur := target.HP
			next := UTIL_Calculate(buffUnit.S8(u, 2), cur, CAL_Calculate(world.formula(buffUnit.U16(u, 3)), level)*stack)
			if id == 51 { // blesk za špatnou odpověď (příkaz 66): třetina max. života (port; originál 50 × úroveň)
				next = cur - target.CHAR_GetAttr(AttrMaxHP)/3
			}
			if next < cur {
				world.CHAR_AddDamage(src, target, min(cur-next, cur-1), 8, false) // neumře, jen zraní
			} else if next > cur {
				target.CHAR_AddLife(next - cur)
			}
		}
	}
	if e := buffData.S8(id, 6); e >= 0 {
		world.CHAR_AddActEffect(src, target, e)
	}
}

// processBuffs – odpočet buffů a stavů, poškození v čase (BUFFUNIT druh 2).
func (world *World) processBuffs(character *Char) {
	gameData := world.Res.Game
	buffData := gameData.T("BUFFDATA")
	keep := character.buffs[:0]
	changed := false
	for _, activeBuff := range character.buffs {
		activeBuff.ticks--
		activeBuff.tick++
		// CHAR_ApplyDot: jen posílení s BUFFDATA+0 bit 1, jednou za BUFFDATA+1 sekund
		if period := buffData.U8(activeBuff.id, 1) * 15; buffData.U8(activeBuff.id, 0)&2 != 0 && period > 0 &&
			activeBuff.tick%period == 0 && character.Alive() {
			world.CHAR_ApplyDot(character, activeBuff)
		}
		if activeBuff.ticks > 0 {
			keep = append(keep, activeBuff)
		} else {
			changed = true
		}
	}
	character.buffs = keep
	if changed {
		character.CHAR_ResetAttrUpdatedAll()
	}
	for act, cd := range character.skillCD {
		if cd <= 1 {
			delete(character.skillCD, act)
		} else {
			character.skillCD[act] = cd - 1
		}
	}
}

// Stunned – postava nemůže jednat (skupina stavů CHAR_ProcessAI: spánek, omráčení, zmrazení …).
func (character *Char) Stunned() bool { return character.CHAR_IsInStateGroup(StateGroupNoAI) }

// ---------- sesílání dovedností ----------

// CastResult – proč nešlo dovednost použít.
type CastResult int

const (
	CastOK CastResult = iota
	CastNotLearned
	CastNoMana
	CastCooldown
	CastNoTarget
	CastBusy
)

// CHAR_StartActionID – použije dovednost: zkontroluje manu, odpočet a cíl a spustí animaci.
func (world *World) CHAR_StartActionID(character *Char, act int) CastResult {
	lvl := character.Skills[act]
	if lvl <= 0 {
		return CastNotLearned
	}
	if character.Stunned() || !character.Alive() {
		return CastBusy
	}
	if character.combat.attacking { // CHAR_SetNextAction: po dokončení útoku
		if character.skillCD[act] > 0 {
			return CastCooldown
		}
		character.combat.nextSkill = act + 1
		return CastOK
	}
	if character.skillCD[act] > 0 {
		return CastCooldown
	}
	if world.CHAR_GetActionState(character, act) == 3 { // zapomnění (stav 8)
		return CastBusy
	}
	mana := world.ACTDATA_GetMana(act, lvl)
	if character.MP < mana {
		return CastNoMana
	}
	actData := world.Res.Game.T("ACTDATA")
	var target *Char
	switch actData.U8(act, 2) {
	case TgtEnemy, TgtEnemy2, TgtAreaEnemy, TgtRain, TgtBest:
		target = world.nearestEnemy(character, max(actData.U8(act, 5)/2+2, 6))
		if target == nil {
			return CastNoTarget
		}
		if !world.inSkillRange(character, target, act) {
			// dojít k cíli a pak seslat
			character.combat.target = target
			character.combat.pendingSkill = act
			return CastOK
		}
	default:
		target = character
	}
	world.CHAR_BeginAction(character, target, act)
	return CastOK
}

func (world *World) inSkillRange(character, target *Char, act int) bool {
	return character.inActRange(target, act)
}

func (world *World) CHAR_BeginAction(character, target *Char, act int) {
	lvl := character.Skills[act]
	cheat := character.Team == TeamPlayer // cheaty z okna F11 platí pro družinu
	if character.Kind != KindMonster && !(cheat && world.CheatMana) {
		character.MP -= world.ACTDATA_GetMana(act, lvl)
	}
	character.skillCD[act] = world.CHAR_GetActionCoolTime(character, act)
	if cheat && world.CheatNoCooldown {
		character.skillCD[act] = 0
	}
	character.combat.pendingSkill = -1
	if target != character {
		character.CHAR_SetDirectionTo(target)
		character.combat.target = target
	}
	action := act
	if character.CHAR_FindAnimationDefine(act) < 0 {
		action = character.CHAR_GetDefaultAttack()
	}
	n := world.CHAR_BeginActionEx(character, target, act, action, lvl)
	character.combat.cooldown = max(character.combat.cooldown, n)
}

// CHAR_BeginActionEx – CHAR_SetAction: spustí animaci action pro akci act. Účinek akce se provede
// na „aktivním“ snímku z ACTIVEANIMATION (ANIMATIONDEFINE+8), efekty švihu na snímcích +3/+6.
// Vrací délku animace.
func (world *World) CHAR_BeginActionEx(character, target *Char, act, action, lvl int) int {
	n := character.CHAR_GetAnimationFrame(action)
	if n == 0 {
		n = 4
	}
	combat := &character.combat
	character.Action, character.Frame = action, 0
	combat.attacking = true
	combat.skill, combat.skillTarget, combat.skillLevel = act, target, lvl
	combat.active = -1
	combat.activeDone, combat.eff1Done, combat.eff2Done = false, false, false
	combat.shots = 0
	combat.rushFromX, combat.rushFromY = character.X, character.Y
	combat.rushToX, combat.rushToY = character.X, character.Y
	combat.rushFail = false
	if d := character.CHAR_FindAnimationDefine(action); d >= 0 {
		combat.active = world.Res.Game.T("ANIMATIONDEFINE").S16(d, 8)
	}
	return n
}

// CHAR_ProcessActiveAnimation – část CHAR_Process: na aktivním snímku (ACTIVEANIMATION+0) provede
// CHAR_ProcessAction; na snímcích +3 a +6 přidá efekty švihu +1/+4 (s variantou podle směru,
// UTIL_GetDirectionFrame) do horního seznamu. Některé dovednosti mají vlastní zpracování
// (opakované výstřely, déšť šípů, víření, skok za záda, výpad …).
func (world *World) CHAR_ProcessActiveAnimation(character *Char) {
	combat := &character.combat
	activeAnimation := world.Res.Game.T("ACTIVEANIMATION")
	f := character.Frame + 1 // snímek po posunu (CHAR_SetFrameNum)
	done := false
	switch combat.skill {
	case 62:
		world.CHAR_ProcessMultiShot(character, f)
		done = true
	case 20, 149, 183, 187:
		world.CHAR_ProcessStormSwhirl(character, f)
		done = true
	case 68:
		world.CHAR_ProcessArrowRain(character, f)
		done = true
	case 48:
		world.CHAR_ProcessShadowAttack(character, f)
		done = true
	case 11:
		world.CHAR_ProcessDoubleAttack(character, f)
		done = true
	case 99, 160:
		world.CHAR_ProcessMissileStorm(character, f)
		done = true
	case 52:
		world.CHAR_ProcessPoisonKill(character, f)
		done = true
	case 14:
		world.CHAR_ProcessCrazyRush(character, f)
		done = true
	}
	if combat.active < 0 || combat.active >= activeAnimation.Count {
		// animace bez ACTIVEANIMATION (náhradní animace): účinek v polovině
		if !done && !combat.activeDone && f >= max(character.CHAR_GetAnimationFrame(character.Action), 2)/2 {
			combat.activeDone = true
			world.CHAR_ProcessAction(character)
			combat.shots++
		}
		return
	}
	if !done && !combat.activeDone && f >= activeAnimation.S8(combat.active, 0) {
		combat.activeDone = true
		world.CHAR_ProcessAction(character)
		combat.shots++
	}
	flip := character.Dir == DirLeft
	if e := activeAnimation.S16(combat.active, 1); e >= 0 && !combat.eff1Done && f >= activeAnimation.S8(combat.active, 3) {
		combat.eff1Done = true
		world.EFFECTSYSTEM_AddEffect(e+UTIL_GetDirectionFrame(character.Dir), character.X, character.Y, EffectListTop, flip)
	}
	if e := activeAnimation.S16(combat.active, 4); e >= 0 && !combat.eff2Done && f >= activeAnimation.S8(combat.active, 6) {
		combat.eff2Done = true
		world.EFFECTSYSTEM_AddEffect(e+UTIL_GetDirectionFrame(character.Dir), character.X, character.Y, EffectListTop, flip)
	}
}

// CHAR_SetFrameNum – skok animace na snímek f (zobrazí se v příštím ticku).
func (character *Char) CHAR_SetFrameNum(f int) { character.Frame = f - 1 }

// defaultActiveFrame – aktivní snímek animace běžného útoku (pro Double/Shadow Attack).
func (world *World) defaultActiveFrame(character *Char) int {
	d := character.CHAR_FindAnimationDefine(character.CHAR_GetDefaultAttack())
	if d < 0 {
		return -1
	}
	ai := world.Res.Game.T("ANIMATIONDEFINE").S16(d, 8)
	if ai < 0 {
		return -1
	}
	return world.Res.Game.T("ACTIVEANIMATION").S8(ai, 0)
}

// CHAR_ProcessMultiShot – Multi Shot: na snímku 9 vystřelí šíp na další cíl v okolí (střídavě),
// na snímku 10 se vrací na 8, dokud počet výstřelů nedosáhne atributu 81.
func (world *World) CHAR_ProcessMultiShot(character *Char, f int) {
	combat := &character.combat
	if combat.shots >= character.CHAR_GetAttr(81) {
		return
	}
	switch f {
	case 10:
		character.CHAR_SetFrameNum(8)
	case 9:
		rng := world.Res.Game.T("ACTDATA").U8(62, 5) + character.CHAR_GetAttr(61)
		list := world.CHAR_MakeTargetList(character, combat.skillTarget, character.X, character.Y, TgtAreaSelf, rng)
		target := combat.skillTarget
		if len(list) > 0 {
			target = list[combat.shots%len(list)]
		}
		if target == nil {
			combat.attacking = false
			character.Action, character.Frame = ActStand, 0
			return
		}
		combat.target = target
		character.CHAR_SetDirectionTo(target)
		if world.ACTTRANSSYSTEM_Make(character, target, 62, combat.skillLevel) != nil {
			combat.shots++
		}
	}
}

// CHAR_ProcessMissileStorm – Missile Storm: na snímku 7 střela na cíl (každá druhá/třetí posunutá
// o 24 px kolmo ke směru), na snímku 9 návrat na 6, dokud výstřelů < atribut 81.
func (world *World) CHAR_ProcessMissileStorm(character *Char, f int) {
	combat := &character.combat
	if combat.shots >= character.CHAR_GetAttr(81) {
		return
	}
	switch f {
	case 9:
		character.CHAR_SetFrameNum(6)
	case 7:
		target := combat.skillTarget
		var tr *ACTTRANS
		if target != nil {
			tr = world.ACTTRANSSYSTEM_Make(character, target, combat.skill, combat.skillLevel)
		}
		if tr == nil {
			combat.attacking = false
			character.Action, character.Frame = ActStand, 0
			return
		}
		m := combat.shots % 3
		if character.Dir == DirLeft || character.Dir == DirRight {
			if m == 1 {
				tr.Y -= 24
			} else if m == 2 {
				tr.Y += 24
			}
		} else {
			if m == 1 {
				tr.X -= 24
			} else if m == 2 {
				tr.X += 24
			}
		}
		combat.shots++
	}
}

// arrowRainCells – CHAR_ProcessArrowRain: pořadí buněk mřížky 3×4 pro čtyři po sobě jdoucí snímky.
var arrowRainCells = [4][3]int{{3, 7, 5}, {6, 8, 4}, {9, 11, 1}, {10, 2, 0}}

// CHAR_ProcessArrowRain – Arrow Shower: každý snímek tři dopadající šípy (animace 1551) v náhodných
// místech mřížky kolem sesilatele; účinek na snímku 8.
func (world *World) CHAR_ProcessArrowRain(character *Char, f int) {
	for _, cell := range arrowRainCells[f&3] {
		x := character.X + (cell%3-1)*42 - 32
		y := character.Y + 42*(cell/3) - 84
		world.EFFECTSYSTEM_AddEffect(1551, MATH_GetRandom(x, x+69), MATH_GetRandom(y, y+69), EffectListTop, false)
	}
	if f == 8 {
		world.CHAR_ProcessAction(character)
	}
}

// CHAR_ProcessStormSwhirl – víření (Storm Whirl, Tornado …): každý 4. snímek (f%4 == 2) efekt švihu
// a jeden zásah, až do 3 snímků před koncem animace.
func (world *World) CHAR_ProcessStormSwhirl(character *Char, f int) {
	combat := &character.combat
	if f%4 != 2 || f >= character.CHAR_GetAnimationFrame(character.Action)-3 {
		return
	}
	if activeAnimation := world.Res.Game.T("ACTIVEANIMATION"); combat.active >= 0 && combat.active < activeAnimation.Count {
		if e := activeAnimation.S16(combat.active, 1); e >= 0 {
			world.EFFECTSYSTEM_AddEffect(e+UTIL_GetDirectionFrame(character.Dir), character.X, character.Y, EffectListTop, character.Dir == DirLeft)
		}
	}
	world.CHAR_ProcessAction(character)
}

// CHAR_ProcessShadowAttack – Shadow Attack: na aktivním snímku běžného útoku skočí za záda cíle
// (CHAR_FindCharacterBackLocation) a zasáhne.
func (world *World) CHAR_ProcessShadowAttack(character *Char, f int) {
	combat := &character.combat
	if f != world.defaultActiveFrame(character) {
		return
	}
	if target := combat.skillTarget; target != nil {
		if x, y, ok := world.CHAR_FindCharacterBackLocation(character, target); ok {
			character.X, character.Y, character.PX, character.PY = x, y, x, y
			character.CHAR_SetDirectionTo(target)
			world.CHAR_ProcessAction(character)
		}
	}
}

// CHAR_FindCharacterBackLocation – volné místo za zády cíle (proti směru, kam se dívá).
func (world *World) CHAR_FindCharacterBackLocation(character, target *Char) (int, int, bool) {
	for _, d := range []int{16, 12, 8} {
		x, y := dirStep(target.X, target.Y, target.Dir, -d)
		if !world.MAP_IsBlockingByPixel(x, y) {
			return x, y, true
		}
	}
	return 0, 0, false
}

// CHAR_ProcessDoubleAttack – Double Attack: zásah na aktivním snímku běžného útoku a druhý zásah
// zbraní v druhé ruce na aktivním snímku vlastní animace (jen se zbraní s ITEMCLASS+2 bit1).
func (world *World) CHAR_ProcessDoubleAttack(character *Char, f int) {
	combat := &character.combat
	da := world.defaultActiveFrame(character)
	if da < 0 {
		return
	}
	if f == da {
		world.CHAR_ProcessAction(character)
		return
	}
	activeAnimation := world.Res.Game.T("ACTIVEANIMATION")
	if f < da || combat.active < 0 || combat.active >= activeAnimation.Count || f != activeAnimation.S8(combat.active, 0) {
		return
	}
	item := character.equipItems[EquipOffhand]
	if item == nil || combat.skillTarget == nil {
		return
	}
	gameData := world.Res.Game
	if gameData.T("ITEMCLASS").U8(gameData.T("ITEMDATA").U8(item.ID, 2), 2)&2 == 0 {
		return
	}
	world.CHAR_Act_DD(character, combat.skillTarget, combat.skill, world.ITEM_GetDamage(item), false)
}

// CHAR_ProcessPoisonKill – Poison Kill: běžný zásah; je-li cíl otrávený a sesilatel umí akci 49,
// otrava vybuchne na nepřátele kolem cíle (CHAR_ProcessActionDirect akce 49).
func (world *World) CHAR_ProcessPoisonKill(character *Char, f int) {
	combat := &character.combat
	activeAnimation := world.Res.Game.T("ACTIVEANIMATION")
	if combat.active < 0 || combat.active >= activeAnimation.Count || f != activeAnimation.S8(combat.active, 0) {
		return
	}
	world.CHAR_ProcessAction(character)
	combat.shots++
	target := combat.skillTarget
	if target == nil || !target.HasState(StatePoison) {
		return
	}
	lvl := character.Skills[49]
	if lvl <= 0 {
		return
	}
	for _, other := range world.CHAR_MakeTargetList(character, target, target.X, target.Y, TgtAreaSelf, 6) {
		world.processActUnits(character, 49, lvl, other.X, other.Y, 6, func(int) *Char { return other })
	}
}

// CHAR_ProcessCrazyRush – Raging Charge: snímek 0 najde místo u cíle (je-li dál než 3 buňky),
// snímek 2 přesun, snímek 3 zásah (poškození roste s uraženou vzdáleností).
func (world *World) CHAR_ProcessCrazyRush(character *Char, f int) {
	combat := &character.combat
	switch f {
	case 1:
		combat.rushFromX, combat.rushFromY = character.X, character.Y
		combat.rushToX, combat.rushToY = character.X, character.Y
		target := combat.skillTarget
		if target == nil {
			return
		}
		end, ok := world.rushLanding(character, target)
		combat.rushFail = !ok // cíl mezitím utekl za překážku: skok ani zásah
		if ok {
			combat.rushToX, combat.rushToY = end[0], end[1]
		}
		character.CHAR_SetDirectionTo(target)
	case 2:
		character.X, character.Y = combat.rushToX, combat.rushToY
	case 3:
		if !combat.rushFail {
			world.CHAR_ProcessAction(character)
		}
		combat.shots++
	}
}

// UTIL_GetDirectionFrame – varianta animace podle směru (dolů 0, doleva/doprava 1, nahoru 2).
func UTIL_GetDirectionFrame(dir int) int {
	if dir >= 0 && dir <= 3 {
		return [4]int{0, 1, 2, 1}[dir]
	}
	return 2
}

// CHAR_ProcessAction – ACTDATA+7 druh 0 nic, 2 střely (ACTTRANSSYSTEM_Make pro
// každý cíl), jinak okamžitý účinek + efekty sesilatele (+23/+24), otřes (+10 bit3) a vibrace (+11)
// u hráče; zruší úkryt (stav 6) při +10 bit2 a přehraje zvuk +26 (hlasitost 100 hráč, 30 ostatní).
func (world *World) CHAR_ProcessAction(character *Char) {
	combat := &character.combat
	act := combat.skill
	actData := world.Res.Game.T("ACTDATA")
	if act < 0 || act >= actData.Count {
		return
	}
	target := combat.skillTarget
	if target == nil {
		target = combat.target
	}
	hiding := character.HasState(StateHiding) && actData.U8(act, 10)&4 != 0
	switch actData.U8(act, 7) {
	case 0:
		return
	case 2:
		for _, other := range world.CHAR_MakeTargetList(character, target, character.X, character.Y, actData.U8(act, 2), actData.U8(act, 5)) {
			world.ACTTRANSSYSTEM_Make(character, other, act, combat.skillLevel)
		}
	default:
		world.CHAR_ProcessActionDirect(character, act, combat.skillLevel, target)
		if e := actData.S8(act, 23); e >= 0 {
			world.CHAR_AddActEffect(character, character, e)
		}
		if e := actData.S8(act, 24); e >= 0 {
			world.CHAR_AddActEffect(character, character, e)
		}
		if character == world.PLAYER_pActivePlayer || (character.Kind == KindMonster && (character.Data == 296 || character.Data == 186 || character.Data == 443 || character.Data == 424)) {
			if actData.U8(act, 10)&8 != 0 {
				world.MAP_SetShake(1)
			}
			if v := actData.U8(act, 11); v != 0 {
				VIBRATION_Play(v)
			}
		}
	}
	if hiding {
		world.CHAR_RemoveState(character, StateHiding)
	}
	if snd := actData.S16(act, 26); snd >= 0 {
		vol := 30
		if character == world.PLAYER_pActivePlayer {
			vol = 100
		}
		world.SOUNDSYSTEM_PlayWithVolume(snd, vol)
	}
}

// CHAR_ProcessActionDirect – jednotky akce kolem sesilatele v dosahu
// CHAR_GetActDistance (ACTDATA+5 + atribut 61, v osmipixelech).
func (world *World) CHAR_ProcessActionDirect(actor *Char, act, lvl int, primary *Char) {
	rng := world.Res.Game.T("ACTDATA").U8(act, 5) + actor.CHAR_GetAttr(61)
	world.processActUnits(actor, act, lvl, actor.X, actor.Y, rng, func(typ int) *Char {
		// akce kolem sesilatele, jejíž jednotka míří na hlavní cíl (Mind Control a Inner Darkness Boha temnoty):
		// hlavní cíl je cíl boje, ne sesilatel – jinak si boss posílení dával sám sobě
		if primary == actor && (typ == TgtEnemy || typ == TgtEnemy2) && actor.combat.target != nil {
			return actor.combat.target
		}
		return primary
	})
}

// processActUnits – společné jádro CHAR_ProcessActionDirect a CHAR_ProcessActionDirectByActTrans:
// pro každou jednotku ACTUNIT seznam cílů (nový při změně typu cíle), výpočet vzorců (CAL),
// CHAR_ProcessActUnit a efekt jednotky (+9). Cíl, na kterém jednotka selhala (minul), se dalšími
// jednotkami přeskočí (kromě druhů 10 a 11).
func (world *World) processActUnits(actor *Char, act, lvl, x, y, rng int, primary func(typ int) *Char) {
	gameData := world.Res.Game
	actData, actUnit := gameData.T("ACTDATA"), gameData.T("ACTUNIT")
	b := world.baseLevel(act)
	first, n := actData.U16(act, 16), actData.U8(act, 18)
	var targets, failed []*Char
	lastTyp := -2
	for u := first; u < first+n; u++ {
		kind := actUnit.S8(u, 0)
		if typ := actUnit.U8(u, 1); typ != lastTyp {
			lastTyp = typ
			targets = world.CHAR_MakeTargetList(actor, primary(typ), x, y, typ, rng)
		}
		val := CAL_Calculate(world.formula(actUnit.U16(u, 5)), lvl, b)
		add := CAL_Calculate(world.formula(actUnit.U16(u, 7)), lvl, b)
		eff := actUnit.S8(u, 9)
		switch kind {
		case 8: // CHAR_Act_Summon (jednou za akci)
			world.CHAR_Act_Summon(actor, actUnit.S8(u, 4))
			continue
		case 13: // CHAR_Act_SummonBomb: vyvolané bytosti (cíle jednotky, jinak všechny) vybuchnou
			bombs := []*Char{}
			for _, target := range targets {
				if target.summoner == actor {
					bombs = append(bombs, target)
				}
			}
			if len(bombs) == 0 {
				for _, character := range world.CHARSYSTEM_pPool {
					if character.summoner == actor && character.Alive() {
						bombs = append(bombs, character)
					}
				}
			}
			for _, summon := range bombs {
				world.CHAR_Act_SummonBomb(actor, summon, val)
			}
			continue
		}
		if act == 14 { // Raging Charge: poškození podle uražené vzdálenosti
			combat := &actor.combat
			add = (MAP_GetWaitCoordDistance(combat.rushFromX, combat.rushFromY, combat.rushToX, combat.rushToY)*100 + 800) * add / 1000
		}
	next:
		for _, target := range targets {
			if target == nil || target.removed {
				continue
			}
			if kind != UnitSetAttr && kind != UnitResetAtt {
				for _, f := range failed {
					if f == target {
						continue next
					}
				}
			}
			if world.CHAR_ProcessActUnit(actor, target, act, kind, actUnit.S8(u, 3), actUnit.S8(u, 4), val, add) {
				if eff >= 0 {
					world.CHAR_AddEffect(actor, target, eff)
				}
			} else if len(failed) < 16 {
				failed = append(failed, target)
			}
		}
	}
	// port (přání hráče): Poison Twister (140) Adely a ostatních Medus zasažené i otráví – stav a jed
	// z jednotek Aela's Snake (akce 151); v datech originálu je to jen poškození
	if act == 140 {
		poison := actData.U16(151, 16)
		for _, target := range targets {
			if target == nil || target.removed || !target.Alive() || slices.Contains(failed, target) {
				continue
			}
			for u := poison + 1; u < poison+actData.U8(151, 18); u++ {
				val := CAL_Calculate(world.formula(actUnit.U16(u, 5)), lvl, world.baseLevel(151))
				add := CAL_Calculate(world.formula(actUnit.U16(u, 7)), lvl, world.baseLevel(151))
				world.CHAR_ProcessActUnit(actor, target, 151, actUnit.S8(u, 0), actUnit.S8(u, 3), actUnit.S8(u, 4), val, add)
			}
		}
	}
}

// CHAR_ProcessActUnit – jedna jednotka akce na jeden cíl. Vrací false, když
// jednotka nezasáhla (minutí, neprošlá šance buffu) – cíl se pak dalšími jednotkami přeskočí.
//
//	0 fyzické poškození (+ atribut 48: šance ‰ na druhý úder), 1 magické poškození, 2 buff (šance add ‰),
//	3 stav (šance val ‰, trvání add s; Frost Nova 69 + akce 76 přidá buff 63), 5 léčení (+ atribut 65:
//	šance na buff 29 síly atributu 66), 8 vyvolání, 10 dočasné nastavení atributu sesilatele,
//	11 zrušení dočasného atributu, 12 vynulování odpočtu dovednosti cíle, 13 výbuch vyvolaných.
func (world *World) CHAR_ProcessActUnit(actor, target *Char, act, kind, p0, op, val, add int) bool {
	if target == nil || actor == nil || actor.removed {
		return false
	}
	if target.HasState(StateInvincible) && actor.CHAR_IsHostile(target) {
		return false
	}
	dmg := 0
	switch kind {
	case UnitPhysical:
		dmg = UTIL_Calculate(op, world.CHAR_GetAttackDamage(actor, false), val) + add
		if !world.CHAR_Act_DD(actor, target, act, dmg, false) {
			return false
		}
		if v := actor.CHAR_GetAttr(AttrSecondHit); v > 0 && MATH_GetRandom(1, 999) < v {
			world.CHAR_Act_DD(actor, target, ActAttack, dmg, false)
		}
	case UnitMagic:
		dmg = UTIL_Calculate(op, world.CHAR_GetAttackDamage(actor, true), val) + add
		if !world.CHAR_Act_DD(actor, target, act, dmg, true) {
			return false
		}
	case UnitBuff:
		if add != 1000 && MATH_GetRandom(1, 999) >= add {
			return false
		}
		world.CHAR_CreateBuff(actor, target, p0, val)
	case UnitState:
		world.CHAR_Act_State(actor, target, p0, add, val)
		if act == 69 {
			if l := actor.Skills[76]; l > 0 {
				world.CHAR_CreateBuff(actor, target, 63, l)
			}
		}
	case UnitHeal:
		world.CHAR_Act_Heal(actor, target, UTIL_Calculate(op, actor.CHAR_GetAttr(p0), val)+add)
		if v := actor.CHAR_GetAttr(AttrHealBuffChance); v > 0 && MATH_GetRandom(1, 999) < v {
			world.CHAR_CreateBuff(actor, target, 29, actor.CHAR_GetAttr(AttrHealBuffLevel))
		}
	case 8:
		world.CHAR_Act_Summon(actor, op)
	case UnitSetAttr:
		actor.CHAR_SetAttribute(p0, UTIL_Calculate(op, actor.CHAR_GetAttr(p0), val))
	case UnitResetAtt:
		actor.CHAR_ResetAttrUpdated(p0)
	case UnitResetCD:
		if MATH_GetRandom(1, 999) < val {
			delete(target.skillCD, p0)
		}
	case 13:
		world.CHAR_Act_SummonBomb(actor, target, val)
	}
	if actor.HasState(StateDestruction) && kind <= UnitMagic { // zpětný úder do sebe
		world.CHAR_AddDamage(actor, actor, dmg, -1, false)
	}
	if actor.HasState(StateBlood) {
		if state := actor.CHAR_FindCharState(StateBlood); state != nil && state.Src != nil && state.Src.Data == target.Data && target.Kind == KindMonster {
			world.CHAR_Act_Heal(actor, target, int(world.Res.Game.T("MONDATA").U32(target.Data, 7))*4/100)
		}
	}
	return true
}

// CHAR_Act_Heal – léčení × atribut 63 (‰) sesilatele; nepřátelé, kteří léčeného
// napadají, získají nenávist k léčiteli.
func (world *World) CHAR_Act_Heal(actor, target *Char, amount int) {
	if target == nil || !target.Alive() || target.HP <= 0 {
		return
	}
	amount = actor.CHAR_GetAttr(63) * amount / 1000
	if amount <= 0 {
		return
	}
	target.CHAR_AddLife(amount)
	world.INSTANTMSGSYSTEM_Add(target, fmt.Sprint("+", amount), color.RGBA{120, 255, 120, 255})
	k := world.Res.Game.T("CONST").S16(1, 0)
	hate := actor.CHAR_GetAttr(78) * amount * k / 100000
	for _, other := range world.CHARSYSTEM_pPool {
		if other.Alive() && other.CHAR_IsHostile(target) && other.combat.target == target {
			world.HATESYSTEM_Add(other, actor, hate)
		}
	}
}

// CHAR_CanCatchTarget – mode 0 nepřítel (ne skrytý), 1 spojenec (viditelný),
// 2 kdokoli kromě neutrálních NPC; rng > 0 omezuje vzdálenost od (x, y) v osmipixelech.
func (world *World) CHAR_CanCatchTarget(actor, character *Char, mode, rng, x, y int) bool {
	if character == nil || !character.Alive() || character.Hidden() {
		return false
	}
	switch mode {
	case 0:
		if character.HasState(StateHiding) || !actor.CHAR_IsHostile(character) {
			return false
		}
	case 1:
		if !actor.CHAR_IsFriendly(character) {
			return false
		}
	case 2:
		if character.Team == TeamNPC {
			return false
		}
	}
	if rng <= 0 {
		return true
	}
	return MAP_GetWaitCoordDistance(x, y, character.X, character.Y) <= rng
}

// CHAR_IsFriendly – stejná strana (hráčova družina a spojenci, nebo nepřátelé mezi sebou).
func (character *Char) CHAR_IsFriendly(other *Char) bool {
	return character.Team == other.Team && character.Team != TeamNPC
}

// CHAR_MakeTargetList – typ cíle (ACTDATA+2 / ACTUNIT+1)
//
//	1 sesilatel, 2 a 8 hlavní cíl, 3 nepřátelé kolem (x, y), 4 nejraněnější spojenec v dosahu,
//	5 spojenci kolem (x, y), 6 nejlepší cíl, na který ještě nikdo neútočí, 7 všichni kolem,
//	9 nepřátelé do 3 buněk od cíle sesilatele, 10 postavy ovládnuté sesilatelem (stav 12),
//	11 hlavní cíl, bez něj nepřátelé v kruhu kolem (x, y).
func (world *World) CHAR_MakeTargetList(actor, primary *Char, x, y, typ, rng int) []*Char {
	var out []*Char
	area := func(mode, r, cx, cy int) {
		for _, character := range world.CHARSYSTEM_pPool {
			if world.CHAR_CanCatchTarget(actor, character, mode, r, cx, cy) {
				out = append(out, character)
				if len(out) >= 16 {
					return
				}
			}
		}
	}
	switch typ {
	case 1:
		return []*Char{actor}
	case 2, 8:
		if primary != nil {
			return []*Char{primary}
		}
	case 3:
		area(0, rng, x, y)
	case 4:
		if target := world.CHAR_SelectHealTarget(actor, rng); target != nil {
			return []*Char{target}
		}
	case 5:
		area(1, rng, x, y)
	case 6:
		target := world.CHAR_FindBestTarget(actor)
		if target != nil && world.CHAR_FindAttackCharacter(target) == nil {
			return []*Char{target}
		}
		for _, character := range world.CHARSYSTEM_pPool {
			if character != target && world.CHAR_CanCatchTarget(actor, character, 0, rng, x, y) {
				return []*Char{character}
			}
		}
		if target != nil {
			return []*Char{target}
		}
	case 7:
		area(2, rng, x, y)
	case 9:
		cx, cy := x, y
		if target := actor.combat.target; target != nil && target.Alive() && world.CHAR_GetDistance(actor, target) <= rng {
			cx, cy = target.X, target.Y
		}
		area(0, 3, cx, cy)
	case 10:
		for _, character := range world.CHARSYSTEM_pPool {
			if character.Alive() && character.controller == actor {
				out = append(out, character)
			}
		}
	case 11:
		if primary != nil {
			return []*Char{primary}
		}
		r2 := rng * 8 * rng * 8
		for _, character := range world.CHARSYSTEM_pPool {
			if character.Alive() && !character.Hidden() && !actor.CHAR_IsFriendly(character) && character.Team != TeamNPC {
				dx, dy := character.X-x, character.Y-y
				if dx*dx+dy*dy <= r2 {
					out = append(out, character)
				}
			}
		}
	}
	return out
}

// CHAR_SelectHealTarget – spojenec v dosahu s nejnižším podílem života (bez raněných sesilatel).
func (world *World) CHAR_SelectHealTarget(actor *Char, rng int) *Char {
	best, bestPct := actor, 100
	for _, character := range world.CHARSYSTEM_pPool {
		if !character.Alive() || character.Hidden() || !actor.CHAR_IsFriendly(character) || world.CHAR_GetDistance(actor, character) > rng {
			continue
		}
		if pct := character.HP * 100 / max(character.CHAR_GetAttr(AttrMaxHP), 1); pct < bestPct {
			best, bestPct = character, pct
		}
	}
	return best
}

// CHAR_FindBestTarget – nejbližší nepřítel v dohledu (CHAR_GetSight = atribut 29 + 61).
func (world *World) CHAR_FindBestTarget(actor *Char) *Char {
	sight := (actor.CHAR_GetAttr(29) + actor.CHAR_GetAttr(61)) * 8
	var best *Char
	bestScore := 0
	for _, character := range world.CHARSYSTEM_pPool {
		if !world.CHAR_CanCatchTarget(actor, character, 0, sight, actor.X, actor.Y) {
			continue
		}
		if sc := sight - MATH_GetDistance(actor.X, actor.Y, character.X, character.Y); sc > bestScore {
			best, bestScore = character, sc
		}
	}
	return best
}

// CHAR_FindAttackCharacter – kdo z protistrany právě útočí na t.
func (world *World) CHAR_FindAttackCharacter(target *Char) *Char {
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Alive() && character.combat.target == target && character.Team != TeamNPC && character.Team != target.Team && character.combat.attacking {
			return character
		}
	}
	return nil
}

// CHAR_GetDistance – vzdálenost dvou postav v osmipixelech (+2 za velikost postav).
func (world *World) CHAR_GetDistance(actor, other *Char) int {
	if actor == nil || other == nil {
		return 0
	}
	return MAP_GetWaitCoordDistance(actor.X, actor.Y, other.X, other.Y)
}

// CHAR_GetAttackDamage – poškození útoku (fyzické nebo magické).
func (world *World) CHAR_GetAttackDamage(actor *Char, magic bool) int {
	bonus := actor.CHAR_GetAttr(AttrDamageBonus)
	if magic {
		bonus = actor.CHAR_GetAttr(13)
	}
	return MATH_GetRandom(actor.CHAR_GetAttr(AttrMinDamage), actor.CHAR_GetAttr(AttrDamage)) + bonus
}

// SkillCooldownLeft – zbývající odpočet dovednosti v ticích.
func (character *Char) SkillCooldownLeft(act int) int { return character.skillCD[act] }

// summonByMonster – příšera, kterou vyvolávají sesilatelé z řad příšer (podle jejich MONDATA).
var summonByMonster = map[int]int{
	46: 315, 434: 315, 451: 315, 464: 315, 476: 315,
	135: 316, 435: 316, 442: 316, 465: 316, 478: 316,
	161: 382, 444: 382,
	222: 318,
	295: 453,
}

// CHAR_Act_Summon vyvolá pomocníka sesilatele na 30 s (Summon Golem: golem podle úrovně dovednosti
// na úrovni sesilatele, 30 + 2 × úroveň s). Při op != 1 předchozí vyvolaní zmizí.
func (world *World) CHAR_Act_Summon(actor *Char, op int) {
	if op != 1 {
		for _, character := range world.CHARSYSTEM_pPool {
			if state := character.CHAR_FindCharState(StateSummoned); state != nil && state.Src == actor {
				character.situation, character.sitTicks = sitVanish, 0
			}
		}
	}
	var character *Char
	seconds := 30
	if actor.Kind == KindMonster {
		id, ok := summonByMonster[actor.Data]
		if !ok {
			return
		}
		character = world.NewMonster(id)
	} else {
		lvl, has := actor.Skills[ActSummonGolem]
		id := 321
		switch {
		case !has:
		case lvl > 15:
			id = 325
		case lvl > 12:
			id = 324
		case lvl > 8:
			id = 323
		case lvl > 4:
			id = 322
		}
		character = world.NewMonster(id)
		if has {
			character.CHAR_SetLevel(actor.Level)
			seconds = lvl*2 + 30
		}
	}
	character.Team = actor.Team
	character.summoner = actor
	world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, character)
	if !world.CHAR_SetCharState(actor, character, StateSummoned, seconds) {
		world.CHARSYSTEM_Remove(character)
		return
	}
	character.CHAR_ResetAttrUpdated(AttrMaxHP)
	character.HP = character.CHAR_GetAttr(AttrMaxHP)
	x, y, ok := world.CHAR_FindCharacterLocation(actor, character, actor.Dir, 32, 48)
	if !ok {
		x, y = actor.X, actor.Y
	}
	character.X, character.Y, character.PX, character.PY = x, y, x, y
	character.combat.homeX, character.combat.homeY = x, y
	character.Dir = actor.Dir
	character.situation, character.sitTicks = sitAppear, 0
	world.CHAR_AddActEffect(actor, character, 29)
}

// CHAR_FindCharacterLocation najde volné místo pro postavu c před postavou a ve směru dir
// ve vzdálenosti near..far px.
func (world *World) CHAR_FindCharacterLocation(actor, character *Char, dir, near, far int) (int, int, bool) {
	near8 := func(x, y int) bool { // jiná živá postava blíž než 8 px
		for _, other := range world.CHARSYSTEM_pPool {
			if other.Alive() && !other.removed && MATH_Abs(other.X-x) < 8 && MATH_Abs(other.Y-y) < 8 {
				return true
			}
		}
		return false
	}
	for d := near; d <= far; d += 8 {
		for _, dd := range []int{dir, (dir + 1) % 4, (dir + 3) % 4, (dir + 2) % 4} {
			x, y := dirStep(actor.X, actor.Y, dd, d)
			if !world.MAP_IsBlockingByPixel(x, y) && !near8(x, y) {
				return x, y, true
			}
		}
	}
	return 0, 0, false
}

// CHAR_Act_SummonBomb – vyvolané postavy sesilatele vybuchnou a zraní nepřátele kolem sebe.
func (world *World) CHAR_Act_SummonBomb(actor, summon *Char, pct int) bool {
	if actor == nil || summon == nil || summon.summoner != actor || !summon.Alive() {
		return false
	}
	// cíle typu 3 v dosahu akce 101 kolem bytosti; poškození = % maxHP bytosti jako magický útok akce 101
	rng := world.Res.Game.T("ACTDATA").U8(101, 5)
	dmg := summon.CHAR_GetAttr(AttrMaxHP) * pct / 100
	for _, target := range world.CHAR_MakeTargetList(actor, summon, summon.X, summon.Y, 3, rng) {
		world.CHAR_Act_DD(actor, target, 101, dmg, true)
	}
	world.EFFECTSYSTEM_AddEffect(1553, summon.X, summon.Y, 0, false)
	world.CHARSYSTEM_Remove(summon)
	return true
}

// nearestEnemy – nejbližší živý nepřítel do vzdálenosti r dlaždic.
func (world *World) nearestEnemy(character *Char, r int) *Char {
	if target := character.combat.target; target != nil && target.Alive() && !target.Hidden() && !target.removed {
		return target
	}
	var best *Char
	bd := 1 << 30
	for _, other := range world.CHARSYSTEM_pPool {
		if other == character || !other.Alive() || other.Hidden() || other.removed || !character.CHAR_IsHostile(other) {
			continue
		}
		d := max(MATH_Abs(other.X-character.X), MATH_Abs(other.Y-character.Y))
		if d <= r*tile && d < bd {
			best, bd = other, d
		}
	}
	return best
}

// CHAR_StopCombat – ukončí boj (cíl, rozpracovaný útok) a postava stojí.
func (world *World) CHAR_StopCombat(character *Char) {
	world.HATESYSTEM_RemoveWho(character)
	combat := &character.combat
	combat.inCombat = false
	combat.target, combat.skillTarget = nil, nil
	combat.attacking = false
	combat.skill = -1
	character.Action, character.Frame = ActStand, 0
}

// CHAR_FindTargetAsAI – vyprovokovaná postava drží cíl, zmatená ho z poloviny
// mění náhodně; spojenci hráče útočí na jeho cíl; nepřátelé na postavu s největší nenávistí
// (současný cíl drží, dokud ho jiná nepřeroste o 10 %).
func (world *World) CHAR_FindTargetAsAI(character *Char) *Char {
	combat := &character.combat
	cur := combat.target
	if character.HasState(StateProvoke) {
		return cur
	}
	if character.HasState(StateConfusion) {
		if cur != nil && MATH_GetRandom(1, 99) > 49 {
			return cur
		}
		var list []*Char
		for _, other := range world.CHARSYSTEM_pPool {
			if other != character && world.CHAR_CanCatchTarget(character, other, 2, character.CHAR_GetSight(), character.X, character.Y) {
				list = append(list, other)
			}
		}
		if len(list) == 0 {
			return cur
		}
		return list[MATH_GetRandom(0, len(list)-1)]
	}
	// člen družiny bojuje dál, i když je hráč ovládnutý nebo zmatený (Ďábel): hráč pak není „přítel“
	// a jeho cíl může být spojenec – vezme nejbližšího nepřítele v dohledu (port)
	if player := world.PLAYER_pActivePlayer; player != nil && (character.CHAR_IsFriendly(player) || character.Team == TeamPlayer && world.inParty(character)) {
		if cur != nil && character.CHAR_IsHostile(cur) && cur.Alive() {
			return cur
		}
		if partner := player.combat.target; partner != nil && character.CHAR_IsHostile(partner) && partner.Alive() {
			return partner
		}
		if player.controller != nil || player.HasState(StateConfusion) || player.HasState(StateFear) {
			if enemy := world.CHAR_LookAroundEnemy(character); enemy != nil && enemy != player {
				return enemy
			}
		}
		return nil
	}
	best := world.HATESYSTEM_GetMaxHateSlot(character)
	if best < 0 {
		if cur != nil && character.CHAR_IsHostile(cur) {
			return cur
		}
		return nil
	}
	if cur != nil {
		if i := world.HATESYSTEM_Find(character, cur); i >= 0 && world.HATESYSTEM_pPool[i].Value*110/100 > world.HATESYSTEM_pPool[best].Value {
			best = i
		}
	}
	if target := world.HATESYSTEM_pPool[best].Whom; character.CHAR_IsHostile(target) {
		return target
	}
	return nil
}

// CHAR_LookAroundEnemy – první nepřítel v dohledu (MONDATA+27 bit0 = mírumilovná příšera).
func (world *World) CHAR_LookAroundEnemy(character *Char) *Char {
	if character.Kind == KindMonster && world.Res.Game.T("MONDATA").U8(character.Data, 27)&1 != 0 {
		return nil
	}
	sight := character.CHAR_GetAttr(AttrSight)
	for _, other := range world.CHARSYSTEM_pPool {
		if world.CHAR_CanCatchTarget(character, other, 0, sight, character.X, character.Y) {
			return other
		}
	}
	return nil
}

// CHAR_GetActionState – 0 lze použít, 1 málo many, 2 odpočet, 3 zapomnění
// (stav 8 blokuje dovednosti s ACTDATA+10 bit0), 4 nesplněná podmínka (ACTDATA+6).
func (world *World) CHAR_GetActionState(character *Char, act int) int {
	actData := world.Res.Game.T("ACTDATA")
	if act < 0 || act >= actData.Count {
		return 5
	}
	switch {
	case character.MP < world.ACTDATA_GetMana(act, character.Skills[act]):
		return 1
	case character.skillCD[act] > 0:
		return 2
	case actData.U8(act, 10)&1 != 0 && character.HasState(StateOblivion):
		return 3
	case !character.CHAR_CheckCondition(actData.U8(act, 6)):
		return 4
	}
	return 0
}

// CHAR_GetActionCoolTime – odpočet dovednosti (ACTDATA+14 s); atribut 84
// nahradí odpočet dovedností s ACTDATA+10 bit0 (kromě akce 100); Blizzard (95) zkracuje akce 109.
func (world *World) CHAR_GetActionCoolTime(character *Char, act int) int {
	actData := world.Res.Game.T("ACTDATA")
	cd := actData.U16(act, 14) * 15
	if actData.U8(act, 10)&1 == 0 {
		return cd
	}
	if v := character.CHAR_GetAttr(84); v > 0 && act != 100 {
		return v * 15
	}
	if act == 95 {
		if l := character.Skills[109]; l > 0 {
			if v := cd - 60*l; v > 0 {
				return v
			}
			return 15
		}
	}
	return cd
}

// CHAR_IsDoubleAttackOn – třída 0 nebo 2 se zbraní v druhé ruce (ITEMCLASS+2 bit1).
func (world *World) CHAR_IsDoubleAttackOn(character *Char) bool {
	if character.Class != 0 && character.Class != 2 {
		return false
	}
	item := character.equipItems[EquipOffhand]
	if item == nil {
		return false
	}
	gameData := world.Res.Game
	return gameData.T("ITEMCLASS").U8(gameData.T("ITEMDATA").U8(item.ID, 2), 2)&2 != 0
}

// CHAR_IsObject – rozbitný předmět (MONDATA+4 = 10: keř, džbán, ruda, zásobárna …), který se nehýbe ani neútočí.
func (character *Char) CHAR_IsObject() bool {
	return character.Kind == KindMonster && character.world.Res.Game.T("MONDATA").U8(character.Data, 4) == 10
}

// BuffIcon – ikona buffu nebo stavu u portrétu (UI_DrawBuffInfo).
type BuffIcon struct {
	Icon  int  // BUFFDATA+8 / CHARACTERSTATE+4 (výřez 9×9 ve skillicon.png)
	Bad   bool // CHARACTERSTATE+3 bit1 / BUFFDATA+0 bit0: kreslí se ve druhé řadě
	Left  int  // zbývající ticky
	Wound int  // port: woundBleed / woundInfection – vlastní ikona (ui.ICO_BLEED / ICO_INFECTION) místo Icon
}

// Druhy ran pro ikonu (BuffIcon.Wound).
const (
	WoundBleed     = woundBleed
	WoundInfection = woundInfection
	WoundBurn      = woundBurn
	WoundCurse     = woundCurse
	WoundCorrosion = woundCorrosion
	WoundWeb       = woundWeb
	WoundFrost     = woundFrost
)

// woundNames – jméno rány a její účinek (seznam buffů v inventáři).
var woundNames = [numWounds][2]string{
	woundBleed:     {"Bleeding", "Loses HP over time"},
	woundInfection: {"Infection", "Loses HP over time, no HP regeneration"},
	woundBurn:      {"Burn", "Loses HP over time"},
	woundCurse:     {"Curse", "Healing halved"},
	woundCorrosion: {"Corrosion", "Defense -20%"},
	woundWeb:       {"Web", "Move Speed -50%"},
	woundFrost:     {"Frostbite", "Move Speed -50%, Attack Speed -30%"},
}

// UI_GetBuffInfo – stavy a buffy postavy s ikonou (záporná ikona se nekreslí).
func (character *Char) UI_GetBuffInfo() []BuffIcon {
	gameData := character.world.Res.Game
	characterState, buffData := gameData.T("CHARACTERSTATE"), gameData.T("BUFFDATA")
	var out []BuffIcon
	for _, state := range character.stateList {
		if icon := characterState.S8(state.ID, 4); icon >= 0 {
			out = append(out, BuffIcon{Icon: icon, Bad: characterState.U8(state.ID, 3)&2 != 0, Left: state.Time - state.Elapsed})
		}
	}
	for _, activeBuff := range character.buffs {
		if icon := buffData.S8(activeBuff.id, 8); icon >= 0 {
			out = append(out, BuffIcon{Icon: icon, Bad: buffData.U8(activeBuff.id, 0)&1 != 0, Left: activeBuff.ticks})
		}
	}
	for kind, w := range character.combat.wounds { // rány (port) mají vlastní ikony
		if w.left > 0 {
			out = append(out, BuffIcon{Icon: -1, Bad: true, Left: w.left, Wound: kind})
		}
	}
	return out
}

// BuffDetail – stav nebo buff pro seznam v inventáři: jméno, účinky a zbývající čas.
type BuffDetail struct {
	BuffIcon
	Name      string
	Lines     []string // účinky („Defense +12“, „Move Speed -40%“)
	Permanent bool     // bez konce (zobrazí se **:**)
}

// stateNames – jména stavů (CHARACTERSTATE nemá text; podle dovedností, které je způsobují).
var stateNames = [...]string{"Stun", "Poison", "Sleep", "Stun", "Fear", "Confusion", "Hiding", "True Vision", "Oblivion",
	"Invincible", "Sniping", "Mind Control", "Summoned", "Provoked", "Toxic", "Freeze", "Blood Bond", "Destruction", "Dying",
	"Mind Control", "Inner Darkness", "Curse"}

// buffAttrNames – atributy, které buffy mění (BUFFUNIT druhu 0); permille = hodnota v ‰.
var buffAttrNames = map[int]struct {
	name    string
	permill bool
}{
	AttrEvadeRating: {"Defense Rating", false}, AttrDamage: {"Damage", false}, AttrDodge: {"Dodge", false},
	AttrDefense: {"Defense", false}, AttrDefensePct: {"Defense", true}, AttrCritRating: {"Critical", false},
	AttrCritBonus: {"Critical", false}, AttrDamagePct: {"Damage", true}, AttrMagicResist: {"Magic Resistance", true},
	AttrMagicCrit: {"Magic Critical", false}, AttrMagicDamagePct: {"Magic Damage", true}, AttrMaxHP: {"Max HP", false},
	AttrMaxMP: {"Max MP", false}, AttrHPRegen: {"HP Regeneration", false}, AttrMPRegen: {"MP Regeneration", false},
	AttrAbsEvade: {"Perfect Evasion", true}, AttrAttackAnimSpeed: {"Attack Speed", true}, AttrDamageReduce: {"Damage Reduction", true},
	AttrShieldBlock: {"Shield Block", true}, AttrMoveSpeed: {"Move Speed", false}, AttrCritDamagePct: {"Critical Damage", true},
	AttrDoubleAttack: {"Double Attack", true}, AttrExtraStrike: {"Extra Strike", true}, AttrLifeSteal: {"Life Steal", true},
	AttrPartyBuffLevel: {"Party Buff", false}, AttrFixedCoolTime: {"Cooldown", false}, AttrLifeStealPct: {"Life Steal", false},
	AttrExpBonus: {"EXP Bonus", false}, AttrStateResist: {"State Resistance", true},
}

// buffName – jméno buffu podle první dovednosti, která ho dává (ACTUNIT druhu 2), bez přípony „_Boss“.
func (world *World) buffName(id int) string {
	if world.buffNames == nil {
		world.buffNames = map[int]string{}
		act, unit := world.Res.Game.T("ACTDATA"), world.Res.Game.T("ACTUNIT")
		for a := 0; a < act.Count; a++ {
			for u := act.U16(a, 16); u < act.U16(a, 16)+act.U8(a, 18); u++ {
				if p := unit.U8(u, 3); unit.U8(u, 0) == UnitBuff && world.buffNames[p] == "" {
					name, _, _ := strings.Cut(world.ActName(a), "_")
					world.buffNames[p] = name
				}
			}
		}
	}
	return world.buffNames[id]
}

// UI_GetBuffDetails – UI_GetBuffInfo i se jmény a účinky (seznam vlevo od inventáře).
func (character *Char) UI_GetBuffDetails() []BuffDetail {
	world := character.world
	buffData, buffUnit := world.Res.Game.T("BUFFDATA"), world.Res.Game.T("BUFFUNIT")
	icons := character.UI_GetBuffInfo()
	var out []BuffDetail
	k := 0
	for _, state := range character.stateList { // pořadí jako v UI_GetBuffInfo: stavy, buffy, rána
		if world.Res.Game.T("CHARACTERSTATE").S8(state.ID, 4) < 0 {
			continue
		}
		d := BuffDetail{BuffIcon: icons[k], Permanent: state.Time <= 0 || icons[k].Left > 15*60*60}
		if state.ID < len(stateNames) {
			d.Name = stateNames[state.ID]
		}
		out, k = append(out, d), k+1
	}
	for _, activeBuff := range character.buffs {
		if buffData.S8(activeBuff.id, 8) < 0 {
			continue
		}
		d := BuffDetail{BuffIcon: icons[k], Name: world.buffName(activeBuff.id), Permanent: icons[k].Left > 15*60*60}
		first, n := buffData.U8(activeBuff.id, 4), buffData.U8(activeBuff.id, 5)
		for u := first; u < first+n; u++ {
			v := CAL_Calculate(world.formula(buffUnit.U16(u, 3)), activeBuff.level) * activeBuff.stack
			switch buffUnit.S8(u, 0) {
			case 0:
				attr, ok := buffAttrNames[buffUnit.S8(u, 1)]
				if !ok {
					continue
				}
				sign := "+"
				if op := buffUnit.S8(u, 2); op == 3 || op == 8 {
					sign = "-"
				} else if op == 6 { // násobek v ‰: 600 = −40 %
					if sign, v = "+", v-1000; v < 0 {
						sign, v = "-", -v
					}
				}
				if op := buffUnit.S8(u, 2); attr.permill || op >= 6 {
					d.Lines = append(d.Lines, fmt.Sprintf("%s %s%d%%", world.Res.Text.UI(attr.name), sign, (v+5)/10))
				} else {
					d.Lines = append(d.Lines, fmt.Sprintf("%s %s%d", world.Res.Text.UI(attr.name), sign, v))
				}
			case 2:
				if op := buffUnit.S8(u, 2); op == 3 || op == 8 {
					d.Lines = append(d.Lines, "Loses HP over time")
				} else {
					d.Lines = append(d.Lines, "Restores HP over time")
				}
			case 3:
				d.Lines = append(d.Lines, "Restores MP over time")
			case 4:
				if id := buffUnit.S8(u, 1); id >= 0 && id < len(stateNames) {
					d.Lines = append(d.Lines, stateNames[id])
				}
			}
		}
		if d.Name == "" { // buff bez dovednosti (pasivní, z předmětu): jméno „Buff“, pod ním co dává
			d.Name = "Buff"
		}
		out, k = append(out, d), k+1
	}
	for ; k < len(icons); k++ { // rány
		names := woundNames[icons[k].Wound]
		out = append(out, BuffDetail{BuffIcon: icons[k], Name: names[0], Lines: []string{names[1]}})
	}
	return out
}

// CHAR_ApplyDot – průběžný účinek posílení: jednotka 2 mění HP operací UTIL_Calculate (pokles = poškození
// typu 8 od původce, nárůst = léčení), jednotka 3 mění manu. Hodnota × počet vrstev.
func (world *World) CHAR_ApplyDot(character *Char, activeBuff *buff) {
	gameData := world.Res.Game
	buffData, buffUnit := gameData.T("BUFFDATA"), gameData.T("BUFFUNIT")
	first, n := buffData.U8(activeBuff.id, 4), buffData.U8(activeBuff.id, 5)
	for u := first; u < first+n; u++ {
		val := CAL_Calculate(world.formula(buffUnit.U16(u, 3)), activeBuff.level) * activeBuff.stack
		switch buffUnit.S8(u, 0) {
		case 2:
			cur := character.HP
			next := UTIL_Calculate(buffUnit.S8(u, 2), cur, val)
			if next <= cur {
				if cur-next > 0 {
					world.CHAR_AddDamage(activeBuff.src, character, cur-next, 8, false)
				}
			} else {
				character.CHAR_AddLife(next - cur)
			}
		case 3:
			character.MP = min(max(UTIL_Calculate(buffUnit.S8(u, 2), character.MP, val), 0), character.CHAR_GetAttr(AttrMaxMP))
		}
	}
}
