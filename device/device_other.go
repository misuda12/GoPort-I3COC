//go:build !darwin && !windows

package device

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// readPower – /sys/class/power_supply/*: typ Battery, ne baterie periferií (scope Device – ovladače, myši).
func readPower() Power {
	dirs, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, dir := range dirs {
		if readFile(filepath.Join(dir, "type")) != "Battery" || readFile(filepath.Join(dir, "scope")) == "Device" {
			continue
		}
		level, err := strconv.Atoi(readFile(filepath.Join(dir, "capacity")))
		if err != nil {
			continue
		}
		status := readFile(filepath.Join(dir, "status"))
		return Power{Level: min(max(level, 0), 100), Charging: status == "Charging" || status == "Full", OK: true}
	}
	return Power{}
}

// readNetwork – /sys/class/net: Wi-Fi = rozhraní s podadresářem wireless (síla z /proc/net/wireless),
// Ethernet = fyzické rozhraní typu 1 (má device) bez wireless; připojeno = operstate „up“.
func readNetwork() (Wifi, Ethernet) {
	var wifi Wifi
	var eth Ethernet
	quality := parseWireless(readFile("/proc/net/wireless"))
	dirs, _ := filepath.Glob("/sys/class/net/*")
	for _, dir := range dirs {
		name := filepath.Base(dir)
		up := readFile(filepath.Join(dir, "operstate")) == "up"
		if _, err := os.Stat(filepath.Join(dir, "wireless")); err == nil {
			wifi.OK = true
			if q, ok := quality[name]; ok && up {
				wifi.Connected, wifi.Bars = true, max(wifi.Bars, wifiBarsFromQuality(q))
			}
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "device")); err != nil || readFile(filepath.Join(dir, "type")) != "1" {
			continue // virtuální rozhraní (lo, docker, vpn…)
		}
		eth.OK = true
		eth.Connected = eth.Connected || up
	}
	return wifi, eth
}

// readBluetooth – adaptér = /sys/class/bluetooth/hci*, vypnutý = rfkill typu bluetooth zablokovaný.
func readBluetooth() Bluetooth {
	if hci, _ := filepath.Glob("/sys/class/bluetooth/hci*"); len(hci) == 0 {
		return Bluetooth{}
	}
	on := true
	kills, _ := filepath.Glob("/sys/class/rfkill/rfkill*")
	for _, dir := range kills {
		if readFile(filepath.Join(dir, "type")) == "bluetooth" &&
			(readFile(filepath.Join(dir, "soft")) == "1" || readFile(filepath.Join(dir, "hard")) == "1") {
			on = false
		}
	}
	return Bluetooth{OK: true, On: on}
}

func readFile(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}
