package app

import "testing"

// TestStepFPS – limit FPS 10–120 po 10, nad 120 Unlimited (0), zpět z Unlimited na 120.
func TestStepFPS(t *testing.T) {
	cases := []struct{ from, d, want int }{{60, 1, 70}, {120, 1, 0}, {0, 1, 0}, {0, -1, 120}, {10, -1, 10}}
	for _, c := range cases {
		if got := stepFPS(c.from, c.d); got != c.want {
			t.Errorf("stepFPS(%d, %d) = %d, má být %d", c.from, c.d, got, c.want)
		}
	}
	if fpsText(0) != "Unlimited" || fpsText(60) != "60" {
		t.Fatal("fpsText")
	}
}

// TestFPSIndex – poloha posuvníku Frame rate: 10 vlevo, 120 předposlední, Unlimited úplně vpravo.
func TestFPSIndex(t *testing.T) {
	if fpsIndex(10) != 0 || fpsIndex(120) != 11 || fpsIndex(0) != 12 {
		t.Fatal("fpsIndex")
	}
}
