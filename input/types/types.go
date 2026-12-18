// Package types – vstupní zařízení. Device je společné rozhraní („abstraktní třída“), každý druh má vlastní
// soubor: klávesnice (výchozí, obecné zařízení), Xbox (i obecné ovladače), PlayStation, Nintendo, Steam Deck
// a dotyk (připravený, zatím bez ovládání). Druh určuje názvy a ikony tlačítek a doplňky, které umí:
// světelnou lištu, vibrace, touchpad, chybějící tlačítka (třeba R3).
package types

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image/color"
	"runtime"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// Button je tlačítko ovladače ve standardním rozložení (+ touchpad).
type Button = ebiten.StandardGamepadButton

const (
	ButtonNone Button = -1
	// ButtonTouchpad – stisk touchpadu ovladače PlayStation (mimo standardní rozložení).
	ButtonTouchpad Button = ebiten.StandardGamepadButtonMax + 1
	// ButtonLast – poslední tlačítko standardního rozložení (+ touchpad).
	ButtonLast = ButtonTouchpad
	// ButtonExtra – první další tlačítko mimo standardní rozložení (ButtonExtra + syrové číslo): zadní tlačítka
	// Steam Decku (L4 L5 R4 R5), pádla Elite ovladačů … – co systém ovladače nahlásí navíc.
	ButtonExtra Button = 32
	ExtraCount         = 64
)

// ExtraButton – další tlačítko se syrovým číslem raw.
func ExtraButton(raw int) Button { return ButtonExtra + Button(raw) }

// Extra – je to další tlačítko? Vrátí jeho syrové číslo.
func Extra(b Button) (int, bool) {
	return int(b - ButtonExtra), b >= ButtonExtra && b < ButtonExtra+ExtraCount
}

// Kind – druh zařízení.
type Kind int

const (
	KindKeyboard Kind = iota
	KindXbox
	KindPlayStation
	KindNintendo
	KindSteamDeck
	KindTouch
)

// Device – vstupní zařízení a jeho vlastnosti.
type Device interface {
	Kind() Kind
	Name() string               // název do výpisů („PlayStation controller“)
	IsPad() bool                // herní ovladač (tlačítka, ikony)
	ButtonName(b Button) string // název tlačítka („Cross“, „LB“, „Back 2“ …); "" = zařízení tlačítka nemá
	GlyphSet() int              // posun sady ikon tlačítek (GlyphRGBA); −1 = bez ikon
	DrawGlyph(c Canvas, b Button)
	HasButton(b Button) bool // má zařízení toto tlačítko? (touchpad, R3 …)
	HasLight() bool          // umí barevné světlo (lišta PlayStation)
	SetLight(r, g, b uint8)
	HasRumble() bool                      // umí vibrovat (na tomto systému)
	Battery() (Battery, bool)             // baterie (bezdrátový ovladač), ok = známá
	Vibrate(strong, weak float64, ms int) // strong = těžký motor, weak = lehký; bez vibrací nic
}

// Detect – druh ovladače podle jména a SDL GUID (výrobce: Sony 054c, Nintendo 057e, Valve 28de).
func Detect(id ebiten.GamepadID) Device {
	name := strings.ToLower(ebiten.GamepadName(id))
	guid := strings.ToLower(ebiten.GamepadSDLID(id))
	vendor := ""
	if len(guid) >= 12 {
		vendor = guid[10:12] + guid[8:10] // u16 little endian na pozici 4
	}
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(name, w) {
				return true
			}
		}
		return false
	}
	pad := Pad{ID: id}
	switch {
	case has("steam deck", "steam virtual", "valve") || vendor == "28de":
		return SteamDeck{pad}
	case has("playstation", "dualsense", "dualshock", "ps4", "ps5", "wireless controller", "sony") || vendor == "054c":
		return PlayStation{pad}
	case has("nintendo", "switch", "pro controller", "joy-con") || vendor == "057e":
		return Nintendo{pad}
	}
	return Xbox{pad}
}

// Generic – vzhled ovladače, když žádný není připojený (nastavení ovládání ukazuje tlačítka Xbox).
func Generic() Device { return Xbox{Pad{ID: -1}} }

// Pad – společný základ herních ovladačů (vkládá se do Xbox, PlayStation …). ID −1 = žádný připojený.
type Pad struct {
	ID ebiten.GamepadID
}

func (pad Pad) IsPad() bool { return true }

// HasButton – podle standardního rozložení (ovladač bez R3 ho nehlásí); touchpad jen PlayStation; další
// tlačítko, pokud ho ovladač má (počet syrových tlačítek).
func (pad Pad) HasButton(b Button) bool {
	if b == ButtonTouchpad {
		return false
	}
	if raw, ok := Extra(b); ok {
		return pad.ID < 0 || raw < ebiten.GamepadButtonCount(pad.ID)
	}
	if pad.ID < 0 || b < 0 || b > ButtonLast || !ebiten.IsStandardGamepadLayoutAvailable(pad.ID) {
		return true
	}
	return ebiten.IsStandardGamepadButtonAvailable(pad.ID, b)
}

func (pad Pad) HasLight() bool         { return false }
func (pad Pad) SetLight(r, g, b uint8) {}

// HasRumble – Ebitengine vibruje přes XInput (Windows), GameController (macOS) a evdev (Linux).
func (pad Pad) HasRumble() bool { return pad.ID >= 0 }

// Vibrate – vibrace přes Ebitengine (Windows XInput, prohlížeče …; kde to systém neumí, nic).
func (pad Pad) Vibrate(strong, weak float64, ms int) {
	if pad.ID < 0 {
		return
	}
	ebiten.VibrateGamepad(pad.ID, &ebiten.VibrateGamepadOptions{
		Duration:        time.Duration(ms) * time.Millisecond,
		StrongMagnitude: min(max(strong, 0), 1),
		WeakMagnitude:   min(max(weak, 0), 1),
	})
}

// padButtonNames – názvy tlačítek v pořadí ebiten.StandardGamepadButton (+ touchpad).
type padButtonNames [18]string

// name – název tlačítka; další tlačítka „Button n“ (extra = předpona druhu, Steam Deck „Back“).
func (names *padButtonNames) name(b Button, extra string) string {
	if raw, ok := Extra(b); ok {
		return fmt.Sprintf("%s %d", extra, raw+1)
	}
	if b < 0 || int(b) >= len(names) {
		return ""
	}
	return names[b]
}

// Keyboard – klávesnice (a myš): výchozí obecné zařízení, bez tlačítek ovladače, světla a vibrací.
type Keyboard struct{}

func (Keyboard) Kind() Kind                           { return KindKeyboard }
func (Keyboard) Name() string                         { return "Keyboard" }
func (Keyboard) IsPad() bool                          { return false }
func (Keyboard) ButtonName(Button) string             { return "" }
func (Keyboard) GlyphSet() int                        { return -1 }
func (Keyboard) DrawGlyph(Canvas, Button)             {}
func (Keyboard) HasButton(Button) bool                { return false }
func (Keyboard) HasLight() bool                       { return false }
func (Keyboard) SetLight(r, g, b uint8)               {}
func (Keyboard) HasRumble() bool                      { return false }
func (Keyboard) Battery() (Battery, bool)             { return Battery{}, false }
func (Keyboard) Vibrate(strong, weak float64, ms int) {}

var keyNames = map[ebiten.Key]string{
	ebiten.KeyArrowUp: "Up", ebiten.KeyArrowDown: "Down", ebiten.KeyArrowLeft: "Left", ebiten.KeyArrowRight: "Right",
	ebiten.KeyEscape: "Esc", ebiten.KeyBackspace: "Backspace", ebiten.KeyControlLeft: "Ctrl", ebiten.KeyControlRight: "R-Ctrl",
	ebiten.KeyShiftLeft: "Shift", ebiten.KeyShiftRight: "R-Shift", ebiten.KeyAltLeft: "Alt", ebiten.KeyAltRight: "R-Alt",
	ebiten.KeyComma: ",", ebiten.KeyPeriod: ".", ebiten.KeySlash: "/", ebiten.KeySemicolon: ";", ebiten.KeyQuote: "'",
	ebiten.KeyBracketLeft: "[", ebiten.KeyBracketRight: "]", ebiten.KeyMinus: "-", ebiten.KeyEqual: "=",
	ebiten.KeyBackquote: "`", ebiten.KeyBackslash: "\\", ebiten.KeyDelete: "Del", ebiten.KeyInsert: "Ins",
	ebiten.KeyNumpadEnter: "Num Enter",
}

// KeyName – krátký název klávesy (−1 = nepřiřazeno).
func (Keyboard) KeyName(key ebiten.Key) string {
	if key < 0 {
		return "—"
	}
	if n, ok := keyNames[key]; ok {
		return n
	}
	s := key.String()
	switch {
	case strings.HasPrefix(s, "Digit"):
		return s[5:]
	case strings.HasPrefix(s, "Numpad"):
		return "Num " + s[6:]
	}
	return s
}

// Touch – dotyková obrazovka: připraveno pro dotykové ovládání (virtuální páčka a tlačítka), zatím ho hra
// nemá – dotyk funguje jako myš a nápovědy ukazují klávesy. Až přibude, dostane vlastní ikony (GlyphSet)
// a HasButton podle zobrazených tlačítek; vibrace telefonu půjdou přes Vibrate.
type Touch struct{}

func (Touch) Kind() Kind                           { return KindTouch }
func (Touch) Name() string                         { return "Touch screen" }
func (Touch) IsPad() bool                          { return false }
func (Touch) ButtonName(Button) string             { return "" }
func (Touch) GlyphSet() int                        { return -1 }
func (Touch) DrawGlyph(Canvas, Button)             {}
func (Touch) HasButton(Button) bool                { return false }
func (Touch) HasLight() bool                       { return false }
func (Touch) SetLight(r, g, b uint8)               {}
func (Touch) HasRumble() bool                      { return false }
func (Touch) Battery() (Battery, bool)             { return Battery{}, false }
func (Touch) Vibrate(strong, weak float64, ms int) {}

// Xbox – ovladač Xbox a obecné ovladače se standardním rozložením (ikony Xbox).
type Xbox struct{ Pad }

var xboxNames = padButtonNames{"A", "B", "X", "Y", "LB", "RB", "LT", "RT", "View", "Menu", "L3", "R3",
	"D-pad Up", "D-pad Down", "D-pad Left", "D-pad Right", "Guide", ""}

func (Xbox) Kind() Kind                 { return KindXbox }
func (Xbox) Name() string               { return "Xbox controller" }
func (Xbox) ButtonName(b Button) string { return xboxNames.name(b, "Button") }
func (Xbox) GlyphSet() int              { return glyphSetXbox }
func (Xbox) DrawGlyph(c Canvas, b Button) {
	c.common(b, [...]string{"LB", "RB", "LT", "RT", "BK", "ST", "L3", "R3", "XB", "EX"}, func(face int) {
		c.face([]string{"A", "B", "X", "Y"}[face], []color.RGBA{{110, 210, 90, 255}, psCircle, psCross, glyphYellow}[face])
	})
}

// Nintendo – Switch Pro Controller a Joy-Con: tlačítka podle polohy (dole B, vpravo A, vlevo Y, nahoře X).
type Nintendo struct{ Pad }

var nintendoNames = padButtonNames{"B", "A", "Y", "X", "L", "R", "ZL", "ZR", "Minus", "Plus", "L Stick", "R Stick",
	"D-pad Up", "D-pad Down", "D-pad Left", "D-pad Right", "Home", ""}

func (Nintendo) Kind() Kind                 { return KindNintendo }
func (Nintendo) Name() string               { return "Nintendo controller" }
func (Nintendo) ButtonName(b Button) string { return nintendoNames.name(b, "Button") }
func (Nintendo) GlyphSet() int              { return glyphSetNintendo }

// HasRumble – na Windows jde ovladač Nintendo přes DirectInput, kde Ebitengine nevibruje.
func (n Nintendo) HasRumble() bool { return runtime.GOOS != "windows" && n.Pad.HasRumble() }
func (Nintendo) DrawGlyph(c Canvas, b Button) {
	c.common(b, [...]string{"L", "R", "ZL", "ZR", "-", "+", "LS", "RS", "HM", "EX"}, func(face int) {
		c.face([]string{"B", "A", "Y", "X"}[face], color.RGBA{225, 225, 230, 255})
	})
}

// SteamDeck – Steam Deck (a ovladače přes Steam Input): bílá písmena A B X Y, View/Menu, tlačítko Steam.
type SteamDeck struct{ Pad }

var steamDeckNames = padButtonNames{"A", "B", "X", "Y", "L1", "R1", "L2", "R2", "View", "Menu", "L3", "R3",
	"D-pad Up", "D-pad Down", "D-pad Left", "D-pad Right", "Steam", ""}

func (SteamDeck) Kind() Kind                 { return KindSteamDeck }
func (SteamDeck) Name() string               { return "Steam Deck" }
func (SteamDeck) ButtonName(b Button) string { return steamDeckNames.name(b, "Back") }
func (SteamDeck) GlyphSet() int              { return glyphSetSteamDeck }
func (SteamDeck) DrawGlyph(c Canvas, b Button) {
	c.common(b, [...]string{"L1", "R1", "L2", "R2", "VW", "MN", "L3", "R3", "ST", "BK"}, func(face int) {
		c.face([]string{"A", "B", "X", "Y"}[face], glyphWhite)
	})
}

// PlayStation – DualShock 4 a DualSense: touchpad, světelná lišta (barva podle postavy) a vibrace.
// Lištu a vibrace obsluhuje systémová část: macOS GameController.framework (types_darwin.go),
// Windows přímé HID zprávy ovladači (types_windows.go, Ebitengine tam PlayStation nevibruje),
// jinde jen vibrace přes Ebitengine.
type PlayStation struct{ Pad }

var playStationNames = padButtonNames{"Cross", "Circle", "Square", "Triangle", "L1", "R1", "L2", "R2", "Share", "Options", "L3", "R3",
	"D-pad Up", "D-pad Down", "D-pad Left", "D-pad Right", "PS", "Touchpad"}

func (PlayStation) Kind() Kind                 { return KindPlayStation }
func (PlayStation) Name() string               { return "PlayStation controller" }
func (PlayStation) ButtonName(b Button) string { return playStationNames.name(b, "Button") }
func (PlayStation) GlyphSet() int              { return glyphSetPlayStation }

// HasButton – PlayStation má i touchpad.
func (ps PlayStation) HasButton(b Button) bool {
	return b == ButtonTouchpad || ps.Pad.HasButton(b)
}

func (PlayStation) HasLight() bool         { return psLightSupported() }
func (PlayStation) SetLight(r, g, b uint8) { psSetLight(r, g, b) }

// HasRumble – Windows: přes HID (DirectInput nevibruje), jinde Ebitengine.
func (ps PlayStation) HasRumble() bool {
	if runtime.GOOS == "windows" {
		return psLightSupported()
	}
	return ps.Pad.HasRumble() || ps.ID < 0
}

// Vibrate – systémová cesta (Windows HID), jinak Ebitengine.
func (ps PlayStation) Vibrate(strong, weak float64, ms int) {
	if !psVibrate(strong, weak, ms) {
		ps.Pad.Vibrate(strong, weak, ms)
	}
}

func (PlayStation) DrawGlyph(c Canvas, b Button) {
	c.common(b, [...]string{"L1", "R1", "L2", "R2", "SH", "OP", "L3", "R3", "PS", "EX"}, c.psFace)
}

// HID výstupní zprávy ovladačů PlayStation (světelná lišta + vibrace) – stejné na všech systémech, posílá je
// systémová část (Windows: types_windows.go). Rozložení podle ovladače hid-playstation / hid-sony.

const (
	sonyVendor    = 0x054C
	ds4ReportUSB  = 32 // DualShock 4 přes USB: zpráva 0x05
	psReportBT    = 78 // Bluetooth (DS4 0x11, DualSense 0x31): s CRC32 na konci
	dsReportUSB   = 48 // DualSense přes USB: zpráva 0x02
	dsCommonUSB   = 1  // začátek společné části DualSense (USB)
	dsCommonBT    = 3  // … (Bluetooth: id, sekvence, značka)
	psLightValid  = 0x02
	psRumbleValid = 0x01
)

// Produkty Sony: DualShock 4 (v1, v2, adaptér), DualSense a DualSense Edge.
var (
	ds4Products       = map[uint16]bool{0x05C4: true, 0x09CC: true, 0x0BA0: true}
	dualSenseProducts = map[uint16]bool{0x0CE6: true, 0x0DF2: true}
)

// psState – co se má na ovladači ukázat: barva lišty a síla motorů (0–255).
type psState struct {
	r, g, b     uint8
	heavy, soft uint8
	lightOut    bool // DualSense: zhasnout modrou úvodní animaci (poprvé), jinak barvu nejde nastavit
}

// psCRC – CRC32 zprávy přes Bluetooth: počítá se s bajtem 0xA2 (výstupní HID zpráva) na začátku.
func psCRC(report []byte) uint32 {
	return crc32.Update(crc32.ChecksumIEEE([]byte{0xA2}), crc32.IEEETable, report)
}

// ds4Report – výstupní zpráva DualShock 4; size = délka výstupní zprávy zařízení (32 USB, jinak Bluetooth).
func ds4Report(state psState, size int) []byte {
	if size <= ds4ReportUSB {
		buf := make([]byte, ds4ReportUSB)
		buf[0], buf[1] = 0x05, psRumbleValid|psLightValid
		buf[4], buf[5] = state.soft, state.heavy // pravý (lehký), levý (těžký) motor
		buf[6], buf[7], buf[8] = state.r, state.g, state.b
		return buf
	}
	buf := make([]byte, max(size, psReportBT))
	buf[0], buf[1], buf[3] = 0x11, 0xC0, psRumbleValid|psLightValid // 0xC0 = HID + CRC
	buf[6], buf[7] = state.soft, state.heavy
	buf[8], buf[9], buf[10] = state.r, state.g, state.b
	binary.LittleEndian.PutUint32(buf[psReportBT-4:], psCRC(buf[:psReportBT-4]))
	return buf
}

// dualSenseReport – výstupní zpráva DualSense; seq = pořadí zprávy přes Bluetooth (0–15).
func dualSenseReport(state psState, size int, seq uint8) []byte {
	var buf []byte
	common := dsCommonUSB
	if size < psReportBT {
		buf = make([]byte, max(size, dsReportUSB))
		buf[0] = 0x02
	} else {
		buf = make([]byte, max(size, psReportBT))
		buf[0], buf[1], buf[2] = 0x31, seq<<4, 0x10
		common = dsCommonBT
	}
	c := buf[common:]
	c[0] = 0x03 // vibrace v režimu kompatibility (bit0) + výběr haptiky (bit1)
	c[1] = 0x04 // ovládání lišty
	c[2], c[3] = state.soft, state.heavy
	if state.lightOut {
		c[38] |= 0x02 // nastavení lišty platí
		c[41] = 0x02  // zhasnout úvodní animaci
	}
	c[44], c[45], c[46] = state.r, state.g, state.b
	if common == dsCommonBT {
		binary.LittleEndian.PutUint32(buf[psReportBT-4:], psCRC(buf[:psReportBT-4]))
	}
	return buf
}

// Battery – baterie ovladače: Level 0–100, Charging = nabíjí se.
type Battery struct {
	Level    int
	Charging bool
}

// padBatteryCache – baterie prvního bezdrátového ovladače; zjišťuje se nejvýš jednou za 10 s (systémová část:
// types_darwin.go GameController, types_windows.go XInput, types_other.go /sys/class/power_supply).
var padBatteryCache struct {
	at  time.Time
	bat Battery
	ok  bool
}

// Battery – baterie ovladače, pokud ji má a systém ji prozradí (drátový ovladač ani klávesnice nic).
func (pad Pad) Battery() (Battery, bool) {
	if pad.ID < 0 {
		return Battery{}, false
	}
	if time.Since(padBatteryCache.at) > 10*time.Second {
		padBatteryCache.bat, padBatteryCache.ok = padBattery()
		padBatteryCache.at = time.Now()
	}
	return padBatteryCache.bat, padBatteryCache.ok
}
