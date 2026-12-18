//go:build darwin

package types

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// padBattery – GCController.battery (macOS 11+): batteryLevel 0–1, batteryState 2 = nabíjí, 3 = plná.
func padBattery() (Battery, bool) {
	gcInit()
	if !gcOK {
		return Battery{}, false
	}
	selBattery, selLevel, selState := objc.RegisterName("battery"), objc.RegisterName("batteryLevel"), objc.RegisterName("batteryState")
	controllers := objc.ID(classGCController).Send(selControllers)
	if controllers == 0 {
		return Battery{}, false
	}
	n := objc.Send[uint64](controllers, selCount)
	for i := uint64(0); i < n; i++ {
		controller := controllers.Send(selObjectAtIndex, i)
		if controller == 0 || !objc.Send[bool](controller, selRespondsTo, selBattery) {
			continue
		}
		battery := controller.Send(selBattery)
		if battery == 0 {
			continue
		}
		level := objc.Send[float32](battery, selLevel)
		state := objc.Send[int64](battery, selState)
		if level <= 0 && state == 0 { // neznámý stav (drátový ovladač)
			continue
		}
		return Battery{Level: int(level*100 + 0.5), Charging: state == 2 || state == 3}, true
	}
	return Battery{}, false
}

// Světelná lišta ovladače PlayStation na macOS: GameController.framework, GCController.light.color
// (GCDeviceLight, macOS 11+). Ebitengine framework načítá taky; tady jen nastavíme barvu.

var (
	gcOnce            sync.Once
	gcOK              bool
	classGCController objc.Class
	classGCColor      objc.Class
	selControllers    objc.SEL
	selCount          objc.SEL
	selObjectAtIndex  objc.SEL
	selLight          objc.SEL
	selRespondsTo     objc.SEL
	selSetColor       objc.SEL
	selAlloc          objc.SEL
	selInitWithRGB    objc.SEL
	selRelease        objc.SEL
)

func gcInit() {
	gcOnce.Do(func() {
		if _, err := purego.Dlopen("/System/Library/Frameworks/GameController.framework/GameController", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return
		}
		classGCController, classGCColor = objc.GetClass("GCController"), objc.GetClass("GCColor")
		if classGCController == 0 || classGCColor == 0 {
			return
		}
		selControllers, selCount, selObjectAtIndex = objc.RegisterName("controllers"), objc.RegisterName("count"), objc.RegisterName("objectAtIndex:")
		selLight, selRespondsTo, selSetColor = objc.RegisterName("light"), objc.RegisterName("respondsToSelector:"), objc.RegisterName("setColor:")
		selAlloc, selInitWithRGB, selRelease = objc.RegisterName("alloc"), objc.RegisterName("initWithRed:green:blue:"), objc.RegisterName("release")
		gcOK = true
	})
}

func psLightSupported() bool {
	gcInit()
	return gcOK
}

// psVibrate – vibrace obstará Ebitengine.
func psVibrate(strong, weak float64, ms int) bool { return false }

// psSetLight – barva lišty všech připojených ovladačů, které ji mají.
func psSetLight(r8, g8, b8 uint8) {
	r, g, b := float32(r8)/255, float32(g8)/255, float32(b8)/255
	gcInit()
	if !gcOK {
		return
	}
	controllers := objc.ID(classGCController).Send(selControllers)
	if controllers == 0 {
		return
	}
	n := objc.Send[uint64](controllers, selCount)
	for i := uint64(0); i < n; i++ {
		controller := controllers.Send(selObjectAtIndex, i)
		if controller == 0 || !objc.Send[bool](controller, selRespondsTo, selLight) {
			continue
		}
		light := controller.Send(selLight)
		if light == 0 {
			continue
		}
		color := objc.ID(classGCColor).Send(selAlloc).Send(selInitWithRGB, r, g, b)
		if color == 0 {
			continue
		}
		light.Send(selSetColor, color)
		color.Send(selRelease)
	}
}
