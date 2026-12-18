// Package res čte herní data Inotia 3 přímo z původního APK (nebo z rozbalené složky).
package res

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ulikunitz/xz/lzma"
)

const apkResDir = "assets/common/game_res/"

// Assets zpřístupňuje soubory z game_res (v APK mají příponu .jpg navíc).
type Assets struct {
	zr    io.Closer
	files map[string]*zip.File
	icons []*zip.File // res/drawable-*/icon.png: ikona aplikace v několika velikostech
	mf    *zip.File   // AndroidManifest.xml (verze hry)
	dir   string

	mu    sync.Mutex
	cache map[string][]byte
}

// Open otevře APK soubor nebo složku s rozbalenými daty.
func Open(path string) (*Assets, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	assets := &Assets{cache: map[string][]byte{}}
	if st.IsDir() {
		assets.dir = path
		return assets, nil
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("nelze otevřít APK %s: %w", path, err)
	}
	assets.zr = zr
	if err := assets.index(&zr.Reader); err != nil {
		zr.Close()
		return nil, err
	}
	return assets, nil
}

// OpenBytes otevře APK načtené v paměti (např. přetažené do okna).
func OpenBytes(b []byte) (*Assets, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("soubor není platné APK: %w", err)
	}
	assets := &Assets{cache: map[string][]byte{}}
	if err := assets.index(zr); err != nil {
		return nil, err
	}
	return assets, nil
}

func (assets *Assets) index(zr *zip.Reader) error {
	assets.files = map[string]*zip.File{}
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, apkResDir) {
			n := strings.TrimSuffix(strings.TrimPrefix(f.Name, apkResDir), ".jpg")
			assets.files[n] = f
		}
		if f.Name == "AndroidManifest.xml" {
			assets.mf = f
		}
		if strings.HasPrefix(f.Name, "res/drawable") && strings.HasSuffix(f.Name, "/icon.png") {
			assets.icons = append(assets.icons, f)
		}
	}
	if _, ok := assets.files["game.dat"]; !ok {
		return errors.New("tohle APK neobsahuje data hry Inotia 3")
	}
	return nil
}

// FindAPK hledá APK hry: nejdřív kopii uloženou po přetažení do okna (složka nastavení), pak vedle
// spustitelného souboru, v jeho podsložce "data", uvnitř balíčku .app (Contents/Resources, viz mkapp.sh),
// vedle balíčku .app a v aktuální složce.
func FindAPK() (string, error) {
	p, _, err := FindAPKWhy()
	return p, err
}

// FindAPKWhy – jako FindAPK, navíc vrátí, podle kterého pravidla se APK našlo (pro výpis do konzole).
func FindAPKWhy() (string, string, error) {
	if p := SavedAPKPath(); func() bool { _, err := os.Stat(p); return err == nil }() {
		return p, "kopie uložená při prvním přetažení APK do okna", nil
	}
	type place struct{ dir, why string }
	var places []place
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		places = append(places, place{filepath.Join(d, "..", "Resources"), "uvnitř balíčku .app"}, // Contents/MacOS → Contents/Resources
			place{d, "vedle programu"}, place{filepath.Join(d, "data"), "ve složce data vedle programu"},
			place{filepath.Join(d, "..", "..", ".."), "vedle balíčku .app"}) // Contents/MacOS → složka s .app
	}
	if wd, err := os.Getwd(); err == nil {
		places = append(places, place{wd, "v aktuální složce"}, place{filepath.Join(wd, "data"), "ve složce data v aktuální složce"})
	}
	for _, pl := range places {
		m, _ := filepath.Glob(filepath.Join(pl.dir, "*.apk"))
		for _, p := range m {
			if strings.Contains(strings.ToLower(filepath.Base(p)), "inotia") {
				return p, pl.why, nil
			}
		}
		if len(m) == 1 {
			return m[0], pl.why, nil
		}
		if _, err := os.Stat(filepath.Join(pl.dir, "game_res", "game.dat.jpg")); err == nil {
			return filepath.Join(pl.dir, "game_res"), pl.why + " (rozbalená data)", nil
		}
	}
	return "", "", errors.New("nenašel jsem APK hry Inotia 3 – dej soubor .apk do stejné složky jako hru")
}

func (assets *Assets) Close() {
	if assets.zr != nil {
		assets.zr.Close()
	}
}

// Raw vrátí soubor tak, jak je uložen.
func (assets *Assets) Raw(name string) ([]byte, error) {
	if assets.files != nil {
		f, ok := assets.files[name]
		if !ok {
			return nil, fmt.Errorf("soubor %s v datech není", name)
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(r)
	}
	for _, p := range []string{name + ".jpg", name} {
		if b, err := os.ReadFile(filepath.Join(assets.dir, p)); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("soubor %s v datech není", name)
}

// AppIcons vrátí ikonu aplikace z APK ve všech velikostech (PNG).
func (assets *Assets) AppIcons() [][]byte {
	var out [][]byte
	for _, f := range assets.icons {
		r, err := f.Open()
		if err != nil {
			continue
		}
		if b, err := io.ReadAll(r); err == nil {
			out = append(out, b)
		}
		r.Close()
	}
	return out
}

// Get vrátí rozbalený obsah souboru (LZMA se rozbalí automaticky). Výsledek se cachuje.
func (assets *Assets) Get(name string) ([]byte, error) {
	assets.mu.Lock()
	if b, ok := assets.cache[name]; ok {
		assets.mu.Unlock()
		return b, nil
	}
	assets.mu.Unlock()
	raw, err := assets.Raw(name)
	if err != nil {
		return nil, err
	}
	b, err := Unpack(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	assets.mu.Lock()
	assets.cache[name] = b
	assets.mu.Unlock()
	return b, nil
}

var lzmaProps = []byte{0x5d, 0x00, 0x00, 0x00, 0x01}

// Unpack rozbalí data ve formátu hry: [volitelná hlavička] 01 00 | LZMA props(5) | velikost(4) | 4 bajty navíc | data.
// PNG a OGG vrací beze změny.
func Unpack(b []byte) ([]byte, error) {
	if len(b) >= 4 && (bytes.Equal(b[:4], []byte("\x89PNG")) || bytes.Equal(b[:4], []byte("OggS"))) {
		return b, nil
	}
	lim := 16
	if len(b) < lim {
		lim = len(b)
	}
	i := bytes.Index(b[:lim], lzmaProps)
	if i < 0 {
		return b, nil
	}
	return DecodeLZMA(b[i:])
}

// DecodeLZMA rozbalí LZMA blok začínající bajtem props. Pole velikosti hra ukládá jako 32 bitů
// (dalších 32 bitů obsahuje nesouvisející hodnotu), proto hlavičku přestavíme.
func DecodeLZMA(b []byte) ([]byte, error) {
	if len(b) < 13 {
		return nil, errors.New("LZMA: krátká data")
	}
	size := binary.LittleEndian.Uint32(b[5:9])
	hdr := make([]byte, 13)
	copy(hdr, b[:5])
	binary.LittleEndian.PutUint64(hdr[5:], uint64(size))
	r, err := lzma.NewReader(io.MultiReader(bytes.NewReader(hdr), bytes.NewReader(b[13:])))
	if err != nil {
		return nil, err
	}
	out := make([]byte, size)
	n, err := io.ReadFull(r, out)
	if err != nil && n != int(size) {
		return nil, fmt.Errorf("LZMA: %w (rozbaleno %d z %d)", err, n, size)
	}
	return out, nil
}

// pomocné čtení little-endian
func u16(b []byte, o int) int { return int(binary.LittleEndian.Uint16(b[o:])) }
func s16(b []byte, o int) int { return int(int16(binary.LittleEndian.Uint16(b[o:]))) }
func u24(b []byte, o int) int { return int(b[o]) | int(b[o+1])<<8 | int(b[o+2])<<16 }
func u32(b []byte, o int) int { return int(binary.LittleEndian.Uint32(b[o:])) }

// ConfigDir – složka pro nastavení a uložené hry (např. ~/Library/Application Support/inotia3).
func ConfigDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	d = filepath.Join(d, "inotia3")
	os.MkdirAll(d, 0o755)
	return d
}

// SavedAPKPath – kopie APK, kterou si hra uložila po přetažení do okna.
func SavedAPKPath() string { return filepath.Join(ConfigDir(), "inotia3.apk") }

// RememberAPK uloží kopii APK do složky s nastavením, aby ho hra příště našla sama.
func RememberAPK(b []byte) error {
	return os.WriteFile(filepath.Join(ConfigDir(), "inotia3.apk"), b, 0o644)
}
