# Inotia 3 – port do Go

Přepis hry Inotia 3: Children of Carnia (Com2uS, Android) do jazyka Go s knihovnou Ebitengine.
Hra běží na Windows a macOS. Herní data (grafika, mapy, texty, hudba) se čtou přímo
z původního APK, které je potřeba mít.

## Co hra umí

Hra se spouští jako originál: úvodní obrazovka → hlavní menu → výběr pozice → výběr třídy → **prolog** (sen za Lasiela
v Ruined Village) → probuzení v Carnii a dál podle příběhu.

- **příběh**: všech 436 událostí originálu přes interpret EVTSYSTEM – dialogy s portréty, vyprávění, bubliny, pohyb
  postav, kamera, hudba, volby, předávání předmětů, družina
- **NPC a úkoly**: rozhovory, úkoly (sběr, zabíjení, doručení, rozhovory), obchody, odpočinek, oživení, výroba,
  žoldnéři, portály, Legendary Sword, Portal Master (Hunting Grounds, Boss/Treasure Portal), ocenění předmětů
  v obchodě (Investigate) i svitkem
- **boj**: útoky zbraní, šípy a kouzla letí k cíli, kritické zásahy s otřesem, 16 dovedností na třídu, buffy,
  stavy (spánek, omráčení, strach, zmatení, provokace, ovládnutí mysli …), systém nenávisti příšer, bossové
  s vlastním chováním, vyvolávání (golem podle úrovně dovednosti, s ubývajícím časem vyvolání)
- **družina**: společníci a žoldnéři s nastavitelnou AI, těla padlých, oživování; v rohu obrazovky ikony členů
  s ukazateli a aktivními buffy (poslední 3 s blikají)
- **předměty**: výbava s kvalitou a vlastnostmi, vylepšování, étery, chaos, kostky, recepty, kořist podle tabulek originálu
- **peníze** jako v originále: 100 Copper = 1 Silver, 100 Silver = 1 Gold (ukazuje se s ikonami mincí)
- **jméno hrdiny** se dá změnit v Options v hlavním menu (písmena, číslice, `_`); nahradí se i v dialozích
- rozbitné keře, džbány a ruda na mapách (místo běžné příšery s 9% šancí, jako v originále)
- příšery obcházejí zdi (hledání cesty A*), padlé postavy leží na místě do změny mapy a dají se oživit
- okno Items ukazuje poškození, obranu a součty vlastností nasazené výbavy (dvě řady)
- **chytání pro úkoly** (The Latent Threat, Calm the Madness!, Taming Wolf …): příšera pod 30 % života se promění,
  má nad sebou bublinu a v její nabídce jde chytit / uspat (QUESTOBJECTCHANGE)
- **družina**: v kartě Party může kdokoli kromě hlavní postavy počkat v seznamu a zase se přidat; když postavu
  potřebuje příběh, vrátí se sama
- společníci z příběhu mají otevřené jen své dovednosti (NPCABILITY), další odemyká **Awakening Emblem**
- Spirit Healer se zeptá a ukáže cenu oživení
- hlavní batoh má hned 64 míst (v originálu se další tašky kupují), úkolový batoh 16
- ukládání na 3 pozice, automaticky při změně mapy; uloží se i život, mana a obtížnost Carp Deity Dungeonu

Vynecháno záměrně: online části (Network Domain, síťové doly, Network Merchant, úkol „Write a Review“),
obchod za skutečné peníze, reklamy, počasí (v originálu se nikdy nezapíná).

## Ovládání

Klávesnice i herní ovladač fungují současně; když je ovladač připojený, svítí vlevo dole jeho ikona.
Vše se dá přenastavit v **Options → Controls** (každá akce má dvě klávesy a jedno tlačítko ovladače).

| Akce | Klávesy | Ovladač (PlayStation / Xbox) |
|---|---|---|
| Pohyb / výběr v nabídce | WASD, šipky | D-pad, levá páčka |
| Potvrdit / promluvit / sebrat | Enter, Mezerník | Cross / A |
| Zpět | Esc | Circle / B |
| Útok | J, Ctrl | Square / X |
| Dovednosti 1–6 | 1–6 | Triangle, L1, R1, L2, R2, PS (Y, LB, RB, LT, RT, Guide) |
| Rychlé lektvary | R, T | L3, R3 |
| Přepnout člena družiny (nebo klik na něj vlevo) | Tab, V | Share / Back |
| Úkoly | Q, L | – |
| Výbava a předměty | E, I | – |
| Postava (karty Status, Skills, Items, Quests, Party) | C | – (přes herní menu) |
| Mapa světa / minimapa (skrýt) | M / N | – |
| Herní menu | Esc, P | Options / Start |
| Předchozí / další karta v nabídce | [ / Tab, ] | L1 / R1 |
| Předchozí / další člen v nabídce | , / . | L2 / R2 |
| Zahodit, propustit, smazat | X, Backspace | Square / X |
| Přesunout, Holy Water, nastavení AI, Investigate | F | Triangle / Y |
| Dát na lištu dovedností | K (nebo 1–6) | Share / Back |
| Rychlé uložení | F5 | – |
| Kurzor myši / klik | myš | – (ovladač kurzor nemá; touchpad PlayStation jde přiřadit jako tlačítko) |

S ovladačem se v nápovědách i na liště (vlevo nahoře u dovedností a lektvarů) ukazují pixelové ikony tlačítek
(Cross, Circle, Square, Triangle; L1 R1 L2 R2 se žlutou výplní), u Xboxu A B X Y.

Předměty na zemi se sbírají šlápnutím (nebo potvrzením poblíž); sebraný předmět vyskočí nad postavou jménem
s ikonou vlevo.

**Počasí** (Options → Weather, výchozí vypnuto, ukládá se do `settings.json` pro všechny hry): mraky
nad mapou podle WEATHERSYSTEM originálu (v originálu nedokončené a nepoužité).

**Vibrace ovladače** (Options → Vibration, výchozí zapnuto; originál je nemá): otřes obrazovky a zemětřesení
ve scénách, výbuchy a těžké údery (Boom, Fireball, Stump, Fury of Heaven, blesk, drak, golem, mamut), zásah
hrdiny (síla podle ztráty života), vstup do vody a brodění, nový level (dvojitý pulz) a konec hry.

Spotřební předměty (lektvary …) se dávají na dvě rychlá místa v okně výbavy (Quick R / Quick T: přesunout
klávesou F, nebo v taškách stisknout R či T); na liště jsou vlevo od dovedností.

Celá obrazovka: Alt+Enter, na Macu Ctrl+Cmd+F. Okno jde libovolně zvětšit (nejméně 480 × 320): mapa se kreslí přes
celé okno a rozhraní se drží okrajů; nabídky zůstávají uprostřed.

Nastavení (hlasitost, počasí, ovládání, jméno hrdiny) je v `settings.json`, uložené hry v `save/slotN.json` ve složce
nastavení (Windows `%AppData%\inotia3`, macOS `~/Library/Application Support/inotia3`). Jméno hrdiny se mění
v Options v hlavním menu a do uložených her se nezapisuje.

**Cheaty**: F10 ve hře otevře okno cheatů – hledání a přidání předmětů (psaním názvu), úroveň, body dovedností
a statistik, odemčení a maximální úroveň dovedností, léčení družiny, peníze, teleport na libovolnou mapu, posun
úkolů příběhu (Enter = o krok dál, Backspace = zpět na začátek), přeskočení běžící události, nesmrtelnost a zabití
jednou ranou.

**Prohlížeč dat**: F12 (v hlavním menu i ve hře) otevře ladicí prohlížeč – mapy, sprity, texty, hudba; Esc se
vrátí zpět. **Ladicí režim** `inotia3 -debug` navíc ve hře přepíná mapy klávesami PageUp/PageDown.
Vpravo nahoře nad minimapou je údaj FPS a doba snímku v ms.

## Spuštění

### Windows
1. Rozbal `inotia3-windows.zip`.
2. Spusť `inotia3.exe`. Windows SmartScreen může varovat, protože program není podepsaný:
   klikni na „Další informace“ → „Přesto spustit“.
3. Při prvním spuštění přetáhni soubor `.apk` hry do okna. Hra si ho zapamatuje
   (uloží kopii do `%AppData%\inotia3`). Případně dej `.apk` do stejné složky jako `inotia3.exe`.

### macOS
1. Stáhni balíček podle procesoru: **Apple Silicon** (M1/M2/M3/M4) = `inotia3-mac-apple-silicon.zip`,
   starší Mac s procesorem **Intel** = `inotia3-mac-intel.zip`.
2. Rozbal ho. Vznikne `Inotia3.app`.
3. Aplikace není podepsaná u Applu, takže ji macOS napoprvé zablokuje. Otevři Terminál a spusť:
   ```
   xattr -cr ~/Downloads/Inotia3.app
   ```
   (cestu uprav podle toho, kam jsi aplikaci rozbalil), pak ji spusť dvojklikem.
   Případně: pravé tlačítko na aplikaci → Otevřít → Otevřít.
4. Při prvním spuštění přetáhni `.apk` hry do okna. Kopie se uloží do
   `~/Library/Application Support/inotia3`.

## Sestavení ze zdrojového kódu

Potřebuješ Go 1.25 nebo novější.

```
go build -o inotia3 ./cmd/inotia3          # pro aktuální systém
GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui" -o inotia3.exe ./cmd/inotia3
GOOS=darwin GOARCH=arm64 go build -o inotia3 ./cmd/inotia3
```

Spuštění s konkrétním APK: `inotia3 cesta/k/inotia3.apk`.

**Ikona aplikace** (z původní hry): před sestavením spusť

```
go run ./cmd/mkicon cesta/k/inotia3.apk
```

Vzniknou `cmd/inotia3/rsrc_windows_*.syso` (go build je sám přibalí do `.exe`) a `Inotia3.icns` – ten patří
do `Inotia3.app/Contents/Resources/` a v `Info.plist` k němu klíč `CFBundleIconFile` = `Inotia3`. Ikona okna se
za běhu bere přímo z APK. Ikona je grafika hry, proto není součástí zdrojového kódu.

Při spuštění program vypíše do konzole (anglicky) cesty k APK, složce nastavení, `settings.json` a uloženým
hrám; během hry pak změny družiny s důvodem, změnu ovládané postavy a checkpointy. Na Windows se výpisy ukážou
v příkazové řádce, ze které se hra spustí; `inotia3.exe -console` otevře vlastní okno konzole. Na Macu:
`Inotia3.app/Contents/MacOS/inotia3` spuštěné z Terminálu. S přepínačem `-verbose` jdou výpisy navíc do souboru
`inotia3.log` ve složce nastavení (přepíše se při každém spuštění) – hodí se, když hra konzoli nemá.

## Struktura kódu

```
cmd/inotia3/   spuštění (parametry příkazové řádky)
cmd/mkicon/    ikona aplikace z APK pro sestavení (.syso pro Windows, .icns pro macOS)
app/           aplikace Ebitengine: scene_* (úvod, menu, pozice, třída, hra), menu_* (postava, předměty,
               družina, obchod, výroba, nastavení …), window_* (události, úkoly, hlášky), map_* (mapa světa,
               minimapa), settings, audio, controls, autoshot (automatické snímky obrazovky pro testy)
viewer/        ladicí prohlížeč dat (F12)
game/          herní logika po modulech originálu
input/         ovládání: akce, přiřazení kláves a tlačítek, ovladač
res/           čtení dat hry: APK, game.dat, sprity, mapy, texty
ui/            kreslení rozhraní: výřezy obrázků hry, písmo (fonts/: Bebas Neue, licence OFL), ikony,
               peníze, portréty
```

Názvy funkcí, struktur a globálních proměnných odpovídají originálu (`libgame.so`), kde existují – např.
`CHAR_Act_DD`, `HATESYSTEM_Add`, `MAP_GetWaitCoordDistance`, `world.PLAYER_pActivePlayer`,
`world.CHARSYSTEM_pPool`, `table.NRecordSize`. Funkce jsou metody příjemce (`world *World`,
`character *Char`) a leží v souboru podle prefixu modulu (`CHAR_*` → `char*.go`, `MAP_*` → `map.go`,
`EFFECTSYSTEM_*` → `effectsystem.go` …). Celá herní logika je jeden balík `game`: v Go tvoří balík vždy jedna
složka a metody typů `World` a `Char` musí být v jeho balíku – soubory jsou proto seskupené jménem
(`char_*.go`, `map*.go`, `gamestate*.go` …).

Testy herní logiky (potřebují APK hry; bez něj se přeskočí):

```
INOTIA3_APK=cesta/k/inotia3.apk go test ./game ./input
```

## Další kroky

- Ladění podle hraní (rovnováha, drobné rozdíly v rozhraní).

Online funkce (Com2uS Hub, servery), reklamy a obchod za skutečné peníze se nepřevádějí.
