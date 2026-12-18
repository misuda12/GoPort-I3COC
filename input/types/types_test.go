package types

import (
	"encoding/binary"
	"testing"
)

// TestGlyphSets – každý druh s ikonami má svou sadu na správném místě a GlyphCount sedí.
func TestGlyphSets(t *testing.T) {
	if GlyphCount != len(glyphDevices)*glyphSetLen {
		t.Fatalf("GlyphCount %d, sad %d", GlyphCount, len(glyphDevices))
	}
	for i, device := range glyphDevices {
		if device.GlyphSet() != i*glyphSetLen {
			t.Errorf("%s: sada %d, má být %d", device.Name(), device.GlyphSet(), i*glyphSetLen)
		}
		img := GlyphRGBA(device.GlyphSet()) // spodní čelní tlačítko musí mít pixely
		empty := true
		for k := 3; k < len(img.Pix); k += 4 {
			empty = empty && img.Pix[k] == 0
		}
		if empty {
			t.Errorf("%s: prázdná ikona", device.Name())
		}
	}
	if (Keyboard{}).IsPad() || (Touch{}).IsPad() || !(PlayStation{}).HasButton(ButtonTouchpad) || (Xbox{Pad{ID: -1}}).HasButton(ButtonTouchpad) {
		t.Fatal("vlastnosti druhů")
	}
}

// TestPlayStationReports – barva a motory na správných místech, přes Bluetooth platné CRC.
func TestPlayStationReports(t *testing.T) {
	state := psState{r: 10, g: 20, b: 30, heavy: 200, soft: 100}
	usb := ds4Report(state, 32)
	if len(usb) != 32 || usb[0] != 0x05 || usb[1] != 0x03 || usb[4] != 100 || usb[5] != 200 || usb[6] != 10 || usb[8] != 30 {
		t.Fatalf("DS4 USB % x", usb[:10])
	}
	bt := ds4Report(state, 78)
	if bt[0] != 0x11 || bt[3] != 0x03 || bt[8] != 10 || bt[10] != 30 || binary.LittleEndian.Uint32(bt[74:]) != psCRC(bt[:74]) {
		t.Fatalf("DS4 BT % x", bt[:12])
	}
	ds := dualSenseReport(state, 48, 0)
	if len(ds) != 48 || ds[0] != 0x02 || ds[2] != 0x04 || ds[3] != 100 || ds[4] != 200 || ds[45] != 10 || ds[47] != 30 {
		t.Fatalf("DualSense USB % x", ds)
	}
	state.lightOut = true
	dsbt := dualSenseReport(state, 78, 5)
	if dsbt[0] != 0x31 || dsbt[1] != 0x50 || dsbt[2] != 0x10 || dsbt[4] != 0x04 || dsbt[3+41] != 0x02 || dsbt[3+44] != 10 ||
		binary.LittleEndian.Uint32(dsbt[74:]) != psCRC(dsbt[:74]) {
		t.Fatalf("DualSense BT % x", dsbt)
	}
}
