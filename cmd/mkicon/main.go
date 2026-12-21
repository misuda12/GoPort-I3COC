// mkicon – ikona aplikace pro sestavení: logo hry (drak a nápis INOTIA z Title.png v APK) na tmavé
// zaoblené desce ve stylu macOS. Ikona z APK (res/drawable-*/icon.png) má jen 96 px a odznak Com2uS Hub,
// zvětšená byla rozmazaná. Vytvoří zdroje pro Windows (.syso vedle main.go, go build je přibalí do .exe)
// a ikonu pro macOS (.icns do Inotia3.app/Contents/Resources).
//
//	go run ./cmd/mkicon [-icns Inotia3.icns] cesta/k/inotia3.apk
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"

	"github.com/tc-hib/winres"
	"golang.org/x/image/draw"

	"inotia3/res"
)

func main() {
	icns := flag.String("icns", "Inotia3.icns", "výstupní ikona pro macOS")
	out := flag.String("syso", filepath.Join("cmd", "inotia3"), "složka pro zdroje Windows (.syso)")
	flag.Parse()
	apk := flag.Arg(0)
	if apk == "" {
		var err error
		if apk, err = res.FindAPK(); err != nil || apk == "" {
			log.Fatal("zadej cestu k APK hry")
		}
	}
	assets, err := res.Open(apk)
	if err != nil {
		log.Fatal(err)
	}
	title, err := assets.Get("Title.png")
	if err != nil {
		log.Fatal(err)
	}
	logo, err := png.Decode(bytes.NewReader(title))
	if err != nil {
		log.Fatal(err)
	}
	master := makeIcon(logo)
	icons := []image.Image{master}

	// Windows: ikona v .syso (16–256 px, zmenšené z ikony 1024 px)
	var winIcons []image.Image
	for _, size := range []int{16, 24, 32, 48, 64, 128, 256} {
		winIcons = append(winIcons, scaled(icons, size))
	}
	icon, err := winres.NewIconFromImages(winIcons)
	if err != nil {
		log.Fatal(err)
	}
	rs := &winres.ResourceSet{}
	if err := rs.SetIcon(winres.Name("APP"), icon); err != nil {
		log.Fatal(err)
	}
	for _, arch := range []struct {
		name string
		arch winres.Arch
	}{{"amd64", winres.ArchAMD64}, {"arm64", winres.ArchARM64}, {"386", winres.ArchI386}} {
		p := filepath.Join(*out, "rsrc_windows_"+arch.name+".syso")
		f, err := os.Create(p)
		if err != nil {
			log.Fatal(err)
		}
		if err := rs.WriteObject(f, arch.arch); err != nil {
			log.Fatal(err)
		}
		f.Close()
		fmt.Println("zapsáno", p)
	}

	// macOS: .icns s PNG záznamy 32, 64, 128, 256 a 512 px
	var body bytes.Buffer
	for _, entry := range []struct {
		kind string
		size int
	}{{"icp5", 32}, {"icp6", 64}, {"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024}} {
		var b bytes.Buffer
		if err := png.Encode(&b, scaled(icons, entry.size)); err != nil {
			log.Fatal(err)
		}
		body.WriteString(entry.kind)
		binary.Write(&body, binary.BigEndian, uint32(b.Len()+8))
		body.Write(b.Bytes())
	}
	var file bytes.Buffer
	file.WriteString("icns")
	binary.Write(&file, binary.BigEndian, uint32(body.Len()+8))
	file.Write(body.Bytes())
	if err := os.WriteFile(*icns, file.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("zapsáno", *icns)
}

// scaled vrátí ikonu velikosti size: přesnou z APK, jinak zmenšenou/zvětšenou nejbližší větší.
func scaled(icons []image.Image, size int) image.Image {
	src := icons[len(icons)-1]
	for _, img := range icons {
		if img.Bounds().Dx() == size {
			return img
		}
		if img.Bounds().Dx() > size {
			src = img
			break
		}
	}
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}

// makeIcon – ikona 1024 × 1024: deska 824 × 824 se zaoblenými rohy (mřížka ikon macOS), tmavý přechod se zlatou
// září uprostřed a zlatým okrajem, na ní logo z Title.png (výřez 300 × 300 vlevo nahoře, oříznutý na neprůhledné
// pixely) zvětšené do 720 × 720.
func makeIcon(title image.Image) image.Image {
	const size, inset, radius = 1024, 100, 185
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	lo, hi := float64(inset), float64(size-inset)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			// vzdálenost od okraje zaobleného obdélníku (záporná uvnitř)
			qx := math.Max(math.Max(lo+radius-px, px-(hi-radius)), 0)
			qy := math.Max(math.Max(lo+radius-py, py-(hi-radius)), 0)
			d := math.Hypot(qx, qy) - radius
			if qx == 0 || qy == 0 {
				d = math.Max(math.Max(lo-px, px-hi), math.Max(lo-py, py-hi))
			}
			a := math.Min(math.Max(0.5-d, 0), 1)
			if a == 0 {
				continue
			}
			t := (py - lo) / (hi - lo)
			r, g, b := 44-30*t, 54-38*t, 66-46*t // přechod shora dolů
			glow := math.Max(0, 1-math.Hypot(px-512, py-480)/420)
			r, g, b = r+70*glow*glow, g+55*glow*glow, b+25*glow*glow
			if d > -10 { // zlatý okraj
				k := math.Min(1, (d+10)/4)
				r, g, b = r+(230-r)*k*0.8, g+(200-g)*k*0.8, b+(120-b)*k*0.8
			}
			out.SetNRGBA(x, y, color.NRGBA{uint8(r), uint8(g), uint8(b), uint8(a * 255)})
		}
	}
	crop := image.Rect(0, 0, 300, 300).Intersect(title.Bounds())
	minX, minY, maxX, maxY := crop.Max.X, crop.Max.Y, crop.Min.X, crop.Min.Y
	for y := crop.Min.Y; y < crop.Max.Y; y++ {
		for x := crop.Min.X; x < crop.Max.X; x++ {
			if _, _, _, a := title.At(x, y).RGBA(); a > 0x2000 {
				minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x+1), max(maxY, y+1)
			}
		}
	}
	src := image.Rect(minX, minY, maxX, maxY)
	k := math.Min(720/float64(src.Dx()), 720/float64(src.Dy()))
	w, h := int(float64(src.Dx())*k), int(float64(src.Dy())*k)
	dst := image.Rect((size-w)/2, (size-h)/2, (size+w)/2, (size+h)/2)
	draw.CatmullRom.Scale(out, dst, title, src, draw.Over, nil)
	return out
}
