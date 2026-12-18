package game

import (
	"fmt"

	"inotia3/res"
)

// ACTSYSTEM_FindTrainID – řádek SKILLTRAIN pro třídu a pořadí dovednosti (+8).
func (world *World) ACTSYSTEM_FindTrainID(cls, slot int) int {
	skillTrain := world.Res.Game.T("SKILLTRAIN")
	for i := 0; i < skillTrain.Count; i++ {
		if skillTrain.U8(i, 0) == cls && skillTrain.U8(i, 8) == slot {
			return i
		}
	}
	return -1
}

// Cíle akcí (ACTDATA+2 / ACTUNIT+1) – CHAR_MakeTargetList.
const (
	TgtNone       = 0  // pasivní
	TgtSelf       = 1  // sesilatel
	TgtEnemy      = 2  // hlavní cíl
	TgtAreaSelf   = 3  // nepřátelé kolem sesilatele / místa dopadu
	TgtAlly       = 4  // nejraněnější spojenec v dosahu (CHAR_SelectHealTarget)
	TgtParty      = 5  // spojenci kolem
	TgtBest       = 6  // nejlepší volný cíl (CHAR_FindBestTarget)
	TgtAreaAll    = 7  // všichni kolem
	TgtEnemy2     = 8  // hlavní cíl
	TgtAreaEnemy  = 9  // nepřátelé kolem cíle sesilatele
	TgtControlled = 10 // postavy ovládnuté sesilatelem
	TgtRain       = 11 // hlavní cíl, po dopadu všichni v kruhu
)

// ACTDATA_NeedTarget – akce se sesílá na vybraného nepřítele.
func ACTDATA_NeedTarget(tt int) bool {
	return tt == TgtEnemy || tt == TgtEnemy2 || tt == TgtAreaEnemy || tt == TgtRain || tt == TgtBest
}

// Typy jednotek akce (ACTUNIT+0) – CHAR_ProcessActUnit.
const (
	UnitPhysical = 0
	UnitMagic    = 1
	UnitBuff     = 2
	UnitState    = 3
	UnitPassive  = 4
	UnitHeal     = 5
	UnitSetAttr  = 10
	UnitResetAtt = 11
	UnitResetCD  = 12
)

// SkillInfo – dovednost třídy (SKILLTRAIN, 9 B).
type SkillInfo struct {
	Train    int // index v SKILLTRAIN
	Act      int // index v ACTDATA
	Passive  bool
	ReqLevel int
	Step     int
	MaxLevel int
	Desc     int // index v SKILLDESC (-1 = žádný)
}

// ClassSkills – dovednosti třídy v pořadí z dat.
func (world *World) ClassSkills(class int) []SkillInfo {
	skillTrain := world.Res.Game.T("SKILLTRAIN")
	skillDesc := world.Res.Game.T("SKILLDESC")
	var out []SkillInfo
	for i := 0; i < skillTrain.Count; i++ {
		if skillTrain.U8(i, 0) != class {
			continue
		}
		skill := SkillInfo{Train: i, Act: skillTrain.U8(i, 1), Passive: skillTrain.U8(i, 2) == 1, ReqLevel: skillTrain.U8(i, 4),
			MaxLevel: skillTrain.U8(i, 5), Step: skillTrain.U8(i, 7), Desc: -1}
		for k := 0; k < skillDesc.Count; k++ {
			if skillDesc.U8(k, 0) == skill.Act {
				skill.Desc = k
				break
			}
		}
		out = append(out, skill)
	}
	return out
}

// ActName – jméno akce (ACTDATA+0).
func (world *World) ActName(act int) string {
	return res.CleanText(world.Res.Text.Get(world.Res.Game.T("ACTDATA").U16(act, 0)))
}

// trainOf vrátí SKILLTRAIN akce (ACTDATA+22).
func (world *World) trainOf(act int) int { return world.Res.Game.T("ACTDATA").S8(act, 22) }

// baseLevel – SKILLTRAIN+4 (proměnná b ve vzorcích dovedností).
func (world *World) baseLevel(act int) int {
	if tr := world.trainOf(act); tr >= 0 {
		return world.Res.Game.T("SKILLTRAIN").U8(tr, 4)
	}
	return 0
}

// ACTDATA_GetMana – cena many (vzorec ACTDATA+12, a = úroveň dovednosti, b = základní úroveň).
func (world *World) ACTDATA_GetMana(act, lvl int) int {
	if lvl <= 0 {
		return 0
	}
	f := world.formula(world.Res.Game.T("ACTDATA").U16(act, 12))
	if f == "" {
		return 0
	}
	return CAL_Calculate(f, lvl, world.baseLevel(act))
}

// SkillCooldown – ACTDATA+14 v sekundách → ticky.
func (world *World) SkillCooldown(act int) int { return world.Res.Game.T("ACTDATA").U16(act, 14) * 15 }

// ACTDATA_GetIcon – číslo ikony dovednosti (ACTDATA+9) v skillicon.png.
func (world *World) ACTDATA_GetIcon(act int) int {
	actData := world.Res.Game.T("ACTDATA")
	if act < 0 || act >= actData.Count {
		return -1
	}
	return actData.U8(act, 9)
}

// ---------- ACTTRANSSYSTEM: střely a přenášené účinky akcí ----------
//
// Akce s ACTDATA+7 == 2 (luk, magické střely, ohnivé koule …) nezasahují okamžitě. CHAR_ProcessAction
// pro každý cíl vytvoří položku ACTTRANS podle ACTTRANSMIT (řádek ACTDATA+8); účinek akce se provede
// až v okamžiku dopadu (CHAR_ProcessActionDirectByActTrans).
//
// ACTTRANSMIT (8 B): +0 druh (0 efekt na cíli, 1 střela sledující cíl, 2 střela na pevné místo),
// +1 příznaky (bit0 sprite z i_ui.dat místo animace, bit1 natočit sprite podle směru, bit2 aditivní
// kreslení), +2 u16 EFFECTINFO / sprite, +4 snímek zásahu (druh 0), +5 s8 efekt dopadu (EFFECTINFO),
// +6 poloměr zásahu (v osmipixelech), +7 s8 řádek ACTTRANSMIT_ADD.
//
// ACTTRANSMIT_ADD (13 B): +1/+3 s16 posun startu od sesilatele, +5 poddruh cíle u druhu 2
// (0 cíl, 1 svisle o +8, 2 vodorovně o +6, 3 posun +6/+8, 4 paprsky do kruhu), +6/+8 s16 posun cíle,
// +10 rychlost (px/tik, výchozí 12), +11 počet paprsků, +12 počet variant efektu.

const actTransMax = 32 // ACTTRANSSYSTEM_nUsedInfo: 32 bitů

// Druhy přenosu (ACTTRANSMIT+0, field_16).
const (
	TransEffect   = 0
	TransTrace    = 1
	TransPosition = 2
)

// ACTTRANS – položka ACTTRANSSYSTEM_pPool (32 B).
type ACTTRANS struct {
	Src, Dst *Char // +0, +4
	X, Y     int   // +8, +a: aktuální pozice
	Act      int   // +c: ACTDATA
	Level    int   // +e: úroveň akce
	State    int   // +f: 0 nová, 1 letí, 2 dopadla
	Frame    int   // +10
	Len      int   // +11: počet snímků animace
	Rot      int   // +12: natočení spritu (stupně)
	Trans    int   // +14: ACTTRANSMIT
	HitFrame int   // +15: snímek zásahu (druh 0)
	Type     int   // +16
	Effect   int   // +18: EFFECTINFO nebo sprite i_ui.dat
	DX, DY   int   // +1a, +1c: cílový bod
	BX, BY   int   // výchozí bod (pro ohon CHARBOSS_AddEffectTail)
}

// ACTTRANSSYSTEM_Allocate – volné místo v poolu.
func (world *World) ACTTRANSSYSTEM_Allocate() bool {
	return len(world.ACTTRANSSYSTEM_pPool) < actTransMax
}

// ACTTRANSSYSTEM_RemoveAll – vyprázdní pool (změna mapy).
func (world *World) ACTTRANSSYSTEM_RemoveAll() { world.ACTTRANSSYSTEM_pPool = nil }

// ACTTRANSSYSTEM_Make – přenos akce act od src k dst.
func (world *World) ACTTRANSSYSTEM_Make(src, dst *Char, act, level int) *ACTTRANS {
	gameData := world.Res.Game
	actData, actTransmit, actTransmitAdd, effectInfo := gameData.T("ACTDATA"), gameData.T("ACTTRANSMIT"), gameData.T("ACTTRANSMIT_ADD"), gameData.T("EFFECTINFO")
	tr := actData.S8(act, 8)
	if tr < 0 || tr >= actTransmit.Count || !world.ACTTRANSSYSTEM_Allocate() || src == nil || dst == nil {
		return nil
	}
	flags := actTransmit.U8(tr, 1)
	eff := actTransmit.U16(tr, 2)
	size := 0
	if flags&1 == 0 {
		if eff >= effectInfo.Count {
			return nil
		}
		size = world.SNASYS_GetFrameSize(effectInfo.S8(eff, 4), effectInfo.S16(eff, 0))
		if size <= 0 {
			return nil
		}
	}
	trans := &ACTTRANS{Src: src, Dst: dst, Act: act, Level: level}
	add := actTransmit.S8(tr, 7)
	switch actTransmit.S8(tr, 0) {
	case TransTrace:
		trans.DX, trans.DY = dst.X, dst.Y
		if add >= 0 {
			trans.X, trans.Y = src.X+actTransmitAdd.S16(add, 1), src.Y+actTransmitAdd.S16(add, 3)
		} else {
			trans.X, trans.Y = src.X, src.Y-15
		}
	case TransPosition:
		if add < 0 {
			return nil
		}
		trans.X, trans.Y = src.X+actTransmitAdd.S16(add, 1), src.Y+actTransmitAdd.S16(add, 3)
		switch actTransmitAdd.U8(add, 5) {
		case 0:
			trans.DX, trans.DY = dst.X, dst.Y
		case 1:
			trans.DX, trans.DY = trans.X, trans.Y+actTransmitAdd.S16(add, 8)
		case 2:
			trans.DX, trans.DY = trans.X+actTransmitAdd.S16(add, 6), trans.Y
		case 3:
			trans.DX, trans.DY = trans.X+actTransmitAdd.S16(add, 6), trans.Y+actTransmitAdd.S16(add, 8)
		case 4: // paprsky do kruhu + jeden hlavní
			n := actTransmitAdd.S8(add, 11)
			for i := 1; i < n; i++ {
				world.ACTTRANSSYSTEM_MakeRadiate(src, dst, act, level, i, n)
			}
			trans.DX, trans.DY = trans.X+actTransmitAdd.S16(add, 6), trans.Y+actTransmitAdd.S16(add, 8)
		}
	default:
		trans.X, trans.Y = dst.X, dst.Y
		trans.DX, trans.DY = dst.X, dst.Y
	}
	trans.BX, trans.BY = trans.X, trans.Y
	trans.Len = size
	trans.Trans = tr
	trans.HitFrame = actTransmit.U8(tr, 4)
	trans.Type = actTransmit.S8(tr, 0)
	trans.Effect = eff
	if flags&2 != 0 && flags&1 != 0 {
		ACTTRANSSYSTEM_SetSprite(trans, trans.DX-src.X, trans.DY-src.Y)
	}
	world.ACTTRANSSYSTEM_pPool = append(world.ACTTRANSSYSTEM_pPool, trans)
	return trans
}

// ACTTRANSSYSTEM_MakeRadiate – jeden paprsek kruhové střely (poddruh 4): úhel 360*i/n,
// délka = vzdálenost (+6,+8) + náhodně 0–16, efekt náhodně z ACTTRANSMIT_ADD+12 variant.
func (world *World) ACTTRANSSYSTEM_MakeRadiate(src, dst *Char, act, level, i, n int) bool {
	gameData := world.Res.Game
	actData, actTransmit, actTransmitAdd, effectInfo := gameData.T("ACTDATA"), gameData.T("ACTTRANSMIT"), gameData.T("ACTTRANSMIT_ADD"), gameData.T("EFFECTINFO")
	tr := actData.S8(act, 8)
	if tr < 0 || actTransmit.S8(tr, 0) != TransPosition {
		return false
	}
	add := actTransmit.S8(tr, 7)
	if add < 0 || actTransmitAdd.U8(add, 5) != 4 || !world.ACTTRANSSYSTEM_Allocate() {
		return false
	}
	eff := actTransmit.U16(tr, 2)
	if eff >= effectInfo.Count {
		return false
	}
	size := world.SNASYS_GetFrameSize(effectInfo.S8(eff, 4), effectInfo.S16(eff, 0))
	if size <= 0 {
		return false
	}
	trans := &ACTTRANS{Src: src, Dst: dst, Act: act, Level: level}
	trans.X, trans.Y = src.X+actTransmitAdd.S16(add, 1), src.Y+actTransmitAdd.S16(add, 3)
	dist := MATH_GetDistance(0, 0, actTransmitAdd.S16(add, 6), actTransmitAdd.S16(add, 8)) + MATH_GetRandom(0, 16)
	ang := 360 * i / n
	trans.DX = MATH_Cos100(ang)*dist/100 + trans.X
	trans.DY = MATH_Sin100(ang)*dist/100 + trans.Y
	trans.BX, trans.BY = trans.X, trans.Y
	trans.Len = size
	trans.Trans = tr
	trans.HitFrame = actTransmit.U8(tr, 4)
	trans.Type = TransPosition
	trans.Effect = eff + MATH_GetRandom(0, max(actTransmitAdd.S8(add, 12)-1, 0))
	if fl := actTransmit.U8(tr, 1); fl&2 != 0 && fl&1 != 0 {
		ACTTRANSSYSTEM_SetSprite(trans, trans.DX-src.X, trans.DY-src.Y)
	}
	world.ACTTRANSSYSTEM_pPool = append(world.ACTTRANSSYSTEM_pPool, trans)
	return true
}

// ACTTRANSSYSTEM_SetSprite – natočení spritu šípu podle směru letu: sprite +0 svisle,
// +1…+3 postupně šikměji (poměr |100*dy/dx| > 150, > 67, jinak), otočený o 0/90/180/270°.
func ACTTRANSSYSTEM_SetSprite(trans *ACTTRANS, dx, dy int) {
	rot, v := 0, 0
	if dx != 0 {
		r := MATH_Abs(100 * dy / dx)
		switch {
		case r > 503:
			if dy > 0 {
				rot = 0
			} else {
				rot = 180
			}
		case r > 20:
			a, b := 3, 1 // a = varianta pro kvadranty 0°/180°, b = zrcadlová
			if r > 150 {
				a, b = 1, 3
			} else if r > 67 {
				a, b = 2, 2
			}
			if dx < 0 {
				if dy < 0 {
					rot, v = 180, a
				} else {
					rot, v = 90, b
				}
			} else {
				if dy >= 0 {
					rot, v = 0, a
				} else {
					rot, v = 270, b
				}
			}
		default:
			rot = 90
			if dx > 0 {
				rot = 270
			}
		}
	} else if dy > 0 {
		rot = 0
	} else {
		rot = 180
	}
	trans.Rot = rot
	trans.Effect += v
}

// actTransStep – posun o rychlost speed po přímce k (tx, ty) (ACTTRANS_ProcessPosition/Trace).
func actTransStep(x, y, tx, ty, speed int) (int, int) {
	sx, sy := 1, 1
	if x > tx {
		sx = -1
	}
	if y > ty {
		sy = -1
	}
	var mx, my int
	switch {
	case x == tx:
		my = sy * speed
	case y == ty:
		mx = sx * speed
	default:
		dx, dy := tx-x, ty-y
		d2 := dx*dx + dy*dy
		if MATH_Abs(dx) > MATH_Abs(dy) {
			mx = speed * sx * dx * dx / d2
			my = 100*dy/dx*(x+mx-tx)/100 + ty - y
		} else {
			my = dy * sy * speed * dy / d2
			mx = 100*dx/dy*(y+my-ty)/100 + tx - x
		}
	}
	return x + mx, y + my
}

// actTransSpeed – rychlost střely: ACTTRANSMIT_ADD+10, jinak 12.
func (world *World) actTransSpeed(tr int) int {
	if add := world.Res.Game.T("ACTTRANSMIT").S8(tr, 7); add >= 0 {
		return world.Res.Game.T("ACTTRANSMIT_ADD").U8(add, 10)
	}
	return 12
}

// ACTTRANS_ProcessEffect – druh 0: animace na cíli, účinek na snímku HitFrame.
func (world *World) ACTTRANS_ProcessEffect(trans *ACTTRANS) bool {
	if trans.State == 0 {
		trans.State = 1
	} else {
		trans.Frame++
	}
	if trans.Len <= trans.Frame {
		return false
	}
	if trans.HitFrame == trans.Frame {
		trans.State = 2
		world.ACTTRANS_ProcessAction(trans)
	}
	return true
}

// ACTTRANS_ProcessTrace – druh 1: střela sleduje cíl (míří 10 px nad nohy).
func (world *World) ACTTRANS_ProcessTrace(trans *ACTTRANS) bool {
	if trans.State == 2 {
		return false
	}
	speed := world.actTransSpeed(trans.Trans)
	tx, ty := trans.Dst.X, trans.Dst.Y-10
	if speed > MATH_GetDistance(trans.X, trans.Y, tx, ty) {
		trans.X, trans.Y = tx, ty
		world.ACTTRANS_ProcessAction(trans)
		trans.State = 2
		return true
	}
	trans.X, trans.Y = actTransStep(trans.X, trans.Y, tx, ty, speed)
	if trans.State != 0 {
		trans.Frame++
	} else {
		trans.State = 1
	}
	return true
}

// ACTTRANS_ProcessPosition – druh 2: střela letí na pevný bod.
func (world *World) ACTTRANS_ProcessPosition(trans *ACTTRANS) bool {
	if trans.State == 2 {
		return false
	}
	speed := world.actTransSpeed(trans.Trans)
	if speed > MATH_GetDistance(trans.X, trans.Y, trans.DX, trans.DY) {
		trans.X, trans.Y = trans.DX, trans.DY
		trans.State = 2
		world.ACTTRANS_ProcessAction(trans)
		return true
	}
	trans.X, trans.Y = actTransStep(trans.X, trans.Y, trans.DX, trans.DY, speed)
	if trans.State != 0 {
		trans.Frame++
	} else {
		trans.State = 1
	}
	return true
}

// ACTTRANS_ProcessAction – dopad: účinek akce, efekt dopadu (ACTTRANSMIT+5), otřes (ACTDATA+10 bit3),
// vibrace (ACTDATA+11).
func (world *World) ACTTRANS_ProcessAction(trans *ACTTRANS) {
	gameData := world.Res.Game
	actData, actTransmit, effectInfo := gameData.T("ACTDATA"), gameData.T("ACTTRANSMIT"), gameData.T("EFFECTINFO")
	world.CHAR_ProcessActionDirectByActTrans(trans)
	if e := actTransmit.S8(trans.Trans, 5); e >= 0 && e < effectInfo.Count {
		world.EFFECTSYSTEM_AddEffectWithEffectID(e, trans.X, trans.Y, effectInfo.S8(e, 3))
	}
	if actData.U8(trans.Act, 10)&8 != 0 {
		world.MAP_SetShake(1)
	}
	if v := actData.U8(trans.Act, 11); v != 0 {
		VIBRATION_Play(v)
	}
	world.CHARBOSS_AddEffectHolyBless(trans)
}

// ACTTRANSSYSTEM_Process – posun všech přenosů, dokončené se uvolní.
func (world *World) ACTTRANSSYSTEM_Process() {
	if len(world.ACTTRANSSYSTEM_pPool) == 0 {
		return
	}
	cur := world.ACTTRANSSYSTEM_pPool
	world.ACTTRANSSYSTEM_pPool = nil // ProcessAction může vytvářet nové přenosy (přidají se za zpracované)
	keep := make([]*ACTTRANS, 0, len(cur))
	for _, trans := range cur {
		alive := false
		switch trans.Type {
		case TransTrace:
			alive = world.ACTTRANS_ProcessTrace(trans)
		case TransPosition:
			alive = world.ACTTRANS_ProcessPosition(trans)
		case TransEffect:
			alive = world.ACTTRANS_ProcessEffect(trans)
		}
		if alive {
			keep = append(keep, trans)
		}
	}
	world.ACTTRANSSYSTEM_pPool = append(keep, world.ACTTRANSSYSTEM_pPool...)
	if len(world.ACTTRANSSYSTEM_pPool) > actTransMax {
		world.ACTTRANSSYSTEM_pPool = world.ACTTRANSSYSTEM_pPool[:actTransMax]
	}
}

// CHAR_ProcessActionDirectByActTrans – jednotky akce při dopadu přenosu: cíle kolem místa dopadu
// v poloměru ACTTRANSMIT+6; typ cíle 11 po dopadu (stav 2) bere všechny v dosahu.
func (world *World) CHAR_ProcessActionDirectByActTrans(trans *ACTTRANS) {
	rng := world.Res.Game.T("ACTTRANSMIT").U8(trans.Trans, 6)
	primary := func(typ int) *Char {
		if typ == 11 && trans.State == 2 {
			return nil
		}
		return trans.Dst
	}
	world.processActUnits(trans.Src, trans.Act, trans.Level, trans.X, trans.Y, rng, primary)
}

// ---------- EFFECTSYSTEM: vizuální efekty (i_effect.dat a další skupiny SNASYS) ----------
//
// Původní hra má dva globální seznamy efektů – horní (EFFECTSYSTEM_pTopList, kreslí se nad
// postavami) a pozemní (EFFECTSYSTEM_pGroundList, pod postavami) – a k tomu seznam efektů každé
// postavy (CHAR +0x1f0), který se kreslí hned po postavě na její aktuální pozici.
// Typ seznamu určuje EFFECTINFO+3: 0 = horní, 3 = pozemní, jinak seznam postavy.

// Seznamy efektů (EFFECTINFO+3).
const (
	EffectListTop    = 0
	EffectListChar   = 1
	EffectListGround = 3
)

// EFFECT – položka EFFECTPOOL.
type EFFECT struct {
	Group int  // skupina SNASYS (0 character, 1 effect, 2–6 monster, 7 npc, 8 item, 9 ui)
	Anim  int  // animace v balíku skupiny
	ID    int  // řádek EFFECTINFO (efekty postavy), jinak -1
	Frame int  // aktuální snímek
	Len   int  // počet snímků (SNASYS_GetFrameSize)
	X, Y  int  // pozice na mapě (u efektů postavy se nepoužije)
	Flip  bool // zrcadlit (efekty útoku otočené doleva)
	Head  bool // EFFECTINFO+2 bit4: kreslit u hlavy postavy
}

// EFFECTDAMAGE – číslo poškození (EFFECTSYSTEM_AddDamage): typ 1 malé žluté, 2 velké žluté,
// 3–4 malé červené (zásah hráčovy strany); 12 snímků, od 4. stoupá o 3 px, poslední 4 mizí.
type EFFECTDAMAGE struct {
	Type  int
	Frame int
	Len   int
	Value int
	X, Y  int
	Alpha int // 0–100
}

// SNASYS_GetFrameSize – počet snímků animace dané skupiny (0 = neexistuje).
func (world *World) SNASYS_GetFrameSize(group, anim int) int {
	if group < 0 || group >= len(spriteGroups()) || anim < 0 {
		return 0
	}
	pack, err := world.Res.Pack(spriteGroups()[group])
	if err != nil {
		return 0
	}
	animation, err := pack.Animation(anim)
	if err != nil {
		return 0
	}
	return len(animation.Frames)
}

// EFFECTSYSTEM_AddEffectWithGroup – přidá efekt do horního (list 0) nebo pozemního (list 3) seznamu.
func (world *World) EFFECTSYSTEM_AddEffectWithGroup(group, anim, x, y, list int, flip bool) bool {
	n := world.SNASYS_GetFrameSize(group, anim)
	if n <= 0 {
		return false
	}
	effect := &EFFECT{Group: group, Anim: anim, ID: -1, Len: n, X: x, Y: y, Flip: flip}
	switch list {
	case EffectListTop:
		world.EFFECTSYSTEM_pTopList = append(world.EFFECTSYSTEM_pTopList, effect)
	case EffectListGround:
		world.EFFECTSYSTEM_pGroundList = append(world.EFFECTSYSTEM_pGroundList, effect)
	default:
		return false
	}
	return true
}

// EFFECTSYSTEM_AddEffectWithEffectID – efekt podle řádku EFFECTINFO (skupina +4, animace +0).
func (world *World) EFFECTSYSTEM_AddEffectWithEffectID(id, x, y, list int) {
	effectInfo := world.Res.Game.T("EFFECTINFO")
	if id < 0 || id >= effectInfo.Count {
		return
	}
	world.EFFECTSYSTEM_AddEffectWithGroup(effectInfo.S8(id, 4), effectInfo.S16(id, 0), x, y, list, false)
}

// EFFECTSYSTEM_AddEffect – efekt ze skupiny 1 (i_effect.dat).
func (world *World) EFFECTSYSTEM_AddEffect(anim, x, y, list int, flip bool) {
	world.EFFECTSYSTEM_AddEffectWithGroup(1, anim, x, y, list, flip)
}

// EFFECTSYSTEM_ProcessList – posun snímků obou globálních seznamů, dokončené efekty zmizí.
func (world *World) EFFECTSYSTEM_ProcessList() {
	step := func(l []*EFFECT) []*EFFECT {
		keep := l[:0]
		for _, effect := range l {
			effect.Frame++
			if effect.Frame < effect.Len {
				keep = append(keep, effect)
			}
		}
		return keep
	}
	world.EFFECTSYSTEM_pGroundList = step(world.EFFECTSYSTEM_pGroundList)
	world.EFFECTSYSTEM_pTopList = step(world.EFFECTSYSTEM_pTopList)
}

// EFFECTSYSTEM_Process – seznamy efektů, čísla poškození, střely, otřesy.
func (world *World) EFFECTSYSTEM_Process() {
	world.EFFECTSYSTEM_ProcessList()
	world.EFFECTSYSTEM_ProcessDamage()
}

// EFFECTSYSTEM_RemoveAll – vyprázdní globální seznamy (změna mapy).
func (world *World) EFFECTSYSTEM_RemoveAll() {
	world.EFFECTSYSTEM_pTopList, world.EFFECTSYSTEM_pGroundList = nil, nil
	world.EFFECTSYSTEM_pDamage = nil
	world.ACTTRANSSYSTEM_RemoveAll()
}

// EFFECTSYSTEM_AddDamage – nové číslo poškození (max. 16 současně).
func (world *World) EFFECTSYSTEM_AddDamage(typ, value, x, y int) {
	if len(world.EFFECTSYSTEM_pDamage) >= 16 {
		world.EFFECTSYSTEM_pDamage = world.EFFECTSYSTEM_pDamage[1:]
	}
	damage := &EFFECTDAMAGE{Type: typ, Value: value, X: x, Y: y, Alpha: 100}
	if typ >= 1 && typ <= 4 {
		damage.Len = 12
	}
	world.EFFECTSYSTEM_pDamage = append(world.EFFECTSYSTEM_pDamage, damage)
}

// EFFECTDAMAGE_Process – stoupání a mizení čísla.
func EFFECTDAMAGE_Process(damage *EFFECTDAMAGE) {
	if damage.Type >= 1 && damage.Type <= 4 && damage.Frame > 3 {
		damage.Y -= 3
		if damage.Frame >= damage.Len-4 {
			damage.Alpha -= 25
		}
	}
	damage.Frame++
}

// EFFECTSYSTEM_ProcessDamage – posune čísla poškození.
func (world *World) EFFECTSYSTEM_ProcessDamage() {
	keep := world.EFFECTSYSTEM_pDamage[:0]
	for _, damage := range world.EFFECTSYSTEM_pDamage {
		EFFECTDAMAGE_Process(damage)
		if damage.Len > damage.Frame {
			keep = append(keep, damage)
		}
	}
	world.EFFECTSYSTEM_pDamage = keep
}

// damageSlot – CHAR_AddDamageEffect: tři střídající se posuny, aby se čísla nepřekrývala.
var damageSlotX = [3]int{0, 3, -3}
var damageSlotY = [3]int{0, 2, -2}

// CHAR_AddDamageEffect – číslo poškození nad postavou: žluté u nepřátel, červené u hráčovy strany.
func (world *World) CHAR_AddDamageEffect(character *Char, dmg int, crit bool) {
	if character == nil {
		return
	}
	typ := 3
	if character.Team != TeamPlayer {
		typ = 1
	}
	x := damageSlotX[character.dmgSlot] + character.X
	y := damageSlotY[character.dmgSlot] + character.Y - 36
	if crit {
		typ++
		y += 3
	}
	world.EFFECTSYSTEM_AddDamage(typ, dmg, x, y)
	character.dmgSlot = (character.dmgSlot + 1) % 3
}

// ---------- efekty postavy (CHAR +0x1f0) ----------

// CHAR_AddEffect – efekt EFFECTINFO[id] do seznamu postavy (hraje jednou).
// Účinky 0 a 1 (jiskra zásahu) se nepřidají, když nepřítel zasáhne hráčovu stranu.
func (world *World) CHAR_AddEffect(src, owner *Char, id int) {
	if owner == nil {
		return
	}
	if id <= 1 && src != nil && src.Team == TeamEnemy && owner.Team == TeamPlayer {
		return
	}
	world.charEffect(owner, id)
}

func (world *World) charEffect(owner *Char, id int) bool {
	effectInfo := world.Res.Game.T("EFFECTINFO")
	if id < 0 || id >= effectInfo.Count {
		return false
	}
	g, anim := effectInfo.S8(id, 4), effectInfo.S16(id, 0)
	n := world.SNASYS_GetFrameSize(g, anim)
	if anim < 0 || n <= 0 {
		return false
	}
	owner.effects = append(owner.effects, &EFFECT{Group: g, Anim: anim, ID: id, Len: n, Head: effectInfo.U8(id, 2)&16 != 0})
	return true
}

// CHAR_AddActEffect – efekt akce podle EFFECTINFO+3 do horního/pozemního seznamu
// na pozici postavy, nebo do seznamu postavy. EFFECTINFO+2 bit2: jen když jde o hráčovu skupinu.
func (world *World) CHAR_AddActEffect(src, owner *Char, id int) bool {
	effectInfo := world.Res.Game.T("EFFECTINFO")
	if id < 0 || id >= effectInfo.Count || src == nil || owner == nil {
		return false
	}
	if effectInfo.U8(id, 2)&4 != 0 && !world.CHAR_IsActivePlayerGroup(src) {
		return false
	}
	switch effectInfo.S8(id, 3) {
	case EffectListTop, EffectListGround:
		return world.EFFECTSYSTEM_AddEffectWithGroup(effectInfo.S8(id, 4), effectInfo.S16(id, 0), owner.X, owner.Y, effectInfo.S8(id, 3), false)
	}
	return world.charEffect(owner, id)
}

// CHAR_RemoveEffect – odebere efekt EFFECTINFO[id] ze seznamu postavy.
func (world *World) CHAR_RemoveEffect(id int, owner *Char) {
	if owner == nil {
		return
	}
	keep := owner.effects[:0]
	for _, effect := range owner.effects {
		if effect.ID != id {
			keep = append(keep, effect)
		}
	}
	owner.effects = keep
}

// CHAR_ProcessEffect – posune snímky efektů postavy.
func (character *Char) CHAR_ProcessEffect() {
	keep := character.effects[:0]
	for _, effect := range character.effects {
		effect.Frame++
		if effect.Frame < effect.Len {
			keep = append(keep, effect)
		}
	}
	character.effects = keep
}

// CHAR_IsActivePlayerGroup – postava je hráč, člen jeho družiny nebo jejich vyvolaná postava.
func (world *World) CHAR_IsActivePlayerGroup(character *Char) bool {
	if character == nil {
		return false
	}
	if character == world.PLAYER_pActivePlayer || world.inParty(character) {
		return true
	}
	return character.summoner != nil && (character.summoner == world.PLAYER_pActivePlayer || world.inParty(character.summoner))
}

// HasEffect – postava má právě efekt EFFECTINFO[id] (autoshot).
func (character *Char) HasEffect(id int) bool {
	for _, effect := range character.effects {
		if effect.ID == id {
			return true
		}
	}
	return false
}

// EveryChar – postavy mapy a družiny (autoshot).
func (world *World) EveryChar() []*Char {
	chars := append([]*Char{}, world.CHARSYSTEM_pPool...)
	for _, member := range world.PARTY_pChar {
		if member != nil {
			chars = append(chars, member)
		}
	}
	return chars
}

// ---------- Awakening Emblem (SKILLSEAL) ----------

// IsSkillSeal – ITEMDATA+6 bit3 (Awakening Emblem 665/666/719).
func (world *World) IsSkillSeal(id int) bool {
	return world.validItem(id) && world.itemT().U8(id, 6)&8 != 0
}

// SKILLSEAL_IsFixed – znak s vlastností 29 otevírá určenou dovednost, bez ní náhodnou.
func (item *Item) SKILLSEAL_IsFixed() bool { return len(item.Opts) > 0 }

// SKILLSEAL_Enter – text potvrzení (TEXTDATA 43 „… on %s?“, u určeného znaku 44 „(%s) on %s?“).
func (world *World) SKILLSEAL_Enter(character *Char, item *Item) string {
	if character == nil || item == nil || !world.IsSkillSeal(item.ID) {
		return ""
	}
	if item.SKILLSEAL_IsFixed() {
		tr := item.ITEM_GetSkillSealID()
		skillTrain := world.Res.Game.T("SKILLTRAIN")
		if tr < 0 || tr >= skillTrain.Count {
			return ""
		}
		return fmt.Sprintf(world.textData(44), world.ActName(skillTrain.U8(tr, 1)), world.CHAR_GetName(character))
	}
	return fmt.Sprintf(world.textData(43), world.CHAR_GetName(character))
}

// SKILLSEAL_Use + SKILLSEAL_PressOK – otevře dovednost (CHAR_SetSkillOpenOn) a znak spotřebuje.
// Chyby podle tabulky originálu: vše otevřeno → 48, dovednost už otevřená → 47, jiná třída → 49,
// jiná chyba → 8 (znak zůstane); náhodný znak trefil otevřenou dovednost → 46 a znak se spotřebuje.
// Hrdina a postavy z příběhu mají otevřené všechno (SkillOpenAll) – znak je pro najaté žoldnéře.
func (world *World) SKILLSEAL_Use(character *Char, b, s int) string {
	item := world.Inventory.Slots[b][s]
	if character == nil || item == nil || !world.IsSkillSeal(item.ID) {
		return world.textData(8)
	}
	if character.SkillOpen == SkillOpenAll {
		return world.textData(48)
	}
	skillTrain := world.Res.Game.T("SKILLTRAIN")
	var slot, tr int
	if item.SKILLSEAL_IsFixed() {
		if tr = item.ITEM_GetSkillSealID(); tr < 0 || tr >= skillTrain.Count {
			return world.textData(8)
		}
		if skillTrain.U8(tr, 0) != character.Class {
			return world.textData(49)
		}
		slot = skillTrain.U8(tr, 8)
		if character.SkillOpen>>slot&1 != 0 {
			return world.textData(47)
		}
	} else {
		slot = MATH_GetRandom(0, 15)
		if character.SkillOpen>>slot&1 != 0 {
			world.INVEN_RemoveItem(b, s, 1)
			return world.textData(46)
		}
		if tr = world.ACTSYSTEM_FindTrainID(character.Class, slot); tr < 0 {
			return world.textData(8)
		}
	}
	character.SkillOpen |= 1 << slot
	world.INVEN_RemoveItem(b, s, 1)
	world.playSE("UI_Skill")
	return fmt.Sprintf(world.textData(45), world.ActName(skillTrain.U8(tr, 1)))
}

// CanLearn – lze zvýšit úroveň dovednosti? (SKILLMENU_LearnSkill)
func (character *Char) CanLearn(skill SkillInfo) (bool, string) {
	l := character.Skills[skill.Act]
	switch {
	case !character.CHAR_IsSkillOpen(skill.Train):
		return false, "Locked – use an Awakening Emblem"
	case l >= skill.MaxLevel:
		return false, "Maximum level"
	case character.SkillPoints <= 0:
		return false, "No skill points"
	case character.Level < character.world.CHAR_GetNeededLevelForSkill(skill.Act, l+1):
		return false, fmt.Sprintf("Requires level %d", character.world.CHAR_GetNeededLevelForSkill(skill.Act, l+1))
	}
	return true, ""
}

// LearnSkill zvýší úroveň dovednosti o 1.
func (character *Char) SKILLMENU_LearnSkill(skill SkillInfo) bool {
	if ok, _ := character.CanLearn(skill); !ok {
		return false
	}
	if character.Skills == nil {
		character.Skills = map[int]int{}
	}
	character.Skills[skill.Act]++
	character.SkillPoints--
	character.CHAR_ResetAttrUpdatedAll()
	if !skill.Passive && character.Skills[skill.Act] == 1 {
		for i := range character.Shortcuts {
			if character.Shortcuts[i] < 0 {
				character.Shortcuts[i] = skill.Act
				break
			}
		}
	}
	return true
}
