// Package input převádí klávesnici a herní ovladač na herní akce. Každá akce má dvě klávesy
// a jedno tlačítko ovladače; obojí lze přenastavit a používat současně.
//
// Výchozí ovladač (PlayStation / Xbox): levá páčka a D-pad pohyb, Cross/A potvrzení a rozhovor,
// Circle/B zpět, Square/X útok, Triangle/Y a L1 R1 L2 R2 dovednosti 1–5, PS/Guide dovednost 6,
// L3 a R3 rychlé lektvary, Share/Back přepnutí postavy (v nabídkách lišta), Options/Start nabídka.
// Touchpad (PlayStation) jde přiřadit jako tlačítko; kurzor z ovladače hra nemá.
package input

import (
	"fmt"
	"image"
	"maps"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"inotia3/input/types"
)

// Action je herní akce, na kterou se vážou klávesy a tlačítka ovladače.
type Action int

const (
	Up Action = iota
	Down
	Left
	Right
	OK
	Cancel
	Attack
	Skill1
	Skill2
	Skill3
	Skill4
	Skill5
	Skill6
	Menu
	Character
	Inventory
	Quests
	WorldMap
	MiniMap
	PrevTab
	NextTab
	PrevMember
	NextMember
	Option1
	Option2
	Shortcut
	QuickSave
	SwitchCharacter
	Potion1
	Potion2
	ItemUse
	ItemMove
	ItemDiscard
	ItemQuick1
	ItemQuick2
	ActionCount
)

// Key je klávesa; KeyNone znamená nepřiřazeno.
type Key = ebiten.Key

// Button je tlačítko ovladače ve standardním rozložení; ButtonNone znamená nepřiřazeno.
type Button = types.Button

const (
	KeyNone    Key = -1
	ButtonNone     = types.ButtonNone
	// ButtonTouchpad – stisk touchpadu ovladače PlayStation (mimo standardní rozložení, syrové tlačítko se učí).
	ButtonTouchpad = types.ButtonTouchpad
	// ButtonLast – poslední tlačítko, které jde přiřadit.
	ButtonLast = types.ButtonLast
)

// Binding je přiřazení akce: primární a sekundární klávesa a tlačítko ovladače.
type Binding struct {
	Keys [2]Key
	Pad  Button
}

// Bindings je přiřazení pro všechny akce.
type Bindings [ActionCount]Binding

type actionInfo struct {
	id    string // název v souboru nastavení
	label string // název v nastavení ovládání
	def   Binding
}

func kb(k1, k2 Key, button Button) Binding { return Binding{Keys: [2]Key{k1, k2}, Pad: button} }

var actions = [ActionCount]actionInfo{
	Up:              {"up", "Move up", kb(ebiten.KeyArrowUp, ebiten.KeyW, ebiten.StandardGamepadButtonLeftTop)},
	Down:            {"down", "Move down", kb(ebiten.KeyArrowDown, ebiten.KeyS, ebiten.StandardGamepadButtonLeftBottom)},
	Left:            {"left", "Move left", kb(ebiten.KeyArrowLeft, ebiten.KeyA, ebiten.StandardGamepadButtonLeftLeft)},
	Right:           {"right", "Move right", kb(ebiten.KeyArrowRight, ebiten.KeyD, ebiten.StandardGamepadButtonLeftRight)},
	OK:              {"ok", "Confirm / Talk", kb(ebiten.KeyEnter, ebiten.KeySpace, ebiten.StandardGamepadButtonRightBottom)},
	Cancel:          {"cancel", "Back", kb(ebiten.KeyEscape, KeyNone, ebiten.StandardGamepadButtonRightRight)},
	Attack:          {"attack", "Attack", kb(ebiten.KeyJ, ebiten.KeyControlLeft, ebiten.StandardGamepadButtonRightLeft)},
	Skill1:          {"skill1", "Skill 1", kb(ebiten.KeyDigit1, ebiten.KeyNumpad1, ebiten.StandardGamepadButtonRightTop)},
	Skill2:          {"skill2", "Skill 2", kb(ebiten.KeyDigit2, ebiten.KeyNumpad2, ebiten.StandardGamepadButtonFrontTopLeft)},
	Skill3:          {"skill3", "Skill 3", kb(ebiten.KeyDigit3, ebiten.KeyNumpad3, ebiten.StandardGamepadButtonFrontTopRight)},
	Skill4:          {"skill4", "Skill 4", kb(ebiten.KeyDigit4, ebiten.KeyNumpad4, ebiten.StandardGamepadButtonFrontBottomLeft)},
	Skill5:          {"skill5", "Skill 5", kb(ebiten.KeyDigit5, ebiten.KeyNumpad5, ebiten.StandardGamepadButtonFrontBottomRight)},
	Skill6:          {"skill6", "Skill 6", kb(ebiten.KeyDigit6, ebiten.KeyNumpad6, ebiten.StandardGamepadButtonCenterCenter)},
	Menu:            {"menu", "Game menu", kb(ebiten.KeyEscape, ebiten.KeyP, ebiten.StandardGamepadButtonCenterRight)},
	Character:       {"character", "Character", kb(ebiten.KeyC, KeyNone, ButtonNone)},
	Inventory:       {"inventory", "Equipment / items", kb(ebiten.KeyE, ebiten.KeyI, ButtonNone)},
	Quests:          {"quests", "Quests", kb(ebiten.KeyQ, ebiten.KeyL, ButtonNone)},
	WorldMap:        {"worldmap", "World map", kb(ebiten.KeyM, KeyNone, ButtonNone)},
	MiniMap:         {"minimap", "Minimap show/hide", kb(ebiten.KeyN, KeyNone, ButtonNone)},
	PrevTab:         {"prevtab", "Previous tab", kb(ebiten.KeyBracketLeft, KeyNone, ebiten.StandardGamepadButtonFrontTopLeft)},
	NextTab:         {"nexttab", "Next tab", kb(ebiten.KeyTab, ebiten.KeyBracketRight, ebiten.StandardGamepadButtonFrontTopRight)},
	PrevMember:      {"prevmember", "Previous member", kb(ebiten.KeyMinus, ebiten.KeyPageUp, ebiten.StandardGamepadButtonFrontBottomLeft)},
	NextMember:      {"nextmember", "Next member", kb(ebiten.KeyEqual, ebiten.KeyPageDown, ebiten.StandardGamepadButtonFrontBottomRight)},
	Option1:         {"option1", "Release / Clear", kb(ebiten.KeyX, ebiten.KeyBackspace, ebiten.StandardGamepadButtonRightLeft)},
	Option2:         {"option2", "Options / Holy Water", kb(ebiten.KeyF, KeyNone, ebiten.StandardGamepadButtonRightTop)},
	Shortcut:        {"shortcut", "Put on skill bar", kb(ebiten.KeyK, KeyNone, ebiten.StandardGamepadButtonCenterLeft)},
	QuickSave:       {"quicksave", "Quick save", kb(ebiten.KeyF5, KeyNone, ButtonNone)},
	SwitchCharacter: {"switch", "Switch party member", kb(ebiten.KeyTab, ebiten.KeyV, ebiten.StandardGamepadButtonCenterLeft)},
	Potion1:         {"potion1", "Quick potion 1", kb(ebiten.KeyR, KeyNone, ebiten.StandardGamepadButtonLeftStick)},
	Potion2:         {"potion2", "Quick potion 2", kb(ebiten.KeyT, KeyNone, ebiten.StandardGamepadButtonRightStick)},
	ItemUse:         {"itemuse", "Use / equip", kb(ebiten.KeyEnter, ebiten.KeySpace, ebiten.StandardGamepadButtonRightBottom)},
	ItemMove:        {"itemmove", "Move item", kb(ebiten.KeyF, KeyNone, ebiten.StandardGamepadButtonRightTop)},
	ItemDiscard:     {"itemdiscard", "Discard item", kb(ebiten.KeyX, ebiten.KeyBackspace, ebiten.StandardGamepadButtonRightLeft)},
	ItemQuick1:      {"itemquick1", "Set quick slot 1", kb(ebiten.KeyR, KeyNone, ebiten.StandardGamepadButtonLeftStick)},
	ItemQuick2:      {"itemquick2", "Set quick slot 2", kb(ebiten.KeyT, KeyNone, ebiten.StandardGamepadButtonRightStick)},
}

// oldDefaults – dřívější výchozí klávesy: uložené beze změny dostanou nové výchozí (čárka a tečka nebyly jasné).
var oldDefaults = map[Action][2]string{PrevMember: {"Comma", ""}, NextMember: {"Period", ""}}

// inherits – akce inventáře, které dřív sdílely obecné akce: starší nastavení bez nich převezme jejich přiřazení.
var inherits = map[Action]Action{ItemUse: OK, ItemMove: Option2, ItemDiscard: Option1, ItemQuick1: Potion1, ItemQuick2: Potion2}

// Group – skupina akcí v nastavení ovládání.
type Group struct {
	Name    string
	Actions []Action
}

// Groups – pořadí akcí v nastavení ovládání (každá akce právě jednou).
var Groups = []Group{
	{"Movement", []Action{Up, Down, Left, Right}},
	{"General", []Action{OK, Cancel, Menu, QuickSave, Option1, Option2}},
	{"Combat", []Action{Attack, Skill1, Skill2, Skill3, Skill4, Skill5, Skill6, Potion1, Potion2, SwitchCharacter}},
	{"Menus", []Action{Character, Inventory, Quests, WorldMap, MiniMap, PrevTab, NextTab, PrevMember, NextMember, Shortcut}},
	{"Inventory", []Action{ItemUse, ItemMove, ItemDiscard, ItemQuick1, ItemQuick2}},
}

// Label vrátí název akce pro nastavení ovládání.
func (action Action) Label() string { return actions[action].label }

// ID vrátí stálý název akce pro soubor nastavení.
func (action Action) ID() string { return actions[action].id }

// Defaults vrátí výchozí přiřazení.
func Defaults() Bindings {
	var bindings Bindings
	for i := range actions {
		bindings[i] = actions[i].def
	}
	return bindings
}

var current = Defaults()

// Current vrátí platné přiřazení.
func Current() Bindings { return current }

// SetBindings nastaví přiřazení.
func SetBindings(bindings Bindings) { current = bindings }

// ---------- zařízení: klávesnice, ovladače, dotyk (input/types) ----------
//
// Jakýkoli ovladač se standardním rozložením funguje; podle druhu (types.Detect) se mění ikony a názvy
// tlačítek a doplňky: PlayStation (touchpad, světelná lišta), Xbox, Nintendo, Steam Deck. Tlačítko, které
// ovladač nemá (třeba R3), se v nápovědách neukazuje. Výchozí zařízení je klávesnice.

var touchActive bool // naposledy se hrálo dotykem (příprava na dotykové ovládání)

// Pad – první připojený ovladač; bez ovladače obecný vzhled (tlačítka Xbox) pro nastavení ovládání.
func Pad() types.Device {
	switch {
	case forcePS:
		return types.PlayStation{Pad: types.Pad{ID: -1}}
	case len(pads) > 0:
		return types.Detect(pads[0])
	}
	return types.Generic()
}

// Active – zařízení, na kterém se právě hraje (podle něj nápovědy): ovladač, dotyk, jinak klávesnice.
func Active() types.Device {
	switch {
	case UsingGamepad():
		return Pad()
	case touchActive:
		return types.Touch{}
	}
	return types.Keyboard{}
}

// HasButton – má připojený ovladač toto tlačítko? (bez ovladače se ukazují všechna)
func HasButton(button Button) bool {
	if forcePS || len(pads) == 0 {
		return true
	}
	return Pad().HasButton(button)
}

func isPlayStationPad(id ebiten.GamepadID) bool {
	return types.Detect(id).Kind() == types.KindPlayStation
}

// CanVibrate – je připojený ovladač, který umí vibrovat? (podle toho se ukazuje volba Vibration)
func CanVibrate() bool {
	if forcePS {
		return true
	}
	for _, id := range pads {
		if types.Detect(id).HasRumble() {
			return true
		}
	}
	return false
}

// ControllerBattery – baterie připojeného ovladače (ikona vedle FPS); ok = false bez ovladače nebo když ji
// systém neprozradí (drátový ovladač, PlayStation na Windows).
func ControllerBattery() (types.Battery, bool) {
	if len(pads) == 0 {
		return types.Battery{}, false
	}
	return Pad().Battery()
}

// lightColor – naposledy nastavená barva (posílá se při změně, jiném počtu ovladačů a pak znovu po 2 s:
// znovu připojený ovladač ji jinak nedostal – systém ho hlásí později než Ebitengine).
var (
	lightColor [3]uint8
	lightPads  = -1
	lightAge   int
)

// SetLight – barva světla ovladačů, které ho mají (lišta PlayStation; jinde nic). Volá se každý snímek.
func SetLight(r, g, b uint8) {
	c := [3]uint8{r, g, b}
	if lightAge++; c == lightColor && lightPads == len(pads) && (lightAge < 120 || len(pads) == 0) {
		return
	}
	lightColor, lightPads, lightAge = c, len(pads), 0
	for _, id := range pads {
		if device := types.Detect(id); device.HasLight() {
			device.SetLight(r, g, b)
		}
	}
}

// stickDeadZone je výchylka páčky, od které se počítá jako směr.
const stickDeadZone = 0.5

var (
	held      [ActionCount]int // kolik snímků je akce držená (0 = puštěná)
	keyHeld   [ActionCount]int // totéž jen z klávesnice
	padHeld   [ActionCount]int // totéž jen z ovladače
	pads      []ebiten.GamepadID
	touches   []ebiten.TouchID
	padActive bool // naposledy se hrálo na ovladači
	suppress  int  // počet snímků, po které se vstup ignoruje
	release   bool // vstup se ignoruje, dokud se vše nepustí
)

// Touchpad ovladače PlayStation není ve standardním rozložení a jeho syrové tlačítko se liší podle systému
// a ovladače (Windows DirectInput 13, macOS jiné – dřív se tak za touchpad brala třeba Square). Zjistí se
// za běhu: syrové tlačítko, které se drží 3 snímky, aniž by se zároveň stisklo kterékoli standardní
// tlačítko, je touchpad; jeho číslo se pro daný ovladač zapamatuje.
var (
	touchRaw   = map[ebiten.GamepadID]int{} // naučené syrové tlačítko touchpadu
	touchProbe = map[ebiten.GamepadID]*touchCandidate{}
	padTouch   int // kolik snímků je touchpad držený (pro CaptureButton)
)

type touchCandidate struct {
	raw, frames int
}

// updateTouchpad – učení syrového tlačítka touchpadu a stav jeho stisku.
func updateTouchpad() {
	down := false
	for _, id := range pads {
		if !isPlayStationPad(id) || !ebiten.IsStandardGamepadLayoutAvailable(id) {
			continue
		}
		std := false // drží se nějaké standardní tlačítko (i lehce namáčknutý L2/R2)
		for button := Button(0); button <= ebiten.StandardGamepadButtonMax; button++ {
			std = std || ebiten.StandardGamepadButtonValue(id, button) > 0.05
		}
		if probe := touchProbe[id]; probe != nil {
			if std || !ebiten.IsGamepadButtonPressed(id, ebiten.GamepadButton(probe.raw)) {
				delete(touchProbe, id) // patří ke standardnímu tlačítku, nebo puštěno
			} else if probe.frames++; probe.frames >= 3 {
				touchRaw[id] = probe.raw
				delete(touchProbe, id)
			}
		} else if !std {
			for raw := 0; raw < ebiten.GamepadButtonCount(id); raw++ {
				if inpututil.IsGamepadButtonJustPressed(id, ebiten.GamepadButton(raw)) {
					touchProbe[id] = &touchCandidate{raw: raw}
					break
				}
			}
		}
		down = down || touchpadDown(id)
	}
	padTouch = step(padTouch, down)
}

// Update načte stav klávesnice a ovladačů; volá se jednou za snímek.
func Update() {
	pads = ebiten.AppendGamepadIDs(pads[:0])
	updateTouchpad()
	if release && (len(inpututil.AppendPressedKeys(nil)) > 0 || anyButtonDown()) {
		held, keyHeld, padHeld = [ActionCount]int{}, [ActionCount]int{}, [ActionCount]int{}
		return
	}
	release = false
	if suppress > 0 {
		suppress--
		held, keyHeld, padHeld = [ActionCount]int{}, [ActionCount]int{}, [ActionCount]int{}
		return
	}
	anyKey, anyPad := false, false
	for action := Action(0); action < ActionCount; action++ {
		binding := current[action]
		k := keyDown(binding.Keys[0]) || keyDown(binding.Keys[1])
		p := padDown(binding.Pad) || stickDown(action)
		anyKey = anyKey || k
		anyPad = anyPad || p
		keyHeld[action] = step(keyHeld[action], k)
		padHeld[action] = step(padHeld[action], p)
		held[action] = step(held[action], k || p)
	}
	if anyPad {
		padActive, touchActive = true, false
	} else if anyKey {
		padActive, touchActive = false, false
	}
	if touches = ebiten.AppendTouchIDs(touches[:0]); len(touches) > 0 {
		padActive, touchActive = false, true
	}
}

func step(n int, down bool) int {
	if !down {
		return 0
	}
	return n + 1
}

func keyDown(key Key) bool { return key >= 0 && key <= ebiten.KeyMax && ebiten.IsKeyPressed(key) }

func padDown(button Button) bool {
	if button < 0 {
		return false
	}
	if raw, ok := types.Extra(button); ok { // další tlačítko mimo standardní rozložení (syrové)
		for _, id := range pads {
			if raw < ebiten.GamepadButtonCount(id) && ebiten.IsGamepadButtonPressed(id, ebiten.GamepadButton(raw)) {
				return true
			}
		}
		return false
	}
	for _, id := range pads {
		if button == ButtonTouchpad {
			if touchpadDown(id) {
				return true
			}
			continue
		}
		if ebiten.IsStandardGamepadLayoutAvailable(id) && ebiten.IsStandardGamepadButtonPressed(id, button) {
			return true
		}
	}
	return false
}

// touchpadDown – touchpad ovladače PlayStation (naučené syrové tlačítko, viz updateTouchpad).
func touchpadDown(id ebiten.GamepadID) bool {
	raw, ok := touchRaw[id]
	return ok && ebiten.IsGamepadButtonPressed(id, ebiten.GamepadButton(raw))
}

// stickDown – levá páčka funguje jako šipky.
func stickDown(action Action) bool {
	if action > Right {
		return false
	}
	for _, id := range pads {
		if !ebiten.IsStandardGamepadLayoutAvailable(id) {
			continue
		}
		x := ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickHorizontal)
		y := ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickVertical)
		switch {
		case action == Up && y < -stickDeadZone, action == Down && y > stickDeadZone,
			action == Left && x < -stickDeadZone, action == Right && x > stickDeadZone:
			return true
		}
	}
	return false
}

// JustPressed – akce byla stisknuta v tomto snímku.
func JustPressed(action Action) bool { return held[action] == 1 }

// JustPressedKey – akce byla stisknuta klávesou (ne ovladačem) v tomto snímku.
func JustPressedKey(action Action) bool { return keyHeld[action] == 1 }

// Repeat – akce byla stisknuta, nebo je držená a opakuje se (pohyb v nabídkách).
func Repeat(action Action) bool {
	d := held[action]
	return d == 1 || (d > 20 && d%5 == 0)
}

// PadJustPressed – akce byla stisknuta na ovladači (ne klávesou) v tomto snímku (okna s psaním textu).
func PadJustPressed(action Action) bool { return padHeld[action] == 1 }

// PadRepeat – jako Repeat, jen z ovladače.
func PadRepeat(action Action) bool {
	d := padHeld[action]
	return d == 1 || (d > 20 && d%5 == 0)
}

// Duration – kolik snímků je akce držená.
func Duration(action Action) int { return held[action] }

// SuppressUntilReleased vypne vstup, dokud hráč nepustí všechny klávesy a tlačítka
// (po přenastavení klávesy, aby se nová akce hned neprovedla).
func SuppressUntilReleased() { release = true }

func anyButtonDown() bool {
	for button := Button(0); button <= ButtonLast; button++ {
		if padDown(button) {
			return true
		}
	}
	for _, id := range pads { // i další tlačítka (zadní tlačítka Steam Decku …)
		for raw := 0; raw < ebiten.GamepadButtonCount(id); raw++ {
			if ebiten.IsGamepadButtonPressed(id, ebiten.GamepadButton(raw)) {
				return true
			}
		}
	}
	return false
}

// GamepadConnected – je připojený aspoň jeden ovladač.
func GamepadConnected() bool { return len(pads) > 0 }

// UsingGamepad – naposledy se hrálo na ovladači (podle toho se ukazují názvy tlačítek, viz Active).
func UsingGamepad() bool { return forcePS || padActive && len(pads) > 0 }

var forcePS bool

// DebugForcePlayStation – snímky obrazovky: nápovědy jako s připojeným ovladačem PlayStation.
func DebugForcePlayStation() { forcePS = true }

// CaptureKey vrátí klávesu stisknutou v tomto snímku (pro přenastavení).
func CaptureKey() (Key, bool) {
	ks := inpututil.AppendJustPressedKeys(nil)
	if len(ks) == 0 {
		return KeyNone, false
	}
	return ks[0], true
}

// CaptureButton vrátí tlačítko ovladače stisknuté v tomto snímku (pro přenastavení). Syrové tlačítko, ke kterému
// nepatří žádné standardní, je další tlačítko (zadní tlačítka Steam Decku, pádla); u PlayStation je to touchpad.
func CaptureButton() (Button, bool) {
	if padTouch == 1 {
		return ButtonTouchpad, true
	}
	for _, id := range pads {
		if !ebiten.IsStandardGamepadLayoutAvailable(id) {
			continue
		}
		std := false
		for button := Button(0); button <= ebiten.StandardGamepadButtonMax; button++ {
			if inpututil.IsStandardGamepadButtonJustPressed(id, button) {
				return button, true
			}
			std = std || ebiten.StandardGamepadButtonValue(id, button) > 0.05
		}
		if std || isPlayStationPad(id) { // PlayStation: syrové navíc je touchpad (učí se v updateTouchpad)
			continue
		}
		for raw := 0; raw < min(ebiten.GamepadButtonCount(id), types.ExtraCount); raw++ {
			if inpututil.IsGamepadButtonJustPressed(id, ebiten.GamepadButton(raw)) {
				return types.ExtraButton(raw), true
			}
		}
	}
	return ButtonNone, false
}

// ---------- ovládání nabídek: klávesnice, ovladač, myš a dotyk ----------

// Act – akce byla právě stisknuta (klávesou nebo ovladačem).
func Act(action Action) bool { return JustPressed(action) }

// Potvrzení, zpět a pohyb v nabídkách (pohyb s opakováním při držení).
func MenuOK() bool    { return JustPressed(OK) }
func MenuBack() bool  { return JustPressed(Cancel) }
func MenuUp() bool    { return Repeat(Up) }
func MenuDown() bool  { return Repeat(Down) }
func MenuLeft() bool  { return Repeat(Left) }
func MenuRight() bool { return Repeat(Right) }

// AnyInput – stisk libovolné klávesy, tlačítka ovladače, myši nebo dotyk.
func AnyInput() bool {
	if _, ok := CaptureButton(); ok {
		return true
	}
	return len(inpututil.AppendJustPressedKeys(nil)) > 0 ||
		inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) ||
		len(inpututil.AppendJustReleasedTouchIDs(nil)) > 0
}

var lastMX, lastMY int

// MouseMoved – kurzor myši se od posledního TrackMouse pohnul (aby myš nepřebíjela klávesnici).
func MouseMoved() bool {
	x, y := ebiten.CursorPosition()
	return x != lastMX || y != lastMY
}

// TrackMouse – zapamatuje si polohu myši pro MouseMoved.
func TrackMouse() { lastMX, lastMY = ebiten.CursorPosition() }

// Releases – místa (v souřadnicích okna), kde se právě pustilo levé tlačítko myši nebo prst.
func Releases() [][2]int {
	var out [][2]int
	if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) {
		x, y := ebiten.CursorPosition()
		out = append(out, [2]int{x, y})
	}
	for _, id := range inpututil.AppendJustReleasedTouchIDs(nil) {
		x, y := inpututil.TouchPositionInPreviousTick(id)
		out = append(out, [2]int{x, y})
	}
	return out
}

// Cursor – poloha myši v souřadnicích okna.
func Cursor() (int, int) { return ebiten.CursorPosition() }

// MousePressed – levé tlačítko myši je držené (tažení posuvníku) nebo se drží dotyk.
func MousePressed() bool {
	return ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) || len(ebiten.AppendTouchIDs(nil)) > 0
}

// ---------- vibrace ovladače ----------
//
// Rumble zařadí záchvěv (strong = těžký motor, hluboké dunění; weak = lehký motor, vysoké bzučení), UpdateHaptics
// ho ve správnou chvíli pošle všem ovladačům. Zpožděné pulzy čekají ve frontě; slabší záchvěv nepřebije
// silnější, který ještě běží.

type pendingHaptic struct {
	at           time.Time
	strong, weak float64
	ms           int
}

var (
	hapticQueue []pendingHaptic
	busyTill    time.Time
	busyPow     float64
)

// Rumble – zařadí záchvěv (delayMs = za kolik ms začne).
func Rumble(strong, weak float64, ms, delayMs int) {
	hapticQueue = append(hapticQueue, pendingHaptic{at: time.Now().Add(time.Duration(delayMs) * time.Millisecond), strong: strong, weak: weak, ms: ms})
}

// UpdateHaptics – jednou za snímek; enabled = Options → Vibration.
func UpdateHaptics(enabled bool) {
	if !enabled || len(pads) == 0 {
		hapticQueue = hapticQueue[:0]
		return
	}
	now := time.Now()
	rest := hapticQueue[:0]
	for _, h := range hapticQueue {
		if h.at.After(now) {
			rest = append(rest, h)
			continue
		}
		pow := h.strong + h.weak
		if now.Before(busyTill) && pow < busyPow {
			continue
		}
		Vibrate(h.strong, h.weak, h.ms)
		busyTill, busyPow = now.Add(time.Duration(h.ms)*time.Millisecond), pow
	}
	hapticQueue = rest
}

// Vibrate – hned zavibruje všemi připojenými ovladači (strong = těžký motor, weak = lehký, ms = délka);
// jak, ví každý druh ovladače (input/types).
func Vibrate(strong, weak float64, ms int) {
	for _, id := range pads {
		types.Detect(id).Vibrate(strong, weak, ms)
	}
}

// KeyName vrátí krátký název klávesy.
func KeyName(key Key) string { return types.Keyboard{}.KeyName(key) }

// savedPadNames – názvy tlačítek v settings.json (stálé, nezávislé na druhu ovladače).
var savedPadNames = [...]string{"A", "B", "X", "Y", "LB", "RB", "LT", "RT", "Back", "Start", "L3", "R3",
	"D-pad Up", "D-pad Down", "D-pad Left", "D-pad Right", "Guide", "Touchpad"}

// glyphBase musí odpovídat ui.GlyphBase (ikony tlačítek v textu).
const glyphBase = 0xE000

// Ikony tlačítek pro ui (kreslí je jednotlivé druhy ovladačů, input/types).
const (
	GlyphPixels = types.GlyphPixels
	GlyphCount  = types.GlyphCount
)

// GlyphRGBA – obrázek ikony id (16 × 16).
func GlyphRGBA(id int) *image.RGBA { return types.GlyphRGBA(id) }

// validButton – tlačítko standardního rozložení, touchpad, nebo další tlačítko.
func validButton(button Button) bool {
	_, extra := types.Extra(button)
	return button >= 0 && button <= ButtonLast || extra
}

// Glyph vrátí znak s ikonou tlačítka podle druhu ovladače (touchpad vždy ikonou PlayStation).
func Glyph(button Button) string {
	if !validButton(button) {
		return ""
	}
	set := Pad().GlyphSet()
	if button == ButtonTouchpad || set < 0 {
		set = types.PlayStation{}.GlyphSet()
	}
	return string(rune(glyphBase + set + types.GlyphIndex(button)))
}

// ButtonName vrátí ikonu a název tlačítka podle druhu připojeného ovladače.
func ButtonName(button Button) string {
	if !validButton(button) {
		return "—"
	}
	name := Pad().ButtonName(button)
	if name == "" {
		name = types.PlayStation{}.ButtonName(button) // touchpad u jiného ovladače
	}
	return Glyph(button) + " " + name
}

// Name vrátí název klávesy nebo tlačítka akce podle toho, čím se právě hraje (do nápověd).
func Name(action Action) string {
	binding := current[action]
	if Active().IsPad() && binding.Pad >= 0 && HasButton(binding.Pad) {
		return Glyph(binding.Pad)
	}
	for _, key := range binding.Keys {
		if key >= 0 {
			return bracketKey(KeyName(key))
		}
	}
	return ButtonName(binding.Pad)
}

// SlotName – název klávesy nebo tlačítka akce na slotu lišty (dovednosti, rychlé lektvary): jako Name, ale
// bez závorek – na slotu je jasné, že jde o klávesu.
func SlotName(action Action) string {
	return strings.TrimSuffix(strings.TrimPrefix(Name(action), "("), ")")
}

// bracketKey – krátký název klávesy do nápovědy v závorce, aby bylo jasné, co je klávesa: „(F) Move“.
// Slova (Esc, Enter, Tab, Backspace, Num 1 …) zůstanou bez závorky.
func bracketKey(name string) string {
	if strings.ContainsAny(name, "abcdefghijklmnopqrstuvwxyz ") {
		return name
	}
	return "(" + name + ")"
}

// Saved je přiřazení jedné akce v souboru nastavení.
type Saved struct {
	Keys [2]string `json:"keys"`
	Pad  string    `json:"pad"`
}

// Export převede přiřazení do podoby pro soubor nastavení.
func (bindings Bindings) Export() map[string]Saved {
	out := map[string]Saved{}
	for action := Action(0); action < ActionCount; action++ {
		var saved Saved
		for i, key := range bindings[action].Keys {
			if key >= 0 {
				saved.Keys[i] = key.String()
			}
		}
		saved.Pad = "none" // záměrně bez tlačítka (prázdné = starší soubor → výchozí tlačítko)
		if raw, ok := types.Extra(bindings[action].Pad); ok {
			saved.Pad = fmt.Sprintf("Raw %d", raw) // další tlačítko (zadní tlačítko Steam Decku …)
		} else if bindings[action].Pad >= 0 {
			saved.Pad = savedPadNames[bindings[action].Pad]
		}
		out[action.ID()] = saved
	}
	return out
}

// Import načte přiřazení ze souboru nastavení; chybějící akce mají výchozí hodnoty.
func Import(m map[string]Saved) Bindings {
	bindings := Defaults()
	for action, from := range inherits { // starší nastavení: akce inventáře převezmou přiřazení obecné akce
		if _, ok := m[action.ID()]; !ok {
			if saved, ok := m[from.ID()]; ok {
				m = maps.Clone(m)
				m[action.ID()] = saved
			}
		}
	}
	for action := Action(0); action < ActionCount; action++ {
		saved, ok := m[action.ID()]
		if !ok {
			continue
		}
		for i, n := range saved.Keys {
			bindings[action].Keys[i] = KeyNone
			var key Key
			if n != "" && key.UnmarshalText([]byte(n)) == nil {
				bindings[action].Keys[i] = key
			}
		}
		bindings[action].Pad = ButtonNone
		for i, n := range savedPadNames {
			if n == saved.Pad {
				bindings[action].Pad = Button(i)
			}
		}
		var raw int
		if _, err := fmt.Sscanf(saved.Pad, "Raw %d", &raw); err == nil && raw >= 0 && raw < types.ExtraCount {
			bindings[action].Pad = types.ExtraButton(raw)
		}
		if old, ok := oldDefaults[action]; ok && saved.Keys == old {
			bindings[action].Keys = Defaults()[action].Keys // výchozí klávesy se změnily
		}
	}
	// starší nastavení bez tlačítka ovladače (např. rychlé lektvary na L3/R3): doplní se výchozí, pokud
	// ho nepoužívá jiná akce
	defaults := Defaults()
	missing := map[Action]bool{}
	for action := Action(0); action < ActionCount; action++ {
		if saved, ok := m[action.ID()]; ok && saved.Pad == "" {
			missing[action] = true
		}
	}
	used := map[Button]bool{}
	for action := Action(0); action < ActionCount; action++ {
		if bindings[action].Pad != ButtonNone {
			used[bindings[action].Pad] = true
		}
	}
	for action := Action(0); action < ActionCount; action++ {
		if missing[action] && defaults[action].Pad != ButtonNone && !used[defaults[action].Pad] {
			bindings[action].Pad = defaults[action].Pad
			used[defaults[action].Pad] = true
		}
	}
	// Del (na Macu není) → Backspace; Backspace pak zmizí z ostatních akcí (dřív Zpět)
	for action := Action(0); action < ActionCount; action++ {
		for i, key := range bindings[action].Keys {
			if key != ebiten.KeyDelete {
				continue
			}
			bindings[action].Keys[i] = ebiten.KeyBackspace
			for other := Action(0); other < ActionCount; other++ {
				for j, k := range bindings[other].Keys {
					if other != action && k == ebiten.KeyBackspace {
						bindings[other].Keys[j] = KeyNone
					}
				}
			}
		}
	}
	return bindings
}

// Hint – nápověda „ikona Popis“ (tlačítko nebo klávesa akce a popis s velkým písmenem, bez „=“).
// Akce, jejíž tlačítko ovladač nemá a nemá ani klávesu, se vynechá.
func Hint(action Action, text string) string {
	name := Name(action)
	if name == "" || name == "—" {
		return ""
	}
	for i, r := range text { // první písmeno velké
		return name + " " + strings.ToUpper(string(r)) + text[i+len(string(r)):]
	}
	return name
}

// Hints – několik nápověd za sebou (prázdné vynechá).
func Hints(parts ...string) string {
	out := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if out != "" {
			out += "   "
		}
		out += p
	}
	return out
}
