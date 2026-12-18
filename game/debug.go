package game

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"inotia3/res"
)

// Ladicí automat pro testy a automatické snímky: projde příběh (boj, rozhovory, přesuny k událostem).

// DebugStep – jeden tick „automatického hráče“.
func (world *World) DebugStep(i int) {
	in := Input{Dir: -1, Skill: -1}
	if !world.EVTSYSTEM_IsActive() && world.PLAYER_pActivePlayer != nil {
		in.Attack = true
		if i%7 == 0 {
			in.Skill = (i / 7) % 3
		}
		if world.PLAYER_pActivePlayer.HP < world.PLAYER_pActivePlayer.CHAR_GetAttr(AttrMaxHP)/3 {
			world.PLAYER_pActivePlayer.HP = world.PLAYER_pActivePlayer.CHAR_GetAttr(AttrMaxHP)
		}
	}
	world.GAMESTATE_ProcessPlay(in)
	events := world.Events
	if i%3 == 0 && (events.Dialog != nil || events.Narr != nil || events.Popup != "") {
		world.EVTSYSTEM_PressKey()
	}
	if events.Choice != nil {
		world.GAMESTATE_PressKeyChoice(0)
	}
	if events.QuestDlg != nil {
		world.GAMESTATE_PressKeyNPCQuest(true)
	}
	if events.NPCBox != nil {
		world.GAMESTATE_PressKeyNPC(-1)
	}
	if !world.EVTSYSTEM_IsActive() && world.PLAYER_pActivePlayer != nil && world.nearestEnemy(world.PLAYER_pActivePlayer, 40) == nil && i%40 == 0 {
		world.autoGo()
	}
}

// autoGo – najde další událost a přesune hráče na její místo (jen pro test).
func (world *World) autoGo() bool {
	effectInfo, evtCond := world.evinfo(), world.Res.Game.T("EVTCOND")
	for e := 0; e < effectInfo.Count; e++ {
		if world.EVTSYSTEM_GetEventState(e) {
			continue
		}
		f := effectInfo.U16(e, 0)
		ok := true
		area := -1
		talk := -1
		for i := f; i < f+effectInfo.U8(e, 2); i++ {
			typ, par, v := evtCond.U8(i, 0), evtCond.U8(i, 1), evtCond.U32(i, 2)
			switch typ {
			case 0:
				area = i
			case 1:
				ok = ok && world.EVTSYSTEM_GetEventState(v) == (par != 0)
			case 2:
				ok = ok && par>>uint(world.QUESTSYSTEM_GetState(v))&1 != 0
			case 3:
				talk = v
			default:
				ok = false
			}
		}
		if !ok || (area < 0 && talk < 0) {
			continue
		}
		player := world.PLAYER_pActivePlayer
		if area >= 0 {
			par, v := evtCond.U8(area, 1), evtCond.U32(area, 2)
			if par != world.MAP_nID {
				world.MAP_Load(par)
			}
			player.X, player.Y = (v>>24)*16+8, (v>>16&0xff)*16+8

			world.lastTile = [3]int{-1, -1, -1}
			return true
		}
		if npc := world.CHARSYSTEM_Find(ObjNPC, talk); npc != nil {
			player.X, player.Y = npc.X, npc.Y+16
			player.Dir = DirUp

			world.talk()
			return true
		}
	}
	// úkoly: dojít k NPC s úkolem na této mapě
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == KindNPC && world.CHAR_UpdateInfoState(character) > 1 {
			player := world.PLAYER_pActivePlayer
			player.X, player.Y = character.X, character.Y+16
			player.Dir = DirUp
			world.talk()
			return true
		}
	}
	return false
}

// MakeDropForTest – náhodná výbava dané úrovně (pro ladění a automatické snímky).
func (world *World) MakeDropForTest(level int) *Item {
	item := world.ITEMSYSTEM_MakeEquip(level)
	world.ITEMSYSTEM_ApplyGrade(item, 0)
	if item == nil {
		item = world.ITEMSYSTEM_CreateItem(ItemPotionS)
	}
	return item
}

// DebugPrepareFight – vývojová pomůcka (autoshot): hrdina viditelný, na úrovni lvl, s naučenou
// dovedností act (úroveň 5) a přepočtenými atributy.
func (world *World) DebugPrepareFight(lvl, act int) {
	for i := range world.Events.State { // žádné události
		world.Events.State[i] = 0xff
	}
	world.Events.Cur = -1
	world.Events.Dialog, world.Events.Narr = nil, nil
	player := world.PLAYER_pActivePlayer
	player.hidden, player.removed = false, false
	player.CHAR_SetLevel(lvl)
	if act >= 0 {
		player.Skills[act] = 5
	}
	player.CHAR_ResetAttrUpdatedAll()
	player.HP, player.MP = player.CHAR_GetAttr(AttrMaxHP), player.CHAR_GetAttr(AttrMaxMP)
}

// DebugAddCompanion – vývojová pomůcka (autoshot): NPC id se přidá do družiny s dovednostmi své třídy.
func (world *World) DebugAddCompanion(id, lvl int) *Char {
	npc := world.NewNPC(id)
	npc.X, npc.Y, npc.PX, npc.PY = world.PLAYER_pActivePlayer.X+16, world.PLAYER_pActivePlayer.Y, world.PLAYER_pActivePlayer.X+16, world.PLAYER_pActivePlayer.Y
	world.CHARSYSTEM_Add(npc)
	world.PARTY_IncludeEvent(npc)
	npc.CHAR_SetLevel(lvl)
	for i, skill := range world.ClassSkills(npc.Class) {
		if i < 6 {
			npc.Skills[skill.Act] = 3
		}
	}
	npc.CHAR_ResetAttrUpdatedAll()
	return npc
}

// DebugSetTarget – vývojová pomůcka (autoshot): postava c má cíl t.
func (world *World) DebugSetTarget(c, t *Char) { c.combat.target = t }

// DebugBossState – stav bosse pro vývojové snímky (autoshot boje s bossem): fáze, akce, zdraví v %, nesmrtelnost.
func DebugBossState(boss *Char) (state, act, hpPct int, invincible bool) {
	if boss == nil {
		return -1, -1, 0, false
	}
	return boss.bossState, boss.Action, boss.HP * 100 / max(boss.CHAR_GetAttr(AttrMaxHP), 1), boss.HasState(StateInvincible)
}

// DebugFindMonster – příšera id na mapě (živá přednostně).
func (world *World) DebugFindMonster(id int) *Char {
	var found *Char
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == KindMonster && character.Data == id {
			if character.Alive() {
				return character
			}
			found = character
		}
	}
	return found
}

// DebugSetHPPct – zdraví postavy v procentech (vývojové snímky fází bosse).
func DebugSetHPPct(character *Char, pct int) {
	character.HP = max(character.CHAR_GetAttr(AttrMaxHP)*pct/100, 1)
}

// DebugEndInvincible – bossovi skončí levitace (vývojové snímky: fáze pod 30 % HP).
func DebugEndInvincible(boss *Char) {
	if boss.bossState == 1 {
		boss.bossState = 0
		boss.world.CHAR_RemoveState(boss, StateInvincible)
	}
}

// ---------- cheaty (F11) ----------
//
// Pomocné funkce pro okno cheatů: hledání a přidávání předmětů, úrovně a body postav, dovednosti,
// peníze, teleport na libovolnou mapu, posun v příběhu (úkoly, události) a přepínače (nesmrtelnost,
// zabití jednou ranou). V originálu nic takového není – slouží k testování a obejití zaseknutí.

// CheatItem – nalezený předmět: ID a název.
type CheatItem struct {
	ID   int
	Name string
}

// CheatFindItems – předměty, jejichž název obsahuje text (bez ohledu na velikost písmen), seřazené podle názvu.
func (world *World) CheatFindItems(query string) []CheatItem {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []CheatItem
	for id := 1; id < world.itemT().Count; id++ {
		name := res.CleanText(world.ITEMSYSTEM_GetSimpleNameEx(&Item{ID: id}))
		if name == "" || strings.HasPrefix(name, "?") {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(name), query) || fmt.Sprint(id) == query {
			out = append(out, CheatItem{id, name})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// CheatAddItem – n kusů předmětu do inventáře (nesložitelné po jednom).
func (world *World) CheatAddItem(id, n int) string {
	if !world.validItem(id) {
		return world.textData(8)
	}
	world.clearQuestStack(id)
	added := 0
	for added < n {
		item := world.ITEMSYSTEM_CreateItem(id)
		if item == nil {
			break
		}
		k := 1
		if world.ITEMSYSTEM_IsStackable(id) {
			k = n - added
			item.Count = k
		}
		if !world.INVEN_SaveItem(item) {
			if added == 0 {
				return world.textData(7)
			}
			break
		}
		added += k
	}
	world.PARTY_ResetAttrUpdatedAll()
	return fmt.Sprintf("Added %d× %s.", added, world.ITEMSYSTEM_GetSimpleNameEx(&Item{ID: id}))
}

// clearQuestStack – úkolový předmět, který už v úkolové tašce je, se před přidáním smaže celý (bez zdvojení).
func (world *World) clearQuestStack(id int) {
	if world.ITEMSYSTEM_IsQuestItem(id) {
		world.INVEN_RemoveItemData(id, world.INVEN_GetItemCount(id))
	}
}

// cheatGiveItem – předmět z cheatu úkolů (úkolový nejdřív smaže celý stack).
func (world *World) cheatGiveItem(id, n int) {
	world.clearQuestStack(id)
	world.INVEN_SaveItemData(id, n)
}

// CheatSetLevel – úroveň postavy: nahoru přes CHAR_SetLevel (body dovedností a statistik), dolů napřímo.
func (world *World) CheatSetLevel(character *Char, level int) {
	level = min(max(level, 1), 99)
	if level >= character.Level {
		character.CHAR_SetLevel(level)
	} else {
		character.Level = level
		character.CHAR_ResetAttrUpdatedAll()
	}
	character.Exp = 0
	character.HP, character.MP = character.CHAR_GetAttr(AttrMaxHP), character.CHAR_GetAttr(AttrMaxMP)
}

// CheatUnlockSkills – všechny dovednosti otevřené (jako Awakening Emblem na všechno).
func (world *World) CheatUnlockSkills(character *Char) { character.SkillOpen = SkillOpenAll }

// CheatMaxSkills – všechny otevřené dovednosti třídy na nejvyšší úroveň.
func (world *World) CheatMaxSkills(character *Char) {
	for _, skill := range world.ClassSkills(character.Class) {
		if character.CHAR_IsSkillOpen(skill.Train) {
			character.Skills[skill.Act] = skill.MaxLevel
			if !skill.Passive {
				character.CHAR_AddShortcut(skill.Act)
			}
		}
	}
	character.CHAR_ResetAttrUpdatedAll()
}

// CheatResetPoints – vrátí body dovedností i statistik podle úrovně postavy (jako předměty 830 a 831);
// odemčené dovednosti zůstanou odemčené.
func (world *World) CheatResetPoints(character *Char) string {
	world.CHAR_InitializeSkill(character)
	character.CHAR_InitializeStatus()
	character.HP = min(character.HP, character.CHAR_GetAttr(AttrMaxHP))
	character.MP = min(character.MP, character.CHAR_GetAttr(AttrMaxMP))
	return fmt.Sprintf("%s: %d skill points and %d stat points to spend again.", character.Name(), character.SkillPoints, character.StatPoints)
}

// CheatHealAll – oživí a vyléčí celou družinu.
func (world *World) CheatHealAll() {
	for _, member := range world.PartyMembers() {
		if !member.Alive() {
			world.CHARSYSTEM_Revive(member, 100)
		}
		member.CHAR_ResetAttrUpdatedAll()
		member.HP, member.MP = member.CHAR_GetAttr(AttrMaxHP), member.CHAR_GetAttr(AttrMaxMP)
	}
}

// CheatMapInfo – mapa pro teleport.
type CheatMapInfo struct {
	ID   int
	Name string
}

// CheatMaps – mapy, jejichž název obsahuje text.
func (world *World) CheatMaps(query string) []CheatMapInfo {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []CheatMapInfo
	for id := 0; id < world.Res.Maps.Len(); id++ {
		name := world.Res.MapName(id)
		if name == "" {
			name = "(unnamed)"
		}
		if query == "" || strings.Contains(strings.ToLower(name), query) || fmt.Sprint(id) == query {
			out = append(out, CheatMapInfo{id, name})
		}
	}
	return out
}

// CheatTeleport – načte mapu a postaví družinu doprostřed (na nejbližší průchozí místo).
func (world *World) CheatTeleport(id int) string {
	if world.EVTSYSTEM_IsActive() {
		return "Not during an event."
	}
	if err := world.MAP_Load(id); err != nil {
		return fmt.Sprint(err)
	}
	world.PlacePlayer(world.Map.W/2, world.Map.H/2)
	world.placeParty()
	return "Teleported to " + world.Res.MapName(id) + "."
}

// CheatQuest – úkol pro posun v příběhu.
type CheatQuest struct {
	ID    int
	Title string
	State int
	Next  bool // příběh na úkol právě čeká
}

// CheatQuests – podle místa v příběhu: rozpracované, pak ty, na které příběh čeká, ostatní nezadané
// a nakonec splněné; s hledaným textem jen odpovídající.
func (world *World) CheatQuests(query string) []CheatQuest {
	query = strings.ToLower(strings.TrimSpace(query))
	var groups [4][]CheatQuest
	for q := 0; q < world.qinfo().Count; q++ {
		title := res.CleanText(world.QuestTitle(q))
		if title == "" {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(title), query) && fmt.Sprint(q) != query {
			continue
		}
		entry := CheatQuest{ID: q, Title: title, State: world.QUESTSYSTEM_GetState(q)}
		switch {
		case entry.State == QuestActive || entry.State == QuestReady:
			groups[0] = append(groups[0], entry)
		case entry.State == QuestDone:
			groups[3] = append(groups[3], entry)
		case world.questStoryNext(q):
			entry.Next = true
			groups[1] = append(groups[1], entry)
		default:
			groups[2] = append(groups[2], entry)
		}
	}
	return append(append(append(groups[0], groups[1]...), groups[2]...), groups[3]...)
}

// evtCmd – příkaz události (EVENTDATA: +0 příkaz, +1 druh objektu / nový stav úkolu, +2 ID, +4 parametr).
type evtCmd struct{ cmd, o, id, p int }

func (world *World) evtCmds(e int) []evtCmd {
	eventData := world.Res.Game.T("EVENTDATA")
	first := world.evinfo().U16(e, 3)
	var out []evtCmd
	for i := first; i < first+world.evinfo().U16(e, 5) && i < eventData.Count; i++ {
		out = append(out, evtCmd{eventData.U8(i, 0), eventData.U8(i, 1), eventData.U16(i, 2), int(eventData.U32(i, 4))})
	}
	return out
}

// questEvents – neopakovatelné události, které mění stav úkolu q (příkaz 9): zadání a odevzdání.
func (world *World) questEvents(q int) []int {
	if world.questEvtCache == nil { // tabulky se nemění – spočítá se jednou
		world.questEvtCache = make([][]int, world.qinfo().Count)
		for e := 0; e < world.evinfo().Count; e++ {
			if world.evinfo().U8(e, 7)&4 != 0 {
				continue
			}
			seen := map[int]bool{}
			for _, c := range world.evtCmds(e) {
				if c.cmd == 9 && c.id < len(world.questEvtCache) && !seen[c.id] {
					seen[c.id] = true
					world.questEvtCache[c.id] = append(world.questEvtCache[c.id], e)
				}
			}
		}
	}
	if q < 0 || q >= len(world.questEvtCache) {
		return nil
	}
	return world.questEvtCache[q]
}

// eventItems – předměty, které událost dává hrdinovi (příkaz 17, příkaz 57 nasazení hrdinovi).
func (world *World) eventItems(e int) []int {
	var out []int
	for _, c := range world.evtCmds(e) {
		switch {
		case c.cmd == 17:
			out = append(out, c.id)
		case c.cmd == 57 && c.o == ObjHero:
			out = append(out, c.p&0xffff)
		}
	}
	return out
}

// takeItem – odebere jeden kus z inventáře, jinak z výbavy družiny.
func (world *World) takeItem(id int) bool {
	if world.INVEN_GetItemCount(id) > 0 {
		return world.INVEN_RemoveItemData(id, 1)
	}
	for _, member := range world.PartyMembers() {
		for slot, it := range member.Equip {
			if it == id {
				member.CHAR_SetEquipItem(slot, nil)
				member.CHAR_ResetAttrUpdatedAll()
				return true
			}
		}
	}
	return false
}

// CheatNextQuestState – Enter v cheatech: nezadaný → rozpracovaný → splněný.
func (world *World) CheatNextQuestState(q int) string {
	switch world.QUESTSYSTEM_GetState(q) {
	case QuestNone:
		return world.CheatStartQuest(q)
	case QuestActive, QuestReady:
		return world.CheatCompleteQuest(q)
	}
	return "The quest is already completed (Backspace = delete it)."
}

// CheatStartQuest – úkol rozpracovaný. Události, které ho zadávají (příkaz 9 na stav 1/2), se označí za
// odehrané a provedou se z nich předměty a změny jiných úkolů – příběh tak sedí s tím, kde hráč je.
func (world *World) CheatStartQuest(q int) string {
	if world.QUESTSYSTEM_GetState(q) != QuestNone {
		return "The quest is already in progress."
	}
	questPrepare := world.Res.Game.T("QUESTPREPARE")
	for i := world.qinfo().U16(q, 29); i < world.qinfo().U16(q, 29)+world.qinfo().U8(q, 31); i++ {
		world.clearQuestStack(questPrepare.U16(i, 0)) // QUESTSYSTEM_ApplyPrepare je přidá znovu
	}
	world.QUESTSYSTEM_ChangeQuestState(q, QuestActive)
	world.applyQuestEvents(q, QuestReady)
	world.EVTSYSTEM_DoCheckAllEvent(TrigCheck)
	return fmt.Sprintf("%s: %s", res.CleanText(world.QuestTitle(q)), CheatQuestStateName(world.QUESTSYSTEM_GetState(q)))
}

// CheatCompleteQuest – úkol splněný a odevzdaný (odměna). Události, které ho zadávají a odevzdávají, se označí
// za odehrané a provedou se z nich předměty (17, 57 hrdinovi, 68) a změny jiných úkolů (9) – meče, rukavice
// a navazující úkoly příběhu tak nechybí. Přidání do družiny a dialogy se přeskočí.
func (world *World) CheatCompleteQuest(q int) string {
	if world.QUESTSYSTEM_GetState(q) == QuestDone {
		return "The quest is already completed."
	}
	if world.QUESTSYSTEM_GetState(q) == QuestNone {
		questPrepare := world.Res.Game.T("QUESTPREPARE")
		for i := world.qinfo().U16(q, 29); i < world.qinfo().U16(q, 29)+world.qinfo().U8(q, 31); i++ {
			world.clearQuestStack(questPrepare.U16(i, 0))
		}
		world.QUESTSYSTEM_ChangeQuestState(q, QuestActive)
	}
	world.cheatFillQuest(q)
	world.QUESTSYSTEM_ChangeQuestState(q, QuestReady)
	world.QUESTSYSTEM_ChangeQuestState(q, QuestDone)
	world.applyQuestEvents(q, QuestDone)
	world.EVTSYSTEM_DoCheckAllEvent(TrigCheck)
	return fmt.Sprintf("%s: %s", res.CleanText(world.QuestTitle(q)), CheatQuestStateName(world.QUESTSYSTEM_GetState(q)))
}

// applyQuestEvents – neodehrané události úkolu q, které ho posouvají nejvýš do stavu upTo, se označí za
// odehrané; provedou se z nich předměty (17, 57 hrdinovi, 68) a změny jiných úkolů (9, jen nahoru).
func (world *World) applyQuestEvents(q, upTo int) {
	for _, e := range world.questEvents(q) {
		if world.EVTSYSTEM_GetEventState(e) {
			continue
		}
		top := 0
		for _, c := range world.evtCmds(e) {
			if c.cmd == 9 && c.id == q {
				top = max(top, c.o)
			}
		}
		if top > upTo {
			continue
		}
		world.EVTSYSTEM_SetEventState(e, true)
		for _, c := range world.evtCmds(e) {
			switch {
			case c.cmd == 9 && c.id != q && c.o > world.QUESTSYSTEM_GetState(c.id):
				world.QUESTSYSTEM_ChangeQuestState(c.id, c.o)
			case c.cmd == 68 && c.id != 0:
				world.INVEN_RemoveItemData(c.id, min(c.p&0xffff, world.INVEN_GetItemCount(c.id)))
			}
		}
		for _, id := range world.eventItems(e) {
			world.cheatGiveItem(id, 1)
		}
	}
}

// questStoryNext – nezadaný úkol, na který příběh právě čeká: jeho zadávací událost má splněné podmínky
// na jiné události a úkoly, nebo úkol jde vzít u NPC (QUESTSYSTEM_IsReadyToBegin).
func (world *World) questStoryNext(q int) bool {
	if world.QUESTSYSTEM_GetState(q) != QuestNone {
		return false
	}
	if world.QUESTSYSTEM_IsReadyToBegin(q) && world.qinfo().S16(q, 4) >= 0 {
		return true
	}
	evtCond := world.Res.Game.T("EVTCOND")
	for _, e := range world.questEvents(q) {
		if world.EVTSYSTEM_GetEventState(e) {
			continue
		}
		ok := world.evinfo().U8(e, 2) > 0
		first := world.evinfo().U16(e, 0)
		for i := first; i < first+world.evinfo().U8(e, 2) && ok; i++ {
			par, v := evtCond.U8(i, 1), int(evtCond.U32(i, 2))
			switch evtCond.U8(i, 0) {
			case 1:
				ok = world.EVTSYSTEM_GetEventState(v) == (par != 0)
			case 2:
				ok = par>>uint(world.QUESTSYSTEM_GetState(v))&1 != 0
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// cheatFillQuest – požadavky úkolu jako splněné (počítadla, předměty do inventáře).
func (world *World) cheatFillQuest(q int) {
	questComplete := world.Res.Game.T("QUESTCOMPLETE")
	f, n := world.questReqs(q)
	progress := world.QUESTSYSTEM_Find(q)
	for k := 0; k < n; k++ {
		id, need := questComplete.U16(f+k, 0), questComplete.U16(f+k, 2)
		switch world.questType(q) {
		case 1, 2:
			if world.ITEMSYSTEM_IsQuestItem(id) {
				world.cheatGiveItem(id, need)
			} else if have := world.INVEN_GetItemCount(id); have < need {
				world.INVEN_SaveItemData(id, need-have)
			}
		default:
			if progress != nil && k < 4 {
				progress.Count[k] = need
			}
		}
	}
}

// CheatResetQuest – úkol zpět na nezadaný: odeberou se předměty, které úkol a jeho odehrané události daly
// (QUESTPREPARE, úkolové předměty z požadavků, příkazy 17/57), a události zadání/odevzdání se znovu otevřou,
// aby šel příběh zahrát znovu bez zdvojených předmětů.
func (world *World) CheatResetQuest(q int) string {
	if world.QUESTSYSTEM_GetState(q) == QuestNone && !slices.ContainsFunc(world.questEvents(q), world.EVTSYSTEM_GetEventState) {
		return "The quest is already not completed."
	}
	table := world.qinfo()
	if st := world.QUESTSYSTEM_GetState(q); st == QuestActive || st == QuestReady {
		questPrepare := world.Res.Game.T("QUESTPREPARE")
		for i := table.U16(q, 29); i < table.U16(q, 29)+table.U8(q, 31); i++ {
			id := questPrepare.U16(i, 0)
			world.INVEN_RemoveItemData(id, min(questPrepare.U16(i, 2), world.INVEN_GetItemCount(id)))
		}
		questComplete := world.Res.Game.T("QUESTCOMPLETE")
		f, n := world.questReqs(q)
		for i := f; i < f+n; i++ {
			if id := questComplete.U16(i, 0); world.ITEMSYSTEM_IsQuestItem(id) && (world.questType(q) == 1 || world.questType(q) == 2) {
				world.INVEN_RemoveItemData(id, world.INVEN_GetItemCount(id))
			}
		}
	}
	for _, e := range world.questEvents(q) {
		if !world.EVTSYSTEM_GetEventState(e) {
			continue
		}
		for _, id := range world.eventItems(e) {
			world.takeItem(id)
		}
		world.EVTSYSTEM_SetEventState(e, false)
	}
	world.Events.Quest[q] = QuestNone
	world.removeQuest(q)
	world.MAPSYSTEM_RefreshQuestLink()
	return fmt.Sprintf("%s: %s", res.CleanText(world.QuestTitle(q)), CheatQuestStateName(world.QUESTSYSTEM_GetState(q)))
}

// CheatQuestStateName – cheaty: nesplněný, rozpracovaný, splněný.
func CheatQuestStateName(st int) string {
	switch st {
	case QuestDone:
		return "completed"
	case QuestActive, QuestReady:
		return "in progress"
	}
	return "not completed"
}

// QUESTSYSTEM_RepairFromEvents – úkoly, které po starších cheatech zůstaly nezadané, ač jejich události
// proběhly (příběh pak stál): stav se odvodí z odehraných událostí – příkazy 9 v pořadí událostí a podmínky
// typu 2 odehraných událostí. Mění se jen nezadané úkoly (ne opakovatelné), bez odměn a zpráv.
func (world *World) QUESTSYSTEM_RepairFromEvents() int {
	table, evtCond := world.qinfo(), world.Res.Game.T("EVTCOND")
	want := make([]int, len(world.Events.Quest))
	for q := range want {
		want[q] = int(world.Events.Quest[q])
	}
	reset := func(q int) bool { return q < len(want) && world.Events.Quest[q] == QuestNone && table.U8(q, 13)&1 == 0 }
	for e := 0; e < world.evinfo().Count; e++ {
		if !world.EVTSYSTEM_GetEventState(e) {
			continue
		}
		for _, c := range world.evtCmds(e) {
			if c.cmd == 9 && reset(c.id) && c.o >= 0 && c.o <= 3 {
				want[c.id] = c.o
			}
		}
	}
	for e := 0; e < world.evinfo().Count; e++ {
		if !world.EVTSYSTEM_GetEventState(e) {
			continue
		}
		first := world.evinfo().U16(e, 0)
		for i := first; i < first+world.evinfo().U8(e, 2); i++ {
			v, mask := int(evtCond.U32(i, 2)), evtCond.U8(i, 1)
			if evtCond.U8(i, 0) != 2 || !reset(v) || mask>>uint(want[v])&1 != 0 {
				continue
			}
			for s := want[v] + 1; s <= 3; s++ {
				if mask>>uint(s)&1 != 0 {
					want[v] = s
					break
				}
			}
		}
	}
	changedAny := false
	for q, s := range want {
		changedAny = changedAny || reset(q) && s != QuestNone
	}
	if !changedAny { // příběh sedí – předpoklady se neověřují (nepovinné úkoly zůstanou, jak jsou)
		return 0
	}
	// předpoklady (QUESTLINK) zadaných úkolů: úkol, na který navazuje rozehraný, musel být splněný
	questLink := world.Res.Game.T("QUESTLINK")
	for changed := true; changed; {
		changed = false
		for q := range want {
			if want[q] == QuestNone || q >= table.Count {
				continue
			}
			for i := table.U16(q, 20); i < table.U16(q, 20)+table.U8(q, 22); i++ {
				if v, need := questLink.U16(i, 2), questLink.U8(i, 4); reset(v) && want[v] < need && need <= 3 {
					want[v], changed = need, true
				}
			}
		}
	}
	fixed := 0
	for q, s := range want {
		if !reset(q) || s == QuestNone {
			continue
		}
		world.Events.Quest[q] = byte(s)
		if s == QuestActive || s == QuestReady {
			if world.QUESTSYSTEM_Find(q) == nil {
				world.QUESTSYSTEM_pPool = append(world.QUESTSYSTEM_pPool, &QuestProg{ID: q})
			}
			if s == QuestReady && world.questType(q) != 1 && world.questType(q) != 2 {
				world.cheatFillQuest(q)
			}
			world.QUESTSYSTEM_MakeGen(q)
		}
		fixed++
	}
	return fixed
}

// CheatRepairStory – QUESTSYSTEM_RepairFromEvents z okna cheatů.
func (world *World) CheatRepairStory() string {
	n := world.QUESTSYSTEM_RepairFromEvents()
	world.EVTSYSTEM_DoCheckAllEvent(TrigCheck)
	return fmt.Sprintf("Story repaired: %d quest(s) restored from finished events.", n)
}

var questStateName = [4]string{"not started", "in progress", "ready to hand in", "finished"}

// CheatRestartStory – příběh od začátku (po prologu s „???“): od probuzení u Vasilyho, který chce kůže
// (událost 6 od přechodu na mapu 3, včetně rozhovoru). Úroveň, výbava, předměty, peníze i družina zůstanou,
// smažou se jen úkolové předměty. Stav událostí a úkolů je jako po prologu (události 0–5): polohy postav,
// skryté postavy a jména se znovu nastaví z příkazů 33–35, 38–39 a 63–64 těchto událostí.
func (world *World) CheatRestartStory() string {
	const vasilyEvent = 6
	cmds := world.evtCmds(vasilyEvent)
	start := -1
	for k, c := range cmds {
		if c.cmd == 10 { // přechod na mapu po snu – před ním zatmívací příkaz 13
			start = k
			for j := k - 1; j >= 0; j-- {
				if cmds[j].cmd == 13 {
					start = j
					break
				}
			}
			break
		}
	}
	if start < 0 {
		return "The story start was not found."
	}
	events := world.Events
	if events.Cur >= 0 {
		world.EVTSYSTEM_UnloadEvent()
	}
	events.Choice, events.Popup, events.QuestDlg, events.NPCBox, events.NPCFunc = nil, "", nil, nil, nil
	events.ChoiceID, events.pending = -1, -1
	// úkolové předměty pryč (úkolová taška i jinde)
	for b := range world.Inventory.Slots {
		for s, item := range world.Inventory.Slots[b] {
			if item != nil && (b == QuestBag || world.ITEMSYSTEM_IsQuestItem(item.ID)) {
				world.Inventory.Slots[b][s] = nil
			}
		}
	}
	// události a úkoly jako po prologu
	for i := range events.State {
		events.State[i] = 0
	}
	for q := range events.Quest {
		events.Quest[q] = QuestNone
	}
	world.QUESTSYSTEM_pPool = nil
	for _, q := range []int{0, 13, 14, 15} { // prolog (událost 6 je dokončuje před probuzením)
		events.Quest[q] = QuestDone
	}
	events.CharLoc, events.Trash, events.NameHide = nil, nil, map[[2]int]bool{}
	events.EventBGM = -1
	world.SOLO_End() // družina z části bez hrdiny zpět
	world.mercBlock = false
	for e := 0; e < vasilyEvent; e++ {
		world.EVTSYSTEM_SetEventState(e, true)
		world.replayLocations(e)
	}
	defer world.because("story restart at Vasily")()
	for _, member := range append([]*Char(nil), world.PARTY_pChar...) { // u Vasilyho je hrdina sám
		if member.Kind == KindNPC && !member.merc {
			world.PARTY_ExcludeEvent(member) // čeká mimo družinu, nesmaže se
			world.CHARSYSTEM_Remove(member)
		}
	}
	world.EVTSYSTEM_SetReady(vasilyEvent)
	events.idx += start
	return "The story restarts at Vasily (quest items removed)."
}

// CheatCompanionIDs – společníci z příběhu, které jde přidat cheatem (NPC s třídou a úrovní v NPCABILITY,
// bez šablon žoldnéřů a bez Lucia jako NPC).
var CheatCompanionIDs = []int{39, 76, 60, 177, 178, 196, 231, 243, 283, 13}

// CheatCompanionAvailable – společníka jde přidat (není v družině ani ovládaný).
func (world *World) CheatCompanionAvailable(id int) bool {
	character := world.companionOf(id)
	return character == nil || !world.inParty(character) && character != world.PLAYER_pActivePlayer && character != world.PLAYER_pMainPlayer
}

// CheatCompanionLabel – jméno, třída a stav společníka pro okno cheatů.
func (world *World) CheatCompanionLabel(id int) string {
	character := world.companionOf(id)
	state := "never played"
	switch {
	case character == nil:
		if world.cheatNPCs == nil {
			world.cheatNPCs = map[int]*Char{}
		}
		if world.cheatNPCs[id] == nil { // jen pro jméno a třídu (okno se kreslí každý snímek)
			world.cheatNPCs[id] = world.NewNPC(id)
		}
		character = world.cheatNPCs[id]
	case world.inParty(character):
		state = "in party"
	default:
		state = fmt.Sprintf("Lv %d, not in party", character.Level)
	}
	return fmt.Sprintf("%s (%s) – %s", character.Name(), character.ClassName(), state) // skutečné jméno i skryté (???)
}

// CheatAddCompanion – společník do družiny (plná družina: do seznamu Mercenary Manageru). Jednou hraný
// přijde jako tatáž postava; dosud nehraný vznikne na úrovni hrdiny − 2 (jako příkaz 67), nejméně výchozí.
func (world *World) CheatAddCompanion(id int) string {
	defer world.because("cheat")()
	character := world.companionOf(id)
	if character == nil {
		character = world.NewNPC(id)
		if hero := world.PLAYER_pMainPlayer; hero != nil && hero.Level-2 > character.Level {
			character.CHAR_SetLevel(hero.Level - 2)
			character.HP, character.MP = character.CHAR_GetAttr(AttrMaxHP), character.CHAR_GetAttr(AttrMaxMP)
		}
		world.registerCompanion(character)
	}
	name := character.Name()
	if world.inParty(character) || character == world.PLAYER_pActivePlayer {
		return name + " is already in the party."
	}
	character.hidden, character.removed, character.situation = false, false, 0
	if len(world.PARTY_pChar) >= MaxParty-1 {
		world.releaseHeld(character)
		character.Team = TeamPlayer
		world.CHARSYSTEM_Remove(character)
		if !slices.Contains(world.Roster, character) {
			world.Roster = append(world.Roster, character)
		}
		return name + " waits in the Mercenary Manager (party is full)."
	}
	if player := world.PLAYER_pActivePlayer; player != nil {
		character.X, character.Y, character.PX, character.PY = player.X, player.Y, player.X, player.Y
	}
	world.PARTY_IncludeEvent(character)
	world.placeParty()
	return name + " joined the party."
}
