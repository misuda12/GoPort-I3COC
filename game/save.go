package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"inotia3/res"
)

// NumSlots – počet pozic pro uložení.
const NumSlots = 3

// SaveData – uložená hra (JSON).
type SaveData struct {
	Version    int         `json:"version"`
	Class      int         `json:"class"`
	Level      int         `json:"level"`
	Map        int         `json:"map"`
	X          int         `json:"x"`
	Y          int         `json:"y"`
	Dir        int         `json:"dir"`
	Equip      []int       `json:"equip"`
	Exp        int         `json:"exp"`
	HP         int         `json:"hp"`
	MP         int         `json:"mp"`
	Stats      []int       `json:"stats,omitempty"`
	StatBonus  []int       `json:"statBonus,omitempty"`
	StatMain   []int       `json:"statMain,omitempty"`
	UID        int         `json:"uid,omitempty"`
	StatPts    int         `json:"statPoints"`
	SkillPts   int         `json:"skillPoints"`
	Skills     map[int]int `json:"skills,omitempty"`
	Shortcut   []int       `json:"shortcuts,omitempty"`
	Potions    []int       `json:"potions,omitempty"`
	PlayTime   int64       `json:"playTimeSec"`
	Statistics *Stats      `json:"statistics,omitempty"`
	Difficulty int         `json:"difficulty,omitempty"` // port: 0 Easy, 1 Normal, 2 Hard
	// předměty (od verze 2)
	EquipItems []*Item     `json:"equipItems,omitempty"`
	Money      int         `json:"money"`
	Bags       []*Item     `json:"bags,omitempty"`
	Items      []SavedItem `json:"items,omitempty"`
	// události a úkoly (od verze 3)
	Event   *SavedEvents `json:"event,omitempty"`
	SavedAt time.Time    `json:"savedAt"`
}

// SavedEvents – stav událostí, úkolů a rozmístění postav (SAVE_SaveEvent, SAVE_SaveETC).
type SavedEvents struct {
	State      []byte        `json:"state"`
	Quest      []byte        `json:"quest"`
	CharLoc    []CharLoc     `json:"charLoc,omitempty"`
	NameHide   [][2]int      `json:"nameHide,omitempty"`
	Trash      [][3]int      `json:"trash,omitempty"`
	EventBGM   int           `json:"eventBgm"`
	MercBlock  bool          `json:"mercBlock,omitempty"`
	MainType   int           `json:"mainType,omitempty"` // hlavní postava není hrdina (prolog za Lasiela)
	MainID     int           `json:"mainId,omitempty"`
	Main       *SavedMember  `json:"main,omitempty"`      // stav ovládané postavy (jinak by se načetla znovu od úrovně z dat)
	MainParty  bool          `json:"mainParty,omitempty"` // hrdina je v družině (jen přepnuté ovládání, ne příběh)
	Party      [][2]int      `json:"party,omitempty"`
	Members    []SavedMember `json:"members,omitempty"`
	Recruited  []int         `json:"recruited,omitempty"`
	Roster     []SavedMember `json:"roster,omitempty"`
	Held       []SavedMember `json:"held,omitempty"`       // společníci odpojení událostí (zachová se úroveň a výbava)
	Companions []SavedMember `json:"companions,omitempty"` // ostatní jednou hraní společníci (Lasiel po prologu…)
	PrevLink   []int         `json:"prevLink,omitempty"`
	MineGrade  int           `json:"mineGrade,omitempty"`
	Newbie     *SavedMember  `json:"newbie,omitempty"`
	Recipes    []byte        `json:"recipes,omitempty"`
	Quests     []SavedQuest  `json:"quests,omitempty"`
}

// SavedMember – stav společníka v družině.
type SavedMember struct {
	Level  int         `json:"level"`
	Exp    int         `json:"exp"`
	HP     int         `json:"hp"`
	MP     int         `json:"mp"`
	Equip  []*Item     `json:"equip,omitempty"`
	Skills map[int]int `json:"skills,omitempty"`
	// žoldnéři a seznam (verze 4)
	Kind      int         `json:"kind,omitempty"`
	Data      int         `json:"data,omitempty"`
	Merc      bool        `json:"merc,omitempty"`
	Class     int         `json:"class,omitempty"`
	Stats     []int       `json:"stats,omitempty"`
	StatMain  []int       `json:"statMain,omitempty"`
	StatBonus []int       `json:"statBonus,omitempty"`
	SkillOpen int         `json:"skillOpen,omitempty"`
	SkillPts  int         `json:"skillPts,omitempty"`
	StatPts   int         `json:"statPts,omitempty"`
	Auto      int         `json:"auto,omitempty"` // autoStats: body StatMain rozdané podle úrovně při vzniku
	Shortcut  []int       `json:"shortcut,omitempty"`
	UID       int         `json:"uid,omitempty"`
	AI        *int        `json:"ai,omitempty"`      // field_24b (AIConfig)
	SkillAI   map[int]int `json:"skillAI,omitempty"` // field_7 akcí (AIConfig)
	Rev       int         `json:"rev,omitempty"`     // 5 = otevřené dovednosti NPC podle NPCABILITY
}

// memberRev – verze uloženého společníka (5: NPC z příběhu mají otevřené jen dovednosti z NPCABILITY).
const memberRev = 5

// SAVE_SaveCharacter – uložený stav společníka.
func SAVE_SaveCharacter(character *Char) SavedMember {
	saved := SavedMember{Level: character.Level, Exp: character.Exp, HP: character.HP, MP: character.MP, Skills: character.Skills, Kind: character.Kind, Data: character.Data,
		Merc: character.merc, Class: character.Class, Stats: append([]int(nil), character.stat[:]...), StatMain: append([]int(nil), character.statMain[:]...),
		StatBonus: append([]int(nil), character.statBonus[:]...), SkillOpen: character.SkillOpen, SkillPts: character.SkillPoints,
		StatPts: character.StatPoints, Shortcut: append([]int(nil), character.Shortcuts[:]...), UID: character.uid, SkillAI: character.skillAI,
		Auto: character.autoStats, Rev: memberRev}
	ai := character.aiFlags
	saved.AI = &ai
	for k := 0; k < NumEquip; k++ {
		saved.Equip = append(saved.Equip, character.CHAR_GetEquipItem(k))
	}
	return saved
}

// SAVE_LoadCharacterEx – postava ze seznamu / žoldnéř (SAVE_LoadCharacterEx).
func (world *World) SAVE_LoadCharacterEx(saved SavedMember) *Char {
	if saved.Kind != KindNPC || saved.Data < 0 || saved.Data >= world.Res.Game.T("NPCINFO").Count {
		return nil
	}
	character := world.NewNPC(saved.Data)
	character.Team = TeamPlayer
	world.restoreMember(character, saved)
	return character
}

// restoreMember – použije uložený stav na postavu.
func (world *World) restoreMember(character *Char, saved SavedMember) {
	character.Level, character.Exp = max(saved.Level, 1), saved.Exp
	for k, item := range saved.Equip {
		if k < NumEquip {
			character.CHAR_SetEquipItem(k, item)
		}
	}
	if saved.Skills != nil {
		character.Skills = saved.Skills
	}
	if saved.AI != nil {
		character.aiFlags = *saved.AI
	}
	character.skillAI = saved.SkillAI
	if saved.Stats != nil { // verze 4
		character.merc, character.Class = saved.Merc, saved.Class
		copy(character.stat[:], saved.Stats)
		copy(character.statMain[:], saved.StatMain)
		copy(character.statBonus[:], saved.StatBonus)
		character.SkillOpen, character.SkillPoints, character.StatPoints = saved.SkillOpen, saved.SkillPts, saved.StatPts
		copy(character.Shortcuts[:], saved.Shortcut)
	}
	if saved.Rev < memberRev {
		world.repairCompanionSkillPoints(character)
	}
	character.autoStats = saved.Auto
	if saved.Auto == 0 && character.Kind == KindNPC { // starší uložení: StatMain společníků byl jen automatický
		for _, v := range character.statMain {
			character.autoStats += v
		}
		character.CHAR_InitializeFromLevel(character.Level) // ještě starší: bez statistik z úrovně
	}
	character.CHAR_ResetAttrUpdatedAll()
	character.HP = min(saved.HP, character.CHAR_GetAttr(AttrMaxHP))
	character.MP = min(max(saved.MP, 0), character.CHAR_GetAttr(AttrMaxMP))
	if saved.UID != 0 {
		character.uid = saved.UID
		world.nextUID = max(world.nextUID, saved.UID)
	}
	if character.HP <= 0 { // padlý: v družině mrtvý, na mapě není
		character.combat.dead = true
		character.Action = ActDead
	}
}

// repairCompanionSkillPoints – starší verze dávaly společníkům z příběhu (Kuntu, Ameli …) úroveň bez bodů
// dovedností a všechny dovednosti otevřené. Podle originálu (CHAR_Initialize úroveň 1 a CHAR_CloseAllSkill,
// CHARSYSTEM_ApplyNPCInfo → CHAR_SetLevel) mají bodů úroveň − 1 a otevřené jen dovednosti z NPCABILITY
// (typ 3); body utracené nad dovednosti, které NPC dostalo od začátku, se odečtou a naučené zůstanou otevřené.
func (world *World) repairCompanionSkillPoints(character *Char) {
	if character.Kind != KindNPC || character.merc {
		return
	}
	granted := map[int]int{}
	open := 0
	npcAbility, actData := world.Res.Game.T("NPCABILITY"), world.Res.Game.T("ACTDATA")
	skillTrain := world.Res.Game.T("SKILLTRAIN")
	openAct := func(act int) {
		if act >= 0 && act < actData.Count {
			if tr := actData.S8(act, 0x16); tr >= 0 && skillTrain.U8(tr, 8) < 16 {
				open |= 1 << skillTrain.U8(tr, 8)
			}
		}
	}
	for i := 0; i < npcAbility.Count; i++ {
		if npcAbility.U16(i, 0) == character.Data && npcAbility.U8(i, 2) == 3 {
			granted[npcAbility.U8(i, 3)] = npcAbility.U16(i, 4)
			openAct(npcAbility.U8(i, 3))
		}
	}
	spent := 0
	for act, lvl := range character.Skills {
		if act >= 0 && act < actData.Count && actData.U8(act, 10)&1 != 0 {
			spent += max(lvl-granted[act], 0)
		}
		if lvl > 0 {
			openAct(act)
		}
	}
	if character.SkillOpen == SkillOpenAll {
		character.SkillOpen = open
	}
	character.SkillPoints = max(character.SkillPoints, character.Level-1-spent)
}

// SavedItem – předmět v inventáři (taška, políčko).
type SavedItem struct {
	Bag  int `json:"bag"`
	Slot int `json:"slot"`
	Item
}

// SaveDir – složka uložených her (pozice 1–3).
func SaveDir() string {
	d := filepath.Join(res.ConfigDir(), "save")
	os.MkdirAll(d, 0o755)
	return d
}

func slotPath(slot int) string { return filepath.Join(SaveDir(), fmt.Sprintf("slot%d.json", slot+1)) }

// LoadSlot načte uloženou hru; nil, nil = prázdná pozice.
func LoadSlot(slot int) (*SaveData, error) {
	b, err := os.ReadFile(slotPath(slot))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var data SaveData
	if err := json.Unmarshal(b, &data); err != nil {
		return nil, fmt.Errorf("pozice %d je poškozená: %w", slot+1, err)
	}
	return &data, nil
}

// DeleteSlot smaže uloženou hru.
func DeleteSlot(slot int) error {
	err := os.Remove(slotPath(slot))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Session – rozehraná hra: svět + údaje pro ukládání.
type Session struct {
	World    *World
	Slot     int
	started  time.Time
	playTime int64
}

// LoadGame – pokračování z uložené pozice.
func LoadGame(resources *res.Res, slot int) (*Session, error) {
	data, err := LoadSlot(slot)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, fmt.Errorf("pozice %d je prázdná", slot+1)
	}
	world := NewWorld(resources)
	world.quietParty = true // načtení: změny družiny se nevypisují
	defer func() { world.quietParty = false }()
	player := world.NewPlayer(data.Class)
	for i := range player.Equip {
		player.Equip[i] = -1
	}
	for i, it := range data.Equip {
		if i < len(player.Equip) {
			player.Equip[i] = it
		}
	}
	for i, item := range data.EquipItems {
		if i < NumEquip && item != nil && item.ID == player.Equip[i] {
			player.equipItems[i] = item
		}
	}
	if data.Version < 2 {
		world.INVEN_Initialize()
	} else {
		world.Inventory = &Inventory{Money: data.Money}
		for i, b := range data.Bags {
			if i < NumBags && b != nil {
				world.Inventory.Bags[i] = b
			}
		}
		world.INVEN_FillBags() // hlavní batoh má vždy 64 míst
		for _, si := range data.Items {
			if si.Bag >= 0 && si.Bag < NumBags && si.Slot >= 0 && si.Slot < world.Inventory.INVEN_GetBagSize(si.Bag) {
				item := si.Item
				world.Inventory.Slots[si.Bag][si.Slot] = &item
			}
		}
		world.INVEN_RemoveBagItems()
	}
	if len(data.Stats) == 6 {
		copy(player.stat[:], data.Stats)
	}
	copy(world.PotionSlots[:], data.Potions)
	world.Difficulty = min(max(data.Difficulty, 0), len(Difficulties)-1)
	if data.Statistics != nil {
		world.Stats = *data.Statistics
	}
	if len(data.StatBonus) == 6 {
		copy(player.statBonus[:], data.StatBonus)
	}
	if data.UID != 0 {
		player.uid = data.UID
		world.nextUID = max(world.nextUID, data.UID)
	}
	if len(data.StatMain) == 6 {
		copy(player.statMain[:], data.StatMain)
	} else { // starší uložení: přidělené body = rozdíl proti základu třídy
		charClass := world.Res.Game.T("CHARCLASS")
		for i := 0; i < 6; i++ {
			player.statMain[i] = max(player.stat[i]-charClass.U8(player.Class, 4+i), 0)
		}
	}
	player.Level = max(data.Level, 1)
	player.Exp, player.StatPoints, player.SkillPoints = data.Exp, data.StatPts, data.SkillPts
	for act, l := range data.Skills {
		player.Skills[act] = l
	}
	for i, act := range data.Shortcut {
		if i < NumShortcuts {
			player.Shortcuts[i] = act
		}
	}
	player.CHAR_ResetAttrUpdatedAll()
	// život 1..max, mana 0..max
	player.HP = min(max(data.HP, 1), player.CHAR_GetAttr(AttrMaxHP))
	player.MP = min(max(data.MP, 0), player.CHAR_GetAttr(AttrMaxMP))
	world.PLAYER_pMainPlayer = player
	// události (od verze 3)
	if e := data.Event; e != nil {
		copy(world.Events.State, e.State)
		copy(world.Events.Quest, e.Quest)
		world.Events.CharLoc = e.CharLoc
		for _, k := range e.NameHide {
			world.Events.NameHide[k] = true
		}
		world.Events.Trash = e.Trash
		world.Events.EventBGM = e.EventBGM
		world.mercBlock = e.MercBlock
		world.MIXSYSTEM_pRecipeBook = e.Recipes
		world.QUESTSYSTEM_pPool = nil
		for _, s := range e.Quests {
			progress := &QuestProg{ID: s.ID}
			copy(progress.Count[:], s.Count)
			world.QUESTSYSTEM_pPool = append(world.QUESTSYSTEM_pPool, progress)
		}
		world.QUESTSYSTEM_RepairFromEvents() // úkoly vrácené staršími cheaty, ač jejich události proběhly
		world.repairQuestItems()
	} else if data.Version < 3 {
		// stará pozice z doby před událostmi: prolog se považuje za odehraný
		for i := 0; i <= 6; i++ {
			world.EVTSYSTEM_SetEventState(i, true)
		}
	}
	main := player
	if data.Event != nil && data.Event.MainType == ObjNPC {
		main = world.NewNPC(data.Event.MainID)
		heroInParty := data.Event.MainParty
		for _, pm := range data.Event.Party {
			heroInParty = heroInParty || pm[0] == ObjHero
		}
		if saved := data.Event.Main; saved != nil {
			world.restoreMember(main, *saved)
		} else if heroInParty {
			// starší uložení při ovládání společníka neuložilo jeho stav: aspoň úroveň hrdiny (s body dovedností)
			main.CHAR_SetLevel(player.Level)
		}
		player.hidden = !heroInParty
	}
	world.PLAYER_pActivePlayer = main
	world.registerCompanion(main)
	main.Team = TeamPlayer
	if err := world.MAP_Load(data.Map); err != nil && world.Map == nil {
		return nil, err
	}
	main.X, main.Y, main.PX, main.PY, main.Dir = data.X, data.Y, data.X, data.Y, data.Dir
	if world.MAP_IsBlockingByPixel(main.X, main.Y) {
		world.PlacePlayer(main.X/tile, main.Y/tile)
	}
	if data.Event != nil {
		world.recruited = map[int]bool{}
		for _, r := range data.Event.Recruited {
			world.recruited[r] = true
		}
		for i, pm := range data.Event.Party {
			var character *Char
			if i < len(data.Event.Members) && data.Event.Members[i].Merc {
				character = world.SAVE_LoadCharacterEx(data.Event.Members[i])
			} else {
				character = world.EVTSYSTEM_FindCharacter(pm[0], pm[1])
			}
			if character == nil {
				continue
			}
			world.PARTY_IncludeEvent(character)
			if i < len(data.Event.Members) {
				world.restoreMember(character, data.Event.Members[i])
			}
		}
		world.MINELEVEL_nGrade = data.Event.MineGrade
		if len(data.Event.PrevLink) == 4 {
			copy(world.MAPPREVLINK_Info[:], data.Event.PrevLink)
		}
		for _, saved := range data.Event.Roster {
			if character := world.SAVE_LoadCharacterEx(saved); character != nil {
				world.Roster = append(world.Roster, character)
			}
		}
		for _, saved := range data.Event.Held {
			if character := world.SAVE_LoadCharacterEx(saved); character != nil {
				character.Team = TeamNPC
				world.Held = append(world.Held, character)
			}
		}
		if data.Version < 5 { // jednorázově: společníci, které příběh odvedl, ze seznamu pryč (cheat je pak smí vrátit)
			world.repairStoryAway()
		}
		for _, list := range [][]*Char{world.Roster, world.Held} {
			for _, character := range list {
				world.registerCompanion(character)
			}
		}
		for _, saved := range data.Event.Companions {
			if character := world.SAVE_LoadCharacterEx(saved); character != nil {
				character.Team = TeamNPC
				world.registerCompanion(character)
			}
		}
		if data.Event.Newbie != nil {
			if character := world.SAVE_LoadCharacterEx(*data.Event.Newbie); character != nil {
				character.Team = TeamNPC
				world.Newbie = character
				if world.MAP_nID == MercLobby {
					world.MERCENARYSYSTEM_LoadNewbie()
				}
			}
		}
		world.placeParty()
		for _, member := range world.PartyMembers() {
			world.CHAR_FixTwoHanded(member)
		}
	}
	world.camChar = main
	world.MAP_SetFocus(main.X, main.Y)
	world.lastTile = [3]int{world.MAP_nID, main.X >> 4, main.Y >> 4}
	return &Session{World: world, Slot: slot, started: time.Now(), playTime: data.PlayTime}, nil
}

// PlayTime – celkový čas hraní v sekundách.
func (session *Session) PlayTime() int64 {
	return session.playTime + int64(time.Since(session.started).Seconds())
}

// SAVE_IsOK – na mapách s MAPINFO+2 bit0 (portálové dungeony …) se neukládá; ani když se hraje za ???
// (část bez hrdiny, příkazy 54/55, i prolog): ovládaná postava z příběhu, hrdina mimo družinu.
func (world *World) SAVE_IsOK() bool {
	return world.MAP_nID >= 0 && world.Res.Game.T("MAPINFO").U8(world.MAP_nID, 2)&1 == 0 && !world.MercBlocked() &&
		// hraje se za postavu z příběhu (???), hrdina mimo družinu – přepnutí na společníka se nepočítá
		!(world.PLAYER_pActivePlayer != nil && world.PLAYER_pMainPlayer != nil && world.PLAYER_pActivePlayer != world.PLAYER_pMainPlayer && !world.inParty(world.PLAYER_pMainPlayer))
}

// ErrNoSave – na této mapě se nedá ukládat.
var ErrNoSave = errors.New("the game cannot be saved here")

// Save uloží hru do její pozice.
func (session *Session) SAVE_Save() error {
	world := session.World
	player := world.PLAYER_pMainPlayer
	active := world.PLAYER_pActivePlayer
	if world.MAP_nID < 0 || player == nil || active == nil || world.EVTSYSTEM_IsActive() {
		return nil // během události nebo před načtením mapy se neukládá
	}
	if !world.SAVE_IsOK() {
		return ErrNoSave
	}
	d := SaveData{
		Version: 5, Class: player.Class, Level: player.Level,
		Map: world.MAP_nID, X: active.X, Y: active.Y, Dir: active.Dir,
		Equip: append([]int(nil), player.Equip[:]...), PlayTime: session.PlayTime(), SavedAt: time.Now(),
		Exp: player.Exp, HP: max(player.HP, 1), MP: player.MP, Stats: append([]int(nil), player.stat[:]...), StatBonus: append([]int(nil), player.statBonus[:]...), StatMain: append([]int(nil), player.statMain[:]...), UID: player.uid,
		StatPts: player.StatPoints, SkillPts: player.SkillPoints,
		Skills: player.Skills, Shortcut: append([]int(nil), player.Shortcuts[:]...),
		Potions:    append([]int(nil), world.PotionSlots[:]...),
		Statistics: &world.Stats,
		Difficulty: world.Difficulty,
	}
	for i := 0; i < NumEquip; i++ {
		d.EquipItems = append(d.EquipItems, player.CHAR_GetEquipItem(i))
	}
	savedEvents := &SavedEvents{
		State: world.Events.State, Quest: world.Events.Quest, CharLoc: world.Events.CharLoc, Trash: world.Events.Trash,
		EventBGM: world.Events.EventBGM, MercBlock: world.mercBlock, Recipes: world.MIXSYSTEM_pRecipeBook,
	}
	for k := range world.Events.NameHide {
		savedEvents.NameHide = append(savedEvents.NameHide, k)
	}
	if active != player {
		savedEvents.MainType, savedEvents.MainID = active.Kind, active.Data
		saved := SAVE_SaveCharacter(active)
		savedEvents.Main, savedEvents.MainParty = &saved, world.inParty(player)
	}
	for _, character := range world.PARTY_pChar {
		if character != active {
			o := character.Kind
			if character == player {
				o = ObjHero
			}
			savedEvents.Party = append(savedEvents.Party, [2]int{o, character.Data})
			savedEvents.Members = append(savedEvents.Members, SAVE_SaveCharacter(character))
		}
	}
	for r := range world.recruited {
		savedEvents.Recruited = append(savedEvents.Recruited, r)
	}
	for _, character := range world.Roster {
		savedEvents.Roster = append(savedEvents.Roster, SAVE_SaveCharacter(character))
	}
	for _, character := range world.Held {
		savedEvents.Held = append(savedEvents.Held, SAVE_SaveCharacter(character))
	}
	for _, character := range world.companionExtras() {
		savedEvents.Companions = append(savedEvents.Companions, SAVE_SaveCharacter(character))
	}
	savedEvents.PrevLink = world.MAPPREVLINK_Info[:]
	savedEvents.MineGrade = world.MINELEVEL_nGrade
	if world.Newbie != nil {
		saved := SAVE_SaveCharacter(world.Newbie)
		savedEvents.Newbie = &saved
	}
	for _, progress := range world.QUESTSYSTEM_pPool {
		savedEvents.Quests = append(savedEvents.Quests, SavedQuest{progress.ID, append([]int(nil), progress.Count[:]...)})
	}
	d.Event = savedEvents
	if inventory := session.World.Inventory; inventory != nil {
		d.Money = inventory.Money
		d.Bags = append([]*Item(nil), inventory.Bags[:]...)
		for b := 0; b < NumBags; b++ {
			for k, item := range inventory.Slots[b] {
				if item != nil {
					d.Items = append(d.Items, SavedItem{Bag: b, Slot: k, Item: *item})
				}
			}
		}
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	tmp := slotPath(session.Slot) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, slotPath(session.Slot))
}

// repairQuestItems vrátí do inventáře neoceněnou dýku úkolu „Unidentified Item“ (3), pokud úkol běží
// a hráč nemá ani dýku (34), ani oceněný Tanning Knife (35).
func (world *World) repairQuestItems() {
	// běžné předměty v úkolové tašce (starší verze je tam dávala při plných taškách) se přesunou
	for k, item := range world.Inventory.Slots[QuestBag] {
		if item == nil || world.ITEMSYSTEM_IsQuestItem(item.ID) {
			continue
		}
		if b, s := world.INVEN_FindEmptySlot(item.ID); b >= 0 {
			world.Inventory.Slots[b][s], world.Inventory.Slots[QuestBag][k] = item, nil
		}
	}
	if world.QUESTSYSTEM_GetState(3) != QuestActive || world.INVEN_GetItemCount(34) > 0 || world.INVEN_GetItemCount(35) > 0 {
		return
	}
	for _, id := range world.PLAYER_pMainPlayer.Equip {
		if id == 34 || id == 35 {
			return
		}
	}
	world.INVEN_SaveItemData(34, 1)
}

// ---------- cheaty: body příběhu (checkpointy) ----------
//
// Checkpoint = první příběhová událost, která ještě neproběhla (Next), a místo, kam se hrdina postaví.
// Úroveň, výbava, předměty, peníze i společníci zůstávají; mění se jen stav příběhu:
//   - příběhové události (EVTINFO+7 bez bitu 1 a 2) před Next jsou odehrané, od Next neodehrané; vedlejší
//     události se nemění,
//   - úkoly, které příběhové události mění, dostanou stav podle příkazů 9 odehraných událostí, podmínek
//     typu 2 (úkol odevzdaný u NPC) a QUESTLINK; ostatní úkoly zůstanou,
//   - polohy postav, skryté postavy a jména se znovu přehrají ze všech odehraných událostí,
//   - úkolové předměty: smažou se a dají se ty, které odehrané události daly a nevzaly (17 / 68),
//   - družina: společníci podle příkazů 18 / 32 odehraných událostí; jednou hraní přijdou jako tatáž
//     postava, ostatní nově (úroveň hrdiny − 2); kdo v družině být nemá, čeká mimo ni (Held).

// StoryCheckpoint – bod příběhu pro cheaty.
type StoryCheckpoint struct {
	Title  string
	Next   int // první neodehraná příběhová událost
	Map    int
	Toward int // postavit k přechodu na tuto mapu (−1 = střed mapy)
}

// StoryCheckpoints – body příběhu (první je začátek u Vasilyho, CheatRestartStory).
var StoryCheckpoints = []StoryCheckpoint{
	{Title: "Vasily – Reindeer Leather (after the prologue)", Next: 6, Map: 3, Toward: -1},
	{Title: "After the Necromancer – Ancestor Catacomb Entrance", Next: 41, Map: 18, Toward: 19},
	{Title: "Fleeing the village – Carnian Underground Passage", Next: 45, Map: 24, Toward: -1},
	{Title: "Colon's House – Ghost Claw", Next: 48, Map: 34, Toward: -1},
	{Title: "Den of Devils Exit – Petrification Spell 2", Next: 86, Map: 43, Toward: -1},
	{Title: "Bivouac – Twisted Destiny", Next: 185, Map: 92, Toward: -1},
	{Title: "Sage's Shelter – Conspiracy", Next: 237, Map: 88, Toward: -1},
	{Title: "Selendrya – Water Spirit King", Next: 265, Map: 115, Toward: -1},
	{Title: "East De Lauren – Reclaiming the Kingdom", Next: 282, Map: 121, Toward: -1},
	{Title: "Sanctuary Bottom Floor – God of Darkness (talk to the portal)", Next: 364, Map: 152, Toward: -1},
	{Title: "West Carnian Forest – Another Beginning", Next: 370, Map: 3, Toward: -1},
}

// checkpointEquip – výbava z příběhu (příkazy 57 nasazení / 58 sundání): hrdina a společníci mají v každém
// dotčeném slotu to, co jim nasadily odehrané události (Lacielův meč, ogří maska); pevná výbava (ITEMDATA+6
// bit5), kterou by měli mít až později, zmizí, ostatní původní předmět jde do inventáře.
func (world *World) checkpointEquip(next int) {
	type key struct{ o, id, slot int }
	want := map[key]int{}       // -1 = žádný předmět z příběhu
	storyItem := map[int]bool{} // předměty, které příběh nasazuje
	for e := 0; e < world.evinfo().Count; e++ {
		if !world.storyEvent(e) {
			continue
		}
		for _, c := range world.evtCmds(e) {
			if c.cmd != 57 && c.cmd != 58 {
				continue
			}
			id := c.p & 0xffff
			storyItem[id] = true
			k := key{c.o, c.id, world.classT().U8(world.ItemClass(id), 4)}
			if _, ok := want[k]; !ok {
				want[k] = -1 // slot, který příběh někdy mění
			}
			if e >= next {
				continue
			}
			if c.cmd == 57 {
				want[k] = id
			} else if want[k] == id {
				want[k] = -1
			}
		}
	}
	for k, id := range want {
		var character *Char
		switch k.o {
		case ObjHero:
			character = world.PLAYER_pMainPlayer
		case ObjNPC:
			character = world.companionOf(k.id)
		}
		if character == nil || k.slot < 0 || k.slot >= NumEquip || character.Equip[k.slot] == id {
			continue
		}
		if cur := character.Equip[k.slot]; id < 0 && (cur < 0 || !storyItem[cur] && world.itemT().U8(cur, 6)&0x20 == 0) {
			continue // vlastní výbava hráče zůstává
		}
		if old := character.CHAR_GetEquipItem(k.slot); old != nil && world.itemT().U8(old.ID, 6)&0x20 == 0 {
			world.INVEN_SaveItem(old)
		}
		character.CHAR_SetEquipItem(k.slot, nil)
		if id >= 0 {
			character.CHAR_SetEquipItem(k.slot, world.ITEMSYSTEM_CreateItem(id))
		}
		character.CHAR_ResetAttrUpdatedAll()
	}
}

// storyEvent – příběhová událost (ne vedlejší, ne opakovatelná).
func (world *World) storyEvent(e int) bool {
	return world.evinfo().U8(e, 7)&6 == 0
}

// CheatCheckpoint – přesun příběhu na checkpoint i.
func (world *World) CheatCheckpoint(i int) string {
	if i < 0 || i >= len(StoryCheckpoints) {
		return ""
	}
	cp := StoryCheckpoints[i]
	if i == 0 {
		return world.CheatRestartStory()
	}
	defer world.because("checkpoint \"" + cp.Title + "\"")()
	events := world.Events
	if events.Cur >= 0 {
		world.EVTSYSTEM_UnloadEvent()
	}
	events.Choice, events.Popup, events.QuestDlg, events.NPCBox, events.NPCFunc = nil, "", nil, nil, nil
	events.Tint, world.MapEffect = nil, false // šedá vzpomínka (příkaz 50) a nádech přerušené události nezůstanou
	events.ChoiceID, events.pending = -1, -1
	if hero := world.PLAYER_pMainPlayer; hero != nil && world.PLAYER_pActivePlayer != hero {
		world.PLAYER_SetMainPlayer(hero) // hraje se zase za hrdinu
		hero.hidden = false
	}
	// události
	count := world.evinfo().Count
	for e := 0; e < count; e++ {
		if world.storyEvent(e) {
			world.EVTSYSTEM_SetEventState(e, e < cp.Next)
		}
	}
	// úkoly
	table, evtCond := world.qinfo(), world.Res.Game.T("EVTCOND")
	story := make([]bool, len(events.Quest))
	want := make([]int, len(events.Quest))
	for e := 0; e < count; e++ {
		if !world.storyEvent(e) {
			continue
		}
		for _, c := range world.evtCmds(e) {
			if c.cmd == 9 && c.id < len(story) {
				story[c.id] = true
			}
		}
	}
	for q := range want {
		if !story[q] {
			want[q] = int(events.Quest[q])
		}
	}
	party := []int{}
	for e := 0; e < cp.Next && e < count; e++ {
		if !world.storyEvent(e) {
			continue
		}
		for _, c := range world.evtCmds(e) {
			switch {
			case c.cmd == 9 && c.id < len(want) && c.o >= 0 && c.o <= 3:
				want[c.id] = c.o
			case c.cmd == 18 && c.o == ObjNPC && !containsInt(party, c.id):
				party = append(party, c.id)
			case c.cmd == 32 && c.o == ObjNPC:
				party = removeInt(party, c.id)
			}
		}
	}
	for e := 0; e < count; e++ { // podmínky odehraných událostí (úkoly odevzdané u NPC)
		if !world.EVTSYSTEM_GetEventState(e) {
			continue
		}
		first := world.evinfo().U16(e, 0)
		for k := first; k < first+world.evinfo().U8(e, 2); k++ {
			v, mask := int(evtCond.U32(k, 2)), evtCond.U8(k, 1)
			if evtCond.U8(k, 0) != 2 || v >= len(want) || !story[v] || mask>>uint(want[v])&1 != 0 {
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
	// úkoly odevzdávané u NPC (žádná událost je nesplní), na které už žádná neodehraná událost nečeká:
	// příběh šel dál, takže jsou splněné (jinak by po checkpointu visely rozběhnuté od začátku hry)
	closedByEvent := make([]bool, len(want))
	pending := make([]bool, len(want))
	for e := 0; e < count; e++ {
		for _, c := range world.evtCmds(e) {
			if c.cmd == 9 && c.o == QuestDone && c.id < len(want) {
				closedByEvent[c.id] = true
			}
		}
		if world.EVTSYSTEM_GetEventState(e) {
			continue
		}
		first := world.evinfo().U16(e, 0)
		for k := first; k < first+world.evinfo().U8(e, 2); k++ {
			if v := int(evtCond.U32(k, 2)); evtCond.U8(k, 0) == 2 && v < len(want) {
				pending[v] = true
			}
		}
	}
	for q := range want {
		if story[q] && (want[q] == QuestActive || want[q] == QuestReady) && !closedByEvent[q] && !pending[q] {
			want[q] = QuestDone
		}
	}
	// předpoklady (QUESTLINK): úkol, na který navazuje rozehraný nebo splněný, musel být splněný
	questLink := world.Res.Game.T("QUESTLINK")
	for changed := true; changed; {
		changed = false
		for q := range want {
			if want[q] == QuestNone || q >= table.Count {
				continue
			}
			for k := table.U16(q, 20); k < table.U16(q, 20)+table.U8(q, 22); k++ {
				if v, need := questLink.U16(k, 2), questLink.U8(k, 4); v < len(want) && story[v] && want[v] < need && need <= 3 {
					want[v], changed = need, true
				}
			}
		}
	}
	world.QUESTSYSTEM_pPool = nil
	for q, s := range want {
		events.Quest[q] = byte(s)
		if (s == QuestActive || s == QuestReady) && q < table.Count {
			world.QUESTSYSTEM_pPool = append(world.QUESTSYSTEM_pPool, &QuestProg{ID: q})
			if s == QuestReady && world.questType(q) != 1 && world.questType(q) != 2 {
				world.cheatFillQuest(q)
			}
		}
	}
	// vedlejší události jen s podmínkami na stav úkolů, které nové stavy splňují: ve hře by proběhly hned,
	// jakmile úkol ten stav dostal – jinak by se spustily na místě checkpointu (Faye s vlky z Poison Spider
	// Forest, událost 214, uprostřed Sanctuary)
	for e := 0; e < count; e++ {
		first, n := world.evinfo().U16(e, 0), world.evinfo().U8(e, 2)
		if world.storyEvent(e) || world.EVTSYSTEM_GetEventState(e) || n == 0 {
			continue
		}
		met := true
		for k := first; k < first+n && met; k++ {
			v := int(evtCond.U32(k, 2))
			met = evtCond.U8(k, 0) == 2 && v < len(want) && evtCond.U8(k, 1)>>uint(want[v])&1 != 0
		}
		if met {
			world.EVTSYSTEM_SetEventState(e, true)
		}
	}
	// polohy postav, skryté postavy a jména ze všech odehraných událostí
	events.CharLoc, events.Trash, events.NameHide = nil, nil, map[[2]int]bool{}
	events.EventBGM = -1
	world.SOLO_End() // družina z části bez hrdiny zpět
	world.mercBlock = false
	for e := 0; e < count; e++ {
		if world.EVTSYSTEM_GetEventState(e) {
			world.replayLocations(e)
		}
	}
	// úkolové předměty
	for b := range world.Inventory.Slots {
		for s, item := range world.Inventory.Slots[b] {
			if item != nil && (b == QuestBag || world.ITEMSYSTEM_IsQuestItem(item.ID)) {
				world.Inventory.Slots[b][s] = nil
			}
		}
	}
	for e := 0; e < cp.Next && e < count; e++ {
		if !world.storyEvent(e) {
			continue
		}
		for _, c := range world.evtCmds(e) {
			switch {
			case c.cmd == 17 && world.ITEMSYSTEM_IsQuestItem(c.id):
				world.INVEN_SaveItemData(c.id, 1)
			case c.cmd == 68 && c.id != 0 && world.ITEMSYSTEM_IsQuestItem(c.id):
				world.INVEN_RemoveItemData(c.id, min(c.p&0xffff, world.INVEN_GetItemCount(c.id)))
			}
		}
	}
	// mapa a družina
	if err := world.MAP_Load(cp.Map); err != nil {
		return err.Error()
	}
	if x, y, ok := world.MAP_FindMapLinkAsOutMap(cp.Toward); cp.Toward >= 0 && ok {
		world.PlacePlayer(x/tile, y/tile)
	} else {
		world.PlacePlayer(world.Map.W/2, world.Map.H/2)
	}
	for _, member := range append([]*Char(nil), world.PARTY_pChar...) {
		if member.Kind == KindNPC && !member.merc && !containsInt(party, member.Data) {
			world.PARTY_ExcludeEvent(member) // čeká mimo družinu, nesmaže se
			world.CHARSYSTEM_Remove(member)
		}
	}
	for _, id := range party {
		character := world.companionOf(id)
		if character == nil {
			character = world.NewNPC(id)
			if hero := world.PLAYER_pMainPlayer; hero != nil && hero.Level-2 > character.Level {
				character.CHAR_SetLevel(hero.Level - 2)
				character.HP, character.MP = character.CHAR_GetAttr(AttrMaxHP), character.CHAR_GetAttr(AttrMaxMP)
			}
		}
		if world.inParty(character) {
			continue
		}
		if len(world.PARTY_pChar) >= MaxParty-1 {
			world.PARTY_MakeRoomForStory()
		}
		character.hidden, character.removed, character.situation = false, false, 0
		world.PARTY_IncludeEvent(character)
	}
	world.checkpointEquip(cp.Next)
	world.placeParty()
	world.MAPSYSTEM_RefreshQuestLink()
	log.Printf("checkpoint: %s (event %d, map %d)", cp.Title, cp.Next, cp.Map)
	return fmt.Sprintf("Story moved to: %s", cp.Title)
}

// replayLocations – příkazy události, které mění polohy postav (33–35), skryté postavy (38–39) a jména (63–64).
func (world *World) replayLocations(e int) {
	events := world.Events
	objType, objID := 0, 0
	for _, c := range world.evtCmds(e) {
		p16 := c.p & 0xffff
		switch c.cmd {
		case 33:
			objType, objID = c.o, c.id
		case 34:
			world.CHARLOCSYSTEM_Add(CharLoc{Type: objType, ID: objID, Map: c.id, X: p16 >> 8 & 0xff, Y: p16 & 0xff, Action: c.o})
		case 35:
			world.CHARLOCSYSTEM_Remove(c.o, c.id)
		case 38:
			world.MAPTRASHSYSTEM_Add(p16, c.o, c.id)
		case 39:
			world.MAPTRASHSYSTEM_Remove(p16, c.o, c.id)
		case 63:
			events.NameHide[[2]int{c.o, c.id}] = true
		case 64:
			delete(events.NameHide, [2]int{c.o, c.id})
		}
	}
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func removeInt(list []int, v int) []int {
	out := list[:0]
	for _, x := range list {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}
