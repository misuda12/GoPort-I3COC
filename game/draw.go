package game

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"

	"inotia3/res"
)

// Renderer – vykreslení světa pomocí Ebitengine (MAP_DrawBase + MAP_DrawLayer + MAP_DrawTopLayer).
type Renderer struct {
	OX, OY   float64 // posun kamery: obrazovka = svět + (OX, OY)
	world    *World
	mapID    int
	ground   *ebiten.Image
	top      *ebiten.Image
	scratch  *image.RGBA // plátno snímku postavy (CHAR_DrawEx)
	featImgs map[int]*ebiten.Image
	itemImgs map[int]*ebiten.Image
	charImgs map[charKey]*charImg
	sprImgs  map[string]sprEntry
	frame    int // počítadlo snímků (stáří položek v cache postav)
	evicted  int // snímek posledního úklidu cache postav
}

// charKey – klíč snímku postavy v cache (dřív řetězec z fmt.Sprintf – alokace u každé postavy v každém snímku).
type charKey struct {
	kind, data, class, display, group, anim, step int
	equip                                         [NumEquip]int
	flip                                          bool
}

// Cache snímků postav: nad charCacheMax položek se uvolní ty, které se nekreslily charCacheIdle snímků
// (dřív se cache čistila jen při změně mapy a jen nad 400 položek – na mapě s mnoha příšerami rostla
// a zabírala desítky až stovky MB textur).
const (
	charCacheMax  = 300
	charCacheIdle = 90
)

type charImg struct {
	img     *ebiten.Image
	ax, ay  int        // bod uchycení v obrázku
	parts   []charPart // nad img: vrstvy s filtrem míchání a plátna nad nimi (většina postav žádné nemá)
	lastUse int        // snímek posledního kreslení
}

// free – uvolní textury snímku postavy.
func (charImage *charImg) free() {
	charImage.img.Deallocate()
	for _, part := range charImage.parts {
		part.img.Deallocate()
	}
}

// evictChars – uvolní snímky postav, které se dlouho nekreslily (all = všechny).
func (renderer *Renderer) evictChars(all bool) {
	for key, charImage := range renderer.charImgs {
		if all || renderer.frame-charImage.lastUse > charCacheIdle {
			charImage.free()
			delete(renderer.charImgs, key)
		}
	}
	renderer.evicted = renderer.frame
}

// charPart – část postavy nad prvním plátnem: buď vrstva s filtrem (screen, multiply, hard light), která se
// míchá s mapou pod sebou, nebo plátno s běžnými vrstvami, které jsou nad ní.
type charPart struct {
	img    *ebiten.Image // plátno, nebo obrázek spritu vrstvy s filtrem
	sprite *res.Sprite   // != nil: vrstva s filtrem
	layer  res.FilteredLayer
}

// charCanvas – plátno snímku postavy (ořízne se na neprůhlednou část). 192 px uřízlo hlavu God of Darkness.
const charCanvas = 512

func NewRenderer(world *World) *Renderer {
	return &Renderer{world: world, mapID: -1, featImgs: map[int]*ebiten.Image{}, itemImgs: map[int]*ebiten.Image{}, charImgs: map[charKey]*charImg{}, sprImgs: map[string]sprEntry{}}
}

func (renderer *Renderer) syncMap() {
	if renderer.mapID == renderer.world.MAP_nID || renderer.world.Layers == nil {
		return
	}
	if renderer.world.Map == nil {
		return
	}
	if renderer.ground != nil {
		renderer.ground.Deallocate()
		renderer.top.Deallocate()
	}
	for _, im := range renderer.featImgs {
		im.Deallocate()
	}
	renderer.featImgs = map[int]*ebiten.Image{}
	renderer.ground = ebiten.NewImageFromImage(renderer.world.Layers.Ground)
	renderer.top = ebiten.NewImageFromImage(renderer.world.Layers.Top)
	renderer.mapID = renderer.world.MAP_nID
	renderer.evictChars(true) // nová mapa: snímky postav staré mapy pryč
}

// featureImage – sprite objektu mapy s paletou dané mapy.
func (renderer *Renderer) featureImage(id int) (*ebiten.Image, *res.Sprite) {
	pack, err := renderer.world.Res.Pack("i_mapfeature.dat")
	if err != nil {
		return nil, nil
	}
	rgba, sprite, err := renderer.world.Res.SpriteImage(pack, id, renderer.world.Layers.Pal.Feature(id))
	if err != nil {
		return nil, nil
	}
	im, ok := renderer.featImgs[id]
	if !ok {
		im = ebiten.NewImageFromImage(rgba)
		renderer.featImgs[id] = im
	}
	return im, sprite
}

// itemIcon – ikona předmětu z i_item.dat (skupina 8).
func (renderer *Renderer) itemIcon(id int) (*ebiten.Image, *res.Sprite) {
	pack, err := renderer.world.Res.Pack("i_item.dat")
	if err != nil {
		return nil, nil
	}
	rgba, sprite, err := renderer.world.Res.SpriteImage(pack, id, nil)
	if err != nil {
		return nil, nil
	}
	im, ok := renderer.itemImgs[id]
	if !ok {
		im = ebiten.NewImageFromImage(rgba)
		renderer.itemImgs[id] = im
	}
	return im, sprite
}

// CHAR_DrawEx – vyrenderuje aktuální snímek postavy (CHAR_DrawEx) a uloží do cache.
func (renderer *Renderer) CHAR_DrawEx(character *Char) *charImg {
	world := renderer.world
	gameData := world.Res.Game
	var group, anim int
	flip := false
	if character.displayType == 0 {
		group, anim = 7, character.CHAR_GetAnimationType()
	} else {
		d := character.CHAR_FindAnimationDefine(character.Action)
		if d < 0 {
			d = character.CHAR_FindAnimationDefine(ActStand)
		}
		if d < 0 {
			return nil
		}
		animationDefine := gameData.T("ANIMATIONDEFINE")
		group = animationDefine.U8(d, 5)
		anim = animationDefine.U16(d, 6) + world.animDirOffset(d, character.Dir)
		// základní boční snímky míří doprava, při chůzi vlevo se zrcadlí
		flip = character.Dir == DirLeft
	}
	if group < 0 || group >= len(res.SpriteGroups) {
		return nil
	}
	pack, err := world.Res.Pack(res.SpriteGroups[group])
	if err != nil {
		return nil
	}
	animation, err := pack.Animation(anim)
	if err != nil || len(animation.Frames) == 0 {
		return nil
	}
	step := character.Frame % len(animation.Frames)
	if character.combat.dead || character.Action == ActDead {
		step = min(character.Frame, len(animation.Frames)-1) // animace smrti (i z události) se zastaví na posledním snímku
	}
	// CHAR_DrawEx typ 2 a CHARBOSS_DrawEx (typ 5 – bossové a jejich pomocníci, např. Aela's Snake):
	// paleta podle CHAR_GetPaletteID (MONDATA+29 / NPCINFO+7)
	var pal *res.Palette
	if character.displayType == 2 || character.displayType == 5 {
		if id := character.CHAR_GetPaletteID(); id >= 0 {
			pal, _ = pack.Palette(id)
		}
	}
	key := charKey{kind: character.Kind, data: character.Data, class: character.Class, display: character.displayType,
		group: group, anim: anim, step: step, equip: character.Equip, flip: flip}
	if charImage, ok := renderer.charImgs[key]; ok {
		charImage.lastUse = renderer.frame
		return charImage
	}
	if len(renderer.charImgs) >= charCacheMax && renderer.frame-renderer.evicted > 30 {
		renderer.evictChars(false)
	}
	if renderer.scratch == nil { // plátno 1 MB se znovu používá (NewImageFromImage si pixely zkopíruje)
		renderer.scratch = image.NewRGBA(image.Rect(0, 0, charCanvas, charCanvas))
	} else {
		clear(renderer.scratch.Pix)
	}
	canvas := renderer.scratch
	ax, ay := charCanvas/2, charCanvas*5/8
	// vrstvy s filtrem míchání (např. kruh pod zkamenělou Ameli, NPC 435) se neskládají na průhledné plátno –
	// zčernaly by; kreslí se až na mapu (drawCharImage) v původním pořadí
	var layers []res.FilteredLayer
	var canvases []*image.RGBA
	cur := canvas
	world.Res.DrawAnimFrameSplit(canvas, pack, anim, step, ax, ay, flip, character.CHAR_GetCostumePartsIndex, pal, func(layer res.FilteredLayer) *image.RGBA {
		canvases, layers = append(canvases, cur), append(layers, layer)
		cur = image.NewRGBA(image.Rect(0, 0, charCanvas, charCanvas))
		return cur
	})
	canvases = append(canvases, cur)
	if len(layers) == 0 { // bez vrstev s filtrem: jen obdélník, kde něco je (velké plátno je většinou prázdné)
		b := opaqueBounds(canvases[0])
		canvases[0] = canvases[0].SubImage(b).(*image.RGBA)
		ax, ay = ax-b.Min.X, ay-b.Min.Y
	}
	charImage := &charImg{img: ebiten.NewImageFromImage(canvases[0]), ax: ax, ay: ay, lastUse: renderer.frame}
	for i, layer := range layers {
		charImage.parts = append(charImage.parts, charPart{img: ebiten.NewImageFromImage(layer.Img), sprite: layer.Sprite, layer: layer})
		for p := 3; p < len(canvases[i+1].Pix); p += 4 { // plátno nad vrstvou, jen když na něm něco je
			if canvases[i+1].Pix[p] != 0 {
				charImage.parts = append(charImage.parts, charPart{img: ebiten.NewImageFromImage(canvases[i+1])})
				break
			}
		}
	}
	renderer.charImgs[key] = charImage
	return charImage
}

// opaqueBounds – nejmenší obdélník s neprůhlednými pixely (prázdné plátno: 1 × 1 v rohu).
func opaqueBounds(canvas *image.RGBA) image.Rectangle {
	b := canvas.Rect
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := canvas.Pix[(y-b.Min.Y)*canvas.Stride:]
		for x := b.Min.X; x < b.Max.X; x++ {
			if row[(x-b.Min.X)*4+3] != 0 {
				minX, maxX = min(minX, x), max(maxX, x+1)
				minY, maxY = min(minY, y), max(maxY, y+1)
			}
		}
	}
	if minX >= maxX {
		return image.Rect(b.Min.X, b.Min.Y, b.Min.X+1, b.Min.Y+1)
	}
	return image.Rect(minX, minY, maxX, maxY)
}

// drawCharImage – postava na cíl: plátna s volbami o (posun, průhlednost, barevný nádech stavu), vrstvy
// s filtrem přes SPR_DrawEx se správným mícháním (jen průhlednost alpha, bez nádechu).
func (renderer *Renderer) drawCharImage(dst *ebiten.Image, charImage *charImg, o *ebiten.DrawImageOptions, x, y float64, alpha float32) {
	dst.DrawImage(charImage.img, o)
	for _, part := range charImage.parts {
		if part.sprite == nil {
			dst.DrawImage(part.img, o)
			continue
		}
		l := part.layer
		blend := blendFiltered | int(l.Mask)
		switch l.Mask {
		case 0x80:
			blend = 1
		case 0x40:
			blend = 2
		}
		renderer.SPR_DrawEx(dst, part.img, part.sprite, x+float64(l.X-charImage.ax), y+float64(l.Y-charImage.ay), l.FlipH, l.FlipV, l.Rot, alpha*float32(l.Alpha)/100, blend)
	}
}

type drawable struct {
	y    int
	draw func(screen *ebiten.Image, ox, oy float64)
}

// Draw nakreslí svět. alpha (0–1) = podíl času do dalšího ticku, pro plynulý pohyb.
func (renderer *Renderer) Draw(screen *ebiten.Image, alpha float64) {
	world := renderer.world
	if world.Map == nil {
		return
	}
	renderer.syncMap()
	renderer.frame++
	lerp := func(a, b int) float64 { return float64(a) + (float64(b)-float64(a))*alpha }
	// kamera sleduje interpolovanou pozici hráče
	fx, fy := float64(world.MAP_nFocusX), float64(world.MAP_nFocusY)
	if player := world.camChar; player != nil && !player.removed {
		// MAP_ProcessShake: otřes posouvá bod pohledu (MAP_SetFocus ho pak omezí na mapu)
		px, py := player.DrawPos()
		fx = float64(clamp(int(lerp(player.PX, px))+world.ShakeX, world.focusBX, world.focusEX))
		fy = float64(clamp(int(lerp(player.PY, py))+world.ShakeY, world.focusBY, world.focusEY))
	}
	vw, vh := world.ViewSize()
	ox := float64(int(float64(vw/2) - fx))
	oy := float64(int(float64(vh/2)-fy) + world.Events.quake)
	renderer.OX, renderer.OY = ox, oy
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(ox, oy)
	screen.DrawImage(renderer.ground, op)

	// předměty na zemi (MAPITEMSYSTEM_Draw: ikona na x−8, y−8) – pod postavami
	for _, mapItem := range world.MAPITEMSYSTEM_pPool {
		im, sprite := renderer.itemIcon(world.ITEM_GetIconImage(mapItem.It))
		if im == nil {
			continue
		}
		o := &ebiten.DrawImageOptions{}
		o.GeoM.Translate(float64(mapItem.X-8-sprite.OX)+ox, float64(mapItem.Y-8-sprite.OY)+oy)
		// čerstvě upuštěný předmět krátce „vyskočí“
		if age := world.Tick - mapItem.Born; age < 6 {
			o.GeoM.Translate(0, -float64((6-age)*(age))/2)
		}
		screen.DrawImage(im, o)
	}

	// EFFECTSYSTEM_DrawGround
	for _, effect := range world.EFFECTSYSTEM_pGroundList {
		renderer.EFFECT_Draw(screen, effect, ox, oy)
	}

	var list []drawable
	for _, feature := range world.Map.Features[0] {
		mapFeature := feature
		list = append(list, drawable{mapFeature.Y, func(s *ebiten.Image, ox, oy float64) {
			im, sprite := renderer.featureImage(mapFeature.ID)
			if im == nil {
				return
			}
			o := &ebiten.DrawImageOptions{}
			if mapFeature.Flip {
				o.GeoM.Scale(-1, 1)
				o.GeoM.Translate(float64(sprite.W), 0)
				o.GeoM.Translate(float64(mapFeature.X+sprite.OX+1-sprite.W), float64(mapFeature.Y-sprite.OY))
			} else {
				o.GeoM.Translate(float64(mapFeature.X-sprite.OX), float64(mapFeature.Y-sprite.OY))
			}
			o.GeoM.Translate(ox, oy)
			s.DrawImage(im, o)
		}})
	}
	// GOBJ_Draw: kruhy na vodě ve vrstvě objektů
	if uiPack, err := world.Res.Pack("i_ui.dat"); err == nil {
		for _, obj := range world.GOBJSYSTEM_pList {
			id, alpha, ok := GOBJ_Sprite(obj)
			if !ok {
				continue
			}
			x, y := obj.X, obj.Y
			list = append(list, drawable{y - 1, func(s *ebiten.Image, ox, oy float64) {
				if img, sprite := renderer.sprImage(uiPack, "i_ui.dat", id); img != nil {
					renderer.SPR_DrawEx(s, img, sprite, float64(x)+ox, float64(y)+oy, false, false, 0, alpha, 0)
				}
			}})
		}
	}
	for _, character := range world.CHARSYSTEM_pPool {
		char := character
		if char.Hidden() || world.OffStage(char) || char.HiddenFromPlayer() {
			continue
		}
		dx, dy := char.DrawPos()
		x, y := lerp(char.PX, dx), lerp(char.PY, dy)
		list = append(list, drawable{int(y), func(s *ebiten.Image, ox, oy float64) {
			if char.combat.dead && char.Kind != KindMonster && char.Team == TeamPlayer {
				// padlý člen družiny leží jako tělo (ikona předmětu 559 „Comrade's Corpse“); nepřátelské NPC
				// (Kundin) leží v póze ActDead jako po příkazu události 23
				if im, sprite := renderer.itemIcon(world.ItemIcon(ItemCorpse)); im != nil {
					o := &ebiten.DrawImageOptions{}
					o.GeoM.Translate(float64(int(x)-8-sprite.OX)+ox, float64(int(y)-8-sprite.OY)+oy)
					s.DrawImage(im, o)
				}
				return
			}
			charImage := renderer.CHAR_DrawEx(char)
			if charImage == nil {
				return
			}
			o := &ebiten.DrawImageOptions{}
			o.GeoM.Translate(float64(int(x))-float64(charImage.ax)+ox, float64(int(y))-float64(charImage.ay)+oy)
			if char.combat.dead && char.Kind == KindMonster {
				o.ColorScale.ScaleAlpha(float32(max(0, 12-char.combat.deadTicks)) / 12)
			}
			if a := char.CHAR_IsAlpha(); a < 1 {
				o.ColorScale.ScaleAlpha(a)
			}
			CHAR_SetStateFilter(char, world.Tick, &o.ColorScale)
			alpha := float32(1)
			if char.combat.dead && char.Kind == KindMonster {
				alpha = float32(max(0, 12-char.combat.deadTicks)) / 12
			}
			if a := char.CHAR_IsAlpha(); a < 1 {
				alpha *= a
			}
			renderer.drawCharImage(s, charImage, o, float64(int(x))+ox, float64(int(y))+oy, alpha)
			// CHAR_Draw kreslí ve vodě pod postavu tmavou elipsu (i_ui.dat 155) – na přání bez stínu, zůstávají jen kruhy na vodě
			if char.hitFlash { // field_24f bit0: GRP_SetGamma(50) na jeden snímek
				o.Blend = ebiten.BlendLighter
				o.ColorScale.ScaleAlpha(0.35)
				s.DrawImage(charImage.img, o)
			}
			fx, fy := float64(int(x))+ox, float64(int(y))+oy
			renderer.CHAR_DrawEffects(s, char, fx, fy)
			renderer.CHAR_DrawGauge(s, char, fx, fy)
			renderer.CHAR_DrawInfoState(s, char, fx, fy)
		}})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].y < list[j].y })
	for _, d := range list {
		d.draw(screen, ox, oy)
	}
	// ACTTRANSSYSTEM_Draw, EFFECTSYSTEM_DrawTop (+ čísla poškození), MAP_DrawTopLayer
	renderer.ACTTRANSSYSTEM_Draw(screen, ox, oy)
	for _, effect := range world.EFFECTSYSTEM_pTopList {
		renderer.EFFECT_Draw(screen, effect, ox, oy)
	}
	for _, damage := range world.EFFECTSYSTEM_pDamage {
		renderer.EFFECTDAMAGE_Draw(screen, damage, ox, oy)
	}
	screen.DrawImage(renderer.top, op)
	renderer.WEATHERSYSTEM_Draw(screen, ox, oy) // GAMESTATE_Draw*: po MAP_DrawTopLayer
}

// DrawChar nakreslí postavu na pozici obrazovky (x, y) = bod nohou (např. v menu).
func (renderer *Renderer) DrawChar(screen *ebiten.Image, character *Char, x, y float64, alpha float32) {
	charImage := renderer.CHAR_DrawEx(character)
	if charImage == nil {
		return
	}
	o := &ebiten.DrawImageOptions{}
	o.GeoM.Translate(float64(int(x))-float64(charImage.ax), float64(int(y))-float64(charImage.ay))
	if alpha < 1 {
		o.ColorScale.ScaleAlpha(alpha)
	}
	renderer.drawCharImage(screen, charImage, o, float64(int(x)), float64(int(y)), alpha)
}

// NewMenuRenderer – renderer jen pro postavy mimo mapu (menu, uložené pozice).
func NewMenuRenderer(world *World) *Renderer { return NewRenderer(world) }

// Barevné tóny stavů (CHAR_SetToxicFilter/BloodFilter/DestructionFilter, g_51fc0c…): tři střídající se
// barvy podle snímku; míření (stav 10) ztmaví (GRP_SetGamma −51).
var stateTone = map[int][3][3]float32{
	StateToxic:       {{84, 135, 60}, {69, 176, 19}, {74, 121, 73}},
	StateBlood:       {{120, 56, 53}, {195, 10, 0}, {129, 68, 65}},
	StateDestruction: {{56, 68, 138}, {2, 30, 192}, {74, 2, 192}},
}

// CHAR_SetStateFilter – obarvení postavy podle stavů.
func CHAR_SetStateFilter(character *Char, frame int, cs *ebiten.ColorScale) {
	if character.HasState(StateSniping) {
		cs.Scale(0.8, 0.8, 0.8, 1)
	}
	for _, id := range []int{StateToxic, StateBlood, StateDestruction} {
		if !character.HasState(id) {
			continue
		}
		t := stateTone[id][frame%3]
		m := max(t[0], t[1], t[2], 1)
		cs.Scale(0.45+0.55*t[0]/m, 0.45+0.55*t[1]/m, 0.45+0.55*t[2]/m, 1)
	}
	// port: rány pulzujícím nádechem (krvácení červeně, infekce nažloutle zeleně, popálení oranžově, prokletí
	// fialově, koroze žlutozeleně, omrznutí modře; pavučina bez nádechu) – kreslí se první aktivní
	for kind, tint := range woundTints {
		if character.wounded(kind) && tint != [3]float32{} {
			k := [3]float32{1, 0.75, 0.55}[frame/2%3]
			cs.Scale(1-tint[0]*k, 1-tint[1]*k, 1-tint[2]*k, 1)
			break
		}
	}
	if character.HasState(StateDarkness) { // CHAR_SetInternalDarknessFilter
		k := [4]float32{0.84, 0.8, 0.77, 0.8}[frame&3]
		cs.Scale(k, k, k, 1)
	}
}

// woundTints – o kolik se u rány ztlumí R, G, B (při plném pulzu).
var woundTints = [numWounds][3]float32{
	woundBleed: {0, 0.45, 0.45}, woundInfection: {0.25, 0.05, 0.55}, woundBurn: {0, 0.3, 0.6},
	woundCurse: {0.2, 0.5, 0}, woundCorrosion: {0.2, 0, 0.5}, woundFrost: {0.45, 0.2, 0},
}

// OffStage – postava „za scénou“: událost ji odložila na neprůchozí dlaždici u okraje mapy (např. Charmer
// Shuiga na 1,1, kde v originálu jen mluví portrétem). Malá obrazovka originálu ji neukázala, širší okno
// by ji ukázalo ve tmě mimo mapu – nekreslí se, dokud nevejde na mapu.
func (world *World) OffStage(character *Char) bool {
	if world.Map == nil || character.Kind == KindMonster {
		return false
	}
	tx, ty := character.X>>4, character.Y>>4
	if tx > 1 && ty > 1 && tx < world.Map.W-2 && ty < world.Map.H-2 {
		return false
	}
	return world.MAP_IsBlocking(tx, ty)
}

// ---------- SNASYS: kreslení snímků a animací přímo na GPU ----------
//
// Postavy se skládají na CPU do cache (CHAR_DrawEx), ale efekty kouzel používají průsvitnost a režimy
// „screen“ (záře) a „multiply“, které se musí míchat s tím, co už je na obrazovce. Proto se efekty,
// střely a čísla poškození kreslí vrstvu po vrstvě s odpovídajícím režimem míchání (GRP_AddFilter).

// blendScreen – 1-(1-s)(1-d) = s + d(1-s) (s předem vynásobenou průhledností).
var blendScreen = ebiten.Blend{
	BlendFactorSourceRGB:        ebiten.BlendFactorOne,
	BlendFactorSourceAlpha:      ebiten.BlendFactorZero,
	BlendFactorDestinationRGB:   ebiten.BlendFactorOneMinusSourceColor,
	BlendFactorDestinationAlpha: ebiten.BlendFactorOne,
	BlendOperationRGB:           ebiten.BlendOperationAdd,
	BlendOperationAlpha:         ebiten.BlendOperationAdd,
}

// blendMultiply – s*d + d(1-α).
var blendMultiply = ebiten.Blend{
	BlendFactorSourceRGB:        ebiten.BlendFactorDestinationColor,
	BlendFactorSourceAlpha:      ebiten.BlendFactorZero,
	BlendFactorDestinationRGB:   ebiten.BlendFactorOneMinusSourceAlpha,
	BlendFactorDestinationAlpha: ebiten.BlendFactorOne,
	BlendOperationRGB:           ebiten.BlendOperationAdd,
	BlendOperationAlpha:         ebiten.BlendOperationAdd,
}

// sprImage – sprite balíku jako obrázek Ebitengine (cache).
func (renderer *Renderer) sprImage(spritePack *res.Pack, pack string, id int) (*ebiten.Image, *res.Sprite) {
	key := fmt.Sprint(pack, "/", id)
	if entry, ok := renderer.sprImgs[key]; ok {
		return entry.img, entry.spr
	}
	rgba, sprite, err := renderer.world.Res.SpriteImage(spritePack, id, nil)
	var entry sprEntry
	if err == nil && rgba.Rect.Dx() > 0 && rgba.Rect.Dy() > 0 {
		entry = sprEntry{ebiten.NewImageFromImage(rgba), sprite}
	}
	renderer.sprImgs[key] = entry
	return entry.img, entry.spr
}

type sprEntry struct {
	img *ebiten.Image
	spr *res.Sprite
}

// blendFiltered | maska filtrů vrstvy (bit7 screen, bit6 multiply, bit5 hard light) – kreslí shader.
const blendFiltered = 0x100

// SPR_DrawEx – sprite s bodem uchycení na (x, y): zrcadlení, rotace kolem bodu uchycení (ve směru
// hodinových ručiček), průhlednost 0–1 a režim míchání (0 normální, 1 screen, 2 multiply, 3 aditivní).
func (renderer *Renderer) SPR_DrawEx(dst, img *ebiten.Image, sprite *res.Sprite, x, y float64, flipH, flipV bool, rot int, alpha float32, blend int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	o := &ebiten.DrawImageOptions{}
	if flipH {
		o.GeoM.Scale(-1, 1)
		o.GeoM.Translate(float64(w), 0)
	}
	if flipV {
		o.GeoM.Scale(1, -1)
		o.GeoM.Translate(0, float64(h))
	}
	left, top := -sprite.OX, -sprite.OY
	if flipH {
		left = sprite.OX + 1 - w
	}
	if flipV {
		top = sprite.OY + 1 - h
	}
	o.GeoM.Translate(float64(left), float64(top))
	if rot%360 != 0 {
		o.GeoM.Rotate(float64(rot) * math.Pi / 180)
	}
	o.GeoM.Translate(x, y)
	if alpha < 1 {
		o.ColorScale.ScaleAlpha(alpha)
	}
	switch blend {
	case 1:
		o.Blend = blendScreen
	case 2:
		o.Blend = blendMultiply
	case 3:
		o.Blend = ebiten.BlendLighter
	}
	if blend&blendFiltered != 0 {
		renderer.drawFiltered(dst, img, o.GeoM, alpha, byte(blend))
		return
	}
	dst.DrawImage(img, o)
}

// SNASYS_DrawFrame – složený snímek (vrstvy FrameLayer) na pozici (x, y).
func (renderer *Renderer) SNASYS_DrawFrame(dst *ebiten.Image, group, frame int, x, y float64, flip bool, alpha float32, extraBlend int) {
	if group < 0 || group >= len(res.SpriteGroups) {
		return
	}
	name := res.SpriteGroups[group]
	pack, err := renderer.world.Res.Pack(name)
	if err != nil {
		return
	}
	frameData, err := pack.Frame(frame)
	if err != nil {
		return
	}
	for _, layer := range frameData.Layers {
		if layer.Flags&1 != 0 { // kostýmní vrstvy efekty nemají
			continue
		}
		img, sprite := renderer.sprImage(pack, name, layer.Sprite)
		if img == nil {
			continue
		}
		lx := x + float64(layer.X)
		hflip := layer.Flags&0x40 != 0
		rot := layer.Rot
		if flip {
			lx = x - float64(layer.X)
			hflip = !hflip
			if rot != 0 {
				rot = 360 - rot
			}
		}
		a := alpha
		if v := int(layer.Filter&31) * 10; v != 0 && v != 100 {
			a *= float32(v) / 100
		} else if layer.Alpha < 100 {
			a *= float32(layer.Alpha) / 100
		}
		// SNASYS_DrawFrame: bit7 GRP_FilterScreen, bit6 GRP_FilterMultiply, bit5 GRP_FilterHardLight – v tomto
		// pořadí za sebou (GRP_MakeFilter: každý další dostane výsledek předchozího). Samotný screen a multiply
		// zvládne pevné míchání, ostatní (hard light, kombinace) shader (blendFiltered).
		blend := extraBlend
		switch mask := layer.Filter & 0xe0; mask {
		case 0:
		case 0x80:
			blend = 1
		case 0x40:
			blend = 2
		default:
			blend = blendFiltered | int(mask)
		}
		renderer.SPR_DrawEx(dst, img, sprite, lx, y+float64(layer.Y), hflip, layer.Flags&0x80 != 0, rot, a, blend)
	}
}

// SNASYS_DrawAnimationEx – snímek step animace anim skupiny group na pozici (x, y).
func (renderer *Renderer) SNASYS_DrawAnimationEx(dst *ebiten.Image, group, anim, step int, x, y float64, flip bool, alpha float32) {
	if group < 0 || group >= len(res.SpriteGroups) {
		return
	}
	pack, err := renderer.world.Res.Pack(res.SpriteGroups[group])
	if err != nil {
		return
	}
	animation, err := pack.Animation(anim)
	if err != nil || len(animation.Frames) == 0 {
		return
	}
	aniFrame := animation.Frames[step%len(animation.Frames)]
	fx := x + float64(aniFrame.X)
	fl := flip
	if flip {
		fx = x - float64(aniFrame.X)
	}
	if aniFrame.Flags&0x40 != 0 {
		fl = !fl
	}
	renderer.SNASYS_DrawFrame(dst, group, aniFrame.Frame, fx, y+float64(aniFrame.Y), fl, alpha, 0)
}

// EFFECT_Draw – efekt z globálního seznamu na jeho pozici.
func (renderer *Renderer) EFFECT_Draw(dst *ebiten.Image, effect *EFFECT, ox, oy float64) {
	renderer.SNASYS_DrawAnimationEx(dst, effect.Group, effect.Anim, effect.Frame, float64(effect.X)+ox, float64(effect.Y)+oy, effect.Flip, 1)
}

// ACTTRANSSYSTEM_Draw – střely: animace efektu, nebo natočený sprite z i_ui.dat (šípy),
// u ACTTRANSMIT+1 bit2 kreslený aditivně (ohnivé šípy).
func (renderer *Renderer) ACTTRANSSYSTEM_Draw(dst *ebiten.Image, ox, oy float64) {
	world := renderer.world
	gameData := world.Res.Game
	actTransmit, effectInfo := gameData.T("ACTTRANSMIT"), gameData.T("EFFECTINFO")
	for _, trans := range world.ACTTRANSSYSTEM_pPool {
		x, y := float64(trans.X)+ox, float64(trans.Y)+oy
		if trans.Type == TransEffect {
			if trans.Effect < effectInfo.Count {
				renderer.SNASYS_DrawAnimationEx(dst, effectInfo.S8(trans.Effect, 4), effectInfo.S16(trans.Effect, 0), trans.Frame, x, y, false, 1)
			}
			continue
		}
		if trans.State == 2 {
			continue
		}
		fl := actTransmit.U8(trans.Trans, 1)
		if fl&1 != 0 {
			pack, err := world.Res.Pack("i_ui.dat")
			if err != nil {
				continue
			}
			img, sprite := renderer.sprImage(pack, "i_ui.dat", trans.Effect)
			if img == nil {
				continue
			}
			blend := 0
			if fl&4 != 0 {
				blend = 3 // GRP_AddFilter(5)
			}
			renderer.SPR_DrawEx(dst, img, sprite, x, y, false, false, trans.Rot, 1, blend)
			continue
		}
		renderer.CHARBOSS_AddEffectTail(dst, trans, ox, oy)
		if trans.Effect < effectInfo.Count && trans.Len > 0 {
			yy := y
			if trans.Act == 158 || trans.Act == 160 || trans.Act == 94 || trans.Act == 99 {
				yy -= 5
			}
			renderer.SNASYS_DrawAnimationEx(dst, effectInfo.S8(trans.Effect, 4), effectInfo.S16(trans.Effect, 0), trans.Frame%trans.Len, x, yy, false, 1)
		}
	}
}

// CHARBOSS_AddEffectTail – ohon za některými střelami (koule a střely bossů): tři slábnoucí kopie
// animace na předchozích pozicích dráhy.
func (renderer *Renderer) CHARBOSS_AddEffectTail(dst *ebiten.Image, trans *ACTTRANS, ox, oy float64) {
	switch trans.Act {
	case 94, 99, 113, 114, 120, 121, 122, 128, 129, 130, 142, 145, 158, 160, 174, 177:
	default:
		return
	}
	effectInfo := renderer.world.Res.Game.T("EFFECTINFO")
	if trans.Effect >= effectInfo.Count || trans.Len <= 0 {
		return
	}
	dx, dy := float64(trans.X-trans.BX), float64(trans.Y-trans.BY)
	d := math.Hypot(dx, dy)
	if d < 1 {
		return
	}
	for k := 3; k >= 1; k-- {
		back := float64(k * 6)
		if back > d {
			continue
		}
		x := float64(trans.X) - dx/d*back + ox
		y := float64(trans.Y) - dy/d*back + oy
		renderer.SNASYS_DrawAnimationEx(dst, effectInfo.S8(trans.Effect, 4), effectInfo.S16(trans.Effect, 0), (trans.Frame+trans.Len-k)%trans.Len, x, y, false, float32(4-k)*0.2)
	}
}

// EFFECTDAMAGE_Draw – číslo poškození písmem i_imgfont.dat (CombatNumber SY/BY/SR),
// vycentrované, mezera 1 px mezi číslicemi.
func (renderer *Renderer) EFFECTDAMAGE_Draw(dst *ebiten.Image, damage *EFFECTDAMAGE, ox, oy float64) {
	var base int
	switch damage.Type {
	case 1:
		base = 104 // IMGFONT_GetCombatNumberSY: malé žluté
	case 2:
		base = 84 // IMGFONT_GetCombatNumberBY: velké žluté
	case 3, 4:
		base = 94 // IMGFONT_GetCombatNumberSR: malé červené
	default:
		return
	}
	if damage.Alpha <= 0 {
		return
	}
	pack, err := renderer.world.Res.Pack("i_imgfont.dat")
	if err != nil {
		return
	}
	digits := fmt.Sprint(damage.Value)
	width := -1
	for _, ch := range digits {
		if img, _ := renderer.sprImage(pack, "i_imgfont.dat", base+int(ch-'0')); img != nil {
			width += img.Bounds().Dx() + 1
		}
	}
	x := float64(damage.X) - float64(width/2) + ox
	a := float32(min(damage.Alpha, 100)) / 100
	for _, ch := range digits {
		img, sprite := renderer.sprImage(pack, "i_imgfont.dat", base+int(ch-'0'))
		if img == nil {
			continue
		}
		renderer.SPR_DrawEx(dst, img, sprite, x, float64(damage.Y)+oy, false, false, 0, a, 0)
		x += float64(img.Bounds().Dx() + 1)
	}
}

// CHAR_DrawEffects – část CHAR_Draw po postavě: efekty postavy (+0x1f0), smyčkové efekty buffů
// (BUFFDATA+7 po doběhnutí úvodního +6) a stavů (CHARACTERSTATE+0); EFFECTINFO+2 bit4 = u hlavy.
func (renderer *Renderer) CHAR_DrawEffects(dst *ebiten.Image, character *Char, x, y float64) {
	world := renderer.world
	gameData := world.Res.Game
	effectInfo := gameData.T("EFFECTINFO")
	_, faceY := character.CHAR_GetFaceOffset()
	at := func(id int) float64 {
		if id >= 0 && id < effectInfo.Count && effectInfo.U8(id, 2)&16 != 0 {
			return y - float64(faceY) + 18
		}
		return y
	}
	for _, effect := range character.effects {
		renderer.SNASYS_DrawAnimationEx(dst, effect.Group, effect.Anim, effect.Frame, x, at(effect.ID), false, 1)
	}
	buffData := gameData.T("BUFFDATA")
	for _, activeBuff := range character.buffs {
		start := 0
		if e := buffData.S8(activeBuff.id, 6); e >= 0 && e < effectInfo.Count {
			start = world.SNASYS_GetFrameSize(effectInfo.S8(e, 4), effectInfo.S16(e, 0))
		}
		if activeBuff.tick <= start {
			continue
		}
		e := buffData.S8(activeBuff.id, 7)
		if e < 0 || e >= effectInfo.Count {
			continue
		}
		if n := world.SNASYS_GetFrameSize(effectInfo.S8(e, 4), effectInfo.S16(e, 0)); n > 0 {
			renderer.SNASYS_DrawAnimationEx(dst, effectInfo.S8(e, 4), effectInfo.S16(e, 0), activeBuff.tick%n, x, at(e), false, 1)
		}
	}
	characterState := gameData.T("CHARACTERSTATE")
	for _, state := range character.stateList {
		id := state.ID
		if id < 0 || id >= characterState.Count {
			continue
		}
		e := characterState.S8(id, 0)
		if e < 0 || e >= effectInfo.Count {
			continue
		}
		if n := world.SNASYS_GetFrameSize(effectInfo.S8(e, 4), effectInfo.S16(e, 0)); n > 0 {
			renderer.SNASYS_DrawAnimationEx(dst, effectInfo.S8(e, 4), effectInfo.S16(e, 0), world.Tick%n, x, at(e), false, 1)
		}
	}
}

// CHAR_DrawInfoState – značka úkolu nad NPC (CHAR_Draw, mimo události): animace podle stavu 2–5.
func (renderer *Renderer) CHAR_DrawInfoState(dst *ebiten.Image, character *Char, x, y float64) {
	world := renderer.world
	if character.Kind != KindNPC || world.EVTSYSTEM_IsActive() {
		return
	}
	st := world.CHAR_UpdateInfoState(character)
	if st < 2 || st > 5 {
		return
	}
	anim := charInfoAnim[st-2]
	n := world.SNASYS_GetFrameSize(1, anim)
	if n <= 0 {
		return
	}
	fx, fy := character.CHAR_GetFaceOffset()
	renderer.SNASYS_DrawAnimationEx(dst, 1, anim, world.Tick%n, x-float64(fx), y-float64(fy)-20, false, 1)
}

// CHAR_DrawGauge – malé ukazatele života a many nad postavami hráčovy strany (rámeček i_ui.dat 77,
// značka hlavní postavy 76), jako v CHAR_Draw.
func (renderer *Renderer) CHAR_DrawGauge(dst *ebiten.Image, character *Char, x, y float64) {
	world := renderer.world
	if character.Action == ActDead || !character.Alive() {
		return
	}
	if character.Team != TeamPlayer && !world.inParty(character) {
		return
	}
	if character.Kind == KindNPC && !world.inParty(character) && character != world.PLAYER_pActivePlayer {
		return // NPC mimo družinu (společníci z NPC ukazatel mají)
	}
	pack, err := world.Res.Pack("i_ui.dat")
	if err != nil {
		return
	}
	fx, fy := character.CHAR_GetFaceOffset()
	gx := x - float64(fx) - 9
	gy := y - float64(fy) - 20
	if img, sprite := renderer.sprImage(pack, "i_ui.dat", 77); img != nil {
		renderer.SPR_DrawEx(dst, img, sprite, gx, gy, false, false, 0, 1, 0)
	}
	bar := func(yy float64, v, m int, col color.RGBA) {
		if m <= 0 {
			return
		}
		n := min(max(v*16/m, 0), 16)
		if n > 0 {
			renderer.fillRect(dst, gx+1, yy, float64(n), 2, col)
		}
	}
	bar(gy+1, character.HP, character.CHAR_GetAttr(AttrMaxHP), COLOR_nValue[4])
	// vyvolaný a ovládnutý ukazují místo many zbývající čas
	state := character.CHAR_FindCharState(StateSummoned)
	if state == nil {
		state = character.CHAR_FindCharState(StateMindControl)
	}
	if state != nil {
		bar(gy+4, state.Time-state.Elapsed, state.Time, COLOR_nValue[6])
	} else {
		bar(gy+4, character.MP, character.CHAR_GetAttr(AttrMaxMP), COLOR_nValue[5])
	}
	if character == world.PLAYER_pActivePlayer {
		if img, sprite := renderer.sprImage(pack, "i_ui.dat", 76); img != nil {
			renderer.SPR_DrawEx(dst, img, sprite, gx-8, gy-1, false, false, 0, 1, 0)
		}
	}
}

// COLOR_nValue – barvy rozhraní (COLOR_Initialize).
var COLOR_nValue = [16]color.RGBA{
	{255, 255, 255, 255}, {0, 0, 0, 255}, {32, 144, 32, 255}, {255, 255, 128, 255},
	{40, 192, 0, 255}, {15, 124, 249, 255}, {237, 127, 0, 255}, {192, 128, 192, 255},
	{209, 106, 121, 255}, {161, 63, 231, 255}, {146, 137, 97, 255}, {121, 116, 94, 255},
	{144, 136, 148, 255}, {130, 80, 153, 255}, {168, 0, 255, 255}, {151, 99, 181, 255},
}

var whitePixel *ebiten.Image

func (renderer *Renderer) fillRect(dst *ebiten.Image, x, y, w, h float64, col color.RGBA) {
	if whitePixel == nil {
		whitePixel = ebiten.NewImage(1, 1)
		whitePixel.Fill(color.White)
	}
	o := &ebiten.DrawImageOptions{}
	o.GeoM.Scale(w, h)
	o.GeoM.Translate(x, y)
	o.ColorScale.ScaleWithColor(col)
	dst.DrawImage(whitePixel, o)
}

// ---------- filtry vrstev GRP (hard light a kombinace) ----------
//
// Originál míchá pixel přes tabulku GRP_pFilter[cíl][zdroj]: první filtr f1(d, s), další fk(d, předchozí)
// (GRP_MakeFilter), pak průhlednost vrstvy (lerp k cíli). Hard light (GRP_FilterHardLight) ani kombinace se
// pevným mícháním Ebitengine udělat nedají – shader dostane kopii pozadí pod spritem a sprite převedený do
// téhož obdélníku a výsledek zapíše zpět. Šedá 50 % je u hard light neutrální (pozadí efektů zmizí).

const grpFilterKage = `//kage:unit pixels
package main

var Screen float
var Multiply float
var Hard float
var Alpha float

func hardLight(d, s vec3) vec3 {
	lo := 2 * d * s
	hi := 1 - 2*(1-d)*(1-s)
	return mix(hi, lo, step(s, vec3(0.5)))
}

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	d4 := imageSrc0At(src)
	s4 := imageSrc1At(src)
	d := vec3(0)
	if d4.a > 0 {
		d = d4.rgb / d4.a
	}
	s := vec3(0)
	if s4.a > 0 {
		s = s4.rgb / s4.a
	}
	r := s
	if Screen > 0 {
		r = r + d - r*d
	}
	if Multiply > 0 {
		r = r * d
	}
	if Hard > 0 {
		r = hardLight(d, r)
	}
	out := mix(d, clamp(r, 0, 1), s4.a*Alpha)
	return vec4(out*d4.a, d4.a)
}
`

var (
	grpShader          *ebiten.Shader
	grpShaderFailed    bool
	grpTmpDst, grpTmpS *ebiten.Image
)

// drawFiltered – sprite img s transformací geo, průhledností alpha a maskou filtrů (bit7 screen, bit6 multiply,
// bit5 hard light) přes shader. Když se shader nepřeloží, kreslí se normálně.
func (renderer *Renderer) drawFiltered(dst, img *ebiten.Image, geo ebiten.GeoM, alpha float32, mask byte) {
	if grpShader == nil && !grpShaderFailed {
		s, err := ebiten.NewShader([]byte(grpFilterKage))
		grpShader, grpShaderFailed = s, err != nil
	}
	if grpShader == nil {
		o := &ebiten.DrawImageOptions{GeoM: geo}
		o.ColorScale.ScaleAlpha(alpha)
		dst.DrawImage(img, o)
		return
	}
	// obdélník spritu po transformaci (rotace, zrcadlení) v souřadnicích cíle, oříznutý na cíl
	w, h := float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range [][2]float64{{0, 0}, {w, 0}, {0, h}, {w, h}} {
		x, y := geo.Apply(p[0], p[1])
		minX, minY, maxX, maxY = math.Min(minX, x), math.Min(minY, y), math.Max(maxX, x), math.Max(maxY, y)
	}
	box := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY))).Intersect(dst.Bounds())
	if box.Empty() {
		return
	}
	bw, bh := box.Dx(), box.Dy()
	if grpTmpDst == nil || grpTmpDst.Bounds().Dx() < bw || grpTmpDst.Bounds().Dy() < bh {
		size := max(bw, bh, 256)
		grpTmpDst, grpTmpS = ebiten.NewImage(size, size), ebiten.NewImage(size, size)
	}
	rect := image.Rect(0, 0, bw, bh)
	tmpD := grpTmpDst.SubImage(rect).(*ebiten.Image)
	tmpS := grpTmpS.SubImage(rect).(*ebiten.Image)
	// pozadí pod spritem
	tmpD.Clear()
	// (výřez SubImage se kreslí od svého levého horního rohu – posun netřeba)
	tmpD.DrawImage(dst.SubImage(box).(*ebiten.Image), &ebiten.DrawImageOptions{Blend: ebiten.BlendCopy})
	// sprite převedený do obdélníku
	tmpS.Clear()
	os := &ebiten.DrawImageOptions{GeoM: geo}
	os.GeoM.Translate(-float64(box.Min.X), -float64(box.Min.Y))
	tmpS.DrawImage(img, os)
	// výsledek zpět na cíl
	flag := func(bit byte) float32 {
		if mask&bit != 0 {
			return 1
		}
		return 0
	}
	op := &ebiten.DrawRectShaderOptions{Blend: ebiten.BlendCopy}
	op.Images[0], op.Images[1] = tmpD, tmpS
	op.Uniforms = map[string]any{"Screen": flag(0x80), "Multiply": flag(0x40), "Hard": flag(0x20), "Alpha": alpha}
	op.GeoM.Translate(float64(box.Min.X), float64(box.Min.Y))
	dst.DrawRectShader(bw, bh, grpShader, op)
}
