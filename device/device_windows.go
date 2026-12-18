//go:build windows

package device

import (
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetSystemPowerStatus = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemPowerStatus")

// systemPowerStatus – SYSTEM_POWER_STATUS.
type systemPowerStatus struct {
	acLineStatus        byte
	batteryFlag         byte
	batteryLifePercent  byte
	systemStatusFlag    byte
	batteryLifeTime     uint32
	batteryFullLifeTime uint32
}

func readPower() Power {
	var s systemPowerStatus
	if r, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&s))); r == 0 {
		return Power{}
	}
	if s.batteryFlag == 128 || s.batteryFlag == 255 || s.batteryLifePercent > 100 { // bez baterie / neznámé
		return Power{}
	}
	return Power{Level: int(s.batteryLifePercent), Charging: s.acLineStatus == 1, OK: true}
}

// Wi-Fi: wlanapi (WlanEnumInterfaces, WlanQueryInterface – kvalita signálu 0–100 %). Ethernet: GetAdaptersAddresses
// (typ 6, bez virtuálních adaptérů Hyper-V, VPN, VirtualBox…). Bluetooth: adaptér přes SetupAPI (třída
// Bluetooth), zapnutý = BluetoothFindFirstRadio najde rádio, které je připojitelné.

var (
	wlanapi               = syscall.NewLazyDLL("wlanapi.dll")
	procWlanOpenHandle    = wlanapi.NewProc("WlanOpenHandle")
	procWlanEnumIfaces    = wlanapi.NewProc("WlanEnumInterfaces")
	procWlanQueryIface    = wlanapi.NewProc("WlanQueryInterface")
	procWlanFreeMemory    = wlanapi.NewProc("WlanFreeMemory")
	setupapi              = syscall.NewLazyDLL("setupapi.dll")
	procSetupDiGetClass   = setupapi.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnum       = setupapi.NewProc("SetupDiEnumDeviceInfo")
	procSetupDiDestroy    = setupapi.NewProc("SetupDiDestroyDeviceInfoList")
	btapi                 = syscall.NewLazyDLL("BluetoothApis.dll")
	procBtFindFirstRadio  = btapi.NewProc("BluetoothFindFirstRadio")
	procBtFindRadioClose  = btapi.NewProc("BluetoothFindRadioClose")
	procBtIsConnectable   = btapi.NewProc("BluetoothIsConnectable")
	wlanOnce              sync.Once
	wlanHandle            uintptr
	guidDevclassBluetooth = windows.GUID{Data1: 0xe0cbf06c, Data2: 0xcd8b, Data3: 0x4647, Data4: [8]byte{0xbb, 0x8a, 0x26, 0x3b, 0x43, 0xf0, 0xf9, 0x74}}
)

const (
	wlanIntfOpcodeCurrentConnection = 7
	wlanStateConnected              = 1
	wlanIfaceInfoSize               = 16 + 512 + 4 // GUID, popis (256 × WCHAR), stav
	wlanSignalQualityOffset         = 576          // WLAN_CONNECTION_ATTRIBUTES.wlanAssociationAttributes.wlanSignalQuality
)

func readWifi() Wifi {
	if wlanapi.Load() != nil {
		return Wifi{}
	}
	wlanOnce.Do(func() {
		var negotiated uint32
		var h uintptr
		if r, _, _ := procWlanOpenHandle.Call(2, 0, uintptr(unsafe.Pointer(&negotiated)), uintptr(unsafe.Pointer(&h))); r == 0 {
			wlanHandle = h
		}
	})
	if wlanHandle == 0 {
		return Wifi{}
	}
	var list *byte // WLAN_INTERFACE_INFO_LIST
	if r, _, _ := procWlanEnumIfaces.Call(wlanHandle, 0, uintptr(unsafe.Pointer(&list))); r != 0 || list == nil {
		return Wifi{}
	}
	defer procWlanFreeMemory.Call(uintptr(unsafe.Pointer(list)))
	n := *(*uint32)(unsafe.Pointer(list))
	if n == 0 {
		return Wifi{}
	}
	wifi := Wifi{OK: true}
	for i := 0; i < int(n); i++ {
		info := unsafe.Add(unsafe.Pointer(list), 8+i*wlanIfaceInfoSize)
		if *(*uint32)(unsafe.Add(info, 16+512)) != wlanStateConnected {
			continue
		}
		var size uint32
		var data *byte // WLAN_CONNECTION_ATTRIBUTES
		if r, _, _ := procWlanQueryIface.Call(wlanHandle, uintptr(info), wlanIntfOpcodeCurrentConnection, 0,
			uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&data)), 0); r != 0 || data == nil {
			continue
		}
		if size >= wlanSignalQualityOffset+4 {
			q := int(*(*uint32)(unsafe.Add(unsafe.Pointer(data), wlanSignalQualityOffset)))
			wifi.Connected, wifi.Bars = true, max(wifi.Bars, wifiBarsFromQuality(q))
		}
		procWlanFreeMemory.Call(uintptr(unsafe.Pointer(data)))
	}
	return wifi
}

// virtualAdapter – popis virtuálního adaptéru (nepočítá se jako kabel).
func virtualAdapter(desc string) bool {
	d := strings.ToLower(desc)
	for _, w := range []string{"virtual", "hyper-v", "vethernet", "vmware", "virtualbox", "tap-", "tunnel", "vpn", "loopback", "bluetooth", "wan miniport"} {
		if strings.Contains(d, w) {
			return true
		}
	}
	return false
}

func readEthernet() Ethernet {
	size := uint32(16 << 10)
	var buf []byte
	for range 3 {
		buf = make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST|windows.GAA_FLAG_SKIP_DNS_SERVER,
			0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			break
		}
		if err != windows.ERROR_BUFFER_OVERFLOW {
			return Ethernet{}
		}
	}
	eth := Ethernet{}
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); a != nil; a = a.Next {
		if a.IfType != windows.IF_TYPE_ETHERNET_CSMACD || a.PhysicalAddressLength != 6 ||
			virtualAdapter(windows.UTF16PtrToString(a.Description)) || virtualAdapter(windows.UTF16PtrToString(a.FriendlyName)) {
			continue
		}
		eth.OK = true
		if a.OperStatus == windows.IfOperStatusUp {
			eth.Connected = true
		}
	}
	return eth
}

func readNetwork() (Wifi, Ethernet) { return readWifi(), readEthernet() }

func readBluetooth() Bluetooth {
	if setupapi.Load() != nil {
		return Bluetooth{}
	}
	const digcfPresent = 2
	set, _, _ := procSetupDiGetClass.Call(uintptr(unsafe.Pointer(&guidDevclassBluetooth)), 0, 0, digcfPresent)
	if set == 0 || set == ^uintptr(0) {
		return Bluetooth{}
	}
	var info struct {
		size     uint32
		class    windows.GUID
		devInst  uint32
		reserved uintptr
	}
	info.size = uint32(unsafe.Sizeof(info))
	present, _, _ := procSetupDiEnum.Call(set, 0, uintptr(unsafe.Pointer(&info)))
	procSetupDiDestroy.Call(set)
	if present == 0 {
		return Bluetooth{}
	}
	bt := Bluetooth{OK: true}
	if btapi.Load() != nil {
		return bt
	}
	params := uint32(4) // BLUETOOTH_FIND_RADIO_PARAMS.dwSize
	var radio windows.Handle
	find, _, _ := procBtFindFirstRadio.Call(uintptr(unsafe.Pointer(&params)), uintptr(unsafe.Pointer(&radio)))
	if find == 0 {
		return bt // rádio vypnuté (Windows ho pak nenabídne)
	}
	connectable, _, _ := procBtIsConnectable.Call(uintptr(radio))
	bt.On = connectable != 0
	windows.CloseHandle(radio)
	procBtFindRadioClose.Call(find)
	return bt
}
