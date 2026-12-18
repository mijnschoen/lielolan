package ui

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"lielolan/cs2tui/internal/config"
	"lielolan/cs2tui/internal/control"
	"lielolan/cs2tui/internal/export"
	"lielolan/cs2tui/internal/ingest"
	"lielolan/cs2tui/internal/rcon"
	"lielolan/cs2tui/internal/server"
	"lielolan/cs2tui/internal/stats"
	"lielolan/cs2tui/internal/store"
	"lielolan/cs2tui/internal/vote"
)

// Options configures NewApp (command line flags).
type Options struct {
	ConfigPath   string     // --config; empty = lielo-cs2.ini next to the exe or in the working dir
	DataDir      string     // --data; empty = Config.DataDir (relative to the config file's dir)
	ExeDir       string     // dir of the executable (default lookup)
	WorkDir      string     // working directory (second lookup)
	ListenAddr   string     // override for the HTTP listener (tests: "127.0.0.1:0"); empty = ":<ListenPort>"
	NoServerLogs bool       // do not look for local CS2 log files at the start
	NoLogSetup   bool       // do not send the log setup at the start
	Clock        vote.Clock // vote timer clock (tests); nil = wall clock
	// Log stream watchdog (R5); zero = defaults (15 s, 90 s, 2 min).
	StreamCheck  time.Duration // how often the watchdog looks
	StreamQuiet  time.Duration // silence after which the log setup is sent again
	StreamResend time.Duration // at most one automatic resend per this period
}

// ResolveConfigPath picks the ini: explicit path, else the first existing of
// <exe dir>/lielo-cs2.ini and <work dir>/lielo-cs2.ini, else the one next to the exe.
func ResolveConfigPath(o Options) string {
	if o.ConfigPath != "" {
		return o.ConfigPath
	}
	var cands []string
	for _, d := range []string{o.ExeDir, o.WorkDir} {
		if d != "" {
			cands = append(cands, filepath.Join(d, config.FileName))
		}
	}
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	if len(cands) > 0 {
		return cands[0]
	}
	return config.FileName
}

// App is the core of the tool without a terminal: config, store, ingest,
// RCON/control, listener and the derived stats. Safe for concurrent use.
type App struct {
	CfgPath string
	DataDir string
	Store   *store.Store
	In      *ingest.Ingester
	Ctrl    *control.Controller
	Log     *LogBuffer
	Vote    *vote.Runner // chat vote (Stemming)

	opts   Options
	lock   *dataLock
	ctx    context.Context
	cancel context.CancelFunc
	exec   *swapExec

	mu       sync.Mutex
	cfg      *config.Config
	dir      stats.PlayerDirectory
	dirVer   uint64
	model    *stats.Model
	tail     []store.Record
	srv      *http.Server
	listenOn string
	listenAd string // requested listen address of the running listener
	listenEr string
	logURL   string
	addrs    []server.Addr

	buildMu  sync.Mutex
	cache    *stats.Cache
	builtVer uint64
	builtDir uint64
	built    bool

	busy atomic.Int32

	// live stream reactions (live.go)
	cmdQ     chan queued
	liveFrom int64
	liveOnce sync.Once
	live     liveState // under mu
	packages []vote.Option

	startedAt  time.Time
	lastResend time.Time // last automatic log setup (watchdog goroutine only)
	dupWarned  map[string]bool
}

// NewApp loads the config, opens the store and prepares RCON. It does not
// start the listener or contact the server (see Start).
func NewApp(o Options) (*App, error) {
	a := &App{opts: o, Log: NewLogBuffer(400), cache: stats.NewCache(), startedAt: time.Now(), dupWarned: map[string]bool{}}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.CfgPath = ResolveConfigPath(o)
	cfg, err := config.Load(a.CfgPath)
	if cfg == nil {
		return nil, fmt.Errorf("config %s: %w", a.CfgPath, err)
	}
	if err != nil {
		a.Log.Add(KindError, "Waarschuwing in %s: %v", a.CfgPath, err)
	}
	a.cfg = cfg
	if _, statErr := os.Stat(a.CfgPath); statErr != nil {
		// First start: write the ini so password and secret stay the same.
		if err := cfg.Save(a.CfgPath); err != nil {
			a.Log.Add(KindError, "Kan %s niet opslaan: %v", a.CfgPath, err)
		}
	}
	a.DataDir = o.DataDir
	if a.DataDir == "" {
		a.DataDir = cfg.DataDir
		if a.DataDir == "" {
			a.DataDir = config.DefaultDataDir
		}
		if !filepath.IsAbs(a.DataDir) {
			a.DataDir = filepath.Join(filepath.Dir(a.CfgPath), a.DataDir)
		}
	}
	if err := os.MkdirAll(a.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("datamap %s: %w", a.DataDir, err)
	}
	if a.lock, err = acquireLock(a.DataDir); err != nil {
		return nil, err
	}
	a.Store, err = store.OpenServer(a.DataDir, cfg.ServerID)
	if err != nil {
		a.lock.release()
		return nil, fmt.Errorf("opslag openen: %w", err)
	}
	if sk, tb := a.Store.Recovered(); sk > 0 || tb > 0 {
		a.Log.Add(KindError, "Opslag hersteld: %d kapotte regel(s) overgeslagen, %d bytes weggeknipt.", sk, tb)
	}
	a.In = ingest.New(a.Store)
	d, err := stats.LoadPlayersINI(a.PlayersPath())
	if err != nil {
		a.Log.Add(KindError, "spelers.ini: %v", err)
	}
	a.dir = d
	if n := d.TeamNames; (n[stats.TeamA] != "" && n[stats.TeamA] != cfg.Team1) || (n[stats.TeamB] != "" && n[stats.TeamB] != cfg.Team2) {
		a.Log.Add(KindInfo, "Teamnamen komen uit %s (Team1 = team A, Team2 = team B): %s / %s; die in spelers.ini worden genegeerd.",
			config.FileName, cfg.Team1, cfg.Team2)
	}
	a.exec = &swapExec{app: a}
	a.Ctrl = control.New(a.exec)
	a.applyConfigLocked()
	a.initLive()
	return a, nil
}

// Context is cancelled by Close.
func (a *App) Context() context.Context { return a.ctx }

// PlayersPath is the path of spelers.ini.
func (a *App) PlayersPath() string { return filepath.Join(a.DataDir, stats.PlayersFileName) }

// Config returns a copy of the settings (read only; change with UpdateConfig).
func (a *App) Config() *config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := *a.cfg
	return &c
}

// applyConfigLocked rebuilds the RCON client and the controller settings.
// Caller holds no lock on first use (NewApp) or a.mu.
func (a *App) applyConfigLocked() {
	c := a.cfg
	a.exec.swap(rcon.New(c.RCONAddr(), c.Password))
	a.Ctrl.SetTeams(c.Team1, c.Team2)
	addrs, _ := server.LANAddrs()
	a.addrs = addrs
	a.logURL = server.SuggestLogURL(c, addrs)
	a.Ctrl.SetLogURL(a.logURL)
}

// LogURL is the URL sent with logaddress_add_http ("" = none).
func (a *App) LogURL() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.logURL
}

// UpdateConfig changes the config, saves the ini and applies it (RCON client,
// teams, log URL, listener).
func (a *App) UpdateConfig(f func(c *config.Config) error) error {
	a.mu.Lock()
	old := *a.cfg
	if err := f(a.cfg); err != nil {
		*a.cfg = old
		a.mu.Unlock()
		return err
	}
	c := a.cfg
	err := c.Save(a.CfgPath)
	oldURL := a.logURL
	a.applyConfigLocked()
	if old.Team1 != c.Team1 || old.Team2 != c.Team2 {
		a.dirVer++ // team names come from the ini: rebuild the stats
	}
	restart := old.Role != c.Role || old.Secret != c.Secret || old.ListenPort != c.ListenPort ||
		(a.srv != nil && a.listenAddrLocked() != a.listenAd)
	// The server must post to the new URL / is reached via a new address or password.
	resend := c.Role == config.RoleStats && a.logURL != "" && (a.logURL != oldURL || old.Role != c.Role ||
		old.Server != c.Server || old.Port != c.Port || old.Password != c.Password || restart)
	demo, demoOn := old.Demo != c.Demo, c.Demo
	a.mu.Unlock()
	if demo {
		a.demoChanged(demoOn)
	}
	if restart {
		a.StopListener()
		a.StartListener()
	}
	if resend && !a.opts.NoLogSetup {
		a.Log.Add(KindInfo, "Instellingen gewijzigd: logsetup wordt opnieuw gestuurd.")
		go a.SendLogSetup(a.ctx) // never blocks the UI
	}
	return err
}

// listenAddrLocked is the address for the HTTP listener: loopback only when
// the log URL points to this pc (no Windows firewall question), else all
// network cards. Caller holds a.mu.
func (a *App) listenAddrLocked() string {
	if a.opts.ListenAddr != "" {
		return a.opts.ListenAddr
	}
	port := strconv.Itoa(a.cfg.ListenPort)
	if u, err := url.Parse(a.logURL); err == nil && a.logURL != "" {
		if ip := net.ParseIP(u.Hostname()); ip != nil && ip.IsLoopback() {
			return net.JoinHostPort("127.0.0.1", port)
		}
	}
	return ":" + port
}

// Start starts the listener (role stats) and, in the background, imports the
// local server logs and sends the log setup.
func (a *App) Start() {
	a.StartListener()
	a.startLive()
	cfg := a.Config()
	if cfg.Role != config.RoleStats {
		a.Log.Add(KindInfo, "Rol: alleen bediening (geen statistieken).")
		return
	}
	go func() {
		switch {
		case a.opts.NoServerLogs:
		case !cfg.StartImport:
			a.Log.Add(KindInfo, "Logbestanden bij de start: uit (Instellingen). Inlezen kan met I in het Log.")
		default:
			a.ImportServerLogs()
		}
		if !a.opts.NoLogSetup {
			a.SendLogSetup(a.ctx)
		}
	}()
}

// StartListener starts the HTTP log receiver when the role is stats.
func (a *App) StartListener() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.srv != nil || a.cfg.Role != config.RoleStats {
		return
	}
	addr := a.listenAddrLocked()
	a.listenAd = addr
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		a.listenEr = err.Error()
		a.listenOn = ""
		a.Log.Add(KindError, "Logontvanger kan niet starten op %s: %v", addr, err)
		return
	}
	a.listenEr = ""
	a.listenOn = ln.Addr().String()
	srv := &http.Server{
		Handler:           a.In.HTTPHandler(a.cfg.Secret),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	a.srv = srv
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.Log.Add(KindError, "Logontvanger gestopt: %v", err)
		}
	}()
	where := "alle netwerkkaarten"
	if strings.HasPrefix(addr, "127.0.0.1:") {
		where = "alleen deze pc"
	}
	a.Log.Add(KindInfo, "Logontvanger luistert op %s (%s).", a.listenOn, where)
}

// StopListener stops the HTTP log receiver.
func (a *App) StopListener() {
	a.mu.Lock()
	srv := a.srv
	a.srv = nil
	a.listenOn = ""
	a.listenAd = ""
	a.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

// ListenStatus returns the listen address ("" = not listening) and the last error.
func (a *App) ListenStatus() (addr, errText string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.listenOn, a.listenEr
}

// ImportServerLogs reads the log files of a CS2 server on this pc (if found).
func (a *App) ImportServerLogs() {
	in, err := server.Find()
	if err != nil {
		a.Log.Add(KindInfo, "Geen lokale CS2-logbestanden: %v", err)
		return
	}
	if st, err := os.Stat(in.LogDir); err != nil || !st.IsDir() {
		a.Log.Add(KindInfo, "Nog geen logmap: %s", in.LogDir)
		return
	}
	a.ImportDir(in.LogDir)
}

// ImportDir imports all .log files in dir (one stream; never per file).
func (a *App) ImportDir(dir string) (int, error) {
	sk := a.Store.CrossSkipped()
	n, err := a.In.ImportDir(dir)
	if d := a.Store.CrossSkipped() - sk; d > 0 {
		a.Log.Add(KindInfo, "Vangnet: %d regel(s) uit de logbestanden overgeslagen; de live-stroom had ze al (met een andere seconde of witruimte).", d)
	}
	if err != nil {
		a.Log.Add(KindError, "Logbestanden inlezen (%s): %v", dir, err)
		return n, err
	}
	a.Log.Add(KindInfo, "Logbestanden ingelezen uit %s: %d nieuwe regel(s).", dir, n)
	return n, nil
}

// SendLogSetup sends the log setup via RCON (stats role only).
func (a *App) SendLogSetup(ctx context.Context) {
	url := a.LogURL()
	if url == "" {
		a.Log.Add(KindInfo, "Geen logsetup: geen log-URL (rol bediening of onbekend adres).")
		return
	}
	if err := a.Ctrl.SendLogSetup(ctx); err != nil {
		a.Log.Add(KindError, "Logsetup niet verstuurd (server niet bereikbaar?): %v", err)
		return
	}
	a.Log.Add(KindInfo, "Logsetup verstuurd: %s", url)
}

// Players returns the player directory (spelers.ini) with the team names
// of the ini (see dirLocked).
func (a *App) Players() stats.PlayerDirectory {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dirLocked()
}

// dirLocked is a.dir with the team names from lielo-cs2.ini: Team1 = team A
// (starts CT, like the .bat's rules), Team2 = team B. The ini is the only
// source; spelers.ini gets a copy when it is saved. Caller holds a.mu.
func (a *App) dirLocked() stats.PlayerDirectory {
	d := copyDir(a.dir)
	d.TeamNames[stats.TeamA] = a.cfg.Team1
	d.TeamNames[stats.TeamB] = a.cfg.Team2
	return d
}

// UpdatePlayers changes spelers.ini and saves it. Team names are not changed
// here (they come from the ini, see SetTeamName).
func (a *App) UpdatePlayers(f func(d *stats.PlayerDirectory)) error {
	a.mu.Lock()
	d := copyDir(a.dir)
	f(&d)
	a.dir = d
	a.dirVer++
	save := a.dirLocked()
	a.mu.Unlock()
	return stats.SavePlayersINI(a.PlayersPath(), save)
}

// SetTeamName changes Team1 (team A) or Team2 (team B) in lielo-cs2.ini.
func (a *App) SetTeamName(t stats.TeamID, name string) error {
	name = config.CleanTeamName(name)
	if name == "" {
		if t == stats.TeamA {
			name = config.DefaultTeam1
		} else {
			name = config.DefaultTeam2
		}
	}
	err := a.UpdateConfig(func(c *config.Config) error {
		if t == stats.TeamA {
			c.Team1 = name
		} else {
			c.Team2 = name
		}
		return nil
	})
	if err != nil {
		return err
	}
	a.mu.Lock()
	save := a.dirLocked()
	a.mu.Unlock()
	return stats.SavePlayersINI(a.PlayersPath(), save)
}

func copyDir(d stats.PlayerDirectory) stats.PlayerDirectory {
	out := stats.PlayerDirectory{Players: map[uint32]stats.DirEntry{}, TeamNames: map[stats.TeamID]string{}}
	for k, v := range d.Players {
		out.Players[k] = v
	}
	for k, v := range d.TeamNames {
		out.TeamNames[k] = v
	}
	return out
}

// Rebuild derives the stats again when the store or spelers.ini changed.
// It returns the current model and whether it was rebuilt.
func (a *App) Rebuild(force bool) (*stats.Model, bool) {
	a.buildMu.Lock()
	defer a.buildMu.Unlock()
	v := a.Store.Version()
	a.mu.Lock()
	dv, dir, cur := a.dirVer, a.dirLocked(), a.model
	a.mu.Unlock()
	if !force && a.built && v == a.builtVer && dv == a.builtDir {
		return cur, false
	}
	all := a.Store.All()
	m := stats.BuildCached(all, dir, stats.Options{}, a.cache)
	n := 30
	if len(all) < n {
		n = len(all)
	}
	tail := append([]store.Record(nil), all[len(all)-n:]...)
	a.mu.Lock()
	a.model, a.tail = m, tail
	a.mu.Unlock()
	a.builtVer, a.builtDir, a.built = v, dv, true
	for _, id := range m.DupSuspects() {
		if !a.dupWarned[id] {
			a.dupWarned[id] = true
			a.Log.Add(KindError, "Wedstrijd %s: mogelijke verdubbeling (dezelfde kills uit logbestand én live-stroom), zie LEESMIJ.", id)
		}
	}
	return m, true
}

// Model returns the last derived stats (nil before the first Rebuild).
func (a *App) Model() *stats.Model {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.model
}

// Tail returns the newest stored log lines (from the last Rebuild).
func (a *App) Tail() []store.Record {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tail
}

// Export writes all CSV files and the summary to <data>/export.
func (a *App) Export() (string, error) {
	m, _ := a.Rebuild(false)
	dir := filepath.Join(a.DataDir, export.DirName)
	files, err := export.WriteAll(dir, m)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d bestand(en) geschreven naar %s", len(files), dir), nil
}

// RCONStatus describes the RCON connection for the status bar.
func (a *App) RCONStatus() (ok bool, text string) {
	return a.exec.status()
}

// Busy is the number of running actions.
func (a *App) Busy() int { return int(a.busy.Load()) }

// Close stops everything (the CS2 server keeps running).
func (a *App) Close() {
	a.cancel()
	a.StopListener()
	a.exec.close()
	_ = a.Store.Close()
	a.lock.release()
}

// swapExec is the control.Executor; the RCON client can be replaced when the
// settings change. It also remembers the last RCON result.
type swapExec struct {
	app     *App
	mu      sync.Mutex
	c       *rcon.Client
	lastErr string
	lastOK  time.Time
}

func (s *swapExec) swap(c *rcon.Client) {
	s.mu.Lock()
	old := s.c
	s.c = c
	s.lastErr = ""
	s.mu.Unlock()
	if old != nil {
		go old.Close() // non-blocking; a running Exec returns ErrClientClosed
	}
}

func (s *swapExec) close() {
	s.mu.Lock()
	c := s.c
	s.mu.Unlock()
	if c != nil {
		c.Close()
	}
}

func (s *swapExec) Exec(ctx context.Context, cmd string) (string, error) {
	s.mu.Lock()
	c := s.c
	s.mu.Unlock()
	out, err := c.Exec(ctx, cmd)
	s.mu.Lock()
	if s.c == c {
		if err != nil {
			s.lastErr = err.Error()
		} else {
			s.lastErr = ""
			s.lastOK = time.Now()
		}
	}
	s.mu.Unlock()
	return out, err
}

func (s *swapExec) status() (bool, string) {
	s.mu.Lock()
	c, lastErr := s.c, s.lastErr
	s.mu.Unlock()
	switch {
	case c != nil && c.Connected():
		return true, "verbonden"
	case lastErr != "":
		return false, "fout: " + shorten(lastErr, 40)
	default:
		return false, "niet verbonden"
	}
}

func shorten(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-3]) + "..."
}

// Log kinds.
const (
	KindInfo = iota
	KindError
	KindRCON
	KindProgress
)

// LogEntry is one line in the Log screen.
type LogEntry struct {
	Time time.Time
	Kind int
	Text string
}

// LogBuffer keeps the last messages. Safe for concurrent use.
type LogBuffer struct {
	mu  sync.Mutex
	max int
	e   []LogEntry
	ver uint64
}

// NewLogBuffer keeps at most max entries.
func NewLogBuffer(max int) *LogBuffer { return &LogBuffer{max: max} }

// Add appends a message (format like fmt.Sprintf; multi-line text is split).
func (b *LogBuffer) Add(kind int, format string, args ...any) {
	text := format
	if len(args) > 0 {
		text = fmt.Sprintf(format, args...)
	}
	now := time.Now()
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, l := range strings.Split(strings.TrimRight(strings.ReplaceAll(text, "\r", ""), "\n"), "\n") {
		b.e = append(b.e, LogEntry{Time: now, Kind: kind, Text: l})
		b.ver++ // counts entries
	}
	if len(b.e) > b.max {
		b.e = append([]LogEntry(nil), b.e[len(b.e)-b.max:]...)
	}
}

// Last returns the newest n entries (oldest first).
func (b *LogBuffer) Last(n int) []LogEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n > len(b.e) {
		n = len(b.e)
	}
	return append([]LogEntry(nil), b.e[len(b.e)-n:]...)
}

// Version is the number of entries ever added.
func (b *LogBuffer) Version() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ver
}
