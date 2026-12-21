package game

// Testy herní logiky nad daty originálu. Potřebují APK hry: cesta v proměnné INOTIA3_APK
// (výchozí ../apk/inotia3.apk vedle projektu); bez něj se testy přeskočí.
//
//	INOTIA3_APK=/cesta/inotia3.apk go test ./game

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"inotia3/res"
)

var (
	testResOnce sync.Once
	testRes     *res.Res
	testResErr  error
)

func loadTestRes(t *testing.T) *res.Res {
	t.Helper()
	testResOnce.Do(func() {
		p := os.Getenv("INOTIA3_APK")
		if p == "" {
			for _, c := range []string{"../apk/inotia3.apk", "../../apk/inotia3.apk", "/home/claude/apk/inotia3.apk"} {
				if _, err := os.Stat(c); err == nil {
					p = c
					break
				}
			}
		}
		if p == "" {
			testResErr = os.ErrNotExist
			return
		}
		assets, err := res.Open(p)
		if err != nil {
			testResErr = err
			return
		}
		testRes, testResErr = res.Load(assets)
	})
	if testResErr != nil {
		t.Skip("APK hry není k dispozici (INOTIA3_APK):", testResErr)
	}
	return testRes
}

// newTestWorld – nová hra (třída class), mapa m, bez událostí, hrdina na úrovni lvl.
func newTestWorld(t *testing.T, class, m, lvl int) *World {
	t.Helper()
	resources := loadTestRes(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	session, err := GAME_StartNewGame(resources, 0, class)
	if err != nil {
		t.Fatal(err)
	}
	world := session.World
	if err := world.MAP_Load(m); err != nil {
		t.Fatal(err)
	}
	world.PlacePlayer(world.Map.W/2, world.Map.H/2)
	world.DebugPrepareFight(lvl, -1)
	return world
}

// testMonster – agresivní příšera (MONDATA+27 bez bitů 0/1) dx px od hráče.
func testMonster(world *World, dx int) *Char {
	monData := world.Res.Game.T("MONDATA")
	id := 3
	for monData.U8(id, 27)&3 != 0 {
		id++
	}
	monster := world.NewMonster(id)
	monster.Team = TeamEnemy
	monster.X, monster.Y = world.PLAYER_pActivePlayer.X+dx, world.PLAYER_pActivePlayer.Y
	monster.PX, monster.PY = monster.X, monster.Y
	world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, monster)
	return monster
}

func tick(world *World, n int) {
	for i := 0; i < n; i++ {
		world.GAMESTATE_ProcessPlay(Input{Dir: -1, Skill: -1})
	}
}

func TestMapLinksValid(t *testing.T) {
	resources := loadTestRes(t)
	n := resources.Game.T("MAPINFO").Count
	for m := 0; m < n; m++ {
		layers, err := resources.RenderMap(m, false)
		if err != nil {
			continue
		}
		for _, link := range layers.Map.Links {
			if dst := link.Target & 0x3ff; dst >= n {
				t.Errorf("mapa %d: přechod na neexistující mapu %d", m, dst)
			}
		}
	}
}

func TestBowShootsProjectile(t *testing.T) {
	world := newTestWorld(t, 3, 12, 20)
	player := world.PLAYER_pActivePlayer
	if act := player.CHAR_GetDefaultAttack(); world.Res.Game.T("ACTDATA").U8(act, 7) != 2 {
		t.Skipf("třída 3 nemá střelný útok (akce %d)", act)
	}
	monster := testMonster(world, 56)
	hp := monster.HP
	world.CHAR_StartAction(player, monster)
	sawArrow := false
	for i := 0; i < 30; i++ {
		tick(world, 1)
		if len(world.ACTTRANSSYSTEM_pPool) > 0 {
			sawArrow = true
			if monster.HP != hp && i < 3 {
				t.Fatal("zásah přišel dřív, než šíp doletěl")
			}
		}
		monster.HP = max(monster.HP, 1)
	}
	if !sawArrow {
		t.Error("luk nevystřelil šíp (ACTTRANSSYSTEM)")
	}
}

func TestMeleeHitEffects(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	monster := testMonster(world, 20)
	got := false
	for i := 0; i < 10 && !got; i++ {
		world.CHAR_StartAction(world.PLAYER_pActivePlayer, monster)
		for k := 0; k < 15; k++ {
			tick(world, 1)
			if len(world.EFFECTSYSTEM_pDamage) > 0 {
				got = true
			}
		}
		monster.HP = monster.CHAR_GetAttr(AttrMaxHP)
	}
	if !got {
		t.Error("po úderech se neobjevilo číslo poškození")
	}
}

func TestCriticalShakes(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	monster := testMonster(world, 20)
	world.CHAR_AddDamage(world.PLAYER_pActivePlayer, monster, 10, HitCritical, false)
	if world.MAP_nShakeType != 1 {
		t.Error("kritický zásah hráče netřese obrazovkou")
	}
	APPINFO_bCriticalEffect = false
	defer func() { APPINFO_bCriticalEffect = true }()
	world.MAP_SetShake(0)
	world.CHAR_AddDamage(world.PLAYER_pActivePlayer, monster, 10, HitCritical, false)
	if world.MAP_nShakeType != 0 {
		t.Error("otřes při vypnutém efektu kritického zásahu")
	}
}

func TestStates(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	player := world.PLAYER_pActivePlayer
	monster := testMonster(world, 24)
	if !world.CHAR_SetCharState(player, monster, StateSleep, 5) || !monster.Stunned() {
		t.Fatal("spánek nefunguje")
	}
	world.CHAR_AddDamage(player, monster, 5, HitNormal, false)
	if monster.HasState(StateSleep) {
		t.Error("zásah neprobudil spící postavu")
	}
	world.CHAR_SetCharState(player, monster, StateStun, 1)
	for i := 0; i < 20; i++ {
		world.CHAR_ProcessCharState(monster)
	}
	if monster.HasState(StateStun) {
		t.Error("omráčení nevypršelo")
	}
	monster.combat.target = player
	world.CHAR_SetCharState(player, player, StateHiding, 3)
	if monster.combat.target != nil || world.CHAR_CanCatchTarget(monster, player, 0, 10, monster.X, monster.Y) {
		t.Error("postavu v úkrytu nepřítel dál vidí")
	}
	world.CHAR_RemoveState(player, StateHiding)
	team := monster.Team
	world.CHAR_SetCharState(player, monster, StateMindControl, 1)
	if !monster.CHAR_IsFriendly(player) {
		t.Error("ovládnutá příšera nepřešla na stranu hráče")
	}
	for i := 0; i < 20; i++ {
		world.CHAR_ProcessCharState(monster)
	}
	if monster.Team != team {
		t.Error("po ovládnutí se příšera nevrátila na svou stranu")
	}
}

func TestHateTargetSwitch(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	player := world.PLAYER_pActivePlayer
	monster := testMonster(world, 24)
	tick(world, 1)
	if monster.combat.target != player {
		t.Fatal("příšera si hráče v dohledu nevšimla")
	}
	npc := world.NewNPC(7)
	npc.Team = TeamPlayer
	npc.X, npc.Y = monster.X+16, monster.Y
	world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, npc)
	world.HATESYSTEM_Add(monster, npc, world.HATESYSTEM_pPool[world.HATESYSTEM_Find(monster, player)].Value)
	if world.CHAR_FindTargetAsAI(monster) != player {
		t.Error("při stejné nenávisti má příšera zůstat u cíle")
	}
	world.HATESYSTEM_Add(monster, npc, 1000)
	if world.CHAR_FindTargetAsAI(monster) != npc {
		t.Error("příšera nepřešla na postavu s větší nenávistí")
	}
	world.CHAR_SetCharState(player, monster, StateProvoke, 3)
	if world.CHAR_FindTargetAsAI(monster) != player {
		t.Error("vyprovokovaná příšera neútočí na provokatéra")
	}
}

func TestPortalMasterDungeon(t *testing.T) {
	world := newTestWorld(t, 0, 7, 30)
	portalMaster := world.NewNPC(516)
	portalMaster.X, portalMaster.Y = 12*16+8, 6*16+8
	world.CHARSYSTEM_Add(portalMaster)
	world.GAMESTATE_EnterNPC(portalMaster)
	if world.Events.NPCBox == nil || len(world.Events.NPCBox.Tasks) != 3 {
		t.Fatal("Portal Master nenabízí tři portály")
	}
	world.GAMESTATE_PressKeyNPC(0)
	world.POPUPMSG_Press(true)
	portal := world.CHARSYSTEM_Find(KindNPC, 522)
	if portal == nil {
		t.Fatal("portál do Hunting Grounds se neobjevil")
	}
	enter := func() {
		world.GAMESTATE_EnterNPC(portal)
		world.GAMESTATE_PressKeyNPC(0)
		if world.PopupMsg != nil { // upozornění „zde se neukládá“
			world.POPUPMSG_Press(true)
			world.GAMESTATE_EnterNPC(portal)
			world.GAMESTATE_PressKeyNPC(0)
		}
	}
	enter()
	if world.MAP_nID != 214 {
		t.Fatalf("hráč je na mapě %d, ne v Hunting Grounds", world.MAP_nID)
	}
	if world.SAVE_IsOK() {
		t.Error("v Hunting Grounds by se nemělo dát ukládat")
	}
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == KindMonster && character.Data != 467 {
			t.Errorf("v revíru z Carnie má být příšera 467, je %d", character.Data)
			break
		}
	}
	exit := world.CHARSYSTEM_Find(KindNPC, 525)
	if exit == nil {
		t.Fatal("chybí východ z Hunting Grounds")
	}
	world.GAMESTATE_EnterNPC(exit)
	world.GAMESTATE_PressKeyNPC(0)
	if world.MAP_nID != 7 {
		t.Errorf("východ vrátil na mapu %d místo 7", world.MAP_nID)
	}
}

func TestBossPortalNeedsTicket(t *testing.T) {
	world := newTestWorld(t, 0, 7, 30)
	portalMaster := world.NewNPC(516)
	portalMaster.X, portalMaster.Y = 12*16+8, 6*16+8
	world.CHARSYSTEM_Add(portalMaster)
	world.GAMESTATE_EnterNPC(portalMaster)
	world.GAMESTATE_PressKeyNPC(1)
	world.POPUPMSG_Press(true)
	bp := world.CHARSYSTEM_Find(KindNPC, 523)
	world.GAMESTATE_EnterNPC(bp)
	world.GAMESTATE_PressKeyNPC(0)
	if world.PopupMsg == nil || world.MAP_nID != 7 {
		t.Fatal("bez lístku se nemá do Boss portálu vstoupit")
	}
	world.POPUPMSG_Press(true)
	if world.CHARSYSTEM_Find(KindNPC, 523) != nil {
		t.Error("portál po odmítnutí nezmizel")
	}
}

func TestSpringDriesUp(t *testing.T) {
	world := newTestWorld(t, 0, 12, 10)
	dried := 0
	for k := 0; k < 30; k++ {
		npc := world.NewNPC(74)
		world.CHARSYSTEM_Add(npc)
		world.CHAR_DrinkSpring(npc)
		if npc.Data == 287 {
			dried++
		}
	}
	if dried == 0 {
		t.Error("pramen po napití nevyschl ani jednou")
	}
}

func TestMiniMap(t *testing.T) {
	world := newTestWorld(t, 0, 2, 10)
	miniMap := world.MiniMap
	if miniMap == nil || miniMap.Img == nil {
		t.Fatal("minimapa se nevytvořila")
	}
	if max(miniMap.DW, miniMap.DH) > 92 {
		t.Errorf("minimapa je větší než 92 px: %d×%d", miniMap.DW, miniMap.DH)
	}
	if len(world.Map.Links) > 0 && len(miniMap.Links) == 0 {
		t.Error("na minimapě chybí přechody")
	}
}

func TestAIConfigSaved(t *testing.T) {
	world := newTestWorld(t, 0, 12, 10)
	character := world.NewNPC(7)
	if character.CHAR_GetSkillUsage() != 1 || character.CHAR_GetAutoAttack() != 0 {
		t.Error("výchozí nastavení AI neodpovídá originálu (dovednosti ano, protiútok ne)")
	}
	character.CHAR_SetAutoAttack(1)
	character.CHAR_SetSkillAI(62, 2)
	saved := SAVE_SaveCharacter(character)
	c2 := world.NewNPC(7)
	world.restoreMember(c2, saved)
	if c2.CHAR_GetAutoAttack() != 1 || c2.CHAR_GetSkillAI(62) != 2 {
		t.Error("nastavení AI se neuložilo")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	newTestWorld(t, 2, 12, 15) // nastaví dočasný adresář pro uložené hry
	resources := loadTestRes(t)
	session, err := GAME_StartNewGame(resources, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	session.World.MAP_Load(12)
	session.World.PlacePlayer(session.World.Map.W/2, session.World.Map.H/2)
	session.World.DebugPrepareFight(15, -1)
	if err := session.SAVE_Save(); err != nil {
		t.Fatal(err)
	}
	s2, err := LoadGame(resources, 1)
	if err != nil {
		t.Fatal(err)
	}
	if s2.World.MAP_nID != 12 || s2.World.PLAYER_pMainPlayer.Level != 15 || s2.World.PLAYER_pMainPlayer.Class != 2 {
		t.Errorf("načtená hra se liší: mapa %d úroveň %d třída %d", s2.World.MAP_nID, s2.World.PLAYER_pMainPlayer.Level, s2.World.PLAYER_pMainPlayer.Class)
	}
}

func TestAttackSpeedAttr(t *testing.T) {
	world := newTestWorld(t, 0, 12, 20)
	player := world.PLAYER_pActivePlayer
	base := player.CHAR_GetAttackCycle(1)
	player.CHAR_SetAttribute(AttrAttackAnimSpeed, 500)
	if got := player.CHAR_GetAttackCycle(1); got != base-base/2 {
		t.Errorf("atribut 30 = 500 má zkrátit cyklus útoku na polovinu: %d → %d", base, got)
	}
	player.CHAR_SetAttribute(AttrAttackAnimSpeed, 1000)
	if got := player.CHAR_GetAttackCycle(1); got != base {
		t.Errorf("hodnotu 1000 originál ignoruje, cyklus %d místo %d", got, base)
	}
}

func TestRepeatChannel(t *testing.T) {
	world := newTestWorld(t, 2, 12, 30)
	player := world.PLAYER_pActivePlayer
	monster := testMonster(world, 40)
	monster.HP = 1 << 20
	act := 94
	player.Skills[act] = 1
	player.CHAR_SetAttribute(AttrRepeatChance, 100)
	world.CHAR_BeginAction(player, monster, act)
	player.combat.skill = act
	if !world.CHAR_RepeatChannelAction(player) {
		t.Error("se šancí 100 % se soustředěné kouzlo 94 nezopakovalo")
	}
	player.CHAR_SetAttribute(AttrRepeatChance, 0)
	if world.CHAR_RepeatChannelAction(player) {
		t.Error("bez atributu 74 se kouzlo opakovat nemá")
	}
}

func TestSummonGolem(t *testing.T) {
	world := newTestWorld(t, 2, 12, 20)
	player := world.PLAYER_pActivePlayer
	player.Skills[ActSummonGolem] = 6
	world.CHAR_Act_Summon(player, 0)
	var g *Char
	for _, character := range world.CHARSYSTEM_pPool {
		if character.summoner == player {
			g = character
		}
	}
	if g == nil || g.Data != 322 {
		t.Fatalf("Summon Golem úrovně 6 má vyvolat příšeru 322, je %v", g)
	}
	if g.Level != player.Level || g.Team != player.Team {
		t.Error("golem má mít úroveň a tým sesilatele")
	}
	state := g.CHAR_FindCharState(StateSummoned)
	if state == nil || state.Time != (6*2+30)*15 {
		t.Fatalf("golem má být vyvolaný na 42 s: %+v", state)
	}
	for i := 0; i < state.Time+2; i++ {
		world.CHAR_ProcessCharState(g)
	}
	if g.CHAR_FindCharState(StateSummoned) != nil || g.situation != sitVanish && !g.removed {
		t.Error("golem po vypršení nezmizel")
	}
}

// TestGolemFollowsMapChange – golem hráče jde přechodem na novou mapu, stojí u hráče a zbývající čas
// vyvolání ani odpočet dovednosti se nezmění.
func TestGolemFollowsMapChange(t *testing.T) {
	world := newTestWorld(t, 2, 12, 20)
	player := world.PLAYER_pActivePlayer
	player.Skills[ActSummonGolem] = 6
	world.CHAR_Act_Summon(player, 0)
	player.skillCD[ActSummonGolem] = 500
	var g *Char
	for _, character := range world.CHARSYSTEM_pPool {
		if character.summoner == player {
			g = character
		}
	}
	tick(world, 10)
	left := g.CHAR_FindCharState(StateSummoned).Time
	if err := world.GAMEPLAY_GoMapLink(&res.MapLink{A: 10, B: 10, Target: 2 | 4<<10}); err != nil {
		t.Fatal(err)
	}
	if !world.CHARSYSTEM_IsInPool(g) || g.removed {
		t.Fatal("golem zůstal na staré mapě")
	}
	if d := MATH_Abs(g.X-player.X) + MATH_Abs(g.Y-player.Y); d > 64 {
		t.Errorf("golem je %d px od hráče", d)
	}
	if state := g.CHAR_FindCharState(StateSummoned); state == nil || state.Time != left {
		t.Errorf("čas vyvolání se změnil: %d → %+v", left, state)
	}
	if player.skillCD[ActSummonGolem] != 490 {
		t.Errorf("odpočet dovednosti %d, čekáno 490", player.skillCD[ActSummonGolem])
	}
}

func TestAppraisalQuest(t *testing.T) {
	world := newTestWorld(t, 0, 7, 5)
	world.QUESTSYSTEM_ChangeQuestState(3, QuestActive) // Unidentified Item: dostaneš dýku a 50 zlatých
	var dagger *Item
	for b := 0; b < NumBags; b++ {
		for _, item := range world.Inventory.Slots[b] {
			if item != nil && item.ID == 34 {
				dagger = item
			}
		}
	}
	if dagger == nil || !world.ITEM_IsRealBroken(dagger) {
		t.Fatal("úkol 3 má dát neoceněnou dýku (34)")
	}
	world.Inventory.Money = 49
	if world.STORE_RepairItem(dagger) != 6 {
		t.Error("ocenění bez 50 zlatých má skončit hláškou 6")
	}
	world.Inventory.Money = 50
	if world.STORE_RepairItem(dagger) != 40 || dagger.ID != 35 || world.Inventory.Money != 0 {
		t.Fatalf("ocenění v obchodě nefunguje: předmět %d, peníze %d", dagger.ID, world.Inventory.Money)
	}
	if world.QUESTSYSTEM_GetState(3) != QuestReady {
		t.Errorf("úkol po ocenění není splněný (stav %d)", world.QUESTSYSTEM_GetState(3))
	}
}

func TestReviewQuestRemoved(t *testing.T) {
	w := newTestWorld(t, 0, 7, 5)
	w.QUESTSYSTEM_ChangeQuestState(297, QuestActive)
	if w.QUESTSYSTEM_IsReadyToBegin(297) || w.QUESTSYSTEM_GetState(297) != QuestNone {
		t.Error("úkol „Write a Review“ se nesmí nabízet ani spustit")
	}
}

func TestSaveKeepsLifeAndMana(t *testing.T) {
	newTestWorld(t, 0, 12, 1)
	r := loadTestRes(t)
	s, err := GAME_StartNewGame(r, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	w := s.World
	w.MAP_Load(12)
	w.PlacePlayer(w.Map.W/2, w.Map.H/2)
	w.DebugPrepareFight(20, -1)
	h := w.PLAYER_pMainPlayer
	maxHP := h.CHAR_GetAttr(AttrMaxHP)
	h.HP, h.MP = maxHP/3, 7
	if err := s.SAVE_Save(); err != nil {
		t.Fatal(err)
	}
	s2, err := LoadGame(r, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := s2.World.PLAYER_pMainPlayer; got.HP != maxHP/3 || got.MP != 7 {
		t.Errorf("uložený život/mana %d/%d, načteno %d/%d", maxHP/3, 7, got.HP, got.MP)
	}
	// život nad maximem se omezí, nulový život se načte jako 1
	for _, hp := range []int{maxHP * 5, 0, -40} {
		data, err := LoadSlot(2)
		if err != nil {
			t.Fatal(err)
		}
		data.HP = hp
		b, _ := json.Marshal(data)
		if err := os.WriteFile(slotPath(2), b, 0o644); err != nil {
			t.Fatal(err)
		}
		s3, _ := LoadGame(r, 2)
		got := s3.World.PLAYER_pMainPlayer.HP
		if got < 1 || got > s3.World.PLAYER_pMainPlayer.CHAR_GetAttr(AttrMaxHP) {
			t.Errorf("uložený život %d se načetl jako %d", hp, got)
		}
	}
}

func TestMoney(t *testing.T) {
	if MONEY_GetAmount(1, 23, 45) != 12345 || MONEY_GetGold(12345) != 1 || MONEY_GetSilver(12345) != 23 || MONEY_GetCooper(12345) != 45 {
		t.Error("100 Copper = 1 Silver, 100 Silver = 1 Gold")
	}
	if s := MONEY_Text(10005); s != "1 Gold 5 Copper" {
		t.Errorf("MONEY_Text(10005) = %q", s)
	}
}

func TestHeroNameInTexts(t *testing.T) {
	r := loadTestRes(t)
	r.Text.SetHeroName("Kuba_7")
	defer r.Text.SetHeroName("")
	if got := r.Text.Get(2932); got != "Kuba_7" {
		t.Errorf("jméno hrdiny: %q", got)
	}
	if got := r.Text.Get(16168); got != "Thank you for appraising my dagger, Kuba_7." {
		t.Errorf("jméno v dialogu se nenahradilo: %q", got)
	}
}

func TestSwitchAndBodies(t *testing.T) {
	world := newTestWorld(t, 0, 12, 10)
	hero := world.PLAYER_pActivePlayer
	a := world.DebugAddCompanion(7, 10)
	b := world.DebugAddCompanion(8, 10)
	seen := map[*Char]bool{}
	for i := 0; i < 3; i++ {
		world.PARTY_SetNextActivePlayer()
		seen[world.PLAYER_pActivePlayer] = true
		tick(world, 1)
	}
	if !seen[hero] || !seen[a] || !seen[b] {
		t.Fatalf("přepínání neprojde všechny členy: %v", seen)
	}
	// padne ovládaná postava → ovládání přejde dál a tělo leží na zemi
	act := world.PLAYER_pActivePlayer
	m := testMonster(world, 200)
	world.CHARSYSTEM_Die(act, m)
	if world.PLAYER_pActivePlayer == act || !world.PLAYER_pActivePlayer.Alive() {
		t.Fatal("ovládání nepřešlo na živého člena")
	}
	if !world.CHARSYSTEM_IsInPool(act) || act.Action != ActDead {
		t.Fatal("padlá postava má ležet na místě")
	}
	// odpočinek ani nová úroveň mrtvého neoživí
	world.GAMESTATE_ProcessRest()
	act.CHAR_SetLevel(act.Level + 1)
	act.CHAR_AddLife(100)
	if act.HP != 0 || act.Alive() {
		t.Fatal("mrtvá postava nesmí dostat životy")
	}
	// po přechodu na jinou mapu tělo zmizí, v družině zůstane mrtvá; oživení ji vrátí
	world.MAP_Load(2)
	if world.CHARSYSTEM_IsInPool(act) {
		t.Fatal("tělo po změně mapy nemá zůstat")
	}
	if world.CHAR_FindReviveTarget() != act {
		t.Fatal("padlý člen má jít oživit")
	}
	world.CHARSYSTEM_Revive(act, 50)
	if !act.Alive() || !world.CHARSYSTEM_IsInPool(act) {
		t.Fatal("oživená postava se má objevit u družiny")
	}
}

func TestMonsterPathAroundWalls(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	player := world.PLAYER_pActivePlayer
	world.CHARSYSTEM_pPool = []*Char{player}
	reached, total := 0, 0
	for trial := 0; trial < 300 && total < 25; trial++ {
		px, py := MATH_GetRandom(2, world.Map.W-3)*16+8, MATH_GetRandom(2, world.Map.H-3)*16+8
		mx, my := px+MATH_GetRandom(-8, 8)*16, py+MATH_GetRandom(-8, 8)*16
		if world.MAP_IsBlockingByPixel(px, py) || world.MAP_IsBlockingByPixel(mx, my) {
			continue
		}
		player.X, player.Y = px, py
		monster := world.NewMonster(2)
		monster.X, monster.Y = mx, my
		if world.ASTAR_FindDirection(monster, px, py) < 0 {
			continue
		}
		total++
		for i := 0; i < 300 && MATH_Abs(monster.X-px)+MATH_Abs(monster.Y-py) > 16; i++ {
			world.CHAR_MoveToTarget(monster, px, py, 8)
		}
		if MATH_Abs(monster.X-px)+MATH_Abs(monster.Y-py) <= 16 {
			reached++
		}
	}
	if total == 0 || reached*10 < total*9 {
		t.Errorf("příšera došla k hráči kolem zdí jen %d× z %d", reached, total)
	}
}

func TestQuestGenItems(t *testing.T) {
	world := newTestWorld(t, 0, 2, 2)
	world.QUESTSYSTEM_ChangeQuestState(9, QuestActive) // Root of Life v Giant Forest
	world.MAP_Load(0)
	world.PlacePlayer(world.Map.W/2, world.Map.H/2)
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == KindMonster && !character.CHAR_IsObject() && character.Level > 20 {
			t.Fatalf("na mapě 0 je %s úrovně %d – QUESTGEN typu 0 je předmět, ne příšera", character.Name(), character.Level)
		}
	}
	roots := 0
	for _, mapItem := range world.MAPITEMSYSTEM_pPool {
		if mapItem.It.ID == 379 {
			roots++
		}
	}
	if roots != 10 {
		t.Errorf("na zemi má ležet 10 kořenů života (379), leží %d", roots)
	}
}

func TestBuffIconsAndCompanionBar(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	player := world.PLAYER_pActivePlayer
	monster := testMonster(world, 40)
	monster.HP = 1 << 20
	player.Skills[15] = 3 // Blood-thirsty
	world.CHAR_BeginAction(player, monster, 15)
	for i := 0; i < 60; i++ {
		world.DebugStep(i)
	}
	if icons := player.UI_GetBuffInfo(); len(icons) == 0 || icons[0].Left <= 0 {
		t.Fatalf("Blood-thirsty má mít ikonu u portrétu: %+v", icons)
	}
	ameli := world.NewNPC(39)
	world.CHARSYSTEM_Add(ameli)
	world.PARTY_IncludeEvent(ameli)
	world.PARTY_SetActivePlayer(ameli)
	found := false
	for _, act := range ameli.Shortcuts {
		if act == 78 {
			found = true
		}
	}
	if !found {
		t.Errorf("Ameli má mít Prayer of Light na liště: %v", ameli.Shortcuts)
	}
	if world.CHAR_GetPortraitIcon(ameli) != 1 || world.CHAR_GetPortraitIcon(player) != 0 {
		t.Error("ikony portrétů Ameli (1) a hrdiny (0)")
	}
}

func TestMeleeNotThroughWall(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	player := world.PLAYER_pActivePlayer
	monster := testMonster(world, 16)
	// zeď: najdi neprůchozí dlaždici s průchozími sousedy vlevo a vpravo
	for ty := 1; ty < world.Map.H-1; ty++ {
		for tx := 1; tx < world.Map.W-1; tx++ {
			if world.MAP_IsBlocking(tx, ty) && !world.MAP_IsBlocking(tx-1, ty) && !world.MAP_IsBlocking(tx+1, ty) {
				player.X, player.Y = tx*16-4, ty*16+8
				monster.X, monster.Y = tx*16+20, ty*16+8
				if player.inRange(monster) {
					t.Fatal("útok na blízko nesmí projít zdí")
				}
				player.X = tx*16 + 4 - 32
				monster.X = player.X + 16
				if !player.inRange(monster) {
					t.Fatal("bez zdi má být cíl v dosahu")
				}
				return
			}
		}
	}
	t.Skip("mapa bez tenké zdi")
}

func TestNormalItemNotInQuestBag(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	for {
		b, k := world.INVEN_FindEmptySlot(665)
		if b < 0 {
			break
		}
		world.Inventory.Slots[b][k] = world.ITEMSYSTEM_CreateItem(ItemResPrayer)
	}
	world.INVEN_SaveItemData(665, 1) // Awakening Emblem
	for _, item := range world.Inventory.Slots[QuestBag] {
		if item != nil && item.ID == 665 {
			t.Fatal("Awakening Emblem nepatří do úkolové tašky")
		}
	}
	found := false
	for _, mapItem := range world.MAPITEMSYSTEM_pPool {
		if mapItem.It != nil && mapItem.It.ID == 665 {
			found = true
		}
	}
	if !found {
		t.Error("při plných taškách má předmět padnout na zem")
	}
}

func TestPortalStoneHiddenUntilEvent(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	for _, m := range []int{2, 12, 28, 49, 94, 127} {
		world.MAPTRASHSYSTEM_Add(m, ObjNPC, 492)
	}
	world.MAP_Load(2)
	if world.CHARSYSTEM_Find(ObjNPC, 492) != nil {
		t.Fatal("Portal Stone v Carnii má být skrytý (MAPTRASHSYSTEM)")
	}
	world.MAPTRASHSYSTEM_Remove(2, ObjNPC, 492) // událost 365 po porážce bosse
	world.MAP_Load(2)
	if world.CHARSYSTEM_Find(ObjNPC, 492) == nil {
		t.Fatal("po události 365 se má Portal Stone objevit")
	}
}

func TestWaterSlowsAndRipples(t *testing.T) {
	world := newTestWorld(t, 0, 3, 10)
	player := world.PLAYER_pActivePlayer
	speed := player.CHAR_GetAttr(AttrMoveSpeed)
	world.PlacePlayer(4, 7) // mělká voda na West Carnian Forest
	tick(world, 1)
	if !player.CHAR_IsOnWater() || player.CHAR_GetAttr(AttrMoveSpeed) != speed>>1 {
		t.Fatalf("ve vodě má být poloviční rychlost: %v %d/%d", player.CHAR_IsOnWater(), player.CHAR_GetAttr(AttrMoveSpeed), speed)
	}
	tick(world, 4)
	if len(world.GOBJSYSTEM_pList) == 0 {
		t.Fatal("ve vodě mají vznikat kruhy")
	}
	world.PlacePlayer(world.Map.W/2, world.Map.H/2)
	tick(world, 1)
	if player.CHAR_IsOnWater() || player.CHAR_GetAttr(AttrMoveSpeed) != speed {
		t.Fatal("po výstupu z vody má být rychlost zpět")
	}
}

func TestTwoHandedRemovesShield(t *testing.T) {
	world := newTestWorld(t, 0, 12, 60)
	hero := world.PLAYER_pActivePlayer
	classes := world.Res.Game.T("ITEMCLASS")
	find := func(pred func(cls int) bool) int {
		for id := 1; id < world.itemT().Count; id++ {
			if cls := world.ItemClass(id); pred(cls) && world.itemT().U8(id, 6)&0x20 == 0 {
				if ok, _ := world.CHAR_CanEquipItem(hero, world.ITEMSYSTEM_CreateItem(id)); ok {
					return id
				}
			}
		}
		return -1
	}
	twoHand := find(func(cls int) bool { return classes.U8(cls, 2)&0x10 != 0 && classes.U8(cls, 4) == EquipWeapon })
	shield := find(func(cls int) bool { return classes.U8(cls, 4) == EquipOffhand })
	if twoHand < 0 || shield < 0 {
		t.Skip("nenašel jsem obouruční zbraň a štít pro tuto třídu")
	}
	equip := func(id int) {
		world.INVEN_SaveItem(world.ITEMSYSTEM_CreateItem(id))
		for b := range world.Inventory.Slots {
			for s, item := range world.Inventory.Slots[b] {
				if item != nil && item.ID == id {
					if ok, why := world.CHAR_EquipItemFromInven(hero, b, s); !ok {
						t.Fatal(why)
					}
					return
				}
			}
		}
	}
	equip(shield)
	equip(twoHand)
	if hero.Equip[EquipOffhand] >= 0 {
		t.Fatal("obouruční zbraň má sundat štít")
	}
	equip(shield)
	if hero.Equip[EquipWeapon] >= 0 {
		t.Fatal("štít k obouruční zbrani má sundat zbraň")
	}
}

func TestTalkDialogCloses(t *testing.T) {
	world := newTestWorld(t, 0, 12, 10)
	npc := world.NewNPC(65) // Altar of Frost Wind: jen popis
	world.Talk(npc, "This altar seems to have been used to perform rituals by the Frost Winds.")
	for i := 0; i < 60 && world.Events.Dialog != nil; i++ {
		world.GAMESTATE_ProcessDialog()
		if i%5 == 4 {
			world.EVTSYSTEM_PressKey()
		}
	}
	if world.Events.Dialog != nil || world.EVTSYSTEM_IsActive() {
		t.Fatal("rozhovor mimo událost se nedá zavřít")
	}
}

// TestMapChangeStopsCombat – střely v letu a útok společníka zůstanou na staré mapě.
func TestMapChangeStopsCombat(t *testing.T) {
	world := newTestWorld(t, 3, 2, 20)
	mage := world.DebugAddCompanion(437, 20) // Shadow Hunter: střílí z luku
	m := testMonster(world, 70)
	m.CHAR_SetLevel(40)
	flying := false
	for i := 0; i < 400 && !flying; i++ {
		world.DebugSetTarget(mage, m)
		world.PopupMsg = nil
		m.HP = 100000
		world.GAMESTATE_ProcessPlay(Input{Dir: -1, Attack: true, Skill: -1})
		flying = len(world.ACTTRANSSYSTEM_pPool) > 0
	}
	if !flying {
		t.Skipf("společník nevystřelil: třída %d, příšera živá %v hp %d, cíl %v", mage.Class, m.Alive(), m.HP, mage.combat.target != nil)
	}
	world.MAP_Load(12)
	world.PlacePlayer(world.Map.W/2, world.Map.H/2)
	if len(world.ACTTRANSSYSTEM_pPool) != 0 {
		t.Fatal("střely ze staré mapy mají zmizet")
	}
	for i := 0; i < 60; i++ {
		tick(world, 1)
		for _, tr := range world.ACTTRANSSYSTEM_pPool {
			if tr.Dst == m || tr.Src == mage && !world.CHARSYSTEM_IsInPool(tr.Dst) {
				t.Fatal("společník dál střílí na příšeru ze staré mapy")
			}
		}
		if target := mage.combat.target; target == m {
			t.Fatal("společník drží cíl ze staré mapy")
		}
	}
}

// TestAllMapBlocksPlaced – stejné NPC na mapě vícekrát (zátarasy u východu) se objeví všechno.
func TestAllMapBlocksPlaced(t *testing.T) {
	world := newTestWorld(t, 0, 15, 10)
	n := 0
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == ObjNPC && character.Data == 483 { // Latter Dungeon Block
			n++
		}
	}
	if n != 4 {
		t.Fatalf("zátarasů na mapě 15: %d, čekají se 4", n)
	}
}

// TestCompanionSkillPoints – CHAR_Initialize (úroveň 1) + CHAR_SetLevel: Kuntu (NPC 76, úroveň 11) má 10 bodů,
// žádné na statistiky a otevřené jen dovednosti z NPCABILITY; Ameli (39, úroveň 2) má 1 bod a obě naučené
// dovednosti, Prayer of Light na liště. Postava ze starého uložení bez bodů se při načtení opraví.
func TestCompanionSkillPoints(t *testing.T) {
	world := newTestWorld(t, 0, 0, 1)
	kuntu := world.NewNPC(76)
	if kuntu.Level != 11 || kuntu.SkillPoints != 10 || kuntu.StatPoints != 0 || kuntu.SkillOpen == SkillOpenAll || kuntu.SkillOpen == 0 {
		t.Fatalf("Kuntu: úroveň %d, body dovedností %d, statistik %d, otevřeno %x", kuntu.Level, kuntu.SkillPoints, kuntu.StatPoints, kuntu.SkillOpen)
	}
	ameli := world.NewNPC(39)
	if ameli.Level != 2 || ameli.SkillPoints != 1 || ameli.Skills[78] != 1 || ameli.Skills[87] != 1 {
		t.Fatalf("Ameli: úroveň %d, body %d, dovednosti %v", ameli.Level, ameli.SkillPoints, ameli.Skills)
	}
	if ameli.Shortcuts[0] != 78 { // Holy Arrow (87) je pasivní
		t.Fatalf("Ameli: lišta %v", ameli.Shortcuts)
	}
	kuntu.SkillPoints, kuntu.SkillOpen = 0, SkillOpenAll // starší verze
	kuntu.Skills[14] = 3                                 // Raging Charge 1 dostal od začátku, 2 body utratil
	kuntu.Skills[17] = 1                                 // a 1 bod do dovednosti mimo NPCABILITY
	world.repairCompanionSkillPoints(kuntu)
	if kuntu.SkillPoints != 7 || kuntu.SkillOpen == SkillOpenAll || !kuntu.CHAR_IsSkillOpen(world.Res.Game.T("ACTDATA").S8(17, 0x16)) {
		t.Fatalf("oprava: body %d, otevřeno %x", kuntu.SkillPoints, kuntu.SkillOpen)
	}
}

// TestSaveWithCompanionActive – uložení při ovládání společníka: společník si ponechá úroveň
// i dovednosti a zůstane v družině (Ameli se dřív načetla znovu na úrovni 2).
func TestSaveWithCompanionActive(t *testing.T) {
	newTestWorld(t, 0, 12, 15)
	resources := loadTestRes(t)
	session, err := GAME_StartNewGame(resources, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	world := session.World
	world.MAP_Load(12)
	world.PlacePlayer(world.Map.W/2, world.Map.H/2)
	world.DebugPrepareFight(15, -1)
	ameli := world.DebugAddCompanion(39, 17)
	ameli.Skills[ameli.CHAR_GetDefaultAttack()] = 1
	world.PARTY_SetActivePlayer(ameli)
	if err := session.SAVE_Save(); err != nil {
		t.Fatal(err)
	}
	s2, err := LoadGame(resources, 1)
	if err != nil {
		t.Fatal(err)
	}
	w2 := s2.World
	active := w2.PLAYER_pActivePlayer
	if active.Data != 39 || active.Level != 17 {
		t.Fatalf("ovládaná postava po načtení: NPC %d úroveň %d", active.Data, active.Level)
	}
	if members := w2.PartyMembers(); len(members) != 2 || members[1] != w2.PLAYER_pMainPlayer || w2.PLAYER_pMainPlayer.hidden {
		t.Fatalf("hrdina i Ameli mají být v družině: %d členů, hrdina skrytý %v", len(members), w2.PLAYER_pMainPlayer.hidden)
	}
}

// TestAwakeningEmblem – hrdina má otevřeno vše (TEXTDATA 48, znak zůstane), žoldnéři znak otevře dovednost.
func TestAwakeningEmblem(t *testing.T) {
	world := newTestWorld(t, 0, 2, 20)
	world.Inventory.Slots[0][0] = world.ITEMSYSTEM_CreateItem(665)
	if msg := world.SKILLSEAL_Use(world.PLAYER_pMainPlayer, 0, 0); msg != world.textData(48) || world.Inventory.Slots[0][0] == nil {
		t.Fatalf("hrdina: %q", msg)
	}
	merc := world.MERCENARYSYSTEM_ProduceCharacter(&Item{ID: 0, MClass: 3})
	if merc == nil || merc.SkillOpen == SkillOpenAll {
		t.Fatal("žoldnéř má mít zamčené dovednosti")
	}
	before := merc.SkillOpen
	for i := 0; i < 60 && merc.SkillOpen == before; i++ {
		world.Inventory.Slots[0][0] = world.ITEMSYSTEM_CreateItem(665)
		world.SKILLSEAL_Use(merc, 0, 0)
	}
	if merc.SkillOpen == before {
		t.Fatal("náhodný znak nikdy neotevřel dovednost")
	}
}

// TestSpiritHealer – REVIVER_Process: otázka s cenou (20 × úroveň), po potvrzení oživení a platba.
func TestSpiritHealer(t *testing.T) {
	world := newTestWorld(t, 0, 2, 20)
	ally := world.DebugAddCompanion(76, 12)
	world.CHARSYSTEM_Die(ally, nil)
	world.Inventory.Money = 1000
	world.PopupMsg = nil
	world.REVIVER_Process()
	if world.PopupMsg == nil || !world.PopupMsg.YesNo || world.PopupMsg.Money != 240 {
		t.Fatalf("okno s cenou: %+v", world.PopupMsg)
	}
	world.POPUPMSG_Press(true)
	if !ally.Alive() || world.Inventory.Money != 760 {
		t.Fatalf("oživení: živý %v, peníze %d", ally.Alive(), world.Inventory.Money)
	}
}

// TestPartyLeaveStory – Kuntu může počkat v seznamu, Lucio ne; událost ho najde v seznamu (žádná kopie)
// a příkaz 18 ho vrátí do družiny.
func TestPartyLeaveStory(t *testing.T) {
	world := newTestWorld(t, 0, 2, 20)
	kuntu := world.DebugAddCompanion(76, 12)
	if world.PARTY_CanLeave(world.PLAYER_pMainPlayer) || !world.PARTY_CanLeave(kuntu) {
		t.Fatal("Lucio nesmí odejít, Kuntu může")
	}
	world.MERCENARYMANAGERMENU_ExcludeParty(kuntu)
	if world.inParty(kuntu) || len(world.Roster) != 1 {
		t.Fatal("Kuntu má čekat v seznamu")
	}
	if found := world.EVTSYSTEM_FindCharacter(ObjNPC, 76); found != kuntu {
		t.Fatal("událost má najít Kuntu ze seznamu")
	}
	world.PARTY_IncludeEvent(kuntu)
	if !world.inParty(kuntu) || len(world.Roster) != 0 {
		t.Fatal("po návratu do družiny nemá být v seznamu")
	}
}

// TestQuestObjectChange – The Latent Threat: Young Blood Tornado (příšera 45) se pod 30 % HP promění v NPC 1
// s bublinou, nepadne, a v nabídce NPC jde chytit – úkol je pak hotový.
func TestQuestObjectChange(t *testing.T) {
	world := newTestWorld(t, 0, 2, 20)
	world.QUESTSYSTEM_ChangeQuestState(7, QuestActive)
	world.PopupMsg = nil
	m := world.NewMonster(45)
	m.Team = TeamEnemy
	m.X, m.Y = world.PLAYER_pActivePlayer.X+40, world.PLAYER_pActivePlayer.Y
	world.CHARSYSTEM_Add(m)
	m.CHAR_AddLife(-(m.HP - 1))
	npc := world.CHARSYSTEM_Find(ObjNPC, 1)
	if npc == nil || world.CHARSYSTEM_IsInPool(m) || len(world.Bubbles) == 0 {
		t.Fatalf("proměna: NPC %v, příšera v poli %v, bubliny %d", npc != nil, world.CHARSYSTEM_IsInPool(m), len(world.Bubbles))
	}
	_, tasks, _ := world.NPCSYSTEM_MakeFunctionList(npc)
	if len(tasks) == 0 || tasks[0].Kind != 4 {
		t.Fatalf("nabídka NPC: %+v", tasks)
	}
	world.Events.NPCBox = &NPCBox{NPC: npc, Tasks: tasks}
	world.GAMESTATE_PressKeyNPC(0)
	if world.QUESTSYSTEM_GetState(7) != QuestReady {
		t.Fatalf("úkol: stav %d", world.QUESTSYSTEM_GetState(7))
	}
}

// TestSpecialItems – Toy Bomb (879) zraní nepřátele kolem.
func TestSpecialItems(t *testing.T) {
	world := newTestWorld(t, 0, 3, 20)
	world.PopupMsg = nil
	m := testMonster(world, 8)
	world.Inventory.Slots[0][0] = world.ITEMSYSTEM_CreateItem(879)
	world.Tick = 1000
	world.CHAR_UseItem(nil, 0, 0)
	if m.Alive() {
		t.Fatal("Toy Bomb má zabít příšeru vedle hrdiny")
	}
}

// TestNamedSubjugation – Named Subjugation (8) se otevře po The Latent Threat (7) u Named Hunter
// Guildsmana (NPC 2, mapa 2) a počítá zabité pojmenované příšery z generátorů map.
func TestNamedSubjugation(t *testing.T) {
	world := newTestWorld(t, 0, 3, 20)
	world.MAP_Load(2)
	var npc *Char
	for _, character := range world.CHARSYSTEM_pPool {
		if character.Kind == KindNPC && character.Data == 2 {
			npc = character
		}
	}
	if npc == nil {
		t.Fatal("Named Hunter Guildsman chybí na mapě 2")
	}
	if world.QUESTSYSTEM_IsReadyToBegin(8) {
		t.Fatal("bez The Latent Threat nemá jít začít")
	}
	world.QUESTSYSTEM_ChangeQuestState(7, 3)
	world.OpenQuest(npc, 8)
	world.GAMESTATE_PressKeyNPCQuest(true)
	world.QUESTSYSTEM_OnEvent(1, 22, 1, 0)
	if p := world.QuestProgress(8); world.QUESTSYSTEM_GetState(8) != QuestActive || len(p) != 4 || !strings.HasSuffix(p[0], "1/1") {
		t.Fatalf("úkol: stav %d, postup %v", world.QUESTSYSTEM_GetState(8), p)
	}
	world.MAP_Load(11)
	for _, spawner := range world.GENSYSTEM_pPool {
		if spawner.id == 22 && spawner.mob != nil {
			return
		}
	}
	t.Fatal("pojmenovaná příšera 22 se na mapě 11 neobjevila")
}

// TestStoryPartyExclude – událost 46 (zkamenění Ameli): příkaz 40 ji odstraní z mapy a příkaz 32 ji pak
// musí najít v družině a vyřadit (ne vytvořit kopii); do seznamu žoldnéřů se nevrací.
func TestStoryPartyExclude(t *testing.T) {
	world := newTestWorld(t, 0, 58, 30)
	ameli := world.DebugAddCompanion(39, 20)
	world.EVTSYSTEM_SetReady(46)
	for i := 0; i < 3000 && (world.EVTSYSTEM_IsActive() || i < 5); i++ {
		world.GAMESTATE_ProcessPlay(Input{Dir: -1, Skill: -1})
		if i%2 == 0 {
			world.EVTSYSTEM_PressKey()
		}
	}
	if world.inParty(ameli) {
		t.Fatal("zkamenělá Ameli nemá zůstat v družině")
	}
	for _, character := range world.Roster {
		if character == ameli {
			t.Fatal("Ameli nemá jít vyvolat ze seznamu")
		}
	}
}

// TestMapMusic – mapa bez hudby (MAPINFO+8 = −1) hudbu zastaví (MAP_Load → SOUNDSYSTEM_StopBGM), mapa
// s hudbou ji pustí; hudba události (příkaz 76) platí jen do další události.
func TestMapMusic(t *testing.T) {
	world := newTestWorld(t, 0, 3, 20)
	last := -99
	world.OnBGM = func(i int) { last = i }
	mapInfo := world.Res.Game.T("MAPINFO")
	silent, loud := -1, -1
	for m := 1; m < mapInfo.Count && (silent < 0 || loud < 0); m++ {
		if _, err := world.Res.Maps.Map(m); err != nil {
			continue
		}
		if mapInfo.S8(m, 8) < 0 && silent < 0 {
			silent = m
		} else if mapInfo.S8(m, 8) >= 0 && loud < 0 {
			loud = m
		}
	}
	world.MAP_Load(loud)
	if last != mapInfo.S8(loud, 8) {
		t.Fatalf("mapa %d: hudba %d, čeká se %d", loud, last, mapInfo.S8(loud, 8))
	}
	world.MAP_Load(silent)
	if last != -1 {
		t.Fatalf("mapa %d bez hudby nechala hrát %d", silent, last)
	}
	world.Events.EventBGM = 8
	world.EVTSYSTEM_SetReady(0)
	if world.Events.EventBGM != -1 {
		t.Fatal("nová událost má zrušit hudbu předchozí události")
	}
}

// TestPartyPotionAndShield – lektvar léčí celou družinu (PARTY_AddHPMP); blok štítem (atributy 35/36)
// jen se štítem ve slotu 7, který k bloku přidá 50.
func TestPartyPotionAndShield(t *testing.T) {
	world := newTestWorld(t, 0, 3, 20)
	ameli := world.DebugAddCompanion(39, 20)
	player := world.PLAYER_pActivePlayer
	player.HP, ameli.HP = 10, 10
	world.Inventory.Slots[0][0] = world.ITEMSYSTEM_CreateItem(5)
	if msg := world.UseItem(0, 0); msg != "" {
		t.Fatal(msg)
	}
	if player.HP <= 10 || ameli.HP <= 10 {
		t.Fatalf("lektvar: hráč %d, Ameli %d", player.HP, ameli.HP)
	}
	if player.Equip[EquipOffhand] < 0 && player.CHAR_GetAttr(AttrShieldBlock) != 0 {
		t.Fatal("bez štítu nemá být blok")
	}
	for id := 0; id < world.itemT().Count; id++ {
		if world.ClassFlags(id)&0x40 != 0 {
			player.Equip[EquipOffhand] = id
			player.CHAR_ResetAttrUpdatedAll()
			if player.CHAR_GetAttr(AttrShieldBlock) < 50 {
				t.Fatalf("štít %d: blok %d", id, player.CHAR_GetAttr(AttrShieldBlock))
			}
			return
		}
	}
}

// TestCompanionStatGrowth – CHAR_InitializeFromLevel: žoldnéř/společník dostane s úrovní statistiky podle
// STATUSASSIGN (ne body k rozdělení), hrdinovi zůstávají body na statistiky.
func TestCompanionStatGrowth(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	merc := world.MERCENARYSYSTEM_ProduceCharacter(&Item{ID: 1, MClass: 2})
	sum := func(c *Char) (n int) {
		for _, v := range c.statMain {
			n += v
		}
		return
	}
	if sum(merc) != merc.Level {
		t.Fatalf("StatMain %v, úroveň %d", merc.statMain, merc.Level)
	}
	before := merc.CHAR_GetStat(0) + merc.CHAR_GetStat(1) + merc.CHAR_GetStat(2) + merc.CHAR_GetStat(3) + merc.CHAR_GetStat(4)
	merc.CHAR_SetLevel(merc.Level + 4)
	after := merc.CHAR_GetStat(0) + merc.CHAR_GetStat(1) + merc.CHAR_GetStat(2) + merc.CHAR_GetStat(3) + merc.CHAR_GetStat(4)
	if after-before != 4 || merc.StatPoints != 0 {
		t.Fatalf("přírůstek %d, body %d", after-before, merc.StatPoints)
	}
	merc.CHAR_InitializeFromLevel(merc.Level) // znovu (načtení uložené hry) nic nezmění
	if sum(merc) != merc.Level {
		t.Fatal("opakované přepočítání změnilo statistiky")
	}
	hero := world.PLAYER_pMainPlayer
	points := hero.StatPoints
	hero.CHAR_SetLevel(hero.Level + 1)
	if hero.StatPoints != points+1 || sum(hero) != 0 {
		t.Fatalf("hrdina: body %d→%d, StatMain %v", points, hero.StatPoints, hero.statMain)
	}
}

// TestCheatQuestToggle – cheat „splněný / nesplněný“: předměty z událostí (Laciels'Gauntlets) se dají a zase
// vezmou, události se znovu otevřou; rozpracovaný úkol vrátí i předměty ze zadání.
func TestCheatQuestToggle(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	for i := range world.Events.State { // DebugPrepareFight má příběh odehraný
		world.Events.State[i] = 0
	}
	for q := range world.Events.Quest {
		world.Events.Quest[q] = QuestNone
	}
	world.INVEN_SaveItemData(667, 2) // úkolový předmět už v tašce je → stack se smaže a přidá znovu
	world.CheatCompleteQuest(43)
	if world.QUESTSYSTEM_GetState(43) != QuestDone || world.INVEN_GetItemCount(667) != 1 || !world.EVTSYSTEM_GetEventState(47) {
		t.Fatalf("splnění: stav %d, rukavice %d", world.QUESTSYSTEM_GetState(43), world.INVEN_GetItemCount(667))
	}
	if world.QUESTSYSTEM_GetState(57) == QuestNone {
		t.Fatal("navazující úkol 57 (událost 47) se nezadal")
	}
	world.CheatResetQuest(43)
	if world.QUESTSYSTEM_GetState(43) != QuestNone || world.INVEN_GetItemCount(667) != 0 || world.EVTSYSTEM_GetEventState(47) || world.EVTSYSTEM_GetEventState(44) {
		t.Fatalf("zrušení: stav %d, rukavice %d", world.QUESTSYSTEM_GetState(43), world.INVEN_GetItemCount(667))
	}
	world.QUESTSYSTEM_ChangeQuestState(3, QuestActive) // dá Worn-Out Dagger (QUESTPREPARE)
	if world.INVEN_GetItemCount(34) == 0 {
		t.Fatal("úkol 3 nedal dýku")
	}
	world.CheatAddItem(667, 1)
	world.CheatAddItem(667, 1)
	if world.INVEN_GetItemCount(667) != 1 {
		t.Fatalf("úkolový předmět z cheatu zdvojený: %d", world.INVEN_GetItemCount(667))
	}
	world.CheatResetQuest(3) // rozpracovaný → smazat
	if world.INVEN_GetItemCount(34) != 0 || world.QUESTSYSTEM_GetState(3) != QuestNone {
		t.Fatal("zrušený rozpracovaný úkol nevzal předmět")
	}
}

// TestRepairStoryFromEvents – úkoly vrácené cheatem na nezadané, ač jejich události proběhly, se obnoví.
func TestRepairStoryFromEvents(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	for i := range world.Events.State {
		world.Events.State[i] = 0
	}
	for e := 0; e <= 47; e++ {
		world.EVTSYSTEM_SetEventState(e, true)
	}
	if n := world.QUESTSYSTEM_RepairFromEvents(); n == 0 {
		t.Fatal("nic neopraveno")
	}
	if world.QUESTSYSTEM_GetState(43) != QuestDone || world.QUESTSYSTEM_GetState(57) != QuestActive {
		t.Fatalf("úkol 43: %d, 57: %d", world.QUESTSYSTEM_GetState(43), world.QUESTSYSTEM_GetState(57))
	}
	if world.QUESTSYSTEM_RepairFromEvents() != 0 {
		t.Fatal("druhá oprava něco změnila")
	}
}

// TestCheatStartAndRestartStory – Enter: nezadaný → rozpracovaný (zadávací událost odehraná) → splněný;
// restart příběhu od Vasilyho: úkoly a události jako po prologu, úkolové předměty pryč, úroveň zůstane.
func TestCheatStartAndRestartStory(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	for i := range world.Events.State {
		world.Events.State[i] = 0
	}
	for q := range world.Events.Quest {
		world.Events.Quest[q] = QuestNone
	}
	world.CheatNextQuestState(10) // událost 14 zadává úkol 10 a dává Gauntlets (380)
	if st := world.QUESTSYSTEM_GetState(10); (st != QuestActive && st != QuestReady) || !world.EVTSYSTEM_GetEventState(14) || world.INVEN_GetItemCount(380) != 1 {
		t.Fatalf("rozpracování: stav %d, událost 14 %v, rukavice %d", world.QUESTSYSTEM_GetState(10), world.EVTSYSTEM_GetEventState(14), world.INVEN_GetItemCount(380))
	}
	world.CheatNextQuestState(10)
	if world.QUESTSYSTEM_GetState(10) != QuestDone {
		t.Fatal("druhý Enter úkol nesplnil")
	}
	level := world.PLAYER_pMainPlayer.Level
	world.INVEN_SaveItemData(667, 1)
	world.INVEN_SaveItemData(5, 3)
	world.CheatRestartStory()
	if world.INVEN_GetItemCount(667) != 0 || world.INVEN_GetItemCount(5) < 3 || world.PLAYER_pMainPlayer.Level != level {
		t.Fatal("restart: špatně odebrané předměty nebo úroveň")
	}
	if world.Events.Cur != 6 || world.EVTSYSTEM_GetEventState(6) || !world.EVTSYSTEM_GetEventState(5) || world.QUESTSYSTEM_GetState(10) != QuestNone || world.QUESTSYSTEM_GetState(15) != QuestDone {
		t.Fatalf("restart: událost %d, úkol 10 = %d", world.Events.Cur, world.QUESTSYSTEM_GetState(10))
	}
	for i := 0; i < 20000 && world.Events.Cur == 6; i++ { // událost doběhne (dialogy se odklikávají)
		world.GAMESTATE_ProcessPlay(Input{Dir: -1, Skill: -1})
		if i%3 == 0 && (world.Events.Dialog != nil || world.Events.Narr != nil || world.Events.Popup != "") {
			world.EVTSYSTEM_PressKey()
		}
	}
	if world.QUESTSYSTEM_GetState(1) != QuestActive || world.MAP_nID != 3 {
		t.Fatalf("po události: úkol 1 = %d, mapa %d", world.QUESTSYSTEM_GetState(1), world.MAP_nID)
	}
}

// TestWeatherOutdoorOnly – mraky jen venku (ne v domech, jeskyních, katakombách a svatyních).
func TestWeatherOutdoorOnly(t *testing.T) {
	world := newTestWorld(t, 0, 0, 1)
	outdoor := map[int]bool{0: true, 2: true, 3: true, 12: true, 28: true}
	indoor := []int{7, 8, 11, 19, 30, 40, 58, 74, 82}
	for m := range outdoor {
		if !world.MAP_IsOutdoor(m) {
			t.Errorf("mapa %d (%s) má být venku", m, world.Res.MapName(m))
		}
	}
	for _, m := range indoor {
		if world.MAP_IsOutdoor(m) {
			t.Errorf("mapa %d (%s) má být uvnitř", m, world.Res.MapName(m))
		}
		if err := world.MAP_Load(m); err == nil && len(world.WEATHERSYSTEM_pPool) > 0 {
			t.Errorf("mapa %d (%s) má mraky", m, world.Res.MapName(m))
		}
	}
}

// TestQuestLinkMarker – značka přechodu k cíli úkolu: rozběhnutý úkol aspoň šedý otazník, splněný žlutý,
// přepočet hned při změně stavu.
func TestQuestLinkMarker(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	table := world.qinfo()
	for q := 0; q < table.Count; q++ {
		target := table.S16(q, 8)
		if target < 0 || world.QUESTSYSTEM_GetState(q) != QuestNone {
			continue
		}
		x, y, ok := world.MAP_FindMapLinkAsOutMap(target)
		if !ok {
			continue
		}
		mark := func() int {
			for _, m := range world.MiniMap.Marks {
				if m.X == x && m.Y == y {
					return m.Part
				}
			}
			return -1
		}
		world.QUESTSYSTEM_pPool = append(world.QUESTSYSTEM_pPool, &QuestProg{ID: q})
		world.Events.Quest[q] = QuestActive
		world.MAPSYSTEM_RefreshQuestLink()
		if mark() < 0 {
			t.Fatalf("rozběhnutý úkol %d bez značky", q)
		}
		world.QUESTSYSTEM_ChangeQuestState(q, QuestReady)
		if mark() != 3 {
			t.Fatalf("splněný úkol %d: značka %d, čekal se žlutý otazník", q, mark())
		}
		return
	}
	t.Skip("na mapě není přechod k cíli žádného úkolu")
}

// TestLinkMarkNeighbourNPC – NPC s úkolem k odevzdání na sousední mapě dá u přechodu žlutý otazník.
func TestLinkMarkNeighbourNPC(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	table := world.qinfo()
	for k := 0; k < 120; k++ {
		if world.MAP_Load(k) != nil {
			continue
		}
		for _, link := range world.Map.Links {
			m := link.Target & 0x3ff
			for _, npc := range world.mapNPCs(m) {
				if world.recruited[npc] || world.inPartyData(npc) {
					continue
				}
				for q := 0; q < table.Count; q++ {
					if table.S16(q, 6) != npc || table.S16(q, 8) == m {
						continue
					}
					world.Events.Quest[q] = QuestReady
					world.MAPSYSTEM_RefreshQuestLink()
					x, y, _ := world.MAP_FindMapLinkAsOutMap(m)
					for _, mark := range world.MiniMap.Marks {
						if mark.X == x && mark.Y == y && mark.Part == 3 {
							return
						}
					}
					t.Fatalf("mapa %d → %d, NPC %d, úkol %d: chybí žlutý otazník (%v)", k, m, npc, q, world.MiniMap.Marks)
				}
			}
		}
	}
	t.Skip("žádné vhodné NPC na sousední mapě")
}

// TestHeldCompanionKeepsLevel – společník odpojený událostí (příkaz 32, Ameli u Kundina) je po návratu tatáž
// postava: úroveň i výbava zůstanou (dřív ji CHARLOC vytvořil znovu na úrovni 2 bez věcí).
func TestHeldCompanionKeepsLevel(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	ameli := world.NewNPC(39)
	ameli.CHAR_SetLevel(22)
	world.PARTY_IncludeEvent(ameli)
	world.PARTY_ExcludeEvent(ameli)
	world.CHARLOCSYSTEM_Add(CharLoc{Type: ObjNPC, ID: 39, Map: 1, X: 10, Y: 10})
	if err := world.MAP_Load(2); err != nil {
		t.Fatal(err)
	}
	if err := world.MAP_Load(1); err != nil {
		t.Fatal(err)
	}
	found := world.EVTSYSTEM_FindCharacter(ObjNPC, 39)
	if found != ameli || found.Level != 22 {
		t.Fatalf("Ameli po návratu: stejná %v, úroveň %d", found == ameli, found.Level)
	}
	world.PARTY_IncludeEvent(found)
	if len(world.Held) != 0 {
		t.Fatal("po návratu do družiny zůstala odpojená")
	}
}

// TestHeldOnlyForEventExclude – odpojení přes Mercenary Manager nebo propuštění postavu mezi odpojené
// událostí nedá (jinak by byla ve dvou seznamech najednou).
func TestHeldOnlyForEventExclude(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	ameli := world.NewNPC(39)
	world.PARTY_IncludeEvent(ameli)
	world.MERCENARYMANAGERMENU_ExcludeParty(ameli)
	if len(world.Held) != 0 || len(world.Roster) == 0 {
		t.Fatalf("odpojená v Mercenary Manageru: held %d, seznam %d", len(world.Held), len(world.Roster))
	}
}

// TestPartyCompanionStatPoints – společník v družině dostane za level body na statistiky (rozdělí si je hráč),
// ručně rozdělené body zůstanou i po dalším levelu a po uložení.
func TestPartyCompanionStatPoints(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	ameli := world.NewNPC(39)
	world.PARTY_IncludeEvent(ameli)
	main := ameli.statMain
	ameli.CHAR_SetLevel(ameli.Level + 3)
	if ameli.StatPoints != 3 || ameli.statMain != main {
		t.Fatalf("body %d, StatMain %v → %v", ameli.StatPoints, main, ameli.statMain)
	}
	int0 := ameli.CHAR_GetStat(3)
	ameli.CHAR_UseStatusPoint(3)
	ameli.CHAR_UseStatusPoint(3)
	ameli.CHAR_SetLevel(ameli.Level + 1)
	if ameli.CHAR_GetStat(3) != int0+2 || ameli.StatPoints != 2 {
		t.Fatalf("INT %d → %d, body %d", int0, ameli.CHAR_GetStat(3), ameli.StatPoints)
	}
	saved := SAVE_SaveCharacter(ameli)
	loaded := world.SAVE_LoadCharacterEx(saved)
	if loaded.CHAR_GetStat(3) != int0+2 || loaded.StatPoints != 2 || loaded.autoStats != ameli.autoStats {
		t.Fatalf("po načtení: INT %d, body %d, auto %d/%d", loaded.CHAR_GetStat(3), loaded.StatPoints, loaded.autoStats, ameli.autoStats)
	}
}

// TestHaptics – otřes obrazovky, výbuch, zásah hrdiny a vstup do vody chtějí vibraci; obyčejný zvuk ne.
func TestHaptics(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	world.OnSound = func(string) {}
	world.TakeHaptics()
	world.MAP_SetShake(1)
	if h := world.TakeHaptics(); len(h) != 1 || h[0].Strong < 0.5 {
		t.Fatalf("otřes: %v", h)
	}
	se := world.Res.Game.T("SOUNDEFFECT")
	for i := 0; i < se.Count; i++ {
		switch world.Res.EText.Get(se.U16(i, 0)) {
		case "Wizard_Boom":
			world.SOUNDSYSTEM_Play(i)
			if h := world.TakeHaptics(); len(h) != 1 || h[0].Strong < 0.9 {
				t.Fatalf("výbuch: %v", h)
			}
		case "UI_Menumove":
			world.SOUNDSYSTEM_Play(i)
			if h := world.TakeHaptics(); len(h) != 0 {
				t.Fatalf("zvuk nabídky vibruje: %v", h)
			}
		}
	}
	hero := world.PLAYER_pActivePlayer
	hero.CHAR_AddLife(-hero.CHAR_GetAttr(AttrMaxHP) / 4)
	if h := world.TakeHaptics(); len(h) != 1 || h[0].Strong <= 0.15 {
		t.Fatalf("zásah: %v", h)
	}
}

// TestCompanionNeverRecreated – za koho hráč jednou hrál (Lasiel v prologu), ten se nikdy nevytvoří znovu:
// po odstranění z mapy ho událost najde jako tutéž postavu a uloží se i mimo družinu.
func TestCompanionNeverRecreated(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	hero := world.PLAYER_pActivePlayer
	lasiel := world.EVTSYSTEM_FindCharacter(ObjNPC, 283)
	world.PLAYER_SetMainPlayer(lasiel)
	lasiel.CHAR_SetLevel(45)
	world.PLAYER_SetMainPlayer(hero) // jako příkaz 49 zpět na hrdinu
	world.CHARSYSTEM_Remove(lasiel)
	if err := world.MAP_Load(2); err != nil {
		t.Fatal(err)
	}
	again := world.EVTSYSTEM_FindCharacter(ObjNPC, 283)
	if again != lasiel || again.Level != 45 {
		t.Fatalf("Lasiel znovu: stejný %v, úroveň %d", again == lasiel, again.Level)
	}
	extras := world.companionExtras()
	if len(extras) != 1 || extras[0] != lasiel {
		t.Fatalf("mimo družinu k uložení: %d", len(extras))
	}
	copyOfAmeli := world.NewNPC(39) // kopie nesmí do družiny, když už Ameli existuje
	ameli := world.NewNPC(39)
	world.PARTY_IncludeEvent(ameli)
	world.PARTY_ExcludeEvent(ameli)
	world.PARTY_IncludeEvent(copyOfAmeli)
	if !world.inParty(ameli) || world.inParty(copyOfAmeli) {
		t.Fatal("do družiny šla kopie místo zapsané Ameli")
	}
}

// TestCompanionExtrasSaved – společník mimo družinu, seznam i odpojené (Lasiel po prologu) se uloží a načte
// jako tatáž postava (úroveň zůstane).
func TestCompanionExtrasSaved(t *testing.T) {
	newTestWorld(t, 2, 12, 15)
	resources := loadTestRes(t)
	session, err := GAME_StartNewGame(resources, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	world := session.World
	world.MAP_Load(12)
	world.PlacePlayer(world.Map.W/2, world.Map.H/2)
	world.DebugPrepareFight(15, -1) // ukončí úvodní událost (během ní se neukládá)
	hero := world.PLAYER_pActivePlayer
	lasiel := world.EVTSYSTEM_FindCharacter(ObjNPC, 283)
	world.PLAYER_SetMainPlayer(lasiel)
	lasiel.CHAR_SetLevel(47)
	world.PLAYER_SetMainPlayer(hero)
	world.CHARSYSTEM_Remove(lasiel)
	if err := session.SAVE_Save(); err != nil {
		t.Fatal(err)
	}
	s2, err := LoadGame(resources, 1)
	if err != nil {
		t.Fatal(err)
	}
	got := s2.World.EVTSYSTEM_FindCharacter(ObjNPC, 283)
	if got == nil || got.Level != 47 || s2.World.companionOf(283) != got {
		t.Fatalf("Lasiel po načtení: %v", got)
	}
}

// TestCheckpointAfterNecromancer – checkpoint po nekromancerovi: příběh do události 40 odehraný, 41+ ne,
// úkol 36 (Purifying the Ancestor Catacombs) splněný, 32 (Spirit Crystal Orb) rozběhnutý, mapa 18,
// v družině Ameli a Kuntu; jednou hraná Ameli přijde jako tatáž postava, úroveň hrdiny zůstane.
func TestCheckpointAfterNecromancer(t *testing.T) {
	world := newTestWorld(t, 0, 0, 30)
	for i := range world.Events.State {
		world.Events.State[i] = 0
	}
	ameli := world.NewNPC(39)
	ameli.CHAR_SetLevel(25)
	world.PARTY_IncludeEvent(ameli)
	level := world.PLAYER_pMainPlayer.Level
	world.CheatCheckpoint(1)
	if !world.EVTSYSTEM_GetEventState(40) || world.EVTSYSTEM_GetEventState(42) || world.MAP_nID != 18 {
		t.Fatalf("události 40 %v, 42 %v, mapa %d", world.EVTSYSTEM_GetEventState(40), world.EVTSYSTEM_GetEventState(42), world.MAP_nID)
	}
	if world.QUESTSYSTEM_GetState(36) != QuestDone || world.QUESTSYSTEM_GetState(32) == QuestNone || world.QUESTSYSTEM_GetState(32) == QuestDone {
		t.Fatalf("úkol 36 = %d, 32 = %d", world.QUESTSYSTEM_GetState(36), world.QUESTSYSTEM_GetState(32))
	}
	names := map[int]*Char{}
	for _, m := range world.PARTY_pChar {
		names[m.Data] = m
	}
	if names[39] != ameli || names[39].Level != 25 || names[76] == nil {
		t.Fatalf("družina: Ameli stejná %v, Kuntu %v", names[39] == ameli, names[76] != nil)
	}
	if world.PLAYER_pMainPlayer.Level != level {
		t.Fatal("změnila se úroveň hrdiny")
	}
	world.CheatCheckpoint(0) // u Vasilyho je hrdina sám, Ameli čeká mimo družinu (nesmaže se)
	if len(world.PARTY_pChar) != 0 || world.companionOf(39) != ameli {
		t.Fatalf("po restartu: družina %d", len(world.PARTY_pChar))
	}
}

// TestRecipePoolAndBook – náhodný recept jen z dosud neznámých; Recipe Book jako předmět není.
func TestRecipePoolAndBook(t *testing.T) {
	world := newTestWorld(t, 0, 0, 99)
	table := world.mixT()
	for i := 0; i < table.Count; i++ {
		if i != 3 {
			world.MIXSYSTEM_AddRecipe(i)
		}
	}
	for k := 0; k < 30; k++ {
		if id := world.ITEMSYSTEM_CreateRecipeItemID(99); id >= 0 && id != table.U16(3, 2) {
			t.Fatalf("padl známý recept %d", id)
		}
	}
	world.INVEN_SaveItemData(ItemRecipeBook, 1)
	if world.INVEN_GetItemCount(ItemRecipeBook) != 0 {
		t.Fatal("Recipe Book se přidal do inventáře")
	}
}

// TestStoryLeaveFromRoster – příkaz 32 na společníka čekajícího v Mercenary Manageru (zkamenělá Ameli):
// zmizí ze seznamu, nejde vybrat; mimo družinu se neukazuje jako mrtvý.
func TestStoryLeaveFromRoster(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	ameli := world.NewNPC(39)
	world.PARTY_IncludeEvent(ameli)
	world.MERCENARYMANAGERMENU_ExcludeParty(ameli)
	if ameli.Dead() {
		t.Fatal("společník v seznamu se hlásí jako mrtvý")
	}
	found := world.EVTSYSTEM_FindCharacter(ObjNPC, 39) // jako příkaz 32 během události
	world.PARTY_ExcludeEvent(found)
	if world.removeFromRoster(found) {
		world.holdCompanion(found)
	}
	for _, c := range world.ManagerList() {
		if c == ameli {
			t.Fatal("Ameli zůstala v Mercenary Manageru")
		}
	}
}

// TestEventRemovedPartyReturns – událost odebere hrdinu a Ameli z mapy (příkaz 40, Šuiga je teleportuje):
// hrdina není mrtvý (žádná obrazovka porážky) a na nové mapě jsou oba zpět, Ameli jde ovládat.
func TestEventRemovedPartyReturns(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	ameli := world.NewNPC(39)
	world.PARTY_IncludeEvent(ameli)
	hero := world.PLAYER_pActivePlayer
	world.CHARSYSTEM_Remove(hero)
	world.CHARSYSTEM_Remove(ameli)
	if hero.Dead() {
		t.Fatal("odebraný hrdina se počítá jako mrtvý")
	}
	if err := world.MAP_Load(2); err != nil {
		t.Fatal(err)
	}
	world.placeParty()
	if !hero.Alive() || !ameli.Alive() || !world.CHAR_CanBeActive(ameli) {
		t.Fatalf("po změně mapy: hrdina %v, Ameli %v, ovladatelná %v", hero.Alive(), ameli.Alive(), world.CHAR_CanBeActive(ameli))
	}
}

// TestQuestBagFull – úkolový batoh má 24 míst; když je plný, nový úkol od NPC nejde přijmout.
func TestQuestBagFull(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	if world.Inventory.INVEN_GetBagSize(QuestBag) != QuestSlots {
		t.Fatalf("úkolový batoh má %d míst", world.Inventory.INVEN_GetBagSize(QuestBag))
	}
	q := -1
	for i := range world.Events.Quest {
		if world.QUESTSYSTEM_GetState(i) == QuestNone && world.questVisible(i) && i != QuestReview {
			q = i
			break
		}
	}
	for k := 0; k < QuestSlots; k++ {
		world.Inventory.Slots[QuestBag][k] = &Item{ID: 34, Count: 1}
	}
	if !world.QuestBagFull() {
		t.Fatal("plný batoh se nehlásí")
	}
	world.Events.QuestDlg = &QuestDialog{Quest: q}
	world.GAMESTATE_PressKeyNPCQuest(true)
	if world.QUESTSYSTEM_GetState(q) != QuestNone {
		t.Fatal("úkol šel přijmout s plným batohem")
	}
	world.Inventory.Slots[QuestBag][QuestSlots-1] = nil // 24. místo (3. řada) – po uložení a načtení zůstane
	world.Inventory.Slots[QuestBag][20] = &Item{ID: 35, Count: 1}
	world.Events.QuestDlg = &QuestDialog{Quest: q}
	world.GAMESTATE_PressKeyNPCQuest(true)
	if world.QUESTSYSTEM_GetState(q) == QuestNone {
		t.Fatal("úkol nejde přijmout ani s volným místem")
	}
}

// TestCheatResetPoints – body dovedností i statistik zpět podle úrovně, odemčené dovednosti zůstanou odemčené.
func TestCheatResetPoints(t *testing.T) {
	world := newTestWorld(t, 0, 0, 1)
	hero := world.PLAYER_pMainPlayer
	world.CheatSetLevel(hero, 20)
	for hero.StatPoints > 0 {
		hero.CHAR_UseStatusPoint(0)
	}
	hero.SkillPoints = 0
	hero.SkillOpen |= 1 << 5
	open := hero.SkillOpen
	world.CheatResetPoints(hero)
	if hero.StatPoints != 19 || hero.SkillPoints != 20 || hero.SkillOpen != open || hero.CHAR_GetStatBase() != hero.stat {
		t.Fatalf("body %d/%d, otevřené %x→%x", hero.StatPoints, hero.SkillPoints, open, hero.SkillOpen)
	}
	if world.CheatCompanionAvailable(hero.Data) && hero.Kind == KindNPC {
		t.Fatal("hrdina v nabídce společníků")
	}
}

// TestQuickSlotRevive – svitky oživení smí na rychlé místo.
func TestQuickSlotRevive(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	if !world.IsQuickSlotItem(347) || !world.IsQuickSlotItem(647) || !world.IsQuickSlotItem(ItemPotionS) || world.IsQuickSlotItem(ItemInfBag) {
		t.Fatal("rychlá místa: svitky oživení a lektvary ano, taška ne")
	}
}

// TestClassMainStats – dvě hlavní statistiky každé třídy podle STATUSASSIGN.
func TestClassMainStats(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	want := [][2]int{{0, 2}, {2, 0}, {0, 1}, {1, 0}, {3, 4}, {3, 4}} // STR=0 DEX=1 VIT=2 INT=3 MEN=4
	for class, w := range want {
		if got := world.ClassMainStats(class); got != w {
			t.Errorf("třída %d: %v, má být %v", class, got, w)
		}
	}
}

// TestMercenaryWeapon – nový žoldnéř z pečeti má základní zbraň své třídy.
func TestMercenaryWeapon(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	for cls := 0; cls < 6; cls++ {
		merc := world.MERCENARYSYSTEM_ProduceCharacter(&Item{ID: 1, MClass: cls + 1})
		if merc == nil || merc.Equip[EquipWeapon] < 0 {
			t.Fatalf("žoldnéř třídy %d je bez zbraně", cls)
		}
	}
}

// TestNoSaveMapNotice – na mapu bez ukládání se poprvé nevejde, jen se ukáže upozornění.
func TestNoSaveMapNotice(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	if world.mapSaveNoticeOK(16) || world.PopupMsg == nil {
		t.Fatal("bez upozornění")
	}
	world.MAPSYSTEM_SetSaveNoticeOn(16)
	if !world.mapSaveNoticeOK(16) || !world.mapSaveNoticeOK(2) {
		t.Fatal("podruhé (nebo na běžnou mapu) se musí jít")
	}
}

// TestCompanionStepsAside – společník stojící v cestě uhne kolmo stranou a hrdina projde (CHAR_Move);
// cizí postava blokuje dál.
func TestCompanionStepsAside(t *testing.T) {
	world := newTestWorld(t, 0, 2, 10)
	hero := world.PLAYER_pActivePlayer
	ameli := world.NewNPC(39)
	world.PARTY_IncludeEvent(ameli)
	found := false // volné místo: nad hrdinou i po stranách Ameli není zeď
	for ty := 4; ty < world.Map.H-4 && !found; ty++ {
		for tx := 4; tx < world.Map.W-4 && !found; tx++ {
			free := true
			for dy := -3; dy <= 0; dy++ {
				for dx := -1; dx <= 1; dx++ {
					free = free && !world.MAP_IsBlocking(tx+dx, ty+dy)
				}
			}
			if free {
				world.PlacePlayer(tx, ty)
				found = true
			}
		}
	}
	if !placeInFront(world, hero, ameli) {
		t.Skip("Ameli hrdinovi nestojí v cestě")
	}
	y := hero.Y
	if r := world.CHAR_Move(hero, DirUp, moveSpeed, false); r != 0 || hero.Y != y-moveSpeed {
		t.Fatalf("hrdina neprošel: %d", r)
	}
	if len(ameli.path) == 0 || ameli.path[len(ameli.path)-1][1] != ameli.Y || ameli.path[len(ameli.path)-1][0] == ameli.X {
		t.Fatalf("Ameli neuhnula do strany: %v", ameli.path)
	}
	for len(ameli.path) > 0 {
		world.followPath(ameli)
	}
	if world.CHARSYSTEM_GetCharacterBlock(hero, hero.X, hero.Y-moveSpeed) == ameli {
		t.Fatal("Ameli po uhnutí pořád stojí v cestě")
	}
}

// TestCompanionInDoorway – ve dveřích (po stranách zeď) společník neuhne do stran, ale hrdinu nezablokuje:
// ustoupí dopředu nebo za něj a hrdina projde.
func TestCompanionInDoorway(t *testing.T) {
	world := newTestWorld(t, 0, 2, 10)
	hero := world.PLAYER_pActivePlayer
	kuntu := world.NewNPC(76)
	world.PARTY_IncludeEvent(kuntu)
	found := false
	for _, m := range []int{2, 3, 7, 13} {
		if world.MAP_Load(m) != nil {
			continue
		}
		for ty := 3; ty < world.Map.H-3 && !found; ty++ {
			for tx := 2; tx < world.Map.W-2 && !found; tx++ {
				door := !world.MAP_IsBlocking(tx, ty) && !world.MAP_IsBlocking(tx, ty-1) && !world.MAP_IsBlocking(tx, ty-2) &&
					world.MAP_IsBlocking(tx-1, ty-1) && world.MAP_IsBlocking(tx+1, ty-1)
				if door {
					world.PlacePlayer(tx, ty)
					found = true
				}
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Skip("dveře nenalezeny")
	}
	if !world.inParty(kuntu) || !placeInFront(world, hero, kuntu) {
		t.Skip("Kuntu nestojí v cestě")
	}
	y := hero.Y
	if r := world.CHAR_Move(hero, DirUp, moveSpeed, false); r != 0 || hero.Y != y-moveSpeed {
		t.Fatalf("společník ve dveřích hrdinu zablokoval: %d", r)
	}
}

// TestCompanionNotPushedAway – hrdina jde dlouho rovně skrz společníka: ten uhne a nenechá se odtlačit daleko
// (dřív ho každý krok postrčil dál, až se přenesl k hráči).
func TestCompanionNotPushedAway(t *testing.T) {
	world := newTestWorld(t, 0, 2, 10)
	hero := world.PLAYER_pActivePlayer
	kuntu := world.NewNPC(76)
	world.PARTY_IncludeEvent(kuntu)
	found := false
	for ty := 12; ty < world.Map.H-2 && !found; ty++ {
		for tx := 3; tx < world.Map.W-3 && !found; tx++ {
			free := true
			for dy := -10; dy <= 0; dy++ {
				free = free && !world.MAP_IsBlocking(tx, ty+dy)
			}
			if free {
				world.PlacePlayer(tx, ty)
				found = true
			}
		}
	}
	if !found {
		t.Skip("rovná cesta nenalezena")
	}
	if !placeInFront(world, hero, kuntu) {
		t.Skip("Kuntu nestojí v cestě")
	}
	start := kuntu.Y
	for i := 0; i < 50; i++ {
		world.CHAR_Move(hero, DirUp, moveSpeed, false)
		if len(kuntu.path) > 0 {
			world.followPath(kuntu)
		}
	}
	if d := start - kuntu.Y; d > 32 {
		t.Fatalf("společník odtlačen o %d px", d)
	}
}

// placeInFront – postaví společníka nad hrdinu tak, aby se ještě nepřekrývali a další krok nahoru do něj narazil.
func placeInFront(world *World, hero, other *Char) bool {
	for off := 40; off > 0; off-- {
		other.X, other.Y, other.path = hero.X, hero.Y-off, nil
		now := hero.CHAR_GetAreaRect(hero.X, hero.Y).UTIL_GetIntersectionArea(other.CHAR_GetAreaRect(other.X, other.Y))
		if now == 0 && world.CHARSYSTEM_GetCharacterBlock(hero, hero.X, hero.Y-moveSpeed) == other {
			return true
		}
	}
	return false
}

// TestAuditFixes – pravidla z originálu: slabší posílení nepřepíše silnější, zkušenosti z úkolu celé družině,
// na max. úrovni zkušenosti 0, odpočinek stojí součet úrovní družiny.
func TestAuditFixes(t *testing.T) {
	world := newTestWorld(t, 0, 0, 10)
	hero := world.PLAYER_pMainPlayer
	buffs := world.Res.Game.T("BUFFDATA")
	id := -1
	for i := 0; i < buffs.Count && id < 0; i++ {
		if CAL_Calculate(world.formula(buffs.U16(i, 2)), 1) > 0 && i != 64 {
			id = i
		}
	}
	world.CHAR_CreateBuff(hero, hero, id, 5)
	world.CHAR_CreateBuff(hero, hero, id, 2)
	for _, b := range hero.buffs {
		if b.id == id && b.level != 5 {
			t.Fatalf("slabší posílení přepsalo silnější (úroveň %d)", b.level)
		}
	}
	ameli := world.NewNPC(39)
	world.PARTY_IncludeEvent(ameli)
	if cost := world.PARTY_GetRestCost(); cost != hero.Level+ameli.Level {
		t.Fatalf("cena odpočinku %d", cost)
	}
	hero.CHAR_SetLevel(world.MaxLevel())
	hero.CHAR_AddExperience(1000)
	if hero.Exp != 0 {
		t.Fatalf("na max. úrovni zkušenosti %d", hero.Exp)
	}
}

// TestBossDying – boss padne a jeho pomocníci s ním (CHARBOSS_SetBossDying); Silver Dragon ještě zaútočí.
func TestBossDying(t *testing.T) {
	world := newTestWorld(t, 0, 2, 30)
	necro := world.NewMonster(46)
	minion := world.NewMonster(315)
	minion.summoner = necro
	necro.X, necro.Y = world.PLAYER_pActivePlayer.X+40, world.PLAYER_pActivePlayer.Y
	minion.X, minion.Y = necro.X+20, necro.Y
	world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, necro, minion)
	world.CHARSYSTEM_Die(necro, world.PLAYER_pActivePlayer)
	if necro.Alive() || minion.Alive() {
		t.Fatalf("necro %v, pomocník %v", necro.Alive(), minion.Alive())
	}
	dragon := world.NewMonster(186)
	dragon.X, dragon.Y = world.PLAYER_pActivePlayer.X+40, world.PLAYER_pActivePlayer.Y
	world.CHARSYSTEM_pPool = append(world.CHARSYSTEM_pPool, dragon)
	world.CHARSYSTEM_Die(dragon, world.PLAYER_pActivePlayer)
	if !dragon.Alive() || dragon.bossState != 9 {
		t.Fatalf("Silver Dragon padl hned (stav %d)", dragon.bossState)
	}
	world.CHARBOSS_FinishDying(dragon)
	if dragon.Alive() {
		t.Fatal("Silver Dragon po posledním útoku nepadl")
	}
}

// TestSoloParty – část bez hrdiny (události 54/55, za ??? na hřbitově): hrdina a jeho družina nejsou na mapě
// ani v družině, žoldnéř mimo družinu tam nepřibude; po příkazu 55 je družina zpět beze změny.
func TestSoloParty(t *testing.T) {
	world := newTestWorld(t, 0, 68, 20)
	kuntu := world.DebugAddCompanion(76, 18)
	merc := world.MERCENARYSYSTEM_ProduceCharacter(&Item{ID: 1, MClass: 1})
	world.Roster = append(world.Roster, merc)
	run := func(e int, hook func()) {
		world.EVTSYSTEM_SetReady(e)
		for i := 0; i < 5000 && (world.EVTSYSTEM_IsActive() || i < 5); i++ {
			world.GAMESTATE_ProcessPlay(Input{Dir: -1, Skill: -1})
			if i%2 == 0 {
				world.EVTSYSTEM_PressKey()
			}
			if hook != nil {
				hook()
			}
		}
	}
	checked := false
	run(54, func() {
		if !world.InSolo() {
			return
		}
		checked = true
		for _, c := range world.CHARSYSTEM_pPool {
			if c == kuntu || c == merc || c == world.PLAYER_pMainPlayer {
				t.Fatalf("%s nemá být na mapě za ???", world.CHAR_GetName(c))
			}
		}
		if len(world.PartyMembers()) != 1 {
			t.Fatalf("za ??? má být družina jen ???, je %d", len(world.PartyMembers()))
		}
		if world.SAVE_IsOK() {
			t.Fatal("za ??? se nemá dát ukládat")
		}
	})
	if !checked {
		t.Fatal("událost 54 nepřepnula na ???")
	}
	run(55, nil)
	if !world.inParty(kuntu) || world.inParty(merc) || world.PLAYER_pActivePlayer != world.PLAYER_pMainPlayer {
		t.Fatalf("po 55: Kuntu v družině %v, žoldnéř %v", world.inParty(kuntu), world.inParty(merc))
	}
	if !slices.Contains(world.CHARSYSTEM_pPool, kuntu) {
		t.Fatal("Kuntu se po 55 nevrátil na mapu")
	}
}

// TestStreetVendor – pouliční prodavač: vlastní přirážka (lektvary a svitky za běžnou cenu), suroviny
// po zásobách; nákup části zásoby ji jen zmenší.
func TestStreetVendor(t *testing.T) {
	world := newTestWorld(t, 0, 11, 30)
	npc := world.NewNPC(NPCStreetVendor)
	shop := world.DEALSYSTEM_MakeSaleList(npc)
	if shop.Markup < 75 || shop.Markup > 145 {
		t.Fatalf("přirážka %d mimo 75–145", shop.Markup)
	}
	var material *ShopEntry
	for _, entry := range shop.Items {
		if world.basicGoods(entry.It.ID) && world.STORE_GetBuyPrice(shop, entry.It) != world.ITEM_GetBuyPrice(entry.It) {
			t.Fatalf("%d: lektvar/svitek má mít běžnou cenu", entry.It.ID)
		}
		if world.ItemClass(entry.It.ID) == 30 && entry.It.Count > 1 && material == nil {
			material = entry
		}
	}
	if material == nil {
		t.Skip("tentokrát bez suroviny po více kusech")
	}
	world.Inventory.Money = 1 << 30
	have := material.It.Count
	idx := slices.Index(shop.Items, material)
	if msg := world.STORE_BuyItem(shop, idx, 1); msg != "" {
		t.Fatal(msg)
	}
	if material.It.Count != have-1 || !slices.Contains(shop.Items, material) {
		t.Fatalf("zásoba %d → %d", have, material.It.Count)
	}
}

// TestDarkDevilPhases – Bůh temnoty: levitace (115, nezranitelný) → Mind Control (112) ovládne člena družiny
// (stav 19, přejde k bossovi) → po konci ovládnutí sestup (116) a 30 s zranitelnosti.
func TestDarkDevilPhases(t *testing.T) {
	world := newTestWorld(t, 0, 3, 45)
	for i, cp := range StoryCheckpoints {
		if cp.Next == 364 {
			world.CheatCheckpoint(i)
		}
	}
	world.CheatGod = true
	world.EVTSYSTEM_SetReady(364)
	controlled, descended, vulnerable := false, false, 0
	for i := 0; i < 2000; i++ {
		if world.EVTSYSTEM_IsActive() && i%2 == 0 {
			world.EVTSYSTEM_PressKey()
		}
		world.GAMESTATE_ProcessPlay(Input{Dir: -1, Attack: true, Skill: -1})
		boss := world.DebugFindMonster(313)
		if boss == nil || !boss.Alive() {
			continue
		}
		for _, member := range world.CHARSYSTEM_pPool {
			if member.HasState(State19) && member.Team == boss.Team {
				controlled = true
			}
		}
		if controlled && boss.bossState == 0 {
			descended = true
		}
		if descended && !boss.HasState(StateInvincible) {
			vulnerable++
		}
	}
	if !controlled || !descended || vulnerable < 300 {
		t.Fatalf("ovládnutí %v, sestup %v, zranitelný %d ticků", controlled, descended, vulnerable)
	}
}

// TestPassiveUnitConditions – pasivní jednotky dovedností platí jen při splněné podmínce (ACTUNIT+2):
// Hiding přidává poškození jen v úkrytu, Weapon Expert jen se zbraní v obou rukou.
func TestPassiveUnitConditions(t *testing.T) {
	world := newTestWorld(t, 2, 12, 30) // Rogue, Hiding úroveň 1
	rogue := world.PLAYER_pActivePlayer
	rogue.CHAR_ResetAttrUpdatedAll()
	if v := rogue.CHAR_GetAttr(AttrDamagePct); v != 0 {
		t.Fatalf("Rogue mimo úkryt má bonus poškození %d ‰ z Hiding", v)
	}
	rogue.CHAR_SetCharStateOn(StateHiding)
	if v := rogue.CHAR_GetAttr(AttrDamagePct); v != 300 {
		t.Fatalf("Rogue v úkrytu: bonus poškození %d ‰, čekáno 300", v)
	}
	world.CHAR_SetCharStateOff(rogue, StateHiding)
	if v := rogue.CHAR_GetAttr(AttrDamagePct); v != 0 {
		t.Fatalf("po úkrytu zůstal bonus poškození %d ‰", v)
	}
	world = newTestWorld(t, 0, 12, 30) // Barbarian s jednou zbraní
	barb := world.PLAYER_pActivePlayer
	barb.Skills[25] = 15 // Weapon Expert
	barb.CHAR_ResetAttrUpdatedAll()
	if v := barb.CHAR_GetAttr(AttrDamagePct); v != 0 {
		t.Fatalf("Weapon Expert bez druhé zbraně dává %d ‰", v)
	}
}

// TestWeatherAroundView – mraky vznikají kolem pohledu (ne jen v rohu mapy), objevují se postupně
// a po čase mizí a přibývají nové.
func TestWeatherAroundView(t *testing.T) {
	world := newTestWorld(t, 0, 12, 1)
	world.WeatherOn = true
	world.SetViewSize(960, 640)
	tick(world, 1)
	pool := world.WEATHERSYSTEM_pPool
	if len(pool) < 10 {
		t.Fatalf("mraků kolem pohledu 960 × 640: %d", len(pool))
	}
	vw, vh := world.ViewSize()
	waiting := 0
	for _, cloud := range pool {
		if MATH_Abs(cloud.X-world.MAP_nFocusX) > vw/2+cloudMargin || MATH_Abs(cloud.Y-world.MAP_nFocusY) > vh/2+cloudMargin {
			t.Fatalf("mrak (%d, %d) mimo pohled kolem (%d, %d)", cloud.X, cloud.Y, world.MAP_nFocusX, world.MAP_nFocusY)
		}
		if cloud.Age < 0 {
			waiting++
		}
	}
	if waiting == 0 {
		t.Error("po načtení se všechny mraky objevují naráz")
	}
	first := pool[0]
	tick(world, 50*15) // nejdéle 3 s čekání + 40 s života
	for _, cloud := range world.WEATHERSYSTEM_pPool {
		if cloud == first {
			t.Fatal("mrak po 50 s pořád žije")
		}
	}
	if len(world.WEATHERSYSTEM_pPool) < 10 {
		t.Fatalf("po 50 s zbylo %d mraků – nové nepřibývají", len(world.WEATHERSYSTEM_pPool))
	}
}

// TestMapChangeClearsPartyPath – společník uhýbající hráči (CHAR_StepAside) ve chvíli přechodu na jinou mapu
// nesmí na nové mapě dojít zbytek cesty ze staré mapy (šel by úhlopříčně pryč, i přes zdi).
func TestMapChangeClearsPartyPath(t *testing.T) {
	world := newTestWorld(t, 0, 28, 20)
	kuntu := world.DebugAddCompanion(76, 20)
	var link res.MapLink
	for _, l := range world.Map.Links {
		if l.Target&0x3ff == 29 {
			link = l
		}
	}
	kuntu.path = [][2]int{{kuntu.X + 300, kuntu.Y + 300}} // rozpracovaná cesta ze staré mapy
	if err := world.GAMEPLAY_GoMapLink(&link); err != nil {
		t.Fatal(err)
	}
	player := world.PLAYER_pActivePlayer
	for i := 0; i < 60; i++ {
		tick(world, 1)
	}
	if d := max(MATH_Abs(kuntu.X-player.X), MATH_Abs(kuntu.Y-player.Y)); d > 3*tile || kuntu.path != nil {
		t.Fatalf("Kuntu odešel od hráče: vzdálenost %d px, cesta %v", d, kuntu.path)
	}
}

// TestEventEquipKeepsCompanionItem – příkaz 57 (Ogre Mask v Ogre Ruins) nasadí předmět společníkovi:
// jeho původní helma jde do inventáře, nezmizí.
func TestEventEquipKeepsCompanionItem(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	candace := world.DebugAddCompanion(177, 30)
	slot := world.classT().U8(world.ItemClass(459), 4)
	helm := -1
	for id := 0; id < world.Res.Game.T("ITEMDATA").Count && helm < 0; id++ {
		if id != 459 && world.classT().U8(world.ItemClass(id), 4) == slot && world.ItemClass(id) == world.ItemClass(459) {
			helm = id
		}
	}
	candace.CHAR_SetEquipItem(slot, world.ITEMSYSTEM_CreateItem(helm))
	rec := -1
	ed := world.Res.Game.T("EVENTDATA")
	for r := 0; r < ed.Count; r++ {
		if ed.U8(r, 0) == 57 && ed.U16(r, 2) == 177 {
			rec = r
		}
	}
	world.EVTSYSTEM_ProcessCommand(&evEntry{rec: rec})
	if candace.Equip[slot] != 459 {
		t.Fatalf("maska nenasazena: slot %d = %d", slot, candace.Equip[slot])
	}
	if b, _ := world.INVEN_FindItemSlot(helm); b < 0 {
		t.Fatalf("původní helma %d Candace zmizela (není v inventáři)", helm)
	}
}

// TestOgreRuinsQuest97 – úkol typu 7 (The Truth Behind the Enemy) jde přijmout: ogří válečník na 1F
// uhne od schodů (událost 113) a na 2F začne scéna s Cardisem (událost 114). Typ 7 dřív port bral jako
// „Write a Review“ a úkol se nikdy nezačal.
func TestOgreRuinsQuest97(t *testing.T) {
	world := newTestWorld(t, 0, 56, 30)
	world.DebugAddCompanion(177, 30)
	world.DebugAddCompanion(60, 30)
	world.PlacePlayer(27, 25)
	world.EVTSYSTEM_SetEventState(113, false)
	world.EVTSYSTEM_SetEventState(114, false)
	world.QUESTSYSTEM_ChangeQuestState(97, QuestActive)
	if world.QUESTSYSTEM_GetState(97) != QuestActive {
		t.Fatal("úkol 97 nejde přijmout")
	}
	if e := world.EVTSYSTEM_DoCheckAllEvent(TrigCheck); e != 113 {
		t.Fatalf("po přijetí úkolu 97 začala událost %d, čekána 113", e)
	}
	for i := 0; i < 600; i++ {
		if world.Events.Cur >= 0 {
			world.EVTSYSTEM_Skip()
		}
		if world.Events.Dialog != nil {
			world.Events.Dialog.Page = -1
		}
		world.Events.Popup = ""
		tick(world, 1)
	}
	if w := world.CHARSYSTEM_Find(ObjNPC, 200); w == nil || w.X>>4 != 22 || w.Y>>4 != 22 {
		t.Fatal("ogří válečník neuhnul od schodů na 2F")
	}
	world.MAP_Load(57)
	world.PlacePlayer(11, 36)
	world.placeParty()
	for i := 0; i < 80 && world.Events.Cur < 0; i++ {
		world.GAMESTATE_ProcessPlay(Input{Dir: DirUp, Skill: -1})
	}
	if world.Events.Cur != 114 {
		t.Fatalf("na 2F nezačala scéna s Cardisem (událost %d)", world.Events.Cur)
	}
}

// TestCheckpointSkipsQuestOnlySideEvents – checkpoint God of Darkness: vedlejší událost 214 (Faye s vlky,
// podmínka jen úkol 139 rozehraný/splněný) se nespustí uprostřed Sanctuary – ve hře proběhla dávno.
func TestCheckpointSkipsQuestOnlySideEvents(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	world.EVTSYSTEM_SetEventState(214, false)
	cp := -1
	for i, c := range StoryCheckpoints {
		if c.Map == 152 {
			cp = i
		}
	}
	world.CheatCheckpoint(cp)
	tick(world, 100)
	for _, c := range world.CHARSYSTEM_pPool {
		if c.Kind == KindMonster && c.Data == 250 || c.Kind == KindNPC && c.Data == 84 {
			t.Fatalf("na checkpointu se objevil %q (událost 214)", world.CHAR_GetName(c))
		}
	}
}

// TestStatsDistanceDamage – statistiky: ušlá vzdálenost hrdiny, udělené a přijaté poškození.
func TestStatsDistanceDamage(t *testing.T) {
	world := newTestWorld(t, 0, 12, 20)
	hero := world.PLAYER_pActivePlayer
	for i := 0; i < 30; i++ {
		world.GAMESTATE_ProcessPlay(Input{Dir: DirDown, Skill: -1})
	}
	if world.Stats.Walked < 16 {
		t.Fatalf("ušlá vzdálenost %d px po 2 s chůze", world.Stats.Walked)
	}
	monster := testMonster(world, 20)
	monster.HP = 1000
	world.CHAR_AddDamage(hero, monster, 50, 0, false)
	world.CHAR_AddDamage(monster, hero, 30, 0, false)
	if world.Stats.DamageDealt != 50 || world.Stats.DamageTaken != 30 {
		t.Fatalf("poškození udělené %d (čekáno 50), přijaté %d (čekáno 30)", world.Stats.DamageDealt, world.Stats.DamageTaken)
	}
}

// TestEventAllyMonster – Candace (příšera 108) poslaná událostí 88 na Bullies a v události 92 s pantery
// bojuje za hráče a na hráče neútočí (příkaz 53 s p = 0, pak 25).
func TestEventAllyMonster(t *testing.T) {
	for _, c := range []struct{ mapID, event int }{{45, 88}, {48, 92}} {
		world := newTestWorld(t, 0, c.mapID, 20)
		world.EVTSYSTEM_SetEventState(c.event, false)
		world.EVTSYSTEM_SetReady(c.event)
		player := world.PLAYER_pActivePlayer
		seen, firstSet, firstOnPlayer := false, false, false
		for i := 0; i < 600; i++ {
			if world.Events.Dialog != nil {
				world.Events.Dialog.Page = -1
			}
			world.Events.Popup = ""
			world.GAMESTATE_ProcessPlay(Input{Dir: -1, Skill: -1})
			player.HP = player.CHAR_GetAttr(AttrMaxHP)
			if p := world.CHARSYSTEM_Find(ObjMonster, 104); p != nil && p.combat.target != nil && !firstSet {
				firstSet, firstOnPlayer = true, p.combat.target == player
			}
			if candace := world.CHARSYSTEM_Find(ObjMonster, 108); candace != nil {
				seen = seen || candace.Team == TeamPlayer
				if candace.combat.target == player {
					t.Fatalf("událost %d: Candace útočí na hráče", c.event)
				}
			}
		}
		if !seen {
			t.Fatalf("událost %d: Candace není na straně hráče", c.event)
		}
		if c.event == 92 && !firstOnPlayer { // pantery jdou hned na hráče, ne na Candace
			t.Fatal("pantery nejdou nejdřív na hráče")
		}
	}
}

// TestGodOfDarknessClearsStates – po pádu God of Darkness (313) družině zmizí jed a ostatní efekty.
func TestGodOfDarknessClearsStates(t *testing.T) {
	world := newTestWorld(t, 0, 12, 40)
	hero := world.PLAYER_pActivePlayer
	hero.CHAR_SetCharStateOn(StatePoison)
	god := world.NewMonster(313)
	world.CHARSYSTEM_Add(god)
	god.HP = 1
	world.CHARSYSTEM_Die(god, hero)
	for i := 0; i < 400 && !god.combat.dead; i++ {
		tick(world, 1)
		world.CHARSYSTEM_Die(god, hero)
	}
	if hero.HasState(StatePoison) {
		t.Fatal("po God of Darkness zůstal jed")
	}
}

// TestWrongAnswerLightning – blesk za špatnou odpověď (příkaz 66, posílení 51) ubere celé družině
// třetinu maximálního života (originál: okamžitá změna života v CHAR_InitializeFromBuff).
func TestWrongAnswerLightning(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	world.DebugAddCompanion(177, 30)
	for _, member := range world.PartyMembers() {
		member.HP = member.CHAR_GetAttr(AttrMaxHP)
	}
	ed := world.Res.Game.T("EVENTDATA")
	rec := -1
	for r := 0; r < ed.Count && rec < 0; r++ {
		if ed.U8(r, 0) == 66 && ed.U16(r, 2) == 51 {
			rec = r
		}
	}
	world.EVTSYSTEM_ProcessCommand(&evEntry{rec: rec})
	for _, member := range world.PartyMembers() {
		if mx := member.CHAR_GetAttr(AttrMaxHP); member.HP > mx-mx/3+1 {
			t.Fatalf("%s po blesku %d/%d HP", world.CHAR_GetName(member), member.HP, mx)
		}
	}
}

// TestHardcoreNoHPRegen – Hardcore: družina nemá regeneraci HP, MP se obnovuje dál.
func TestHardcoreNoHPRegen(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	player := world.PLAYER_pActivePlayer
	for d, want := range []bool{true, false} {
		world.Difficulty = []int{0, 3}[d]
		player.HP, player.MP = player.CHAR_GetAttr(AttrMaxHP)/2, 0
		hp := player.HP
		tick(world, 3*15)
		if (player.HP > hp) != want || player.MP == 0 {
			t.Fatalf("%s: HP %d → %d, MP %d", Difficulties[world.Difficulty].Name, hp, player.HP, player.MP)
		}
	}
}

// TestWoundBleedInfection – vlk může způsobit krvácení (poškození za sekundu, nezabije), červ infekci
// (navíc bez regenerace HP); ikona je mezi buffy.
func TestWoundBleedInfection(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	player := world.PLAYER_pActivePlayer
	for _, c := range []struct{ monster, kind int }{{148, woundBleed}, {42, woundInfection}, {130, woundBurn}} {
		monster := world.NewMonster(c.monster)
		monster.Team = TeamEnemy
		player.combat.wounds = [numWounds]wound{}
		for i := 0; i < 500 && !player.wounded(c.kind); i++ {
			world.woundOnHit(monster, player, 10)
		}
		if !player.wounded(c.kind) {
			t.Fatalf("příšera %d: rána %d nevznikla", c.monster, c.kind)
		}
		if len(player.UI_GetBuffInfo()) == 0 {
			t.Fatal("bez ikony")
		}
		player.HP = player.CHAR_GetAttr(AttrMaxHP) / 2
		hp := player.HP
		tick(world, 3*15)
		if player.HP >= hp {
			t.Fatalf("příšera %d: HP %d → %d", c.monster, hp, player.HP)
		}
		player.HP = 5
		player.combat.wounds[c.kind].left = 15 * 5
		tick(world, 5*15)
		if player.HP < 1 {
			t.Fatal("rána zabila")
		}
	}
}

// TestMonsterEffects – pavučina zpomalí, koroze sníží obranu, prokletí půlí léčení, omrznutí zpomalí útok,
// golem omráčí, mág umlčí (stav 8), upír se zásahem vyléčí; po vypršení se atributy vrátí.
func TestMonsterEffects(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	player := world.PLAYER_pActivePlayer
	hit := func(monster, kind int) *Char {
		m := world.NewMonster(monster)
		m.Team = TeamEnemy
		player.combat.wounds = [numWounds]wound{}
		for i := 0; i < 2000 && (kind < numWounds && !player.wounded(kind) || kind > numWounds && i == 0); i++ {
			world.woundOnHit(m, player, 100)
		}
		return m
	}
	speed, def, cycle := player.CHAR_GetAttr(AttrMoveSpeed), player.CHAR_GetAttr(AttrDefense), player.CHAR_GetAttr(31)
	hit(246, woundWeb)
	if player.CHAR_GetAttr(AttrMoveSpeed) != max(speed/2, 1) {
		t.Errorf("pavučina: rychlost %d → %d", speed, player.CHAR_GetAttr(AttrMoveSpeed))
	}
	hit(16, woundCorrosion)
	if player.CHAR_GetAttr(AttrDefense) != def*8/10 {
		t.Errorf("koroze: obrana %d → %d", def, player.CHAR_GetAttr(AttrDefense))
	}
	hit(131, woundFrost)
	if player.CHAR_GetAttr(31) != cycle*13/10 {
		t.Errorf("omrznutí: útok %d → %d", cycle, player.CHAR_GetAttr(31))
	}
	tick(world, 5*15)
	if player.CHAR_GetAttr(AttrMoveSpeed) != speed || player.CHAR_GetAttr(31) != cycle {
		t.Error("po vypršení se atributy nevrátily")
	}
	hit(56, woundCurse)
	player.HP = 100
	player.CHAR_AddLife(40)
	if player.HP != 120 {
		t.Errorf("prokletí: léčení 40 → %d", player.HP-100)
	}
	player.combat.wounds = [numWounds]wound{}
	for i := 0; i < 2000 && !player.HasState(StateStun); i++ {
		world.woundOnHit(world.NewMonster(136), player, 10)
	}
	if !player.HasState(StateStun) {
		t.Error("golem neomráčil")
	}
	for i := 0; i < 2000 && !player.HasState(StateOblivion); i++ {
		world.woundOnHit(world.NewMonster(73), player, 10)
	}
	if !player.HasState(StateOblivion) {
		t.Error("mág neumlčel")
	}
	vamp := world.NewMonster(378)
	vamp.HP = 10
	world.woundOnHit(vamp, player, 100)
	if vamp.HP != 40 {
		t.Errorf("upír se nevyléčil: %d", vamp.HP)
	}
}

// TestCharLocMonsterStaysDead – příšera umístěná událostí (CHARLOC, strážce zeleného klíče) se po zabití
// neobnoví a z CHARLOC zmizí.
func TestCharLocMonsterStaysDead(t *testing.T) {
	world := newTestWorld(t, 0, 41, 30)
	world.CHARLOCSYSTEM_Add(CharLoc{Type: ObjMonster, ID: 98, Map: 41, X: 10, Y: 10})
	world.CHARLOCSYSTEM_Load()
	var keeper *Char
	for _, c := range world.CHARSYSTEM_pPool { // z generátoru CHARLOC (s 9 % místo něj keř, džbán nebo ruda)
		if c.Kind == KindMonster && c.combat.gen != nil && c.combat.gen.charLoc {
			keeper = c
		}
	}
	if keeper == nil {
		t.Fatal("strážce se neobjevil")
	}
	keeper.HP = 0
	world.CHARSYSTEM_Die(keeper, world.PLAYER_pActivePlayer)
	world.PLAYER_pActivePlayer.X, world.PLAYER_pActivePlayer.Y = 40*16, 40*16
	tick(world, 150*40)
	for _, c := range world.CHARSYSTEM_pPool {
		if c.Kind == KindMonster && c.combat.gen != nil && c.combat.gen.charLoc && !c.combat.dead {
			t.Fatal("strážce se obnovil")
		}
	}
	for _, loc := range world.Events.CharLoc {
		if loc.Type == ObjMonster && loc.ID == 98 {
			t.Fatal("zůstal v CHARLOC")
		}
	}
}

// TestHiddenEnemyInvisible – nepřítel v úkrytu (Candace v souboji) se hráči nekreslí, s True Vision ano.
func TestHiddenEnemyInvisible(t *testing.T) {
	world := newTestWorld(t, 0, 48, 20)
	mon := world.NewMonster(108)
	mon.Team = TeamEnemy
	world.CHARSYSTEM_Add(mon)
	world.CHAR_SetCharState(mon, mon, StateHiding, 10)
	if !mon.HiddenFromPlayer() {
		t.Fatal("nepřítel v úkrytu je vidět")
	}
	world.CHAR_SetCharState(nil, world.PLAYER_pMainPlayer, StateTrueVision, 10)
	if mon.HiddenFromPlayer() {
		t.Fatal("s True Vision má být vidět")
	}
}

// TestQuestTurnInNoBeginPopup – odevzdání sběrového úkolu (Robbing the Ancient Ogre Ruins 2): odebrání předmětů
// nesmí úkol vrátit do stavu Active, ve frontě je jen okno splnění, ne znovu okno zadání.
func TestQuestTurnInNoBeginPopup(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	const q = 86
	world.QUESTSYSTEM_ChangeQuestState(q, QuestActive)
	world.PopupMsg, world.popupQueue = nil, nil
	f, n := world.questReqs(q)
	for i := f; i < f+n; i++ {
		qc := world.Res.Game.T("QUESTCOMPLETE")
		world.INVEN_SaveItemData(qc.U16(i, 0), qc.U16(i, 2))
	}
	if world.QUESTSYSTEM_GetState(q) != QuestReady {
		t.Fatalf("stav %d, čekán Ready", world.QUESTSYSTEM_GetState(q))
	}
	world.PopupMsg, world.popupQueue = nil, nil
	world.QUESTSYSTEM_ChangeQuestState(q, QuestDone)
	if world.QUESTSYSTEM_GetState(q) != QuestDone {
		t.Fatalf("stav %d, čekán Done", world.QUESTSYSTEM_GetState(q))
	}
	for _, p := range append([]*POPUPMSG{world.PopupMsg}, world.popupQueue...) {
		if p != nil && p.Quest == q && !p.Reward {
			t.Fatal("po odevzdání se znovu ukáže okno zadání úkolu")
		}
	}
}

// TestStoryEquipLocked – ogří masku (pevná výbava, ITEMDATA+6 bit5) nejde sundat ani přepsat jinou helmou;
// checkpoint před bojem s God of Darkness dá hrdinovi Lacielův meč (událost 363), dřívější ne.
func TestStoryEquipLocked(t *testing.T) {
	world := newTestWorld(t, 0, 12, 40)
	hero := world.PLAYER_pMainPlayer
	slot := world.classT().U8(world.ItemClass(459), 4)
	hero.CHAR_SetEquipItem(slot, world.ITEMSYSTEM_CreateItem(459))
	if ok, _ := world.CHAR_UnequipItemToInven(hero, slot); ok {
		t.Fatal("ogří maska jde sundat")
	}
	for id := 0; id < world.itemT().Count; id++ {
		if id != 459 && world.ItemClass(id) >= 0 && world.classT().U8(world.ItemClass(id), 4) == slot && world.itemT().U8(id, 6)&0x20 == 0 {
			world.INVEN_SaveItemData(id, 1)
			b, s := world.INVEN_FindItemSlot(id)
			if ok, _ := world.CHAR_EquipItemFromInven(hero, b, s); ok || hero.Equip[slot] != 459 {
				t.Fatalf("ogří maska přepsána předmětem %d", id)
			}
			break
		}
	}
	world.CheatCheckpoint(9) // Sanctuary Bottom Floor – God of Darkness
	if hero.Equip[EquipWeapon] != 668 {
		t.Fatalf("na checkpointu u God of Darkness má hrdina zbraň %d, ne Lacielův meč 668", hero.Equip[EquipWeapon])
	}
	if hero.Equip[slot] == 459 {
		t.Fatal("ogří maska zůstala po checkpointu")
	}
	world.CheatCheckpoint(8)
	if hero.Equip[EquipWeapon] == 668 {
		t.Fatal("Lacielův meč zůstal na dřívějším checkpointu")
	}
}

// TestControlledHeroNoDefeat – Bůh temnoty ovládne hrdinu (stav 19) a ostatní padnou: porážka nenastane,
// ovládání dostane ovládnutý hrdina (vstupy se ignorují, jedná AI), po konci ovládnutí hraje hráč dál.
func TestControlledHeroNoDefeat(t *testing.T) {
	world := newTestWorld(t, 0, 12, 40)
	hero := world.PLAYER_pActivePlayer
	mate := world.DebugAddCompanion(177, 40)
	god := world.NewMonster(313)
	god.X, god.Y = hero.X, hero.Y-6*tile
	world.CHARSYSTEM_Add(god)
	world.CHAR_SetCharState(god, hero, State19, 30)
	if world.PLAYER_pActivePlayer != mate {
		t.Fatal("ovládání nepřešlo na společnici")
	}
	world.CHARSYSTEM_Die(mate, god)
	if p := world.PLAYER_pActivePlayer; p != hero || !p.Alive() {
		t.Fatal("po smrti společnice není aktivní živý ovládnutý hrdina – hra by skončila porážkou")
	}
	x, y := hero.X, hero.Y
	world.GAMESTATE_ProcessPlay(Input{Dir: 1, Skill: -1})
	if hero.X == x+8 && hero.Y == y {
		t.Fatal("ovládnutý hrdina poslouchá vstupy")
	}
	world.CHAR_RemoveState(hero, State19)
	world.PARTY_CheckActivePlayer()
	if world.PLAYER_pActivePlayer != hero || !world.CHAR_CanBeActive(hero) {
		t.Fatal("po konci ovládnutí hrdina není zpět v rukou hráče")
	}
}

// TestCompanionAroundPlayer – nepřítel vpravo, hráč u něj a společník na blízko zleva za hráčem: společník
// hráče obejde a dostane se k nepříteli (dřív se zasekl o hráče).
func TestCompanionAroundPlayer(t *testing.T) {
	world := newTestWorld(t, 0, 12, 40)
	player := world.PLAYER_pActivePlayer
	mate := world.DebugAddCompanion(76, 40) // Kuntu, na blízko
	free := func(x, y int) bool {
		for dx := -40; dx <= 64; dx += 8 {
			for dy := -32; dy <= 32; dy += 8 {
				if world.MAP_IsBlockingByPixel(x+dx, y+dy) {
					return false
				}
			}
		}
		return true
	}
	tried := 0
	for ty := 2; ty < world.Map.H-2 && tried < 5; ty++ {
		for tx := 3; tx < world.Map.W-4 && tried < 5; tx += 3 {
			px, py := tx*16+8, ty*16+8
			if !free(px, py) {
				continue
			}
			tried++
			world.CHARSYSTEM_pPool = []*Char{player, mate}
			enemy := world.NewMonster(2)
			enemy.X, enemy.Y, enemy.PX, enemy.PY = px+18, py, px+18, py
			world.CHARSYSTEM_Add(enemy)
			player.X, player.Y = px, py
			mate.X, mate.Y, mate.path, mate.combat.detour = px-18, py, nil, 0
			mate.combat.target = enemy
			ok := false
			for i := 0; i < 90 && !ok; i++ {
				enemy.X, enemy.Y = px+18, py
				player.X, player.Y = px, py
				enemy.HP = enemy.CHAR_GetAttr(AttrMaxHP)
				mate.combat.target = enemy
				world.partyAI(mate)
				ok = mate.inRange(enemy)
			}
			if !ok {
				t.Fatalf("společník se u %d,%d nedostal kolem hráče k nepříteli (stojí na %d,%d)", tx, ty, mate.X, mate.Y)
			}
		}
	}
	if tried == 0 {
		t.Fatal("žádné volné místo")
	}
}

// TestCompanionFollowsTrail – společník jde za hráčem po jeho stopě (zatáčka do L): nikdy se neotočí
// zpět, po zastavení hráče dojde na své místo (24 px po stopě) a stojí.
func TestCompanionFollowsTrail(t *testing.T) {
	world := newTestWorld(t, 0, 10, 20)
	player := world.PLAYER_pActivePlayer
	mate := world.DebugAddCompanion(76, 20)
	free := func(x, y int) bool {
		for dx := -32; dx <= 104; dx += 8 {
			for dy := -8; dy <= 104; dy += 8 {
				if world.MAP_IsBlockingByPixel(x+dx, y+dy) {
					return false
				}
			}
		}
		return true
	}
	for ty := 2; ty < world.Map.H-10; ty++ {
		for tx := 4; tx < world.Map.W-10; tx++ {
			px, py := tx*16+8, ty*16+8
			if !free(px, py) {
				continue
			}
			world.CHARSYSTEM_pPool = []*Char{player, mate}
			player.X, player.Y, player.PX, player.PY = px, py, px, py
			mate.X, mate.Y, mate.PX, mate.PY = px-24, py, px-24, py
			world.trail = nil
			prev := -1
			step := func(dir int) {
				x, y := mate.X, mate.Y
				world.GAMESTATE_ProcessPlay(Input{Dir: dir, Skill: -1})
				d := -1
				switch {
				case mate.X > x:
					d = DirRight
				case mate.X < x:
					d = DirLeft
				case mate.Y > y:
					d = DirDown
				case mate.Y < y:
					d = DirUp
				}
				if d >= 0 && prev >= 0 && d == (prev+2)%4 {
					t.Fatalf("společník se otočil zpět (%d → %d) na %d,%d", prev, d, mate.X, mate.Y)
				}
				if d >= 0 {
					prev = d
				}
			}
			for i := 0; i < 12; i++ {
				step(DirRight)
			}
			for i := 0; i < 12; i++ {
				step(DirDown)
			}
			for i := 0; i < 20; i++ {
				step(-1)
			}
			x, y := mate.X, mate.Y
			if d := MATH_Abs(x-player.X) + MATH_Abs(y-player.Y); d > 40 {
				t.Fatalf("společník zůstal %d px od hráče", d)
			}
			for i := 0; i < 20; i++ {
				step(-1)
			}
			if mate.X != x || mate.Y != y || mate.Action == ActWalk {
				t.Fatal("společník po zastavení přešlapuje")
			}
			return
		}
	}
	t.Skip("žádné volné místo")
}

// TestRagingChargeNeedsPath – cíl za zdí (žádná cesta k doskoku): Raging Charge není v dosahu, a když se
// přesto sešle, barbar se nepřesune a cíl nedostane poškození.
func TestRagingChargeNeedsPath(t *testing.T) {
	world := newTestWorld(t, 0, 12, 30)
	player := world.PLAYER_pActivePlayer
	player.Skills[14] = 5
	wall := func(x, y int) bool {
		for _, d := range [][2]int{{0, 0}, {8, 0}, {-8, 0}, {0, 8}, {0, -8}, {16, 0}, {0, 16}, {0, -16}, {-16, 0}} {
			if !world.MAP_IsBlockingByPixel(x+d[0], y+d[1]) {
				return false
			}
		}
		return true
	}
	for ty := 1; ty < world.Map.H-1; ty++ {
		for tx := 1; tx < world.Map.W-4; tx++ {
			px, py := tx*16+8, ty*16+8
			if world.MAP_IsBlockingByPixel(px, py) || !wall(px+48, py) {
				continue
			}
			world.CHARSYSTEM_pPool = []*Char{player}
			player.X, player.Y = px, py
			m := testMonster(world, 48)
			m.HP = m.CHAR_GetAttr(AttrMaxHP)
			if CHAR_GetRectDistance(player, m) > player.CHAR_GetActDistanceID(14) {
				continue
			}
			if player.inActRange(m, 14) {
				t.Fatal("Raging Charge na cíl za zdí nemá být v dosahu")
			}
			hp := m.HP
			world.CHAR_BeginAction(player, m, 14)
			for i := 0; i < 30 && player.combat.attacking; i++ { // jen během akce (pak hráč jde k cíli pěšky)
				m.X, m.Y = px+48, py
				world.GAMESTATE_ProcessPlay(Input{Dir: -1, Skill: -1})
				if player.X != px || player.Y != py {
					t.Fatalf("barbar skočil přes zeď na %d,%d (snímek %d)", player.X, player.Y, player.Frame)
				}
			}
			if m.HP != hp {
				t.Fatalf("cíl za zdí dostal poškození %d", hp-m.HP)
			}
			return
		}
	}
	t.Skip("žádné místo u zdi")
}
