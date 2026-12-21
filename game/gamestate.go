package game

// GAMESTATE_PressKeyChoice – potvrzení volby spustí událost s podmínkou typu 8.
func (world *World) GAMESTATE_PressKeyChoice(i int) {
	choice := world.Events.Choice
	if choice == nil {
		return
	}
	if i >= 0 && i < len(choice.Options) {
		choice.Focus = i
	}
	e := world.EVTSYSTEM_CheckAllEvent(TrigChoice)
	world.Events.Choice = nil
	if e >= 0 {
		world.EVTSYSTEM_SetReady(e)
	}
}

// GAMESTATE_HandleEventAfterAnimation – zvolená obtížnost 0–2, pak přechod.
func (world *World) GAMESTATE_HandleEventAfterAnimation(grade int) {
	world.MINELEVEL_nGrade = min(max(grade, 0), 2)
	if link := world.pendingLink; link != nil {
		world.pendingLink = nil
		world.GAMEPLAY_GoMapLink(link)
	}
}

// QuestDialog – rozhovor o úkolu (GAMESTATE_EnterNPCQuest).
type QuestDialog struct {
	Quest int
	NPC   *Char
	Text  string
	State int
}

// OpenQuest – otevře rozhovor o úkolu u NPC (stav 0/1: text zadání, stav 2: text odevzdání).
func (world *World) OpenQuest(npc *Char, q int) {
	st := world.QUESTSYSTEM_GetState(q)
	txt := world.QuestText(q, 1)
	if st == QuestReady {
		txt = world.QuestText(q, 2)
	}
	world.Events.QuestDlg = &QuestDialog{Quest: q, NPC: npc, Text: txt, State: st}
}

// QuestBagFullMsg – zpráva při pokusu vzít úkol s plným úkolovým batohem.
const QuestBagFullMsg = "Your quest bag is full. Make room before taking a new quest."

// GAMESTATE_PressKeyNPCQuest – ok = přijmout/odevzdat, jinak zavřít.
func (world *World) GAMESTATE_PressKeyNPCQuest(ok bool) {
	dialog := world.Events.QuestDlg
	world.Events.QuestDlg = nil
	if dialog == nil || !ok {
		return
	}
	q := dialog.Quest
	switch world.QUESTSYSTEM_GetState(q) {
	case QuestNone:
		if world.QuestBagFull() { // plný úkolový batoh: další úkoly nejdou vzít (úkoly z příběhu běží dál)
			world.questMsg(QuestBagFullMsg)
			return
		}
		world.QUESTSYSTEM_ChangeQuestState(q, QuestActive)
		world.EVTSYSTEM_DoCheckAllEvent(TrigCheck)
	case QuestReady:
		world.QUESTSYSTEM_ChangeQuestState(q, QuestDone)
		if world.EVTSYSTEM_DoCheckAllEvent(TrigCheck) >= 0 {
			return
		}
		// navazující úkol u stejného NPC
		if world.qinfo().U8(q, 13)&2 != 0 {
			if next := world.QUESTSYSTEM_GetNextQuest(q, 2, world.qinfo().S16(q, 6)); next >= 0 {
				world.OpenQuest(dialog.NPC, next)
			}
		}
	}
}

// GAMESTATE_EnterNPC – úkol, nabídka funkcí, nebo jen rozhovor (NPCDESC).
func (world *World) GAMESTATE_EnterNPC(npc *Char) {
	switch npc.Data {
	case 160: // truhla
		world.CHAR_OpenTreasureBox(npc)
		return
	case 74, 163, 164, 165, 166: // prameny (Pure, Cool, Mysterious, Demonic, Chaos)
		world.CHAR_DrinkSpring(npc)
		return
	}
	world.gPortalType = PortalNone // GAMESTATE_EnterNPC
	desc, tasks, direct := world.NPCSYSTEM_MakeFunctionList(npc)
	if direct && len(tasks) == 1 {
		world.OpenQuest(npc, tasks[0].ID)
		return
	}
	if len(tasks) == 0 {
		texts := world.NPCDesc(npc.Data)
		if len(texts) == 0 {
			world.Say(world.CHAR_GetName(npc))
			return
		}
		if world.talkIdx == nil {
			world.talkIdx = map[int]int{}
		}
		i := world.talkIdx[npc.Data] % len(texts)
		world.talkIdx[npc.Data]++
		world.Talk(npc, texts[i])
		return
	}
	world.Events.NPCBox = &NPCBox{NPC: npc, Desc: desc, Tasks: tasks}
}

// NPCBox – nabídka NPC (NPCBOX).
type NPCBox struct {
	NPC   *Char
	Desc  string
	Tasks []NPCTask
	Focus int
}

// GAMESTATE_PressKeyNPC – výběr položky nabídky NPC (−1 = zavřít).
func (world *World) GAMESTATE_PressKeyNPC(i int) {
	box := world.Events.NPCBox
	if box == nil {
		return
	}
	world.Events.NPCBox = nil
	if i < 0 || i >= len(box.Tasks) {
		return
	}
	task := box.Tasks[i]
	switch task.Kind {
	case 0:
		world.OpenQuest(box.NPC, task.ID)
	case 1:
		if world.GAMESTATE_PressKeyNPCPortal(box.NPC, task.ID) {
			return
		}
		world.Events.NPCFunc = &NPCFuncReq{NPC: box.NPC, Func: task.ID}
	case 3: // úkol u NPC bez QUESTOBJECTCHANGE: událost se spouštěčem 5
		world.EVTSYSTEM_DoCheckAllEvent(5)
	case 4: // QUESTOBJECTCHANGE: QUESTSYSTEM_OnEvent(2, úkol, NPC), hláška +9, při +6 bit0 NPC zmizí
		questObjectChange := world.Res.Game.T("QUESTOBJECTCHANGE")
		row := task.ID
		q, npc := questObjectChange.U16(row, 0), questObjectChange.U16(row, 4)
		if s := world.Res.Text.Get(questObjectChange.U16(row, 9)); s != "" {
			world.questMsg(s)
		}
		world.QUESTSYSTEM_OnEventQuest(q, npc)
		if questObjectChange.U8(row, 6)&1 != 0 {
			box.NPC.situation, box.NPC.sitTicks = sitVanish, 0 // CHAR_SetSituation(5)
		}
	}
}

// PARTY_GetRestCost – cena odpočinku: součet úrovní živých členů družiny.
func (world *World) PARTY_GetRestCost() int {
	cost := 0
	for _, member := range world.PartyMembers() {
		if member.Alive() {
			cost += member.Level
		}
	}
	return cost
}

// RESTSTATE_Confirm – dotaz na odpočinek s cenou (TEXTDATA 20, částka pod textem); bez peněz TEXTDATA 6.
// done se zavolá po zaplacení a odpočinku.
func (world *World) RESTSTATE_Confirm(done func()) {
	cost := world.PARTY_GetRestCost()
	world.PopupMsg = &POPUPMSG{Text: world.TextData(20), YesNo: true, Quest: -1, Money: cost, OnOK: func() {
		if world.Inventory.Money < cost {
			world.POPUPMSG_CreateOKFromTextData(6, nil)
			return
		}
		world.Inventory.Money -= cost
		world.GAMESTATE_ProcessRest()
		if done != nil {
			done()
		}
	}}
}

// GAMESTATE_ProcessRest – odpočinek (Break Time): živým členům buff 33 (na 10 min +5 % max. HP a MP),
// plné HP/MP, efekt 43. Mrtví nedostanou nic.
func (world *World) GAMESTATE_ProcessRest() {
	for _, member := range world.PartyMembers() {
		if !member.Alive() {
			continue
		}
		world.CHAR_CreateBuff(member, member, 33, 1)
		member.HP, member.MP = member.CHAR_GetAttr(AttrMaxHP), member.CHAR_GetAttr(AttrMaxMP)
		world.CHAR_AddActEffect(member, member, 43)
	}
}

// Input – stav ovládání pro jeden tick.
type Input struct {
	Dir    int  // -1 = žádný směr
	Action bool // mluvit / útočit (Mezerník)
	Attack bool // útok na nejbližšího nepřítele
	Skill  int  // zkratka dovednosti 0–5, -1 = žádná
	Potion int  // rychlý lektvar 1–2 (R, T), 0 = žádný
}

// GAMESTATE_ProcessPlay – jeden herní tick (66 ms): vstup hráče a pohyb světa.
func (world *World) GAMESTATE_ProcessPlay(in Input) {
	world.Tick++
	if hero := world.PLAYER_pMainPlayer; hero != nil && !world.InSolo() { // ušlá vzdálenost (statistiky)
		map0, x0, y0 := world.MAP_nID, hero.X, hero.Y
		defer func() {
			if d := MATH_Abs(hero.X-x0) + MATH_Abs(hero.Y-y0); world.MAP_nID == map0 && d <= 8 { // bez teleportů a přechodů
				world.Stats.Walked += d
			}
		}()
	}
	defer world.updateDrawPos()
	world.WEATHERSYSTEM_Process()
	world.SIMPLENOTIFIER_Process()
	world.processBossEffects()
	for _, character := range world.CHARSYSTEM_pPool {
		// nová postava nebo přesun bez dokreslení (kód nastavil PX, PY = X, Y): bez dohánění
		if !character.drawOK || character.PX == character.X && character.PY == character.Y {
			character.drawX, character.drawY, character.drawOK = character.X, character.Y, true
		}
		character.PX, character.PY = character.drawX, character.drawY
		character.hitFlash = false
		character.CHAR_ProcessEffect()
	}
	if world.msgTime > 0 {
		world.msgTime--
		if world.msgTime == 0 {
			world.Message = ""
		}
	}
	ef := world.Effects[:0]
	for _, effect := range world.Effects {
		effect.Age++
		if effect.Age < effect.TTL {
			ef = append(ef, effect)
		}
	}
	world.Effects = ef
	bb := world.Bubbles[:0]
	for _, bubble := range world.Bubbles {
		if bubble.TTL--; bubble.TTL > 0 {
			bb = append(bb, bubble)
		}
	}
	world.Bubbles = bb
	world.EFFECTSYSTEM_Process()
	world.ACTTRANSSYSTEM_Process()
	world.MAP_ProcessShake()
	if world.EVTSYSTEM_IsActive() {
		// GAMESTATE 13: běží událost, hráč ani AI nejednají
		world.EVTSYSTEM_Process()
		for _, character := range world.CHARSYSTEM_pPool {
			world.processScripted(character)
			if character.Action == ActWalk && len(character.path) == 0 && !character.oneShot {
				character.Action, character.Frame = ActStand, 0 // kdo nejde po cestě události, stojí (ne chůze na místě)
			}
			if !character.oneShot && character.Action != ActStand && character.Action != ActWalk && character.Action != ActDead && !character.combat.dead {
				character.Action, character.Frame = ActStand, 0 // rozhovor: nikdo nemáchá zbraní (útok z boje se nedokončuje)
			}
			if character.combat.dead {
				character.combat.deadTicks++ // příšera zabitá těsně před rozhovorem zmizí hned, ne až po něm
			}
			world.CHAR_UpdateWater(character)
			character.Frame++
		}
		world.GENSYSTEM_Process(false)
		world.GOBJSYSTEM_Process()
		world.CHARSYSTEM_Process()
		return
	}
	player := world.PLAYER_pActivePlayer
	if player == nil {
		return
	}
	if player.Alive() && !player.Stunned() && !player.HasState(StateFear) && !player.HasState(StateConfusion) && !player.CHAR_IsInStateGroup(StateGroupSwapPlayer) {
		world.GAMESTATE_PressKeyPlay(player, in)
	}
	// CHAR_ProcessShortcut: ve špatném stavu (omráčení, spánek, strach …) jde z rychlého místa použít jen
	// Restoration Potion (878), která stavy zruší
	if in.Potion > 0 && player.Alive() && player.CHAR_IsInStateGroup(StateGroupNoSkill) && world.PotionSlots[in.Potion-1] == ItemRestoration {
		if msg := world.UsePotionSlot(in.Potion - 1); msg != "" {
			world.Say(msg)
		}
	}
	if world.NPCName.Text != "" {
		world.NPCName.Age++
	}
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == KindNPC {
			world.CHAR_CheckActivePlayerNear(character)
		}
		if !world.processScripted(character) {
			world.CHAR_Process(character)
		}
		world.CHAR_UpdateWater(character)
		character.Frame++
	}
	world.GOBJSYSTEM_Process()
	world.CHARSYSTEM_Process()
	world.GENSYSTEM_Process(true)
	world.PARTY_CheckActivePlayer()
	player = world.PLAYER_pActivePlayer
	if player.Alive() {
		world.CHAR_PickItemAll(player)
	}
	// CHAR_Move → EVTSYSTEM_DoCheckAllEvent(2): události při změně dlaždice
	if t := [3]int{world.MAP_nID, player.X >> 4, player.Y >> 4}; t != world.lastTile && player.Alive() {
		world.lastTile = t
		world.EVTSYSTEM_DoCheckAllEvent(TrigCheck)
	}
}

// processScripted – chůze po cestě z události, jednorázové akce, objevování a mizení.
// Vrací true, pokud postavu řídí událost (AI se nezpracuje).
func (world *World) processScripted(character *Char) bool {
	if character.situation == sitAppear || character.situation == sitVanish {
		character.sitTicks++
		if character.situation == sitAppear && character.sitTicks >= 8 {
			character.situation = 0
		}
		if character.situation == sitVanish && character.sitTicks >= 8 {
			character.removed = true
		}
	}
	if character.oneShot {
		if character.Frame+1 >= max(character.CHAR_GetAnimationFrame(character.Action), 1) {
			character.oneShot = false
			character.Action, character.Frame = ActStand, 0
		}
		return true
	}
	if len(character.path) > 0 {
		world.followPath(character)
		return true
	}
	return world.EVTSYSTEM_IsActive()
}

func (world *World) GAMESTATE_PressKeyPlay(player *Char, in Input) {
	combat := &player.combat
	if in.Skill >= 0 && in.Skill < NumShortcuts && player.CHAR_IsInStateGroup(StateGroupNoSkill) {
		in.Skill = -1 // GAMESTATE_PressKeyPlay: ve stavu (spánek, omráčení, strach …) nelze sesílat
	}
	if in.Potion > 0 && !player.CHAR_IsInStateGroup(StateGroupNoSkill) { // ve stavech jen Restoration Potion (níže)
		if msg := world.UsePotionSlot(in.Potion - 1); msg != "" {
			world.Say(msg)
		}
	}
	if in.Skill >= 0 && in.Skill < NumShortcuts {
		if act := player.Shortcuts[in.Skill]; act >= ShortcutItem {
			if msg := world.CHAR_ProcessShortcut(act - ShortcutItem); msg != "" {
				world.Say(msg)
			}
		} else if act >= 0 {
			switch world.CHAR_StartActionID(player, act) {
			case CastNoMana:
				world.Say("Not enough MP.")
			case CastCooldown:
				world.Say("Skill is not ready yet.")
			case CastNoTarget:
				world.Say("No target.")
			}
		}
	}
	if in.Action && world.PLAYER_DoCheckNearNPC() != nil { // PLAYER_pNearNPC má přednost před útokem
		if world.Tick >= world.talkBlockTick {
			world.talk()
		}
	} else if in.Action && world.CHAR_PickItemNear(player, 28) { // sebrat předmět nebo tělo poblíž
	} else if in.Attack || in.Action {
		if target := world.nearestEnemy(player, 6); target != nil && (in.Attack || MATH_Abs(target.X-player.X) <= 3*tile && MATH_Abs(target.Y-player.Y) <= 3*tile) {
			combat.target = target
		} else if in.Action {
			world.talk()
		}
	}
	if combat.attacking {
		return
	}
	if in.Dir >= 0 && player.CHAR_IsNoMove() {
		player.Dir = in.Dir
		in.Dir = -1
	}
	if in.Dir >= 0 {
		combat.target = nil
		combat.pendingSkill = -1
		if player.Action != ActWalk {
			player.Action, player.Frame = ActWalk, 0
		}
		player.Dir = in.Dir
		if link := world.GAMEPLAY_CheckMapLink(player); link != nil {
			// GAMEPLAY_GoMapLink: na mapu, kde se neukládá (MAPINFO+2 bit0), poprvé jen upozornění (TEXTDATA 31),
			// vstoupí se až dalším krokem – jako u Portal Mastera (z Mercenary Lobby zpět bez upozornění)
			if world.MAP_nID != MercLobby && !world.mapSaveNoticeOK(link.Target&0x3ff) {
				return
			}
			if world.linkLocked(link.Target & 0x3ff) {
				return
			}
			if world.MAP_nID == 212 && link.Target&0x3ff == 211 { // GAMEPLAY_GoMapLink: 212 → 211 nejdřív obtížnost
				if world.pendingLink == nil {
					world.pendingLink = link
					if world.OnMineLevel != nil {
						world.OnMineLevel()
					} else {
						world.GAMESTATE_HandleEventAfterAnimation(0)
					}
				}
				return
			}
			world.GAMEPLAY_GoMapLink(link)
			return
		}
		if !player.stepReady() { // pomalejší postava (voda, míření) jde krok jen v některých ticích
			return
		}
		r := world.CHAR_Move(player, player.Dir, moveSpeed, false)
		if r == 2 {
			// náraz do příšery = útok
			nx, ny := player.X, player.Y
			switch player.Dir {
			case DirDown:
				ny += moveSpeed
			case DirLeft:
				nx -= moveSpeed
			case DirUp:
				ny -= moveSpeed
			case DirRight:
				nx += moveSpeed
			}
			if other := world.CHARSYSTEM_GetCharacterBlock(player, nx, ny); other != nil && player.CHAR_IsHostile(other) && other.Alive() {
				combat.target = other
			}
		} else if r != 0 && player.X&7 == 0 && player.Y&7 == 0 && r != 3 {
			world.CHAR_MoveAsBlock(player)
		}
		return
	}
	if target := combat.target; target != nil {
		if combat.pendingSkill >= 0 && target.Alive() && world.inSkillRange(player, target, combat.pendingSkill) {
			world.CHAR_BeginAction(player, target, combat.pendingSkill)
			return
		}
		if !target.Alive() {
			combat.target = nil
			combat.pendingSkill = -1
		} else if player.inRange(target) && combat.pendingSkill < 0 {
			if combat.cooldown == 0 {
				world.CHAR_StartAction(player, target)
			} else {
				player.CHAR_SetDirectionTo(target)
				if player.Action != ActStand {
					player.Action, player.Frame = ActStand, 0
				}
			}
			return
		} else {
			if player.Action != ActWalk {
				player.Action, player.Frame = ActWalk, 0
			}
			if player.stepReady() && !world.CHAR_MoveToTarget(player, target.X, target.Y, moveSpeed) {
				combat.target = nil
			}
			return
		}
	}
	if player.Action != ActStand {
		player.Action, player.Frame = ActStand, 0
	}
}

// talk – GAMESTATE_PressKeyPlay: rozhovor s NPC spustí událost, nabídku NPC nebo jeho popis (NPCDESC).
func (world *World) talk() {
	player := world.PLAYER_pActivePlayer
	npc := world.NearNPC()
	if npc == nil {
		return
	}
	world.Events.nearNPC = npc
	e := world.EVTSYSTEM_CheckAllEvent(TrigTalk)
	player.Dir = CHAR_GetDirectionForCharacter(player, npc)
	if player.Action != ActStand {
		player.Action, player.Frame = ActStand, 0
	}
	if e >= 0 {
		world.EVTSYSTEM_SetReady(e)
		return
	}
	world.GAMESTATE_EnterNPC(npc)
}

// GAMESTATE_ProcessDialog – rozhovor s NPC mimo událost (Talk, nabídka NPC, úkol): svět ani animace
// neběží, jen psací stroj textu a spuštění události, která na rozhovor čeká.
func (world *World) GAMESTATE_ProcessDialog() {
	for _, character := range world.CHARSYSTEM_pPool {
		character.PX, character.PY = character.X, character.Y // bez dokreslování pohybu (jinak se obraz třese)
		if character.Action == ActWalk {
			character.Action, character.Frame = ActStand, 0
		}
	}
	world.EVTSYSTEM_Process()
}

// updateDrawPos – konec ticku: vykreslená pozice dožene skutečnou rychlostí postavy (atribut 37), nejvýš
// o 8 px pozadu; skok dál než 32 px (teleport, přechod mapy) se nepřehrává.
func (world *World) updateDrawPos() {
	for _, character := range world.CHARSYSTEM_pPool {
		dx, dy := character.X-character.drawX, character.Y-character.drawY
		if !character.drawOK || MATH_Abs(dx) > 32 || MATH_Abs(dy) > 32 {
			character.drawX, character.drawY, character.drawOK = character.X, character.Y, true
			continue
		}
		speed := max(character.CHAR_GetAttr(AttrMoveSpeed), 2)
		step := func(d int) int {
			s := min(max(speed, MATH_Abs(d)-8), MATH_Abs(d))
			if d < 0 {
				return -s
			}
			return s
		}
		character.drawX += step(dx)
		character.drawY += step(dy)
	}
}

// DrawPos – vykreslená pozice postavy na konci ticku (bubliny, popisky).
func (character *Char) DrawPos() (int, int) {
	if !character.drawOK || character.PX == character.X && character.PY == character.Y {
		return character.X, character.Y
	}
	return character.drawX, character.drawY
}

// ---------- portálové dungeony Portal Mastera (funkce NPC 49–57) ----------
//
// Portal Master (NPC 516–521) ve městech otevře portál vedle sebe: 49 Hunting Grounds (NPC 522),
// 50 Boss Portal (523), 51 Treasure Portal (524). Vstup (52–54): Hunting Grounds (mapa 214) jsou
// zdarma, Boss/Treasure portál (mapy 215–220 podle města) chce lístek. V dungeonu nahradí příšery
// z mapy podle města, odkud hráč přišel (MAP_LoadLayer). Odchod (55–57) vrátí na uložené místo.

// Druhy portálu (gPortalType).
const (
	PortalNone     = 0
	PortalHunting  = 100
	PortalBoss     = 101
	PortalTreasure = 102
)

// GAMESTATE_PressKeyNPCPortal – část GAMESTATE_PressKeyNPC pro funkce 49–57. Vrací false u jiné funkce.
func (world *World) GAMESTATE_PressKeyNPCPortal(npc *Char, f int) bool {
	switch f {
	case 43: // Summon Boss (krystaly 858–860)
		world.MONSYSTEM_SummonBoss(858)
	case 44:
		world.MONSYSTEM_SummonBoss(859)
	case 45:
		world.MONSYSTEM_SummonBoss(860)
	case 49, 50, 51:
		world.POPUPMSG_CreateOKFromTextData(237+f-49, func() { world.GAMESTATE_EnterPortalAlaramNPC(npc, f) })
	case 52:
		if !world.mapSaveNoticeOK(214) {
			return true
		}
		world.gPortalType = PortalHunting // před MAPCHANGE: MAP_LoadLayer podle něj nahradí příšery
		world.MAPCHANGE_Set(214, 10, 36, 0)
	case 53, 54:
		info := world.GAMESTATE_CheckBossInfoNpc
		typ, text := PortalBoss, 101
		if f == 54 {
			info, typ, text = world.GAMESTATE_CheckTreasureInfoNpc, PortalTreasure, 102
		}
		m, item := info(false), info(true)
		if world.INVEN_GetItemCount(item) <= 0 {
			portal := 523 + f - 53
			world.POPUPMSG_CreateOKFromTextData(world.GAMESTATE_GetEnterPotalTextIDNpc(text), func() { world.GAMESTATE_DeletePortalNPC(portal) })
			return true
		}
		if !world.mapSaveNoticeOK(m) {
			return true
		}
		world.INVEN_RemoveItemData(item, 1)
		world.gPortalType = typ // před MAPCHANGE: MAP_LoadLayer podle něj nahradí příšery
		world.MAPCHANGE_Set(m, 0, 0, 0)
	case 55:
		if world.GAMESTATE_CheckHaveTicketQuestNpc() >= 0 {
			world.POPUPMSG_CreateYesNOFromTextData(234, world.GAMESTATE_ExitDungeonNPC)
			return true
		}
		world.MAPCHANGE_Set(world.gPortalPrevMapID, world.gPrevDungeonMapX, world.gPrevDungeonMapY, 1)
		world.gPortalType = PortalNone
	case 56, 57:
		world.POPUPMSG_CreateYesNOFromTextData(235, world.GAMESTATE_EscapeAlaramPortalNPC)
	default:
		return false
	}
	return true
}

// mapSaveNoticeOK – mapa, na které se nedá ukládat (MAPINFO+2 bit0): poprvé jen upozornění
// (TEXTDATA 31, GAMEPLAY_AlaramSaveNotice), vstoupit jde až příště.
func (world *World) mapSaveNoticeOK(m int) bool {
	if world.Res.Game.T("MAPINFO").U8(m, 2)&1 == 0 || world.MAPSYSTEM_IsSaveNotice(m) {
		return true
	}
	world.POPUPMSG_CreateOKFromTextData(31, func() { world.MAPSYSTEM_SetSaveNoticeOn(m) })
	return false
}

// linkLocked – port (přání hráče): Juanův úkryt a vězení ve West Crene (mapy 71, 72) jsou zamčené, dokud
// do nich družinu nezavede příběh (událost 193, zajetí); originál je pustí dovnitř hned. Hráč dostane bublinu.
func (world *World) linkLocked(m int) bool {
	if world.MAP_nID != 39 || (m != 71 && m != 72) || world.EVTSYSTEM_GetEventState(193) {
		return false
	}
	player := world.PLAYER_pActivePlayer
	for _, bubble := range world.Bubbles {
		if bubble.C == player {
			return true
		}
	}
	world.Bubbles = append(world.Bubbles, &Bubble{C: player, Text: "The door is locked.", TTL: 24})
	return true
}

// MAPSYSTEM_IsSaveNotice – hráč už byl upozorněn, že se na mapě neukládá (MAPINFO+2 bit6 = vždy).
func (world *World) MAPSYSTEM_IsSaveNotice(m int) bool {
	mapInfo := world.Res.Game.T("MAPINFO")
	if m < 0 || m >= mapInfo.Count {
		return false
	}
	return mapInfo.U8(m, 2)&64 != 0 || world.MAPSYSTEM_pSaveNotice[m]
}

// MAPSYSTEM_SetSaveNoticeOn – zapamatuje upozornění.
func (world *World) MAPSYSTEM_SetSaveNoticeOn(m int) {
	if world.MAPSYSTEM_pSaveNotice == nil {
		world.MAPSYSTEM_pSaveNotice = map[int]bool{}
	}
	world.MAPSYSTEM_pSaveNotice[m] = true
}

// GAMESTATE_EnterPortalAlaramNPC – po potvrzení: odstraní staré portály 522–524 a postaví nový
// tři dlaždice vpravo dolů od Portal Mastera; zapamatuje místo návratu.
func (world *World) GAMESTATE_EnterPortalAlaramNPC(master *Char, f int) {
	for id := 522; id < 525; id++ {
		world.GAMESTATE_DeletePortalNPC(id)
	}
	id := 522
	switch f {
	case 50:
		id = 523
	case 51:
		id = 524
	}
	tx, ty := master.X>>4, master.Y>>4
	npc := world.NewNPC(id)
	npc.X, npc.Y = (tx+3)*16, (ty+3)*16
	npc.PX, npc.PY = npc.X, npc.Y
	world.CHARSYSTEM_Add(npc)
	world.gPrevDungeonMapX, world.gPrevDungeonMapY = tx+2, ty+3
	world.gPortalPrevMapID = world.MAP_nID
}

// GAMESTATE_DeletePortalNPC – odstraní NPC portálu z mapy.
func (world *World) GAMESTATE_DeletePortalNPC(id int) {
	if character := world.CHARSYSTEM_Find(KindNPC, id); character != nil {
		world.CHARSYSTEM_Remove(character)
	}
}

// GAMESTATE_EscapeAlaramPortalNPC – útěk z Boss/Treasure portálu zpět k Portal Masterovi.
func (world *World) GAMESTATE_EscapeAlaramPortalNPC() {
	world.MAPCHANGE_Set(world.gPortalPrevMapID, world.gPrevDungeonMapX, world.gPrevDungeonMapY, 1)
	world.gPortalType = PortalNone
}

// GAMESTATE_CheckHaveTicketQuestNpc – rozběhnutý úkol na lístek (304–311), jinak -1.
func (world *World) GAMESTATE_CheckHaveTicketQuestNpc() int {
	for q := 304; q < 312; q++ {
		if world.QUESTSYSTEM_Find(q) != nil {
			return q
		}
	}
	return -1
}

// GAMESTATE_ExitDungeonNPC – odchod z Hunting Grounds: zahodí krystaly (1064) a úkol na lístek.
func (world *World) GAMESTATE_ExitDungeonNPC() {
	if n := world.INVEN_GetItemCount(1064); n > 0 {
		world.INVEN_RemoveItemData(1064, n)
	}
	if q := world.GAMESTATE_CheckHaveTicketQuestNpc(); q >= 0 {
		world.QUESTSYSTEM_ChangeQuestState(q, QuestNone)
	}
	world.MAPCHANGE_Set(world.gPortalPrevMapID, world.gPrevDungeonMapX, world.gPrevDungeonMapY, 0)
	world.gPortalType = PortalNone
}

// portalTown – pořadí měst s Portal Masterem: Carnia 7, Frost Wind 13, Crene 35, Dione 53,
// Derelict Land 94, Land of Twilight 80.
var portalTown = [6]int{7, 13, 35, 53, 94, 80}

func portalTownIndex(m int) int {
	for i, t := range portalTown {
		if t == m {
			return i
		}
	}
	return -1
}

// GAMESTATE_CheckBossInfoNpc – mapa Boss portálu (215–220), nebo lístek (986–991).
func (world *World) GAMESTATE_CheckBossInfoNpc(item bool) int {
	i := max(portalTownIndex(world.MAP_nID), 0)
	if item {
		return 986 + i
	}
	return 215 + i
}

// GAMESTATE_CheckTreasureInfoNpc – mapa Treasure portálu (215–220), nebo lístek (992–997).
func (world *World) GAMESTATE_CheckTreasureInfoNpc(item bool) int {
	i := max(portalTownIndex(world.MAP_nID), 0)
	if item {
		return 992 + i
	}
	return 215 + i
}

// GAMESTATE_GetEnterPotalTextIDNpc – „Potřebuješ lístek …“: 101 boss (222–227), 102 poklad (228–233).
func (world *World) GAMESTATE_GetEnterPotalTextIDNpc(kind int) int {
	var t int
	switch world.MAP_nID {
	case 7:
		t = 228
	case 13:
		t = 229
	case 35:
		t = 230
	case 53:
		t = 231
	case 80:
		t = 232
	case 94:
		t = 233
	default:
		return -2
	}
	if kind == PortalBoss {
		t -= 6
	}
	return t
}

// MAP_GetDungeonPortalInfo – Hunting Grounds podle města: příšery (npc=false) nebo NPC Follower.
func MAP_GetDungeonPortalInfo(town int, npc bool) int {
	mon := map[int][2]int{7: {467, 528}, 13: {468, 529}, 35: {469, 530}, 53: {471, 532}, 94: {472, 533}, 80: {473, 534}}
	v, ok := mon[town]
	if !ok {
		return -2
	}
	if npc {
		return v[1]
	}
	return v[0]
}

// MAP_GetTreasurePortalInfo – Treasure portál: truhly (guard=false, 481–486) nebo strážci (487–492).
func MAP_GetTreasurePortalInfo(town int, guard bool) int {
	t := map[int][2]int{7: {481, 487}, 13: {482, 488}, 35: {483, 489}, 53: {484, 490}, 94: {485, 491}, 80: {486, 492}}
	v, ok := t[town]
	if !ok {
		return -2
	}
	if guard {
		return v[1]
	}
	return v[0]
}

// MAP_GetBossMonsterInfo – boss portálu (475–480), nebo index startovní pozice (pos=true).
func MAP_GetBossMonsterInfo(town int, pos bool) int {
	i := portalTownIndex(town)
	if i < 0 {
		return -2
	}
	if pos {
		return i
	}
	return [6]int{475, 476, 477, 478, 479, 480}[i]
}

// bossMonsterPlayerPos – startovní dlaždice v Boss/Treasure portálu podle města.
var bossMonsterPlayerPos = [6][2]int{{8, 20}, {10, 22}, {9, 17}, {7, 19}, {11, 22}, {9, 18}}

// treasureMonsterPos – osm míst s truhlami na mapách 215–220.
var treasureMonsterPos = [6][8][2]int{
	{{8, 17}, {14, 18}, {18, 20}, {17, 16}, {21, 15}, {10, 11}, {15, 12}, {11, 5}},
	{{8, 17}, {14, 18}, {18, 20}, {17, 16}, {10, 11}, {15, 12}, {21, 5}, {12, 10}},
	{{10, 12}, {9, 8}, {13, 15}, {17, 13}, {22, 12}, {21, 8}, {17, 6}, {11, 6}},
	{{7, 13}, {10, 15}, {14, 17}, {19, 18}, {21, 13}, {19, 9}, {10, 11}, {10, 9}},
	{{8, 17}, {11, 18}, {13, 20}, {18, 16}, {13, 17}, {16, 16}, {18, 9}, {11, 9}},
	{{9, 10}, {11, 13}, {13, 15}, {13, 13}, {16, 15}, {21, 15}, {10, 11}, {11, 9}},
}

// MAP_PortalMonster – náhradní příšera pro objekty příšer při MAP_LoadLayer (-2 = bez náhrady);
// v Hunting Grounds navíc postaví Followera Portal Mastera.
func (world *World) MAP_PortalMonster() int {
	switch {
	case world.MAP_nID == 214:
		if world.gPortalType != PortalHunting {
			return -2
		}
		if id := MAP_GetDungeonPortalInfo(world.gPortalPrevMapID, true); id >= 0 {
			npc := world.NewNPC(id)
			npc.X, npc.Y, npc.PX, npc.PY = 400, 592, 400, 592
			world.CHARSYSTEM_Add(npc)
		}
		return MAP_GetDungeonPortalInfo(world.gPortalPrevMapID, false)
	case world.MAP_nID >= 215 && world.MAP_nID <= 220:
		switch world.gPortalType {
		case PortalBoss:
			return MAP_GetBossMonsterInfo(world.gPortalPrevMapID, false)
		case PortalTreasure:
			return MAP_GetTreasurePortalInfo(world.gPortalPrevMapID, true)
		}
	}
	return -2
}

// MAP_InitDungeonPortal – vstup do Hunting Grounds: hráč na (160, 576), východ (NPC 525) vlevo.
func (world *World) MAP_InitDungeonPortal() {
	player := world.PLAYER_pActivePlayer
	player.X, player.Y, player.PX, player.PY = 160, 576, 160, 576
	player.Dir = DirRight
	world.CHAR_StopCombat(player)
	npc := world.NewNPC(525)
	npc.X, npc.Y = ((player.X>>4)-2)*16, (player.Y>>4)*16
	npc.PX, npc.PY = npc.X, npc.Y
	world.CHARSYSTEM_Add(npc)
	world.MAP_SetFocus(player.X, player.Y)
	world.placeParty()
}

// MAP_InitBossTreasurePortal – vstup do Boss/Treasure portálu: startovní místo, východ (526/527)
// a u pokladu osm truhel (generátory příšer 481–486).
func (world *World) MAP_InitBossTreasurePortal() {
	player := world.PLAYER_pActivePlayer
	if i := MAP_GetBossMonsterInfo(world.gPortalPrevMapID, true); i >= 0 {
		player.X, player.Y = bossMonsterPlayerPos[i][0]*16, bossMonsterPlayerPos[i][1]*16
		player.PX, player.PY = player.X, player.Y
	}
	player.Dir = DirRight
	world.CHAR_StopCombat(player)
	exit := 526
	if world.gPortalType == PortalTreasure {
		exit = 527
	}
	npc := world.NewNPC(exit)
	npc.X, npc.Y = ((player.X>>4)-2)*16, (player.Y>>4)*16
	npc.PX, npc.PY = npc.X, npc.Y
	world.CHARSYSTEM_Add(npc)
	world.MAP_SetFocus(player.X, player.Y)
	world.placeParty()
	if world.gPortalType != PortalTreasure {
		return
	}
	id := MAP_GetTreasurePortalInfo(world.gPortalPrevMapID, false)
	if id < 0 {
		return
	}
	monData := world.Res.Game.T("MONDATA")
	for _, pos := range treasureMonsterPos[world.MAP_nID-215] {
		spawner := &generator{id: id, tx: pos[0], ty: pos[1], respawn: max(monData.U8(id, 22), 1)}
		world.GENSYSTEM_pPool = append(world.GENSYSTEM_pPool, spawner)
		world.GENSYSTEM_Produce(spawner)
	}
}

// MAPCHANGE_Set – přechod na mapu m na dlaždici (tx, ty) směrem dir; u portálových dungeonů
// GAMESTATE_ProcessMapChange postaví hráče a východ.
func (world *World) MAPCHANGE_Set(m, tx, ty, dir int) {
	if err := world.MAP_Load(m); err != nil {
		return
	}
	player := world.PLAYER_pActivePlayer
	player.X, player.Y = tx*tile+8, ty*tile+8
	player.PX, player.PY = player.X, player.Y
	if dir >= 0 && dir < 4 {
		player.Dir = dir
	}
	switch {
	case m == 214:
		world.MAP_InitDungeonPortal()
	case m >= 215 && m <= 220:
		world.MAP_InitBossTreasurePortal()
	default:
		world.MAP_SetFocus(player.X, player.Y)
		world.placeParty()
	}
	if world.OnBanner != nil {
		world.OnBanner(world.Res.MapName(m))
	}
}
