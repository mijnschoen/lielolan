package stats

import (
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"lielolan/cs2tui/internal/logline"
	"lielolan/cs2tui/internal/store"
)

type phase int

const (
	phaseUnknown phase = iota // no map load seen yet (log began mid-match) or after a restart
	phaseWarmup               // after Loading map / Game_Commencing / Game Over
	phaseLive                 // inside a match
)

type manualAt struct {
	t time.Time
	m Manual
}

type builder struct {
	m        *Model
	opts     Options
	phase    phase
	mapName  string
	cur      *Match
	round    *Round
	side     map[PlayerID]logline.Side
	hp       map[PlayerID]int
	lastTeam map[PlayerID]TeamID
	asm      logline.RoundStatsAssembler
	results  []manualAt
	series   []manualAt
	cancels  map[string]bool
	lastTime time.Time

	src      string // source of the current line (file/http)
	curText  string // normalised text of the current line
	ffa      bool   // mp_teammates_are_enemies is on (from server_cvar / rcon lines)
	gameType int    // last game_type/game_mode seen in an rcon line (-1 = unknown)
	gameMode int
	// duplicate diagnosis per match (R1b)
	killSrc    map[string]uint8 // normalised kill text -> source bits
	roundDeath map[PlayerID]int // deaths by kill lines in the current round
	roundSrc   uint8            // source bits of the kill lines in the current round
	dupRounds  int              // rounds with kills from both sources and a double death
}

func srcBit(src string) uint8 {
	switch src {
	case store.SourceFile:
		return 1
	case store.SourceHTTP:
		return 2
	}
	return 0
}

// Build derives the model from all stored lines. The lines must be in store
// order (store.All(): by second, then arrival). Build is deterministic: the
// same lines give the same model.
func Build(lines []store.Record, dir PlayerDirectory, opts Options) *Model {
	return BuildCached(lines, dir, opts, nil)
}

// Cache keeps parsed events between Builds (keyed by Record.Seq), so a
// rebuild after new lines only parses the new ones. Use one Cache per store.
// Safe for concurrent use: simultaneous BuildCached calls on one Cache take
// turns for the parse step (the rest of the build runs in parallel).
type Cache struct {
	mu sync.Mutex
	ev map[int64]logline.Event
}

// NewCache returns an empty cache.
func NewCache() *Cache { return &Cache{ev: map[int64]logline.Event{}} }

// parseAll parses the lines in parallel (ParseText is pure), using c if given.
func parseAll(lines []store.Record, c *Cache) []logline.Event {
	if c != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
	}
	evs := make([]logline.Event, len(lines))
	var todo []int
	for i := range lines {
		if c != nil {
			if ev, ok := c.ev[lines[i].Seq]; ok && lines[i].Seq != 0 {
				evs[i] = ev
				continue
			}
		}
		if !IsManualText(lines[i].Text) {
			todo = append(todo, i)
		}
	}
	workers := min(runtime.GOMAXPROCS(0), 1+len(todo)/2000)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		lo, hi := w*len(todo)/workers, (w+1)*len(todo)/workers
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, i := range todo[lo:hi] {
				evs[i] = logline.ParseText(lines[i].Text)
			}
		}()
	}
	wg.Wait()
	if c != nil {
		for _, i := range todo {
			if lines[i].Seq != 0 {
				c.ev[lines[i].Seq] = evs[i]
			}
		}
	}
	return evs
}

// BuildCached is Build with a parse cache (nil = no cache).
func BuildCached(lines []store.Record, dir PlayerDirectory, opts Options, c *Cache) *Model {
	opts = opts.withDefaults()
	if dir.Players == nil {
		dir.Players = map[uint32]DirEntry{}
	}
	if dir.TeamNames == nil {
		dir.TeamNames = map[TeamID]string{}
	}
	b := &builder{
		m:        &Model{Players: map[PlayerID]*Player{}, Directory: dir, Options: opts, byID: map[string]*Match{}},
		opts:     opts,
		side:     map[PlayerID]logline.Side{},
		hp:       map[PlayerID]int{},
		lastTeam: map[PlayerID]TeamID{},
		cancels:  map[string]bool{},
		gameType: -1,
		gameMode: -1,
	}
	evs := parseAll(lines, c)
	for i := range lines {
		b.src = lines[i].Source
		b.line(lines[i].Time, lines[i].Text, evs[i])
	}
	if b.cur != nil {
		b.closeRoundDiag()
		b.cur.Status = StatusLive
		b.cur.End = b.lastTime
		b.finalize(b.cur)
	}
	b.addManual()
	b.assignSeries()
	b.applyDirectory()
	for _, x := range b.m.Matches {
		b.m.byID[x.ID] = x
	}
	return b.m
}

func (b *builder) line(t time.Time, text string, ev logline.Event) {
	if IsManualText(text) {
		mm, err := ParseManual(text)
		if err != nil {
			b.m.Unparsed++
			return
		}
		switch mm.Kind {
		case ManualResultKind:
			b.results = append(b.results, manualAt{t, mm})
		case ManualCancelKind:
			b.cancels[mm.ID] = true
		case ManualSeriesKind:
			b.series = append(b.series, manualAt{t, mm})
		}
		return
	}
	b.lastTime = t
	b.curText = store.NormText(text)
	if strings.HasPrefix(text, "rcon from ") {
		b.rconLine(text)
	}
	if _, ok := ev.(logline.JSONFragment); ok {
		if rs, ok := b.asm.Feed(logline.Line{Time: t, Text: text, Event: ev}); ok && b.cur != nil {
			b.cur.rsBlocks = append(b.cur.rsBlocks, rs)
		}
		return
	}
	b.event(t, ev)
}

func (b *builder) event(t time.Time, ev logline.Event) {
	switch e := ev.(type) {
	case logline.LoadingMap:
		b.endMatch(StatusAborted, t)
		b.mapName = e.Map
		b.phase = phaseWarmup
		b.side = map[PlayerID]logline.Side{}
		b.m.NoStatsMode = noStatsMode(b.gameType, b.gameMode, e.Map)
	case logline.ServerCvar:
		switch e.Name {
		case "mp_teammates_are_enemies":
			b.ffa = e.Value != "0" && e.Value != ""
		case "game_type":
			b.gameType, _ = strconv.Atoi(e.Value)
		case "game_mode":
			b.gameMode, _ = strconv.Atoi(e.Value)
		}
	case logline.WorldTrigger:
		b.world(t, e)
	case logline.GameOver:
		switch strings.ToLower(e.Mode) {
		case "deathmatch":
			b.m.NoStatsMode = ModeDeathmatch
		case "gungameprogressive", "armsrace":
			b.m.NoStatsMode = ModeArmsRace
		}
		if b.cur != nil {
			if b.cur.Map == "" {
				b.cur.Map = e.Map
			}
			b.endMatch(StatusCompleted, t)
		}
		// Not phaseWarmup: if CS2 does not log a new Match_Start after the
		// automatic restart (mp_match_end_restart), the next Round_Start
		// starts the next match implicitly (R4). Warmup rounds before a real
		// Match_Start end without a team win and are dropped (endMatch).
		b.phase = phaseUnknown
	case logline.TeamWin:
		if r := b.round; r != nil && !r.Ended {
			r.Ended, r.End = true, t
			r.WinnerSide, r.Notice = e.Side, e.Notice
			r.Number = e.ScoreCT + e.ScoreT
			r.scoreCT, r.scoreT = e.ScoreCT, e.ScoreT
			for id, s := range b.side {
				if s == logline.SideCT || s == logline.SideT {
					b.pr(id, s)
				}
			}
			for _, pr := range r.Players {
				if !playing(pr.Side) {
					continue
				}
				pr.Stats.Rounds = 1
				if pr.Side == e.Side {
					pr.Won = true
					pr.Stats.RoundsWon = 1
				}
			}
		}
	case logline.MatchStatus:
		if b.cur != nil && b.cur.Map == "" {
			b.cur.Map = e.Map
		}
	case logline.Kill:
		a, v := b.ref(e.Attacker), b.ref(e.Victim)
		if b.round == nil {
			return
		}
		b.noteKill(v)
		if v != "" {
			b.pr(v, b.side[v]).Stats.Deaths++
		}
		if a == "" || a == v {
			return
		}
		as, vs := b.side[a], b.side[v]
		if v != "" && as == vs && playing(as) && !b.ffa {
			st := &b.pr(a, as).Stats
			st.TeamKills++
			st.Kills--
		} else if v != "" && playing(as) && playing(vs) {
			// Enemy kill (with mp_teammates_are_enemies also the same side).
			st := &b.pr(a, as).Stats
			st.Kills++
			st.EnemyKills++
			if e.Headshot {
				st.Headshots++
			}
		}
	case logline.Attack:
		a, v := b.ref(e.Attacker), b.ref(e.Victim)
		if b.round == nil || v == "" {
			return
		}
		hp, ok := b.hp[v]
		if !ok {
			hp = 100
		}
		eff := e.Damage
		if e.Health <= 0 && eff > hp {
			eff = hp
		}
		if eff < 0 {
			eff = 0
		}
		b.hp[v] = max(e.Health, 0)
		if a != "" && a != v && b.enemies(b.side[a], b.side[v]) {
			b.pr(a, b.side[a]).Stats.Damage += eff
		}
	case logline.Assist:
		a, v := b.ref(e.Assister), b.ref(e.Victim)
		if b.round != nil && a != "" && v != "" && b.enemies(b.side[a], b.side[v]) {
			b.pr(a, b.side[a]).Stats.Assists++
		}
	case logline.FlashAssist:
		a, v := b.ref(e.Assister), b.ref(e.Victim)
		if b.round != nil && a != "" && v != "" && b.enemies(b.side[a], b.side[v]) {
			b.pr(a, b.side[a]).Stats.FlashAssists++
		}
	case logline.Suicide:
		if p := b.ref(e.Player); p != "" && b.round != nil {
			st := &b.pr(p, b.side[p]).Stats
			st.Deaths++
			st.Suicides++
		}
	case logline.BombDeath:
		if p := b.ref(e.Player); p != "" && b.round != nil {
			b.pr(p, b.side[p]).Stats.Deaths++
		}
	case logline.SwitchTeam:
		if p := b.ref(e.Player); p != "" {
			b.side[p] = e.To
			if pr := b.round.player(p); pr != nil && playing(e.To) && !b.round.Ended {
				pr.Side = e.To
			}
		}
	case logline.Disconnect:
		if p := b.ref(e.Player); p != "" {
			delete(b.side, p)
		}
	case logline.Blinded:
		b.ref(e.Victim)
		b.ref(e.Attacker)
	case logline.Chat:
		b.ref(e.Player)
	case logline.Connect:
		b.ref(e.Player)
	case logline.Enter:
		b.ref(e.Player)
	}
}

func (b *builder) world(t time.Time, e logline.WorldTrigger) {
	switch {
	case e.Name == "Match_Start":
		b.endMatch(StatusAborted, t)
		if e.Map != "" {
			b.mapName = e.Map
		}
		b.startMatch(t, false)
	case e.Name == "Game_Commencing":
		b.endMatch(StatusAborted, t)
		b.phase = phaseWarmup
	case e.IsRestart():
		// Only a restart after a played round aborts the match (a restart right
		// around Match_Start is part of going live).
		if b.cur != nil && b.cur.roundStart {
			b.endMatch(StatusAborted, t)
			b.phase = phaseUnknown
		}
	case e.Name == "Round_Start":
		if b.cur == nil {
			if b.phase != phaseUnknown {
				return // warmup
			}
			b.startMatch(t, true)
		}
		b.newRound(t)
	}
}

func (b *builder) startMatch(t time.Time, implicit bool) {
	b.cur = &Match{
		ID:       b.mapName + "@" + t.Format("2006-01-02T15:04:05"),
		Map:      b.mapName,
		Start:    t,
		Status:   StatusLive,
		Implicit: implicit,
	}
	b.round = nil
	b.phase = phaseLive
	b.killSrc, b.roundDeath, b.roundSrc, b.dupRounds = map[string]uint8{}, nil, 0, 0
	b.m.Matches = append(b.m.Matches, b.cur)
}

func (b *builder) newRound(t time.Time) {
	m := b.cur
	m.roundStart = true
	if n := len(m.Rounds); n > 0 && !m.Rounds[n-1].Ended {
		m.Rounds = m.Rounds[:n-1] // round without result: drop
	}
	num := 1
	if n := len(m.Rounds); n > 0 {
		num = m.Rounds[n-1].Number + 1
	}
	b.closeRoundDiag()
	b.round = &Round{Number: num, Start: t, Players: map[PlayerID]*PlayerRound{}}
	m.Rounds = append(m.Rounds, b.round)
	clear(b.hp)
	for id, s := range b.side {
		if playing(s) {
			b.pr(id, s)
		}
	}
}

// endMatch closes the current match. An aborted match without any Round_Start is dropped.
func (b *builder) endMatch(st MatchStatus, t time.Time) {
	m := b.cur
	if m == nil {
		return
	}
	b.closeRoundDiag()
	b.cur, b.round = nil, nil
	b.phase = phaseWarmup
	if st == StatusAborted && (!m.roundStart || (m.Implicit && !anyEnded(m.Rounds))) {
		b.m.Matches = b.m.Matches[:len(b.m.Matches)-1]
		return
	}
	m.Status, m.End = st, t
	if n := len(m.Rounds); n > 0 && !m.Rounds[n-1].Ended {
		m.Rounds = m.Rounds[:n-1]
	}
	if st == StatusCompleted && len(m.Rounds) == 0 {
		// No round ended with a team win (Deathmatch, Arms Race): nothing to
		// count; keep it out of the totals instead of a 0-0 "match".
		m.Status = StatusAborted
	}
	b.finalize(m)
}

// Modes without match stats (shown in Live/Statistieken).
const (
	ModeDeathmatch = "Deathmatch"
	ModeArmsRace   = "Arms Race"
)

func noStatsMode(gameType, gameMode int, mapName string) string {
	switch {
	case gameType == 1 && gameMode == 2:
		return ModeDeathmatch
	case gameType == 1 && gameMode == 0, strings.HasPrefix(mapName, "ar_"):
		return ModeArmsRace
	}
	return ""
}

var (
	rconTeammates = regexp.MustCompile(`mp_teammates_are_enemies\s+"?(\d)`)
	rconGameType  = regexp.MustCompile(`\bgame_type\s+"?(\d+)`)
	rconGameMode  = regexp.MustCompile(`\bgame_mode\s+"?(\d+)`)
)

// rconLine reads mode settings from a logged rcon command (the tool and the
// .bat send them; the last value in the command wins).
func (b *builder) rconLine(text string) {
	if m := rconTeammates.FindAllStringSubmatch(text, -1); m != nil {
		b.ffa = m[len(m)-1][1] != "0"
	}
	if m := rconGameType.FindAllStringSubmatch(text, -1); m != nil {
		b.gameType, _ = strconv.Atoi(m[len(m)-1][1])
	}
	if m := rconGameMode.FindAllStringSubmatch(text, -1); m != nil {
		b.gameMode, _ = strconv.Atoi(m[len(m)-1][1])
	}
}

// noteKill feeds the duplicate diagnosis (R1b): kill texts from both sources
// in one match, or a victim killed twice in a round with kill lines from both
// sources, mean that file and live stream were both counted.
func (b *builder) noteKill(victim PlayerID) {
	bit := srcBit(b.src)
	if b.cur == nil || bit == 0 {
		return
	}
	if b.killSrc == nil {
		b.killSrc = map[string]uint8{}
	}
	b.killSrc[b.curText] |= bit
	if b.roundDeath == nil {
		b.roundDeath = map[PlayerID]int{}
	}
	if victim != "" {
		b.roundDeath[victim]++
	}
	b.roundSrc |= bit
}

func (b *builder) closeRoundDiag() {
	if b.roundSrc == 3 {
		for _, n := range b.roundDeath {
			if n > 1 {
				b.dupRounds++
				break
			}
		}
	}
	b.roundDeath, b.roundSrc = nil, 0
	if m := b.cur; m != nil {
		both := 0
		for _, bits := range b.killSrc {
			if bits == 3 {
				both++
			}
		}
		m.DupSuspect = both >= 2 || b.dupRounds > 0
	}
}

func anyEnded(rs []*Round) bool {
	for _, r := range rs {
		if r.Ended {
			return true
		}
	}
	return false
}

func playing(s logline.Side) bool { return s == logline.SideCT || s == logline.SideT }

func enemies(a, b logline.Side) bool { return playing(a) && playing(b) && a != b }

// enemies also counts the same side when mp_teammates_are_enemies is on.
func (b *builder) enemies(x, y logline.Side) bool {
	return enemies(x, y) || (b.ffa && playing(x) && x == y)
}

// ref registers a player reference, updates its side and returns its ID
// ("" for Console, world, chickens and other non-players).
func (b *builder) ref(p logline.PlayerRef) PlayerID {
	var id PlayerID
	switch {
	case p.IsBot:
		if p.Name == "" {
			return ""
		}
		id = PlayerID(BotPrefix + ":" + p.Name)
	case p.SteamID3 != 0:
		id = HumanID(p.SteamID3)
	default:
		return ""
	}
	pl := b.m.Players[id]
	if pl == nil {
		pl = &Player{ID: id, SteamID3: p.SteamID3, IsBot: p.IsBot}
		b.m.Players[id] = pl
	}
	if p.Name != "" {
		pl.Name = p.Name
	}
	if playing(p.Side) || p.Side == logline.SideSpectator || p.Side == logline.SideUnassigned {
		b.side[id] = p.Side
	}
	return id
}

func (r *Round) player(id PlayerID) *PlayerRound {
	if r == nil {
		return nil
	}
	return r.Players[id]
}

// pr returns (creating if needed) the player's record in the current round.
func (b *builder) pr(id PlayerID, s logline.Side) *PlayerRound {
	r := b.round
	pr := r.Players[id]
	if pr == nil {
		pr = &PlayerRound{Side: s}
		r.Players[id] = pr
	} else if playing(s) && !r.Ended {
		pr.Side = s
	}
	return pr
}

// finalize assigns teams to sides per round (halftime-proof), adds
// round_stats values and computes match totals.
func (b *builder) finalize(m *Match) {
	m.Day = b.opts.DayOf(m.Start)
	dir := b.m.Directory
	fixed := func(id PlayerID) TeamID {
		if p := b.m.Players[id]; p != nil && !p.IsBot {
			return dir.Players[p.SteamID3].Team
		}
		return ""
	}
	tentative := map[PlayerID]TeamID{}
	ctTeam := TeamA
	for i, r := range m.Rounds {
		ca, cb := 0, 0 // votes for "CT = A" and "CT = B"
		for id, pr := range r.Players {
			// Anchor: the team the player already had earlier in this match
			// (so a halftime swap is followed even if spelers.ini disagrees
			// with the real teams), else spelers.ini, else the last match.
			anchor := tentative[id]
			if anchor == "" {
				anchor = fixed(id)
			}
			if anchor == "" {
				anchor = b.lastTeam[id]
			}
			switch {
			case anchor == "" || !playing(pr.Side):
			case (pr.Side == logline.SideCT) == (anchor == TeamA):
				ca++
			default:
				cb++
			}
		}
		if ca > cb {
			ctTeam = TeamA
		} else if cb > ca {
			ctTeam = TeamB
		} else if i == 0 {
			ctTeam = TeamA // unknown: side in round 1 = team 1 (CT = A)
		}
		r.CTTeam = ctTeam
		for id, pr := range r.Players {
			pr.Team = sideTeam(ctTeam, pr.Side)
			if _, ok := tentative[id]; !ok && pr.Team != "" {
				tentative[id] = pr.Team
			}
			if n := pr.Stats.EnemyKills; n >= 3 {
				pr.Stats.MultiKills[min(n, 5)-3]++
			}
		}
		if r.Ended {
			r.WinnerTeam = sideTeam(ctTeam, r.WinnerSide)
			if ctTeam == TeamA {
				r.ScoreA, r.ScoreB = r.scoreCT, r.scoreT
			} else {
				r.ScoreA, r.ScoreB = r.scoreT, r.scoreCT
			}
			m.ScoreA, m.ScoreB = r.ScoreA, r.ScoreB
		}
	}
	b.applyRoundStats(m)

	// Match team per player: the team of most of his rounds (ties: earliest).
	m.Teams = map[PlayerID]TeamID{}
	m.Players = map[PlayerID]*Stats{}
	count := map[PlayerID]map[TeamID]int{}
	for _, r := range m.Rounds {
		for id, pr := range r.Players {
			st := m.Players[id]
			if st == nil {
				st = &Stats{}
				m.Players[id] = st
				count[id] = map[TeamID]int{}
				m.Teams[id] = pr.Team
			}
			st.Add(pr.Stats)
			if pr.Team != "" {
				count[id][pr.Team]++
				if count[id][pr.Team] > count[id][m.Teams[id]] {
					m.Teams[id] = pr.Team
				}
			}
		}
	}
	switch {
	case m.ScoreA > m.ScoreB:
		m.Winner = TeamA
	case m.ScoreB > m.ScoreA:
		m.Winner = TeamB
	}
	if m.Status != StatusCompleted {
		m.Winner = "" // live or aborted: no winner
	}
	for id, st := range m.Players {
		st.MatchesPlayed = 1
		if m.Status == StatusCompleted && m.Winner != "" && m.Teams[id] == m.Winner {
			st.MatchesWon = 1
		}
		if t := m.Teams[id]; t != "" {
			b.lastTeam[id] = t
		}
	}
	m.TeamStats = map[TeamID]*Stats{TeamA: {}, TeamB: {}}
	for _, r := range m.Rounds {
		if r.Ended {
			for _, t := range []TeamID{TeamA, TeamB} {
				m.TeamStats[t].Rounds++
				if r.WinnerTeam == t {
					m.TeamStats[t].RoundsWon++
				}
			}
		}
		for id, pr := range r.Players {
			if pr.Team == "" || (!b.opts.BotsInTotals && isBotID(id)) {
				continue
			}
			s := pr.Stats
			s.Rounds, s.RoundsWon = 0, 0
			m.TeamStats[pr.Team].Add(s)
		}
	}
	for _, t := range []TeamID{TeamA, TeamB} {
		m.TeamStats[t].MatchesPlayed = 1
		if m.Status == StatusCompleted && m.Winner == t {
			m.TeamStats[t].MatchesWon = 1
		}
	}
}

func sideTeam(ctTeam TeamID, s logline.Side) TeamID {
	switch s {
	case logline.SideCT:
		return ctTeam
	case logline.SideT:
		return ctTeam.Other()
	}
	return ""
}

func isBotID(id PlayerID) bool { return strings.HasPrefix(string(id), BotPrefix+":") }

// applyRoundStats adds MVP, utility damage and enemies flashed per round from
// the round_stats blocks (match totals so far → difference to the previous block).
// The block at the start of round N describes rounds 1..N-1.
func (b *builder) applyRoundStats(m *Match) {
	prev := map[uint32]logline.RoundStatsPlayer{}
	for _, rs := range m.rsBlocks {
		target := rs.RoundNumber - 1
		var r *Round
		for i := len(m.Rounds) - 1; i >= 0; i-- {
			if m.Rounds[i].Number == target && m.Rounds[i].Ended {
				r = m.Rounds[i]
				break
			}
		}
		cur := map[uint32]logline.RoundStatsPlayer{}
		for _, p := range rs.Players {
			if p.AccountID == 0 {
				continue // bot or empty slot: cannot be matched
			}
			cur[p.AccountID] = p
			if r == nil {
				continue
			}
			pr := r.Players[HumanID(p.AccountID)]
			if pr == nil {
				continue
			}
			q := prev[p.AccountID]
			pr.Stats.MVP += max(0, p.Int("mvp")-q.Int("mvp"))
			pr.Stats.UtilityDamage += max(0, p.Int("ud")-q.Int("ud"))
			pr.Stats.EnemiesFlashed += max(0, p.Int("ef")-q.Int("ef"))
		}
		prev = cur
	}
	m.rsBlocks = nil
}

// addManual turns LIELO_MANUAL results into matches. A manual result is hidden
// when a logged, completed match covers it: same map, within ManualWindow, and
// the same score (A–B or swapped, since the team letters may differ). With a
// different score both stay visible: better a visible double (to withdraw with
// LIELO_MANUAL cancel) than a silently lost result when the same map was played
// twice and only the first log exists.
func (b *builder) addManual() {
	for _, ma := range b.results {
		mm := ma.m
		id := mm.ResultID(ma.t)
		if b.cancels[id] {
			continue
		}
		mc := mm
		x := &Match{ID: id, Map: mm.Map, Start: ma.t, End: ma.t, Status: StatusManual, Manual: &mc,
			ScoreA: mm.ScoreA, ScoreB: mm.ScoreB, Day: b.opts.DayOf(ma.t)}
		for _, o := range b.m.Matches {
			if o.Status == StatusCompleted && strings.EqualFold(o.Map, mm.Map) &&
				!ma.t.Before(o.Start.Add(-b.opts.ManualWindow)) && !ma.t.After(o.End.Add(b.opts.ManualWindow)) &&
				(o.ScoreA == mm.ScoreA && o.ScoreB == mm.ScoreB || o.ScoreA == mm.ScoreB && o.ScoreB == mm.ScoreA) {
				x.Hidden = true
			}
		}
		switch {
		case x.ScoreA > x.ScoreB:
			x.Winner = TeamA
		case x.ScoreB > x.ScoreA:
			x.Winner = TeamB
		}
		x.Teams = map[PlayerID]TeamID{}
		x.Players = map[PlayerID]*Stats{}
		x.TeamStats = map[TeamID]*Stats{
			TeamA: {Rounds: x.ScoreA + x.ScoreB, RoundsWon: x.ScoreA, MatchesPlayed: 1},
			TeamB: {Rounds: x.ScoreA + x.ScoreB, RoundsWon: x.ScoreB, MatchesPlayed: 1},
		}
		if x.Winner != "" {
			x.TeamStats[x.Winner].MatchesWon = 1
		}
		// Players with a fixed team get the match (no rounds: there is no log data).
		for sid, e := range b.m.Directory.Players {
			if e.Team == "" {
				continue
			}
			pid := HumanID(sid)
			x.Teams[pid] = e.Team
			st := &Stats{MatchesPlayed: 1}
			if e.Team == x.Winner {
				st.MatchesWon = 1
			}
			x.Players[pid] = st
			if b.m.Players[pid] == nil {
				b.m.Players[pid] = &Player{ID: pid, SteamID3: sid}
			}
		}
		b.m.Matches = append(b.m.Matches, x)
	}
	sort.SliceStable(b.m.Matches, func(i, j int) bool { return b.m.Matches[i].Start.Before(b.m.Matches[j].Start) })
}

// assignSeries groups counting matches into series: a new series starts on a
// new LAN day, when the rosters of team A/B change, or at a LIELO_MANUAL series
// line (whose label then holds until the next series line).
func (b *builder) assignSeries() {
	sort.SliceStable(b.series, func(i, j int) bool { return b.series[i].t.Before(b.series[j].t) })
	var cur *Series
	lastMark, lastRoster := -1, ""
	for _, x := range b.m.Matches {
		if !x.Counts() {
			continue
		}
		mark := -1
		for i, s := range b.series {
			if !s.t.After(x.Start) {
				mark = i
			}
		}
		label := ""
		if mark >= 0 {
			label = b.series[mark].m.Label
		}
		roster := rosterKey(x)
		newSeries := cur == nil || mark != lastMark || !cur.Day.Equal(x.Day) ||
			(label == "" && roster != "" && lastRoster != "" && roster != lastRoster)
		if newSeries {
			cur = &Series{ID: "serie-" + strconv.Itoa(len(b.m.Series)+1), Label: label, Day: x.Day}
			b.m.Series = append(b.m.Series, cur)
		}
		if roster != "" {
			lastRoster = roster
		}
		lastMark = mark
		x.Series = cur.ID
		cur.Matches = append(cur.Matches, x.ID)
		switch x.Winner {
		case TeamA:
			cur.WinsA++
		case TeamB:
			cur.WinsB++
		}
	}
}

func rosterKey(x *Match) string {
	if x.Status == StatusManual {
		return ""
	}
	var a, bb []string
	for id, t := range x.Teams {
		if isBotID(id) {
			continue
		}
		switch t {
		case TeamA:
			a = append(a, string(id))
		case TeamB:
			bb = append(bb, string(id))
		}
	}
	sort.Strings(a)
	sort.Strings(bb)
	return strings.Join(a, ",") + "|" + strings.Join(bb, ",")
}

// applyDirectory sets names and fixed teams from spelers.ini.
func (b *builder) applyDirectory() {
	for id, p := range b.m.Players {
		if p.IsBot {
			p.Name = BotPrefix + " " + strings.TrimPrefix(string(id), BotPrefix+":")
			continue
		}
		if e, ok := b.m.Directory.Players[p.SteamID3]; ok {
			if e.Name != "" {
				p.Name = e.Name
			}
			p.Fixed = e.Team
		}
		if p.Name == "" {
			p.Name = "[U:1:" + strconv.Itoa(int(p.SteamID3)) + "]"
		}
	}
}
