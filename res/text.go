package res

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// TextTable je tabulka řetězců (memorytext*.dat): u16 počet, u16 rezerva,
// (počet+1) × u24 absolutní offset, pak řetězce zakončené nulou.
type TextTable struct {
	data     []byte
	offs     []int
	replace  *strings.Replacer // jméno hrdiny v textech
	hero     string            // jméno hrdiny (SetHeroName)
	fixes    bool              // úpravy portu (portTextFixes) – jen hlavní texty
	game     map[int]string    // překlad textů hry podle čísla (texts_<jazyk>.tsv)
	ui       map[string]string // překlad textů portu podle anglického originálu
	langPath string            // načtený soubor překladů (LanguageChanged)
	langTime time.Time
	lang     string // kód načteného jazyka
}

// HeroName je jméno hrdiny v původních textech.
const HeroName = "Lucio"

// SetHeroName nahradí ve všech textech jméno hrdiny (Lucio) jménem name.
func (textTable *TextTable) SetHeroName(name string) {
	textTable.hero = name
	textTable.buildReplace()
}

// buildReplace – náhrady jména hrdiny podle jména a jazyka: koktání („Lu... Lucio“, „Lu-Lucio“) začne prvními
// dvěma písmeny nového jména, v češtině se jméno skloňuje (Lucia, Luciovi, Luciem → tvary nového jména).
func (textTable *TextTable) buildReplace() {
	name := textTable.hero
	if name == "" || name == HeroName {
		textTable.replace = nil
		return
	}
	r := []rune(name)
	stutter := string(r[:min(2, len(r))])
	pairs := []string{"Lu... " + HeroName, stutter + "... " + name, "Lu-" + HeroName, stutter + "-" + name}
	if textTable.lang == "cs" {
		gen, dat, ins := czechCases(name)
		pairs = append(pairs, HeroName+"vi", dat, "Luciem", ins, "Lucia", gen) // Luciovi, Luciem, Lucia
	}
	textTable.replace = strings.NewReplacer(append(pairs, HeroName, name)...)
}

// czechCases – 2., 3. a 7. pád mužského jména (vzory pán / předseda; Lucio jako Lucia, Luciovi, Luciem).
// Jména končící na jinou samohlásku (René, Jiří, Toby) se neskloňují.
func czechCases(name string) (gen, dat, ins string) {
	r := []rune(name)
	last := strings.ToLower(string(r[len(r)-1]))
	stem := string(r[:len(r)-1])
	switch {
	case last == "o":
		return stem + "a", stem + "ovi", stem + "em"
	case last == "a":
		return stem + "y", stem + "ovi", stem + "ou"
	case strings.Contains("eiyouáéíóúůýě", last):
		return name, name, name
	}
	return name + "a", name + "ovi", name + "em"
}

func ParseTextTable(b []byte) (*TextTable, error) {
	if len(b) < 4 {
		return nil, fmt.Errorf("textová tabulka je příliš krátká")
	}
	n := u16(b, 0)
	if 4+3*(n+1) > len(b) {
		return nil, fmt.Errorf("textová tabulka: neplatný počet %d", n)
	}
	textTable := &TextTable{data: b, offs: make([]int, n+1)}
	for i := 0; i <= n; i++ {
		textTable.offs[i] = u24(b, 4+3*i)
	}
	return textTable, nil
}

func (textTable *TextTable) Len() int { return len(textTable.offs) - 1 }

// Get vrátí řetězec i (bez koncové nuly); mimo rozsah vrací "".
// Překlad má přednost; klíč za koncem tabulky hry (nový text) bez překladu vrací "".
func (textTable *TextTable) Get(i int) string {
	if textTable == nil || i < 0 {
		return ""
	}
	out, ok := textTable.game[i]
	if !ok {
		if i >= textTable.Len() {
			return ""
		}
		out = textTable.fix(i, textTable.raw(i))
	}
	if textTable.replace != nil {
		return textTable.replace.Replace(out)
	}
	return out
}

// Úpravy textů portu: Recipe Book a tašky jako předměty nejsou (recepty se učí použitím receptu z inventáře,
// batoh má rovnou 64 míst), takže je texty úkolů a tipy nezmiňují.
var portTextFixes = map[int][][2]string{
	16255: {
		{"I've given you a $ARecipe Book$B, $ARecipe", "I've given you $ARecipe"},
		{"$Aset$B the recipe to the Recipe Book, select", "$Alearn$B the recipe by using it, select"},
	},
	16674: {{"register $ARecipe (Tutorial Chaos)$B to the $ARecipe Book$B,", "learn $ARecipe (Tutorial Chaos)$B,"}},
	16675: {{"$ARegister$B this $ARecipe (Tutorial Chaos)$B to the $ARecipe Book$B,", "$ALearn$B this $ARecipe (Tutorial Chaos)$B,"}},
	16678: {{"register $ARecipe (Tutorial Epic Chaos)$B to the $ARecipe Book$B again,", "learn $ARecipe (Tutorial Epic Chaos)$B again,"}},
	17857: {{"set a recipe to the Recipe Book before", "learn a recipe (use it from your inventory) before"}},
}

// fix – úpravy portu pro text i (jen hlavní tabulka textů).
func (textTable *TextTable) fix(i int, s string) string {
	if !textTable.fixes {
		return s
	}
	for _, r := range portTextFixes[i] {
		s = strings.Replace(s, r[0], r[1], 1)
	}
	return s
}

//go:generate go run ../cmd/genui ..

// Languages – kódy jazyků s vlastním souborem překladů (první = původní angličtina).
var Languages = []string{"en", "cs"}

// LanguagePath – soubor překladů vedle settings.json: tabulka TSV (UTF-8) se sloupci klíč, originál, překlad.
// Klíč je číslo textu hry, nebo „ui“ pro texty portu (ty se hledají podle originálu). Nehotový překlad má
// podtržítko před jménem (_texts_cs.tsv), po přejmenování na texts_cs.tsv se jazyk nabídne. done = hotový.
func LanguagePath(code string, done bool) string {
	name := "texts_" + code + ".tsv"
	if !done {
		name = "_" + name
	}
	return filepath.Join(ConfigDir(), name)
}

// LanguageFile – existující soubor překladů jazyka (hotový má přednost), "" = žádný. Angličtina jen hotový.
func LanguageFile(code string) string {
	if code == Languages[0] {
		if _, err := os.Stat(LanguagePath(code, true)); err == nil {
			return LanguagePath(code, true)
		}
		return ""
	}
	for _, done := range []bool{true, false} {
		if _, err := os.Stat(LanguagePath(code, done)); err == nil {
			return LanguagePath(code, done)
		}
	}
	return ""
}

// LanguageComplete – jazyk má hotový překlad (soubor bez podtržítka); angličtina vždy.
func LanguageComplete(code string) bool {
	if code == Languages[0] {
		return true
	}
	_, err := os.Stat(LanguagePath(code, true))
	return err == nil
}

func escTSV(s string) string {
	return strings.NewReplacer("\\", "\\\\", "\t", "\\t", "\n", "\\n", "\r", "\\r").Replace(s)
}

func unescTSV(s string) string {
	return strings.NewReplacer("\\\\", "\\", "\\t", "\t", "\\n", "\n", "\\r", "\r").Replace(s)
}

// languageRows – řádky souboru překladů s původními texty (číslo textu nebo −1 pro texty portu).
func (textTable *TextTable) languageRows(skipGame map[int]bool, skipUI map[string]bool) []string {
	saved := textTable.game
	textTable.game = nil // originál bez překladu
	defer func() { textTable.game = saved }()
	var rows []string
	for i := 0; i < textTable.Len(); i++ {
		if orig := textTable.fix(i, textTable.raw(i)); orig != "" && !skipGame[i] {
			rows = append(rows, strconv.Itoa(i)+"\t"+escTSV(orig)+"\t"+escTSV(orig))
		}
	}
	for _, orig := range UIStrings {
		if !skipUI[orig] {
			rows = append(rows, "ui\t"+escTSV(orig)+"\t"+escTSV(orig))
		}
	}
	return rows
}

func (textTable *TextTable) raw(i int) string {
	a, b := textTable.offs[i], textTable.offs[i+1]
	if a < 0 || b > len(textTable.data) || a > b {
		return ""
	}
	return strings.TrimRight(string(textTable.data[a:b]), "\x00")
}

// ImportLanguageFiles – soubory překladů (texts_<kód>.tsv, _texts_<kód>.tsv) položené vedle programu, vedle
// balíčku .app, v aktuální složce nebo vedle APK (extra) se přesunou do složky nastavení; nahradí tamní soubor
// téhož jazyka (hotový i nehotový).
func ImportLanguageFiles(extra ...string) {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		dirs = append(dirs, d, filepath.Join(d, "..", "..", ".."))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	dirs = append(dirs, extra...)
	cfg, _ := filepath.Abs(ConfigDir())
	for _, dir := range dirs {
		if abs, err := filepath.Abs(dir); err != nil || abs == cfg {
			continue
		}
		for _, code := range Languages {
			for _, done := range []bool{true, false} {
				src := filepath.Join(dir, filepath.Base(LanguagePath(code, done)))
				if _, err := os.Stat(src); err != nil {
					continue
				}
				os.Remove(LanguagePath(code, true))
				os.Remove(LanguagePath(code, false))
				dst := LanguagePath(code, done)
				if err := os.Rename(src, dst); err != nil { // jiný disk: kopie a smazání
					b, err := os.ReadFile(src)
					if err == nil {
						err = os.WriteFile(dst, b, 0o644)
					}
					if err != nil {
						log.Printf("error: translation import %s: %v", src, err)
						continue
					}
					os.Remove(src)
				}
				log.Printf("Translation imported: %s", dst)
			}
		}
	}
}

// SetLanguage načte překlady jazyka code. Angličtina je z APK; soubor texts_en.tsv se nevytváří, ale když
// ho hráč dodá, jeho texty platí (úpravy anglických názvů a textů).
// Chybějící soubor se vyexportuje z originálu (překlad = originál, nehotový s podtržítkem), chybějící řádky
// se doplní na konec. Co chybí nebo nejde přečíst, zůstane v originále a zapíše se do logu (klíč / řádek).
// Číselné klíče za koncem tabulky hry jsou nové texty (do budoucna) – platí jen z překladu.
func (textTable *TextTable) SetLanguage(code string) error {
	defer textTable.buildReplace() // skloňování jména hrdiny podle jazyka
	textTable.game, textTable.ui, textTable.langPath, textTable.lang = map[int]string{}, map[string]string{}, "", code
	path := LanguageFile(code)
	if path == "" && code == Languages[0] {
		return nil
	}
	if path == "" {
		path = LanguagePath(code, false)
		os.MkdirAll(filepath.Dir(path), 0o755)
		rows := append([]string{"\ufeffkey\toriginal\ttranslation"}, textTable.languageRows(nil, nil)...)
		err := os.WriteFile(path, []byte(strings.Join(rows, "\n")+"\n"), 0o644)
		textTable.watch(path)
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		log.Printf("error: translation %s: %v", code, err)
		return err
	}
	seenGame, seenUI := map[int]bool{}, map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSuffix(strings.TrimPrefix(sc.Text(), "\ufeff"), "\r")
		if text == "" || line == 1 && strings.HasPrefix(text, "key\t") {
			continue
		}
		cols := strings.Split(text, "\t")
		if len(cols) < 3 {
			log.Printf("error: translation %s: line %d: expected key, original, translation: %q", code, line, text)
			continue
		}
		tr := unescTSV(cols[2])
		if cols[0] == "ui" {
			orig := unescTSV(cols[1])
			seenUI[orig] = true
			if tr == "" {
				log.Printf("error: translation %s: ui key %q has no translation", code, orig)
			} else if tr != orig {
				textTable.ui[orig] = tr
			}
			continue
		}
		id, err := strconv.Atoi(cols[0])
		if err != nil || id < 0 {
			log.Printf("error: translation %s: line %d: bad key %q", code, line, cols[0])
			continue
		}
		seenGame[id] = true
		if tr == "" {
			log.Printf("error: translation %s: key %d has no translation", code, id)
			continue
		}
		textTable.game[id] = tr
	}
	f.Close()
	if err := sc.Err(); err != nil {
		log.Printf("error: translation %s: %v", code, err)
	}
	if missing := textTable.languageRows(seenGame, seenUI); len(missing) > 0 {
		for _, row := range missing {
			if cols := strings.SplitN(row, "\t", 3); cols[0] == "ui" {
				log.Printf("error: translation %s: missing ui key %q (added to the file)", code, unescTSV(cols[1]))
			} else {
				log.Printf("error: translation %s: missing key %s (added to the file)", code, cols[0])
			}
		}
		if f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			f.WriteString("\n" + strings.Join(missing, "\n") + "\n") // soubor nemusí končit novým řádkem
			f.Close()
		}
	}
	textTable.watch(path)
	return sc.Err()
}

func (textTable *TextTable) watch(path string) {
	textTable.langPath, textTable.langTime = path, time.Time{}
	if st, err := os.Stat(path); err == nil {
		textTable.langTime = st.ModTime()
	}
}

// LanguageChanged – načtený soubor překladů zmizel, byl přejmenován nebo upraven (hra ho pak načte znovu;
// bez souboru platí texty z APK).
func (textTable *TextTable) LanguageChanged() bool {
	if textTable == nil || textTable.langPath == "" {
		return false
	}
	st, err := os.Stat(textTable.langPath)
	return err != nil || !st.ModTime().Equal(textTable.langTime)
}

// Lang – kód jazyka textů ("" nebo "en" = angličtina).
func (textTable *TextTable) Lang() string { return textTable.lang }

// UI vrátí překlad textu portu (podle anglického originálu); bez překladu původní text.
func (textTable *TextTable) UI(s string) string {
	if textTable == nil || len(textTable.ui) == 0 {
		return s
	}
	if tr, ok := textTable.ui[s]; ok {
		return tr
	}
	return s
}

// Kód vygenerovaný z libgame.so (IMGSYS_GetLoc, tabulka g_51ff58). Needitovat ručně.

// UIImages – obrázky rozhraní v pořadí gImgUI (IMGSYS_UnitLoad).
var UIImages = []string{"UI.png", "UI2.png", "UI1.png", "skillicon.png", "Item1.png", "Item2.png", "Quest.png", "Title.png", "MainMenu.png", "Help.png", "Option.png", "Hub.png", "TermsOfUse.png", "ADShop.png", "ad.png", "MainMenu_addbtn.png", "UI_BUT_RightCancel.png", "UI_BUT_Probability.png"}

// UIPiece – výřez z obrázku rozhraní: zdroj (X, Y, W, H) a posun při kreslení (OX, OY).
type UIPiece struct{ X, Y, W, H, OX, OY int }

// UIPieces[obrázek][výřez]
var UIPieces = [][]UIPiece{
	{
		{340, 118, 45, 45, 0, 0},
		{388, 118, 41, 34, 0, 0},
		{245, 2, 111, 111, 0, 0},
		{434, 104, 76, 76, 0, 0},
		{359, 2, 49, 49, 0, 0},
		{140, 2, 66, 45, 0, 0},
		{2, 59, 116, 116, -2, -2},
		{411, 2, 99, 99, -12, -11},
		{285, 118, 52, 53, -3, -4},
		{2, 2, 66, 45, 0, 0},
		{201, 183, 88, 83, 11, -23},
		{377, 183, 83, 87, 52, 12},
		{292, 183, 82, 87, -24, 12},
		{201, 269, 88, 83, 11, 52},
		{121, 53, 121, 122, 0, 0},
		{2, 178, 194, 194, 0, 0},
		{71, 2, 66, 45, 0, 0},
		{359, 54, 45, 46, 0, 0},
		{72, 465, 67, 44, 0, 0},
		{2, 375, 67, 44, 0, 0},
		{282, 465, 67, 44, 0, 0},
		{2, 375, 67, 44, 0, 0},
		{282, 465, 67, 44, 0, 0},
		{142, 465, 67, 44, 0, 0},
		{142, 465, 67, 44, 0, 0},
		{142, 465, 67, 44, 0, 0},
		{142, 465, 67, 44, 0, 0},
		{142, 420, 67, 44, 0, 0},
		{142, 420, 67, 44, 0, 0},
		{142, 420, 67, 44, 0, 0},
		{292, 308, 67, 44, 0, 0},
		{362, 308, 67, 44, 0, 0},
		{292, 308, 67, 44, 0, 0},
		{362, 308, 67, 44, 0, 0},
		{212, 465, 67, 44, 0, 0},
		{72, 375, 67, 44, 0, 0},
		{142, 375, 67, 44, 0, 0},
		{142, 375, 67, 44, 0, 0},
		{2, 465, 67, 44, 0, 0},
		{212, 420, 67, 44, 0, 0},
		{142, 465, 67, 44, 0, 0},
		{248, 150, 29, 29, 0, 0},
		{248, 118, 29, 29, 0, 0},
		{472, 309, 38, 36, 0, 0},
		{472, 270, 38, 36, 0, 0},
		{409, 473, 38, 36, 0, 0},
		{368, 473, 38, 36, 0, 0},
		{2, 420, 67, 44, 0, 0},
		{72, 420, 67, 44, 0, 0},
		{402, 425, 45, 45, 0, 0},
		{470, 184, 40, 40, 0, 0},
		{470, 227, 40, 40, 0, 0},
		{450, 448, 60, 61, -10, -11},
		{450, 384, 60, 61, -10, -11},
		{414, 162, 17, 18, 0, 0},
		{281, 356, 6, 14, 0, 0},
		{201, 356, 5, 14, 0, 0},
		{209, 356, 6, 14, 0, 0},
		{218, 356, 6, 14, 0, 0},
		{227, 356, 6, 14, 0, 0},
		{236, 356, 6, 14, 0, 0},
		{245, 356, 6, 14, 0, 0},
		{254, 356, 6, 14, 0, 0},
		{263, 356, 6, 14, 0, 0},
		{272, 356, 6, 14, 0, 0},
		{475, 358, 7, 12, 0, 0},
		{386, 358, 6, 12, 0, 0},
		{395, 358, 7, 12, 0, 0},
		{405, 358, 7, 12, 0, 0},
		{415, 358, 7, 12, 0, 0},
		{425, 358, 7, 12, 0, 0},
		{435, 358, 7, 12, 0, 0},
		{445, 358, 7, 12, 0, 0},
		{455, 358, 7, 12, 0, 0},
		{465, 358, 7, 12, 0, 0},
		{290, 361, 10, 9, 0, 0},
		{303, 358, 80, 5, 0, 0},
		{303, 365, 80, 5, 0, 0},
		{80, 50, 3, 5, 0, 0},
		{409, 408, 38, 14, 0, 0},
		{334, 417, 41, 34, 0, 0},
	},
	{
		{2, 2, 97, 240, 0, 0},
		{102, 2, 39, 36, 0, 0},
		{144, 2, 39, 36, 0, 0},
		{102, 41, 48, 46, -5, -5},
		{2, 245, 39, 39, 0, 0},
		{2, 329, 39, 39, 0, 0},
		{2, 287, 39, 39, 0, 0},
		{2, 371, 39, 39, 0, 0},
		{44, 409, 39, 39, 0, 0},
		{131, 240, 7, 8, 0, 0},
		{2, 287, 25, 39, 0, 0},
		{44, 245, 39, 39, 0, 0},
		{124, 245, 37, 34, 0, 0},
		{84, 245, 37, 34, 0, 0},
		{186, 2, 89, 15, 0, 0},
		{278, 2, 94, 15, 0, 0},
		{375, 2, 55, 15, 0, 0},
		{102, 90, 39, 15, 0, 0},
		{100, 190, 146, 25, 0, 0},
		{102, 108, 132, 79, 0, 0},
		{186, 20, 102, 26, 0, 0},
		{396, 20, 102, 26, 0, 0},
		{186, 49, 102, 26, 0, 0},
		{291, 20, 102, 26, 0, 0},
		{396, 49, 102, 26, 0, 0},
		{291, 49, 102, 26, 0, 0},
		{100, 218, 164, 19, 0, 0},
		{153, 78, 152, 27, 0, 0},
		{370, 153, 42, 40, 0, 0},
		{325, 153, 42, 40, 0, 0},
		{415, 153, 42, 40, 0, 0},
		{220, 403, 42, 40, 0, 0},
		{237, 163, 19, 23, 0, 0},
		{281, 163, 19, 23, 0, 0},
		{259, 163, 19, 23, 0, 0},
		{303, 163, 19, 23, 0, 0},
		{44, 287, 63, 42, 0, 0},
		{44, 332, 63, 42, 0, 0},
		{308, 78, 144, 28, 0, 0},
		{306, 206, 154, 36, 0, 0},
		{3, 368, 170, 16, 0, 0},
		{3, 389, 170, 16, 0, 0},
		{3, 410, 170, 16, 0, 0},
		{3, 431, 170, 16, 0, 0},
		{237, 109, 204, 40, 0, 0},
		{2, 451, 106, 26, 0, 0},
		{111, 451, 102, 26, 0, 0},
		{2, 480, 106, 26, 0, 0},
		{111, 480, 102, 26, 0, 0},
		{185, 243, 87, 84, 0, 0},
		{277, 243, 87, 84, 0, 0},
		{369, 243, 87, 84, 0, 0},
		{461, 79, 48, 320, 0, 0},
		{265, 403, 245, 107, 0, 0},
		{166, 372, 24, 33, 0, 0},
		{110, 332, 24, 33, 0, 0},
		{273, 372, 59, 28, 0, 0},
		{397, 372, 59, 28, 0, 0},
		{211, 372, 59, 28, 0, 0},
		{335, 372, 59, 28, 0, 0},
		{217, 451, 45, 28, 0, 0},
		{217, 482, 45, 28, 0, 0},
		{44, 377, 58, 30, 0, 0},
		{105, 377, 58, 30, 0, 0},
		{247, 187, 58, 30, 0, 0},
		{237, 152, 40, 6, 0, 0},
		{433, 1, 75, 16, 0, 0},
		{153, 41, 23, 24, 18, -2},
	},
	{
		{2, 51, 240, 99, 0, 0},
		{2, 153, 385, 240, 0, 0},
		{2, 396, 245, 100, 0, 0},
		{314, 2, 67, 85, 0, 0},
		{2, 499, 185, 6, 0, 0},
		{246, 96, 48, 20, 0, 0},
		{297, 96, 39, 20, 0, 0},
		{339, 96, 37, 20, 0, 0},
		{246, 119, 43, 20, 0, 0},
		{292, 119, 42, 20, 0, 0},
		{337, 119, 54, 20, 0, 0},
		{245, 2, 66, 66, -33, -33},
		{250, 506, 183, 4, 0, 0},
		{250, 499, 183, 4, 0, 0},
		{250, 492, 183, 4, 0, 0},
		{436, 492, 2, 4, 0, 0},
		{101, 2, 37, 34, 0, 0},
		{394, 2, 32, 32, 0, 0},
		{429, 2, 32, 32, 0, 0},
		{394, 37, 32, 32, 0, 0},
		{429, 37, 32, 32, 0, 0},
		{394, 72, 32, 32, 0, 0},
		{429, 72, 32, 32, 0, 0},
		{394, 107, 32, 32, 0, 0},
		{429, 107, 32, 32, 0, 0},
		{2, 2, 30, 30, 0, 0},
		{35, 2, 30, 30, 0, 0},
		{68, 2, 30, 30, 0, 0},
		{143, 2, 9, 9, 0, 0},
		{155, 2, 9, 9, 0, 0},
		{143, 14, 9, 9, 0, 0},
		{155, 14, 9, 9, 0, 0},
		{143, 26, 9, 15, 0, 0},
		{155, 26, 9, 15, 0, 0},
		{2, 35, 19, 13, 0, 0},
		{24, 35, 3, 3, 0, 0},
		{30, 35, 3, 3, 0, 0},
		{24, 41, 3, 3, 0, 0},
		{30, 41, 3, 3, 0, 0},
		{464, 2, 37, 34, 0, 0},
		{464, 39, 43, 40, 0, 0},
		{464, 106, 15, 15, 0, 0},
		{482, 106, 15, 15, 0, 0},
		{464, 124, 15, 15, 0, 0},
		{482, 124, 15, 15, 0, 0},
		{441, 153, 15, 280, 0, 0},
		{250, 396, 180, 15, 0, 0},
		{459, 151, 35, 28, 0, 0},
		{459, 182, 35, 28, 0, 0},
		{459, 213, 35, 28, 0, 0},
		{459, 213, 35, 28, 0, 0},
		{459, 276, 30, 37, 0, 0},
		{459, 276, 30, 37, 0, 0},
		{460, 356, 30, 37, 0, 0},
		{459, 396, 30, 37, 0, 0},
		{192, 2, 7, 7, 0, 0},
		{225, 2, 7, 7, 0, 0},
		{192, 26, 7, 7, 0, 0},
		{225, 26, 7, 7, 0, 0},
		{212, 26, 10, 14, 0, 0},
		{246, 142, 264, 7, 0, 0},
		{390, 153, 47, 231, 0, 0},
		{250, 437, 251, 49, 0, 0},
		{246, 73, 64, 20, 0, 0},
	},
	{
		{490, 75, 10, 13, -5, -7},
		{491, 91, 7, 9, -2, -8},
		{488, 1, 12, 18, -6, -9},
		{488, 20, 14, 18, -7, -9},
		{488, 39, 14, 18, -7, -9},
		{488, 58, 16, 16, -8, -8},
		{45, 480, 8, 19, 0, 0},
		{58, 479, 8, 19, 0, 0},
	},
	{},
	{},
	{
		{1, 1, 413, 322, -206, -161},
		{1, 500, 482, 11, -241, -6},
		{418, 3, 11, 6, 0, 0},
		{418, 14, 11, 184, 0, 0},
		{418, 203, 11, 6, 0, 0},
		{434, 3, 11, 6, 0, 0},
		{434, 14, 11, 184, 0, 0},
		{434, 203, 11, 6, 0, 0},
		{450, 3, 11, 6, 0, 0},
		{450, 14, 11, 184, 0, 0},
		{450, 203, 11, 6, 0, 0},
		{466, 3, 11, 6, 0, 0},
		{466, 14, 11, 184, 0, 0},
		{466, 203, 11, 6, 0, 0},
		{2, 168, 168, 233, 41, 26},
		{173, 168, 332, 266, -166, -133},
		{2, 404, 144, 28, 0, 0},
		{2, 438, 52, 22, 0, 0},
		{57, 438, 52, 22, 0, 0},
		{2, 435, 73, 28, 0, 0},
		{432, 137, 73, 28, 0, 0},
		{78, 435, 73, 28, 0, 0},
		{209, 438, 73, 28, 0, 0},
		{285, 438, 73, 28, 0, 0},
		{361, 438, 73, 28, 0, 0},
		{437, 438, 73, 28, 0, 0},
		{209, 469, 73, 41, 0, 0},
		{285, 469, 73, 41, 0, 0},
		{361, 469, 73, 41, 0, 0},
		{437, 469, 73, 41, 0, 0},
		{112, 438, 94, 22, 0, 0},
		{149, 404, 10, 11, 0, 0},
		{149, 418, 10, 11, 0, 0},
		{162, 437, 44, 14, 0, 0},
		{2, 507, 260, 3, 0, 0},
		{148, 332, 310, 37, 0, 0},
		{2, 466, 147, 31, 0, 0},
		{417, 217, 76, 44, 0, 0},
		{433, 466, 76, 31, 0, 0},
		{2, 413, 208, 34, 0, 0},
		{2, 387, 236, 37, 0, 0},
		{340, 445, 10, 11, 0, 0},
		{474, 414, 10, 11, 0, 0},
		{486, 500, 10, 11, 0, 0},
		{269, 429, 12, 12, 0, 0},
		{286, 429, 12, 12, 0, 0},
		{269, 446, 12, 12, 0, 0},
		{286, 446, 12, 12, 0, 0},
		{186, 427, 42, 43, 0, 0},
		{141, 427, 42, 43, 0, 0},
		{353, 428, 34, 22, 0, 0},
		{302, 445, 34, 16, 0, 0},
		{268, 387, 18, 19, 0, 0},
		{352, 387, 18, 19, 0, 0},
		{289, 387, 18, 19, 0, 0},
		{373, 387, 18, 19, 0, 0},
		{310, 387, 18, 19, 0, 0},
		{394, 387, 18, 19, 0, 0},
		{331, 387, 18, 19, 0, 0},
		{415, 387, 18, 19, 0, 0},
		{390, 428, 25, 29, 0, 0},
		{418, 428, 25, 29, 0, 0},
		{446, 428, 25, 29, 0, 0},
		{474, 428, 25, 29, 0, 0},
		{268, 409, 201, 8, 0, 0},
		{268, 420, 203, 5, 0, 0},
		{268, 467, 162, 6, 0, 0},
		{268, 478, 162, 7, 0, 0},
		{268, 490, 162, 6, 0, 0},
		{1, 356, 81, 28, 0, 0},
		{85, 356, 81, 28, 0, 0},
		{169, 356, 81, 28, 0, 0},
		{253, 356, 81, 28, 0, 0},
		{143, 326, 29, 27, 0, 0},
		{175, 326, 29, 27, 0, 0},
		{1, 326, 35, 27, 0, 0},
		{39, 326, 35, 27, 0, 0},
		{77, 326, 30, 27, 0, 0},
		{110, 326, 30, 27, 0, 0},
		{417, 295, 81, 28, 0, 0},
		{417, 264, 81, 28, 0, 0},
		{337, 326, 129, 27, 0, 0},
		{337, 356, 129, 27, 0, 0},
		{207, 326, 129, 27, 0, 0},
		{1, 446, 67, 18, 0, 0},
		{71, 446, 67, 18, 0, 0},
		{1, 467, 48, 18, 0, 0},
		{71, 462, 67, 18, 0, 0},
		{302, 428, 14, 14, 0, 0},
		{319, 428, 14, 14, 0, 0},
		{336, 428, 14, 14, 0, 0},
		{471, 326, 33, 17, 0, 0},
		{471, 347, 32, 17, 0, 0},
		{448, 428, 59, 17, 0, 0},
		{436, 387, 70, 17, 0, 0},
		{2, 427, 127, 17, 0, 0},
		{54, 467, 102, 28, 0, 0},
		{159, 467, 102, 28, 0, 0},
	},
	{
		{1, 2, 304, 305, -152, 0},
		{308, 2, 201, 187, -100, -100},
		{306, 308, 202, 202, -101, -101},
		{149, 476, 147, 28, 0, 0},
		{1, 476, 135, 28, 0, 0},
		{1, 310, 288, 80, 0, 0},
		{1, 393, 288, 80, 0, 0},
		{308, 206, 76, 76, -38, -38},
		{387, 235, 84, 32, 0, 0},
		{387, 270, 84, 32, 0, 0},
		{141, 476, 5, 28, 0, 0},
		{352, 190, 157, 12, 0, 0},
		{388, 206, 5, 12, 0, 0},
		{400, 206, 5, 12, 0, 0},
		{412, 206, 5, 12, 0, 0},
		{424, 206, 5, 12, 0, 0},
		{436, 206, 5, 12, 0, 0},
		{448, 206, 5, 12, 0, 0},
		{460, 206, 5, 12, 0, 0},
		{472, 206, 5, 12, 0, 0},
		{484, 206, 5, 12, 0, 0},
		{496, 206, 5, 12, 0, 0},
		{508, 206, 3, 12, 0, 0},
	},
	{
		{2, 2, 480, 320, 0, 0},
		{2, 325, 233, 51, 0, 0},
		{2, 379, 233, 51, 0, 0},
		{2, 433, 85, 17, 0, 0},
		{2, 453, 85, 17, 0, 0},
		{90, 433, 88, 17, 0, 0},
		{90, 453, 88, 17, 0, 0},
		{181, 433, 90, 17, 0, 0},
		{181, 453, 90, 17, 0, 0},
		{274, 433, 72, 17, 0, 0},
		{274, 453, 72, 17, 0, 0},
		{349, 433, 67, 17, 0, 0},
		{349, 453, 67, 17, 0, 0},
		{419, 445, 69, 25, 0, 0},
		{419, 419, 69, 25, 0, 0},
		{440, 358, 69, 25, 0, 0},
		{2, 474, 480, 19, 0, 0},
		{374, 325, 135, 32, 0, 0},
		{374, 360, 38, 23, 0, 0},
		{238, 325, 56, 56, 0, 0},
		{297, 325, 56, 56, 0, 0},
		{238, 325, 65, 45, 0, 0},
		{306, 325, 65, 45, 0, 0},
		{238, 373, 65, 45, 0, 0},
		{306, 373, 65, 45, 0, 0},
	},
	{
		{2, 2, 260, 171, 0, 0},
		{265, 91, 48, 79, 0, 0},
		{316, 128, 38, 36, 0, 0},
		{410, 2, 83, 84, 0, 0},
		{357, 91, 55, 56, 0, 0},
		{265, 2, 142, 86, 0, 0},
		{316, 91, 37, 34, 0, 0},
		{2, 274, 93, 65, 0, 0},
		{98, 274, 93, 65, 0, 0},
		{2, 225, 325, 46, 0, 0},
		{2, 176, 325, 46, 0, 0},
		{194, 310, 137, 201, 0, 0},
		{194, 275, 101, 29, 0, 0},
		{334, 191, 101, 29, 0, 0},
		{2, 363, 189, 30, 0, 0},
		{2, 429, 189, 30, 0, 0},
		{2, 396, 189, 30, 0, 0},
		{2, 462, 189, 30, 0, 0},
		{407, 206, 102, 98, 0, 0},
		{369, 223, 32, 32, -16, -16},
		{334, 223, 32, 32, -16, -16},
		{124, 342, 10, 18, 0, 0},
		{2, 342, 8, 18, 0, 0},
		{13, 342, 11, 18, 0, 0},
		{27, 342, 10, 18, 0, 0},
		{40, 342, 11, 18, 0, 0},
		{54, 342, 11, 18, 0, 0},
		{68, 342, 11, 18, 0, 0},
		{82, 342, 11, 18, 0, 0},
		{96, 342, 11, 18, 0, 0},
		{110, 342, 11, 18, 0, 0},
		{137, 342, 12, 18, 0, 0},
		{91, 429, 7, 15, 0, 0},
		{2, 429, 6, 15, 0, 0},
		{11, 429, 7, 15, 0, 0},
		{21, 429, 7, 15, 0, 0},
		{31, 429, 7, 15, 0, 0},
		{41, 429, 7, 15, 0, 0},
		{51, 429, 8, 15, 0, 0},
		{62, 429, 7, 15, 0, 0},
		{72, 429, 7, 15, 0, 0},
		{82, 429, 6, 15, 0, 0},
		{101, 429, 7, 15, 0, 0},
		{111, 429, 2, 15, 0, 0},
	},
	{
		{265, 110, 245, 199, 0, 0},
		{265, 56, 245, 51, 0, 0},
		{265, 2, 245, 51, 0, 0},
		{111, 221, 91, 22, 19, 12},
		{111, 196, 91, 22, 19, 12},
		{205, 221, 54, 21, 154, 13},
		{205, 196, 54, 21, 154, 13},
		{46, 1, 42, 40, 0, 0},
		{1, 1, 42, 40, 0, 0},
		{91, 1, 30, 37, 0, 0},
		{124, 1, 30, 37, 0, 0},
		{157, 1, 30, 37, 0, 0},
		{190, 1, 30, 37, 0, 0},
		{1, 299, 50, 22, 0, 0},
		{54, 299, 47, 22, 0, 0},
		{104, 299, 78, 22, 0, 0},
		{1, 324, 58, 29, 0, 0},
		{263, 324, 89, 29, 0, 0},
		{356, 324, 88, 29, 0, 0},
		{113, 324, 61, 29, 0, 0},
		{1, 356, 83, 29, 0, 0},
		{177, 324, 79, 29, 0, 0},
		{87, 356, 39, 27, 0, 0},
		{129, 356, 39, 27, 0, 0},
		{1, 388, 85, 27, 0, 0},
		{89, 388, 85, 27, 0, 0},
		{1, 418, 107, 44, 0, 0},
		{1, 465, 107, 44, 0, 0},
		{111, 418, 133, 44, 0, 0},
		{111, 465, 133, 44, 0, 0},
		{2, 244, 87, 22, 0, 0},
		{2, 269, 105, 22, 0, 0},
		{0, 197, 104, 45, 0, 0},
		{1, 44, 185, 72, 0, 0},
		{2, 121, 185, 72, 0, 0},
		{265, 358, 115, 64, 0, 0},
	},
	{
		{2, 2, 451, 320, 0, 0},
		{39, 325, 220, 71, 0, 0},
		{2, 325, 34, 34, 0, 0},
		{262, 325, 10, 10, 0, 0},
		{262, 338, 24, 23, 0, 0},
		{2, 399, 137, 37, 0, 0},
		{142, 399, 137, 37, 0, 0},
		{2, 439, 43, 17, 0, 0},
		{48, 439, 43, 17, 0, 0},
		{94, 439, 65, 17, 0, 0},
		{162, 439, 65, 17, 0, 0},
	},
	{
		{10, 4, 110, 93, 0, 0},
		{10, 104, 110, 93, 0, 0},
		{10, 204, 110, 93, 0, 0},
		{10, 304, 110, 93, 0, 0},
		{130, 4, 55, 47, 0, 0},
		{130, 104, 55, 47, 0, 0},
		{130, 204, 55, 47, 0, 0},
		{130, 304, 55, 47, 0, 0},
		{230, 4, 28, 24, 0, 0},
		{230, 104, 55, 47, 0, 0},
		{230, 204, 55, 47, 0, 0},
		{230, 304, 55, 47, 0, 0},
		{10, 405, 138, 100, 0, 0},
		{146, 405, 74, 54, 0, 0},
	},
	{
		{2, 2, 118, 125, 0, 0},
		{123, 2, 118, 125, 0, 0},
		{244, 2, 118, 125, 0, 0},
		{2, 130, 118, 125, 0, 0},
		{123, 130, 118, 125, 0, 0},
		{244, 130, 118, 125, 0, 0},
		{402, 31, 40, 220, 0, 0},
	},
	{
		{2, 3, 89, 51, 0, 0},
		{2, 57, 17, 19, 0, 0},
		{2, 79, 17, 17, 0, 0},
		{22, 57, 43, 18, 0, 0},
		{22, 78, 38, 18, 0, 0},
		{68, 57, 51, 18, 0, 0},
		{63, 78, 24, 18, 0, 0},
		{2, 99, 39, 18, 0, 0},
	},
	{
		{2, 2, 36, 36, -18, -18},
		{2, 40, 49, 51, 0, 0},
		{54, 2, 40, 43, 0, 0},
		{56, 49, 56, 79, 0, 0},
		{111, 2, 71, 69, 0, 0},
	},
	{
		{0, 0, 117, 59, 0, 0},
	},
	{
		{0, 0, 117, 43, 0, 0},
		{50659844, 1, 1, 2, 3, 3},
		{2, 1, 1, 1, 0, 538976288},
		{538976288, 538976288, 538976288, 538976288, 538976288, 538976288},
		{538976288, 1935375104, 1717717353, 1852788550, 1077952512, 1077952576},
		{1077952576, 1077952576, 1077952576, 1077952576, 1077952576, 1077952576},
		{1077952576, 1077952576, 1077952576, 1077952574, 909456447, 976828471},
		{1077754939, 1077952576, 16793664, 84148994, 151521030, 218893066},
		{286265102, 353637138, 421009174, 1077952576, 454705216, 522067228},
		{589439264, 656811300, 724183336, 791555372, 858927408, 1077952576},
		{1077952576, 1077952576, 1077952576, 1077952576, 1077952576, 1077952576},
		{1077952576, 1077952576, 1077952576, 1077952576, 1077952576, 1077952576},
		{1077952576, 1077952576, 1077952576, 1077952576, 1077952576, 1077952576},
		{1077952576, 1077952576, 1077952576, 1077952576, 1077952576, 1077952576},
		{1077952576, 1077952576, 1077952576, 1077952576, 1077952576, 1077952576},
		{1077952576, 1077952576, 1128415552, 1195787588, 1263159624, 1330531660},
		{1397903696, 1465275732, 1633311064, 1701077858, 1768449894, 1835821930},
		{1903193966, 1970566002, 2037938038, 842084474, 909456435, 725170231},
		{65583, 196613, 7, 327681, 0, 1232364903},
		{1397182579, 0, 4794664, 1282631536, 1852401519, 1668248144},
		{0, 692668712, 73, 1333028211, 1869182064, 110},
		{1634356264, 1815044470, 795307617, 1769108563, 1278961518, 1635148138},
		{1851878447, 1951608679, 1735289202, 18729, 1768124275, 1699900513},
		{1936029041, 116, 1634356264, 1815044470, 795307617, 1769108563},
		{1278961518, 1635148138, 1851878447, 1951608679, 1735289202, 1634356283},
		{1815044470, 795307617, 1769108563, 1228629870, 4794697, 1936029031},
		{1852392052, 100, 1634356264, 1815044470, 795307617, 1769108563},
		{1278961518, 1635148138, 1851878447, 1951608679, 1735289202, 692668731},
		{73, 1936029031, 1902330228, 1701996917, 6580565, 1869049708},
		{29813, 1752462689, 0, 1853453153, 1902465635, 1953719669},
		{0, 2003789939, 1818323268, 26479, 1634356264, 1815044470},
		{795307617, 1769108563, 1228629870, 4794697, 1852403317, 1634301033},
		{1702521196, 0, 1953066601, 1768710505, 2017813882, 0},
		{1634356264, 1815044470, 795307617, 1769108563, 1228629870, 18729},
		{1953066601, 1768710505, 25978, 1634356264, 1815044470, 795307617},
		{1769108563, 1278961518, 1635148138, 1851878447, 1951608679, 1735289202},
		{1227446843, 0, 795701091, 846032739, 1882157941, 1701867621},
		{1852403058, 1967665012, 1769095778, 6645604, 979661939, 1684103738},
		{1819042143, 25455, 1769169250, 1953718115, 1735289202, 0},
		{1701999952, 1919514144, 1818326388, 1853187616, 1869182051, 1633886318},
	},
}
