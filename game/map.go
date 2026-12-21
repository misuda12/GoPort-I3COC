package game

import (
	"container/heap"
	"image"
	"image/color"
	"slices"
	"sort"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"

	"inotia3/res"
)

// MAP_LoadLayer – vytvoří generátory podle objektů typu 2 na mapě (MAP_LoadLayer → GENSYSTEM_Add).
//
// V portálových dungeonech se příšery z mapy nahradí podle města, odkud hráč přišel: v Boss/Treasure
// portálu jednorázově (bez obnovy), v Hunting Grounds generátorem s dobou obnovy původní příšery.
func (world *World) MAP_LoadLayer() {
	world.GENSYSTEM_pPool = nil
	monData := world.Res.Game.T("MONDATA")
	rep := world.MAP_PortalMonster()
	for _, object := range world.Map.Objects {
		if object.Kind != 2 || object.ID >= monData.Count || world.MAPTRASHSYSTEM_Find(world.MAP_nID, ObjMonster, object.ID) {
			continue
		}
		id := object.ID
		if rep >= 0 && rep < monData.Count {
			if world.gPortalType == PortalBoss || world.gPortalType == PortalTreasure {
				monster := world.NewMonster(rep)
				monster.X, monster.Y, monster.PX, monster.PY = object.X*16, object.Y*16, object.X*16, object.Y*16
				monster.combat.homeX, monster.combat.homeY = monster.X, monster.Y
				world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, monster)
				continue
			}
			id = rep
		}
		spawner := &generator{kind: GenMonster, id: id, tx: object.X, ty: object.Y, respawn: max(monData.U8(object.ID, 22), 1)}
		world.GENSYSTEM_pPool = append(world.GENSYSTEM_pPool, spawner)
		world.GENSYSTEM_Produce(spawner)
	}
}

// MAP_MoveFocus – plynulý posun pohledu (12 px za tick).
func (world *World) MAP_MoveFocus() {
	if !world.camMoving {
		return
	}
	tx, ty := clamp(world.camTX, world.focusBX, world.focusEX), clamp(world.camTY, world.focusBY, world.focusEY)
	step := func(v, t int) int {
		switch {
		case v < t:
			return min(v+12, t)
		case v > t:
			return max(v-12, t)
		}
		return v
	}
	world.MAP_nFocusX, world.MAP_nFocusY = step(world.MAP_nFocusX, tx), step(world.MAP_nFocusY, ty)
	if world.MAP_nFocusX == tx && world.MAP_nFocusY == ty {
		world.camMoving = false
	}
}

// produceRandomObjects – MAP_Load: na mapách bez MAPINFO+2 bit0 se s 10% šancí objeví truhla, pouliční prodavač,
// legendární meč a pramen na místech označených v mapě.
func (world *World) produceRandomObjects() {
	mapInfo := world.Res.Game.T("MAPINFO")
	fl := mapInfo.U8(world.MAP_nID, 2)
	if fl&1 != 0 {
		return
	}
	lvl := mapInfo.U8(world.MAP_nID, 5)
	put := func(locs *[][2]int, npc int) { // MAP_ProduceLocationEx: použité místo se z výběru odebere
		if len(*locs) == 0 {
			return
		}
		i := MATH_GetRandom(0, len(*locs)-1)
		l := (*locs)[i]
		(*locs)[i] = (*locs)[len(*locs)-1]
		*locs = (*locs)[:len(*locs)-1]
		character := world.NewNPC(npc)
		character.Level = max(lvl, 1)
		character.X, character.Y = l[0]*16+8, l[1]*16+8
		character.PX, character.PY = character.X, character.Y
		world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, character)
	}
	if MATH_GetRandom(1, 99) <= 9 {
		put(&world.boxLocs, 160)
	}
	if fl&0x20 == 0 && MATH_GetRandom(1, 99) <= 9 {
		var gens [][2]int
		for _, spawner := range world.GENSYSTEM_pPool {
			gens = append(gens, [2]int{spawner.tx, spawner.ty})
		}
		put(&gens, 421)
	}
	if MATH_GetRandom(1, 99) <= 9 {
		put(&world.boxLocs, 420)
	}
	if MATH_GetRandom(1, 99) <= 9 {
		put(&world.wellLocs, 74)
	}
}

// Příznaky v MAP_nBaseInfo.
const (
	infoBlock = 1 << 3
	infoEvent = 1 << 5
	infoWater = 1 << 6
	infoLink  = 1 << 7
)

// MAP_Load – načte mapu: dlaždice, objekty, přechody, příšery a NPC.
func (world *World) MAP_Load(id int) error {
	if world.Map != nil && world.PLAYER_pActivePlayer != nil && world.MAP_nID != id { // MAPPREVLINK_SetAsCharacter
		world.MAPPREVLINK_Info = [4]int{world.MAP_nID, world.PLAYER_pActivePlayer.X >> 4, world.PLAYER_pActivePlayer.Y >> 4, world.PLAYER_pActivePlayer.Dir}
	}
	layers, err := world.Res.RenderMap(id, false)
	if layers == nil {
		return err
	}
	world.MAP_nID, world.Map, world.Layers = id, layers.Map, layers
	gameMap := layers.Map
	world.MAP_nBaseInfo = make([]byte, len(gameMap.Attr))
	copy(world.MAP_nBaseInfo, gameMap.Attr)
	for _, link := range gameMap.Links {
		if link.X < gameMap.W && link.Y < gameMap.H {
			world.MAP_nBaseInfo[link.Y*gameMap.W+link.X] |= infoLink
		}
	}
	world.MAPITEMSYSTEM_pPool = nil // MAPITEMSYSTEM_Unload
	// port: vyvolaní pomocníci družiny (Summon Golem) jdou s ní; zbývající čas vyvolání (stav 12)
	// i odpočty dovedností běží dál beze změny
	var summons []*Char
	for _, character := range world.CHARSYSTEM_pPool {
		if world.partySummon(character) {
			summons = append(summons, character)
		}
	}
	// postavy: hlavní postava a družina zůstávají, NPC z mapy (CHARSYSTEM_RemoveMap)
	world.CHARSYSTEM_pPool = world.CHARSYSTEM_pPool[:0]
	world.Bubbles = nil
	if player := world.PLAYER_pActivePlayer; player != nil {
		player.removed = false // příkaz 40 ji mohl z minulé mapy odebrat – na nové mapě je zase
		player.path = nil
		world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, player)
	}
	for _, character := range world.PARTY_pChar {
		// padlí zůstanou na staré mapě; člen, kterého událost jen odebrala z mapy (příkaz 40, Šuiga
		// teleportuje Ameli s hrdinou), jde s družinou dál – jinak by byl v družině, ale nešel ovládat
		if character != world.PLAYER_pActivePlayer && !character.Dead() {
			character.removed = false
			// cesta ze staré mapy (uhýbání hráči u východu, chůze v události) pryč – jinak by ji na nové mapě
			// došel: úhlopříčně pryč od hráče a i přes zdi (followPath kolize nehlídá)
			if character.path != nil {
				character.path = nil
				character.Action, character.Frame = ActStand, 0
			}
			world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, character)
		}
	}
	for _, character := range summons {
		character.path, character.Action, character.Frame = nil, ActStand, 0
		world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, character)
	}
	world.boxLocs, world.wellLocs, world.shopStatic, world.shopMarkup = nil, nil, nil, nil
	// stejné NPC může být na mapě vícekrát (zátarasy, vesničané) – vynechá se jen to, kdo už je v družině
	inParty := map[int]bool{}
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == ObjNPC && !character.removed {
			inParty[character.Data] = true
		}
	}
	for _, character := range world.Roster { // postavy z příběhu čekající v seznamu
		if !character.merc {
			inParty[character.Data] = true
		}
	}
	for _, object := range gameMap.Objects {
		if object.Kind == res.ObjNPC {
			switch object.ID {
			case 0xA0:
				if len(world.boxLocs) < 4 { // MAP_AddLocationEx: nejvýš 4 místa
					world.boxLocs = append(world.boxLocs, [2]int{object.X, object.Y})
				}
			case 0x4A:
				if len(world.wellLocs) < 4 {
					world.wellLocs = append(world.wellLocs, [2]int{object.X, object.Y})
				}
			}
		}
		if object.Kind != res.ObjNPC || object.ID == 0xA0 || object.ID == 0x4A || object.ID == 0x74 {
			continue
		}
		if object.ID >= world.Res.Game.T("NPCINFO").Count || world.recruited[object.ID] || inParty[object.ID] ||
			world.MAPTRASHSYSTEM_Find(id, ObjNPC, object.ID) {
			continue
		}
		character := world.awayCompanion(object.ID) // jednou hraný společník stojí na mapě sám za sebe
		if character != nil {
			character.hidden, character.removed, character.Team = false, false, TeamNPC
			character.Action, character.Frame, character.path = ActStand, 0, nil
		} else {
			character = world.NewNPC(object.ID)
		}
		character.X, character.Y = object.X*tile+8, object.Y*tile+8
		character.PX, character.PY = character.X, character.Y
		world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, character)
	}
	world.Effects = nil
	world.EFFECTSYSTEM_RemoveAll()
	world.GOBJSYSTEM_pList = nil // GOBJSYSTEM_RemoveAll
	world.MAP_SetShake(0)
	world.HATESYSTEM_Initialize()    // MAPSYSTEM_ChangeMap
	world.ACTTRANSSYSTEM_RemoveAll() // střely a kouzla v letu zůstávají na staré mapě
	// boj končí: hráč i družina přestanou útočit na cíle ze staré mapy
	for _, character := range world.CHARSYSTEM_pPool {
		if character == world.PLAYER_pActivePlayer || world.inParty(character) || world.partySummon(character) {
			if character.Alive() {
				world.CHAR_StopCombat(character)
			}
			character.combat.pendingSkill, character.combat.nextSkill = -1, 0
		}
	}
	world.MAP_LoadLayer()
	world.MAP_SetInformation()
	world.MiniMap_Create()
	world.MAP_SetFocus(gameMap.W*tile/2, gameMap.H*tile/2) // MAP_Load: pohled na střed mapy
	world.CHARLOCSYSTEM_Load()
	world.produceRandomObjects()
	world.MAP_LoadWeather()
	if id == MercLobby {
		world.MERCENARYSYSTEM_LoadNewbie()
	}
	world.QUESTSYSTEM_LoadGenInfo()
	world.lastTile = [3]int{-1, -1, -1}
	if world.Events.EventBGM < 0 { // hudba události (příkaz 76) má přednost před hudbou mapy
		world.SOUNDSYSTEM_Play_BGM_AMBIENT_CURRENT()
	}
	return err
}

// MAP_SetInformation – meze pro střed pohledu.
func (world *World) MAP_SetInformation() {
	mw, mh := world.Map.W*tile, world.Map.H*tile
	vw, vh := world.ViewSize()
	if mw > vw {
		world.focusBX, world.focusEX = vw/2, mw-vw/2
	} else {
		world.focusBX, world.focusEX = mw/2, mw/2
	}
	if mh > vh {
		world.focusBY, world.focusEY = vh/2, mh-vh/2
	} else {
		world.focusBY, world.focusEY = mh/2, mh/2
	}
}

// MAP_SetFocus – nastaví střed pohledu (nejdál k okrajům mapy).
func (world *World) MAP_SetFocus(x, y int) {
	world.MAP_nFocusX = clamp(x, world.focusBX, world.focusEX)
	world.MAP_nFocusY = clamp(y, world.focusBY, world.focusEY)
}

// cellInfo vrátí MAP_nBaseInfo pro dlaždici.
func (world *World) cellInfo(tx, ty int) byte {
	if tx < 0 || ty < 0 || tx >= world.Map.W || ty >= world.Map.H {
		return 0
	}
	return world.MAP_nBaseInfo[ty*world.Map.W+tx]
}

// MAP_IsBlocking – je dlaždice neprůchodná? (mimo mapu vrací 0)
func (world *World) MAP_IsBlocking(tx, ty int) bool {
	return world.cellInfo(tx, ty)&infoBlock != 0
}

// MAP_IsLineClear – úsečka mezi dvěma body nevede přes neprůchozí dlaždici (útok na blízko přes zeď).
func (world *World) MAP_IsLineClear(x0, y0, x1, y1 int) bool {
	n := max(MATH_Abs(x1-x0), MATH_Abs(y1-y0))/4 + 1
	for i := 0; i <= n; i++ {
		x, y := x0+(x1-x0)*i/n, y0+(y1-y0)*i/n
		if world.MAP_IsBlocking(x>>4, y>>4) {
			return false
		}
	}
	return true
}

// MAP_IsBlockingByPixel – postava 16×16 kolem (x, y) na mřížce 8 px.
func (world *World) MAP_IsBlockingByPixel(x, y int) bool {
	if y <= 7 || x <= 7 || x >= world.Map.W*tile-7 || y >= world.Map.H*tile-7 {
		return true
	}
	xc := x&15 == 8 // postava stojí uprostřed dlaždice
	yc := y&15 == 8
	switch {
	case xc && yc:
		return world.MAP_IsBlocking(x>>4, y>>4)
	case xc:
		return world.MAP_IsBlocking(x>>4, (y-8)>>4) || world.MAP_IsBlocking(x>>4, (y+8)>>4)
	case yc:
		return world.MAP_IsBlocking((x-8)>>4, y>>4) || world.MAP_IsBlocking((x+8)>>4, y>>4)
	}
	return world.MAP_IsBlocking((x-8)>>4, (y-8)>>4) || world.MAP_IsBlocking((x+8)>>4, (y-8)>>4) ||
		world.MAP_IsBlocking((x-8)>>4, (y+8)>>4) || world.MAP_IsBlocking((x+8)>>4, (y+8)>>4)
}

// PlacePlayer položí hráče na průchozí místo poblíž (tx, ty).
func (world *World) PlacePlayer(tx, ty int) {
	player := world.PLAYER_pActivePlayer
	for r := 0; r < 40; r++ {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if max(MATH_Abs(dx), MATH_Abs(dy)) != r {
					continue
				}
				x, y := (tx+dx)*tile+8, (ty+dy)*tile+8
				if !world.MAP_IsBlockingByPixel(x, y) && world.cellInfo(tx+dx, ty+dy)&infoLink == 0 {
					player.X, player.Y, player.PX, player.PY = x, y, x, y
					world.MAP_SetFocus(x, y)
					return
				}
			}
		}
	}
}

// ---------- otřesy obrazovky ----------

// mapShakeOffset – posuny pohledu otřesu typu 1 (g_51fd07), 6 snímků.
var mapShakeOffset = [6][2]int{{-8, -10}, {4, 8}, {-5, -6}, {5, 6}, {-2, -5}, {2, 3}}

// MAP_SetShake – spustí otřes (1 = krátký úder, 0 = vypnout).
func (world *World) MAP_SetShake(typ int) {
	if typ == 1 {
		world.Rumble(0.8, 0.3, 220, 0) // otřes obrazovky: silný krátký úder
	}
	world.MAP_nShakeType, world.MAP_nShakeFrame = typ, 0
	if typ == 0 {
		world.ShakeX, world.ShakeY = 0, 0
	}
}

// MAP_ProcessShake – posune pohled o další krok otřesu; po 6 snímcích konec.
func (world *World) MAP_ProcessShake() {
	if world.MAP_nShakeType != 1 {
		return
	}
	if world.camMoving || world.MAP_nShakeFrame > 5 {
		world.MAP_SetShake(0) // MAP_SetShakeOff
		return
	}
	world.ShakeX, world.ShakeY = mapShakeOffset[world.MAP_nShakeFrame][0], mapShakeOffset[world.MAP_nShakeFrame][1]
	world.MAP_nShakeFrame++
}

// MAP_GetWaitCoordDistance – vzdálenost v osmipixelových buňkách (|dx|+|dy|).
func MAP_GetWaitCoordDistance(x1, y1, x2, y2 int) int {
	return MATH_Abs(x1>>3-x2>>3) + MATH_Abs(y1>>3-y2>>3)
}

// Padlí členové družiny: postava zůstane ležet na místě smrti (ActDead), dokud družina neopustí mapu.
// V družině zůstává mrtvá a nic nedostává (léčení, odpočinek, úrovně), dokud ji neoživí svitek, Resurrection
// Prayer nebo Spirit Healer – pak se objeví u hlavní postavy. Originál místo toho nechává předmět 559
// „Comrade's Corpse“, který se dá nosit; tady je zjednodušeno; tělo se kreslí ikonou toho předmětu.

// ItemCorpse – „Comrade's Corpse“: ikona ležícího těla.
const ItemCorpse = 559

// MapItem – předmět ležící na mapě (MAPITEMSYSTEM, 12 B: item, x, y, čas).
type MapItem struct {
	It   *Item
	X, Y int
	Born int
}

// ---------- předměty na mapě ----------

// MAPITEMSYSTEM_Add – položí předmět na zem (nejvýše 16, nejstarší zmizí).
func (world *World) MAPITEMSYSTEM_Add(item *Item, x, y int) {
	if item == nil || world.ITEMSYSTEM_IsBagItem(item.ID) {
		return
	}
	if len(world.MAPITEMSYSTEM_pPool) >= MaxMapItems {
		world.MAPITEMSYSTEM_pPool = world.MAPITEMSYSTEM_pPool[1:]
	}
	world.MAPITEMSYSTEM_pPool = append(world.MAPITEMSYSTEM_pPool, &MapItem{It: item, X: x, Y: y, Born: world.Tick})
}

// MAPITEMSYSTEM_Has – leží předmět ještě na zemi?
func (world *World) MAPITEMSYSTEM_Has(item *Item) bool {
	for _, mapItem := range world.MAPITEMSYSTEM_pPool {
		if mapItem.It == item {
			return true
		}
	}
	return false
}

// ---------- MAPTRASHSYSTEM: postavy z mapy, které události skryly ----------
//
// Události příkazem 38 zapíšou (mapa, druh, ID) a MAP_LoadLayer takovou postavu z mapy nevytvoří
// (např. Portal Stone ve všech městech až do pozdější události, která je příkazem 39 vrátí). Nejvýš 64 záznamů.

const maptrashMax = 64

// MAPTRASHSYSTEM_Find – je postava o, id na mapě m skrytá?
func (world *World) MAPTRASHSYSTEM_Find(m, o, id int) bool {
	for _, t := range world.Events.Trash {
		if t == [3]int{m, o, id} {
			return true
		}
	}
	return false
}

// MAPTRASHSYSTEM_Add – skryje postavu na mapě.
func (world *World) MAPTRASHSYSTEM_Add(m, o, id int) {
	if world.MAPTRASHSYSTEM_Find(m, o, id) || len(world.Events.Trash) >= maptrashMax {
		return
	}
	world.Events.Trash = append(world.Events.Trash, [3]int{m, o, id})
}

// MAPTRASHSYSTEM_Remove – postava se na mapě znovu objeví.
func (world *World) MAPTRASHSYSTEM_Remove(m, o, id int) {
	for i, t := range world.Events.Trash {
		if t == [3]int{m, o, id} {
			world.Events.Trash = append(world.Events.Trash[:i], world.Events.Trash[i+1:]...)
			return
		}
	}
}

// ---------- MiniMap: malá mapa okolí (modul MiniMap) ----------
//
// MiniMap_Create se volá při každém MAP_Load: textura 3 px na dlaždici + 1 px rámeček
// (průsvitné pozadí 179,200,200,76, okraj 182,255,255,76, neprůchozí dlaždice černé 0,0,0,191),
// zmenšená tak, aby delší strana měla nejvýše 92 px. MiniMap_Draw nad ní kreslí značky NPC
// s úkoly, hráče, blikající šipky přechodů (oblasti sousedních dlaždic přechodu) a cíle úkolů.

// MiniMap – gMinimap.
type MiniMap struct {
	Img    *image.RGBA // field_4: obraz mapy (W×H)
	W, H   int         // field_10/14: velikost v px před zmenšením (dlaždice*3 + 2)
	DW, DH int         // field_20/24: velikost na obrazovce
	Scale  int         // field_28: zmenšení v %
	Cell   int         // field_2c: px na dlaždici (3)
	Links  []Rect      // g_rtMapLinkAreaList: oblasti přechodů v dlaždicích
	Marks  []LinkMark  // značky u přechodů (MAPSYSTEM_pQuestLink, port: i podle NPC na sousední mapě)
	Ver    int         // změní se s každým vytvořením (renderer si obnoví texturu)
}

// MiniMap_Initialize – velikost a měřítko podle rozměrů mapy.
func (world *World) MiniMap_Initialize() *MiniMap {
	miniMap := &MiniMap{Cell: 3, Scale: 100}
	miniMap.W, miniMap.H = world.Map.W*3+2, world.Map.H*3+2
	if miniMap.W <= 92 && miniMap.H <= 92 {
		miniMap.DW, miniMap.DH = miniMap.W, miniMap.H
	} else {
		miniMap.Scale = 9200 / max(miniMap.W, miniMap.H)
		miniMap.DW, miniMap.DH = miniMap.Scale*miniMap.W/100, miniMap.Scale*miniMap.H/100
	}
	miniMap.Img = image.NewRGBA(image.Rect(0, 0, miniMap.W, miniMap.H))
	return miniMap
}

// MiniMap_set – vyplní obdélník (x, y, w, h) barvou.
func (miniMap *MiniMap) MiniMap_set(x, y, w, h int, c color.RGBA) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			miniMap.Img.SetRGBA(i, j, c)
		}
	}
}

// MiniMap_Create – vytvoří minimapu načtené mapy.
func (world *World) MiniMap_Create() {
	if world.Map == nil {
		return
	}
	miniMap := world.MiniMap_Initialize()
	// barvy uložené jako (R, G, B, A) s předem nevynásobenou průhledností
	miniMap.MiniMap_set(0, 0, miniMap.W, miniMap.H, color.RGBA{179 * 76 / 255, 200 * 76 / 255, 200 * 76 / 255, 76})
	edge := color.RGBA{182 * 76 / 255, 255 * 76 / 255, 255 * 76 / 255, 76}
	miniMap.MiniMap_set(0, 0, miniMap.W, 1, edge)
	miniMap.MiniMap_set(0, miniMap.H-1, miniMap.W, 1, edge)
	miniMap.MiniMap_set(0, 0, 1, miniMap.H, edge)
	miniMap.MiniMap_set(miniMap.W-1, 0, 1, miniMap.H, edge)
	for ty := 0; ty < world.Map.H; ty++ {
		for tx := 0; tx < world.Map.W; tx++ {
			if world.MAP_IsBlocking(tx, ty) {
				miniMap.MiniMap_set(1+tx*3, 1+ty*3, 3, 3, color.RGBA{0, 0, 0, 191})
			}
		}
	}
	miniMap.Links = world.MAP_MakeLinkArea()
	miniMap.Marks = world.MAPSYSTEM_LoadQuestLink()
	if world.MiniMap != nil {
		miniMap.Ver = world.MiniMap.Ver + 1
	}
	world.MiniMap = miniMap
}

// MAP_MakeLinkArea – sloučí sousedící (4-okolí) dlaždice přechodů do obdélníků.
func (world *World) MAP_MakeLinkArea() []Rect {
	links := world.Map.Links
	used := make([]bool, len(links))
	var out []Rect
	for i := range links {
		if used[i] {
			continue
		}
		used[i] = true
		group := [][2]int{{links[i].X, links[i].Y}}
		for grown := true; grown; {
			grown = false
			for j := range links {
				if used[j] {
					continue
				}
				for _, p := range group {
					if MAP_IsAdjacentPoint(p[0], p[1], links[j].X, links[j].Y) {
						used[j] = true
						group = append(group, [2]int{links[j].X, links[j].Y})
						grown = true
						break
					}
				}
			}
		}
		rect := Rect{group[0][0], group[0][1], group[0][0] + 1, group[0][1] + 1}
		for _, p := range group[1:] {
			rect.X0, rect.Y0 = min(rect.X0, p[0]), min(rect.Y0, p[1])
			rect.X1, rect.Y1 = max(rect.X1, p[0]+1), max(rect.Y1, p[1]+1)
		}
		out = append(out, rect)
	}
	return out
}

// MAP_IsAdjacentPoint – dlaždice sousedí hranou.
func MAP_IsAdjacentPoint(x1, y1, x2, y2 int) bool {
	if x1 == x2 {
		return MATH_Abs(y1-y2) == 1
	}
	return y1 == y2 && MATH_Abs(x1-x2) == 1
}

// LinkMark – značka u přechodu na sousední mapu: výřez skillicon.png (3 žlutý otazník, 5 bublina rozhovoru,
// 4 šedý otazník), střed přechodů v px.
type LinkMark struct {
	Part, X, Y int
}

// Pořadí značek přechodu: žlutý otazník > bublina > šedý otazník.
var linkMarkRank = map[int]int{3: 3, 5: 2, 4: 1}

// MAPSYSTEM_LoadQuestLink – originál: u přechodů k cílové mapě (QUESTINFO+8) splněného úkolu žlutý otazník.
// Port: za každou sousední mapu jedna značka s nejvyšší prioritou – žlutý otazník (úkol k odevzdání nebo
// splněný úkol s cílem tam), bublina (NPC s rozhovorem), šedý otazník (rozběhnutý úkol); jinak nic.
func (world *World) MAPSYSTEM_LoadQuestLink() []LinkMark {
	best := map[int]int{} // sousední mapa → výřez
	put := func(m, part int) {
		if linkMarkRank[part] > linkMarkRank[best[m]] {
			best[m] = part
		}
	}
	targets := map[int]bool{}
	for _, link := range world.Map.Links {
		if m := link.Target & 0x3ff; m != world.MAP_nID { // horní bity cíle jsou příznaky
			targets[m] = true
		}
	}
	table := world.qinfo()
	for _, progress := range world.QUESTSYSTEM_pPool {
		if target := table.S16(progress.ID, 8); targets[target] {
			switch world.QUESTSYSTEM_GetState(progress.ID) {
			case QuestReady:
				put(target, 3)
			case QuestActive:
				put(target, 4)
			}
		}
	}
	for m := range targets {
		for _, npc := range world.mapNPCs(m) {
			if world.recruited[npc] || world.inPartyData(npc) || world.MAPTRASHSYSTEM_Find(m, ObjNPC, npc) {
				continue
			}
			switch world.npcInfoState(npc, true) {
			case 5:
				put(m, 3)
			case 4:
				put(m, 5)
			case 2:
				put(m, 4)
			}
		}
	}
	var out []LinkMark
	for m, part := range best {
		if x, y, ok := world.MAP_FindMapLinkAsOutMap(m); ok {
			out = append(out, LinkMark{part, x, y})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].X < out[j].X || out[i].X == out[j].X && out[i].Y < out[j].Y })
	return out
}

// inPartyData – NPC s tímto ID chodí s hráčem (v družině nebo v seznamu postav příběhu), na mapě nestojí.
func (world *World) inPartyData(data int) bool {
	for _, character := range world.PartyMembers() {
		if character.Kind == KindNPC && character.Data == data {
			return true
		}
	}
	for _, character := range world.Roster {
		if !character.merc && character.Data == data {
			return true
		}
	}
	return false
}

// mapNPCs – NPC rozmístěná v datech mapy (bez truhel, studní a 0x74); spočítá se jednou pro data hry.
func (world *World) mapNPCs(m int) []int {
	mapNPCCache.Lock()
	defer mapNPCCache.Unlock()
	if mapNPCCache.res != world.Res {
		mapNPCCache.res, mapNPCCache.byMap = world.Res, map[int][]int{}
	}
	if list, ok := mapNPCCache.byMap[m]; ok {
		return list
	}
	var list []int
	if gameMap, err := world.Res.Maps.Map(m); err == nil {
		npcCount := world.Res.Game.T("NPCINFO").Count
		for _, object := range gameMap.Objects {
			if object.Kind == res.ObjNPC && object.ID != 0xA0 && object.ID != 0x4A && object.ID != 0x74 && object.ID < npcCount && !slices.Contains(list, object.ID) {
				list = append(list, object.ID)
			}
		}
	}
	mapNPCCache.byMap[m] = list
	return list
}

var mapNPCCache struct {
	sync.Mutex
	res   *res.Res
	byMap map[int][]int
}

// MAPSYSTEM_RefreshQuestLink – značky se přepočítají i při změně stavu úkolu (originál jen při MAP_Load).
func (world *World) MAPSYSTEM_RefreshQuestLink() {
	if world.MiniMap != nil && world.Map != nil {
		world.MiniMap.Marks = world.MAPSYSTEM_LoadQuestLink()
	}
}

// MAP_FindMapLinkAsOutMap – průměrný střed dlaždic přechodů vedoucích na mapu target.
func (world *World) MAP_FindMapLinkAsOutMap(target int) (int, int, bool) {
	n, sx, sy := 0, 0, 0
	for _, link := range world.Map.Links {
		if link.Target&0x3ff == target {
			n++
			sx += link.X*16 + 8
			sy += link.Y*16 + 8
		}
	}
	if n == 0 {
		return 0, 0, false
	}
	return sx / n, sy / n, true
}

// MiniMap_GetNpcState – značka NPC na minimapě podle CHAR_GetInfoState (2–5), jinak -1.
func MiniMap_GetNpcState(state int) int {
	if state < 2 || state > 5 {
		return -1
	}
	return [4]int{4, 2, 5, 3}[state-2]
}

// WEATHER – mrak nad mapou (WEATHERSYSTEM_pPool): typ 0–3, poloha, směr (0 stojí, 1 doleva, 2 doprava);
// Age/Life – stáří a délka života v tickách (Age < 0 = čeká na objevení). Port: mraky vznikají kolem pohledu,
// objeví se (cloudFade) a po čase zase zmizí; originál mřížku přes celou mapu (MAP_LoadWeather) nikdy nevolal.
type WEATHER struct {
	Type int
	X, Y int
	Dir  int
	Age  int
	Life int
}

const (
	cloudFade   = 45  // 3 s objevení i zmizení
	cloudMargin = 120 // okraj kolem pohledu (mrak má až 145 × 115 px), kde mraky vznikají a žijí
)

// MAP_LoadWeather – nová mapa: mraky staré mapy pryč, nové vzniknou ve WEATHERSYSTEM_Process.
func (world *World) MAP_LoadWeather() {
	world.WEATHERSYSTEM_pPool = nil
}

// WEATHERSYSTEM_Process – mraky kolem pohledu: jeden na 150 × 150 px se 70% šancí (hustota MAP_LoadWeather),
// typy 0 a 2 plují o 1 px za dva ticky. Kdo dožije nebo zůstane daleko za pohledem, zmizí; chybějící
// přibývají po jednom (po načtení mapy všechny najednou s rozestupy, ať se neobjeví naráz).
func (world *World) WEATHERSYSTEM_Process() {
	if !world.WeatherOn || world.Map == nil {
		return
	}
	if !world.MAP_IsOutdoor(world.MAP_nID) {
		world.WEATHERSYSTEM_pPool = nil
		return
	}
	vw, vh := world.ViewSize()
	x0, y0 := world.MAP_nFocusX-vw/2-cloudMargin, world.MAP_nFocusY-vh/2-cloudMargin
	x1, y1 := x0+vw+2*cloudMargin, y0+vh+2*cloudMargin
	keep := world.WEATHERSYSTEM_pPool[:0]
	for _, cloud := range world.WEATHERSYSTEM_pPool {
		cloud.Age++
		if cloud.Age > 0 && world.Tick&1 != 0 {
			cloud.X += [3]int{0, -1, 1}[cloud.Dir]
		}
		far := cloud.X < x0-cloudMargin || cloud.X > x1+cloudMargin || cloud.Y < y0-cloudMargin || cloud.Y > y1+cloudMargin
		if cloud.Age < cloud.Life && !far {
			keep = append(keep, cloud)
		}
	}
	world.WEATHERSYSTEM_pPool = keep
	want := max((x1-x0)*(y1-y0)*7/(150*150*10), 1)
	n := 0
	switch {
	case len(keep) == 0:
		n = want // nová mapa nebo zapnuté počasí
	case len(keep) < want && world.Tick%8 == 0:
		n = 1
	}
	for ; n > 0; n-- {
		kind := MATH_GetRandom(0, 2) // typ 3 (šedý kotouč, Overlay) dělal na trávě tmavou skvrnu – na přání hráče se nevytváří
		dir := 0
		if kind != 1 {
			dir = MATH_GetRandom(1, 2)
		}
		delay := 0
		if len(keep) == 0 {
			delay = MATH_GetRandom(0, 3*cloudFade)
		}
		world.WEATHERSYSTEM_pPool = append(world.WEATHERSYSTEM_pPool, &WEATHER{Type: kind, Dir: dir,
			X: MATH_GetRandom(x0, x1), Y: MATH_GetRandom(y0, y1), Age: -delay, Life: MATH_GetRandom(20, 40) * 15})
	}
}

// WEATHERSYSTEM_Draw – mraky (i_ui 159–162, filtry Screen, ColorDodge, Multiply, Overlay); průhlednost
// podle stáří: objevení a zmizení za cloudFade ticků.
func (renderer *Renderer) WEATHERSYSTEM_Draw(dst *ebiten.Image, ox, oy float64) {
	world := renderer.world
	if !world.WeatherOn {
		return
	}
	pack, err := world.Res.Pack("i_ui.dat")
	if err != nil {
		return
	}
	bw, bh := dst.Bounds().Dx(), dst.Bounds().Dy()
	for _, cloud := range world.WEATHERSYSTEM_pPool {
		x, y := float64(cloud.X)+ox, float64(cloud.Y)+oy
		if cloud.Age <= 0 || x < -cloudMargin || y < -cloudMargin || x > float64(bw+cloudMargin) || y > float64(bh+cloudMargin) {
			continue
		}
		img, sprite := renderer.sprImage(pack, "i_ui.dat", 159+cloud.Type)
		if img == nil {
			continue
		}
		alpha := float32(min(cloud.Age, cloud.Life-cloud.Age, cloudFade)) / cloudFade
		switch cloud.Type {
		case 0: // Screen
			renderer.SPR_DrawEx(dst, img, sprite, x, y, false, false, 0, alpha, 1)
		case 2: // Multiply
			renderer.SPR_DrawEx(dst, img, sprite, x, y, false, false, 0, alpha, 2)
		case 1, 3: // ColorDodge, Overlay – mícháním, které Ebitengine nemá jako hotové
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(x-float64(sprite.OX), y-float64(sprite.OY))
			op.ColorScale.ScaleAlpha(alpha)
			op.Blend = blendDodge
			if cloud.Type == 3 {
				op.ColorScale.Scale(2, 2, 2, 1)
				op.Blend = blendOverlayDark
			}
			dst.DrawImage(img, op)
		}
	}
}

// blendOverlayDark – Overlay (GRP filtr 11) pro tmavý podklad: 2*s*d (+ průhlednost): d*(1 − a + 2*s*a).
// Barva zdroje se ztrojnásobí přes ColorScale 2, zbytek dělá míchání.
var blendOverlayDark = ebiten.Blend{
	BlendFactorSourceRGB:        ebiten.BlendFactorDestinationColor,
	BlendFactorSourceAlpha:      ebiten.BlendFactorZero,
	BlendFactorDestinationRGB:   ebiten.BlendFactorOneMinusSourceAlpha,
	BlendFactorDestinationAlpha: ebiten.BlendFactorOne,
	BlendOperationRGB:           ebiten.BlendOperationAdd,
	BlendOperationAlpha:         ebiten.BlendOperationAdd,
}

// blendDodge – ColorDodge (GRP filtr 6) přibližně: d*(1 + s*a).
var blendDodge = ebiten.Blend{
	BlendFactorSourceRGB:        ebiten.BlendFactorDestinationColor,
	BlendFactorSourceAlpha:      ebiten.BlendFactorZero,
	BlendFactorDestinationRGB:   ebiten.BlendFactorOne,
	BlendFactorDestinationAlpha: ebiten.BlendFactorOne,
	BlendOperationRGB:           ebiten.BlendOperationAdd,
	BlendOperationAlpha:         ebiten.BlendOperationAdd,
}

// MAP_IsOutdoor – mapa pod širým nebem podle zvuků prostředí (MAPINFO+6): 163 město a pláně, 164 vítr na kopcích,
// 165 les, 166 hořící vesnice. Domy (−1), jeskyně (160), katakomby a vězení (161) a svatyně (162) jsou uvnitř.
func (world *World) MAP_IsOutdoor(m int) bool {
	mapInfo := world.Res.Game.T("MAPINFO")
	if m < 0 || m >= mapInfo.Count {
		return false
	}
	amb := mapInfo.S16(m, 6)
	return amb >= 163 && amb <= 166
}

// ---------- voda: CHAR_SetOnWater a GOBJSYSTEM (kruhy na vodě) ----------
//
// Dlaždice s MAP_nBaseInfo bit6 je voda. CHAR_Move: postava, která do vody vstoupí, má poloviční
// rychlost (CHAR_GetAttr(37) >> 1, field_1f5); originál pod ni kreslí tmavou elipsu i_ui.dat 155 (50 %) –
// ta je na přání vynechaná (žádné stíny pod postavami). Každý krok
// ve vodě a každý 4. snímek zanechá kruh (GOBJ), který za 12 ticků zmizí: sprite 156/157/158 s krytím
// 75/50/25 % podle stáří (GOBJ_Draw), kreslený ve vrstvě objektů mapy (MAP_DrawLayer).

// GOBJ – kruh na vodě (field_0/2 poloha, field_5 stáří).
type GOBJ struct {
	X, Y int
	Age  int
}

// CHAR_IsOnWater – stojí postava ve vodě?
func (character *Char) CHAR_IsOnWater() bool { return character.onWater }

// CHAR_SetOnWater – vstup do vody / výstup z ní (přepočet rychlosti).
func (character *Char) CHAR_SetOnWater(on bool) {
	character.onWater = on
	character.CHAR_ResetAttrUpdatedAll()
}

// CHAR_UpdateWater – po pohybu v ticku: voda pod postavou, kruhy při chůzi a každý 4. tick.
func (world *World) CHAR_UpdateWater(character *Char) {
	if world.Map == nil || character.Hidden() || !character.Alive() {
		return
	}
	water := world.cellInfo(character.X>>4, character.Y>>4)&infoWater != 0
	hero := character == world.PLAYER_pActivePlayer
	if water != character.onWater {
		character.CHAR_SetOnWater(water)
		if water && hero {
			world.Rumble(0.25, 0.5, 140, 0) // šplouchnutí při vstupu do vody
		}
	}
	if !water {
		return
	}
	moved := character.X != character.PX || character.Y != character.PY
	if moved || world.Tick&3 == 0 {
		world.GOBJSYSTEM_pList = append(world.GOBJSYSTEM_pList, &GOBJ{X: character.X, Y: character.Y})
	}
	if hero && moved && world.Tick%6 == 0 {
		world.Rumble(0.05, 0.22, 60, 0) // brodění: jemné vysoké čvachtání do kroku
	}
}

// GOBJSYSTEM_Process – stárnutí kruhů (po 12 ticích zmizí).
func (world *World) GOBJSYSTEM_Process() {
	keep := world.GOBJSYSTEM_pList[:0]
	for _, obj := range world.GOBJSYSTEM_pList {
		obj.Age++
		if obj.Age <= 12 {
			keep = append(keep, obj)
		}
	}
	world.GOBJSYSTEM_pList = keep
}

// GOBJ_Sprite – sprite (i_ui.dat) a krytí kruhu podle stáří; ok = false, když se už nekreslí.
func GOBJ_Sprite(obj *GOBJ) (id int, alpha float32, ok bool) {
	switch obj.Age >> 2 {
	case 0:
		return 156, 0.75, true
	case 1:
		return 157, 0.5, true
	case 2:
		return 158, 0.25, true
	}
	return 0, 0, false
}

// stepReady – ovládaná postava jde po mřížce 8 px: s rychlostí (atribut 37) pod 8 udělá krok jen tehdy,
// když se jí rychlost za několik ticků nasčítá (ve vodě každý druhý tick).
func (character *Char) stepReady() bool {
	speed := max(character.CHAR_GetAttr(AttrMoveSpeed), 1)
	if speed >= moveSpeed {
		character.combat.moveAcc = 0
		return true
	}
	character.combat.moveAcc += speed
	if character.combat.moveAcc < moveSpeed {
		return false
	}
	character.combat.moveAcc -= moveSpeed
	return true
}

// Hledání cesty pro chůzi v událostech (CHAR_SearchPathAsLocation): BFS po dlaždicích 16 px.

// findPath nastaví postavě cestu na (x, y) v pixelech; false = cesta neexistuje.
func (world *World) findPath(character *Char, x, y int) bool {
	if world.Map == nil {
		return false
	}
	mw, mh := world.Map.W, world.Map.H
	sx, sy := character.X>>4, character.Y>>4
	tx, ty := x>>4, y>>4
	if sx == tx && sy == ty {
		character.path = [][2]int{{x, y}}
		return true
	}
	if tx < 0 || ty < 0 || tx >= mw || ty >= mh {
		return false
	}
	prev := make([]int32, mw*mh)
	for i := range prev {
		prev[i] = -1
	}
	start, goal := sy*mw+sx, ty*mw+tx
	if start < 0 || start >= len(prev) {
		return false
	}
	prev[start] = int32(start)
	queue := []int{start}
	found := false
	for len(queue) > 0 && !found {
		cur := queue[0]
		queue = queue[1:]
		cx, cy := cur%mw, cur/mw
		for _, d := range [4][2]int{{0, 1}, {-1, 0}, {0, -1}, {1, 0}} {
			nx, ny := cx+d[0], cy+d[1]
			if nx < 0 || ny < 0 || nx >= mw || ny >= mh {
				continue
			}
			n := ny*mw + nx
			if prev[n] >= 0 {
				continue
			}
			// cíl smí být i na zablokované dlaždici (postavy stojí u stolu, ve dveřích…)
			if n != goal && world.MAP_IsBlocking(nx, ny) {
				continue
			}
			prev[n] = int32(cur)
			if n == goal {
				found = true
				break
			}
			queue = append(queue, n)
		}
	}
	if !found {
		return false
	}
	var pts [][2]int
	for n := goal; n != start; n = int(prev[n]) {
		pts = append(pts, [2]int{(n%mw)*16 + 8, (n/mw)*16 + 8})
	}
	// obrátit pořadí
	for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
		pts[i], pts[j] = pts[j], pts[i]
	}
	pts[len(pts)-1] = [2]int{x, y}
	character.path = pts
	return true
}

// followPath – jeden tick chůze po cestě (rychlost = atribut 37).
func (world *World) followPath(character *Char) {
	speed := max(character.CHAR_GetAttr(AttrMoveSpeed), 1)
	for speed > 0 && len(character.path) > 0 {
		t := character.path[0]
		dx, dy := t[0]-character.X, t[1]-character.Y
		if dx == 0 && dy == 0 {
			character.path = character.path[1:]
			continue
		}
		if MATH_Abs(dx) >= MATH_Abs(dy) {
			s := min(MATH_Abs(dx), speed)
			if dx < 0 {
				character.X -= s
				character.Dir = DirLeft
			} else {
				character.X += s
				character.Dir = DirRight
			}
			speed -= s
		} else {
			s := min(MATH_Abs(dy), speed)
			if dy < 0 {
				character.Y -= s
				character.Dir = DirUp
			} else {
				character.Y += s
				character.Dir = DirDown
			}
			speed -= s
		}
	}
	if character.Action != ActWalk {
		character.Action, character.Frame = ActWalk, 0
	}
	if len(character.path) == 0 {
		character.path = nil
		character.Action, character.Frame = ActStand, 0
	}
}

// Hledání cesty (ASTAR_*): mřížka po 8 px (souřadnice čekání), pohyb do čtyř směrů, překážky jsou zdi
// a objekty mapy. Postavy se neberou v úvahu – ty se obcházejí až při samotném kroku.

const (
	astarRange    = 40   // nejdál kolik buněk od startu se hledá
	astarMaxNodes = 2500 // nejvýš kolik buněk se prozkoumá
)

type astarNode struct {
	x, y, g, f int
	index      int
}

type astarQueue []*astarNode

func (q astarQueue) Len() int           { return len(q) }
func (q astarQueue) Less(i, j int) bool { return q[i].f < q[j].f }
func (q astarQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i]; q[i].index = i; q[j].index = j }
func (q *astarQueue) Push(x any)        { n := x.(*astarNode); n.index = len(*q); *q = append(*q, n) }
func (q *astarQueue) Pop() any          { old := *q; n := old[len(old)-1]; *q = old[:len(old)-1]; return n }

// astarDirs – posun buňky pro směry DirDown, DirLeft, DirUp, DirRight.
var astarDirs = [4][2]int{{0, 1}, {-1, 0}, {0, -1}, {1, 0}}

func astarHeuristic(x, y, tx, ty int) int { return MATH_Abs(tx-x) + MATH_Abs(ty-y) }

// astarScratch – pracovní pole hledání (sdílené, hra běží v jednom vlákně).
var astarScratch struct {
	cost  []int32 // -1 = nenavštíveno
	first []int8  // směr prvního kroku
	prev  []int8  // směr, kterým se do buňky přišlo
}

// astarLast – poslední nalezená cesta od cíle ke startu (pixely buněk, bez startu).
var astarLast [][2]int

// ASTAR_FindPath vrátí cestu postavy k bodu (tx, ty) jako body po 8 px od startu (bez něj) k cíli,
// nebo nil, když cesta neexistuje.
func (world *World) ASTAR_FindPath(character *Char, tx, ty int) [][2]int {
	if world.ASTAR_FindDirection(character, tx, ty) < 0 {
		return nil
	}
	path := make([][2]int, len(astarLast))
	for i, p := range astarLast {
		path[len(path)-1-i] = p
	}
	return path
}

// ASTAR_FindDirection vrátí směr prvního kroku nejkratší cesty postavy k bodu (tx, ty), nebo -1, když
// cesta (v dosahu hledání) neexistuje. Cílová buňka sama nemusí být volná (stojí v ní cíl).
func (world *World) ASTAR_FindDirection(character *Char, tx, ty int) int {
	return world.astarFind(character, tx, ty, nil)
}

// astarFind – ASTAR_FindDirection; avoid = obdélníky postav, kterými cesta nesmí vést (obejití spolubojovníka).
func (world *World) astarFind(character *Char, tx, ty int, avoid []Rect) int {
	sx, sy := character.X>>3, character.Y>>3
	gx, gy := tx>>3, ty>>3
	if sx == gx && sy == gy || MATH_Abs(gx-sx) > astarRange || MATH_Abs(gy-sy) > astarRange {
		return -1
	}
	const side = 2*astarRange + 1
	sc := &astarScratch
	if sc.cost == nil {
		sc.cost = make([]int32, side*side)
		sc.first = make([]int8, side*side)
		sc.prev = make([]int8, side*side)
	}
	for i := range sc.cost {
		sc.cost[i] = -1
	}
	index := func(x, y int) int { return (y-sy+astarRange)*side + (x - sx + astarRange) }
	// objekty mapy v dosahu hledání (MAPFEATUREINFO), postava do nich nesmí vstoupit
	var features []Rect
	mapFeatureInfo := world.Res.Game.T("MAPFEATUREINFO")
	for _, feature := range world.Map.Features[0] {
		if MATH_Abs(feature.X-character.X) > (astarRange+4)*8 || MATH_Abs(feature.Y-character.Y) > (astarRange+4)*8 {
			continue
		}
		features = append(features, Rect{feature.X - mapFeatureInfo.S8(feature.ID, 0), feature.Y - mapFeatureInfo.S8(feature.ID, 2),
			feature.X + mapFeatureInfo.S8(feature.ID, 1), feature.Y + mapFeatureInfo.S8(feature.ID, 3)})
	}
	ox, oy := 0, 0
	if avoid != nil { // obcházení postav: buňky s posunem, jaký má postava teď (přesně jako skutečné kroky)
		ox, oy = character.X&7, character.Y&7
	}
	passable := func(x, y int) bool {
		if x == gx && y == gy {
			return true
		}
		px, py := x<<3+ox, y<<3+oy
		if world.MAP_IsBlockingByPixel(px, py) {
			return false
		}
		if len(features) > 0 || len(avoid) > 0 {
			area := character.CHAR_GetAreaRect(px, py)
			for _, rect := range avoid {
				if area.UTIL_GetIntersectionArea(rect) > 0 {
					return false
				}
			}
			for _, rect := range features {
				if area.UTIL_GetIntersectionArea(rect) > 0 {
					return false
				}
			}
		}
		return true
	}
	open := &astarQueue{}
	sc.cost[index(sx, sy)] = 0
	heap.Push(open, &astarNode{x: sx, y: sy, f: astarHeuristic(sx, sy, gx, gy)})
	for n := 0; open.Len() > 0 && n < astarMaxNodes; n++ {
		cur := heap.Pop(open).(*astarNode)
		ci := index(cur.x, cur.y)
		if cur.x == gx && cur.y == gy {
			astarLast = astarLast[:0]
			for x, y := gx, gy; x != sx || y != sy; {
				astarLast = append(astarLast, [2]int{x << 3, y << 3})
				d := sc.prev[index(x, y)]
				x, y = x-astarDirs[d][0], y-astarDirs[d][1]
			}
			return int(sc.first[ci])
		}
		if int32(cur.g) > sc.cost[ci] {
			continue
		}
		for dir := 0; dir < 4; dir++ {
			nx, ny := cur.x+astarDirs[dir][0], cur.y+astarDirs[dir][1]
			if MATH_Abs(nx-sx) > astarRange || MATH_Abs(ny-sy) > astarRange {
				continue
			}
			ni, g := index(nx, ny), cur.g+1
			if c := sc.cost[ni]; c >= 0 && int(c) <= g {
				continue
			}
			if !passable(nx, ny) {
				sc.cost[ni] = 0 // zeď: už nezkoumat
				continue
			}
			sc.cost[ni] = int32(g)
			sc.prev[ni] = int8(dir)
			if ci == index(sx, sy) {
				sc.first[ni] = int8(dir)
			} else {
				sc.first[ni] = sc.first[ci]
			}
			heap.Push(open, &astarNode{x: nx, y: ny, g: g, f: g + astarHeuristic(nx, ny, gx, gy)})
		}
	}
	return -1
}

// CHAR_MoveToTarget – krok o speed px k bodu (tx, ty) po cestě kolem zdí; když cestu zatarasí postava,
// hledá cestu kolem postav (spolubojovník mezi ním a nepřítelem v úzkém místě), pak přímým směrem.
// Vrací true, když se postava pohnula.
func (world *World) CHAR_MoveToTarget(character *Char, tx, ty, speed int) bool {
	combat := &character.combat
	dir := -1
	if combat.detour == 0 {
		if dir = world.ASTAR_FindDirection(character, tx, ty); dir >= 0 {
			character.Dir = dir
			if world.CHAR_Move(character, dir, speed, false) == 0 {
				return true
			}
			combat.detour, combat.detourDir = 15, 0 // zablokovala ho postava: chvíli obchází, jinak by se hned vracel do zácpy
		}
	} else {
		combat.detour--
	}
	if combat.detour > 0 { // okolní postavy jako překážky (ne cíl a ne ty, se kterými se už překrývá)
		var avoid []Rect
		own := character.CHAR_GetAreaRect(character.X, character.Y)
		for _, other := range world.CHARSYSTEM_pPool {
			if other == character || other.combat.dead || other.hidden || other.removed ||
				MATH_Abs(other.X-character.X) > astarRange*8 || MATH_Abs(other.Y-character.Y) > astarRange*8 {
				continue
			}
			rect := other.CHAR_GetAreaRect(other.X, other.Y)
			if rect.UTIL_GetIntersectionArea(Rect{tx, ty, tx + 1, ty + 1}) > 0 || own.UTIL_GetIntersectionArea(rect) > 0 {
				continue
			}
			avoid = append(avoid, rect)
		}
		if d := world.astarFind(character, tx, ty, avoid); d >= 0 {
			// stejně dlouhé cesty oběma směry kolem postavy: nevracet se (jinak by přešlapoval tam a zpět)
			if last := combat.detourDir - 1; last >= 0 && d == (last+2)%4 {
				x, y := character.X, character.Y
				if world.CHAR_Move(character, last, speed, true) == 0 {
					d = last
				}
				character.X, character.Y = x, y
			}
			character.Dir, combat.detourDir = d, d+1
			if world.CHAR_Move(character, d, speed, false) == 0 {
				return true
			}
		}
	}
	return world.stepToward(character, tx, ty, speed)
}

// Portal Stone (NPC 492, funkce 47 → GAMESTATE_EnterPortal / Portal_EventMap): přenos mezi městy.
// PORTALINFO: u8 mapa, u8 x, u8 y (dlaždice), s8 gx, s8 gy (poloha v mřížce); cena = (|Δgx| + |Δgy|) × 2000.

// PortalDest – cíl portálu.
type PortalDest struct {
	Row  int
	Map  int
	Name string
	Cost int
}

// Portals – ostatní portály (všechny kromě toho na aktuální mapě).
func (world *World) Portals() []PortalDest {
	portalInfo := world.Res.Game.T("PORTALINFO")
	cur := 0
	for i := 0; i < portalInfo.Count; i++ {
		if portalInfo.U8(i, 0) == world.MAP_nID {
			cur = i
		}
	}
	var out []PortalDest
	for i := 0; i < portalInfo.Count; i++ {
		m := portalInfo.U8(i, 0)
		if m == world.MAP_nID {
			continue
		}
		cost := (MATH_Abs(portalInfo.S8(cur, 3)-portalInfo.S8(i, 3)) + MATH_Abs(portalInfo.S8(cur, 4)-portalInfo.S8(i, 4))) * 2000
		out = append(out, PortalDest{i, m, world.Res.MapName(m), cost})
	}
	return out
}

// Portal_EventMap – zaplatí a přenese družinu.
func (world *World) Portal_EventMap(dest PortalDest) string {
	if dest.Cost > world.Inventory.Money {
		return world.textData(6)
	}
	portalInfo := world.Res.Game.T("PORTALINFO")
	world.Inventory.Money -= dest.Cost
	if err := world.MAP_Load(dest.Map); err != nil {
		return err.Error()
	}
	player := world.PLAYER_pActivePlayer
	player.X, player.Y = portalInfo.U8(dest.Row, 1)*tile+8, portalInfo.U8(dest.Row, 2)*tile+8
	player.PX, player.PY, player.Dir = player.X, player.Y, DirDown
	world.MAP_SetFocus(player.X, player.Y)
	world.placeParty()
	if world.OnBanner != nil {
		world.OnBanner(world.Res.MapName(dest.Map))
	}
	return ""
}
