package game

import (
	"fmt"
	"strings"

	"inotia3/res"
)

// QUESTSYSTEM_GetState – stav úkolu.
func (world *World) QUESTSYSTEM_GetState(q int) int {
	if q < 0 || q >= len(world.Events.Quest) {
		return 0
	}
	return int(world.Events.Quest[q])
}

// Úkoly – QUESTSYSTEM_*.
//
// QUESTINFO (32 B): +0 skupina, +2 název, +4 s16 NPC, které úkol zadává, +6 s16 NPC, kterému se odevzdává,
// +8 doporučená úroveň, +10 zkušenosti, +12 typ (0 rozhovor, 1 sběr předmětů, 2 doručení, 3 rozhovory s NPC,
// 4 zabíjení příšer, 5/6 řízené událostmi), +13 příznaky (bit0 opakovatelný, bit1 navazuje další úkol, bit3 skrytý),
// +14 shrnutí, +16 text zadání, +18 text odevzdání, +20 u16/+22 u8 předpoklady (QUESTLINK),
// +23 u16/+25 u8 požadavky (QUESTCOMPLETE), +26 u16/+28 u8 odměny (QUESTREWARD), +29 u16/+31 u8 výbava (QUESTPREPARE).
// QUESTCOMPLETE (6 B): u16 předmět/příšera/NPC, u16 počet, s16 událost (je-li hotová, požadavek odpadá).
// QUESTLINK (5 B): u16 úkol, u16 předchozí úkol, u8 potřebný stav. QUESTREWARD (5 B): u16 předmět (0 = peníze),
// u16 počet, u8 maska tříd. QUESTDROP (5 B): u16 příšera, u16 předmět, u8 šance %.
// QUESTGEN (10 B): u16 úkol, u8 druh (0 příšera, jinak NPC), u16 ID, u16 mapa, u8 x, u8 y.

// Nápovědy pro nové hráče (port): Unidentified Item (úkol 3) – v obchodě bliká karta Sell a dýka k ocenění;
// Handmade Item 2 (úkol 25) – nad Fusion Machine (NPC 361) je šipka.
const (
	QuestTutorialAppraise = 3
	QuestTutorialFusion   = 25
	NPCFusionMachine      = 361
)

// TutorialAppraise – běží úkol na ocenění a hráč má ještě neoceněnou dýku (item nil = jakoukoli).
func (world *World) TutorialAppraise(item *Item) bool {
	if world.QUESTSYSTEM_GetState(QuestTutorialAppraise) != QuestActive {
		return false
	}
	if item != nil {
		return item.ID == 34 && world.ITEM_IsRealBroken(item)
	}
	for b := 0; b < NumBags; b++ {
		for _, it := range world.Inventory.Slots[b] {
			if it != nil && it.ID == 34 && world.ITEM_IsRealBroken(it) {
				return true
			}
		}
	}
	return false
}

// TutorialFusionTarget – Fusion Machine na mapě, nad kterou má být šipka (nil = žádná).
func (world *World) TutorialFusionTarget() *Char {
	if world.QUESTSYSTEM_GetState(QuestTutorialFusion) != QuestActive {
		return nil
	}
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == KindNPC && character.Data == NPCFusionMachine && !character.removed && !character.hidden {
			return character
		}
	}
	return nil
}

// QuestReview – úkol „Write a Review“ (vede na web obchodu – ve hře není). Typ 7 (QUESTINFO+12) mají
// i úkoly z příběhu (Warrior Emblem, The Truth Behind the Enemy, Missing Lydia 2…), proto podle ID.
const QuestReview = 297

const (
	QuestNone = iota
	QuestActive
	QuestReady // splněno, čeká na odevzdání
	QuestDone
)

// QuestProg – rozpracovaný úkol (QUESTSYSTEM_pPool, 24 B: ID, čas, počítadla po 1 B).
type QuestProg struct {
	ID    int
	Count [4]int
}

func (world *World) qinfo() *res.Table { return world.Res.Game.T("QUESTINFO") }

// QuestTitle – název úkolu.
func (world *World) QuestTitle(q int) string { return world.Res.Text.Get(world.qinfo().U16(q, 2)) }

// QuestText – texty úkolu: 0 shrnutí, 1 zadání, 2 odevzdání.
func (world *World) QuestText(q, i int) string {
	return world.Res.Text.Get(world.qinfo().U16(q, 14+2*i))
}

func (world *World) questType(q int) int { return world.qinfo().U8(q, 12) }

// QUESTSYSTEM_Find – rozpracovaný úkol q, jinak nil.
func (world *World) QUESTSYSTEM_Find(q int) *QuestProg {
	for _, progress := range world.QUESTSYSTEM_pPool {
		if progress.ID == q {
			return progress
		}
	}
	return nil
}

func (world *World) removeQuest(q int) {
	for i, progress := range world.QUESTSYSTEM_pPool {
		if progress.ID == q {
			world.QUESTSYSTEM_pPool = append(world.QUESTSYSTEM_pPool[:i], world.QUESTSYSTEM_pPool[i+1:]...)
			return
		}
	}
}

// questReqs – požadavky úkolu (QUESTCOMPLETE).
func (world *World) questReqs(q int) (first, n int) {
	return world.qinfo().U16(q, 23), world.qinfo().U8(q, 25)
}

// QUESTSYSTEM_IsReadyToBegin – nezačatý úkol se splněnými předpoklady.
func (world *World) QUESTSYSTEM_IsReadyToBegin(q int) bool {
	table := world.qinfo()
	if q < 0 || q >= table.Count || table.U8(q, 12) == 6 || world.QUESTSYSTEM_GetState(q) != QuestNone {
		return false
	}
	if q == QuestReview {
		return false
	}
	questLink := world.Res.Game.T("QUESTLINK")
	f := table.U16(q, 20)
	for i := f; i < f+table.U8(q, 22); i++ {
		if world.QUESTSYSTEM_GetState(questLink.U16(i, 2)) < questLink.U8(i, 4) {
			return false
		}
	}
	return true
}

// QUESTSYSTEM_IsComplete – jsou splněné všechny požadavky úkolu?
func (world *World) QUESTSYSTEM_IsComplete(q int) bool {
	progress := world.QUESTSYSTEM_Find(q)
	if progress == nil {
		return false
	}
	typ := world.questType(q)
	switch {
	case typ == 0:
		return true
	case typ >= 5:
		return false
	}
	questComplete := world.Res.Game.T("QUESTCOMPLETE")
	f, n := world.questReqs(q)
	if n == 0 {
		return false
	}
	for k := 0; k < n; k++ {
		i := f + k
		switch typ {
		case 1:
			if ev := questComplete.S16(i, 4); ev >= 0 && world.EVTSYSTEM_GetEventState(ev) {
				continue
			}
			if world.INVEN_GetItemCount(questComplete.U16(i, 0)) < questComplete.U16(i, 2) {
				return false
			}
		case 3, 4:
			if k < 4 && progress.Count[k] < questComplete.U16(i, 2) {
				return false
			}
		}
	}
	return true
}

// QuestProgress – řádky postupu úkolu („Ocher Bear: 3/10“).
func (world *World) QuestProgress(q int) []string {
	progress := world.QUESTSYSTEM_Find(q)
	typ := world.questType(q)
	questComplete := world.Res.Game.T("QUESTCOMPLETE")
	f, n := world.questReqs(q)
	var out []string
	cnt := func(k int) int {
		if progress != nil && k < 4 {
			return progress.Count[k]
		}
		return 0
	}
	for k := 0; k < n; k++ {
		i := f + k
		id, need := questComplete.U16(i, 0), questComplete.U16(i, 2)
		switch typ {
		case 1, 2:
			out = append(out, fmt.Sprintf("%s: %d/%d", world.ITEMSYSTEM_GetSimpleNameEx(&Item{ID: id}), min(world.INVEN_GetItemCount(id), need), need))
		case 3:
			out = append(out, fmt.Sprintf("%s: %d/%d", res.CleanText(world.Res.Text.Get(world.Res.Game.T("NPCINFO").U16(id, 0))), cnt(k), need))
		case 4:
			out = append(out, fmt.Sprintf("%s: %d/%d", res.CleanText(world.Res.Text.Get(world.Res.Game.T("MONDATA").U16(id, 0))), cnt(k), need))
		}
	}
	return out
}

// QUESTSYSTEM_ChangeQuestState – změní stav úkolu (zadání, splnění, odevzdání).
func (world *World) QUESTSYSTEM_ChangeQuestState(q, s int) {
	if q < 0 || q >= len(world.Events.Quest) || s < 0 || s > 3 || int(world.Events.Quest[q]) == s {
		return
	}
	if q == QuestReview {
		return
	}
	defer world.MAPSYSTEM_RefreshQuestLink()
	table := world.qinfo()
	switch s {
	case QuestNone:
		world.removeQuest(q)
	case QuestActive:
		if world.Events.Quest[q] != QuestReady {
			world.QUESTSYSTEM_ApplyPrepare(q)
		}
		if world.QUESTSYSTEM_Find(q) == nil {
			world.QUESTSYSTEM_pPool = append(world.QUESTSYSTEM_pPool, &QuestProg{ID: q})
		}
		world.Events.Quest[q] = QuestActive
		if world.QUESTSYSTEM_IsComplete(q) {
			s = QuestReady
		}
		world.QUESTSYSTEM_MakeGen(q)
		if s == QuestActive && world.questVisible(q) {
			world.QUESTSYSTEM_MakeBeginPopup(q)
			if world.OnQuestChange != nil {
				world.OnQuestChange(q, QuestActive)
			}
		}
	case QuestReady:
		if world.QUESTSYSTEM_Find(q) == nil {
			world.QUESTSYSTEM_pPool = append(world.QUESTSYSTEM_pPool, &QuestProg{ID: q})
		}
	case QuestDone:
		if world.questVisible(q) {
			world.QUESTSYSTEM_MakeEndPopup(q) // odměny se ukážou dřív, než se úkol smaže
		}
		world.Events.Quest[q] = QuestDone // odebrání předmětů úkolu v ApplyReward ho nesmí vrátit do stavu Active (okno zadání znovu)
		world.QUESTSYSTEM_ApplyReward(q)
		world.removeQuest(q)
		if table.U8(q, 13)&1 != 0 {
			s = QuestNone // opakovatelný úkol
		}
	}
	world.Events.Quest[q] = byte(s)
	if s == QuestReady && world.questVisible(q) && world.OnQuestChange != nil {
		world.OnQuestChange(q, QuestReady)
	}
}

func (world *World) questVisible(q int) bool {
	return world.qinfo().U8(q, 13)&8 == 0 && world.QuestTitle(q) != ""
}

// QUESTSYSTEM_ApplyPrepare – předměty na začátku úkolu (u doručení i zásilka).
func (world *World) QUESTSYSTEM_ApplyPrepare(q int) {
	table := world.qinfo()
	questPrepare := world.Res.Game.T("QUESTPREPARE")
	f := table.U16(q, 29)
	var got []string
	for i := f; i < f+table.U8(q, 31); i++ {
		id, n := questPrepare.U16(i, 0), questPrepare.U16(i, 2)
		world.INVEN_SaveItemData(id, n)
		got = append(got, world.obtainedName(id, n))
	}
	if len(got) > 0 && world.OnQuestMsg != nil {
		world.OnQuestMsg("Received: " + strings.Join(got, ", "))
	}
	if table.U8(q, 12) == 2 {
		questComplete := world.Res.Game.T("QUESTCOMPLETE")
		f, n := world.questReqs(q)
		for i := f; i < f+n; i++ {
			world.INVEN_SaveItemData(questComplete.U16(i, 0), questComplete.U16(i, 2))
		}
	}
}

// QuestRewards – odměny pro třídu hrdiny (QUESTREWARD): peníze a předměty (ID, počet).
func (world *World) QuestRewards(q int) (money int, items []ItemOpt) {
	table := world.qinfo()
	questReward := world.Res.Game.T("QUESTREWARD")
	cls := 0
	if world.PLAYER_pMainPlayer != nil {
		cls = world.PLAYER_pMainPlayer.Class
	}
	f := table.U16(q, 26)
	for i := f; i < f+table.U8(q, 28); i++ {
		if questReward.U8(i, 4)>>uint(cls)&1 == 0 {
			continue
		}
		if id := questReward.U16(i, 0); id == 0 {
			money += questReward.U16(i, 2)
		} else if world.ITEMSYSTEM_IsBagItem(id) { // taška (už nepotřebná) se vyplatí v penězích
			money += world.ITEM_GetSellPrice(world.ITEMSYSTEM_CreateItem(id)) * max(questReward.U16(i, 2), 1)
		} else {
			items = append(items, ItemOpt{ID: id, Value: questReward.U16(i, 2)})
		}
	}
	return
}

// QuestExp – zkušenosti za úkol.
func (world *World) QuestExp(q int) int { return world.qinfo().U16(q, 10) }

// QUESTSYSTEM_ApplyReward – vyplatí odměnu za úkol.
func (world *World) QUESTSYSTEM_ApplyReward(q int) {
	table := world.qinfo()
	if typ := table.U8(q, 12); typ == 1 || typ == 2 {
		questComplete := world.Res.Game.T("QUESTCOMPLETE")
		f, n := world.questReqs(q)
		for i := f; i < f+n; i++ {
			id, cnt := questComplete.U16(i, 0), questComplete.U16(i, 2)
			if world.ITEMSYSTEM_IsQuestItem(id) {
				cnt = world.INVEN_GetItemCount(id)
			}
			world.INVEN_RemoveItemData(id, min(cnt, world.INVEN_GetItemCount(id)))
		}
	}
	world.Stats.Quests++
	if exp := table.U16(q, 10); exp > 0 { // PARTY_AddFixedExp: celá živá družina
		for _, member := range world.PartyMembers() {
			if member.Alive() && member.CHAR_AddExperience(exp) > 0 && member == world.PLAYER_pMainPlayer {
				world.Say(fmt.Sprintf("Level up! Level %d", member.Level))
			}
		}
	}
	money, items := world.QuestRewards(q)
	world.Inventory.Money += money
	for _, r := range items {
		world.INVEN_SaveItemData(r.ID, r.Value)
	}
	world.SOUNDSYSTEM_Play(3)
}

// QUESTSYSTEM_OnEvent – 0 získaný předmět, 1 zabitá příšera, 2 rozhovor s NPC, 3 ztracený předmět.
func (world *World) QUESTSYSTEM_OnEvent(kind, id, x, y int) {
	questComplete := world.Res.Game.T("QUESTCOMPLETE")
	for _, progress := range append([]*QuestProg(nil), world.QUESTSYSTEM_pPool...) {
		q := progress.ID
		st := world.QUESTSYSTEM_GetState(q)
		typ := world.questType(q)
		f, n := world.questReqs(q)
		changed := false
		for k := 0; k < n; k++ {
			i := f + k
			rid, need := questComplete.U16(i, 0), questComplete.U16(i, 2)
			switch {
			case kind == 0 && st == QuestActive && typ == 1 && rid == id:
				world.questMsg(fmt.Sprintf("%s: %d/%d", world.ITEMSYSTEM_GetSimpleNameEx(&Item{ID: id}), min(world.INVEN_GetItemCount(id), need), need))
				changed = true
			case kind == 1 && st == QuestActive && typ == 4 && rid == id && k < 4 && progress.Count[k] < need:
				progress.Count[k]++
				if world.questVisible(q) {
					world.questMsg(fmt.Sprintf("%s: %d/%d", res.CleanText(world.Res.Text.Get(world.Res.Game.T("MONDATA").U16(id, 0))), progress.Count[k], need))
				}
				changed = true
			case kind == 1 && st == QuestActive && typ == 1 && world.INVEN_GetItemCount(rid) < need:
				// QUESTDROP: příšera upustí předmět pro úkol
				if rate := world.MONSYSTEM_GetQuestItemDropRate(id, rid); rate > 0 && MATH_GetRandom(0, 99) < rate {
					if item := world.ITEMSYSTEM_CreateItem(rid); item != nil {
						world.MAPITEMSYSTEM_Add(item, x, y)
					}
				}
			case kind == 2 && st == QuestActive && typ == 3 && rid == id && k < 4 && progress.Count[k] < need:
				progress.Count[k]++
				world.questMsg(fmt.Sprintf("%s: %d/%d", res.CleanText(world.Res.Text.Get(world.Res.Game.T("NPCINFO").U16(id, 0))), progress.Count[k], need))
				changed = true
			case kind == 3 && st == QuestReady && typ == 1 && rid == id && world.INVEN_GetItemCount(id) < need:
				world.QUESTSYSTEM_ChangeQuestState(q, QuestActive)
			}
		}
		if changed && world.QUESTSYSTEM_GetState(q) == QuestActive && world.QUESTSYSTEM_IsComplete(q) {
			world.QUESTSYSTEM_ChangeQuestState(q, QuestReady)
			world.EVTSYSTEM_DoCheckAllEvent(TrigCheck)
		}
	}
}

func (world *World) questMsg(s string) {
	if world.OnQuestMsg != nil {
		world.OnQuestMsg(s)
	}
}

// QUESTSYSTEM_OnEventQuest – QUESTSYSTEM_OnEvent(2, úkol, NPC): jen u daného úkolu typu 3 se započítá
// požadavek s tímto NPC (úloha 4 nabídky NPC, QUESTOBJECTCHANGE).
func (world *World) QUESTSYSTEM_OnEventQuest(q, npc int) {
	progress := world.QUESTSYSTEM_Find(q)
	if progress == nil || world.QUESTSYSTEM_GetState(q) != QuestActive || world.questType(q) != 3 {
		return
	}
	questComplete := world.Res.Game.T("QUESTCOMPLETE")
	f, n := world.questReqs(q)
	for k := 0; k < n && k < 4; k++ {
		rid, need := questComplete.U16(f+k, 0), questComplete.U16(f+k, 2)
		if rid != npc || progress.Count[k] >= need {
			continue
		}
		progress.Count[k]++
		if world.qinfo().U8(q, 13)&8 == 0 {
			world.questMsg(fmt.Sprintf("%s: %d/%d", res.CleanText(world.Res.Text.Get(world.Res.Game.T("NPCINFO").U16(npc, 0))), progress.Count[k], need))
		}
		if world.QUESTSYSTEM_IsComplete(q) {
			world.QUESTSYSTEM_ChangeQuestState(q, QuestReady)
			world.EVTSYSTEM_DoCheckAllEvent(TrigCheck)
		}
		return
	}
}

// QUESTSYSTEM_GetUseItemCompleteIndex – řádek QUESTCOMPLETE rozpracovaného úkolu typu 3 s tímto NPC,
// který ještě není splněný, jinak −2.
func (world *World) QUESTSYSTEM_GetUseItemCompleteIndex(progress *QuestProg, npc int) int {
	q := progress.ID
	if world.QUESTSYSTEM_GetState(q) != QuestActive || world.questType(q) != 3 {
		return -2
	}
	questComplete := world.Res.Game.T("QUESTCOMPLETE")
	f, n := world.questReqs(q)
	for k := 0; k < n; k++ {
		if questComplete.U16(f+k, 0) != npc {
			continue
		}
		have := 0
		if k <= 3 {
			have = progress.Count[k]
		}
		if have < questComplete.U16(f+k, 2) {
			return f + k
		}
	}
	return -2
}

// QUESTSYSTEM_GetObjectChangeIndex – řádek QUESTOBJECTCHANGE (11 B: u16 úkol, u16 příšera (0xffff = žádná),
// u16 NPC, u8 příznaky (bit0 NPC po použití zmizí), u16 text bubliny při proměně, u16 hláška po použití), −2 = není.
func (world *World) QUESTSYSTEM_GetObjectChangeIndex(q, npc int) int {
	questObjectChange := world.Res.Game.T("QUESTOBJECTCHANGE")
	for i := 0; i < questObjectChange.Count; i++ {
		if questObjectChange.U16(i, 0) == q && questObjectChange.U16(i, 4) == npc {
			return i
		}
	}
	return -2
}

// QUESTSYSTEM_CheckQuestObjectChange – z CHAR_AddLife, když příšeře klesne život pod 30 %: u rozpracovaného
// úkolu typu 3 se promění v NPC z QUESTOBJECTCHANGE (CHARSYSTEM_Change), nad ním bublina (+7) a jde
// „chytit“ v nabídce NPC. Vrací true, když se příšera proměnila.
func (world *World) QUESTSYSTEM_CheckQuestObjectChange(monster *Char) bool {
	if monster == nil || monster.Kind != KindMonster {
		return false
	}
	questObjectChange := world.Res.Game.T("QUESTOBJECTCHANGE")
	for _, progress := range world.QUESTSYSTEM_pPool {
		q := progress.ID
		if world.questType(q) != 3 || world.QUESTSYSTEM_GetState(q) != QuestActive {
			continue
		}
		for i := 0; i < questObjectChange.Count; i++ {
			if questObjectChange.U16(i, 0) != q || questObjectChange.U16(i, 2) != monster.Data {
				continue
			}
			npc := questObjectChange.U16(i, 4)
			if world.QUESTSYSTEM_GetUseItemCompleteIndex(progress, npc) < 0 {
				return false
			}
			changed := world.CHARSYSTEM_Change(monster, npc)
			if changed == nil {
				return false
			}
			if s := world.Res.Text.Get(questObjectChange.U16(i, 7)); s != "" {
				world.Bubbles = append(world.Bubbles, &Bubble{C: changed, Text: s, TTL: 30})
			}
			return true
		}
	}
	return false
}

// QUESTSYSTEM_MakeGen – po přijetí úkolu (druh 1 nebo 4) vytvoří na této mapě jeho generátory
// předmětů a příšer (QUESTGEN).
func (world *World) QUESTSYSTEM_MakeGen(q int) {
	if world.Map == nil {
		return
	}
	if t := world.questType(q); t != 1 && t != 4 {
		return
	}
	questGen := world.Res.Game.T("QUESTGEN")
	for i := 0; i < questGen.Count; i++ {
		if questGen.U16(i, 0) == q && questGen.U16(i, 5) == world.MAP_nID {
			world.GENSYSTEM_AddQuest(i)
		}
	}
}

// QUESTSYSTEM_LoadGenInfo – při načtení mapy vytvoří generátory všech běžících úkolů na této mapě.
func (world *World) QUESTSYSTEM_LoadGenInfo() {
	questGen := world.Res.Game.T("QUESTGEN")
	for i := 0; i < questGen.Count; i++ {
		if questGen.U16(i, 5) == world.MAP_nID && world.QUESTSYSTEM_GetState(questGen.U16(i, 0)) == QuestActive {
			world.GENSYSTEM_AddQuest(i)
		}
	}
}

// QUESTSYSTEM_GetNextQuest – další úkol, který NPC nabízí.
func (world *World) QUESTSYSTEM_GetNextQuest(q, state, npc int) int {
	questLink := world.Res.Game.T("QUESTLINK")
	for i := 0; i < questLink.Count; i++ {
		if questLink.U16(i, 2) == q && state >= questLink.U8(i, 4) {
			n := questLink.U16(i, 0)
			if world.qinfo().S16(n, 4) == npc && world.QUESTSYSTEM_IsReadyToBegin(n) {
				return n
			}
		}
	}
	return -1
}

// ActiveQuests – deník: rozpracované úkoly (bez skrytých úkolů prologu).
func (world *World) ActiveQuests() []int {
	var out []int
	for _, progress := range world.QUESTSYSTEM_pPool {
		if world.questVisible(progress.ID) {
			out = append(out, progress.ID)
		}
	}
	return out
}

// QuestOfItem – rozběhnutý úkol, ke kterému úkolový předmět patří (požadavek QUESTCOMPLETE u sběru
// a doručení, nebo výbava QUESTPREPARE); −1 = žádný.
func (world *World) QuestOfItem(id int) int {
	if !world.ITEMSYSTEM_IsQuestItem(id) {
		return -1
	}
	table := world.qinfo()
	questComplete, questPrepare := world.Res.Game.T("QUESTCOMPLETE"), world.Res.Game.T("QUESTPREPARE")
	for _, q := range world.ActiveQuests() {
		if typ := world.questType(q); typ == 1 || typ == 2 {
			f, n := world.questReqs(q)
			for i := f; i < f+n; i++ {
				if questComplete.U16(i, 0) == id {
					return q
				}
			}
		}
		f := table.U16(q, 29)
		for i := f; i < f+table.U8(q, 31); i++ {
			if questPrepare.U16(i, 0) == id {
				return q
			}
		}
	}
	return -1
}

// SavedQuest – rozpracovaný úkol (QUESTSYSTEM_pPool).
type SavedQuest struct {
	ID    int   `json:"id"`
	Count []int `json:"n,omitempty"`
}

// obtainedName – název získaného předmětu (s počtem) nebo částky.
func (world *World) obtainedName(id, n int) string {
	if id == ItemMoney {
		return MONEY_Text(n)
	}
	name := world.ITEMSYSTEM_GetSimpleNameEx(world.ITEMSYSTEM_CreateItem(id))
	if n > 1 {
		name = fmt.Sprintf("%s ×%d", name, n)
	}
	return name
}
