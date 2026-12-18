package device

import (
	"testing"
)

// TestParsePmset – výstup pmset s baterií a bez ní (stolní Mac).
func TestParsePmset(t *testing.T) {
	out := "Now drawing from 'AC Power'\n -InternalBattery-0 (id=4653155)\t85%; charging; 0:42 remaining present: true\n"
	if s := parsePmset(out); !s.OK || s.Level != 85 || !s.Charging {
		t.Fatalf("%+v", s)
	}
	if s := parsePmset("Now drawing from 'AC Power'\n"); s.OK {
		t.Fatal("stolní Mac nemá baterii")
	}
}

func TestWifiBars(t *testing.T) {
	for _, c := range []struct{ q, want int }{{100, 4}, {75, 4}, {74, 3}, {50, 3}, {30, 2}, {5, 1}} {
		if got := wifiBarsFromQuality(c.q); got != c.want {
			t.Errorf("quality %d: bars %d, want %d", c.q, got, c.want)
		}
	}
	for _, c := range []struct{ rssi, want int }{{-40, 4}, {-60, 3}, {-70, 2}, {-85, 1}} {
		if got := wifiBarsFromRSSI(c.rssi); got != c.want {
			t.Errorf("rssi %d: bars %d, want %d", c.rssi, got, c.want)
		}
	}
}

func TestParseWireless(t *testing.T) {
	const s = `Inter-| sta-|   Quality        |   Discarded packets               | Missed | WE
 face | tus | link level noise |  nwid  crypt   frag  retry   misc | beacon | 22
wlp2s0: 0000   54.  -56.  -256        0      0      0      0     12        0
`
	got := parseWireless(s)
	if len(got) != 1 || got["wlp2s0"] != 77 {
		t.Fatalf("parseWireless = %v, want wlp2s0:77", got)
	}
}

func TestParseHardwarePorts(t *testing.T) {
	out := "Hardware Port: Wi-Fi\nDevice: en0\n\nHardware Port: Thunderbolt Bridge\nDevice: bridge0\n\nHardware Port: USB 10/100/1000 LAN\nDevice: en5\n\nHardware Port: Ethernet\nDevice: en7\n"
	if got := parseHardwarePorts(out); len(got) != 2 || got[0] != "en5" || got[1] != "en7" {
		t.Fatalf("parseHardwarePorts = %v", got)
	}
}
