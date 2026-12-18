package game

import (
	"slices"
	"sort"
	"sync"

	"inotia3/res"
)

// Bossové – CHARBOSS_ProcessAIOnCombat a skripty CHARBOSS_ProcessAIFor*. Skripty jsou ověřené proti
// originálu (pořadí dovedností a podmínky); navíc: úvodní prodleva (MONSKILLTYPE+3), výkřiky a efekty
// z MONSKILL, smrt bosse s pomocníky (CHARBOSS_SetBossDying), dvě fáze Dark Devila, plameny dovedností
// 128–130 (CHARBOSS_AddEffectHolyBless). Silver Dragon má stavy ve skokové tabulce – zatím přibližně.
//
// Každý boss má pořadí dovedností (MONSKILL) a podmínky: HP ≤ 30 %, žádný vyvolaný pomocník
// (CHARBOSS_FindCharacter(1)), víc než jeden živý člen družiny, vzdálenost. Někteří bossové nejdřív dvakrát
// „sesílají“ (stav 0 → 1 → 2, akce 152/153/154/176, obrazovka potemní – CHARBOSS_Casting*, gamma filtr)
// a teprve potom použijí vybranou dovednost. Medúza: pohled (139) a jed (140) s pohasínáním obrazovky.

type bossCtx struct {
	world *World
	c     *Char
	t     *Char
}

// CHARBOSS_GetActionState – zná boss dovednost a nemá ji v odpočtu?
func (boss *bossCtx) CHARBOSS_GetActionState(act int) bool {
	character := boss.c
	if character.Skills[act] == 0 || character.skillCD[act] > 0 {
		return false
	}
	return true
}

func (boss *bossCtx) hpPct() int { return boss.c.HP * 100 / max(boss.c.CHAR_GetAttr(AttrMaxHP), 1) }

// CHARBOSS_FindCharacter – žije pomocník vyvolaný bossem, nebo člen družiny, kterého boss ovládá
// (stav 19 z Mind Control Boha temnoty)?
func (boss *bossCtx) CHARBOSS_FindCharacter() *Char {
	for _, other := range boss.world.CHARSYSTEM_pPool {
		if other.summoner == boss.c && other.Alive() {
			return other
		}
		if state := other.CHAR_FindCharState(State19); state != nil && state.Src == boss.c && other.Alive() {
			return other
		}
	}
	return nil
}

// CHARBOSS_GetAlivePartySize – počet živých členů družiny.
func (boss *bossCtx) CHARBOSS_GetAlivePartySize() int {
	n := 0
	for _, member := range boss.world.PartyMembers() {
		if member.Alive() {
			n++
		}
	}
	return n
}

func (boss *bossCtx) dist() int {
	if boss.t == nil {
		return 99
	}
	return max(MATH_Abs(boss.t.X-boss.c.X), MATH_Abs(boss.t.Y-boss.c.Y)) / tile
}

// first – první připravená dovednost z výčtu, jinak 0.
func (boss *bossCtx) first(acts ...int) int {
	for _, a := range acts {
		if boss.CHARBOSS_GetActionState(a) {
			return a
		}
	}
	return 0
}

// bossScript vrací dovednost (0 = běžný útok).
type bossScript func(boss *bossCtx) int

// casting – bossové se sesíláním: bCanUse vybere dovednost, pak dvě kola akce cast, pak dovednost.
type castScript struct {
	cast  int
	turns int                // 1 (Evil Spirit) nebo 2
	pick  func(*bossCtx) int // bCanUseSkillFor*
	flash []int              // průběh gamma filtru
}

var castBosses = map[string]castScript{
	"evil":  {154, 1, func(boss *bossCtx) int { return boss.first(144, 143, 145) }, []int{80, 60, 40, 20, 0, 20, 40, 60, 80}},
	"kain1": {176, 2, func(boss *bossCtx) int { return boss.first(178, 177, 179) }, []int{70, 40, 0, 40, 70}},
	"kain2": {176, 2, func(boss *bossCtx) int { return boss.first(180, 177, 181) }, []int{70, 40, 0, 40, 70}},
	"satan": {153, 2, func(boss *bossCtx) int { return boss.first(147, 146) }, []int{80, 60, 40, 20, 0, 20, 40, 60, 80}},
	"necro": {152, 2, CHARBOSS_bCanUseSkillForNecromencer, []int{83, 66, 49, 32, 15, 32, 49, 66, 83}},
}

func CHARBOSS_bCanUseSkillForNecromencer(boss *bossCtx) int {
	if boss.hpPct() > 29 {
		if boss.CHARBOSS_GetActionState(135) && boss.CHARBOSS_FindCharacter() == nil && boss.CHARBOSS_GetAlivePartySize() > 1 {
			return 135
		}
	} else if boss.CHARBOSS_GetActionState(136) && boss.CHARBOSS_FindCharacter() == nil {
		return 136
	}
	return boss.first(134)
}

var bossScripts = map[string]bossScript{
	"adela":     func(boss *bossCtx) int { return boss.first(151) },
	"brugal":    func(boss *bossCtx) int { return boss.first(171, 172) },
	"ceres1":    func(boss *bossCtx) int { return boss.first(158, 159, 160) },
	"drolen":    func(boss *bossCtx) int { return boss.first(182, 184, 183) },
	"judar":     func(boss *bossCtx) int { return boss.first(164, 165, 166) },
	"judehka":   func(boss *bossCtx) int { return boss.first(167, 168, 169) },
	"khadis":    func(boss *bossCtx) int { return boss.first(185, 186, 187) },
	"kilghern":  func(boss *bossCtx) int { return boss.first(141, 142) },
	"lachriel":  func(boss *bossCtx) int { return boss.first(190, 191) },
	"phrysia":   func(boss *bossCtx) int { return boss.first(175, 173, 174) },
	"snakeling": func(boss *bossCtx) int { return boss.first(133) },
	"ceres2": func(boss *bossCtx) int {
		if a := boss.first(159, 160); a != 0 {
			return a
		}
		if monster := boss.CHARBOSS_FindCharacter(); monster != nil {
			if boss.CHARBOSS_GetActionState(162) && monster.HP*100/max(monster.CHAR_GetAttr(AttrMaxHP), 1) > 89 {
				return 162
			}
			return 0
		}
		return boss.first(161)
	},
	"dakon": func(boss *bossCtx) int {
		if boss.CHARBOSS_GetActionState(188) && boss.CHARBOSS_FindCharacter() == nil {
			return 188
		}
		return boss.first(189)
	},
	"darkdevil": CHARBOSS_ProcessAIForDarkDevil,
	"kenzin": func(boss *bossCtx) int {
		if boss.hpPct() > 29 {
			return boss.first(193, 194)
		}
		return boss.first(192, 194, 193)
	},
	"krull": func(boss *bossCtx) int {
		if boss.hpPct() <= 30 && boss.CHARBOSS_GetActionState(150) {
			return 150
		}
		return boss.first(148, 149)
	},
	"milline": func(boss *bossCtx) int {
		if boss.hpPct() <= 30 && boss.CHARBOSS_GetActionState(156) {
			return 156
		}
		return boss.first(155, 157)
	},
	"medusa": func(boss *bossCtx) int {
		if boss.hpPct() <= 30 && boss.CHARBOSS_GetActionState(138) && boss.CHARBOSS_FindCharacter() == nil {
			return 138
		}
		if boss.CHARBOSS_GetActionState(139) { // CHARBOSS_MedusaGaze
			boss.world.CHARBOSS_AddGammaFilter([]int{80, 60, 40, 20, 5, 33, 66})
			return 139
		}
		if boss.CHARBOSS_GetActionState(140) { // CHARBOSS_MedusaPoison
			boss.world.CHARBOSS_AddGammaFilter([]int{83, 66, 49, 32, 15, 5, 5, 5, 15, 32, 49, 66, 83})
			boss.world.Bubbles = append(boss.world.Bubbles, &Bubble{C: boss.c, Text: boss.world.symbol(91), TTL: 24})
			return 140
		}
		return 0
	},
	"silverdragon": func(boss *bossCtx) int {
		if a := boss.first(130, 131); a != 0 {
			return a
		}
		if boss.dist() > 7 && boss.CHARBOSS_GetActionState(121) {
			return 121
		}
		return boss.first(126)
	},
}

// has – zná boss dovednost (CHAR_FindAction, bez ohledu na odpočet)?
func (boss *bossCtx) has(act int) bool { return boss.c.Skills[act] > 0 }

// CHARBOSS_GetSpiritControlCount – Dark Devil smí ovládat duchy: nemá pomocníka (živého pomocníka ve stavu
// 18 / 20 nechá padnout – CHARBOSS_ForceDyingSpiritControl) a družina má víc než jednoho živého člena.
func (boss *bossCtx) CHARBOSS_GetSpiritControlCount() bool {
	if minion := boss.CHARBOSS_FindCharacter(); minion != nil {
		if minion.HasState(StateDying) || minion.HasState(StateDarkness) {
			minion.HP = 0
			minion.combat.dead, minion.combat.attacking, minion.combat.target = true, false, nil
			minion.Action, minion.Frame = ActDead, 0
		}
		return false
	}
	return boss.CHARBOSS_GetAlivePartySize() > 1
}

// CHARBOSS_ProcessAIForDarkDevil – dvě fáze: ve fázi 0 dovednost 115 přepne do fáze 1 (nezranitelnost,
// stav 9), tam ovládne člena družiny (112 → posílení 39 → stav 19, ztmavení), dokud ho ovládá, útočí 114 / 117,
// pak ho dovednost 116 vrátí do fáze 0.
// Pod 30 % HP: 110, vnitřní temnota 118 (ztmavení), zblízka 111.
func CHARBOSS_ProcessAIForDarkDevil(boss *bossCtx) int {
	c, world := boss.c, boss.world
	gamma := []int{75, 50, 25, 5, 5, 5, 5} // CHARBOSS_DarkDevilSpiritControl / DarkDevilnternalDarkness
	act := 0
	if boss.hpPct() > 29 {
		switch c.bossState {
		case 0:
			switch {
			case boss.CHARBOSS_GetActionState(112) && boss.CHARBOSS_GetSpiritControlCount():
				act = 115
			case boss.CHARBOSS_GetActionState(110):
				act = 110
			case boss.dist() <= 7:
				act = 111
			case boss.CHARBOSS_GetActionState(113):
				act = 113
			}
		case 1:
			switch {
			// jedno ovládnutí za levitaci: ovládnutí trvá stejně dlouho jako odpočet 112 (30 s), takže by ho
			// boss hned seslal znovu a zůstal nezranitelný napořád
			case !c.bossSpirit && boss.CHARBOSS_GetActionState(112) && boss.CHARBOSS_GetSpiritControlCount():
				world.CHARBOSS_AddGammaFilter(gamma)
				c.bossSpirit = true
				act = 112
			case boss.CHARBOSS_FindCharacter() == nil:
				act = 116
			case boss.CHARBOSS_GetActionState(114):
				act = 114
			default:
				act = 117
			}
		}
	} else {
		switch c.bossState {
		case 0:
			switch {
			case boss.CHARBOSS_GetActionState(110):
				act = 110
			case boss.CHARBOSS_GetActionState(118):
				world.CHARBOSS_AddGammaFilter(gamma)
				act = 118
			case boss.dist() <= 7:
				act = 111
			}
		case 1:
			act = 116
		}
	}
	if act == 0 || !boss.has(act) {
		return 0
	}
	switch act {
	case 115: // do fáze 1: nezranitelný
		c.bossState, c.bossSpirit = 1, false
		world.CHAR_SetCharState(c, c, StateInvincible, 2184)
	case 116: // zpět do fáze 0
		c.bossState = 0
		world.CHAR_RemoveState(c, StateInvincible)
		// po sestupu zůstane boss zranitelný celý odpočet 112 (30 s); odpočet 112 doběhne přesně s koncem
		// ovládnutí, takže by se hned znovu vznesl a skoro pořád byl nezranitelný
		c.skillCD[112] = world.CHAR_GetActionCoolTime(c, 112)
	}
	return act
}

// CHARBOSS_IsBoss – CHARBOSS_ProcessAIOnCombat: číslo příšery → skript.
func CHARBOSS_IsBoss(id int) string {
	switch id {
	case 184:
		return "kenzin"
	case 187:
		return "phrysia"
	case 295:
		return "ceres2"
	case 222:
		return "kain1"
	case 223, 450:
		return "kain2"
	case 235, 449:
		return "drolen"
	case 186, 296, 424, 431, 443:
		return "silverdragon"
	case 297, 313, 436, 447:
		return "darkdevil"
	case 312, 432, 445:
		return "khadis"
	case 316:
		return "adela"
	case 314, 317:
		return "snakeling"
	case 108:
		return "milline"
	case 23, 448:
		return "krull"
	case 10, 440, 466, 480:
		return "satan"
	case 11, 441, 475:
		return "judar"
	case 46, 434, 451, 464, 476:
		return "necro"
	case 56:
		return "evil"
	case 32, 477:
		return "kilghern"
	case 155:
		return "judehka"
	case 135, 435, 442, 465, 478:
		return "medusa"
	case 153, 433, 446:
		return "ceres1"
	case 161, 444:
		return "dakon"
	case 162, 400:
		return "lachriel"
	case 160:
		return "brugal"
	}
	return ""
}

// CHARBOSS_ProcessAIOnCombat – vybere a spustí dovednost bosse; true = boss jedná (běžný útok se nespouští).
func (world *World) CHARBOSS_ProcessAIOnCombat(character, target *Char) bool {
	if character.Kind != KindMonster || target == nil {
		return false
	}
	kind := CHARBOSS_IsBoss(character.Data)
	if kind == "" {
		return false
	}
	if character.bossDelay > 0 { // field_251: první kola AI bez zvláštních dovedností
		character.bossDelay--
		return false
	}
	if character.bossState >= 9 { // Silver Dragon: poslední útok před smrtí
		return true
	}
	boss := &bossCtx{world, character, target}
	act := 0
	if cs, ok := castBosses[kind]; ok {
		switch {
		case character.bossState == 0:
			picked := cs.pick(boss)
			if picked == 0 {
				return false
			}
			// CHARBOSS_CastingForSatan (dovednost 147) a CastingForNecromencer (134): efekt 48 na místě bosse
			if kind == "satan" && picked == 147 || kind == "necro" && picked == 134 {
				world.EFFECTSYSTEM_AddEffectWithEffectID(48, character.X, character.Y, 0)
			}
			world.CHARBOSS_AddGammaFilter(cs.flash)
			character.bossState = 1
			if cs.turns == 1 {
				character.bossState = 2
			}
			act = cs.cast
		case character.bossState == 1:
			character.bossState = 2
			act = cs.cast
		default:
			character.bossState = 0
			act = cs.pick(boss)
		}
		if act == 0 || character.Skills[act] == 0 {
			if act != 0 { // sesílání bez animace: boss chvíli vyčká
				character.combat.cooldown = 8
				return true
			}
			return false
		}
	} else if act = bossScripts[kind](boss); act == 0 {
		return false
	}
	tt := world.Res.Game.T("ACTDATA").U8(act, 2)
	switch tt {
	case TgtEnemy, TgtEnemy2, TgtAreaEnemy, TgtRain, TgtBest:
		if !world.inSkillRange(character, target, act) {
			return false
		}
		world.CHAR_BeginAction(character, target, act)
	default:
		world.CHAR_BeginAction(character, character, act)
	}
	world.CHARBOSS_Shout(character, act)
	return true
}

// CHARBOSS_Shout – konec CHARBOSS_ProcessAIOnCombat: k vybrané dovednosti má MONSKILL text (+6, bublina nad
// bossem na +5 snímků, nebo při +8 ≠ 0 zpráva uprostřed) a efekt (+3) se zpožděním +2 snímků.
func (world *World) CHARBOSS_Shout(boss *Char, act int) {
	monData, monSkillType, monSkill := world.Res.Game.T("MONDATA"), world.Res.Game.T("MONSKILLTYPE"), world.Res.Game.T("MONSKILL")
	k := monData.S8(boss.Data, 28)
	if k < 0 || k >= monSkillType.Count {
		return
	}
	first := monSkillType.U16(k, 0)
	for j := first + monSkillType.U8(k, 2) - 1; j >= first; j-- {
		if j >= monSkill.Count || monSkill.U8(j, 0) != act {
			continue
		}
		if text := res.CleanText(world.Res.Text.Get(monSkill.U16(j, 6))); text != "" {
			if monSkill.U8(j, 8) == 0 {
				world.Bubbles = append(world.Bubbles, &Bubble{C: boss, Text: text, TTL: max(monSkill.U8(j, 5), 15)})
			} else {
				world.Say(text)
			}
		}
		if e := monSkill.S16(j, 3); e >= 0 {
			world.later(monSkill.U8(j, 2), func() {
				if boss.Alive() {
					world.CHAR_AddActEffect(boss, boss, e)
				}
			})
		}
		return
	}
}

// delayedCall – akce odložená o několik ticků (SIMPLENOTIFIER_Add).
type delayedCall struct {
	at int
	fn func()
}

// later – spustí fn za ticks ticků (SIMPLENOTIFIER_Add).
func (world *World) later(ticks int, fn func()) {
	world.bossEffects = append(world.bossEffects, delayedCall{at: world.Tick + ticks, fn: fn})
}

// processBossEffects – spustí odložené akce, kterým uplynul čas.
func (world *World) processBossEffects() {
	var due []func()
	keep := world.bossEffects[:0]
	for _, d := range world.bossEffects {
		if world.Tick < d.at {
			keep = append(keep, d)
		} else {
			due = append(due, d.fn)
		}
	}
	world.bossEffects = keep
	for _, fn := range due {
		fn()
	}
}

// CHARBOSS_AddEffectHolyBless – dopad dovedností 128–130 (Silver Dragon): v ticích 1, 2, 4, 5, 7 a 8 vzplane
// kolem místa dopadu 1–3 plamenů (efekt 1437, ±60 × ±30 px) – CHARBOSS_ActiveHolyBless.
func (world *World) CHARBOSS_AddEffectHolyBless(trans *ACTTRANS) {
	if trans.Act < 128 || trans.Act > 130 {
		return
	}
	x, y := trans.X, trans.Y
	if trans.Dst != nil {
		x, y = trans.Dst.X, trans.Dst.Y
	}
	for _, t := range []int{1, 2, 4, 5, 7, 8} {
		world.later(t, func() {
			for n := MATH_GetRandom(1, 3); n > 0; n-- {
				world.EFFECTSYSTEM_AddEffect(1437, MATH_GetRandom(x-60, x+60), MATH_GetRandom(y-30, y+30), EffectListTop, false)
			}
		})
	}
}

// CHARBOSS_SetBossDying – boss padl: s ním zemřou jeho pomocníci (Evil Spirit 314, Necromancer 315 a 317,
// Medusa 316, Dark Devil 314, 319 a 320). Silver Dragon nejdřív vychrlí poslední útok (akce 123) a padne
// až po něm – pak vrátí false (zatím neumírá).
func (world *World) CHARBOSS_SetBossDying(boss, killer *Char) bool {
	var minions []int
	switch boss.Data {
	case 186, 296, 424, 443: // Silver Dragon
		if boss.bossState < 9 {
			boss.bossState, boss.bossKiller = 9, killer
			boss.HP = 1
			boss.Skills[123] = max(boss.Skills[123], 1)
			target := boss.combat.target
			if target == nil || !target.Alive() {
				target = world.CHAR_FindTargetAsAI(boss)
			}
			if target == nil || !target.Alive() {
				target = world.PLAYER_pActivePlayer
			}
			if target != nil {
				boss.combat.attacking = false
				world.CHAR_BeginAction(boss, target, 123)
				return false
			}
		}
		if boss.bossState == 9 && boss.combat.attacking { // útok ještě běží
			boss.HP = 1
			return false
		}
	case 56:
		minions = []int{314}
	case 46, 434, 451, 464, 476:
		minions = []int{315, 317}
	case 135, 435, 442, 465, 478:
		minions = []int{316}
	case 297, 313, 436, 447:
		minions = []int{319, 314, 320}
	}
	for _, other := range world.CHARSYSTEM_pPool {
		if other != boss && other.Alive() && slices.Contains(minions, other.Data) {
			other.HP = 0
			other.combat.dead, other.combat.attacking, other.combat.target = true, false, nil
			other.Action, other.Frame = ActDead, 0
		}
	}
	return true
}

// CHARBOSS_FinishDying – Silver Dragon dokončil poslední útok: teď padne (zkušenosti tomu, kdo ho srazil).
func (world *World) CHARBOSS_FinishDying(boss *Char) {
	if boss.bossState == 9 {
		boss.bossState = 10
		world.CHARSYSTEM_Die(boss, boss.bossKiller)
	}
}

// CHARBOSS_AddGammaFilter – postupné ztmavení obrazovky (SIMPLENOTIFIER).
func (world *World) CHARBOSS_AddGammaFilter(seq []int) {
	world.Gamma = nil
	for _, v := range seq {
		world.Gamma = append(world.Gamma, v, v)
	}
}

// GammaNow – aktuální ztmavení (0–100) pro vykreslení.
func (world *World) GammaNow() int {
	if len(world.Gamma) == 0 {
		return 0
	}
	return world.Gamma[0]
}

func (world *World) SIMPLENOTIFIER_Process() {
	if len(world.Gamma) > 0 {
		world.Gamma = world.Gamma[1:]
	}
}

// CHARBOSS_SetDisappear – konec stavu vnitřní temnoty (20) u Dark Devila (NPC 319/320).
func (world *World) CHARBOSS_SetDisappear(character *Char) {
	if character.Data == 319 || character.Data == 320 {
		character.combat.target = nil
	}
}

// MONSYSTEM_GetMoney – 50–100 % z EXPRESS[16](úroveň).
func (world *World) MONSYSTEM_GetMoney(monster *Char) int {
	return MATH_GetRandom(50, 100) * world.express(16, monster.Level) / 100
}

// MONSYSTEM_GetQuestItemDropRate – šance na pád úkolového předmětu.
func (world *World) MONSYSTEM_GetQuestItemDropRate(mon, item int) int {
	questDrop := world.Res.Game.T("QUESTDROP")
	for i := 0; i < questDrop.Count; i++ {
		if questDrop.U16(i, 0) == mon && questDrop.U16(i, 2) == item {
			return questDrop.U8(i, 4)
		}
	}
	return 0
}

// MONSYSTEM_SummonBoss – vyvolá bosse krystalem (NPC funkce 43–45 v Carp Deity Dungeon): s krystalem
// item (858/859/860, nebo univerzálním 932) vyvolá náhodného bosse skupiny MONDATA+31 (0/1/2),
// jehož MONDATA+32 nepřesahuje stupeň obtížnosti. Jen když na mapě žádný boss té skupiny není.
func (world *World) MONSYSTEM_SummonBoss(item int) bool {
	var group, noItem, tx, ty int
	switch item {
	case 858:
		group, noItem, tx, ty = 0, 65, 10, 10
	case 859:
		group, noItem, tx, ty = 1, 66, 9, 11
	case 860:
		group, noItem, tx, ty = 2, 67, 10, 12
	default:
		world.POPUPMSG_CreateOKFromTextData(8, nil)
		return false
	}
	monData := world.Res.Game.T("MONDATA")
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == KindMonster && character.Alive() && monData.S8(character.Data, 31) != -1 {
			world.POPUPMSG_CreateOKFromTextData(0x44, nil)
			return false
		}
	}
	if world.INVEN_GetItemCount(item) <= 0 {
		if world.INVEN_GetItemCount(932) <= 0 {
			world.POPUPMSG_CreateOKFromTextData(noItem, nil)
			return false
		}
		item = 932
	}
	var cand []int
	for i := 0; i < monData.Count; i++ {
		if monData.S8(i, 31) == group && monData.S8(i, 32) >= 0 && monData.S8(i, 32) <= world.MINELEVEL_nGrade {
			cand = append(cand, i)
		}
	}
	if len(cand) == 0 {
		world.POPUPMSG_CreateOKFromTextData(8, nil)
		return false
	}
	monster := world.NewMonster(cand[MATH_GetRandom(0, len(cand)-1)])
	monster.X, monster.Y = tx*16+8, ty*16+8
	monster.PX, monster.PY = monster.X, monster.Y
	monster.combat.homeX, monster.combat.homeY = monster.X, monster.Y
	world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, monster)
	world.CHAR_AddActEffect(monster, monster, 104)
	world.INVEN_RemoveItemData(item, 1)
	return true
}

// generator – GENSYSTEM: místo na mapě, kde se objevuje příšera (MAP_LoadLayer typ 2), nebo příšera či
// předmět úkolu (QUESTGEN), dokud úkol běží.
type generator struct {
	kind    int // GenMonster, GenQuestMonster, GenQuestItem
	row     int // řádek QUESTGEN (úkolové generátory)
	id      int
	tx, ty  int
	respawn int // v jednotkách 150 ticků (GENSYSTEM_Process běží jednou za 150 ticků ≈ 10 s)
	timer   int
	mob     *Char
	item    *Item // předmět úkolu ležící na zemi
	charLoc bool  // z CHARLOC (příšera umístěná událostí): po zabití se už neobnoví (port)
	gone    bool
}

// Druhy generátorů (GENSYSTEM slot field_0 & 15).
const (
	GenMonster      = 1
	GenQuestMonster = 2
	GenQuestItem    = 3
)

// GENSYSTEM_Produce – vytvoří příšeru generátoru (GENSYSTEM_ProduceMonster): s 9% šancí místo běžné
// příšery vyroste rozbitný předmět podle mapy (MAPINFO+2: bit 4 ruda, bit 2 džbán, bit 3 keř).
func (world *World) GENSYSTEM_Produce(spawner *generator) {
	monster := world.NewMonster(world.GENSYSTEM_ProduceMonsterID(spawner.id))
	monster.X, monster.Y = spawner.tx*tile+8, spawner.ty*tile+8
	monster.PX, monster.PY = monster.X, monster.Y
	monster.combat.homeX, monster.combat.homeY = monster.X, monster.Y
	monster.combat.wander = MATH_GetRandom(0, 20)
	monster.combat.gen = spawner
	monster.Dir = MATH_GetRandom(0, 3)
	spawner.mob = monster
	world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, monster)
}

// Rozbitné předměty (MONDATA 257–259).
const (
	MonBush = 257
	MonJar  = 258
	MonOre  = 259
)

// GENSYSTEM_ProduceMonsterID vrátí příšeru, která se z generátoru opravdu zrodí.
func (world *World) GENSYSTEM_ProduceMonsterID(id int) int {
	info := world.Res.Game.T("MAPINFO").U8(world.MAP_nID, 2)
	if info&1 != 0 || world.Res.Game.T("MONDATA").U8(id, 3) != 0 || MATH_GetRandom(1, 99) > 9 {
		return id
	}
	switch {
	case info&0x10 != 0:
		return MonOre
	case info&4 != 0:
		return MonJar
	case info&8 != 0:
		return MonBush
	}
	return id
}

// GENSYSTEM_Process – odklízení mrtvých po animaci smrti a oživování příšer (respawn = false: běží
// událost – mrtví zmizí, nové příšery nevznikají).
func (world *World) GENSYSTEM_Process(respawn bool) {
	alive := world.CHARSYSTEM_pPool[:0]
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == KindMonster && character.combat.dead && character.combat.deadTicks > 12 && !world.inParty(character) {
			if spawner := character.combat.gen; spawner != nil && spawner.mob == character {
				spawner.mob = nil
				spawner.timer = spawner.respawn * 150
				if spawner.charLoc { // strážce klíče v Doupěti ďáblů apod.: zabitý zůstane zabitý
					spawner.gone = true
					world.CHARLOCSYSTEM_Remove(ObjMonster, spawner.id)
				}
			}
			continue
		}
		alive = append(alive, character)
	}
	world.CHARSYSTEM_pPool = alive
	if !respawn {
		return
	}
	for _, spawner := range world.GENSYSTEM_pPool {
		if spawner.item != nil { // GENSYSTEM_Reset: předmět úkolu někdo sebral
			if world.MAPITEMSYSTEM_Has(spawner.item) {
				continue
			}
			spawner.item, spawner.timer = nil, spawner.respawn*150
		}
		if spawner.mob != nil || spawner.gone {
			continue
		}
		if spawner.timer > 0 {
			spawner.timer--
			continue
		}
		// nespawnovat přímo na hráči
		if player := world.PLAYER_pActivePlayer; player != nil && MATH_Abs(player.X-(spawner.tx*tile+8)) < 4*tile && MATH_Abs(player.Y-(spawner.ty*tile+8)) < 4*tile {
			spawner.timer = 30
			continue
		}
		if spawner.kind != GenMonster {
			world.GENSYSTEM_ProduceQuest(spawner)
			continue
		}
		world.GENSYSTEM_Produce(spawner)
	}
}

// GENSYSTEM_ProduceQuest – úkolový generátor: dokud úkol běží, položí předmět nebo vytvoří příšeru
// z řádku QUESTGEN (jinak to zkusí znovu za 60 kol).
func (world *World) GENSYSTEM_ProduceQuest(spawner *generator) {
	questGen := world.Res.Game.T("QUESTGEN")
	if world.QUESTSYSTEM_GetState(questGen.U16(spawner.row, 0)) != QuestActive {
		spawner.timer = 60 * 150
		return
	}
	x, y := spawner.tx*tile+8, spawner.ty*tile+8
	if spawner.kind == GenQuestItem {
		if item := world.ITEMSYSTEM_CreateItem(spawner.id); item != nil {
			world.MAPITEMSYSTEM_Add(item, x, y)
			spawner.item = item
		}
		return
	}
	monster := world.NewMonster(spawner.id)
	monster.X, monster.Y, monster.PX, monster.PY = x, y, x, y
	monster.combat.homeX, monster.combat.homeY = x, y
	monster.combat.gen = spawner
	spawner.mob = monster
	world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, monster)
}

// GENSYSTEM_AddQuest – úkolový generátor pro řádek QUESTGEN.
func (world *World) GENSYSTEM_AddQuest(row int) {
	questGen := world.Res.Game.T("QUESTGEN")
	for _, spawner := range world.GENSYSTEM_pPool {
		if spawner.kind != GenMonster && spawner.row == row {
			return // už existuje
		}
	}
	kind := GenQuestMonster
	if questGen.U8(row, 2) == 0 {
		kind = GenQuestItem
	}
	spawner := &generator{kind: kind, row: row, id: questGen.U16(row, 3), tx: questGen.U8(row, 7), ty: questGen.U8(row, 8),
		respawn: max(questGen.U8(row, 9), 1)}
	world.GENSYSTEM_pPool = append(world.GENSYSTEM_pPool, spawner)
	world.GENSYSTEM_ProduceQuest(spawner)
}

// GENSYSTEM_Add – místo zrodu příšery na dlaždici (CHARLOC).
func (world *World) GENSYSTEM_Add(id, tx, ty int) {
	monData := world.Res.Game.T("MONDATA")
	if id < 0 || id >= monData.Count {
		return
	}
	spawner := &generator{kind: GenMonster, id: id, tx: tx, ty: ty, respawn: max(monData.U8(id, 22), 1), charLoc: true}
	world.GENSYSTEM_pPool = append(world.GENSYSTEM_pPool, spawner)
	world.GENSYSTEM_Produce(spawner)
}

// ---------- bestiář a statistiky ----------
//
// Bestiář (tlačítko v inventáři vedle Recipes): příšery, které hráč aspoň jednou zabil – úroveň, počet zabití,
// mapy s jejich generátory (MAP objekty typu 2) a šance na kořist podle DROPINFO / DROPMISC / MONSTERDROP
// (stejné výpočty jako CHARSYSTEM_DropItem a ITEMSYSTEM_MakeMisc, bez bonusu Item Drop Chance).

// Stats – statistiky hry (Options → Statistics); ukládají se s hrou.
type Stats struct {
	Kills        map[int]int `json:"kills,omitempty"`  // MONDATA → počet zabití
	Bosses       []int       `json:"bosses,omitempty"` // poražení bossové (MONDATA, každý jednou)
	StrongestHit int         `json:"hit,omitempty"`    // nejsilnější zásah družiny
	Deaths       int         `json:"deaths,omitempty"` // padlí členové družiny
	Money        int         `json:"money,omitempty"`  // sebrané peníze (bez prodeje a odměn)
	Quests       int         `json:"quests,omitempty"` // splněné úkoly
	Walked       int         `json:"walked,omitempty"` // ušlé pixely hrdiny (16 px = 1 m)
	DamageDealt  int64       `json:"dealt,omitempty"`  // poškození udělené družinou
	DamageTaken  int64       `json:"taken,omitempty"`  // poškození přijaté družinou
	GameOvers    int         `json:"gameOvers,omitempty"`
}

// TotalKills – zabité příšery celkem.
func (stats *Stats) TotalKills() int {
	n := 0
	for _, k := range stats.Kills {
		n += k
	}
	return n
}

// countKill – CHARSYSTEM_Die: zabitá nepřátelská příšera (rozbitné předměty se nepočítají).
func (world *World) countKill(target *Char) {
	if world.InSolo() { // za ??? (část bez hrdiny) se nepočítá
		return
	}
	if target.Team == TeamPlayer && world.inParty(target) {
		world.Stats.Deaths++
		return
	}
	if target.Kind != KindMonster || target.Team != TeamEnemy || target.Data >= MonBush && target.Data <= MonOre || target.summoner != nil {
		return
	}
	if world.Stats.Kills == nil {
		world.Stats.Kills = map[int]int{}
	}
	world.Stats.Kills[target.Data]++
	if CHARBOSS_IsBoss(target.Data) != "" && !slices.Contains(world.Stats.Bosses, target.Data) {
		world.Stats.Bosses = append(world.Stats.Bosses, target.Data)
	}
}

// BestiaryDrop – možná kořist: název a šance v procentech za jedno zabití.
type BestiaryDrop struct {
	Name  string
	Pct   float64
	Quest bool // jen během úkolu (QUESTDROP)
	Item  int  // předmět (pořadí při stejné šanci i jménu); záporné = peníze, náhodné vybavení, unikát
}

// BestiaryEntry – údaje o příšeře pro bestiář.
type BestiaryEntry struct {
	ID, Level, Kills int
	Name             string
	Boss             bool
	Maps             []string
	Drops            []BestiaryDrop
}

// BestiaryList – zabité příšery seřazené podle úrovně a jména.
func (world *World) BestiaryList() []int {
	monData := world.Res.Game.T("MONDATA")
	var ids []int
	for id, n := range world.Stats.Kills {
		if n > 0 && id < monData.Count {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		li, lj := monData.U8(ids[i], 2), monData.U8(ids[j], 2)
		if li != lj {
			return li < lj
		}
		if ni, nj := world.monsterName(ids[i]), world.monsterName(ids[j]); ni != nj {
			return ni < nj
		}
		return ids[i] < ids[j] // stejná úroveň i jméno: podle ID (jinak by řádky problikávaly)
	})
	return ids
}

func (world *World) monsterName(id int) string {
	return res.CleanText(world.Res.Text.Get(world.Res.Game.T("MONDATA").U16(id, 0)))
}

// monsterMaps – mapa → příšery jejích generátorů (spočítá se jednou pro data hry).
var monsterMaps struct {
	sync.Mutex
	res  *res.Res
	byID map[int][]int
}

func (world *World) mapsOf(id int) []int {
	monsterMaps.Lock()
	defer monsterMaps.Unlock()
	if monsterMaps.res != world.Res {
		monsterMaps.res, monsterMaps.byID = world.Res, map[int][]int{}
		for m := 0; m < world.Res.Maps.Len(); m++ {
			gameMap, err := world.Res.Maps.Map(m)
			if err != nil {
				continue
			}
			for _, object := range gameMap.Objects {
				if object.Kind == 2 && !slices.Contains(monsterMaps.byID[object.ID], m) {
					monsterMaps.byID[object.ID] = append(monsterMaps.byID[object.ID], m)
				}
			}
		}
	}
	return monsterMaps.byID[id]
}

// miscPick – ITEMSYSTEM_MakeMisc pro daný hod roll (0–10000): řádek DROPMISC, nebo -1 (nic).
func (world *World) miscPick(row, level, roll int) int {
	dropInfo, dropMisc := world.Res.Game.T("DROPINFO"), world.Res.Game.T("DROPMISC")
	if row < 0 || row >= dropInfo.Count {
		return -1
	}
	first, n := dropInfo.U16(row, 10), dropInfo.U8(row, 12)
	cum := 0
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
				return -1
			}
			return e
		}
		if inGroup && fl&2 != 0 {
			inGroup, active = false, false
		}
	}
	return -1
}

// Bestiary – údaje o příšeře id.
func (world *World) Bestiary(id int) BestiaryEntry {
	gameData := world.Res.Game
	monData, dropInfo, dropMisc, monsterDrop := gameData.T("MONDATA"), gameData.T("DROPINFO"), gameData.T("DROPMISC"), gameData.T("MONSTERDROP")
	entry := BestiaryEntry{ID: id, Name: world.monsterName(id), Level: max(monData.U8(id, 2), 1), Kills: world.Stats.Kills[id], Boss: CHARBOSS_IsBoss(id) != ""}
	for _, m := range world.mapsOf(id) {
		if name := world.Res.MapName(m); name != "" && !slices.Contains(entry.Maps, name) {
			entry.Maps = append(entry.Maps, name)
		}
	}
	itemName := func(item int) string { return world.ITEMSYSTEM_GetSimpleNameEx(&Item{ID: item}) }
	row := world.dropRow(&Char{Data: id})
	typ := monData.U8(id, 3)
	chance := func(i int) float64 {
		if i == 0 && typ >= 3 && typ <= 5 {
			return 0
		}
		pct := 100 // obtížnost (port), jako CHARSYSTEM_DropItem
		switch diff := Difficulties[world.Difficulty]; i {
		case 1, 2, 4:
			pct = diff.Drop
		case 3:
			pct = diff.Unique
		}
		return float64(dropInfo.U16(row, 2*i)) / 100 * float64(pct) / 100 // desetitisíciny → %
	}
	if c := chance(0); c > 0 {
		entry.Drops = append(entry.Drops, BestiaryDrop{Name: "Money", Pct: c, Item: -3})
	}
	if c := chance(1); c > 0 {
		entry.Drops = append(entry.Drops, BestiaryDrop{Name: "Random equipment", Pct: c, Item: -2})
	}
	if c := chance(3); c > 0 {
		entry.Drops = append(entry.Drops, BestiaryDrop{Name: "Unique item", Pct: c, Item: -1})
	}
	if c := chance(2); c > 0 { // různé: rozložení přes všechny hody MakeMisc
		counts := map[int]int{}
		for roll := 0; roll <= 10000; roll++ {
			if e := world.miscPick(row, entry.Level, roll); e >= 0 {
				counts[dropMisc.U16(e, 0)]++
			}
		}
		for item, n := range counts {
			if !world.ITEMSYSTEM_IsBagItem(item) { // tašky a Recipe Book v portu nepadají (MAPITEMSYSTEM_Add)
				entry.Drops = append(entry.Drops, BestiaryDrop{Name: itemName(item), Pct: c * float64(n) / 10001, Item: item})
			}
		}
	}
	if c := chance(4); c > 0 { // pevná kořist (MONSTERDROP: procenta v rámci hodu)
		for i := 0; i < monsterDrop.Count; i++ {
			if monsterDrop.U16(i, 0) == id && !world.ITEMSYSTEM_IsBagItem(monsterDrop.U16(i, 2)) {
				entry.Drops = append(entry.Drops, BestiaryDrop{Name: itemName(monsterDrop.U16(i, 2)), Pct: c * float64(monsterDrop.U8(i, 4)) / 100, Item: monsterDrop.U16(i, 2)})
			}
		}
	}
	questDrop := gameData.T("QUESTDROP")
	for i := 0; questDrop != nil && i < questDrop.Count; i++ {
		if questDrop.U16(i, 0) == id && !world.ITEMSYSTEM_IsBagItem(questDrop.U16(i, 2)) {
			if rate := world.MONSYSTEM_GetQuestItemDropRate(id, questDrop.U16(i, 2)); rate > 0 {
				entry.Drops = append(entry.Drops, BestiaryDrop{Name: itemName(questDrop.U16(i, 2)), Pct: float64(rate), Quest: true, Item: questDrop.U16(i, 2)})
			}
		}
	}
	sort.SliceStable(entry.Drops, func(i, j int) bool { // stejná šance: podle jména, pak předmětu (mapa counts nemá pořadí)
		a, b := entry.Drops[i], entry.Drops[j]
		if a.Pct != b.Pct {
			return a.Pct > b.Pct
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Item < b.Item
	})
	return entry
}
