package game

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"inotia3/res"
)

const (
	TickMS    = 66  // APPINFO_SetTimer(66): jeden herní tick
	ViewW     = 480 // výchozí velikost pohledu (obrazovka originálu)
	ViewH     = 320
	tile      = res.TileSize
	moveSpeed = 8 // atribut 37 (ATTRINIT: 8 px za tick)
)

// World – stav herního světa: mapa, postavy, kamera.
type World struct {
	Res           *res.Res
	MAP_nID       int
	Map           *res.Map
	Layers        *res.MapLayers
	MAP_nBaseInfo []byte              // MAP_nBaseInfo
	PotionSlots   [NumPotionSlots]int // rychlé lektvary (klávesy R a T): ID předmětu, 0 = prázdné

	PLAYER_pActivePlayer *Char
	CHARSYSTEM_pPool     []*Char // všechny postavy na mapě včetně hráče

	MAP_nFocusX, MAP_nFocusY int         // MAP_nFocusX/Y (střed pohledu)
	GOBJSYSTEM_pList         []*GOBJ     // kruhy na vodě
	popupQueue               []*POPUPMSG // okna čekající na zavření aktuálního
	viewW, viewH             int         // velikost pohledu v px (okno hry, nejméně ViewW × ViewH)
	focusBX, focusEX         int
	focusBY, focusEY         int

	Tick    int
	Message string // krátká zpráva pro hráče (např. jméno NPC)
	msgTime int

	Effects                  []Effect
	EFFECTSYSTEM_pTopList    []*EFFECT       // EFFECTSYSTEM_pTopList
	EFFECTSYSTEM_pGroundList []*EFFECT       // EFFECTSYSTEM_pGroundList
	EFFECTSYSTEM_pDamage     []*EFFECTDAMAGE // EFFECTSYSTEM_pDamage
	ACTTRANSSYSTEM_pPool     []*ACTTRANS     // ACTTRANSSYSTEM_pPool (max. 32)
	MiniMap                  *MiniMap        // gMinimap
	PopupMsg                 *POPUPMSG       // otevřené okno POPUPMSG

	gPortalType           int // druh portálového dungeonu (100 lov, 101 boss, 102 poklad)
	gPortalPrevMapID      int // mapa, odkud hráč do portálu vstoupil
	gPrevDungeonMapX      int // dlaždice návratu
	gPrevDungeonMapY      int
	MAPSYSTEM_pSaveNotice map[int]bool // MAPSYSTEM_pSaveNotice: upozornění „zde se neukládá“ už viděno

	HATESYSTEM_pPool      []*HATE // HATESYSTEM_pPool
	PLAYER_nHate          int     // PLAYER_nHate (0–3)
	PLAYER_nHateWaitFrame int     // PLAYER_nHateWaitFrame
	CHECKTIME_nLifeTick   int     // CHECKTIME_nLifeTick
	MAP_nShakeType        int     // MAP_nShakeType
	MAP_nShakeFrame       int     // MAP_nShakeFrame
	ShakeX, ShakeY        int     // posun pohledu při otřesu (MAP_ProcessShake)
	GENSYSTEM_pPool       []*generator

	MAPITEMSYSTEM_pPool      []*MapItem // MAPITEMSYSTEM
	talkBlockTick            int        // do tohoto ticku nejde otevřít nabídku NPC (po proměně příšery)
	WEATHERSYSTEM_pPool      []*WEATHER // mraky nad mapou
	WeatherOn                bool       // APPINFO_GetWeather: počasí zapnuté v nastavení
	Inventory                *Inventory // INVEN
	CHECKTIME_nPotionTick    int        // CHECKTIME_nPotionTick
	CHECKTIME_nBuffItemTick  int        // CHECKTIME_nBuffItemTick
	CHECKTIME_nReviveTick    int        // port: odpočet svitků oživení
	CHECKTIME_nFreeWillTick  int        // CHECKTIME_nFreeWillTick (předmět 878)
	CHECKTIME_nSiegeItemTick int        // CHECKTIME_nSiegeItemTick (předmět 879)

	// události
	Events                *EventSys
	questEvtCache         [][]int         // cheaty: události měnící stav úkolu (questEvents)
	Haptics               []Haptic        // vibrace ovladače čekající na předání (TakeHaptics)
	Companions            map[int]*Char   // každý jednou hraný společník (NPC → postava), nikdy se nemaže
	partyWhy              string          // důvod změny družiny pro výpis (because)
	quietParty            bool            // načítání hry: změny družiny se nevypisují
	cheatNPCs             map[int]*Char   // cheaty: náhled dosud nehraných společníků (jméno, třída)
	animStarts            map[[2]int]bool // začátky animací akcí (skupina, animace) – animDirOffset
	PLAYER_pMainPlayer    *Char           // hrdina (postava zvolené třídy); Player je hlavní ovládaná postava
	HeroName              string          // jméno hrdiny (text 2932: Lucio)
	PLAYER_pNearNPC       *Char           // nejbližší NPC u hráče (CHAR_CheckActivePlayerNear)
	bossEffects           []delayedCall   // odložené akce bossů (SIMPLENOTIFIER: výkřiky, plameny)
	NPCName               NPCNameTag      // jméno NPC nahoře při přiblížení (INSTANTMSG typ 4)
	Stats                 Stats           // statistiky a zabití pro bestiář (ukládají se)
	CheatGod              bool            // F11: družina nedostává poškození
	CheatOneHit           bool            // F11: nepřátelé padnou jednou ranou
	CheatMana             bool            // F11: dovednosti družiny nestojí manu
	CheatNoCooldown       bool            // F11: dovednosti družiny bez odpočtu
	CheatExp              bool            // F11: zkušenosti za příšery ×3
	Difficulty            int             // port: obtížnost (Difficulties), volí se u nové hry, mění v Options
	CheatDrops            bool            // F11: šance na kořist ×5
	CheatSureUpgrade      bool            // F11: zesílení a kovadlina vždy uspějí
	Bubbles               []*Bubble
	MapEffect             bool // MAP_SetEffect
	PARTY_pChar           []*Char
	mercBlock             bool
	camChar               *Char // kamera sleduje postavu (nil = pevný bod FocusX/Y)
	camTX                 int
	camTY                 int
	camMoving             bool
	lastTile              [3]int // mapa, dlaždice hráče (pro spouštění událostí při pohybu)
	talkIdx               map[int]int
	QUESTSYSTEM_pPool     []*QuestProg // QUESTSYSTEM_pPool
	shopStatic            map[int][]*ShopEntry
	shopMarkup            map[int]int // přirážka obchodu (pouliční prodavač), platí jako shopStatic do změny mapy
	MIXSYSTEM_pRecipeBook []byte      // MIXSYSTEM_pRecipeBook
	boxLocs               [][2]int    // MAP_AddBoxLocation (objekt 0xA0)
	wellLocs              [][2]int    // MAP_AddWellLocation (objekt 0x4A)
	nextUID               int
	Gamma                 []int        // CHARBOSS gamma filtr: ztmavení obrazovky po ticích
	MINELEVEL_nGrade      int          // MINELEVEL_nGrade: obtížnost Carp Deity Dungeon (0–2)
	pendingLink           *res.MapLink // přechod čekající na volbu obtížnosti
	trail                 [][2]int     // stopa ovládané postavy (body po ≤ 8 px), po ní jde družina (followTrail)
	trailTick, trailMap   int
	trailOwner            *Char
	OnMineLevel           func()       // GAMESTATE stav 50: nabídka obtížnosti
	MAPPREVLINK_Info      [4]int       // MAPPREVLINK_Info: mapa, x, y (dlaždice), směr před poslední změnou mapy
	Roster                []*Char      // společníci mimo družinu (Mercenary Manager)
	Held                  []*Char      // společníci z příběhu, které událost odpojila (příkaz 32): slot žoldnéře s bitem 2
	Solo                  []*Char      // družina hrdiny po dobu části bez hrdiny (příkazy 54 / 55)
	Newbie                *Char        // nováček v Mercenary Lobby
	recruited             map[int]bool // najatí žoldnéři (NPC se už na mapě neobjeví)

	// OnBGM přehraje hudbu (−1 = zastavit), OnBanner ukáže jméno mapy.
	OnBGM     func(i int)
	OnAmbient func(name string) // smyčka zvuků prostředí ("" = ticho)
	OnBanner  func(s string)
	// OnQuestChange – změna stavu úkolu (pro hlášky v rozhraní).
	OnQuestChange func(q, s int)
	OnQuestMsg    func(s string)
	// OnSound přehraje zvukový efekt podle jména souboru (SOUNDEFFECT).
	OnSound func(name string)
	// OnSoundVol – totéž s hlasitostí v procentech (SOUNDSYSTEM_PlayWithVolume).
	OnSoundVol func(name string, vol int)
	buffNames  map[int]string // buffName: buff → jméno dovednosti, která ho dává (líně)
}

func NewWorld(resources *res.Res) *World {
	world := &World{Res: resources, MAP_nID: -1, Inventory: &Inventory{}, Events: newEventSys(resources), viewW: ViewW, viewH: ViewH}
	world.HeroName = resources.Text.Get(2932)
	return world
}

func (world *World) String() string {
	return fmt.Sprintf("mapa %d (%s) hráč %d,%d", world.MAP_nID, world.Res.MapName(world.MAP_nID), world.PLAYER_pActivePlayer.X, world.PLAYER_pActivePlayer.Y)
}

// SetViewSize – velikost pohledu podle okna; meze kamery se přepočtou.
func (world *World) SetViewSize(w, h int) {
	if w == world.viewW && h == world.viewH {
		return
	}
	world.viewW, world.viewH = w, h
	if world.Map != nil {
		world.MAP_SetInformation()
		world.MAP_SetFocus(world.MAP_nFocusX, world.MAP_nFocusY)
	}
}

// ViewSize – velikost pohledu v px.
func (world *World) ViewSize() (int, int) { return world.viewW, world.viewH }

// Startovní pozice nové hry: úvodní událost 0 načte mapu 10 (Ruined Village) a hráče
// postaví na dlaždici (15, 47) – EVENTDATA 11 (příkaz 10) a 97 (příkaz 6).
const (
	StartMap = 10
	StartX   = 15
	StartY   = 47
)

// GAME_StartNewGame – hrdina zvolené třídy, startovní inventář a úvodní událost 0
// (prolog za Lasiela, pak se hrdina probudí v Carnii).
func GAME_StartNewGame(resources *res.Res, slot, class int) (*Session, error) {
	world := NewWorld(resources)
	hero := world.NewPlayer(class)
	hero.hidden = true
	world.PLAYER_pMainPlayer, world.PLAYER_pActivePlayer = hero, hero
	world.INVEN_Initialize()
	world.EVTSYSTEM_SetReady(0)
	return &Session{World: world, Slot: slot, started: time.Now()}, nil
}

// GAMEPLAY_CheckMapLink – přechod na jinou mapu z dané dlaždice v daném směru.
func (world *World) GAMEPLAY_CheckMapLink(character *Char) *res.MapLink {
	tx, ty := character.X>>4, character.Y>>4
	if world.cellInfo(tx, ty)&infoLink == 0 {
		return nil
	}
	for i := range world.Map.Links {
		link := &world.Map.Links[i]
		req := (link.Target >> 13) & 7
		if link.X == tx && link.Y == ty && (req == character.Dir || req == 4) {
			return link
		}
	}
	return nil
}

// GAMEPLAY_GoMapLink – přejde přechodem na jinou mapu.
func (world *World) GAMEPLAY_GoMapLink(link *res.MapLink) error {
	target := link.Target & 0x3ff
	dir := (link.Target >> 10) & 7
	if world.MAP_nID == MercLobby && world.MAPPREVLINK_Info[0] != MercLobby { // z Mercenary Lobby zpět, odkud hráč přišel
		pl := world.MAPPREVLINK_Info
		link = &res.MapLink{A: pl[1], B: pl[2], Target: pl[0] | pl[3]<<10}
		target, dir = pl[0], pl[3]
	}
	if err := world.MAP_Load(target); err != nil && world.Map == nil {
		return err
	}
	player := world.PLAYER_pActivePlayer
	player.X, player.Y = link.A*tile+8, link.B*tile+8
	player.PX, player.PY = player.X, player.Y
	if dir < 4 {
		player.Dir = dir
	}
	world.MAP_SetFocus(player.X, player.Y)
	world.placeParty()
	return nil
}

// ---------- Carp Deity Dungeon (MINELEVEL) ----------

// MAPSYSTEM_IsDifficulty – mapy 206–209, 211 a 213.
func MAPSYSTEM_IsDifficulty(id int) bool {
	d := id - 206
	return d >= 0 && d <= 7 && 0xaf>>d&1 != 0
}

func (world *World) symbol(i int) string {
	return res.CleanText(world.Res.Text.Get(world.Res.Game.T("SYMBOL").U16(i, 0)))
}

// textDataRaw – TEXTDATA[i] bez úprav (může obsahovat %s).
func (world *World) textDataRaw(i int) string {
	return world.Res.Text.Get(world.Res.Game.T("TEXTDATA").U16(i, 0))
}

// textData – TEXTDATA[i] (systémové hlášky).
func (world *World) textData(i int) string {
	return res.CleanText(world.Res.Text.Get(world.Res.Game.T("TEXTDATA").U16(i, 0)))
}

// TextData – řetězec z TEXTDATA.
func (world *World) TextData(i int) string { return world.textData(i) }

func MATH_GetRandom(lo, hi int) int {
	if hi <= lo {
		return lo
	}
	return lo + rand.Intn(hi-lo+1)
}

func MATH_Abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// MATH_Sin100 / MATH_Cos100 – sinus a kosinus ×100 (úhel ve stupních).
func MATH_Sin100(deg int) int {
	return int(math.Round(math.Sin(float64(deg)*math.Pi/180) * 100))
}

func MATH_Cos100(deg int) int { return MATH_Sin100(deg + 90) }

// MATH_GetDistance – přibližná eukleidovská vzdálenost (osmiúhelníková aproximace).
func MATH_GetDistance(x1, y1, x2, y2 int) int {
	a, b := MATH_Abs(x1-x2), MATH_Abs(y1-y2)
	m := min(a, b)
	return a + b - m>>1 - m>>2 + m>>3
}

// UTIL_Calculate – použije operaci op na hodnotu (tabulky STATUS apod.).
func UTIL_Calculate(op, cur, val int) int {
	switch op {
	case 1:
		return val
	case 2:
		return cur + val
	case 3:
		return cur - val
	case 4:
		return cur * val
	case 5:
		if val == 0 {
			return cur
		}
		return cur / val
	case 6:
		return cur * val / 1000
	case 7:
		return cur * (val + 1000) / 1000
	case 8:
		return cur * (1000 - val) / 1000
	case 9:
		r := 1
		for i := 0; i < val; i++ {
			r *= cur
		}
		return r
	}
	return cur
}

// Rect – obdélník [X0,X1]×[Y0,Y1].
type Rect struct{ X0, Y0, X1, Y1 int }

// UTIL_GetIntersectionArea – překryv dvou obdélníků.
func (a Rect) UTIL_GetIntersectionArea(b Rect) int {
	w := min(a.X1, b.X1) - max(a.X0, b.X0)
	h := min(a.Y1, b.Y1) - max(a.Y0, b.Y0)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

func dirStep(x, y, dir, n int) (int, int) {
	switch dir {
	case DirDown:
		y += n
	case DirLeft:
		x -= n
	case DirUp:
		y -= n
	case DirRight:
		x += n
	}
	return x, y
}

// tilePos – parametr polohy: horní bajt X, dolní Y (dlaždice) → střed dlaždice v pixelech.
func tilePos(p int) (int, int) { return (p>>8&0xff)*16 + 8, (p&0xff)*16 + 8 }

// UTIL_PlayDice – průměr dvou hodů kostkou a–b.
func UTIL_PlayDice(a, b int) int {
	if a > b {
		a, b = b, a
	}
	return (MATH_GetRandom(a, b) + MATH_GetRandom(a, b)) / 2
}

func sign(v int) int {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// CAL_Calculate – vyhodnotí vzorec v postfixové notaci z memorytext_e (např. "a2*40 15a*+").
// Čísla odděluje mezera, proměnné a, b, c jsou vars[0..2], operátory + - * / % ^.
func CAL_Calculate(expr string, vars ...int) int {
	var st []int
	pop := func() int {
		if len(st) == 0 {
			return 0
		}
		v := st[len(st)-1]
		st = st[:len(st)-1]
		return v
	}
	for i := 0; i < len(expr); {
		ch := expr[i]
		i++
		switch {
		case ch == ' ':
		case ch >= '0' && ch <= '9':
			n := int(ch - '0')
			for i < len(expr) && expr[i] >= '0' && expr[i] <= '9' {
				n = n*10 + int(expr[i]-'0')
				i++
			}
			st = append(st, n)
		case ch >= 'a' && ch <= 'z':
			k := int(ch - 'a')
			if k >= len(vars) {
				return 0
			}
			st = append(st, vars[k])
		case ch == '+':
			b := pop()
			st = append(st, pop()+b)
		case ch == '-':
			b := pop()
			st = append(st, pop()-b)
		case ch == '*':
			b := pop()
			st = append(st, pop()*b)
		case ch == '/':
			b := pop()
			if b == 0 {
				return 0
			}
			st = append(st, pop()/b)
		case ch == '%':
			b := pop()
			if b == 0 {
				return 0
			}
			st = append(st, pop()%b)
		case ch == '^':
			b, a := pop(), pop()
			r := 1
			for k := 0; k < b; k++ {
				r *= a
			}
			st = append(st, r)
		}
	}
	return pop()
}

// formula vrátí vzorec z memorytext_e.
func (world *World) formula(textID int) string { return world.Res.EText.Get(textID) }

// express – vzorec z tabulky EXPRESS.
func (world *World) express(i int, vars ...int) int {
	return CAL_Calculate(world.formula(world.Res.Game.T("EXPRESS").U16(i, 0)), vars...)
}

// Peníze jsou celé číslo v měďácích: 100 Copper = 1 Silver, 100 Silver = 1 Gold.

// MONEY_GetGold vrátí počet zlatých.
func MONEY_GetGold(money int) int { return money / 10000 }

// MONEY_GetSilver vrátí počet stříbrných (0–99).
func MONEY_GetSilver(money int) int { return money / 100 % 100 }

// MONEY_GetCooper vrátí počet měďáků (0–99).
func MONEY_GetCooper(money int) int { return money % 100 }

// MONEY_GetAmount složí částku ze zlatých, stříbrných a měďáků.
func MONEY_GetAmount(gold, silver, copper int) int { return gold*10000 + silver*100 + copper }

// MONEY_Text vypíše částku slovy, jen nenulové mince („1 Gold 5 Copper“; nula = „0 Copper“).
func MONEY_Text(money int) string {
	var parts []string
	for _, c := range []struct {
		n    int
		name string
	}{{MONEY_GetGold(money), "Gold"}, {MONEY_GetSilver(money), "Silver"}, {MONEY_GetCooper(money), "Copper"}} {
		if c.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c.n, c.name))
		}
	}
	if len(parts) == 0 {
		return "0 Copper"
	}
	return strings.Join(parts, " ")
}

// WIPEOUT_UseItem – Resurrection Prayer (předmět 880) po porážce: celá družina ožije s plným zdravím.
func (world *World) WIPEOUT_UseItem() bool {
	b, s := world.INVEN_FindItemSlot(ItemResPrayer)
	if b < 0 {
		return false
	}
	world.INVEN_RemoveItem(b, s, 1)
	for _, character := range world.PartyMembers() {
		world.CHARSYSTEM_Revive(character, 100)
	}
	return true
}

// Revive – oživení hráče (po porážce) s plným zdravím na místě, kde stojí.
func (world *World) Revive() {
	player := world.PLAYER_pActivePlayer
	player.combat = combatState{}
	player.HP, player.MP = player.CHAR_GetAttr(AttrMaxHP), player.CHAR_GetAttr(AttrMaxMP)
	player.Action, player.Frame = ActStand, 0
}

// REVIVER_Process – Spirit Healer (NPC funkce 36): nikdo mrtvý → TEXTDATA 23; oživení zdarma hned,
// jinak otázka TEXTDATA 37 s cenou (POPUPMSG_CreateYesNOFromTextData(37, 2, REVIVER_PressOK)).
func (world *World) REVIVER_Process() {
	dead := world.DeadMembers()
	if len(dead) == 0 {
		world.POPUPMSG_CreateOKFromTextData(23, nil)
		return
	}
	cost := world.PARTY_GetReviveCost()
	if cost == 0 {
		world.REVIVER_Revive()
		return
	}
	world.POPUPMSG_CreateYesNOFromTextData(37, func() { world.REVIVER_PressOK(cost) })
	world.PopupMsg.Money = cost
}

// REVIVER_PressOK – zaplatí a oživí, jinak TEXTDATA 6 (málo peněz).
func (world *World) REVIVER_PressOK(cost int) {
	if world.Inventory.Money < cost {
		world.POPUPMSG_CreateOKFromTextData(6, nil)
		return
	}
	world.Inventory.Money -= cost
	world.REVIVER_Revive()
}

// REVIVER_Revive – GAMESTATE_ProcessRevive: mrtví členové ožijí u ovládané postavy se 100 % HP/MP
// a ovládání se vrátí hlavní postavě.
func (world *World) REVIVER_Revive() {
	for _, member := range world.DeadMembers() {
		world.CHARSYSTEM_Revive(member, 100)
	}
	if main := world.PLAYER_pMainPlayer; main != nil && world.PLAYER_pActivePlayer != main && main.Alive() && world.inParty(main) {
		world.PARTY_SetActivePlayer(main)
	}
	world.playSE("UI_Skill")
}

// SOUNDSYSTEM_Play_BGM_AMBIENT_CURRENT – zvuky prostředí (MAPINFO+6) a hudba (MAPINFO+8) aktuální mapy
// (MAP_Load, ProcessSoundResume). Mapa bez hudby (−1) hudbu ZASTAVÍ – jen zvuky prostředí; nenechá hrát
// skladbu z předchozí mapy. Běží-li hudba události (příkaz 76), hraje dál ona.
func (world *World) SOUNDSYSTEM_Play_BGM_AMBIENT_CURRENT() {
	if world.Map == nil || world.MAP_nID < 0 {
		return
	}
	if world.Events.EventBGM >= 0 {
		world.SOUNDSYSTEM_PlayBGM(world.Events.EventBGM)
		return
	}
	mapInfo := world.Res.Game.T("MAPINFO")
	if world.OnAmbient != nil {
		name := ""
		if a := mapInfo.S16(world.MAP_nID, 6); a >= 0 {
			if soundEffect := world.Res.Game.T("SOUNDEFFECT"); a < soundEffect.Count {
				name = world.Res.EText.Get(soundEffect.U16(a, 0))
			}
		}
		world.OnAmbient(name)
	}
	world.SOUNDSYSTEM_PlayBGM(mapInfo.S8(world.MAP_nID, 8))
}

// SOUNDSYSTEM_PlayBGM – hudba i (SOUNDBGM), −1 = zastavit (SOUNDSYSTEM_StopBGM). Stejná skladba se nerestartuje.
func (world *World) SOUNDSYSTEM_PlayBGM(i int) {
	if world.OnBGM != nil {
		world.OnBGM(i)
	}
}

// SOUNDSYSTEM_Play – přehraje zvukový efekt i (SOUNDEFFECT).
func (world *World) SOUNDSYSTEM_Play(i int) {
	if world.OnSound == nil {
		return
	}
	soundEffect := world.Res.Game.T("SOUNDEFFECT")
	if i >= 0 && i < soundEffect.Count {
		name := world.Res.EText.Get(soundEffect.U16(i, 0))
		world.OnSound(name)
		world.Haptics = append(world.Haptics, hapticBySound[name]...) // záchvěv ke zvuku
	}
}

func (world *World) playSE(name string) {
	if world.OnSound != nil {
		world.OnSound(name)
	}
}

// SOUNDSYSTEM_PlayWithVolume – zvuk s hlasitostí 0–100.
func (world *World) SOUNDSYSTEM_PlayWithVolume(i, vol int) {
	if world.OnSoundVol == nil {
		world.SOUNDSYSTEM_Play(i)
		return
	}
	soundEffect := world.Res.Game.T("SOUNDEFFECT")
	if i >= 0 && i < soundEffect.Count {
		world.OnSoundVol(world.Res.EText.Get(soundEffect.U16(i, 0)), vol)
	}
}

// ---------- VIBRATION: vibrace telefonu ----------
//
// CS_mdaVibrator(síla, délka ms) spouští vibrační motor telefonu; na počítači nic nedělá.
// Síla vibrací je v nastavení (APPINFO_GetVibration, 0 = vypnuto).

// APPINFO_nVibration – nastavení vibrací (0 vypnuto, 1–3 síla).
var APPINFO_nVibration = 1

// APPINFO_GetVibration – síla vibrací z nastavení (0 = vypnuto).
func APPINFO_GetVibration() int { return APPINFO_nVibration }

// CS_mdaVibrator – volání vibračního motoru.
func CS_mdaVibrator(strength, ms int) {
	// android/iphone: zde bude volání platformy – Android Vibrator.vibrate(ms) /
	// iOS UIImpactFeedbackGenerator (AudioServicesPlaySystemSound(kSystemSoundID_Vibrate)).
	// Na macOS/Windows se nic neděje.
	_, _ = strength, ms
}

// VIBRATION_Play – krátká vibrace úměrná síle v (ACTDATA+11, kritický zásah 3).
func VIBRATION_Play(v int) {
	if n := APPINFO_GetVibration(); n != 0 {
		CS_mdaVibrator(60, v*n*5)
	}
}

// VIBRATION_ForcePlay – vibrace bez ohledu na sílu z nastavení (jen když nejsou vypnuté).
func VIBRATION_ForcePlay(v int) {
	if APPINFO_GetVibration() != 0 {
		CS_mdaVibrator(50, v*8)
	}
}

// VIBRATION_On – vibrace dané délky.
func VIBRATION_On(ms int) {
	if APPINFO_GetVibration() != 0 {
		CS_mdaVibrator(60, ms)
	}
}

// VIBRATION_OnEx – vibrace dané délky a síly (0–100).
func VIBRATION_OnEx(ms, strength int) {
	if APPINFO_GetVibration() != 0 {
		CS_mdaVibrator(min(max(strength, 0), 100), ms)
	}
}

// VIBRATION_Off – zastaví vibrace.
func VIBRATION_Off() { CS_mdaVibrator(0, 0) }

// ---------- vibrace ovladače (originál je nemá – přání hráče) ----------
//
// Hra jen sbírá požadavky (world.Haptics), app je předá ovladači. Strong = těžký motor (nízké, hluboké
// dunění), Weak = lehký motor (vysoké, ostré bzučení); poměr obou dává „výšku“, Ms délku, síla 0–1.

// Haptic – jeden záchvěv: síla obou motorů, délka a zpoždění (dvojité pulzy).
type Haptic struct {
	Strong, Weak float64
	Ms, DelayMs  int
}

// Rumble – přidá záchvěv.
func (world *World) Rumble(strong, weak float64, ms, delayMs int) {
	world.Haptics = append(world.Haptics, Haptic{Strong: strong, Weak: weak, Ms: ms, DelayMs: delayMs})
}

// TakeHaptics – app si vyzvedne čekající záchvěvy.
func (world *World) TakeHaptics() []Haptic {
	out := world.Haptics
	world.Haptics = nil
	return out
}

// hapticBySound – zvuky výbuchů, dopadů a úderů, které se mají cítit (SOUNDEFFECT podle jména).
var hapticBySound = map[string][]Haptic{
	"Wizard_Boom":                 {{Strong: 1.0, Weak: 0.6, Ms: 380}},                                                   // velký výbuch: plné dunění
	"Weapon_Fireball_Damage":      {{Strong: 0.6, Weak: 0.45, Ms: 180}},                                                  // dopad ohnivé koule
	"Babarian_Stump":              {{Strong: 0.9, Weak: 0.15, Ms: 260}},                                                  // dupnutí do země: hluboký úder
	"Babarian_Titan_Attack":       {{Strong: 0.7, Weak: 0.2, Ms: 200}},                                                   // drtivý úder
	"Templar_Fury_of_Heaven":      {{Strong: 0.7, Weak: 0.5, Ms: 420}},                                                   // dopad z nebe
	"Archer_Rain_of_Arrow":        {{Strong: 0.15, Weak: 0.5, Ms: 300}},                                                  // déšť šípů: drobné rychlé bušení
	"Wizard_Lightening":           {{Strong: 0.15, Weak: 0.9, Ms: 170}},                                                  // blesk: ostré vysoké zabzučení
	"Rouge_Smoke_Boom":            {{Strong: 0.3, Weak: 0.3, Ms: 120}},                                                   // dýmovnice: tlumené pufnutí
	"Monster_Dragon_Attack":       {{Strong: 0.8, Weak: 0.3, Ms: 260}},                                                   // drak
	"Monster_Dragon_Death":        {{Strong: 1.0, Weak: 0.4, Ms: 600}},                                                   // pád draka
	"Monster_Golem_type_Attack":   {{Strong: 0.6, Weak: 0.1, Ms: 200}},                                                   // golem: těžký úder
	"Monster_Golem_type_Death":    {{Strong: 0.8, Weak: 0.1, Ms: 380}},                                                   // rozpad golema
	"Monster_Mammoth_type_Attack": {{Strong: 0.6, Weak: 0.1, Ms: 220}},                                                   // mamut
	"Monster_Mammoth_type_Death":  {{Strong: 0.8, Weak: 0.2, Ms: 420}},                                                   // pád mamuta
	"Common_LevelUp":              {{Strong: 0.15, Weak: 0.5, Ms: 90}, {Strong: 0.25, Weak: 0.7, Ms: 140, DelayMs: 160}}, // dvojitý radostný pulz
	"Common_GameOver":             {{Strong: 0.7, Weak: 0.1, Ms: 900}},                                                   // dlouhé ztěžklé dunění
}

// LightColor – barva světelné lišty ovladače pro ovládanou postavu: podle třídy, některé postavy z příběhu
// mají vlastní (Ameli růžová, Lasiel tyrkysová).
func (character *Char) LightColor() (r, g, b uint8) {
	// čisté barvy, které lišta ukáže věrně: žlutá, zelená, červená, modrá, bílá (černá = zhasnuto, ne)
	var (
		red    = [3]uint8{255, 0, 0}
		yellow = [3]uint8{255, 170, 0}
		green  = [3]uint8{0, 255, 0}
		blue   = [3]uint8{0, 40, 255}
		white  = [3]uint8{255, 255, 255}
	)
	c := white
	if character.Kind == KindNPC {
		switch character.Data {
		case 39: // Ameli
			c = yellow
		case 283: // Lasiel
			c = blue
		}
		return c[0], c[1], c[2]
	}
	colors := [...][3]uint8{
		red,    // Barbarian
		yellow, // Templar
		green,  // Rogue
		green,  // Shadow Hunter
		white,  // Priest
		blue,   // Arch Mage
	}
	if character.Class >= 0 && character.Class < len(colors) {
		c = colors[character.Class]
	}
	return c[0], c[1], c[2]
}

// Difficulty – obtížnost (port), vše v % (Easy = originál): DamageTaken přijaté poškození družiny, Drop šance
// na výbavu, různé a pevnou kořist, Money částka peněz z příšer, Unique šance na unikát, Exp zkušenosti.
// Hardcore: družina nemá regeneraci HP, porážka smaže uloženou hru; volí se jen u nové hry.
type Difficulty struct {
	Name                                  string
	DamageTaken, Drop, Money, Unique, Exp int
	Hardcore                              bool
}

// Difficulties – Easy, Normal, Hard, Hardcore (index = World.Difficulty, uložený v hře).
var Difficulties = []Difficulty{
	{"Easy", 100, 100, 100, 100, 100, false},
	{"Normal", 130, 125, 115, 130, 100, false},
	{"Hard", 170, 160, 130, 175, 100, false},
	{"Hardcore", 170, 200, 150, 220, 120, true},
}

// Hardcore – hra na obtížnost Hardcore.
func (world *World) Hardcore() bool { return Difficulties[world.Difficulty].Hardcore }
