package res

import (
	"encoding/binary"
	"fmt"
	"io"
	"sync"
	"unicode/utf16"
)

// Typy položek v balíku SNA (i_*.dat), ve stejném pořadí jako počty v hlavičce.
const (
	ItemSprite = iota
	ItemCostume
	ItemFrame
	ItemAnimation
	ItemPaletteGroup
	ItemPalette
	numItemTypes
)

// Pack je balík spritů (i_character.dat, i_monster0.dat, i_tile.dat …).
// Formát: u32 počet položek, 6× u16 počty podle typu, (počet+1)× u24 offsety
// (bit 23 = položka je komprimovaná LZMA), pak data.
type Pack struct {
	Name   string
	Counts [numItemTypes]int
	Base   [numItemTypes]int // index první položky daného typu
	data   []byte
	offs   []int

	mu      sync.Mutex
	items   map[int][]byte
	sprites map[int]*Sprite
	frames  map[int]*Frame
	anims   map[int]*Animation
	costume map[int]*Costume
	pals    map[int]*Palette
}

func ParsePack(name string, b []byte) (*Pack, error) {
	if len(b) < 16 {
		return nil, fmt.Errorf("%s: krátký balík", name)
	}
	n := u32(b, 0)
	if 16+3*(n+1) > len(b) {
		return nil, fmt.Errorf("%s: neplatný počet položek %d", name, n)
	}
	pack := &Pack{Name: name, data: b, offs: make([]int, n+1),
		items: map[int][]byte{}, sprites: map[int]*Sprite{}, frames: map[int]*Frame{},
		anims: map[int]*Animation{}, costume: map[int]*Costume{}, pals: map[int]*Palette{}}
	base := 0
	for t := 0; t < numItemTypes; t++ {
		pack.Counts[t] = u16(b, 4+2*t)
		pack.Base[t] = base
		base += pack.Counts[t]
	}
	for i := 0; i <= n; i++ {
		pack.offs[i] = u24(b, 16+3*i)
	}
	return pack, nil
}

func (pack *Pack) Len() int { return len(pack.offs) - 1 }

// Item vrátí rozbalená data položky i (globální index).
func (pack *Pack) Item(i int) ([]byte, error) {
	if i < 0 || i >= pack.Len() {
		return nil, fmt.Errorf("%s: položka %d mimo rozsah", pack.Name, i)
	}
	pack.mu.Lock()
	if d, ok := pack.items[i]; ok {
		pack.mu.Unlock()
		return d, nil
	}
	pack.mu.Unlock()
	a, b := pack.offs[i]&0x7fffff, pack.offs[i+1]&0x7fffff
	if a > b || b > len(pack.data) {
		return nil, fmt.Errorf("%s: poškozená položka %d", pack.Name, i)
	}
	d := pack.data[a:b]
	if pack.offs[i]&0x800000 != 0 {
		var err error
		// blok LZMA ve hře: 1 bajt příznak, 5 B vlastnosti, 4 B velikost, 4 B rezerva, data (LZMA_DecodeEx)
		if len(d) < 14 {
			return nil, fmt.Errorf("%s/%d: krátký LZMA blok", pack.Name, i)
		}
		if d, err = DecodeLZMA(d[1:]); err != nil {
			return nil, fmt.Errorf("%s/%d: %w", pack.Name, i, err)
		}
	}
	pack.mu.Lock()
	pack.items[i] = d
	pack.mu.Unlock()
	return d, nil
}

// Sprite podle globálního indexu (stejně jako v datech snímků).
func (pack *Pack) Sprite(i int) (*Sprite, error) {
	pack.mu.Lock()
	sprite, ok := pack.sprites[i]
	pack.mu.Unlock()
	if ok {
		return sprite, nil
	}
	d, err := pack.Item(i)
	if err != nil {
		return nil, err
	}
	sprite, err = ParseSprite(d)
	if err != nil {
		return nil, fmt.Errorf("%s/%d: %w", pack.Name, i, err)
	}
	pack.mu.Lock()
	pack.sprites[i] = sprite
	pack.mu.Unlock()
	return sprite, nil
}

// Palette podle globálního indexu položky.
func (pack *Pack) Palette(i int) (*Palette, error) {
	pack.mu.Lock()
	pl, ok := pack.pals[i]
	pack.mu.Unlock()
	if ok {
		return pl, nil
	}
	d, err := pack.Item(i)
	if err != nil {
		return nil, err
	}
	pl, err = ParsePalette(d)
	if err != nil {
		return nil, err
	}
	pack.mu.Lock()
	pack.pals[i] = pl
	pack.mu.Unlock()
	return pl, nil
}

// PaletteGroup = seznam ID spritů, kterým se přiřadí stejná paleta (PALETTEGROUP_Load).
func (pack *Pack) PaletteGroup(i int) ([]int, error) {
	d, err := pack.Item(i)
	if err != nil {
		return nil, err
	}
	if len(d) < 2 {
		return nil, nil
	}
	n := u16(d, 0)
	out := make([]int, 0, n)
	for k := 0; k < n && 2+2*k+1 < len(d); k++ {
		out = append(out, u16(d, 2+2*k))
	}
	return out, nil
}

// FrameLayer – jedna vrstva složeného snímku (14 B v paměti, 10 B v souboru).
type FrameLayer struct {
	Flags  byte // bit0 = kostýmní slot, bit6 = zrcadlit vodorovně, bit7 = svisle
	Rot    int  // stupně
	Alpha  int  // 0–100 (100 = neprůhledné)
	Sprite int  // globální index spritu, nebo (kostým<<8 | slot) při Flags&1
	X, Y   int
	Filter byte // bit7 = screen, bit6 = multiply, bit5 = hard light, bity 0–4 = průhlednost/10
}

type Frame struct {
	Layers []FrameLayer
}

func ParseFrame(b []byte) (*Frame, error) {
	if len(b) < 1 {
		return nil, fmt.Errorf("prázdný snímek")
	}
	n := int(b[0])
	frame := &Frame{Layers: make([]FrameLayer, 0, n)}
	for i := 0; i < n; i++ {
		o := 1 + 10*i
		if o+10 > len(b) {
			break
		}
		frame.Layers = append(frame.Layers, FrameLayer{
			Flags: b[o], Rot: int(b[o+1]) * 10, Alpha: int(b[o+2]),
			Sprite: u16(b, o+3), X: s16(b, o+5), Y: s16(b, o+7), Filter: b[o+9],
		})
	}
	return frame, nil
}

func (pack *Pack) Frame(i int) (*Frame, error) {
	pack.mu.Lock()
	frame, ok := pack.frames[i]
	pack.mu.Unlock()
	if ok {
		return frame, nil
	}
	d, err := pack.Item(i)
	if err != nil {
		return nil, err
	}
	frame, err = ParseFrame(d)
	if err != nil {
		return nil, err
	}
	pack.mu.Lock()
	pack.frames[i] = frame
	pack.mu.Unlock()
	return frame, nil
}

// AniFrame – položka animace (SNAANI): délka, snímek, posun.
type AniFrame struct {
	Flags byte // bit6 = zrcadlit
	Frame int  // globální index snímku
	X, Y  int
}

type Animation struct {
	Frames []AniFrame
}

func ParseAnimation(b []byte) (*Animation, error) {
	if len(b) < 1 {
		return nil, fmt.Errorf("prázdná animace")
	}
	n := int(b[0])
	anim := &Animation{}
	for i := 0; i < n; i++ {
		o := 1 + 7*i
		if o+7 > len(b) {
			break
		}
		anim.Frames = append(anim.Frames, AniFrame{Flags: b[o], Frame: u16(b, o+1), X: s16(b, o+3), Y: s16(b, o+5)})
	}
	return anim, nil
}

func (pack *Pack) Animation(i int) (*Animation, error) {
	pack.mu.Lock()
	anim, ok := pack.anims[i]
	pack.mu.Unlock()
	if ok {
		return anim, nil
	}
	d, err := pack.Item(i)
	if err != nil {
		return nil, err
	}
	anim, err = ParseAnimation(d)
	if err != nil {
		return nil, err
	}
	pack.mu.Lock()
	pack.anims[i] = anim
	pack.mu.Unlock()
	return anim, nil
}

// Costume – kostýmní slot (např. hlava, tělo, zbraň); Parts = varianty výbavy, každá se seznamem spritů.
type Costume struct {
	Parts [][]int
}

func ParseCostume(b []byte) (*Costume, error) {
	if len(b) < 1 {
		return nil, fmt.Errorf("prázdný kostým")
	}
	n := int(b[0])
	costume := &Costume{}
	o := 1
	for i := 0; i < n && o < len(b); i++ {
		m := int(b[o])
		o++
		ids := make([]int, 0, m)
		for k := 0; k < m && o+1 < len(b); k++ {
			ids = append(ids, u16(b, o))
			o += 2
		}
		costume.Parts = append(costume.Parts, ids)
	}
	return costume, nil
}

func (pack *Pack) Costume(i int) (*Costume, error) {
	pack.mu.Lock()
	costume, ok := pack.costume[i]
	pack.mu.Unlock()
	if ok {
		return costume, nil
	}
	d, err := pack.Item(i)
	if err != nil {
		return nil, err
	}
	costume, err = ParseCostume(d)
	if err != nil {
		return nil, err
	}
	pack.mu.Lock()
	pack.costume[i] = costume
	pack.mu.Unlock()
	return costume, nil
}

// CostumeSprite přeloží kostýmní vrstvu snímku na globální index spritu (SNASYS_GetSpriteIDFromCostume).
// part = varianta výbavy (CHAR_GetCostumePartsIndex), -1 = vrstva se nekreslí.
func (pack *Pack) CostumeSprite(layerSprite, part int) int {
	if part < 0 {
		return -1
	}
	slot := layerSprite >> 8
	idx := layerSprite & 0xff
	costume, err := pack.Costume(pack.Base[ItemCostume] + slot)
	if err != nil || part >= len(costume.Parts) || idx >= len(costume.Parts[part]) {
		return -1
	}
	return costume.Parts[part][idx]
}

// Version – versionName z AndroidManifest.xml v APK (např. "1.4.5"); "" když APK není nebo ji nemá.
func (assets *Assets) Version() string {
	if assets == nil || assets.mf == nil {
		return ""
	}
	r, err := assets.mf.Open()
	if err != nil {
		return ""
	}
	defer r.Close()
	b, err := io.ReadAll(r)
	if err != nil {
		return ""
	}
	return axmlAttr(b, "manifest", "versionName")
}

// axmlAttr – hodnota atributu attr prvku elem v binárním XML Androidu (AXML: tabulka řetězců + prvky).
func axmlAttr(b []byte, elem, attr string) string {
	u16 := func(o int) int { return int(binary.LittleEndian.Uint16(b[o:])) }
	u32 := func(o int) int { return int(binary.LittleEndian.Uint32(b[o:])) }
	if len(b) < 8 || u16(0) != 0x0003 {
		return ""
	}
	var strs []string
	for off := u16(2); off+8 <= len(b); {
		typ, size := u16(off), u32(off+4)
		if size < 8 || off+size > len(b) {
			return ""
		}
		switch typ {
		case 0x0001: // tabulka řetězců
			strs = axmlStrings(b[off : off+size])
		case 0x0102: // začátek prvku
			if len(strs) == 0 || size < 36 {
				break
			}
			if name := u32(off + 20); name >= len(strs) || strs[name] != elem {
				break
			}
			attrStart, attrSize, count := u16(off+24), u16(off+26), u16(off+28)
			for i := 0; i < count; i++ {
				a := off + 16 + attrStart + i*attrSize
				if a+20 > off+size {
					break
				}
				if name := u32(a + 4); name < len(strs) && strs[name] == attr {
					if raw := u32(a + 8); raw >= 0 && raw < len(strs) && uint32(raw) != 0xffffffff {
						return strs[raw]
					}
					if b[a+15] == 3 { // TYPE_STRING
						if d := u32(a + 16); d < len(strs) {
							return strs[d]
						}
					}
				}
			}
		}
		off += size
	}
	return ""
}

// axmlStrings – řetězce z bloku tabulky řetězců (UTF-16 nebo UTF-8).
func axmlStrings(c []byte) []string {
	if len(c) < 28 {
		return nil
	}
	count := int(binary.LittleEndian.Uint32(c[8:]))
	utf8 := binary.LittleEndian.Uint32(c[16:])&0x100 != 0
	start := int(binary.LittleEndian.Uint32(c[20:]))
	hdr := int(binary.LittleEndian.Uint16(c[2:]))
	out := make([]string, 0, count)
	for i := 0; i < count; i++ {
		po := hdr + i*4
		if po+4 > len(c) {
			break
		}
		p := start + int(binary.LittleEndian.Uint32(c[po:]))
		if p >= len(c) {
			out = append(out, "")
			continue
		}
		if utf8 {
			skip := func() { // délka ve znacích a v bajtech (1 nebo 2 bajty)
				if c[p]&0x80 != 0 {
					p++
				}
				p++
			}
			skip()
			n := int(c[p])
			if c[p]&0x80 != 0 {
				n = int(c[p]&0x7f)<<8 | int(c[p+1])
				p++
			}
			p++
			out = append(out, string(c[p:min(p+n, len(c))]))
			continue
		}
		n := int(binary.LittleEndian.Uint16(c[p:]))
		p += 2
		if n&0x8000 != 0 {
			n = (n&0x7fff)<<16 | int(binary.LittleEndian.Uint16(c[p:]))
			p += 2
		}
		u := make([]uint16, 0, n)
		for k := 0; k < n && p+2*k+1 < len(c); k++ {
			u = append(u, binary.LittleEndian.Uint16(c[p+2*k:]))
		}
		out = append(out, string(utf16.Decode(u)))
	}
	return out
}
