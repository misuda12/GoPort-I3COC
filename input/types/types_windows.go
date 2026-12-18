//go:build windows

package types

import (
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// XInput (ovladače Xbox a kompatibilní): XInputGetBatteryInformation dává jen čtyři stupně (prázdná, slabá,
// střední, plná). Ovladače PlayStation přes DirectInput baterii neprozradí.
var procXInputGetBatteryInformation = syscall.NewLazyDLL("xinput1_4.dll").NewProc("XInputGetBatteryInformation")

func padBattery() (Battery, bool) {
	if procXInputGetBatteryInformation.Find() != nil {
		return Battery{}, false
	}
	for user := uintptr(0); user < 4; user++ {
		var info struct{ batteryType, batteryLevel byte }
		if r, _, _ := procXInputGetBatteryInformation.Call(user, 0, uintptr(unsafe.Pointer(&info))); r != 0 {
			continue
		}
		switch info.batteryType {
		case 2, 3: // alkalické, NiMH (0 odpojený, 1 drátový, 0xff neznámý)
			return Battery{Level: [...]int{5, 25, 60, 100}[min(info.batteryLevel, 3)]}, true
		}
	}
	return Battery{}, false
}

// Windows: Ebitengine čte ovladače PlayStation přes DirectInput – lištu ani vibrace nenabízí. Pošleme proto
// výstupní HID zprávy přímo (SetupAPI najde zařízení Sony, WriteFile zprávu). Posílá je vlastní gorutina,
// aby pomalý Bluetooth nebrzdil hru; vždy se pošle poslední stav (barva + motory).

var (
	setupapi                          = syscall.NewLazyDLL("setupapi.dll")
	hid                               = syscall.NewLazyDLL("hid.dll")
	procSetupDiGetClassDevsW          = setupapi.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces   = setupapi.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceInterfaceDetW = setupapi.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList  = setupapi.NewProc("SetupDiDestroyDeviceInfoList")
	procHidDGetHidGuid                = hid.NewProc("HidD_GetHidGuid")
	procHidDGetAttributes             = hid.NewProc("HidD_GetAttributes")
	procHidDGetPreparsedData          = hid.NewProc("HidD_GetPreparsedData")
	procHidDFreePreparsedData         = hid.NewProc("HidD_FreePreparsedData")
	procHidPGetCaps                   = hid.NewProc("HidP_GetCaps")
	procHidDSetOutputReport           = hid.NewProc("HidD_SetOutputReport")
)

const (
	digcfPresent         = 0x02
	digcfDeviceInterface = 0x10
	hidpStatusSuccess    = 0x00110000
)

type spDeviceInterfaceData struct {
	cbSize   uint32
	guid     [16]byte
	flags    uint32
	reserved uintptr
}

type hiddAttributes struct {
	size      uint32
	vendorID  uint16
	productID uint16
	version   uint16
}

type hidpCaps struct {
	usage, usagePage                         uint16
	inputLength, outputLength, featureLength uint16
	reserved                                 [17]uint16
	counts                                   [10]uint16
}

// psDevice – otevřený ovladač Sony.
type psDevice struct {
	handle    syscall.Handle
	dualSense bool
	size      int // délka výstupní zprávy (USB / Bluetooth)
	seq       uint8
	lit       bool // DualSense: úvodní animace už zhasnutá
}

var ps struct {
	once    sync.Once
	mu      sync.Mutex
	state   psState
	stopAt  time.Time
	wake    chan struct{}
	devices []*psDevice
	scanned time.Time
}

func psStart() {
	ps.once.Do(func() {
		ps.wake = make(chan struct{}, 1)
		go psWorker()
	})
}

func psLightSupported() bool { return hid.Load() == nil && setupapi.Load() == nil }

func psSetLight(r, g, b uint8) {
	psStart()
	ps.mu.Lock()
	ps.state.r, ps.state.g, ps.state.b = r, g, b
	ps.mu.Unlock()
	psKick()
}

// psVibrate – motory na danou dobu (vypne je gorutina); true = obslouženo.
func psVibrate(strong, weak float64, ms int) bool {
	if !psLightSupported() {
		return false
	}
	psStart()
	ps.mu.Lock()
	ps.state.heavy = uint8(min(max(strong, 0), 1) * 255)
	ps.state.soft = uint8(min(max(weak, 0), 1) * 255)
	ps.stopAt = time.Now().Add(time.Duration(ms) * time.Millisecond)
	ps.mu.Unlock()
	psKick()
	return true
}

func psKick() {
	select {
	case ps.wake <- struct{}{}:
	default:
	}
}

// psWorker – posílá stav ovladačům; po uplynutí vibrace motory vypne.
func psWorker() {
	timer := time.NewTimer(time.Hour)
	for {
		select {
		case <-ps.wake:
		case <-timer.C:
		}
		ps.mu.Lock()
		if !ps.stopAt.IsZero() && !time.Now().Before(ps.stopAt) {
			ps.state.heavy, ps.state.soft, ps.stopAt = 0, 0, time.Time{}
		}
		state, stopAt := ps.state, ps.stopAt
		ps.mu.Unlock()
		psSend(state)
		wait := time.Hour
		if len(ps.devices) == 0 { // ovladač se odpojil nebo ještě nenaběhl: zkusit znovu najít
			wait = 2 * time.Second
		}
		if !stopAt.IsZero() {
			wait = min(wait, max(time.Until(stopAt), time.Millisecond))
		}
		timer.Reset(wait)
	}
}

// psSend – zpráva všem ovladačům Sony; seznam se obnoví, když žádný není nebo zápis selže (nejvýš 1× za 2 s).
func psSend(state psState) {
	if len(ps.devices) == 0 && time.Since(ps.scanned) > 2*time.Second {
		psScan()
	}
	alive := ps.devices[:0]
	for _, dev := range ps.devices {
		s := state
		var report []byte
		if dev.dualSense {
			s.lightOut = !dev.lit
			report = dualSenseReport(s, dev.size, dev.seq)
			dev.seq = (dev.seq + 1) & 15
		} else {
			report = ds4Report(s, dev.size)
		}
		var done uint32
		if err := syscall.WriteFile(dev.handle, report, &done, nil); err != nil {
			// některé ovladače přes Bluetooth berou jen HidD_SetOutputReport
			if r, _, _ := procHidDSetOutputReport.Call(uintptr(dev.handle), uintptr(unsafe.Pointer(&report[0])), uintptr(len(report))); r == 0 {
				syscall.CloseHandle(dev.handle)
				continue
			}
		}
		dev.lit = true
		alive = append(alive, dev)
	}
	ps.devices = alive
}

// psScan – najde připojené ovladače Sony (DualShock 4, DualSense).
func psScan() {
	ps.scanned = time.Now()
	var guid [16]byte
	procHidDGetHidGuid.Call(uintptr(unsafe.Pointer(&guid)))
	info, _, _ := procSetupDiGetClassDevsW.Call(uintptr(unsafe.Pointer(&guid)), 0, 0, digcfPresent|digcfDeviceInterface)
	if info == 0 || info == ^uintptr(0) {
		return
	}
	defer procSetupDiDestroyDeviceInfoList.Call(info)
	for i := uintptr(0); ; i++ {
		data := spDeviceInterfaceData{cbSize: uint32(unsafe.Sizeof(spDeviceInterfaceData{}))}
		if r, _, _ := procSetupDiEnumDeviceInterfaces.Call(info, 0, uintptr(unsafe.Pointer(&guid)), i, uintptr(unsafe.Pointer(&data))); r == 0 {
			return
		}
		var need uint32
		procSetupDiGetDeviceInterfaceDetW.Call(info, uintptr(unsafe.Pointer(&data)), 0, 0, uintptr(unsafe.Pointer(&need)), 0)
		if need < 8 {
			continue
		}
		detail := make([]uint16, (need+1)/2+2) // cbSize (u32) + cesta (UTF-16)
		cb := uint32(6)                        // SP_DEVICE_INTERFACE_DETAIL_DATA_W: 6 na 32 bitech, 8 na 64
		if unsafe.Sizeof(uintptr(0)) == 8 {
			cb = 8
		}
		*(*uint32)(unsafe.Pointer(&detail[0])) = cb
		if r, _, _ := procSetupDiGetDeviceInterfaceDetW.Call(info, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&detail[0])), uintptr(need), 0, 0); r == 0 {
			continue
		}
		if dev := psOpen(&detail[2]); dev != nil {
			ps.devices = append(ps.devices, dev)
		}
	}
}

func psOpen(path *uint16) *psDevice {
	h, err := syscall.CreateFile(path, syscall.GENERIC_READ|syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil
	}
	attrs := hiddAttributes{size: uint32(unsafe.Sizeof(hiddAttributes{}))}
	if r, _, _ := procHidDGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attrs))); r == 0 || attrs.vendorID != sonyVendor ||
		!ds4Products[attrs.productID] && !dualSenseProducts[attrs.productID] {
		syscall.CloseHandle(h)
		return nil
	}
	var pre uintptr
	var caps hidpCaps
	if r, _, _ := procHidDGetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&pre))); r != 0 {
		status, _, _ := procHidPGetCaps.Call(pre, uintptr(unsafe.Pointer(&caps)))
		procHidDFreePreparsedData.Call(pre)
		if status != hidpStatusSuccess {
			caps.outputLength = 0
		}
	}
	if caps.outputLength == 0 { // rozhraní bez výstupní zprávy (třeba zvuk DualSense)
		syscall.CloseHandle(h)
		return nil
	}
	return &psDevice{handle: h, dualSense: dualSenseProducts[attrs.productID], size: int(caps.outputLength)}
}
