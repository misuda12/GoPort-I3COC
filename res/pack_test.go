package res

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAPKVersion – verze hry z AndroidManifest.xml.
func TestAPKVersion(t *testing.T) {
	assets, err := Open("/home/claude/apk/inotia3.apk")
	if err != nil {
		t.Skip("APK není k dispozici")
	}
	if v := assets.Version(); v == "" {
		t.Fatal("versionName se nenačetla")
	} else {
		t.Log("APK version", v)
	}
}

// TestLanguageFile – chybějící soubor překladů se vyexportuje (nehotový s podtržítkem), překlad z něj platí,
// chyby a chybějící řádky zůstanou v originále a doplní se na konec; přejmenování bez podtržítka = hotový;
// zmizelý soubor hra pozná (LanguageChanged).
func TestLanguageFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	assets, err := Open("/home/claude/apk/inotia3.apk")
	if err != nil {
		t.Skip(err)
	}
	r, err := Load(assets)
	if err != nil {
		t.Fatal(err)
	}
	orig := r.Text.Get(100)
	if err := r.Text.SetLanguage("en"); err != nil || LanguageFile("en") != "" {
		t.Fatal("angličtina je z APK, soubor se nevytváří")
	}
	// dodaný texts_en.tsv platí; položený vedle programu / APK se přesune do složky nastavení
	drop := t.TempDir()
	os.WriteFile(filepath.Join(drop, "texts_en.tsv"), []byte("key\toriginal\ttranslation\n100\tx\tUpravený\n"), 0o644)
	ImportLanguageFiles(drop)
	if _, err := os.Stat(filepath.Join(drop, "texts_en.tsv")); err == nil || LanguageFile("en") == "" {
		t.Fatal("import souboru vedle APK")
	}
	if r.Text.SetLanguage("en"); r.Text.Get(100) != "Upravený" {
		t.Fatalf("anglický soubor: %q", r.Text.Get(100))
	}
	os.Remove(LanguagePath("en", true))
	if err := r.Text.SetLanguage("cs"); err != nil {
		t.Fatal(err)
	}
	draft := LanguagePath("cs", false)
	b, err := os.ReadFile(draft)
	if err != nil || !strings.Contains(string(b), "\n100\t") || !strings.Contains(string(b), "ui\tBestiary\tBestiary") {
		t.Fatalf("export: %v", err)
	}
	if r.Text.Get(100) != orig || LanguageComplete("cs") || !LanguageComplete("en") {
		t.Fatal("nový překlad: originál, nehotový")
	}
	var out []string
	removed := false
	for _, line := range strings.Split(string(b), "\n") {
		switch {
		case strings.HasPrefix(line, "100\t"):
			line = "100\t" + escTSV(orig) + "\tPřeloženo\\nřádek"
		case strings.HasPrefix(line, "101\t"):
			removed = true
			continue
		case line == "ui\tBestiary\tBestiary":
			line = "ui\tBestiary\tBestiář"
		}
		out = append(out, line)
	}
	out = append(out, "nesmysl bez tabulátoru", "999999\tx\ty")
	os.WriteFile(draft, []byte(strings.Join(out, "\n")), 0o644)
	if !r.Text.LanguageChanged() {
		t.Fatal("úprava souboru nepoznána")
	}
	os.Rename(draft, LanguagePath("cs", true))
	if !LanguageComplete("cs") {
		t.Fatal("soubor bez podtržítka = hotový")
	}
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	if err := r.Text.SetLanguage("cs"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logged.String(), "missing key 101") || !strings.Contains(logged.String(), "line") {
		t.Fatalf("log: %s", logged.String())
	}
	if r.Text.Get(999999) != "y" || r.Text.Get(999998) != "" { // nový klíč jen z překladu, neznámý prázdný
		t.Fatalf("nové klíče: %q %q", r.Text.Get(999999), r.Text.Get(999998))
	}
	if got := r.Text.Get(100); got != "Přeloženo\nřádek" {
		t.Fatalf("překlad 100: %q", got)
	}
	if r.Text.UI("Bestiary") != "Bestiář" || r.Text.UI("Neznámý text") != "Neznámý text" {
		t.Fatal("překlad textu portu")
	}
	b, _ = os.ReadFile(LanguagePath("cs", true))
	if !removed || !strings.Contains(string(b), "\n101\t") {
		t.Fatal("chybějící řádek 101 se nedoplnil")
	}
	if r.Text.LanguageChanged() {
		t.Fatal("doplnění řádků není změna")
	}
	os.Remove(LanguagePath("cs", true))
	if !r.Text.LanguageChanged() {
		t.Fatal("zmizelý soubor nepoznán")
	}
}

// TestHeroNameCzech – skloňování jména hrdiny v češtině a koktání podle prvních dvou písmen jména.
func TestHeroNameCzech(t *testing.T) {
	textTable := &TextTable{lang: "cs", hero: "Verik"}
	textTable.buildReplace()
	for in, want := range map[string]string{
		"Sláva Luciovi!":    "Sláva Verikovi!",
		"S Luciem se znám.": "S Verikem se znám.",
		"Jen Lucia?":        "Jen Verika?",
		"Lu... Lucio?":      "Ve... Verik?",
		"&PLu-Lucio...?":    "&PVe-Verik...?",
		"Lucio, pojď.":      "Verik, pojď.",
	} {
		if got := textTable.replace.Replace(in); got != want {
			t.Errorf("%q → %q, čekáno %q", in, got, want)
		}
	}
	if g, d, i := czechCases("Honza"); g != "Honzy" || d != "Honzovi" || i != "Honzou" {
		t.Errorf("Honza: %s %s %s", g, d, i)
	}
	if g, _, _ := czechCases("René"); g != "René" {
		t.Errorf("René se neskloňuje: %s", g)
	}
}
