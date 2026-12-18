// mkicon – ikona aplikace z původní hry pro sestavení: z APK (res/drawable-*/icon.png) vytvoří
// zdroje pro Windows (.syso vedle main.go, go build je přibalí do .exe) a ikonu pro macOS (.icns
// do Inotia3.app/Contents/Resources).
//
//	go run ./cmd/mkicon [-icns Inotia3.icns] cesta/k/inotia3.apk
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sort"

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
	var icons []image.Image
	for _, b := range assets.AppIcons() {
		if img, err := png.Decode(bytes.NewReader(b)); err == nil {
			icons = append(icons, img)
		}
	}
	if len(icons) == 0 {
		log.Fatal("APK neobsahuje ikonu aplikace")
	}
	sort.Slice(icons, func(i, j int) bool { return icons[i].Bounds().Dx() < icons[j].Bounds().Dx() })
	largest := icons[len(icons)-1]

	// Windows: ikona v .syso (16–256 px; větší velikosti zvětšené z největší ikony v APK)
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
	}{{"icp5", 32}, {"icp6", 64}, {"ic07", 128}, {"ic08", 256}, {"ic09", 512}} {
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
	fmt.Println("zapsáno", *icns, "(největší ikona v APK:", largest.Bounds().Dx(), "px)")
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
