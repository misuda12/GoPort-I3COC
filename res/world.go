package res

import (
	"fmt"
	"image"
	"image/color"
	"sort"
	"strings"
	"sync"
)

// Skupiny balíků spritů podle tabulky jmen v memorytext_e.dat (řádky 1392–1401) – index = číslo skupiny v SNASYS.
var SpriteGroups = []string{
	"i_character.dat", "i_effect.dat", "i_monster0.dat", "i_monster1.dat", "i_monster2.dat",
	"i_monster3.dat", "i_monster4.dat", "i_npc.dat", "i_item.dat", "i_ui.dat",
}

// Názvy hudby (memorytext_e.dat 1572–1583) – index = číslo BGM.
var BGMNames = []string{"Title", "BGM1", "BGM2", "BGM3", "BGM4", "BGM5", "BGM6", "BGM9", "OST1", "OST2", "OST3", "BGM10"}

// Res drží všechna načtená herní data.
type Res struct {
	A     *Assets
	Game  *GameData
	Text  *TextTable // hlavní texty (angličtina)
	EText *TextTable // interní texty enginu (názvy souborů, zvuků, vzorce)
	Maps  *MapArchive

	mu    sync.Mutex
	packs map[string]*Pack
	imgs  map[imgKey]*image.RGBA
}

type imgKey struct {
	pack string
	id   int
	pal  *Palette
}

func Load(assets *Assets) (*Res, error) {
	resources := &Res{A: assets, packs: map[string]*Pack{}, imgs: map[imgKey]*image.RGBA{}}
	b, err := assets.Get("game.dat")
	if err != nil {
		return nil, err
	}
	if resources.Game, err = ParseGameData(b); err != nil {
		return nil, err
	}
	if b, err = assets.Get("memorytext_en.dat"); err != nil {
		return nil, err
	}
	if resources.Text, err = ParseTextTable(b); err == nil {
		resources.Text.fixes = true
	}
	if err != nil {
		return nil, err
	}
	if b, err = assets.Get("memorytext_e.dat"); err != nil {
		return nil, err
	}
	if resources.EText, err = ParseTextTable(b); err != nil {
		return nil, err
	}
	if b, err = assets.Get("map.dat"); err != nil {
		return nil, err
	}
	if resources.Maps, err = ParseMapArchive(b); err != nil {
		return nil, err
	}
	return resources, nil
}

// Pack načte (a uloží) balík spritů.
func (resources *Res) Pack(name string) (*Pack, error) {
	resources.mu.Lock()
	pack, ok := resources.packs[name]
	resources.mu.Unlock()
	if ok {
		return pack, nil
	}
	b, err := resources.A.Get(name)
	if err != nil {
		return nil, err
	}
	pack, err = ParsePack(name, b)
	if err != nil {
		return nil, err
	}
	resources.mu.Lock()
	resources.packs[name] = pack
	resources.mu.Unlock()
	return pack, nil
}

// SpriteImage vrátí RGBA obrázek spritu (cachovaný).
func (resources *Res) SpriteImage(pack *Pack, id int, pal *Palette) (*image.RGBA, *Sprite, error) {
	sprite, err := pack.Sprite(id)
	if err != nil {
		return nil, nil, err
	}
	k := imgKey{pack.Name, id, pal}
	resources.mu.Lock()
	img, ok := resources.imgs[k]
	resources.mu.Unlock()
	if !ok {
		img = sprite.Image(pal)
		resources.mu.Lock()
		resources.imgs[k] = img
		resources.mu.Unlock()
	}
	return img, sprite, nil
}

// CostumeFunc vrací variantu výbavy pro kostýmní slot (-1 = nekreslit).
type CostumeFunc func(slot int) int

// DrawFrame – nakreslí složený snímek (CHAR_DrawEx/SNASYS_DrawFrame).
// pal (volitelně) nahradí paletu všech spritů snímku (SNASYS_DrawFrameAsPalette / SPR_SetPalette).
func (resources *Res) DrawFrame(dst *image.RGBA, pack *Pack, frame, x, y int, flip bool, costume CostumeFunc, pal *Palette) error {
	return resources.DrawFrameSplit(dst, pack, frame, x, y, flip, costume, pal, nil)
}

// FilteredLayer – vrstva s filtrem míchání (screen, multiply, hard light). Na průhledné plátno ji složit nejde
// (míchá se s tím, co je pod ní na mapě – na prázdném plátně by zčernala), kreslí se až na mapu.
type FilteredLayer struct {
	Img          *image.RGBA
	Sprite       *Sprite
	X, Y         int // bod uchycení na plátně
	FlipH, FlipV bool
	Rot          int
	Alpha        int  // 0–100
	Mask         byte // bit7 screen, bit6 multiply, bit5 hard light
}

// SplitFunc – dostane vrstvu s filtrem a vrátí nové plátno pro vrstvy, které jsou nad ní (pořadí zůstane).
type SplitFunc func(FilteredLayer) *image.RGBA

// DrawFrameSplit – jako DrawFrame; s split se vrstvy s filtrem míchání nekreslí na plátno, ale předají se split.
func (resources *Res) DrawFrameSplit(dst *image.RGBA, pack *Pack, frame, x, y int, flip bool, costume CostumeFunc, pal *Palette, split SplitFunc) error {
	frameData, err := pack.Frame(frame)
	if err != nil {
		return err
	}
	for _, layer := range frameData.Layers {
		spr := layer.Sprite
		if layer.Flags&1 != 0 {
			part := 0
			if costume != nil {
				part = costume(layer.Sprite >> 8)
			}
			spr = pack.CostumeSprite(layer.Sprite, part)
			if spr < 0 {
				continue
			}
		}
		img, sprite, err := resources.SpriteImage(pack, spr, pal)
		if err != nil {
			continue
		}
		o := DrawOpts{Rot: layer.Rot}
		lx := x + layer.X
		hflip := layer.Flags&0x40 != 0
		if flip {
			lx = x - layer.X
			hflip = !hflip
			if o.Rot != 0 {
				o.Rot = 360 - o.Rot
			}
		}
		o.FlipH, o.FlipV = hflip, layer.Flags&0x80 != 0
		if a := int(layer.Filter&31) * 10; a != 0 && a != 100 {
			o.Alpha = a
		} else if layer.Alpha < 100 {
			o.Alpha = layer.Alpha
		}
		if mask := layer.Filter & 0xe0; split != nil && mask != 0 {
			alpha := 100
			if o.Alpha > 0 {
				alpha = o.Alpha
			}
			dst = split(FilteredLayer{Img: img, Sprite: sprite, X: lx, Y: y + layer.Y, FlipH: o.FlipH, FlipV: o.FlipV, Rot: o.Rot, Alpha: alpha, Mask: mask})
			continue
		}
		switch {
		case layer.Filter&0x80 != 0:
			o.Blend = BlendScreen
		case layer.Filter&0x40 != 0:
			o.Blend = BlendMultiply
		}
		DrawImage(dst, img, sprite.OX, sprite.OY, lx, y+layer.Y, o)
	}
	return nil
}

// DrawAnimFrame nakreslí snímek animace číslo step.
func (resources *Res) DrawAnimFrame(dst *image.RGBA, pack *Pack, anim, step, x, y int, flip bool, costume CostumeFunc, pal *Palette) error {
	return resources.DrawAnimFrameSplit(dst, pack, anim, step, x, y, flip, costume, pal, nil)
}

// DrawAnimFrameSplit – DrawAnimFrame s rozdělením na vrstvy s filtrem (DrawFrameSplit).
func (resources *Res) DrawAnimFrameSplit(dst *image.RGBA, pack *Pack, anim, step, x, y int, flip bool, costume CostumeFunc, pal *Palette, split SplitFunc) error {
	animation, err := pack.Animation(anim)
	if err != nil {
		return err
	}
	if len(animation.Frames) == 0 {
		return nil
	}
	aniFrame := animation.Frames[step%len(animation.Frames)]
	fx := x + aniFrame.X
	fl := flip
	if flip {
		fx = x - aniFrame.X
	}
	if aniFrame.Flags&0x40 != 0 {
		fl = !fl
	}
	return resources.DrawFrameSplit(dst, pack, aniFrame.Frame, fx, y+aniFrame.Y, fl, costume, pal, split)
}

// MapPalettes – palety dlaždic a objektů pro danou mapu (MAPPALETTE_*).
type MapPalettes struct {
	tileGroups [6][]int
	tilePal    [6]*Palette
	featGroups [2][]int
	featPal    [2]*Palette
}

func (resources *Res) mapPalettes(mapID int) *MapPalettes {
	palettes := &MapPalettes{}
	mapInfo, mapColor := resources.Game.T("MAPINFO"), resources.Game.T("MAPCOLOR")
	tiles, err1 := resources.Pack("i_tile.dat")
	feats, err2 := resources.Pack("i_mapfeature.dat")
	if mapInfo == nil || mapColor == nil || err1 != nil || err2 != nil {
		return palettes
	}
	ci := mapInfo.U8(mapID, 3)
	first := mapColor.S16(0, 0)
	for k := 0; k < 6; k++ {
		palettes.tileGroups[k], _ = tiles.PaletteGroup(first - 6 + k)
		if id := mapColor.S16(ci, 2*k); id >= 0 {
			palettes.tilePal[k], _ = tiles.Palette(id)
		}
	}
	ff := mapColor.S16(0, 12)
	for k := 0; k < 2; k++ {
		palettes.featGroups[k], _ = feats.PaletteGroup(ff - 2 + k)
		if id := mapColor.S16(ci, 12+2*k); id >= 0 {
			palettes.featPal[k], _ = feats.Palette(id)
		}
	}
	return palettes
}

func groupPal(groups [][]int, pals []*Palette, id int) *Palette {
	for k, g := range groups {
		for _, v := range g {
			if v == id {
				return pals[k]
			}
		}
	}
	return nil
}

func (palettes *MapPalettes) Tile(id int) *Palette {
	return groupPal(palettes.tileGroups[:], palettes.tilePal[:], id)
}
func (palettes *MapPalettes) Feature(id int) *Palette {
	return groupPal(palettes.featGroups[:], palettes.featPal[:], id)
}

// MapLayers – mapa vykreslená do vrstev: spodek (dlaždice+stíny), objekty a horní vrstva.
type MapLayers struct {
	Map    *Map
	Ground *image.RGBA // dlaždice, stíny, vrstvy dlaždic
	Top    *image.RGBA // horní dlaždice a objekty nad postavami (průhledné pozadí)
	Pal    *MapPalettes
}

// RenderMap vykreslí mapu podle MAP_DrawPartial / MAP_DrawLayer / MAP_DrawTopLayer.
// Objekty vrstvy 0 (stromy, skály) se kreslí do Ground seřazené podle Y,
// ve hře se později budou řadit spolu s postavami.
func (resources *Res) RenderMap(id int, withObjects bool) (*MapLayers, error) {
	gameMap, err := resources.Maps.Map(id)
	if err != nil {
		return nil, err
	}
	tiles, err := resources.Pack("i_tile.dat")
	if err != nil {
		return nil, err
	}
	feats, err := resources.Pack("i_mapfeature.dat")
	if err != nil {
		return nil, err
	}
	palettes := resources.mapPalettes(id)
	W, H := gameMap.W*TileSize, gameMap.H*TileSize
	g := image.NewRGBA(image.Rect(0, 0, W, H))
	for i := range g.Pix {
		if i%4 == 3 {
			g.Pix[i] = 255
		}
	}
	top := image.NewRGBA(image.Rect(0, 0, W, H))
	tile := func(dst *image.RGBA, id, tx, ty int, b Blend) {
		if id < 0 {
			return
		}
		img, sprite, err := resources.SpriteImage(tiles, id, palettes.Tile(id))
		if err != nil {
			return
		}
		DrawImage(dst, img, sprite.OX, sprite.OY, tx*TileSize, ty*TileSize, DrawOpts{Blend: b})
	}
	feat := func(dst *image.RGBA, feature MapFeature, b Blend) {
		img, sprite, err := resources.SpriteImage(feats, feature.ID, palettes.Feature(feature.ID))
		if err != nil {
			return
		}
		DrawImage(dst, img, sprite.OX, sprite.OY, feature.X, feature.Y, DrawOpts{Blend: b, FlipH: feature.Flip})
	}
	for ty := 0; ty < gameMap.H; ty++ {
		for tx := 0; tx < gameMap.W; tx++ {
			tile(g, gameMap.Base[ty*gameMap.W+tx], tx, ty, BlendNormal)
		}
	}
	for ty := 0; ty < gameMap.H; ty++ {
		for tx := 0; tx < gameMap.W; tx++ {
			tile(g, gameMap.Shadow[ty*gameMap.W+tx], tx, ty, BlendMultiply)
		}
	}
	for _, feature := range gameMap.Features[1] {
		feat(g, feature, BlendMultiply)
	}
	for ty := 0; ty < gameMap.H; ty++ {
		for tx := 0; tx < gameMap.W; tx++ {
			for _, id := range gameMap.Layer[ty*gameMap.W+tx] {
				if id < 0 {
					break
				}
				tile(g, id, tx, ty, BlendNormal)
			}
		}
	}
	for _, feature := range gameMap.Features[2] {
		feat(g, feature, BlendMultiply)
	}
	if withObjects {
		fs := append([]MapFeature(nil), gameMap.Features[0]...)
		sort.SliceStable(fs, func(i, j int) bool { return fs[i].Y < fs[j].Y })
		for _, feature := range fs {
			feat(g, feature, BlendNormal)
		}
	}
	for ty := 0; ty < gameMap.H; ty++ {
		for tx := 0; tx < gameMap.W; tx++ {
			tile(top, gameMap.Top[ty*gameMap.W+tx], tx, ty, BlendNormal)
		}
	}
	for _, feature := range gameMap.Features[3] {
		feat(top, feature, BlendNormal)
	}
	// prázdné dlaždice mají v paletě téměř černou (8, 8, 8); kolem mapy je černá, takže sjednotit
	for i := 0; i+3 < len(g.Pix); i += 4 {
		if g.Pix[i] <= 8 && g.Pix[i+1] <= 8 && g.Pix[i+2] <= 8 {
			g.Pix[i], g.Pix[i+1], g.Pix[i+2] = 0, 0, 0
		}
	}
	return &MapLayers{Map: gameMap, Ground: g, Top: top, Pal: palettes}, nil
}

// Flatten vrátí mapu jako jeden obrázek (spodek + horní vrstva).
func (layers *MapLayers) Flatten() *image.RGBA {
	out := image.NewRGBA(layers.Ground.Rect)
	copy(out.Pix, layers.Ground.Pix)
	for i := 0; i < len(out.Pix); i += 4 {
		if a := layers.Top.Pix[i+3]; a != 0 {
			copy(out.Pix[i:i+4], layers.Top.Pix[i:i+4])
		}
	}
	return out
}

// MapName vrátí jméno mapy z tabulky MAPINFO (pokud ho najde).
func (resources *Res) MapName(id int) string {
	mapInfo := resources.Game.T("MAPINFO")
	if mapInfo == nil {
		return ""
	}
	t := mapInfo.U16(id, 0)
	return CleanText(resources.Text.Get(t))
}

// CleanText odstraní formátovací značky (&N, &P, $R …) pro jednoduché zobrazení.
func CleanText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c == '&' || c == '$') && i+1 < len(s) {
			n := s[i+1]
			if n == 'N' || n == 'P' {
				b.WriteByte(' ')
				i++
				continue
			}
			if n >= 'A' && n <= 'Z' {
				i++
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}

// Placeholder pro chybějící sprite.
var Magenta = color.RGBA{255, 0, 255, 255}

func (resources *Res) String() string {
	return fmt.Sprintf("Res: %d tabulek, %d textů, %d map", len(resources.Game.List), resources.Text.Len(), resources.Maps.Len())
}

const TileSize = 16

// Typy objektů ve vrstvách mapy (horní 4 bity 3. bajtu položky).
const (
	ObjTile    = 0 // dlaždice (vrstva podle skupiny: 0 = vrstva, 1 = stín, 2 = stín 2, 3 = horní)
	ObjNPC     = 1 // NPC / truhla (0xA0) / studna (0x4A)
	ObjMonster = 2 // generátor příšer
	ObjFeature = 4 // objekt mapy z i_mapfeature (strom, skála…)
	ObjWeather = 5
)

// MapObject – položka z vrstev mapy (MAP_LoadLayer).
type MapObject struct {
	Kind  int
	Group int // horní 4 bity bajtu skupiny (u dlaždic vrstva, u objektů vrstva kreslení)
	Sub   int // dolní 4 bity bajtu skupiny
	X, Y  int // v dlaždicích
	ID    int // 12bitové ID
}

// MapLink – přechod na jinou mapu.
type MapLink struct {
	X, Y, A, B int
	Target     int
}

// Map je jedna herní mapa (m*.dat / položka v map.dat).
type Map struct {
	ID           int
	Hdr          [3]byte
	W, H         int
	Attr         []byte // horní 4 bity prvního bajtu dlaždice (průchodnost), bit6 = voda
	Base         []int  // ID dlaždice (globální index v i_tile.dat)
	Layer        [][4]int
	Shadow       []int
	Shadow2      []int
	Top          []int
	Features     [4][]MapFeature
	Objects      []MapObject
	Links        []MapLink
	FeatureCount int
}

// MapFeature – objekt mapy (MAPFEATURESYSTEM_Add): pozice v pixelech (střed dlaždice).
type MapFeature struct {
	X, Y int
	ID   int // globální index spritu v i_mapfeature.dat
	Flip bool
}

// MapArchive = map.dat: u16 počet, (počet+1)× u24 offset, data map.
type MapArchive struct {
	data []byte
	offs []int
	base int
}

func ParseMapArchive(b []byte) (*MapArchive, error) {
	if len(b) < 2 {
		return nil, fmt.Errorf("map.dat je prázdný")
	}
	n := u16(b, 0)
	archive := &MapArchive{data: b, offs: make([]int, n+1), base: 2 + 3*(n+1)}
	for i := 0; i <= n; i++ {
		archive.offs[i] = u24(b, 2+3*i)
	}
	return archive, nil
}

func (archive *MapArchive) Len() int { return len(archive.offs) - 1 }

func (archive *MapArchive) Map(id int) (*Map, error) {
	if id < 0 || id >= archive.Len() {
		return nil, fmt.Errorf("mapa %d neexistuje", id)
	}
	s, e := archive.base+archive.offs[id], archive.base+archive.offs[id+1]
	if s > e || e > len(archive.data) {
		return nil, fmt.Errorf("mapa %d je poškozená", id)
	}
	gameMap, err := ParseMap(archive.data[s:e])
	if gameMap != nil {
		gameMap.ID = id
	}
	return gameMap, err
}

type reader struct {
	b   []byte
	p   int
	err error
}

func (r *reader) u8() int {
	if r.p >= len(r.b) {
		r.err = fmt.Errorf("neočekávaný konec dat")
		return 0
	}
	v := r.b[r.p]
	r.p++
	return int(v)
}
func (r *reader) u16() int { lo := r.u8(); return lo | r.u8()<<8 }

// ParseMap načte mapu (MAP_Load + MAP_LoadBase + MAP_LoadLayer).
func ParseMap(b []byte) (*Map, error) {
	r := &reader{b: b}
	gameMap := &Map{}
	gameMap.Hdr[0] = byte(r.u8())
	gameMap.Hdr[1] = byte(r.u8())
	gameMap.Hdr[2] = byte(r.u8())
	gameMap.W, gameMap.H = r.u8(), r.u8()
	n := gameMap.W * gameMap.H
	gameMap.Attr = make([]byte, n)
	gameMap.Base = make([]int, n)
	gameMap.Layer = make([][4]int, n)
	gameMap.Shadow = make([]int, n)
	gameMap.Shadow2 = make([]int, n)
	gameMap.Top = make([]int, n)
	for i := 0; i < n; i++ {
		gameMap.Layer[i] = [4]int{-1, -1, -1, -1}
		gameMap.Shadow[i], gameMap.Shadow2[i], gameMap.Top[i] = -1, -1, -1
	}
	for i := 0; i < n; i++ {
		hi := r.u8()
		id := (hi&15)<<8 | r.u8()
		attr := byte(hi >> 4)
		if (id >= 16 && id <= 27) || id <= 14 || id == 156 || id == 157 || (id >= 173 && id <= 180) {
			attr |= 64
		}
		if id > 1458 {
			id = 0
		}
		gameMap.Attr[i], gameMap.Base[i] = attr, id
	}
	gameMap.FeatureCount = r.u16()
	for i := 0; i < 4; i++ {
		r.u16() // počty objektů po vrstvách
	}
	groups := r.u8()
	for g := 0; g < groups && r.err == nil; g++ {
		gb := r.u8()
		cnt := r.u16()
		for k := 0; k < cnt && r.err == nil; k++ {
			x, y, t, lo := r.u8(), r.u8(), r.u8(), r.u8()
			object := MapObject{Kind: t >> 4, Group: gb >> 4, Sub: gb & 15, X: x, Y: y, ID: (t&15)<<8 | lo}
			gameMap.Objects = append(gameMap.Objects, object)
			if x >= gameMap.W || y >= gameMap.H {
				continue
			}
			c := y*gameMap.W + x
			switch object.Kind {
			case ObjTile:
				switch object.Group {
				case 0:
					for l := 0; l < 4; l++ {
						if gameMap.Layer[c][l] < 0 {
							gameMap.Layer[c][l] = object.ID
							break
						}
					}
				case 1:
					gameMap.Shadow[c] = object.ID
				case 2:
					gameMap.Shadow2[c] = object.ID
				case 3:
					gameMap.Top[c] = object.ID
				}
			case ObjFeature:
				if object.Group < 4 {
					gameMap.Features[object.Group] = append(gameMap.Features[object.Group], MapFeature{
						X: x*TileSize + 8, Y: y*TileSize + 8, ID: object.ID & 0x7ff, Flip: object.ID&0x800 != 0})
				}
			}
		}
	}
	links := r.u8()
	for i := 0; i < links && r.err == nil; i++ {
		link := MapLink{X: r.u8(), Y: r.u8(), A: r.u8(), B: r.u8()}
		link.Target = r.u8()<<8 | r.u8()
		gameMap.Links = append(gameMap.Links, link)
	}
	if r.err != nil {
		return gameMap, fmt.Errorf("mapa: %w", r.err)
	}
	return gameMap, nil
}

// Názvy tabulek v game.dat v pořadí, v jakém je načítá EXCELDATA (indexy 0–87).
var TableNames = []string{
	"CHARCLASS", "STATUSINFO", "STATUSASSIGN", "STATUSDICE", "ATTRINIT", "PORTRAIT",
	"CHARACTERSTATE", "CHARACTERSTATECHANGE", "CONDITION", "EXPRESS", "CONST", "STATUS",
	"ITEMDATA", "ITEMCLASS", "ITEMWEAPON", "ITEMDEFENSE", "ITEMGRADE", "ITEMSTATIC",
	"ITEMRECOVER", "ITEMBUFF", "ITEMOPTINFO", "ITEMSTATICOPT", "ITEMOPTIONDECISION", "DEALINFO",
	"MIXTURE", "ACTDATA", "ACTUNIT", "ACTTRANSMIT", "BUFFDATA", "BUFFUNIT",
	"ACTTRANSMIT_ADD", "SKILLDESC", "SKILLTRAIN", "CHARACTERCOSTUMEGROUP", "CHARACTERCOSTUME",
	"CHARACTERCOSTUMEPALETTE", "IMAGEFILE", "ACTIVEANIMATION", "ANIMATIONAREA", "ANIMATIONTYPE",
	"ANIMATIONDEFINE", "MONSTERCOSTUME", "MONSKILLTYPE", "MONSKILL", "MONDATA", "QUESTDROP",
	"NPCFUNC", "NPCINFO", "NPCFUNCLINK", "NPCDESC", "NPCABILITY", "MAPFEATUREINFO",
	"MAPCOLOR", "MAPINFO", "WORLDMAP", "EVTINFO", "EVTCOND", "EVTCMD", "EVENTDATA",
	"EFFECTINFO", "CHOICE", "QUESTGROUP", "QUESTINFO", "QUESTLINK", "QUESTCOMPLETE",
	"QUESTOBJECTCHANGE", "QUESTPREPARE", "QUESTREWARD", "QUESTGEN", "SYMBOL", "TEXTDATA",
	"DROPINFO", "TIP", "MONSTERDROP", "DROPMISC", "DROPEVT", "SOUNDEFFECT", "SOUNDBGM",
	"SOUNDINFO", "PMENUINFO", "HELPTEXT", "MAXLEVEL", "INSTALL", "DARKDEVIL",
	"CASHITEMGROUP", "ITEMPACK", "PORTALINFO", "ITEMDESC",
}

// Table je jedna tabulka (záznamy pevné délky), odpovídá XXXBASE_pData/nRecordCount/nRecordSize.
type Table struct {
	Name        string
	Count       int
	NRecordSize int
	PData       []byte
}

func (table *Table) rec(i, off, n int) (int, bool) {
	if table == nil || i < 0 || i >= table.Count || off < 0 || off+n > table.NRecordSize {
		return 0, false
	}
	p := i*table.NRecordSize + off
	return p, p+n <= len(table.PData)
}

func (table *Table) U8(i, off int) int {
	if p, ok := table.rec(i, off, 1); ok {
		return int(table.PData[p])
	}
	return 0
}
func (table *Table) S8(i, off int) int {
	if p, ok := table.rec(i, off, 1); ok {
		return int(int8(table.PData[p]))
	}
	return -1
}
func (table *Table) U16(i, off int) int {
	if p, ok := table.rec(i, off, 2); ok {
		return u16(table.PData, p)
	}
	return 0
}
func (table *Table) S16(i, off int) int {
	if p, ok := table.rec(i, off, 2); ok {
		return s16(table.PData, p)
	}
	return -1
}
func (table *Table) U32(i, off int) int {
	if p, ok := table.rec(i, off, 4); ok {
		return u32(table.PData, p)
	}
	return 0
}

// GameData = všechny tabulky z game.dat.
type GameData struct {
	Tables map[string]*Table
	List   []*Table
}

// ParseGameData: u16 počet tabulek, (počet+1)× u24 offset, pak tabulky (u32 počet záznamů, u16 velikost, data).
func ParseGameData(b []byte) (*GameData, error) {
	if len(b) < 2 {
		return nil, fmt.Errorf("game.dat je prázdný")
	}
	n := u16(b, 0)
	base := 2 + 3*(n+1)
	gd := &GameData{Tables: map[string]*Table{}}
	for i := 0; i < n; i++ {
		o := base + u24(b, 2+3*i)
		e := base + u24(b, 2+3*(i+1))
		if o+6 > len(b) || e > len(b) {
			return nil, fmt.Errorf("game.dat: poškozená tabulka %d", i)
		}
		name := fmt.Sprintf("TABLE%d", i)
		if i < len(TableNames) {
			name = TableNames[i]
		}
		table := &Table{Name: name, Count: u32(b, o), NRecordSize: u16(b, o+4), PData: b[o+6 : e]}
		gd.Tables[name] = table
		gd.List = append(gd.List, table)
	}
	return gd, nil
}

func (gameData *GameData) T(name string) *Table { return gameData.Tables[name] }
