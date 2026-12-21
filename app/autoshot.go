package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"inotia3/game"
	"inotia3/input"
)

// Vývojová pomůcka: INOTIA3_AUTOSHOT=složka projde obrazovky, uloží snímky a skončí.
type autoShot struct {
	dir   string
	frame int
	steps []func(app *App)
	idx   int
	ran   int // poslední provedený krok (−1 = žádný)
	wait  int // snímků do fotky po provedení kroku
}

func newAutoShot() *autoShot {
	d := os.Getenv("INOTIA3_AUTOSHOT")
	if d == "" {
		return nil
	}
	os.MkdirAll(d, 0o755)
	shot := &autoShot{dir: d, ran: -1}
	if v := os.Getenv("INOTIA3_AUTOSHOT_SIZE"); v != "" { // velikost okna, např. 1280x800
		var w, h int
		fmt.Sscanf(v, "%dx%d", &w, &h)
		ebiten.SetWindowSize(w, h)
	}
	if os.Getenv("INOTIA3_AUTOSHOT_PAD") != "" { // nápovědy a lišta s ikonami ovladače PlayStation
		input.DebugForcePlayStation()
	}
	if m := os.Getenv("INOTIA3_AUTOSHOT_MAP"); m != "" { // snímky jedné mapy na několika místech
		var id int
		fmt.Sscan(m, &id)
		shot.steps = []func(app *App){func(app *App) { startGame(app, 0) }}
		for _, pos := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {2, 2}, {2, 0}, {0, 2}} {
			pos := pos
			shot.steps = append(shot.steps, func(app *App) {
				world := gs(app).session.World
				for i := range world.Events.State { // žádné události
					world.Events.State[i] = 0xff
				}
				world.Events.Cur = -1
				world.Events.Dialog, world.Events.Narr = nil, nil
				world.Events.FillTrans = 0
				world.MAP_Load(id)
				mw, mh := world.Map.W, world.Map.H
				world.PlacePlayer(1+pos[0]*(mw-3)/2, 1+pos[1]*(mh-3)/2)
				fmt.Fprintln(os.Stderr, "autoshot:", world)
			})
		}
		return shot
	}
	if os.Getenv("INOTIA3_AUTOSHOT_TUTOR") != "" { // nápovědy pro nové hráče: šipka nad Fusion Machine, dýka a Sell
		clean := func(world *game.World) {
			for i := range world.Events.State {
				world.Events.State[i] = 0xff
			}
			world.Events.Cur = -1
			world.Events.Dialog, world.Events.Narr = nil, nil
			world.Events.FillTrans = 0
		}
		shot.steps = []func(app *App){
			func(app *App) { startGame(app, 0) },
			func(app *App) { // Frost Wind Village, úkol Handmade Item 2
				world := gs(app).session.World
				clean(world)
				world.MAP_Load(12)
				world.PlacePlayer(27, 13)
				world.QUESTSYSTEM_ChangeQuestState(game.QuestTutorialFusion, game.QuestActive)
			},
			func(app *App) { // úkol Unidentified Item: inventář s dýkou
				world := gs(app).session.World
				world.QUESTSYSTEM_ChangeQuestState(game.QuestTutorialAppraise, game.QuestActive)
				world.PopupMsg = nil
				gs(app).menu = &charMenu{tab: 2}
			},
			func(app *App) { // obchod, karta Buy: pulzuje Sell
				scene := gs(app)
				scene.menu = nil
				scene.shop = &shopMenu{shop: scene.session.World.DEALSYSTEM_MakeSaleList(scene.session.World.NewNPC(7)), count: 1}
			},
			func(app *App) { gs(app).shop.sell = true }, // karta Sell: rámeček kolem dýky
		}
		return shot
	}
	if os.Getenv("INOTIA3_AUTOSHOT_TARGET") != "" { // panel cíle: běžná příšera a boss
		target := func(boss bool) func(app *App) {
			return func(app *App) {
				world := gs(app).session.World
				for i := 0; i < 6000 && !(world.MAP_nID == 3 && !world.EVTSYSTEM_IsActive()); i++ {
					world.DebugStep(i)
				}
				world.PopupMsg, world.Events.QuestDlg = nil, nil
				id := 45
				for m := 0; boss && m < world.Res.Game.T("MONDATA").Count; m++ {
					if world.Res.Game.T("MONDATA").U8(m, 3) != 0 {
						id = m
						break
					}
				}
				player := world.PLAYER_pActivePlayer
				mon := world.NewMonster(id)
				mon.Team = game.TeamEnemy
				mon.X, mon.Y = player.X+40, player.Y
				mon.PX, mon.PY = mon.X, mon.Y
				world.CHARSYSTEM_Add(mon)
				world.DebugSetTarget(player, mon)
				gs(app).frozen = true
			}
		}
		shot.steps = []func(app *App){func(app *App) { startGame(app, 0) }, target(false), func(app *App) { startGame(app, 0) }, target(true)}
		return shot
	}
	if os.Getenv("INOTIA3_AUTOSHOT_INV") != "" { // inventář se stavy a buffy vlevo
		shot.steps = []func(app *App){
			func(app *App) { startGame(app, 0) },
			func(app *App) {
				world := gs(app).session.World
				for i := 0; i < 6000 && !(world.MAP_nID == 3 && !world.EVTSYSTEM_IsActive()); i++ {
					world.DebugStep(i)
				}
				world.PopupMsg, world.Events.QuestDlg = nil, nil
				player := world.PLAYER_pActivePlayer
				for _, id := range []int{4, 7, 12, 17} {
					world.CHAR_CreateBuff(player, player, id, 5)
				}
				world.CHAR_SetCharState(nil, player, game.StateSniping, 40)
				gs(app).menu = &charMenu{tab: 2}
			},
			func(app *App) {},
		}
		return shot
	}
	if os.Getenv("INOTIA3_AUTOSHOT_MENU") != "" { // hlavní menu a okno jména
		shot.steps = []func(app *App){
			func(app *App) { app.SetScene(newTitleScene(app)) },
			func(app *App) { app.SetScene(newMenuScene(app)) },
			func(app *App) { app.scene.(*menuScene).options = &optionsMenu{heroName: true, focus: 99} },
			func(app *App) { app.scene.(*menuScene).options.naming = newNameInput("Kuba_7") },
			func(app *App) { app.SetScene(newSlotScene(app, false)) },
			func(app *App) { app.SetScene(newClassScene(app, 0)) }, // tvorba postavy s obtížností
		}
		return shot
	}
	if v := os.Getenv("INOTIA3_AUTOSHOT_EVENT"); v != "" { // mapa:událost:záznam – snímek události u záznamu
		mapID, ev, rec, extra := 0, 0, 0, 6
		fmt.Sscanf(v, "%d:%d:%d:%d", &mapID, &ev, &rec, &extra)
		shot.steps = []func(app *App){
			func(app *App) { startGame(app, 0) },
			func(app *App) {
				world := gs(app).session.World
				gs(app).frozen = true
				for i := 0; i < 6000 && !(world.MAP_nID == 3 && !world.EVTSYSTEM_IsActive()); i++ {
					world.DebugStep(i)
				}
				world.PopupMsg, world.Events.QuestDlg = nil, nil
				world.CheatSetLevel(world.PLAYER_pMainPlayer, 30)
				world.DebugAddCompanion(39, 20)
				world.MAP_Load(mapID)
				world.PlacePlayer(10, 10)
				world.EVTSYSTEM_SetReady(ev)
				for i := 0; i < 8000; i++ {
					world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
					if world.Events.Index() >= rec {
						break
					}
					if i%2 == 0 {
						world.EVTSYSTEM_PressKey()
					}
				}
				for i := 0; i < extra; i++ {
					world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
				}
				fmt.Fprintln(os.Stderr, "autoshot: event at", world.Events.Index(), "map", world.MAP_nID)
			},
		}
		return shot
	}
	if os.Getenv("INOTIA3_AUTOSHOT_QOC") != "" { // chytání pro úkol (QUESTOBJECTCHANGE)
		var mon *game.Char
		shot.steps = []func(app *App){
			func(app *App) { startGame(app, 0) },
			func(app *App) {
				world := gs(app).session.World
				for i := 0; i < 6000 && !(world.MAP_nID == 3 && !world.EVTSYSTEM_IsActive()); i++ {
					world.DebugStep(i)
				}
				world.MAP_Load(2)
				world.PlacePlayer(15, 20)
				world.PopupMsg, world.Events.QuestDlg = nil, nil
				world.QUESTSYSTEM_ChangeQuestState(7, game.QuestActive)
				world.PopupMsg = nil
				player := world.PLAYER_pActivePlayer
				mon = world.NewMonster(45)
				mon.Team = game.TeamEnemy
				for _, d := range [][2]int{{24, 0}, {-24, 0}, {0, 24}, {0, -24}} {
					if x, y := player.X+d[0], player.Y+d[1]; !world.MAP_IsBlockingByPixel(x, y) && world.MAP_IsLineClear(player.X, player.Y, x, y) {
						mon.X, mon.Y = x, y
						break
					}
				}
				mon.PX, mon.PY = mon.X, mon.Y
				mon.HP = mon.CHAR_GetAttr(game.AttrMaxHP) * 32 / 100
				world.CHARSYSTEM_Add(mon)
			},
			func(app *App) {
				world := gs(app).session.World
				for i := 0; i < 400 && world.CHARSYSTEM_IsInPool(mon); i++ {
					world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1, Attack: true})
				}
				fmt.Fprintln(os.Stderr, "autoshot: qoc changed", !world.CHARSYSTEM_IsInPool(mon), "box", world.Events.NPCBox != nil, "hp", mon.HP, mon.CHAR_GetAttr(game.AttrMaxHP), "quest", world.QUESTSYSTEM_GetState(7), "event", world.EVTSYSTEM_IsActive(), "player", world.PLAYER_pActivePlayer.X, world.PLAYER_pActivePlayer.Y, mon.X, mon.Y)
			},
			func(app *App) {
				world := gs(app).session.World
				fmt.Fprintln(os.Stderr, "autoshot: qoc later box", world.Events.NPCBox != nil, "popup", world.PopupMsg != nil, "dialog", world.Events.Dialog != nil, "tick", world.Tick)
			},
		}
		return shot
	}
	if os.Getenv("INOTIA3_AUTOSHOT_ITEMS") != "" { // bublina s předměty u hráče a legendární meč
		shot.steps = []func(app *App){
			func(app *App) { startGame(app, 0) },
			func(app *App) {
				world := gs(app).session.World
				gs(app).frozen = true
				for i := 0; i < 6000 && !(world.MAP_nID == 3 && !world.EVTSYSTEM_IsActive()); i++ {
					world.DebugStep(i)
				}
				world.MAP_Load(2)
				world.PlacePlayer(15, 20)
				world.PopupMsg, world.Events.QuestDlg = nil, nil
				player := world.PLAYER_pActivePlayer
				for _, id := range []int{13, 120, 300} {
					world.MAPITEMSYSTEM_Add(world.ITEMSYSTEM_CreateItem(id), player.X+4, player.Y+6)
				}
				world.MAPITEMSYSTEM_Add(world.ITEMSYSTEM_MakeMoney(1234), player.X-6, player.Y+4)
				sword := world.NewNPC(420)
				sword.X, sword.Y = player.X+48, player.Y-8
				sword.PX, sword.PY = sword.X, sword.Y
				world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, sword)
				app.settings.Weather = true
				world.WeatherOn = true
				for i := 0; i < 150; i++ { // mraky se objevují postupně (cloudFade)
					world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
				}
			},
			func(app *App) { // okno úkolu s dlouhým textem (Named Subjugation)
				world := gs(app).session.World
				world.QUESTSYSTEM_ChangeQuestState(7, 3)
				for _, character := range world.CHARSYSTEM_pPool {
					if character.Kind == game.KindNPC && character.Data == 2 {
						world.OpenQuest(character, 8)
					}
				}
			},
		}
		return shot
	}
	if os.Getenv("INOTIA3_AUTOSHOT_EMO") != "" { // emotikony nad postavami během dialogů prologu
		shot.steps = []func(app *App){
			func(app *App) { startGame(app, 0) },
			func(app *App) {
				world := gs(app).session.World
				gs(app).frozen = true
				defer func() {
					fmt.Fprintln(os.Stderr, "autoshot: emo end map", world.MAP_nID, "event", world.Events.Cur, "tick", world.Tick)
				}()
				for i := 0; i < 6000; i++ {
					world.DebugStep(i)
					if world.MAP_nID >= 0 {
						for _, character := range world.EveryChar() {
							if character.HasEffect(5) {
								fmt.Fprintln(os.Stderr, "autoshot: tear at tick", world.Tick, "dialog", world.Events.Dialog != nil)
								return
							}
						}
					}
				}
			},
			func(app *App) {
				world := gs(app).session.World
				for i := 0; i < 3; i++ {
					world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
				}
			},
		}
		return shot
	}
	if os.Getenv("INOTIA3_AUTOSHOT_WMAP") != "" { // mapa světa: aktuální oblast a posun výběru
		shot.steps = []func(app *App){func(app *App) { startGame(app, 0) }, func(app *App) {
			world := gs(app).session.World
			for i := range world.Events.State {
				world.Events.State[i] = 0xff
			}
			world.Events.Cur = -1
			world.Events.Dialog, world.Events.Narr = nil, nil
			world.MAP_Load(12)
			gs(app).wmap = newWorldMap(gs(app))
		}}
		for _, f := range []int{32, 20, 5} {
			shot.steps = append(shot.steps, func(app *App) { gs(app).wmap.focus = f })
		}
		return shot
	}
	if os.Getenv("INOTIA3_AUTOSHOT_GOD") != "" { // souboj s Bohem temnoty po fázích (godSteps)
		shot.steps = godSteps()
		return shot
	}
	if v := os.Getenv("INOTIA3_AUTOSHOT_FX"); v != "" { // efekty boje: střely, zásahy, kouzla
		shot.steps = fxSteps()
		return shot
	}
	shot.steps = []func(app *App){
		func(app *App) { startGame(app, 0) },
		func(app *App) { // celý prolog automaticky
			world := gs(app).session.World
			for i := 0; i < 6000 && !(world.MAP_nID == 3 && !world.EVTSYSTEM_IsActive()); i++ {
				world.DebugStep(i)
			}
			fmt.Fprintln(os.Stderr, "autoshot: after prologue", world)
			world.MAP_Load(2)
			world.PlacePlayer(15, 20)
			for i := 0; i < 3; i++ {
				world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
			}
		},
		func(app *App) { gs(app).wmap = newWorldMap(gs(app)) },
		func(app *App) {
			scene := gs(app)
			scene.wmap = nil
			scene.paused, scene.options = true, &optionsMenu{controls: &controlsMenu{}}
		},
		func(app *App) { // Necromancer s dovednostmi a vyvoláváním
			scene := gs(app)
			scene.paused, scene.options = false, nil
			world := scene.session.World
			world.PLAYER_pMainPlayer.CHAR_SetLevel(30)
			monster := world.NewMonster(46)
			monster.X, monster.Y = world.PLAYER_pActivePlayer.X+40, world.PLAYER_pActivePlayer.Y
			monster.PX, monster.PY = monster.X, monster.Y
			world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, monster)
			for i := 0; i < 120; i++ {
				world.DebugStep(i)
			}
			n := 0
			for _, character := range world.CHARSYSTEM_pPool {
				if character.Kind == game.KindMonster {
					n++
				}
			}
			fmt.Fprintln(os.Stderr, "autoshot: monsters", n, "hero hp", world.PLAYER_pMainPlayer.HP)
		},
		func(app *App) { // vylepšování: svitek zesílení použitý na zbraň
			scene := gs(app)
			world := scene.session.World
			world.DebugPrepareFight(30, -1) // bez událostí a oken úkolů
			world.PopupMsg = nil
			world.INVEN_SaveItemData(23, 3)
			world.INVEN_SaveItemData(27, 1)
			world.INVEN_SaveItem(world.MakeDropForTest(30))
			// nasazená zbroj s vlastnostmi: přehled ve dvou sloupcích pod Damage/Defense
			for try := 0; try < 50; try++ {
				item := world.MakeDropForTest(30)
				if !world.ITEMSYSTEM_IsArmor(item.ID) {
					continue
				}
				item.Opts = append(item.Opts, game.ItemOpt{ID: 6, Value: 5}, game.ItemOpt{ID: 7, Value: 40}, game.ItemOpt{ID: 23, Value: 15}, game.ItemOpt{ID: 0, Value: 3})
				world.INVEN_SaveItem(item)
				for b := range world.Inventory.Slots {
					for k, it := range world.Inventory.Slots[b] {
						if it == item {
							world.CHAR_EquipItemFromInven(world.PLAYER_pActivePlayer, b, k)
						}
					}
				}
				break
			}
			scene.menu = &charMenu{tab: 2}
			scene.menu.inv.area, scene.menu.inv.row, scene.menu.inv.col = 1, 0, 2
			for b := range world.Inventory.Slots {
				for k, item := range world.Inventory.Slots[b] {
					if item != nil && item.ID == 23 {
						scene.menu.inv.applying, scene.menu.inv.ab, scene.menu.inv.as = true, b, k
						scene.menu.msg = "Choose the item to use " + world.ITEMSYSTEM_GetSimpleNameEx(item) + "."
					}
				}
			}
		},
		func(app *App) { // Chaos: výběr zbraně ve výrobě
			scene := gs(app)
			world := scene.session.World
			scene.menu = nil
			world.MIXSYSTEM_AddRecipe(6)
			world.INVEN_SaveItemData(354, 2)
			world.INVEN_SaveItemData(361, 2)
			world.INVEN_SaveItemData(646, 2)
			world.Inventory.Money += 20000
			scene.mix = &mixMenu{}
			for i, r := range world.KnownRecipes() {
				if r == 6 {
					scene.mix.focus = i
				}
			}
			scene.mix.pick = true
		},
		func(app *App) { // žoldnéři: karta Party
			scene := gs(app)
			world := scene.session.World
			scene.mix = nil
			for i := 0; i < 3; i++ {
				world.INVEN_SaveItemData(30, 1)
				for b := range world.Inventory.Slots {
					for k, item := range world.Inventory.Slots[b] {
						if item != nil && item.ID == 30 {
							fmt.Fprintln(os.Stderr, "autoshot:", world.UseItem(b, k))
						}
					}
				}
			}
			scene.menu = &charMenu{tab: 4}
		},
		func(app *App) { // kostky
			scene := gs(app)
			world := scene.session.World
			scene.menu = nil
			world.INVEN_SaveItemData(812, 2)
			scene.dice = &diceMenu{c: world.PLAYER_pActivePlayer, id: 812}
			scene.dice.activate(app, world)
		},
		func(app *App) { // Portal Stone v Carnii
			scene := gs(app)
			world := scene.session.World
			scene.dice = nil
			world.MAP_Load(2)
			world.PlacePlayer(12, 12)
			world.Inventory.Money += 10000
			scene.portal = &portalMenu{}
		},
		func(app *App) { // obtížnost Carp Deity Dungeon
			scene := gs(app)
			scene.portal = nil
			scene.mine = &mineMenu{}
		},
		func(app *App) { // HUD: družina a buffy (Blood-thirsty)
			scene := gs(app)
			scene.mine = nil
			world := scene.session.World
			world.MAP_Load(2)
			world.PlacePlayer(15, 20)
			world.DebugPrepareFight(30, 15)
			world.DebugAddCompanion(39, 30)
			hero := world.PLAYER_pMainPlayer
			monster := world.NewMonster(40)
			monster.X, monster.Y = hero.X+30, hero.Y
			monster.PX, monster.PY = monster.X, monster.Y
			world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, monster)
			world.CHAR_BeginAction(hero, monster, 15)
			hero.Shortcuts[0], hero.Shortcuts[1] = 15, 16
			world.PotionSlots[0], world.PotionSlots[1] = game.ItemPotionS, 0
			world.INVEN_SaveItemData(game.ItemPotionS, 7)
			world.MAPITEMSYSTEM_Add(world.MakeDropForTest(30), hero.X+20, hero.Y+30)
			for i := 0; i < 30; i++ {
				world.DebugStep(i)
			}
		},
		func(app *App) { // rozhovor s NPC: papír přes celou šířku
			world := gs(app).session.World
			world.Talk(world.PLAYER_pMainPlayer, "Protect the world? This is a test of the dialog window stretched across the whole screen.")
			for i := 0; i < 40; i++ {
				world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
			}
		},
		func(app *App) { // cíl nahoře: pruh z UI2, jméno barvou podle úrovně, LV a život
			world := gs(app).session.World
			world.Events.Dialog = nil
			hero := world.PLAYER_pMainPlayer
			monster := world.NewMonster(46)
			monster.X, monster.Y = hero.X+60, hero.Y
			monster.PX, monster.PY = monster.X, monster.Y
			monster.HP = monster.HP * 2 / 3
			world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, monster)
			world.DebugSetTarget(world.PLAYER_pActivePlayer, monster)
			world.Bubbles = append(world.Bubbles, &game.Bubble{C: monster, Text: "Kyaong-!", TTL: 300})
		},
		func(app *App) { // okno nového úkolu (pergamen QUEST)
			world := gs(app).session.World
			world.Events.Dialog = nil
			world.PopupMsg = nil
			world.QUESTSYSTEM_MakeBeginPopup(1)
		},
		func(app *App) { // okno splněného úkolu s odměnami
			world := gs(app).session.World
			world.PopupMsg = nil
			world.QUESTSYSTEM_MakeEndPopup(1)
		},
		func(app *App) { // dovednosti: šipka k nové hodnotě
			scene := gs(app)
			scene.session.World.PopupMsg = nil
			scene.menu = &charMenu{tab: 1, focus: 1}
		},
		func(app *App) { // emotikony nad postavou (příkaz 21, efekty 7 a 43)
			scene := gs(app)
			scene.menu = nil
			world := scene.session.World
			world.Bubbles = nil
			world.CheatTeleport(3)
			hero := world.PLAYER_pActivePlayer
			world.CHAR_AddActEffect(hero, hero, 7)
			for _, member := range world.PartyMembers() {
				if member != hero {
					world.CHAR_AddActEffect(member, member, 43)
					break
				}
			}
			for i := 0; i < 3; i++ {
				world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
			}
			scene.frozen = true
		},
		func(app *App) { // cheaty (F10): hledání předmětů
			scene := gs(app)
			scene.menu, scene.frozen = nil, false
			scene.cheat = &cheatMenu{}
			scene.cheat.search[cheatItems] = "potion"
		},
		func(app *App) { gs(app).cheat.tab = cheatChar },
		func(app *App) {
			scene := gs(app)
			scene.cheat.tab = cheatStory
			scene.cheat.msg = scene.session.World.CheatCompleteQuest(1)
		},
		func(app *App) { // bestiář: tlačítko v inventáři
			scene := gs(app)
			world := scene.session.World
			scene.cheat, world.PopupMsg = nil, nil
			world.Stats.Kills = map[int]int{1: 12, 5: 3, 20: 7, 56: 1, 120: 4}
			scene.menu = &charMenu{tab: 2}
			scene.menu.inv.area, scene.menu.inv.row, scene.menu.inv.col = 1, invRecipeRow, 4
		},
		func(app *App) { gs(app).bestiary = &bestiaryMenu{focus: 2} },
		func(app *App) { // pauza → Statistics
			scene := gs(app)
			scene.bestiary, scene.menu = nil, nil
			scene.paused, scene.pfocus = true, 2
		},
		func(app *App) { gs(app).stats = true },
	}
	return shot
}

func cs(app *App) *classScene { return app.scene.(*classScene) }
func gs(app *App) *gameScene  { return app.scene.(*gameScene) }

func startGame(app *App, class int) {
	sess, err := game.GAME_StartNewGame(app.Res, 0, class)
	if err != nil {
		fmt.Fprintln(os.Stderr, "autoshot:", err)
		os.Exit(1)
	}
	app.SetScene(newGameScene(app, sess))
}

func walk(app *App, dir, n int) {
	world := gs(app).session.World
	for i := 0; i < n; i++ {
		world.GAMESTATE_ProcessPlay(game.Input{Dir: dir, Skill: -1})
	}
	fmt.Fprintln(os.Stderr, "autoshot:", world)
}

func (shot *autoShot) update(app *App) {
	if shot == nil || app.Res == nil {
		return
	}
	shot.frame++
	if shot.ran != shot.idx && shot.idx < len(shot.steps) {
		shot.steps[shot.idx](app)
		shot.ran, shot.wait = shot.idx, 58
		return
	}
	shot.wait--
}

// after – po vykreslení: krok se vyfotí, až po něm proběhne 58 snímků
func (shot *autoShot) after(app *App, screen *ebiten.Image) {
	if shot == nil || app.Res == nil || shot.ran != shot.idx || shot.wait > 0 {
		return
	}
	img := image.NewRGBA(screen.Bounds())
	screen.ReadPixels(img.Pix)
	if f, err := os.Create(filepath.Join(shot.dir, fmt.Sprintf("shot_%d.png", shot.idx))); err == nil {
		png.Encode(f, img)
		f.Close()
	}
	shot.idx++
	if shot.idx >= len(shot.steps) {
		os.Exit(0)
	}
}

// fight – n ticků útoku na nejbližšího nepřítele (pro automatické testy).
func fight(app *App, n int) {
	world := gs(app).session.World
	for i := 0; i < n; i++ {
		world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Attack: true, Skill: -1})
	}
	player := world.PLAYER_pActivePlayer
	fmt.Fprintln(os.Stderr, "autoshot:", world, "HP", player.HP, "lv", player.Level, "exp", player.Exp)
}

// fxSteps – pro několik tříd a dovedností: připraví boj, nechá proběhnout pár ticků a vyfotí
// zmrazený svět (rozlétnuté šípy, efekty zásahů, čísla poškození).
func fxSteps() []func(app *App) {
	var steps []func(app *App)
	type fx struct{ class, act, ticks int }
	list := []fx{{3, -1, 8}, {3, -1, 10}, {0, -1, 4}, {0, -1, 6}, {4, -1, 6}, {4, -1, 8}, {5, -1, 7},
		{3, 62, 10}, {3, 68, 8}, {4, 79, 7}, {4, 82, 8}, {4, 98, 8}, {5, 36, 8}, {4, 140, 9}, {0, 14, 6}, {2, 20, 6}, {2, 95, 40}}
	if v, err := strconv.Atoi(os.Getenv("INOTIA3_AUTOSHOT_FX")); err == nil && v > 1 {
		var only []fx
		for _, f := range list {
			if f.act == v {
				only = append(only, f)
			}
		}
		list = only
	}
	for _, f := range list {
		f := f
		steps = append(steps, func(app *App) {
			scene, ok := app.scene.(*gameScene)
			if !ok || scene.session.World.PLAYER_pMainPlayer.Class != f.class {
				startGame(app, f.class)
				scene = app.next.(*gameScene)
			}
			scene.frozen = false
			world := scene.session.World
			for i := range world.Events.State {
				world.Events.State[i] = 0xff
			}
			world.Events.Cur = -1
			world.Events.Dialog, world.Events.Narr = nil, nil
			world.Events.FillTrans = 0
			world.MAP_Load(12)
			world.PlacePlayer(world.Map.W/2, world.Map.H/2)
			player := world.PLAYER_pActivePlayer
			world.DebugPrepareFight(20, f.act)
			var first *game.Char
			for k := 0; k < 3; k++ {
				monster := world.NewMonster(2)
				monster.Team = game.TeamEnemy
				monster.X, monster.Y = player.X+56+k*14, player.Y-16+k*16
				monster.PX, monster.PY = monster.X, monster.Y
				world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, monster)
				if first == nil {
					first = monster
				}
			}
			if f.act >= 0 {
				world.CHAR_BeginAction(player, first, f.act)
			} else {
				world.CHAR_StartAction(player, first)
			}
			for i := 0; i < f.ticks; i++ {
				world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
			}
			scene.frozen = true
			fmt.Fprintln(os.Stderr, "autoshot fx:", f, "trans", len(world.ACTTRANSSYSTEM_pPool), "top", len(world.EFFECTSYSTEM_pTopList), "dmg", len(world.EFFECTSYSTEM_pDamage))
		})
	}
	steps = append(steps, func(app *App) { // lišta zkratek s ikonami
		scene := gs(app)
		scene.frozen = false
		world := scene.session.World
		player := world.PLAYER_pActivePlayer
		for i, act := range []int{62, 68, 64, 65, 66, 67} {
			player.Skills[act] = 3
			player.Shortcuts[i] = act
		}
		player.MP = 5
	}, func(app *App) { // karta dovedností
		scene := gs(app)
		scene.menu = &charMenu{tab: 1}
	}, func(app *App) { // karta družiny s nastavením AI společníka
		scene := gs(app)
		scene.menu = nil
		scene.session.World.DebugAddCompanion(7, 20)
		scene.menu = &charMenu{tab: 4}
	}, func(app *App) { // okno POPUPMSG
		scene := gs(app)
		scene.menu = nil
		scene.session.World.POPUPMSG_CreateYesNOFromTextData(235, nil)
	})
	return steps
}

// INOTIA3_AUTOSHOT_GOD=1: souboj s Bohem temnoty (God of Darkness, MONDATA 313) z checkpointu
// „Sanctuary Bottom Floor“ – snímky jednotlivých fází (nesmrtelná družina na úrovni bosse 45).
func godSteps() []func(app *App) {
	const godID = 313
	var log []string
	note := func(app *App, s string) {
		world := gs(app).session.World
		line := fmt.Sprintf("t%d %s", world.Tick, s)
		log = append(log, line)
		fmt.Fprintln(os.Stderr, "god:", line)
	}
	lastAct := -1
	// fight – ticky boje, dokud cond neplatí (nejvýš max); události se odklikávají
	fight := func(app *App, max int, what string, cond func(boss *game.Char) bool) {
		world := gs(app).session.World
		gs(app).frozen = true // mezi kroky svět stojí (snímek ukáže právě tento okamžik)
		for i := 0; i < max; i++ {
			if world.EVTSYSTEM_IsActive() {
				if i%2 == 0 {
					world.EVTSYSTEM_PressKey()
				}
			}
			world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Attack: true, Skill: -1})
			boss := world.DebugFindMonster(godID)
			if boss == nil {
				continue
			}
			state, act, hp, inv := game.DebugBossState(boss)
			if act != lastAct && act >= 100 {
				note(app, fmt.Sprintf("boss uses %s (%d) – phase %d, HP %d%%, invincible %v", world.ActName(act), act, state, hp, inv))
			}
			lastAct = act
			if cond(boss) {
				note(app, "→ "+what)
				return
			}
		}
		note(app, "(timeout) "+what)
	}
	isAct := func(acts ...int) func(*game.Char) bool {
		return func(boss *game.Char) bool {
			_, act, _, _ := game.DebugBossState(boss)
			for _, a := range acts {
				if act == a {
					return true
				}
			}
			return false
		}
	}
	return []func(app *App){
		func(app *App) { startGame(app, 0) },
		func(app *App) { // checkpoint před doupětem
			world := gs(app).session.World
			for i, cp := range game.StoryCheckpoints {
				if strings.Contains(cp.Title, "God of Darkness") {
					world.CheatCheckpoint(i)
				}
			}
			for _, member := range world.PartyMembers() {
				world.CheatSetLevel(member, 45)
				world.CheatUnlockSkills(member)
				world.CheatMaxSkills(member)
			}
			world.CheatGod = true
			note(app, "checkpoint: "+world.Res.MapName(world.MAP_nID))
		},
		func(app *App) { // rozhovor s Mind Fissure → Subconscious Dimension
			world := gs(app).session.World
			gs(app).frozen = true
			world.EVTSYSTEM_SetReady(364)
			for i := 0; i < 4000 && world.EVTSYSTEM_IsActive(); i++ {
				world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
				if i%2 == 0 {
					world.EVTSYSTEM_PressKey()
				}
			}
			note(app, "arrived: "+world.Res.MapName(world.MAP_nID))
		},
		func(app *App) {
			fight(app, 600, "phase 1: levitation (115), invincible", func(b *game.Char) bool { s, _, _, inv := game.DebugBossState(b); return s == 1 && inv })
		},
		func(app *App) { fight(app, 600, "mind control (112) on a party member", isAct(112)) },
		func(app *App) { fight(app, 600, "levitating attacks while controlling (114 / 117)", isAct(114, 117)) },
		func(app *App) {
			fight(app, 1500, "control over – descent (116), vulnerable", func(b *game.Char) bool { s, _, _, inv := game.DebugBossState(b); return s == 0 && !inv })
		},
		func(app *App) { fight(app, 600, "phase 0: spine (110)", isAct(110)) },
		func(app *App) { // pod 30 %: vnitřní temnota a zblízka chapadlo
			world := gs(app).session.World
			if boss := world.DebugFindMonster(godID); boss != nil {
				game.DebugSetHPPct(boss, 31)
				game.DebugEndInvincible(boss)
				note(app, "boss HP set to 31%")
			}
			fight(app, 6000, "below 30% – internal darkness (118)", isAct(118))
		},
		func(app *App) { fight(app, 3000, "below 30% – spine / tentacle (110 / 111)", isAct(110, 111)) },
		func(app *App) { // poražení → událost 365
			world := gs(app).session.World
			if boss := world.DebugFindMonster(godID); boss != nil {
				game.DebugSetHPPct(boss, 1)
			}
			fight(app, 3000, "defeated", func(b *game.Char) bool { return !b.Alive() })
			for i := 0; i < 200; i++ {
				world.GAMESTATE_ProcessPlay(game.Input{Dir: -1, Skill: -1})
			}
			os.WriteFile(os.Getenv("INOTIA3_AUTOSHOT")+"/god_log.txt", []byte(strings.Join(log, "\n")+"\n"), 0o644)
		},
	}
}
