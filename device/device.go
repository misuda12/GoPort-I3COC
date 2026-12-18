// Package device – zařízení, na kterém hra běží: baterie (napájení), Wi-Fi, Ethernet a Bluetooth pro ikony
// vedle FPS. Zjišťuje se na pozadí (baterie jednou za 30 s, síť a Bluetooth jednou za 5 s), hra jen čte
// poslední stav. Čeho počítač nemá (stolní bez baterie, bez Wi-Fi…), to hlásí OK = false a ikona se nekreslí.
// Ovladače (gamepady) a jejich baterie jsou v balíku input.
package device

import (
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Power – baterie: Level 0–100, Charging = nabíjí se (nebo je plná na síti), OK = baterie je.
type Power struct {
	Level    int
	Charging bool
	OK       bool
}

// Wifi – Wi-Fi: OK = adaptér je, Connected = připojeno, Bars 0–4 síla signálu (0 = nepřipojeno).
type Wifi struct {
	OK, Connected bool
	Bars          int
}

// Ethernet – kabel: OK = fyzický adaptér je, Connected = kabel připojený a síť běží.
type Ethernet struct {
	OK, Connected bool
}

// Bluetooth – OK = adaptér je, On = zapnutý.
type Bluetooth struct {
	OK, On bool
}

// State – vše o zařízení najednou.
type State struct {
	Power     Power
	Wifi      Wifi
	Ethernet  Ethernet
	Bluetooth Bluetooth
}

const (
	powerEvery   = 30 * time.Second
	networkEvery = 5 * time.Second
)

var (
	mu      sync.Mutex
	current State
	once    sync.Once
)

// Current – poslední zjištěný stav (první volání spustí zjišťování na pozadí).
func Current() State {
	once.Do(func() {
		go poll()
	})
	mu.Lock()
	defer mu.Unlock()
	return current
}

func poll() {
	var lastPower time.Time
	for {
		state := current
		if time.Since(lastPower) >= powerEvery {
			state.Power, lastPower = readPower(), time.Now()
		}
		state.Wifi, state.Ethernet = readNetwork()
		state.Bluetooth = readBluetooth()
		mu.Lock()
		current = state
		mu.Unlock()
		time.Sleep(networkEvery)
	}
}

// wifiBarsFromQuality – kvalita signálu 0–100 % → 1–4 dílky (připojená Wi-Fi má aspoň jeden).
func wifiBarsFromQuality(q int) int {
	switch {
	case q >= 75:
		return 4
	case q >= 50:
		return 3
	case q >= 25:
		return 2
	}
	return 1
}

// wifiBarsFromRSSI – síla signálu v dBm (macOS) → 1–4 dílky.
func wifiBarsFromRSSI(rssi int) int {
	switch {
	case rssi >= -55:
		return 4
	case rssi >= -67:
		return 3
	case rssi >= -75:
		return 2
	}
	return 1
}

var battRe = regexp.MustCompile(`(\d+)%;\s*([a-zA-Z ]+)`)

// parsePmset – stav baterie z výstupu „pmset -g batt“ (macOS).
func parsePmset(out string) Power {
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "InternalBattery") {
			continue
		}
		m := battRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		level, _ := strconv.Atoi(m[1])
		state := strings.TrimSpace(m[2])
		return Power{Level: min(level, 100), Charging: state == "charging" || state == "charged" || state == "finishing charge", OK: true}
	}
	return Power{}
}

// parseWireless – /proc/net/wireless: „wlan0: 0000   54.  -56.  -256 …“ → rozhraní → kvalita v % (z 70).
func parseWireless(s string) map[string]int {
	out := map[string]int{}
	for _, line := range strings.Split(s, "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) < 2 {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSuffix(f[1], "."), 64)
		if err != nil {
			continue
		}
		out[strings.TrimSpace(name)] = min(max(int(q*100/70), 0), 100)
	}
	return out
}

// parseHardwarePorts – „Hardware Port: Ethernet\nDevice: en0“ → zařízení ethernetových portů (bez Wi-Fi,
// Bluetooth PAN a Thunderbolt Bridge).
func parseHardwarePorts(out string) []string {
	var devs []string
	port := ""
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(line, "Hardware Port: "); ok {
			port = v
		}
		if v, ok := strings.CutPrefix(line, "Device: "); ok {
			p := strings.ToLower(port)
			if (strings.Contains(p, "ethernet") || strings.Contains(p, "lan")) && !strings.Contains(p, "bridge") {
				devs = append(devs, strings.TrimSpace(v))
			}
		}
	}
	return devs
}

// OpenFolder otevře složku ve správci souborů (Finder, Průzkumník, jinak xdg-open).
func OpenFolder(path string) error {
	name := "xdg-open"
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name = "explorer"
	}
	return exec.Command(name, path).Start()
}
