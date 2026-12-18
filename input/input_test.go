package input

import (
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"inotia3/input/types"
)

func TestExportImport(t *testing.T) {
	bindings := Defaults()
	bindings[Attack].Keys[1] = KeyNone
	bindings[Skill1].Keys[0] = ebiten.KeyQ
	bindings[Menu].Pad = ButtonNone
	got := Import(bindings.Export())
	if got != bindings {
		t.Errorf("přiřazení se po uložení a načtení liší:\n%v\n%v", got, bindings)
	}
}

func TestDefaultsComplete(t *testing.T) {
	for action := Action(0); action < ActionCount; action++ {
		if action.ID() == "" || action.Label() == "" {
			t.Errorf("akce %d nemá název", action)
		}
		if Defaults()[action].Keys[0] == KeyNone {
			t.Errorf("akce %s nemá výchozí klávesu", action.ID())
		}
	}
}

// TestDeleteToBackspace – staré nastavení s Del (na Macu není) dostane Backspace, který zmizí ze Zpět.
func TestDeleteToBackspace(t *testing.T) {
	m := Defaults().Export()
	m[Option1.ID()] = Saved{Keys: [2]string{"X", "Delete"}, Pad: m[Option1.ID()].Pad}
	m[Cancel.ID()] = Saved{Keys: [2]string{"Escape", "Backspace"}, Pad: m[Cancel.ID()].Pad}
	b := Import(m)
	if b[Option1].Keys[1] != ebiten.KeyBackspace || b[Cancel].Keys[1] != KeyNone {
		t.Fatalf("option1 %v, cancel %v", b[Option1].Keys, b[Cancel].Keys)
	}
}

// TestHintFormat – nápověda „ikona Popis“ bez „=“ a s velkým písmenem.
func TestHintFormat(t *testing.T) {
	SetBindings(Defaults())
	h := Hint(OK, "use / equip")
	if strings.Contains(h, "=") || !strings.HasSuffix(h, " Use / equip") {
		t.Fatalf("nápověda %q", h)
	}
}

// TestInventoryActionsInherit – starší nastavení bez akcí inventáře: převezmou přiřazení obecných akcí.
func TestInventoryActionsInherit(t *testing.T) {
	m := Defaults().Export()
	for _, a := range []Action{ItemUse, ItemMove, ItemDiscard, ItemQuick1, ItemQuick2} {
		delete(m, a.ID())
	}
	m[Option2.ID()] = Saved{Keys: [2]string{"G", ""}, Pad: "Y"}
	b := Import(m)
	if b[ItemMove].Keys[0] != ebiten.KeyG || b[ItemMove].Pad != ebiten.StandardGamepadButtonRightTop || b[ItemUse] != b[OK] {
		t.Fatalf("move %v, use %v", b[ItemMove], b[ItemUse])
	}
}

// TestGroupsComplete – nastavení ovládání ukazuje každou akci právě jednou.
func TestGroupsComplete(t *testing.T) {
	seen := map[Action]int{}
	for _, g := range Groups {
		for _, a := range g.Actions {
			seen[a]++
		}
	}
	for a := Action(0); a < ActionCount; a++ {
		if seen[a] != 1 {
			t.Errorf("akce %s je ve skupinách %d×", a.ID(), seen[a])
		}
	}
}

// TestKeyBrackets – krátké klávesy v nápovědách v závorce, slova bez ní.
func TestKeyBrackets(t *testing.T) {
	for in, want := range map[string]string{"F": "(F)", "F5": "(F5)", "-": "(-)", "Esc": "Esc", "Enter": "Enter", "Num 1": "Num 1"} {
		if got := bracketKey(in); got != want {
			t.Errorf("%q → %q, má být %q", in, got, want)
		}
	}
}

// TestExtraButtonSaved – další tlačítko (zadní tlačítko Steam Decku) se uloží a načte; staré čárka/tečka → nové klávesy.
func TestExtraButtonSaved(t *testing.T) {
	bindings := Defaults()
	bindings[Skill1].Pad = types.ExtraButton(19)
	m := bindings.Export()
	if m[Skill1.ID()].Pad != "Raw 19" || Import(m)[Skill1].Pad != types.ExtraButton(19) {
		t.Fatalf("uloženo %q", m[Skill1.ID()].Pad)
	}
	m[PrevMember.ID()] = Saved{Keys: [2]string{"Comma", ""}, Pad: m[PrevMember.ID()].Pad}
	if Import(m)[PrevMember].Keys[0] != ebiten.KeyMinus {
		t.Fatal("stará výchozí čárka zůstala")
	}
	if !strings.HasPrefix(types.SteamDeck{}.ButtonName(types.ExtraButton(1)), "Back 2") {
		t.Fatal("název zadního tlačítka Steam Decku")
	}
}

// TestSlotName – na slotu lišty klávesa bez závorek.
func TestSlotName(t *testing.T) {
	SetBindings(Defaults())
	if Name(Skill1) != "(1)" || SlotName(Skill1) != "1" {
		t.Fatalf("Name %q, SlotName %q", Name(Skill1), SlotName(Skill1))
	}
}
