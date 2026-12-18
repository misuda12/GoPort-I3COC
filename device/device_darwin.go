//go:build darwin

package device

import (
	"net"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// readPower – pmset -g batt: „-InternalBattery-0 (id=…)	85%; charging; …“; stolní Mac žádnou baterii nevypíše.
func readPower() Power {
	out, err := exec.Command("pmset", "-g", "batt").Output()
	if err != nil {
		return Power{}
	}
	return parsePmset(string(out))
}

// Wi-Fi: CoreWLAN (CWWiFiClient.sharedWiFiClient.interface – powerOn, rssiValue; síla signálu nevyžaduje
// povolení polohy, jen název sítě by ho chtěl). Ethernet: rozhraní z „networksetup -listallhardwareports“
// (jednou) a jejich stav z net.Interfaces. Bluetooth: ControllerPowerState v /Library/Preferences/
// com.apple.Bluetooth (IOBluetooth by bez NSBluetoothAlwaysUsageDescription v Info.plist aplikaci shodil).

var (
	wlanOnce        sync.Once
	wlanOK          bool
	classWiFiClient objc.Class
	classPool       objc.Class
	selShared       objc.SEL
	selInterface    objc.SEL
	selPowerOn      objc.SEL
	selRSSI         objc.SEL
	selNew          objc.SEL
	selDrain        objc.SEL

	portsOnce sync.Once
	ethPorts  []string // zařízení (enX) fyzických ethernetových portů
)

func wlanInit() {
	wlanOnce.Do(func() {
		if _, err := purego.Dlopen("/System/Library/Frameworks/CoreWLAN.framework/CoreWLAN", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return
		}
		classWiFiClient, classPool = objc.GetClass("CWWiFiClient"), objc.GetClass("NSAutoreleasePool")
		if classWiFiClient == 0 || classPool == 0 {
			return
		}
		selShared, selInterface = objc.RegisterName("sharedWiFiClient"), objc.RegisterName("interface")
		selPowerOn, selRSSI = objc.RegisterName("powerOn"), objc.RegisterName("rssiValue")
		selNew, selDrain = objc.RegisterName("new"), objc.RegisterName("drain")
		wlanOK = true
	})
}

func readWifi() Wifi {
	wlanInit()
	if !wlanOK {
		return Wifi{}
	}
	// pool se musí uvolnit na stejném vlákně, kde vznikl – gorutina by jinak mezi voláními mohla přeskočit
	// na jiné vlákno a drain spadl (SIGSEGV v objc_autoreleasePoolPop)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(classPool).Send(selNew) // dočasné objekty CoreWLAN uvolní pool
	defer pool.Send(selDrain)
	client := objc.ID(classWiFiClient).Send(selShared)
	if client == 0 {
		return Wifi{}
	}
	iface := client.Send(selInterface)
	if iface == 0 {
		return Wifi{}
	}
	wifi := Wifi{OK: true}
	if objc.Send[bool](iface, selPowerOn) {
		if rssi := int(objc.Send[int64](iface, selRSSI)); rssi != 0 {
			wifi.Connected, wifi.Bars = true, wifiBarsFromRSSI(rssi)
		}
	}
	return wifi
}

func readEthernet() Ethernet {
	portsOnce.Do(func() {
		if out, err := exec.Command("networksetup", "-listallhardwareports").Output(); err == nil {
			ethPorts = parseHardwarePorts(string(out))
		}
	})
	eth := Ethernet{}
	for _, name := range ethPorts {
		iface, err := net.InterfaceByName(name)
		if err != nil {
			continue // USB adaptér odpojený
		}
		eth.OK = true
		if iface.Flags&net.FlagUp != 0 && iface.Flags&net.FlagRunning != 0 && hasAddress(iface) {
			eth.Connected = true
		}
	}
	return eth
}

// hasAddress – rozhraní má adresu, která není jen link-local (kabel v síti s DHCP / pevnou adresou).
func hasAddress(iface *net.Interface) bool {
	addrs, _ := iface.Addrs()
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.IsGlobalUnicast() {
			return true
		}
	}
	return false
}

func readNetwork() (Wifi, Ethernet) { return readWifi(), readEthernet() }

func readBluetooth() Bluetooth {
	out, err := exec.Command("defaults", "read", "/Library/Preferences/com.apple.Bluetooth", "ControllerPowerState").Output()
	if err != nil {
		return Bluetooth{} // klíč chybí: Bluetooth není (nebo stav neznámý)
	}
	return Bluetooth{OK: true, On: strings.TrimSpace(string(out)) == "1"}
}
