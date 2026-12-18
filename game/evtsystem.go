package game

import (
	"fmt"
	"image/color"
	"log"
	"slices"
	"strings"

	"inotia3/res"
)

// Události – EVTSYSTEM_*.
//
// EVTINFO (8 B): +0 u16 první podmínka (EVTCOND), +2 u8 počet podmínek, +3 u16 první příkaz (EVENTDATA),
// +5 u16 počet příkazů, +7 příznaky (bit0 nelze přeskočit, bit1 nezastavovat boj, bit2 opakovatelná,
// bit3 nezobrazovat značku u NPC).
// EVTCOND (6 B): +0 typ, +1 parametr, +2 u32 hodnota.
// EVENTDATA (10 B): +0 příkaz, +1 druh objektu (0 hrdina, 1 příšera, 2 NPC), +2 u16 ID, +4 u32 parametr, +8 u16 text.
// EVTCMD (1 B na příkaz): bit1 = při přeskakování se provede okamžitě (bit0 = 1) nebo vynechá (bit0 = 0).

// Spouštěče (argument EVTSYSTEM_CheckAllEvent).
const (
	TrigTalk   = 1 // rozhovor s NPC (GAMESTATE_PressKeyPlay)
	TrigCheck  = 2 // pohyb hráče, změna úkolu
	TrigHP     = 4 // HP postavy kleslo pod 30 % (CHAR_AddLife)
	TrigDie    = 6 // smrt postavy (CHARSYSTEM_Die)
	TrigChoice = 7 // volba v dialogu (GAMESTATE_PressKeyChoice)
)

// Druhy objektů v událostech.
const (
	ObjHero    = 0
	ObjMonster = 1
	ObjNPC     = 2
)

const maxEvtBuf = 8 // EVTSYSTEM_AddDataBuf

// výsledek zpracování příkazu v jednom ticku
const (
	evDone   = iota // hotovo, odebrat
	evCont          // pokračovat v dalším ticku
	evFinish        // příští tick dokončit (větev s počítadlem −1)
)

// Dialog – okno s mluvčím a portrétem (příkaz 2, EVTSYSTEM_DrawDialog).
type Dialog struct {
	Speaker *Char
	Name    string
	Expr    int // výraz tváře (PORTRAIT +8..+10)
	Pages   []string
	Page    int
	Shown   int // počet zobrazených znaků aktuální stránky (psací stroj)
	ticks   int
	Talk    bool // obyčejný rozhovor mimo událost (NPCDESC)
}

// Full – je aktuální stránka celá vypsaná.
func (dialog *Dialog) Full() bool { return dialog.Shown >= len([]rune(dialog.Pages[dialog.Page])) }

// Narration – text uprostřed obrazovky (příkaz 45, EVTSYSTEM_DrawTellCenter).
type Narration struct {
	Text  string
	Alpha int // 0–100
}

// Bubble – bublina nad postavou (INSTANTMSGSYSTEM typ 2).
type Bubble struct {
	C    *Char
	Text string
	TTL  int
}

// ChoiceBox – volba (CHOICE: +0 otázka, +2..+8 až 4 možnosti).
type ChoiceBox struct {
	ID       int
	Question string
	Options  []string
	Focus    int
}

// TextObj – plovoucí text příběhu (příkaz 72, TextInfo v EventObjectSystem): text šířky 200 px
// v buňce mřížky 5×5 obrazovky, Life snímků, prvních a posledních 10 snímků prolínání.
type TextObj struct {
	Text  string
	X, Y  int // buňka mřížky (sloupec, řádek 0–4)
	Age   int
	Life  int
	White bool // barva textu (o: 0 černá, 1 bílá)
}

// PortraitObj – portrét bez dialogu (příkaz 71, PortraitInfo): dole vlevo, nebo zrcadlově vpravo.
type PortraitObj struct {
	Portrait int
	Left     bool
	Age      int
	Life     int
}

// EventObject_Alpha – průhlednost 0–100 podle stáří (náběh a doběh 10 snímků).
func EventObject_Alpha(age, life int) int {
	if age <= 9 {
		return 10 * age
	}
	if age >= life-9 {
		return 10 * (life - age)
	}
	return 100
}

// EventObjectSystem_Process – posune stáří portrétů a textů; dožilé zmizí (nejvýše 7 objektů).
func (world *World) EventObjectSystem_Process() {
	events := world.Events
	tk := events.TextObjs[:0]
	for _, textObj := range events.TextObjs {
		if textObj.Age++; textObj.Age < textObj.Life {
			tk = append(tk, textObj)
		}
	}
	events.TextObjs = tk
	pk := events.Portraits[:0]
	for _, portrait := range events.Portraits {
		if portrait.Age++; portrait.Age < portrait.Life {
			pk = append(pk, portrait)
		}
	}
	events.Portraits = pk
}

// EventObjectSystem_Count – počet objektů (EventObject_nCount, max. 7).
func (events *EventSys) EventObjectSystem_Count() int {
	return len(events.TextObjs) + len(events.Portraits)
}

type evEntry struct {
	rec   int
	frame int
}

// EventSys – stav systému událostí.
type EventSys struct {
	cmdRunning bool // právě běží příkaz události (výpis důvodu změn družiny)
	cmdNow     int
	State      []byte          // EVTSYSTEM_pEventState (bit na událost)
	Quest      []byte          // QUESTSYSTEM_pState (0 nic, 1 přijatý, 2 splněný, 3 odevzdaný)
	CharLoc    []CharLoc       // CHARLOCSYSTEM
	NameHide   map[[2]int]bool // NAMEHIDESYSTEM
	Trash      [][3]int        // MAPTRASHSYSTEM: mapa, druh, ID postavy, která se na mapě nevytvoří
	EventBGM   int             // EVTSYSTEM_nEventBGM (−1 = hudba mapy)

	Cur      int     // běžící událost (−1 = žádná)
	detached *Char   // postava, kterou příkaz 55 odpojil od ovládání (odstraní ji příkaz 49)
	borrowed []*Char // společníci ze seznamu, které si událost vypůjčila (po konci se vrátí do seznamu)
	idx      int
	end      int
	buf      []*evEntry
	skip     bool
	pending  int

	FillColor color.NRGBA // EVTSYSTEM_nFillColor
	FillTrans int         // 100 = bez výplně
	Tint      *color.NRGBA

	Dialog    *Dialog
	Narr      *Narration
	Choice    *ChoiceBox
	Popup     string // POPUPMSG (čeká na potvrzení)
	TextObjs  []*TextObj
	Portraits []*PortraitObj
	ChoiceID  int // CHOICE_nID
	objType   int // EVTSYSTEM_nObjectType
	objID     int // EVTSYSTEM_nObjectID
	pObject   *Char
	nearNPC   *Char
	scrollDir int // EVTSYSTEM_FocusInfo (−1 = stojí)
	quake     int
	EndText   string // příkaz 75: závěrečný text
	QuestDlg  *QuestDialog
	NPCBox    *NPCBox
	NPCFunc   *NPCFuncReq
}

func newEventSys(resources *res.Res) *EventSys {
	events := &EventSys{
		State:    make([]byte, (resources.Game.T("EVTINFO").Count+7)/8),
		Quest:    make([]byte, resources.Game.T("QUESTINFO").Count),
		NameHide: map[[2]int]bool{},
		EventBGM: -1, Cur: -1, pending: -1, FillTrans: 100, ChoiceID: -1, scrollDir: -1,
	}
	return events
}

// EVTSYSTEM_GetEventState – je událost odehraná?
func (world *World) EVTSYSTEM_GetEventState(i int) bool {
	events := world.Events
	if i < 0 || i/8 >= len(events.State) {
		return false
	}
	return events.State[i/8]>>(uint(i)&7)&1 != 0
}

// EVTSYSTEM_SetEventState – označí událost jako odehranou / neodehranou.
func (world *World) EVTSYSTEM_SetEventState(i int, on bool) {
	events := world.Events
	if i < 0 || i/8 >= len(events.State) {
		return
	}
	if on {
		events.State[i/8] |= 1 << (uint(i) & 7)
	} else {
		events.State[i/8] &^= 1 << (uint(i) & 7)
	}
}

func (world *World) evinfo() *res.Table { return world.Res.Game.T("EVTINFO") }

// EVTSYSTEM_IsActive – běží událost (GAMESTATE 13), čeká volba nebo vyskakovací zpráva.
func (world *World) EVTSYSTEM_IsActive() bool {
	events := world.Events
	return events.Cur >= 0 || events.Choice != nil || events.Popup != "" || (events.Dialog != nil && events.Dialog.Talk) || events.pending >= 0 ||
		events.QuestDlg != nil || events.NPCBox != nil
}

// EVTSYSTEM_CheckCondition – platí podmínka události (EVTCOND)?
func (world *World) EVTSYSTEM_CheckCondition(e, trig int) bool {
	effectInfo, evtCond := world.evinfo(), world.Res.Game.T("EVTCOND")
	n := effectInfo.U8(e, 2)
	if n == 0 {
		return false
	}
	first := effectInfo.U16(e, 0)
	player := world.PLAYER_pActivePlayer
	for i := first; i < first+n; i++ {
		typ, par, v := evtCond.U8(i, 0), evtCond.U8(i, 1), evtCond.U32(i, 2)
		switch typ {
		case 0: // hráč v oblasti mapy (dlaždice 16 px)
			if world.MAP_nID != par || player == nil {
				return false
			}
			tx, ty := player.X>>4, player.Y>>4
			if tx < v>>24 || tx > v>>8&0xff || ty < v>>16&0xff || ty > v&0xff {
				return false
			}
		case 1: // stav jiné události
			if world.EVTSYSTEM_GetEventState(v) != (par != 0) {
				return false
			}
		case 2: // stav úkolu: maska povolených stavů
			if par>>uint(world.QUESTSYSTEM_GetState(v))&1 == 0 {
				return false
			}
		case 3: // rozhovor s NPC
			if trig != TrigTalk || par != ObjNPC {
				return false
			}
			if npc := world.Events.nearNPC; npc != nil && npc.Data != v {
				return false
			}
		case 4: // smrt postavy (vrací rovnou výsledek)
			if trig != TrigDie {
				return false
			}
			return world.Events.objType == par && world.Events.objID == v
		case 6: // HP postavy pod 30 %
			if trig != TrigHP || world.Events.pObject == nil || world.Events.pObject.Kind != par {
				return false
			}
			if par != 0 && world.Events.pObject.Data != v {
				return false
			}
		case 7: // úkol u NPC (NPCTASK typ 3)
			if trig != 5 {
				return false
			}
		case 8: // volba v dialogu
			if trig != TrigChoice || world.Events.Choice == nil || world.Events.Choice.Focus != par || world.Events.Choice.ID != v {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// EVTSYSTEM_CheckAllEvent – první nesplněná událost, jejíž podmínky platí (−1 = žádná).
func (world *World) EVTSYSTEM_CheckAllEvent(trig int) int {
	n := world.evinfo().Count
	for i := 0; i < n; i++ {
		if !world.EVTSYSTEM_GetEventState(i) && world.EVTSYSTEM_CheckCondition(i, trig) {
			return i
		}
	}
	return -1
}

// EVTSYSTEM_DoCheckAllEvent – najde a spustí událost.
func (world *World) EVTSYSTEM_DoCheckAllEvent(trig int) int {
	if world.Events.Cur >= 0 {
		return -1
	}
	e := world.EVTSYSTEM_CheckAllEvent(trig)
	if e >= 0 {
		world.EVTSYSTEM_SetReady(e)
	}
	return e
}

// EVTSYSTEM_GetTalkEvent – událost, která čeká na rozhovor s NPC (pro značku „!“).
func (world *World) EVTSYSTEM_GetTalkEvent(npc int) int {
	effectInfo, evtCond := world.evinfo(), world.Res.Game.T("EVTCOND")
	for e := 0; e < effectInfo.Count; e++ {
		if world.EVTSYSTEM_GetEventState(e) || effectInfo.U8(e, 7)&8 != 0 {
			continue
		}
		ok, has := true, false
		first := effectInfo.U16(e, 0)
		for i := first; i < first+effectInfo.U8(e, 2) && ok; i++ {
			typ, par, v := evtCond.U8(i, 0), evtCond.U8(i, 1), evtCond.U32(i, 2)
			switch typ {
			case 2:
				ok = par>>uint(world.QUESTSYSTEM_GetState(v))&1 != 0
			case 3:
				has = true
				ok = v == npc && par == ObjNPC
			case 1:
				ok = world.EVTSYSTEM_GetEventState(v) == (par != 0)
			default:
				ok = false
			}
		}
		if ok && has {
			return e
		}
	}
	return -1
}

// EVTSYSTEM_SetReady – připraví událost ke spuštění a načte její příkazy.
func (world *World) EVTSYSTEM_SetReady(e int) {
	effectInfo := world.evinfo()
	if e < 0 || e >= effectInfo.Count {
		return
	}
	events := world.Events
	events.Cur, events.pending = e, -1
	events.EventBGM = -1 // EVTSYSTEM_LoadEvent: hudba události platí jen do další události
	events.idx = effectInfo.U16(e, 3)
	events.end = events.idx + effectInfo.U16(e, 5)
	events.buf = events.buf[:0]
	events.skip = false
	events.FillTrans = 100
	events.scrollDir = -1
	events.Dialog, events.Narr = nil, nil
	// EVTSYSTEM_SetState(1): zastavit boj, postavy do stoje
	keep := effectInfo.U8(e, 7)&2 != 0
	for _, character := range world.CHARSYSTEM_pPool {
		character.path = nil
		if !keep && !character.combat.dead && !character.combat.attacking {
			character.combat.target = nil
			character.combat.pendingSkill = -1
			if character.Action == ActWalk {
				character.Action, character.Frame = ActStand, 0
			}
		}
	}
	if player := world.PLAYER_pActivePlayer; player != nil && !keep && !player.Alive() {
		world.Revive()
	}
	world.camChar = nil
	if player := world.PLAYER_pActivePlayer; player != nil {
		world.MAP_SetFocus(player.X, player.Y)
	}
}

// EVTSYSTEM_UnloadEvent – ukončí běžící událost.
func (world *World) EVTSYSTEM_UnloadEvent() {
	events := world.Events
	e := events.Cur
	if e >= 0 && world.evinfo().U8(e, 7)&4 == 0 {
		world.EVTSYSTEM_SetEventState(e, true)
	}
	events.Cur = -1
	events.buf = events.buf[:0]
	events.Dialog, events.Narr = nil, nil
	events.FillTrans = 100
	events.skip = false
	events.scrollDir = -1
	events.TextObjs, events.Portraits = nil, nil
	for _, character := range world.CHARSYSTEM_pPool {
		character.path = nil
		if character.situation == sitAppear {
			character.situation = 0
		}
	}
	// vypůjčení společníci ze seznamu, které událost nepřidala do družiny, z mapy zmizí
	for _, character := range events.borrowed {
		if !world.inParty(character) && character != world.PLAYER_pActivePlayer {
			world.CHARSYSTEM_Remove(character)
			character.hidden = false
		}
	}
	events.borrowed = nil
	world.camChar = world.PLAYER_pActivePlayer
	if player := world.PLAYER_pActivePlayer; player != nil {
		world.MAP_SetFocus(player.X, player.Y)
	}
	// volba po skončení události (GAMESTATE_EnterChoice)
	if events.ChoiceID >= 0 {
		world.openChoice(events.ChoiceID)
		events.ChoiceID = -1
		return
	}
	// navazující události (další pohyb by je stejně spustil)
	world.EVTSYSTEM_DoCheckAllEvent(TrigCheck)
}

func (world *World) openChoice(id int) {
	choice := world.Res.Game.T("CHOICE")
	if id < 0 || id >= choice.Count {
		return
	}
	cb := &ChoiceBox{ID: id, Question: world.Res.Text.Get(choice.U16(id, 0))}
	for k := 0; k < 4; k++ {
		s := world.Res.Text.Get(choice.U16(id, 2+2*k))
		if s == "" {
			break
		}
		cb.Options = append(cb.Options, s)
	}
	world.Events.Choice = cb
}

// ChoiceMove – posun výběru ve volbě.
func (world *World) ChoiceMove(d int) {
	if choice := world.Events.Choice; choice != nil && len(choice.Options) > 0 {
		choice.Focus = (choice.Focus + d + len(choice.Options)) % len(choice.Options)
	}
}

// EVTSYSTEM_PressKey – potvrzovací klávesa během události (EVTSYSTEM_PressKey).
func (world *World) EVTSYSTEM_PressKey() {
	events := world.Events
	if events.Popup != "" {
		events.Popup = ""
		return
	}
	if dialog := events.Dialog; dialog != nil {
		if !dialog.Full() {
			dialog.Shown = len([]rune(dialog.Pages[dialog.Page]))
			return
		}
		if dialog.ticks < 4 {
			return
		}
		if dialog.Page+1 < len(dialog.Pages) {
			dialog.Page++
			dialog.Shown, dialog.ticks = 0, 0
			return
		}
		if dialog.Talk {
			events.Dialog = nil
			return
		}
		dialog.Page = -1 // dokončeno, příkaz se v dalším ticku ukončí
		return
	}
	if events.Narr != nil {
		for _, entry := range events.buf {
			if world.Res.Game.T("EVENTDATA").U8(entry.rec, 0) == 45 {
				if entry.frame > 5 {
					entry.frame = -2
				} else {
					entry.frame = 6
				}
			}
		}
	}
}

// EVTSYSTEM_Skip – přeskočení události (KEYSET 0x58): příkazy s EVTCMD bit1 se provedou hned.
func (world *World) EVTSYSTEM_Skip() bool {
	events := world.Events
	if events.Cur < 0 || events.skip || world.evinfo().U8(events.Cur, 7)&1 != 0 {
		return false
	}
	events.skip = true
	events.Dialog, events.Narr = nil, nil
	return true
}

// CanSkip – lze aktuální událost přeskočit.
func (world *World) CanSkip() bool {
	events := world.Events
	return events.Cur >= 0 && !events.skip && world.evinfo().U8(events.Cur, 7)&1 == 0
}

// EVTSYSTEM_Process – jeden tick běžící události.
func (world *World) EVTSYSTEM_Process() {
	events := world.Events
	world.EventObjectSystem_Process()
	if events.pending >= 0 && events.Cur < 0 {
		world.EVTSYSTEM_SetReady(events.pending)
	}
	if dialog := events.Dialog; events.Cur < 0 && dialog != nil && dialog.Talk && dialog.Page >= 0 {
		dialog.ticks++ // rozhovor mimo událost: psací stroj a prodleva jako u příkazu 2
		dialog.Shown += 2
	}
	if events.Cur < 0 || events.Popup != "" {
		return
	}
	// posouvání pohledu (příkaz 73)
	if events.scrollDir >= 0 {
		fx, fy := world.MAP_nFocusX, world.MAP_nFocusY
		x, y := dirStep(fx, fy, events.scrollDir, 1)
		world.MAP_SetFocus(x, y)
		if world.MAP_nFocusX == fx && world.MAP_nFocusY == fy {
			events.scrollDir = -1
		}
	}
	world.MAP_MoveFocus()
	// přeskakování: zpracuje celou událost naráz (kromě míst, kde je potřeba volba)
	for guard := 0; guard < 4000; guard++ {
		if len(events.buf) == 0 {
			eventData := world.Res.Game.T("EVENTDATA")
			if events.idx >= events.end {
				world.EVTSYSTEM_UnloadEvent()
				return
			}
			par := false
			for events.idx < events.end {
				c := eventData.U8(events.idx, 0)
				switch c {
				case 19:
					par = true
				case 20:
					par = false
				default:
					if len(events.buf) < maxEvtBuf {
						events.buf = append(events.buf, &evEntry{rec: events.idx})
					}
				}
				events.idx++
				if !par {
					break
				}
			}
			if len(events.buf) == 0 {
				continue
			}
		}
		cur := events.Cur
		keep := events.buf[:0]
		for _, entry := range events.buf {
			r := world.EVTSYSTEM_ProcessCommand(entry)
			if events.Cur != cur {
				return // skok na jinou událost nebo konec
			}
			switch r {
			case evCont:
				entry.frame++
				keep = append(keep, entry)
			case evFinish:
				entry.frame = -1
				keep = append(keep, entry)
			}
		}
		events.buf = keep
		if !events.skip || events.Popup != "" {
			return
		}
	}
}

// evProduce – CHARSYSTEM_Produce.
func (world *World) evProduce(o, id int) *Char {
	var character *Char
	switch o {
	case ObjHero:
		return world.PLAYER_pMainPlayer
	case ObjMonster:
		if id < 0 || id >= world.Res.Game.T("MONDATA").Count {
			return nil
		}
		character = world.NewMonster(id)
	case ObjNPC:
		if id < 0 || id >= world.Res.Game.T("NPCINFO").Count {
			return nil
		}
		character = world.NewNPC(id)
	default:
		return nil
	}
	character.event = true
	return character
}

// EVTSYSTEM_FindCharacter – najde, nebo vytvoří (neumístěnou) postavu.
func (world *World) EVTSYSTEM_FindCharacter(o, id int) *Char {
	if character := world.CHARSYSTEM_Find(o, id); character != nil {
		return character
	}
	if o == ObjNPC {
		// člen družiny, kterého událost už z mapy odstranila (příkaz 40) – stále je to on, ne nová kopie
		for _, character := range world.PARTY_pChar {
			if character.Kind == KindNPC && character.Data == id {
				return character
			}
		}
		// jednou hraný společník mimo družinu (odpojený událostí, odstraněný z mapy…) – pořád on, nikdy kopie
		if character := world.awayCompanion(id); character != nil {
			character.hidden = true
			if player := world.PLAYER_pActivePlayer; player != nil {
				character.X, character.Y, character.PX, character.PY = player.X, player.Y, player.X, player.Y
			}
			world.CHARSYSTEM_Add(character)
			return character
		}
		// společník čekající v seznamu (Mercenary Manager): událost si ho vypůjčí a po jejím konci
		// se vrátí do seznamu (družina zůstane, jak byla)
		for _, character := range world.Roster {
			if character.Data == id && !character.merc {
				character.hidden = true
				if player := world.PLAYER_pActivePlayer; player != nil {
					character.X, character.Y, character.PX, character.PY = player.X, player.Y, player.X, player.Y
				}
				world.CHARSYSTEM_Add(character)
				world.Events.borrowed = append(world.Events.borrowed, character)
				return character
			}
		}
	}
	character := world.evProduce(o, id)
	if character != nil {
		character.hidden = true
		if player := world.PLAYER_pActivePlayer; player != nil {
			character.X, character.Y, character.PX, character.PY = player.X, player.Y, player.X, player.Y
		}
		world.CHARSYSTEM_Add(character)
	}
	return character
}

// EVTSYSTEM_FindCharacterSure – neumístěná nebo mrtvá postava se oživí u hlavní postavy.
func (world *World) EVTSYSTEM_FindCharacterSure(o, id int) *Char {
	character := world.EVTSYSTEM_FindCharacter(o, id)
	if character == nil {
		return nil
	}
	if character.hidden || character.combat.dead || (character.Kind != KindNPC && character.HP <= 0) {
		world.reviveChar(character)
	}
	world.CHARSYSTEM_Add(character)
	return character
}

func (world *World) reviveChar(character *Char) {
	if character.hidden {
		if player := world.PLAYER_pActivePlayer; player != nil && player != character {
			character.X, character.Y, character.PX, character.PY = player.X, player.Y, player.X, player.Y
		}
	}
	character.hidden = false
	character.combat = combatState{pendingSkill: -1, skill: -1}
	character.HP, character.MP = max(character.CHAR_GetAttr(AttrMaxHP), 1), character.CHAR_GetAttr(AttrMaxMP)
	character.Action, character.Frame = ActStand, 0
}

// placeChar – umístění postavy na dlaždici (příkazy 0, 26, 41, 42, 43, 69).
func (world *World) placeChar(character *Char, p int, appear bool) {
	character.X, character.Y = tilePos(p)
	character.PX, character.PY = character.X, character.Y
	character.Dir = DirDown
	character.Action, character.Frame = ActStand, 0
	character.hidden = false
	character.path = nil
	if appear {
		character.situation, character.sitTicks = sitAppear, 0
	} else {
		character.situation = 0
	}
	world.CHARSYSTEM_Add(character)
}

// SplitPages – text události rozdělený na stránky (&P); &N = nový řádek.
func SplitPages(s string) []string {
	s = strings.ReplaceAll(s, "&S", "")
	pages := strings.Split(s, "&P")
	for i := range pages {
		pages[i] = strings.ReplaceAll(pages[i], "&N", "\n")
	}
	return pages
}

// Index – právě prováděný záznam EVENTDATA (autoshot).
func (events *EventSys) Index() int { return events.idx }

// EVTSYSTEM_ProcessCommand – jeden příkaz EVENTDATA v jednom ticku (velký switch v EVTSYSTEM_Process).
func (world *World) EVTSYSTEM_ProcessCommand(entry *evEntry) int {
	events := world.Events
	eventData := world.Res.Game.T("EVENTDATA")
	rec := entry.rec
	cmd, o, id := eventData.U8(rec, 0), eventData.U8(rec, 1), eventData.U16(rec, 2)
	p := eventData.U32(rec, 4)
	p16 := p & 0xffff
	text := world.Res.Text.Get(eventData.U16(rec, 8))
	f := entry.frame
	events.cmdRunning, events.cmdNow = true, cmd
	defer func() { events.cmdRunning = false }()
	if events.skip {
		fl := world.Res.Game.T("EVTCMD").U8(cmd, 0)
		if fl&2 != 0 {
			if fl&1 == 0 {
				return evDone
			}
			f = -1
		}
	}
	switch cmd {
	case 0, 26, 41, 42, 43, 69: // umístit postavu (26, 42 = vytvořit novou)
		var character *Char
		switch cmd {
		case 69:
			character = world.PLAYER_pActivePlayer
		case 26, 42:
			character = world.evProduce(o, id)
		default:
			character = world.EVTSYSTEM_FindCharacterSure(o, id)
		}
		if character == nil {
			return evDone
		}
		world.placeChar(character, p16, !events.skip && (cmd == 0 || cmd == 26))
		return evDone

	case 1: // směr
		if character := world.EVTSYSTEM_FindCharacter(o, id); character != nil {
			character.Dir = p16 & 3
		}
		return evDone

	case 2: // řeč s portrétem
		if f == -1 {
			events.Dialog = nil
			return evDone
		}
		if f == 0 {
			character := world.CHARSYSTEM_Find(o, id)
			events.Dialog = &Dialog{Speaker: character, Name: world.CHAR_GetName(character), Expr: p16, Pages: SplitPages(text)}
			if character == nil && o == ObjHero {
				events.Dialog.Speaker, events.Dialog.Name = world.PLAYER_pMainPlayer, world.HeroName
			}
			return evCont
		}
		dialog := events.Dialog
		if dialog == nil || dialog.Page < 0 {
			events.Dialog = nil
			return evDone
		}
		dialog.ticks++
		dialog.Shown += 2
		return evCont

	case 3, 27, 48: // chůze na místo (48 = nejdřív k hlavní postavě)
		character := world.EVTSYSTEM_FindCharacterSure(o, id)
		if character == nil {
			return evDone
		}
		x, y := tilePos(p16)
		if f == -1 {
			character.path = nil
			character.X, character.Y = x, y
			character.Action, character.Frame = ActStand, 0
			return evDone
		}
		if f == 0 {
			if cmd == 48 && world.PLAYER_pActivePlayer != nil {
				character.X, character.Y, character.PX, character.PY = world.PLAYER_pActivePlayer.X, world.PLAYER_pActivePlayer.Y, world.PLAYER_pActivePlayer.X, world.PLAYER_pActivePlayer.Y
			}
			character.situation = 0
			if !world.findPath(character, x, y) {
				return evFinish
			}
			character.Action, character.Frame = ActWalk, 0
			return evCont
		}
		if character.path != nil {
			return evCont
		}
		return evFinish

	case 4: // kamera sleduje postavu
		if character := world.CHARSYSTEM_Find(o, id); character != nil {
			world.camChar = character
		}
		return evDone

	case 5: // pohled na místo
		world.camChar = nil
		world.MAP_SetFocus(tilePos(p16))
		return evDone

	case 7: // pohled na postavu
		if character := world.CHARSYSTEM_Find(o, id); character != nil {
			world.camChar = nil
			world.MAP_SetFocus(character.X, character.Y)
		}
		return evDone

	case 6, 8: // plynulý posun pohledu na místo / postavu
		x, y := tilePos(p16)
		if cmd == 8 {
			character := world.CHARSYSTEM_Find(o, id)
			if character == nil {
				return evDone
			}
			x, y = character.X, character.Y
		}
		if f == -1 {
			world.camMoving = false
			world.camChar = nil
			world.MAP_SetFocus(x, y)
			return evDone
		}
		if f == 0 {
			world.camChar = nil
			world.camTX, world.camTY, world.camMoving = x, y, true
			return evCont
		}
		if !world.camMoving {
			return evFinish
		}
		return evCont

	case 9: // změna stavu úkolu (o = nový stav)
		if f == -1 {
			return evDone
		}
		if f != 0 {
			return evCont
		}
		world.QUESTSYSTEM_ChangeQuestState(id, o)
		return evFinish

	case 31: // QUESTSYSTEM_OnEvent(2) – v datech nepoužito
		return evDone

	case 10: // změna mapy (o = 1: ukázat jméno mapy)
		world.MAP_Load(id)
		if events.skip {
			events.FillTrans = 100
		}
		if o == 1 && world.OnBanner != nil {
			world.OnBanner(world.Res.MapName(id))
		}
		return evDone

	case 11: // výplň obrazovky (o = průhlednost 0–100, p = barva RGB)
		events.FillTrans = min(o, 100)
		events.FillColor = rgb(p)
		return evDone

	case 12: // roztmívání
		if f == -1 {
			events.FillTrans = 100
			return evDone
		}
		events.FillTrans += 10
		if events.FillTrans <= 99 {
			return evCont
		}
		events.FillTrans = 100
		return evFinish

	case 13: // zatmívání do barvy p
		events.FillColor = rgb(p)
		if f == -1 {
			events.FillTrans = 0
			return evDone
		}
		events.FillTrans -= 10
		if events.FillTrans > 0 {
			return evCont
		}
		events.FillTrans = 0
		return evFinish

	case 46: // záblesk
		events.FillColor = rgb(p)
		if f == -1 {
			events.FillTrans = 100
			return evDone
		}
		events.FillTrans = 0
		if f > 1 {
			return evFinish
		}
		return evCont

	case 14: // čekání p ticků
		if f == -1 || f >= p16 {
			return evDone
		}
		return evCont

	case 15: // tip (TIP)
		world.Say(world.Res.Text.Get(world.Res.Game.T("TIP").U16(p16, 0)))
		return evDone

	case 16: // bublina nad postavou
		if character := world.EVTSYSTEM_FindCharacterSure(o, id); character != nil {
			world.Bubbles = append(world.Bubbles, &Bubble{C: character, Text: text, TTL: 30})
		}
		return evDone

	case 17: // získání předmětu
		item := world.ITEMSYSTEM_CreateItem(id)
		if item == nil {
			return evDone
		}
		if world.INVEN_SaveItem(item) {
			events.Popup = fmt.Sprintf(world.textDataRaw(22), world.ITEMSYSTEM_GetSimpleNameEx(item))
		} else if pl := world.PLAYER_pActivePlayer; pl != nil {
			world.MAPITEMSYSTEM_Add(item, pl.X, pl.Y)
		}
		return evDone

	case 68: // odebrání peněz (ID 0) nebo předmětů
		if id == 0 {
			world.Inventory.Money = max(world.Inventory.Money-p16, 0)
		} else {
			world.INVEN_RemoveItemData(id, p16)
		}
		return evDone

	case 18: // přidání do družiny
		if f == -1 {
			return evDone
		}
		if f != 0 {
			return evCont
		}
		character := world.EVTSYSTEM_FindCharacter(o, id)
		if character != nil && !world.inParty(character) && len(world.PARTY_pChar) >= MaxParty-1 {
			world.PARTY_MakeRoomForStory() // družina plná žoldnéřů: jeden počká v seznamu
		}
		if character == nil || !world.PARTY_IncludeEvent(character) {
			return evFinish
		}
		character.situation = 0
		if p16 == 1 {
			events.Popup = fmt.Sprintf(world.textDataRaw(87), world.CHAR_GetName(character))
		}
		return evFinish

	case 32: // odchod z družiny
		if character := world.EVTSYSTEM_FindCharacter(o, id); character != nil {
			world.PARTY_ExcludeEvent(character)
			// i společník čekající v Mercenary Manageru (událost si ho vypůjčila): příběh ho odvádí (zkamenělá
			// Ameli) – zmizí ze seznamu a nejde vybrat, dokud ho nevrátí událost (nebo cheat)
			if character.Kind == KindNPC && !character.merc && world.removeFromRoster(character) {
				world.partyLog(character, false)
				world.holdCompanion(character)
				world.Events.borrowed = slices.DeleteFunc(world.Events.borrowed, func(c *Char) bool { return c == character })
			}
		}
		return evDone

	case 21: // efekt na postavě (CHAR_AddEffect: vždy do seznamu postavy, i emotikony 4–10 nad hlavou)
		head := p16 >= 0 && p16 < world.Res.Game.T("EFFECTINFO").Count && world.Res.Game.T("EFFECTINFO").U8(p16, 2)&16 != 0
		if character := world.CHARSYSTEM_Find(o, id); character != nil && !(events.skip && head) { // přeskočený rozhovor: bez emotikon a slz nad hlavou
			world.charEffect(character, p16)
		}
		return evDone

	case 22: // zrušení efektu
		if character := world.CHARSYSTEM_Find(o, id); character != nil {
			world.CHAR_RemoveEffect(p16, character)
		}
		return evDone

	case 23, 28: // akce postavy (2 = základní útok)
		if character := world.CHARSYSTEM_Find(o, id); character != nil {
			a := p16
			if a == 2 {
				a = character.CHAR_GetDefaultAttack()
			}
			character.Action, character.Frame = a, 0
			character.oneShot = a != ActDead // padnutí (4) zůstane ležet, dokud ho další příkaz nezvedne
		}
		return evDone

	case 24, 40: // odstranění postavy (24: s pomalým zmizením)
		character := world.CHARSYSTEM_Find(o, id)
		if character == nil {
			return evDone
		}
		if cmd == 24 && !events.skip {
			character.situation, character.sitTicks = sitVanish, 0
			return evDone
		}
		world.CHARSYSTEM_Remove(character)
		return evDone

	case 37: // odstranění všech postav s ID
		for {
			character := world.CHARSYSTEM_Find(o, id)
			if character == nil || o == ObjHero {
				break
			}
			world.CHARSYSTEM_Remove(character)
		}
		return evDone

	case 25: // příšera na místě p napadne postavu
		x, y := tilePos(p16)
		var monster *Char
		for _, character := range world.CHARSYSTEM_pPool {
			if character.X == x && character.Y == y && !character.combat.dead {
				monster = character
			}
		}
		target := world.CHARSYSTEM_Find(o, id)
		if target != nil && target.evMarked && target.Team == TeamPlayer && world.PLAYER_pActivePlayer != nil {
			target = world.PLAYER_pActivePlayer // nepřátelé poslaní na spojence scény (pantery na Candace) jdou hned na hráče (port)
		}
		if monster != nil && target != nil && monster != target {
			monster.combat.target = target
			if monster.Team == TeamNPC {
				monster.Team = TeamEnemy
			}
			// pojmenovaná příšera (53) posílaná na nepřítele bojuje za hráče, mimo družinu: Candace proti
			// Bullies a panterům, ogří elita proti kapitánům temnoty – jinak by po prvním cíli šla na hráče (port)
			if monster.evMarked && monster.Team == TeamEnemy && target.Team == TeamEnemy {
				monster.Team = TeamPlayer
			}
		}
		return evDone

	case 30: // proměna: nová postava na místě pObject, pObject zemře
		character := world.evProduce(o, id)
		if po := events.pObject; character != nil && po != nil {
			character.X, character.Y = po.X+3, po.Y+3
			character.PX, character.PY = character.X, character.Y
			character.Dir = po.Dir
			world.CHARSYSTEM_Add(character)
			world.CHARSYSTEM_Die(po, nil)
		}
		return evDone

	case 33: // výběr objektu pro CHARLOC
		events.objType, events.objID = o, id
		return evDone

	case 34: // CHARLOCSYSTEM_Add: objekt na mapu id, místo p, akce o
		x, y := p16>>8&0xff, p16&0xff
		world.CHARLOCSYSTEM_Add(CharLoc{Type: events.objType, ID: events.objID, Map: id, X: x, Y: y, Action: o})
		return evDone

	case 35: // CHARLOCSYSTEM_Remove
		world.CHARLOCSYSTEM_Remove(o, id)
		return evDone

	case 36: // otřes
		if f == -1 || f >= 7 {
			events.quake = 0
			return evDone
		}
		events.quake = [7]int{2, -2, 3, -3, 2, -1, 0}[f]
		if f == 0 {
			world.Rumble(0.6, 0.25, 420, 0) // zemětřesení události: delší dunění po celou dobu otřesu
		}
		return evCont

	case 38: // MAPTRASHSYSTEM_Add: postava se na mapě p16 přestane objevovat
		world.MAPTRASHSYSTEM_Add(p16, o, id)
		return evDone

	case 39: // MAPTRASHSYSTEM_Remove
		world.MAPTRASHSYSTEM_Remove(p16, o, id)
		return evDone

	case 44: // skok na jinou událost
		cur := events.Cur
		if cur >= 0 && world.evinfo().U8(cur, 7)&4 == 0 {
			world.EVTSYSTEM_SetEventState(cur, true)
		}
		events.Dialog, events.Narr = nil, nil
		world.EVTSYSTEM_SetReady(id)
		return evDone

	case 45: // vyprávění uprostřed obrazovky
		switch {
		case f == -1:
			events.Narr = nil
			return evDone
		case f == 0:
			events.Narr = &Narration{Text: text}
			return evCont
		case f > 10:
			return evFinish
		case f <= 2:
			if events.Narr != nil {
				events.Narr.Alpha = max(50*f, 0)
			}
			if f < 0 {
				return evFinish
			}
		case f >= 6:
			if events.Narr != nil {
				events.Narr.Alpha = 250 - 25*f
			}
		default:
			if events.Narr != nil {
				events.Narr.Alpha = 100
			}
			entry.frame-- // čeká na klávesu
		}
		return evCont

	case 47: // předmět na zem
		if item := world.ITEMSYSTEM_CreateItem(id); item != nil {
			x, y := tilePos(p16)
			world.MAPITEMSYSTEM_Add(item, x, y)
		}
		return evDone

	case 49: // nová hlavní postava
		character := world.EVTSYSTEM_FindCharacter(o, id)
		if character == nil {
			return evDone
		}
		// stará hlavní postava zmizí – i když ji příkaz 55 odpojil od ovládání (konec prologu: Lasiel → Lucio)
		for _, old := range []*Char{world.PLAYER_pActivePlayer, events.detached} {
			if old != nil && old != character {
				world.PARTY_ExcludeEvent(old)
				world.releaseHeld(old) // stará hlavní postava (prolog) se jako společník nevrací
				world.CHARSYSTEM_Remove(old)
			}
		}
		character.hidden = false
		events.detached = nil
		world.PLAYER_SetMainPlayer(character)
		if character == world.PLAYER_pMainPlayer {
			world.placeMissingParty() // družina z doby před částí bez hrdiny se vrátí k hrdinovi
		}
		if !world.quietParty {
			log.Printf("now playing as %s (lv %d) – event %d, command 49 (switch main character)", world.CHAR_GetName(character), character.Level, events.Cur)
		}
		return evDone

	case 50, 51: // MAP_SetEffect (déšť, sníh…)
		world.MapEffect = cmd == 50
		return evDone

	case 52: // volba po skončení události
		events.ChoiceID = o
		return evDone

	case 53: // pojmenovaná příšera scény: p = 0 bojuje na straně hráče (mimo družinu), p = 1 je nepřítel
		// (Candace s pantery: nejdřív s hráčem proti panterům, po jejich smrti souboj s ní – události 92, 93)
		if character := world.EVTSYSTEM_FindCharacter(o, id); character != nil {
			character.evMarked = p == 0
			if p == 0 {
				character.Team = TeamPlayer
			} else {
				character.Team = TeamEnemy
			}
		}
		return evDone

	case 54: // začátek části bez hrdiny
		world.SOLO_Begin()
		world.mercBlock = true
		world.PLAYER_pActivePlayer = nil
		return evDone

	case 55: // konec části bez hrdiny
		world.SOLO_End()
		world.mercBlock = false
		if active := world.PLAYER_pActivePlayer; active != nil && active != world.PLAYER_pMainPlayer {
			events.detached = active // příkaz 49 ji pak odstraní
		}
		world.PLAYER_pActivePlayer = nil
		return evDone

	case 56: // poškození
		if character := world.EVTSYSTEM_FindCharacter(o, id); character != nil {
			character.CHAR_AddLife(-p16)
		}
		return evDone

	case 57: // nasazení předmětu postavě
		if character := world.EVTSYSTEM_FindCharacter(o, id); character != nil {
			item := world.ITEMSYSTEM_CreateItem(p16)
			if item != nil {
				slot := world.classT().U8(world.ItemClass(item.ID), 4)
				// původní předmět ze slotu do inventáře (plný: na zem) – hrdinovi i společníkům (Ogre Mask Candace
				// a NPC 60 v Ogre Ruins); originál jen hrdinovi, společníkům předmět zmizel
				mine := character == world.PLAYER_pMainPlayer || world.inParty(character) ||
					character.Kind == KindNPC && world.Companions[character.Data] == character
				if old := character.CHAR_GetEquipItem(slot); old != nil && mine {
					if !world.INVEN_SaveItem(old) && world.PLAYER_pActivePlayer != nil {
						world.MAPITEMSYSTEM_Add(old, world.PLAYER_pActivePlayer.X, world.PLAYER_pActivePlayer.Y)
					}
				}
				character.CHAR_SetEquipItem(slot, item)
			}
		}
		return evDone

	case 58: // sundání předmětu
		if character := world.EVTSYSTEM_FindCharacter(o, id); character != nil {
			for s := 0; s < NumEquip; s++ {
				if character.Equip[s] == p16 {
					character.CHAR_SetEquipItem(s, nil)
				}
			}
		}
		return evDone

	case 59: // barevný nádech obrazovky
		cl := rgb(p)
		cl.A = uint8(min(id, 100) * 255 / 100)
		events.Tint = &cl
		return evDone

	case 60:
		events.Tint = nil
		return evDone

	case 61, 76: // hudba (76 = hudba události, přetrvá)
		if cmd == 76 {
			events.EventBGM = id
		}
		world.SOUNDSYSTEM_PlayBGM(id)
		return evDone

	case 62, 77:
		if cmd == 77 {
			events.EventBGM = -1
		}
		world.SOUNDSYSTEM_PlayBGM(-1)
		return evDone

	case 63:
		events.NameHide[[2]int{o, id}] = true
		return evDone

	case 64:
		delete(events.NameHide, [2]int{o, id})
		return evDone

	case 65: // stav jiné události
		world.EVTSYSTEM_SetEventState(id, o != 0)
		return evDone

	case 66: // buff celé družině
		for _, character := range world.PartyMembers() {
			world.CHAR_CreateBuff(character, character, id, max(o, 1))
		}
		return evDone

	case 67: // úroveň postavy = úroveň hlavní postavy − 2
		if character := world.EVTSYSTEM_FindCharacter(o, id); character != nil && world.PLAYER_pActivePlayer != nil && character != world.PLAYER_pActivePlayer {
			character.CHAR_SetLevel(max(world.PLAYER_pActivePlayer.Level-2, 1))
		}
		return evDone

	case 70: // náhodný boss na místě p (CHARSYSTEM_ProduceRandomBoss)
		world.CHARSYSTEM_ProduceRandomBoss(tilePos(p16))
		return evDone

	case 71: // portrét postavy bez dialogu (PortraitInfo) na p>>8 snímků; p&0xff == 0 vlevo, jinak vpravo
		if pr := world.CHARSYSTEM_FindPortraitByID(o, id); pr >= 0 && events.EventObjectSystem_Count() < 7 {
			events.Portraits = append(events.Portraits, &PortraitObj{Portrait: pr, Left: p16&0xff == 0, Life: p16 >> 8 & 0xff})
		}
		return evDone

	case 72: // plovoucí text příběhu (TextInfo): buňka mřížky (p>>8, p&0xff), id snímků, o = barva
		if events.EventObjectSystem_Count() < 7 {
			events.TextObjs = append(events.TextObjs, &TextObj{Text: text, X: p16 >> 8 & 0xff, Y: p16 & 0xff, Life: id, White: o == 1})
		}
		return evDone

	case 73: // pohled na místo a posouvání směrem o
		world.camChar = nil
		world.MAP_SetFocus(tilePos(p16))
		events.scrollDir = o
		return evDone

	case 74:
		events.scrollDir = -1
		return evDone

	case 75: // konec hry
		events.EndText = text
		return evDone
	}
	return evDone
}

func rgb(p int) color.NRGBA {
	return color.NRGBA{uint8(p >> 16), uint8(p >> 8), uint8(p), 255}
}

// ---------- POPUPMSG: okno se zprávou a tlačítky OK / Ano–Ne ----------

// POPUPMSG – otevřené okno (POPUPMSG_CreateOKFromTextData / POPUPMSG_CreateYesNOFromTextData).
// OnOK se volá po potvrzení (u okna OK i po zavření), OnNo po odmítnutí okna Ano/Ne.
type POPUPMSG struct {
	Text  string
	YesNo bool
	Focus int // 0 = Ano/OK, 1 = Ne
	OnOK  func()
	OnNo  func()
	// POPUPMSG_nDisplayType 1: okno úkolu (pergamen, štítek QUEST/COMPLETE, název úkolu)
	Quest  int  // úkol, -1 = běžné okno
	Reward bool // konec úkolu: odměny místo textu
	Money  int  // POPUPMSG_nDisplayType 2: pod textem částka (cena oživení), 0 = nic
}

// showPopup – zobrazí okno; když už jedno svítí, zařadí ho do fronty (popupQueue).
func (world *World) showPopup(popup *POPUPMSG) {
	if world.PopupMsg == nil {
		world.PopupMsg = popup
		return
	}
	world.popupQueue = append(world.popupQueue, popup)
}

// QUESTSYSTEM_MakeBeginPopup – okno nového úkolu: název a zadání (QUESTINFO+14); ne při QUESTINFO+13 bit2.
func (world *World) QUESTSYSTEM_MakeBeginPopup(q int) {
	if world.qinfo().U8(q, 13)&4 != 0 {
		return
	}
	world.showPopup(&POPUPMSG{Text: world.QuestText(q, 0), Quest: q})
}

// QUESTSYSTEM_MakeEndPopup – okno splněného úkolu s odměnami; ne při QUESTINFO+13 bit4.
func (world *World) QUESTSYSTEM_MakeEndPopup(q int) {
	if world.qinfo().U8(q, 13)&0x10 != 0 {
		return
	}
	world.showPopup(&POPUPMSG{Quest: q, Reward: true})
}

// POPUPMSG_CreateOKFromTextData – zpráva TEXTDATA[text] s tlačítkem OK.
func (world *World) POPUPMSG_CreateOKFromTextData(text int, onOK func()) {
	world.PopupMsg = &POPUPMSG{Text: world.TextData(text), OnOK: onOK, Quest: -1}
}

// POPUPMSG_CreateYesNOFromTextData – otázka TEXTDATA[text] s tlačítky Ano/Ne.
func (world *World) POPUPMSG_CreateYesNOFromTextData(text int, onYes func()) {
	world.PopupMsg = &POPUPMSG{Text: world.TextData(text), YesNo: true, OnOK: onYes, Quest: -1}
}

// POPUPMSG_Press – potvrzení (yes) nebo odmítnutí okna.
func (world *World) POPUPMSG_Press(yes bool) {
	popup := world.PopupMsg
	if popup == nil {
		return
	}
	world.PopupMsg = nil
	if len(world.popupQueue) > 0 {
		world.PopupMsg, world.popupQueue = world.popupQueue[0], world.popupQueue[1:]
	}
	if !popup.YesNo || yes {
		if popup.OnOK != nil {
			popup.OnOK()
		}
	} else if popup.OnNo != nil {
		popup.OnNo()
	}
}

// Effect – plovoucí text (číslo poškození, „Miss“ …) – CHAR_AddDamageEffect.
type Effect struct {
	X, Y  int
	Text  string
	Color color.RGBA
	TTL   int
	Age   int
	Small bool // menší písmo (sebraný předmět)
	Icon  int  // ikona předmětu vlevo od textu (sebraný předmět), 0 = žádná
}

func (world *World) INSTANTMSGSYSTEM_Add(character *Char, txt string, col color.RGBA) {
	world.Effects = append(world.Effects, Effect{X: character.X, Y: character.Y - 30, Text: txt, Color: col, TTL: 15})
}

// NPCNameTag – jméno NPC v rámečku nahoře uprostřed (INSTANTMSG_DrawNPCName): 20 snímků, první a poslední
// 4 se rozsvěcí a stmívají.
type NPCNameTag struct {
	Text string
	Age  int
}

// NPCNameTTL – jak dlouho jméno svítí.
const NPCNameTTL = 20

// Alpha – krytí jména 0–1 podle stáří (0 = nekreslí se).
func (tag NPCNameTag) Alpha() float32 {
	switch {
	case tag.Text == "" || tag.Age >= NPCNameTTL:
		return 0
	case tag.Age <= 3:
		return float32(tag.Age) * 0.25
	case NPCNameTTL-tag.Age <= 3:
		return float32(NPCNameTTL-tag.Age) * 0.25
	}
	return 1
}

// CHAR_CheckActivePlayerNear – hráč přišel k NPC (vzdálenost ≤ 6 po 8 px): stane se nejbližším a nahoře se
// ukáže jeho jméno (NPCINFO+2 bit0 = jméno neukazovat, bit5 = NPC se nepočítá).
func (world *World) CHAR_CheckActivePlayerNear(npc *Char) {
	player, near := world.PLAYER_pActivePlayer, world.PLAYER_pNearNPC
	if player == nil || npc == nil || npc.Kind != KindNPC || npc.Team != TeamNPC || npc.Hidden() {
		if npc == near {
			world.PLAYER_pNearNPC = nil
		}
		return
	}
	flags := world.Res.Game.T("NPCINFO").U8(npc.Data, 2)
	if flags&0x20 != 0 {
		return
	}
	d := world.CHAR_GetDistance(npc, player)
	if d > 6 {
		if npc == near {
			world.PLAYER_pNearNPC = nil
		}
		return
	}
	if near != nil && near != npc && world.CHAR_GetDistance(near, player) <= d {
		return // bližší (nebo stejně blízké) NPC zůstává
	}
	if near != npc && !world.EVTSYSTEM_IsActive() && flags&1 == 0 {
		world.NPCName = NPCNameTag{Text: world.CHAR_GetName(npc)}
	}
	world.PLAYER_pNearNPC = npc
}

func (world *World) Say(s string) {
	world.Message = s
	world.msgTime = 45
}
