//go:build !darwin && !windows

package types

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Linux a ostatní: lišta zatím ne (šla by přes /dev/hidraw se stejnými zprávami, types.go),
// vibrace přes Ebitengine.

func psLightSupported() bool                      { return false }
func psSetLight(r, g, b uint8)                    {}
func psVibrate(strong, weak float64, ms int) bool { return false }

// padBattery – /sys/class/power_supply: baterie periferií mají scope Device (ps-controller-battery-…, xpadneo …).
func padBattery() (Battery, bool) {
	dirs, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, dir := range dirs {
		read := func(name string) string {
			b, _ := os.ReadFile(filepath.Join(dir, name))
			return strings.TrimSpace(string(b))
		}
		if read("scope") != "Device" || read("type") != "Battery" {
			continue
		}
		level, err := strconv.Atoi(read("capacity"))
		if err != nil {
			level = map[string]int{"Full": 100, "High": 75, "Normal": 50, "Low": 20, "Critical": 5}[read("capacity_level")]
			if level == 0 {
				continue
			}
		}
		status := read("status")
		return Battery{Level: min(max(level, 0), 100), Charging: status == "Charging" || status == "Full"}, true
	}
	return Battery{}, false
}
