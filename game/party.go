package game

import (
	"fmt"
	"log"
	"slices"

	"inotia3/res"
)

// PARTY_AddHPMP – doplní život a manu celé družině.
func (world *World) PARTY_AddHPMP(hp, mp int) bool {
	if hp <= 0 && mp <= 0 {
		return false
	}
	any := false
	for _, member := range world.PartyMembers() { // celá živá družina (i aktivní postava)
		if member == nil || !member.Alive() {
			continue
		}
		done := false
		if hp > 0 && member.HP < member.CHAR_GetAttr(AttrMaxHP) {
			member.CHAR_AddLife(hp)
			done = true
		}
		if mp > 0 && member.MP < member.CHAR_GetAttr(AttrMaxMP) {
			member.CHAR_AddMana(mp)
			done = true
		}
		if done {
			world.CHAR_AddActEffect(member, member, 59)
			any = true
		}
	}
	return any
}

// PARTY_ResetAttrUpdatedAll – po změně nasazeného předmětu přepočítat atributy celé družiny.
func (world *World) PARTY_ResetAttrUpdatedAll() {
	for _, character := range world.PartyMembers() {
		character.CHAR_ResetAttrUpdatedAll()
	}
}

// Družina – PARTY_*: společníci, kteří chodí s hlavní postavou.

const MaxParty = 3 // hlavní postava + 2 společníci

// PartyMembers – hlavní postava a společníci.
func (world *World) PartyMembers() []*Char {
	var out []*Char
	if world.PLAYER_pActivePlayer != nil {
		out = append(out, world.PLAYER_pActivePlayer)
	}
	for _, character := range world.PARTY_pChar {
		if character != world.PLAYER_pActivePlayer {
			out = append(out, character)
		}
	}
	return out
}

func (world *World) inParty(character *Char) bool {
	for _, other := range world.PARTY_pChar {
		if other == character {
			return true
		}
	}
	return false
}

// PARTY_IncludeEvent – přidá postavu do družiny (příkaz události).
func (world *World) PARTY_IncludeEvent(character *Char) bool {
	if character == nil || character == world.PLAYER_pActivePlayer {
		return false
	}
	if known := world.companionOf(character.Data); known != nil && known != character && character.Kind == KindNPC && !character.merc {
		world.CHARSYSTEM_Remove(character) // kopie: do družiny jde zapsaný společník, ne nová postava
		character = known
	}
	if world.inParty(character) {
		return true
	}
	if len(world.PARTY_pChar) >= MaxParty-1 {
		return false
	}
	character.Team = TeamPlayer
	character.hidden = false
	world.PARTY_pChar = append(world.PARTY_pChar, character)
	world.CHARSYSTEM_Add(character)
	world.removeFromRoster(character)
	world.releaseHeld(character)
	world.registerCompanion(character)
	world.partyLog(character, true)
	return true
}

// removeFromRoster – postava, která je v družině, už nečeká v seznamu.
func (world *World) removeFromRoster(character *Char) bool {
	for i, other := range world.Roster {
		if other == character {
			world.Roster = append(world.Roster[:i], world.Roster[i+1:]...)
			return true
		}
	}
	return false
}

// PARTY_MakeRoomForStory – příběh přidává postavu do plné družiny: poslední žoldnéř (jinak poslední
// člen, který může odejít) přejde do seznamu.
func (world *World) PARTY_MakeRoomForStory() {
	var leave *Char
	for _, member := range world.PARTY_pChar {
		if world.PARTY_CanLeave(member) && (leave == nil || member.merc || !leave.merc) {
			leave = member
		}
	}
	if leave != nil {
		defer world.because("party full – making room for a story character")()
		world.MERCENARYMANAGERMENU_ExcludeParty(leave)
	}
}

// PARTY_ExcludeEvent – odebere postavu z družiny (příkaz události).
func (world *World) PARTY_ExcludeEvent(character *Char) {
	for i, other := range world.PARTY_pChar {
		if other == character {
			world.PARTY_pChar = append(world.PARTY_pChar[:i], world.PARTY_pChar[i+1:]...)
			world.partyLog(character, false)
			if character.Kind == KindNPC {
				character.Team = TeamNPC
				if !character.merc { // PARTY_ExcludeEvent: slot zůstane (bit 2) – postava si drží úroveň i výbavu
					world.holdCompanion(character)
				}
			}
			return
		}
	}
}

// placeParty – společníci se po přechodu objeví u hlavní postavy.
func (world *World) placeParty() {
	player := world.PLAYER_pActivePlayer
	if player == nil {
		return
	}
	for i, character := range world.PARTY_pChar {
		if character == player || character.Dead() { // padlý leží na mapě, kde zemřel
			continue
		}
		x, y := dirStep(player.X, player.Y, (player.Dir+2)%4, 16*(i+1))
		if world.MAP_IsBlockingByPixel(x, y) {
			x, y = player.X, player.Y
		}
		character.X, character.Y, character.PX, character.PY = x, y, x, y
		character.Dir = player.Dir
		character.hidden = false
		world.CHARSYSTEM_Add(character)
	}
	for _, character := range world.CHARSYSTEM_pPool { // vyvolaní pomocníci (golem) vedle hráče
		if world.partySummon(character) {
			x, y, ok := world.CHAR_FindCharacterLocation(player, character, (player.Dir+1)%4, 16, 48)
			if !ok {
				x, y = player.X, player.Y
			}
			character.X, character.Y, character.PX, character.PY = x, y, x, y
			character.combat.homeX, character.combat.homeY = x, y
			character.Dir = player.Dir
		}
	}
}

// partySummon – živá vyvolaná postava (golem) hráče nebo člena družiny.
func (world *World) partySummon(character *Char) bool {
	if character == nil || character.removed || !character.Alive() || character.summoner == nil || character.summoner.Dead() ||
		character.CHAR_FindCharState(StateSummoned) == nil {
		return false
	}
	return character.summoner == world.PLAYER_pActivePlayer || world.inParty(character.summoner)
}

// ---------- část bez hrdiny (příkazy 54 / 55: za ??? v prologu a ve vzpomínkách) ----------
//
// Po dobu, kdy se hraje za jinou postavu, hrdina a jeho družina zmizí z mapy (v originálu je hrdina mimo
// a ovládaná postava jde sama); družina čeká ve world.Solo a po příkazu 55 se vrátí přesně taková, jaká byla.

// SOLO_Begin – příkaz 54: hrdina i družina pryč z mapy, členové do world.Solo.
func (world *World) SOLO_Begin() {
	for _, character := range world.PartyMembers() {
		world.CHARSYSTEM_Remove(character)
		if character == world.PLAYER_pMainPlayer {
			character.hidden = true // hrdina – vrátí ho příkaz 41/0 s hrdinou a 49
			continue
		}
		if !slices.Contains(world.Solo, character) {
			world.Solo = append(world.Solo, character)
		}
	}
	world.PARTY_pChar = nil
}

// SOLO_End – příkaz 55: družina z world.Solo zpět (na mapu ji postaví příkaz 49 s hrdinou).
func (world *World) SOLO_End() {
	for _, character := range world.Solo {
		if !world.inParty(character) && len(world.PARTY_pChar) < MaxParty-1 {
			character.Team = TeamPlayer
			world.PARTY_pChar = append(world.PARTY_pChar, character)
		}
	}
	world.Solo = nil
}

// InSolo – hraje se za jinou postavu než za hrdinu (statistiky a bestiář se nepočítají).
func (world *World) InSolo() bool {
	return world.mercBlock && world.PLAYER_pActivePlayer != nil && world.PLAYER_pActivePlayer != world.PLAYER_pMainPlayer
}

// placeMissingParty – členové družiny, kteří nejsou na mapě, se objeví u hlavní postavy.
func (world *World) placeMissingParty() {
	player := world.PLAYER_pActivePlayer
	if player == nil {
		return
	}
	for i, character := range world.PARTY_pChar {
		if character == player || character.Dead() || slices.Contains(world.CHARSYSTEM_pPool, character) {
			continue
		}
		x, y := dirStep(player.X, player.Y, (player.Dir+2)%4, 16*(i+1))
		if world.MAP_IsBlockingByPixel(x, y) {
			x, y = player.X, player.Y
		}
		character.X, character.Y, character.PX, character.PY = x, y, x, y
		character.Dir, character.hidden = player.Dir, false
		world.CHARSYSTEM_Add(character)
	}
}

// ---------- AI společníků (CHAR_ProcessAI pro družinu, PARTY_Follow) ----------

// partyAI – společník: brání družinu, útočí na cíl hlavní postavy, léčí, jinak jde za hlavní postavou.
func (world *World) partyAI(character *Char) {
	player := world.PLAYER_pActivePlayer
	if player == nil || character == player {
		return
	}
	world.updateTrail() // i během boje, aby stopa po něm navazovala
	combat := &character.combat
	target := combat.target
	if target != nil && (!target.Alive() || target.Hidden() || !character.CHAR_IsHostile(target)) {
		combat.target, target = nil, nil
	}
	// léčení: dovednost s cílem spojenec/družina, když někdo klesne pod polovinu
	if combat.cooldown == 0 && world.Tick%5 == 0 && character.CHAR_GetSkillUsage() == 1 {
		for _, member := range world.PartyMembers() {
			if member.Alive() && member.HP < member.CHAR_GetAttr(AttrMaxHP)/2 {
				if act := world.aiSkill(character, true); act >= 0 {
					world.CHAR_BeginAction(character, member, act)
					return
				}
				break
			}
		}
	}
	if target == nil {
		// CHAR_Follow: cíl hlavní postavy, když útočí; s „Auto Counterattack“ i nepřítel,
		// který napadá družinu
		if partner := player.combat.target; partner != nil && partner.Alive() && character.CHAR_IsHostile(partner) && (player.combat.attacking || character.CHAR_GetAutoAttack() == 1) {
			target = partner
		} else if character.CHAR_GetAutoAttack() == 1 && world.PLAYER_IsHateOn() {
			for _, other := range world.CHARSYSTEM_pPool {
				if !other.Alive() || other.Hidden() || !character.CHAR_IsHostile(other) {
					continue
				}
				if ot := other.combat.target; ot != nil && ot.Team == TeamPlayer && MATH_Abs(other.X-player.X) <= 8*tile && MATH_Abs(other.Y-player.Y) <= 8*tile {
					target = other
					break
				}
			}
		}
		combat.target = target
	}
	speed := max(character.CHAR_GetAttr(AttrMoveSpeed), 1)
	if target != nil {
		if character.inRange(target) {
			if combat.cooldown == 0 {
				if act := world.aiSkill(character, false); act >= 0 && world.inSkillRange(character, target, act) {
					world.CHAR_BeginAction(character, target, act)
					return
				}
				world.CHAR_StartAction(character, target)
			} else {
				character.CHAR_SetDirectionTo(target)
				if character.Action != ActStand {
					character.Action, character.Frame = ActStand, 0
				}
			}
			return
		}
		if character.Action != ActWalk {
			character.Action, character.Frame = ActWalk, 0
		}
		world.CHAR_MoveToTarget(character, target.X, target.Y, speed)
		return
	}
	if world.followTrail(character, speed) {
		return
	}
	// CHAR_Follow: drží se do 2 dlaždic od hlavní postavy, při velké vzdálenosti se přenese
	dx, dy := player.X-character.X, player.Y-character.Y
	d := max(MATH_Abs(dx), MATH_Abs(dy))
	switch {
	case d > 12*tile:
		character.X, character.Y, character.PX, character.PY = player.X, player.Y, player.X, player.Y
	case d > 2*tile:
		if character.Action != ActWalk {
			character.Action, character.Frame = ActWalk, 0
		}
		if !world.CHAR_MoveToTarget(character, player.X, player.Y, speed) {
			// průchod mezi postavami: bez kolize s hlavní postavou
			x, y := character.X, character.Y
			x += sign(dx) * min(MATH_Abs(dx), speed)
			if x == character.X {
				y += sign(dy) * min(MATH_Abs(dy), speed)
			}
			if !world.MAP_IsBlockingByPixel(x, y) {
				character.X, character.Y = x, y
			}
		}
	default:
		if character.Action == ActWalk {
			character.Action, character.Frame = ActStand, 0
		}
	}
}

// trailGap – rozestup členů družiny na stopě hráče (px po stopě; první člen 24 px za hráčem, další po 24 px).
const (
	trailGap = 24
	trailMax = 512
)

// updateTrail – jednou za tick přidá polohu ovládané postavy na konec stopy. Skok (přechod, teleport,
// Raging Charge), jiná mapa nebo jiná ovládaná postava stopu začnou znovu.
func (world *World) updateTrail() {
	player := world.PLAYER_pActivePlayer
	if world.trailTick == world.Tick && len(world.trail) > 0 || player == nil {
		return
	}
	world.trailTick = world.Tick
	p := [2]int{player.X, player.Y}
	if world.trailOwner != player || world.trailMap != world.MAP_nID {
		world.trail, world.trailOwner, world.trailMap = world.trail[:0], player, world.MAP_nID
	}
	if n := len(world.trail); n > 0 {
		last := world.trail[n-1]
		if last == p {
			return
		}
		if MATH_Abs(last[0]-p[0])+MATH_Abs(last[1]-p[1]) > 16 {
			world.trail = world.trail[:0]
		}
	}
	if len(world.trail) >= trailMax {
		world.trail = append(world.trail[:0], world.trail[trailMax/4:]...)
	}
	world.trail = append(world.trail, p)
}

// followTrail – port (místo CHAR_Follow): člen družiny (i vyvolaný golem) jde po stopě ovládané postavy na své
// místo v řadě. Stopa vede jen tudy, kudy hráč prošel, takže člen neuvízne u zdí ani nepřešlapuje mezi dvěma
// stejně dlouhými cestami; na místě zastaví. Vrací false, když člen na stopě není (po boji, po přechodu) –
// pak se vrací k hráči hledáním cesty, dokud stopu nenajde.
func (world *World) followTrail(character *Char, speed int) bool {
	world.updateTrail()
	trail, player := world.trail, world.PLAYER_pActivePlayer
	if len(trail) < 2 {
		return false
	}
	order := 1 // pořadí v řadě: živí členové družiny před ním, vyvolaní za celou družinou
	for _, member := range world.PARTY_pChar {
		if member == character {
			break
		}
		if member != player && member.Alive() && !member.removed {
			order++
		}
	}
	// cílové místo: trailGap × pořadí px po stopě za hráčem
	ti, acc := len(trail)-1, 0
	for ; ti > 0 && acc < trailGap*order; ti-- {
		acc += MATH_Abs(trail[ti][0]-trail[ti-1][0]) + MATH_Abs(trail[ti][1]-trail[ti-1][1])
	}
	// kde na stopě člen je: nejbližší bod do 12 px (při shodě novější)
	mi, best := -1, 12
	for i, p := range trail {
		if d := MATH_Abs(p[0]-character.X) + MATH_Abs(p[1]-character.Y); d <= best {
			mi, best = i, d
		}
	}
	if mi < 0 {
		return false
	}
	if mi >= ti { // na svém místě (nebo blíž, hráč se otočil): stojí
		if character.Action == ActWalk {
			character.Action, character.Frame = ActStand, 0
		}
		return true
	}
	// zaostává o víc než dvě místa: dohání o polovinu rychleji
	if behind := MATH_Abs(trail[ti][0]-character.X) + MATH_Abs(trail[ti][1]-character.Y); behind > 2*trailGap {
		speed += speed / 2
	}
	x, y, dir := character.X, character.Y, character.Dir
	for k := mi + 1; speed > 0; { // vždy k dalšímu bodu (nikdy zpět k bližšímu staršímu)
		dx, dy := trail[k][0]-x, trail[k][1]-y
		if dx == 0 && dy == 0 {
			if k >= ti {
				break
			}
			k++
			continue
		}
		if MATH_Abs(dx) >= MATH_Abs(dy) {
			s := min(MATH_Abs(dx), speed)
			x += sign(dx) * s
			dir = DirRight
			if dx < 0 {
				dir = DirLeft
			}
			speed -= s
		} else {
			s := min(MATH_Abs(dy), speed)
			y += sign(dy) * s
			dir = DirDown
			if dy < 0 {
				dir = DirUp
			}
			speed -= s
		}
	}
	if x == character.X && y == character.Y {
		if character.Action == ActWalk {
			character.Action, character.Frame = ActStand, 0
		}
		return true
	}
	// na stopu vstoupila cizí postava (příšera, NPC): obejde ji hledáním cesty
	if blocker := world.CHARSYSTEM_GetCharacterBlock(character, x, y); blocker != nil && blocker != player &&
		!world.inParty(blocker) && !world.partySummon(blocker) {
		return false
	}
	character.X, character.Y, character.Dir = x, y, dir
	if character.Action != ActWalk {
		character.Action, character.Frame = ActWalk, 0
	}
	return true
}

// aiSkill – vhodná naučená aktivní dovednost (heal = léčivá na spojence), −1 = žádná.
func (world *World) aiSkill(character *Char, heal bool) int {
	actData := world.Res.Game.T("ACTDATA")
	actUnit := world.Res.Game.T("ACTUNIT")
	if character.CHAR_GetSkillUsage() != 1 || character.CHAR_IsInStateGroup(StateGroupNoAISkill) {
		return -1
	}
	for act, lvl := range character.Skills {
		if lvl <= 0 || world.CHAR_GetActionState(character, act) != 0 {
			continue
		}
		// CHAR_ProcessAIOnCombat: OFF nikdy, Normal s šancí 30 %, High vždy
		chance := [3]int{0, 30, 100}[min(max(character.CHAR_GetSkillAI(act), 0), 2)]
		if MATH_GetRandom(1, 99) >= chance {
			continue
		}
		tt := actData.U8(act, 2)
		if heal {
			if tt != TgtAlly && tt != TgtParty {
				continue
			}
			f, n := actData.U16(act, 16), actData.U8(act, 18)
			for i := f; i < f+n; i++ {
				if actUnit.U8(i, 0) == 5 { // léčení
					return act
				}
			}
			continue
		}
		if ACTDATA_NeedTarget(tt) || tt == TgtAreaSelf {
			return act
		}
	}
	return -1
}

// ---------- smrt, oživení, ovládání ----------

// PARTY_IsWipeout – celá družina je mrtvá.
func (world *World) PARTY_IsWipeout() bool {
	for _, member := range world.PartyMembers() {
		if member.Alive() {
			return false
		}
	}
	return true
}

// CHAR_CanBeActive – může postavu hráč ovládat? (živý člen družiny, ne pod cizí kontrolou)
func (world *World) CHAR_CanBeActive(character *Char) bool {
	return character != nil && character.Alive() && (character == world.PLAYER_pActivePlayer || world.inParty(character)) &&
		!character.CHAR_IsInStateGroup(StateGroupSwapPlayer)
}

// PARTY_SetNextActivePlayer – ovládání přejde na dalšího člena družiny, který ho může převzít.
func (world *World) PARTY_SetNextActivePlayer() bool {
	if world.mercBlock {
		return false
	}
	for _, character := range world.PARTY_pChar {
		if world.CHAR_CanBeActive(character) {
			world.PARTY_SetActivePlayer(character)
			return true
		}
	}
	return false
}

// PARTY_SetNextActivePlayerAnyway – nikdo volný: ovládání dostane kterýkoli živý člen, i ovládnutý nebo
// zmatený (jedná za něj AI, hráč jen čeká, než stav skončí); porážka až po smrti celé družiny.
func (world *World) PARTY_SetNextActivePlayerAnyway() bool {
	for _, character := range world.PARTY_pChar {
		if character != nil && character.Alive() && character != world.PLAYER_pActivePlayer {
			world.PARTY_SetActivePlayer(character)
			return true
		}
	}
	return false
}

// PARTY_CheckActivePlayer – když ovládaná postava padne nebo ji někdo ovládne (stavy 11, 19), ovládání
// přejde na dalšího člena; během událostí, které vyžadují hrdinu, se vrátí hrdinovi.
func (world *World) PARTY_CheckActivePlayer() {
	player := world.PLAYER_pActivePlayer
	if player == nil {
		return
	}
	if !player.Alive() || player.CHAR_IsInStateGroup(StateGroupSwapPlayer) {
		if !world.PARTY_SetNextActivePlayer() && !player.Alive() && !world.mercBlock {
			world.PARTY_SetNextActivePlayerAnyway()
		}
		return
	}
	if hero := world.PLAYER_pMainPlayer; world.mercBlock && player != hero && world.CHAR_CanBeActive(hero) {
		world.PARTY_SetActivePlayer(hero)
	}
}

// PARTY_SetActivePlayer – c (člen družiny) se stane ovládanou postavou; pořadí družiny se otočí,
// takže opakované přepínání projde všechny členy.
func (world *World) PARTY_SetActivePlayer(character *Char) {
	members := world.PartyMembers()
	for k, other := range members {
		if other != character || k == 0 {
			continue
		}
		world.PARTY_pChar = append(append([]*Char{}, members[k+1:]...), members[:k]...)
		world.PLAYER_pActivePlayer = character
		world.camChar = character
		character.combat.pendingSkill = -1
		character.fillShortcuts()
		return
	}
}

// DeadMembers – mrtví členové družiny.
func (world *World) DeadMembers() []*Char {
	var out []*Char
	for _, member := range world.PartyMembers() {
		if !member.Alive() {
			out = append(out, member)
		}
	}
	return out
}

// PARTY_GetReviveCost – 20 × úroveň za každého mrtvého člena.
func (world *World) PARTY_GetReviveCost() int {
	n := 0
	for _, member := range world.DeadMembers() {
		n += world.CHAR_GetReviveCost(member)
	}
	return n
}

// PARTY_MoveBack – zavření nabídky (PARTY_MoveBack: o krok zpět).
func (world *World) PARTY_MoveBack() {
	world.pendingLink = nil
	player := world.PLAYER_pActivePlayer
	player.X, player.Y = dirStep(player.X, player.Y, (player.Dir+2)%4, tile)
	player.PX, player.PY = player.X, player.Y
	world.lastTile = [3]int{world.MAP_nID, player.X >> 4, player.Y >> 4}
	world.placeParty()
}

// holdCompanion – společník z příběhu odpojený událostí čeká mimo družinu (ne v seznamu Mercenary Manageru);
// události a mapa ho najdou jako stejnou postavu, ne jako novou kopii.
func (world *World) holdCompanion(character *Char) {
	for _, other := range world.Held {
		if other == character {
			return
		}
	}
	world.Held = append(world.Held, character)
}

// releaseHeld – postava je zpět v družině.
func (world *World) releaseHeld(character *Char) {
	for i, other := range world.Held {
		if other == character {
			world.Held = append(world.Held[:i], world.Held[i+1:]...)
			return
		}
	}
}

// companionJoined – společník už s hráčem je: v družině, v seznamu Mercenary Manageru, nebo odpojený událostí.
func (world *World) companionJoined(character *Char) bool {
	if world.inParty(character) {
		return true
	}
	for _, list := range [][]*Char{world.Roster, world.Held} {
		for _, other := range list {
			if other == character {
				return true
			}
		}
	}
	return false
}

// ---------- společníci: jednou hraná postava se nikdy neztratí ----------
//
// world.Companions: každá postava z NPC (ne žoldnéř), která byla v družině nebo za kterou hráč hrál
// (Lasiel v prologu, Ameli…), podle čísla NPC. Nikdy se nemaže a nikdy nevzniká nová kopie: události,
// mapa i pozice postav (CHARLOC) najdou tutéž postavu s úrovní, výbavou a dovednostmi. Postava může být
// jen skrytá událostí nebo mimo družinu. Ukládá se celá (save: party/roster/held + „companions“).

// registerCompanion – zapíše postavu mezi společníky (jen první objekt daného NPC).
func (world *World) registerCompanion(character *Char) {
	if character == nil || character.Kind != KindNPC || character.merc {
		return
	}
	if world.Companions == nil {
		world.Companions = map[int]*Char{}
	}
	if _, ok := world.Companions[character.Data]; !ok {
		world.Companions[character.Data] = character
	}
}

// companionOf – zapsaný společník s daným NPC (nebo nil).
func (world *World) companionOf(id int) *Char {
	return world.Companions[id]
}

// awayCompanion – společník, který není v družině, v seznamu Mercenary Manageru ani hraný: událost nebo mapa
// ho použije jako tutéž postavu (dřív se tu vytvářela nová kopie na výchozí úrovni bez věcí).
func (world *World) awayCompanion(id int) *Char {
	character := world.Companions[id]
	if character == nil || character == world.PLAYER_pActivePlayer || world.inParty(character) {
		return nil
	}
	for _, other := range world.Roster {
		if other == character {
			return nil
		}
	}
	return character
}

// companionExtras – společníci mimo družinu, seznam i odpojené (ukládají se zvlášť).
func (world *World) companionExtras() []*Char {
	listed := map[*Char]bool{world.PLAYER_pMainPlayer: true, world.PLAYER_pActivePlayer: true}
	for _, list := range [][]*Char{world.PARTY_pChar, world.Roster, world.Held} {
		for _, character := range list {
			listed[character] = true
		}
	}
	var out []*Char
	for id := 0; id < 1024; id++ { // stálé pořadí v uložení
		if character := world.Companions[id]; character != nil && !listed[character] {
			out = append(out, character)
		}
	}
	return out
}

// partyLog – výpis do konzole: kdo se přidal / odešel a proč.
func (world *World) partyLog(character *Char, joined bool) {
	if world.quietParty || character == nil {
		return
	}
	verb := "left the party"
	if joined {
		verb = "joined the party"
	}
	kind := "companion"
	if character.merc {
		kind = "mercenary"
	}
	log.Printf("%s %s (NPC %d, lv %d) %s – %s", kind, world.CHAR_GetName(character), character.Data, character.Level, verb, world.partyReason())
}

// partyReason – co změnu způsobilo: příkaz právě běžící události, jinak důvod nastavený volajícím.
func (world *World) partyReason() string {
	if events := world.Events; events != nil && events.cmdRunning {
		names := map[int]string{18: "join party", 32: "leave party", 49: "switch main character"}
		return fmt.Sprintf("event %d, command %d (%s)", events.Cur, events.cmdNow, names[events.cmdNow])
	}
	if world.partyWhy != "" {
		return world.partyWhy
	}
	return "unknown reason"
}

// because – nastaví důvod změn družiny pro výpis (vrací funkci, která vrátí předchozí). Vnořený důvod
// (plná družina při checkpointu) se vypíše i s vnějším.
func (world *World) because(why string) func() {
	prev := world.partyWhy
	if prev != "" {
		why = prev + " → " + why
	}
	world.partyWhy = why
	return func() { world.partyWhy = prev }
}

// repairStoryAway – společník, kterého příběh naposledy odvedl (příkaz 32 odehrané události po posledním
// příkazu 18), nemá být v seznamu Mercenary Manageru (zkamenělá Ameli ve starších uloženích): jde mezi
// odpojené (Held) a vrátí ho až událost nebo cheat.
func (world *World) repairStoryAway() {
	last := map[int]bool{}
	for e := 0; e < world.evinfo().Count; e++ {
		if !world.EVTSYSTEM_GetEventState(e) {
			continue
		}
		for _, c := range world.evtCmds(e) {
			switch {
			case c.cmd == 18 && c.o == ObjNPC:
				last[c.id] = true
			case c.cmd == 32 && c.o == ObjNPC:
				last[c.id] = false
			}
		}
	}
	for _, character := range append([]*Char(nil), world.Roster...) {
		if joined, ok := last[character.Data]; ok && !joined && !character.merc {
			world.removeFromRoster(character)
			character.Team = TeamNPC
			world.holdCompanion(character)
		}
	}
}

// Žoldnéři – MERCENARYSYSTEM_*, MERCENARYMANAGERMENU_* a SKILLSEAL_*.
//
// Žoldnéře vytvoří Warrior Emblem (30/31, posvěcený 857 a třídní 980–985): buď přímo z inventáře
// (MERCENARYSYSTEM_UseItem), nebo v cechu (NPC funkce 37 „Recruit Mercenary“ → MERCENARYSYSTEM_MakeNewbie),
// kde nováček čeká v Mercenary Lobby (mapa 97, 168×200) a přidá se rozhovorem (funkce 38/39/40 z NPC 323).
// Šablony NPC podle třídy: 323 Barbarian, 324 Templar, 436 Rogue, 437 Shadow Hunter, 438 Priest, 439 Arch Mage;
// posvěcený znak (857, 980–985) dá s šancí CONST[24] % pojmenovaného hrdinu 493 + 2×třída + (0/1)
// se všemi dovednostmi a body navíc (CONST[25]). Úroveň = úroveň hlavní postavy, statistiky STATUSDICE_Roll
// (režim 0, posvěcený 2). Mimo družinu žijí v seznamu (Mercenary Manager, 15 míst), nejvýš 8 žoldnéřů.

const (
	MaxRoster    = 15 // MERCENARYSYSTEM_nSlotCount - 1
	MaxMercs     = 8  // MERCENARYSYSTEM_GetMercenaryNPCCount
	MercLobby    = 97 // MAP_nID s nováčkem
	SkillOpenAll = 0xffff
)

var mercNPC = [6]int{323, 324, 436, 437, 438, 439}

// allCompanions – družina (bez hlavní postavy) + seznam.
func (world *World) allCompanions() []*Char {
	var out []*Char
	for _, character := range world.PARTY_pChar {
		if character != world.PLAYER_pActivePlayer {
			out = append(out, character)
		}
	}
	return append(out, world.Roster...)
}

// MERCENARYSYSTEM_GetMercenaryNPCCount – počet najatých žoldnéřů.
func (world *World) MERCENARYSYSTEM_GetMercenaryNPCCount() int {
	n := 0
	for _, character := range world.allCompanions() {
		if character.merc {
			n++
		}
	}
	if world.Newbie != nil {
		n++
	}
	return n
}

// MERCENARYSYSTEM_ProduceCharacter – vytvoří nového žoldnéře.
func (world *World) MERCENARYSYSTEM_ProduceCharacter(seal *Item) *Char {
	cls := seal.MClass - 1
	if cls < 0 || cls > 5 {
		return nil
	}
	blessed := ITEMSYSTEM_IsBlessedMercenarySeal(seal.ID) && MATH_GetRandom(1, 99) < world.Res.Game.T("CONST").S16(24, 0)
	id := mercNPC[cls]
	if blessed {
		id = 493 + 2*cls + MATH_GetRandom(0, 1)
	}
	character := world.NewNPC(id)
	character.Class = cls
	character.merc = true
	character.Level, character.StatPoints = 1, 0
	lvl := 1
	if hero := world.PLAYER_pMainPlayer; hero != nil {
		lvl = hero.Level
	}
	character.CHAR_SetLevel(lvl)
	mode := 0
	if blessed {
		character.SkillOpen = 0xfffe
		character.SkillPoints = lvl + world.Res.Game.T("CONST").S16(25, 0)&0xff
		mode = 2
	} else {
		world.CHARSYSTEM_CreateSkillOpen(character)
		character.SkillPoints = lvl
	}
	if v, ok := world.STATUSDICE_Roll(cls, mode); ok {
		for i := 0; i < 6; i++ {
			character.stat[i] = v[i] + character.statMain[i] // CHAR_SetStatBase: kostky mění jen základ
		}
	}
	// bez zbraně by šel do boje s holýma rukama: základní zbraň třídy jako hrdina při vzniku (CHARCLASS+12)
	if character.Equip[EquipWeapon] < 0 {
		if item := world.Res.Game.T("CHARCLASS").U16(cls, 12); item > 0 {
			character.SetEquip(item)
		}
	}
	character.Team = TeamPlayer
	character.CHAR_ResetAttrUpdatedAll()
	character.HP, character.MP = character.CHAR_GetAttr(AttrMaxHP), character.CHAR_GetAttr(AttrMaxMP)
	return character
}

// joinMerc – PARTY_Include, jinak do seznamu (Mercenary Manager).
func (world *World) joinMerc(character *Char) string {
	if len(world.PARTY_pChar) < MaxParty-1 && !world.mercBlock {
		defer world.because("new mercenary")()
		world.PARTY_IncludeEvent(character)
		world.placeParty()
		character.situation, character.sitTicks = sitAppear, 0
	} else {
		world.Roster = append(world.Roster, character)
	}
	if world.QUESTSYSTEM_GetState(12) == QuestActive { // výukový úkol „najmi žoldnéře“
		world.QUESTSYSTEM_ChangeQuestState(12, QuestReady)
	}
	return res.CleanText(world.Res.Text.Get(world.Res.Game.T("SYMBOL").U16(112, 0)))
}

// MERCENARYSYSTEM_UseItem – žoldnéř přímo ze znaku v inventáři.
func (world *World) MERCENARYSYSTEM_UseItem(b, s int) string {
	stack := world.Inventory.Slots[b][s]
	if world.MERCENARYSYSTEM_GetMercenaryNPCCount() >= MaxMercs || len(world.allCompanions()) >= MaxRoster {
		return world.textData(78)
	}
	character := world.MERCENARYSYSTEM_ProduceCharacter(stack)
	if character == nil {
		return world.textData(8)
	}
	world.INVEN_RemoveItem(b, s, 1)
	msg := world.joinMerc(character)
	return fmt.Sprintf("%s has joined you. %s", world.CHAR_GetName(character), msg)
}

// MercSeals – GAMESTATE_EnterMercenary: znaky v inventáři.
func (world *World) MercSeals() []*Item {
	var out []*Item
	for b := range world.Inventory.Slots {
		for _, item := range world.Inventory.Slots[b] {
			if item != nil && ITEMSYSTEM_IsMercenarySeal(item.ID) {
				out = append(out, item)
			}
		}
	}
	return out
}

// MERCENARYSYSTEM_MakeNewbie – GAMESTATE_PressKeyMercenary: nováček čeká v Mercenary Lobby.
func (world *World) MERCENARYSYSTEM_MakeNewbie(seal *Item) string {
	if world.Newbie != nil {
		return world.textData(26)
	}
	b, s := world.findItemPtr(seal)
	if b < 0 {
		return world.textData(8)
	}
	character := world.MERCENARYSYSTEM_ProduceCharacter(seal)
	if character == nil {
		return world.textData(8)
	}
	character.Team = TeamNPC
	world.INVEN_RemoveItem(b, s, 1)
	world.Newbie = character
	if world.MAP_nID == MercLobby {
		world.MERCENARYSYSTEM_LoadNewbie()
	}
	return world.textData(27)
}

// MERCENARYSYSTEM_LoadNewbie – postaví nováčka do Mercenary Lobby.
func (world *World) MERCENARYSYSTEM_LoadNewbie() {
	character := world.Newbie
	if character == nil {
		return
	}
	character.X, character.Y, character.PX, character.PY, character.Dir = 168, 200, 168, 200, DirDown
	character.Team = TeamNPC
	character.hidden, character.removed = false, false
	character.situation, character.sitTicks = sitAppear, 0
	world.CHARSYSTEM_Add(character)
}

// MERCENARYSYSTEM_JoinNewbie – nováček se přidá ke společníkům (NPC funkce 38).
func (world *World) MERCENARYSYSTEM_JoinNewbie() string {
	character := world.Newbie
	if character == nil {
		return world.textData(33)
	}
	if len(world.allCompanions()) >= MaxRoster {
		return world.textData(78)
	}
	world.Newbie = nil
	character.Team = TeamPlayer
	if len(world.PARTY_pChar) < MaxParty-1 && !world.mercBlock {
		defer world.because("new mercenary")()
		world.PARTY_IncludeEvent(character)
		if world.QUESTSYSTEM_GetState(12) == QuestActive {
			world.QUESTSYSTEM_ChangeQuestState(12, QuestReady)
		}
		return res.CleanText(world.Res.Text.Get(world.Res.Game.T("SYMBOL").U16(112, 0)))
	}
	world.CHARSYSTEM_Remove(character)
	return world.joinMerc(character)
}

// MERCENARYSYSTEM_Release – propustí nováčka (NPC funkce 39).
func (world *World) MERCENARYSYSTEM_Release() string {
	if character := world.Newbie; character != nil {
		character.situation, character.sitTicks = sitVanish, 0
		world.Newbie = nil
	}
	return ""
}

// MercBlocked – MERCENARYSYSTEM_bEventBlock.
func (world *World) MercBlocked() bool { return world.mercBlock }

// IsMercenary – najatý žoldnéř (lze propustit).
func (world *World) IsMercenary(character *Char) bool {
	return character != nil && character.Kind == KindNPC && (character.merc || world.recruited[character.Data]) && world.inParty(character)
}

// ---------- Mercenary Manager ----------

// ManagerList – MERCENARYMANAGERMENU: všichni společníci (v družině i mimo ni).
func (world *World) ManagerList() []*Char { return world.allCompanions() }

// MERCENARYMANAGERMENU_UpdateMenuInfo – 1 přidat, 2 vyřadit, 4 informace, 8 propustit.
func (world *World) MERCENARYMANAGERMENU_UpdateMenuInfo(character *Char) int {
	m := 4
	if character == nil {
		return m
	}
	if world.mercBlock {
		return m
	}
	if world.inParty(character) {
		if world.PARTY_CanLeave(character) {
			m |= 2
		}
	} else {
		m |= 1
		if character.merc || world.IsMercNPC(character.Data) {
			m |= 8
		}
	}
	return m
}

// PARTY_CanLeave – kdo může z družiny odejít do seznamu: kdokoli kromě hlavní postavy (Lucio) a právě
// ovládané postavy, a jen živý. Originál nepouští ani postavy z příběhu (CHAR_IsSpecialNPC) – tady
// můžou čekat v seznamu taky; když je potřebuje událost, vrátí se (EVTSYSTEM_FindCharacter, příkaz 18).
func (world *World) PARTY_CanLeave(character *Char) bool {
	return character != nil && world.inParty(character) && character != world.PLAYER_pActivePlayer &&
		character != world.PLAYER_pMainPlayer && character.Alive()
}

// MERCENARYMANAGERMENU_IncludeParty – přidá společníka do družiny.
func (world *World) MERCENARYMANAGERMENU_IncludeParty(character *Char) string {
	if len(world.PARTY_pChar) >= MaxParty-1 {
		return world.textData(175)
	}
	for i, other := range world.Roster {
		if other == character {
			world.Roster = append(world.Roster[:i], world.Roster[i+1:]...)
			break
		}
	}
	defer world.because("Mercenary Manager (player)")()
	if !world.PARTY_IncludeEvent(character) {
		world.Roster = append(world.Roster, character)
		return world.textData(8)
	}
	world.placeParty()
	character.situation, character.sitTicks = sitAppear, 0
	return fmt.Sprintf("%s has joined your party.", world.CHAR_GetName(character))
}

// MERCENARYMANAGERMENU_ExcludeParty – postava zmizí a čeká v seznamu.
func (world *World) MERCENARYMANAGERMENU_ExcludeParty(character *Char) string {
	if !world.inParty(character) || character == world.PLAYER_pActivePlayer || character == world.PLAYER_pMainPlayer {
		return world.textData(57)
	}
	if !character.Alive() {
		return world.textData(56)
	}
	if world.partyWhy == "" {
		defer world.because("Mercenary Manager (player)")()
	}
	world.PARTY_ExcludeEvent(character)
	world.releaseHeld(character) // čeká v seznamu Mercenary Manageru, ne mezi odpojenými událostí
	character.Team = TeamPlayer
	character.situation, character.sitTicks = sitVanish, 0
	world.Roster = append(world.Roster, character)
	return fmt.Sprintf("%s has left the party.", world.CHAR_GetName(character))
}

// DischargeMerc – propuštění žoldnéře ze seznamu (nevrací se).
func (world *World) DischargeMerc(character *Char) string {
	for i, other := range world.Roster {
		if other == character {
			world.Roster = append(world.Roster[:i], world.Roster[i+1:]...)
			return fmt.Sprintf("%s has been discharged.", world.CHAR_GetName(character))
		}
	}
	return world.textData(57)
}

// ---------- AIConfig: nastavení umělé inteligence společníků ----------
//
// Každý člen družiny má dva přepínače (CHAR field_24b) – „Use Skill“ (bity 0–3) a „Auto
// Counterattack“ (bity 4–7) – a u každé naučené dovednosti úroveň použití (field_7 akce):
// OFF (0), Normal (1, šance 30 % v CHAR_ProcessAIOnCombat), High (2, vždy).

// CHAR_GetSkillUsage – používá společník dovednosti (1) nebo ne (0).
func (character *Char) CHAR_GetSkillUsage() int { return character.aiFlags & 15 }

// CHAR_SetSkillUsage – UTIL_SetBitValue(field_24b, 3, 0, v).
func (character *Char) CHAR_SetSkillUsage(v int) { character.aiFlags = character.aiFlags&^15 | v&15 }

// CHAR_GetAutoAttack – útočí společník sám na nepřátele, kteří napadají družinu.
func (character *Char) CHAR_GetAutoAttack() int { return character.aiFlags >> 4 & 15 }

// CHAR_SetAutoAttack – UTIL_SetBitValue(field_24b, 7, 4, v).
func (character *Char) CHAR_SetAutoAttack(v int) {
	character.aiFlags = character.aiFlags&^0xf0 | (v&15)<<4
}

// CHAR_GetSkillAI – úroveň použití dovednosti (výchozí Normal).
func (character *Char) CHAR_GetSkillAI(act int) int {
	if v, ok := character.skillAI[act]; ok {
		return v
	}
	return 1
}

// CHAR_SetSkillAI – nastaví úroveň použití dovednosti.
func (character *Char) CHAR_SetSkillAI(act, v int) {
	if character.skillAI == nil {
		character.skillAI = map[int]int{}
	}
	character.skillAI[act] = v
}

// AIConfig_EventSkillAI – přepnutí úrovně dovednosti OFF → Normal → High → OFF (g_51ff51).
func (character *Char) AIConfig_EventSkillAI(act int) {
	switch character.CHAR_GetSkillAI(act) {
	case 0:
		character.CHAR_SetSkillAI(act, 1)
	case 1:
		character.CHAR_SetSkillAI(act, 2)
	default:
		character.CHAR_SetSkillAI(act, 0)
	}
}

// AIConfig_SkillLabel – text úrovně (SYMBOL 59 OFF, 79 Normal, 80 High).
func (world *World) AIConfig_SkillLabel(v int) string {
	switch v {
	case 1:
		return world.symbol(79)
	case 2:
		return world.symbol(80)
	}
	return world.symbol(59)
}

// AIConfig_UsageLabel – „Use“ / „Don't Use“ (SYMBOL 75/74).
func (world *World) AIConfig_UsageLabel(on bool) string {
	if on {
		return world.symbol(75)
	}
	return world.symbol(74)
}

// AIConfig_Title – nadpisy: 73 Use Skill, 76 Auto Counterattack, 77 Skill setup.
func (world *World) AIConfig_Title(i int) string { return world.symbol([3]int{73, 76, 77}[i]) }

// AIConfig_Skills – aktivní naučené dovednosti společníka (SKILLUI_MakeInfoEx, nejvýše 8).
func (world *World) AIConfig_Skills(character *Char) []int {
	var out []int
	actData := world.Res.Game.T("ACTDATA")
	for _, skill := range world.ClassSkills(character.Class) {
		if len(out) >= 8 {
			break
		}
		if character.Skills[skill.Act] > 0 && actData.U8(skill.Act, 2) != TgtNone && actData.U8(skill.Act, 7) != 0 {
			out = append(out, skill.Act)
		}
	}
	return out
}
