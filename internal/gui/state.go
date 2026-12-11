package gui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"baton/internal/accounts"
	"baton/internal/claude"
	"baton/internal/config"
	"baton/internal/desktop"
	"baton/internal/ledger"
	"baton/internal/run"
	"baton/internal/share"
	"baton/internal/usage"
	"baton/internal/winproc"

	"golang.org/x/sys/windows"
)

type accountView struct {
	ID                  string     `json:"id"`
	Enabled             bool       `json:"enabled"`
	DisabledAsDuplicate bool       `json:"disabled_as_duplicate"`
	LoggedIn            bool       `json:"logged_in"`
	Email               string     `json:"email"`
	Plan                string     `json:"plan"`
	Org                 string     `json:"org"`
	AuthMethod          string     `json:"auth_method"`
	Priority            int        `json:"priority"`
	CheckedAt           *time.Time `json:"checked_at,omitempty"`
	Status              string     `json:"status"` // ok | limited | needs_login | blocked | signed_out
	RetryAt             *time.Time `json:"retry_at,omitempty"`
	Detail              string     `json:"detail,omitempty"`
	SigningIn           bool       `json:"signing_in"` // a sign-in window from this GUI is open for it, or waits to open
	// SignInHeld: the sign-in waits for a Claude Code baton did not start
	// to stop using the account (signin.go): the user closes it.
	SignInHeld bool `json:"signin_held,omitempty"`
	InUse      bool `json:"in_use"` // a claude runs on this profile now
	// Usage: the 5-hour and weekly limits as Claude Code last reported them
	// for this account (a baton session's status line, or the window's
	// check: nil until one has). UsageChecking: the window asks for them now.
	Usage         *usage.Usage `json:"usage,omitempty"`
	UsageChecking bool         `json:"usage_checking,omitempty"`
	// OtherOrgs: the other organizations of this Claude account the desktop
	// app keeps a list for, where none of baton's accounts is signed in
	// (desktop.OrgLists): their limits are not baton's to use.
	OtherOrgs []orgView `json:"other_orgs,omitempty"`
	// While switching the desktop app's sign-in is on: DesktopLogin is
	// "active" when the app is signed in to this Claude account now, "kept"
	// when baton keeps its sign-in (only a pill: switching is on the card,
	// never beside a limit); DesktopKept, whether baton keeps one.
	DesktopLogin string `json:"desktop_login,omitempty"`
	DesktopKept  bool   `json:"desktop_kept,omitempty"`
}

type runView struct {
	RunID      string    `json:"run_id"`
	Account    string    `json:"account"`
	SwitchMode string    `json:"switch_mode"` // the run's own, which can be stricter than the setting
	State      string    `json:"state"`
	SessionID  string    `json:"session_id"`
	Cwd        string    `json:"cwd"`
	Started    time.Time `json:"started"`
	// Moving: the switch under way (state stopping or switching) is a move to
	// a copy on the same account, because the conversation was opened
	// elsewhere too.
	Moving bool `json:"moving,omitempty"`
	// What Claude Code is doing now: busy, idle, or waiting (for an answer
	// in the session window: waiting_for says what, in Claude Code's words).
	Claude     string `json:"claude,omitempty"`
	WaitingFor string `json:"waiting_for,omitempty"`
	// From the session's status line: the model and how full the context is.
	Model         string       `json:"model,omitempty"`
	Context       *float64     `json:"context,omitempty"`
	RemoteControl bool         `json:"remote_control"`
	Changes       *changesView `json:"changes,omitempty"` // git changes in the session's folder
	Window        bool         `json:"window"`            // its console window is known, so it can be brought forward
	Allowed       []string     `json:"allowed,omitempty"` // its folder rule's accounts (none: any account)
	// AlsoOpen: other Claude Codes that have this conversation open too (the
	// desktop app, a terminal...). Two writers would split it, so the session
	// moves to a copy as soon as Claude is idle.
	AlsoOpen []elsewhereView `json:"also_open,omitempty"`
	// HasFile: the conversation has its file (after its first message), so
	// it can be shown in the Claude desktop app; Desktop says where it is.
	HasFile bool           `json:"has_file"`
	Desktop *desktop.Badge `json:"desktop,omitempty"`
}

// elsewhereView is another place a session's conversation is open: where is
// desktop, terminal, vscode, account (another session on Account) or other.
type elsewhereView struct {
	Where   string `json:"where"`
	Account string `json:"account,omitempty"`
}

// ruleView is a folder rule; Missing are its accounts that do not exist.
type ruleView struct {
	Folder   string   `json:"folder"`
	Accounts []string `json:"accounts"`
	Missing  []string `json:"missing,omitempty"`
}

type switchView struct {
	At     time.Time `json:"at"`
	From   string    `json:"from"`
	To     string    `json:"to"`
	Reason string    `json:"reason"`
}

type jobView struct {
	ID       int           `json:"id"`
	Kind     string        `json:"kind"` // add | login | run | claude-update
	Target   string        `json:"target"`
	Started  time.Time     `json:"started"`
	Running  bool          `json:"running"`
	ExitCode int           `json:"exit_code"`
	Result   *SignInResult `json:"result,omitempty"`
}

type configView struct {
	SwitchMode            string `json:"switch_mode"`
	OnExhausted           string `json:"on_exhausted"`
	CooldownSeconds       int    `json:"cooldown_seconds"`
	MaxSwitchesPerHour    int    `json:"max_switches_per_hour"`
	ExhaustedRetryMinutes int    `json:"exhausted_retry_minutes"`
	ContinuePrompt        string `json:"continue_prompt"`
	ShareUserConfig       bool   `json:"share_user_config"`
	AllowDesktopBundle    bool   `json:"allow_desktop_bundle"`
	ClaudePath            string `json:"claude_path"`
	RemoteControl         bool   `json:"remote_control"`
	Notifications         string `json:"notifications"`
	KeepAwake             bool   `json:"keep_awake"`
	Office                bool   `json:"office"`
	CheckUpdates          bool   `json:"check_updates"`
	GUILanguage           string `json:"gui_language"`
	GUITheme              string `json:"gui_theme"`
	RiskAcknowledged      bool   `json:"risk_acknowledged"`
	// DesktopLogins: switching the desktop app's sign-in is on (and its
	// notice, as it reads now, accepted); DesktopLoginsAck: that notice is
	// accepted, so turning it on asks nothing more.
	DesktopLogins    bool `json:"desktop_logins"`
	DesktopLoginsAck bool `json:"desktop_logins_ack"`
	// DesktopShowAll: every conversation on this PC shows in every account's
	// desktop app (desktop_show_all).
	DesktopShowAll bool `json:"desktop_show_all"`
	// OfficeLayout is how the office's side columns were left in each kind
	// of window, there before the office is first drawn.
	OfficeLayout officeLayoutView `json:"office_layout"`
}

type officeLayoutView struct {
	Tab    config.OfficePanes `json:"tab"`
	Popout config.OfficePanes `json:"popout"`
}

// unfinishedView is a session that was cut off (Windows restarted, or it
// stopped unexpectedly) and can be reopened as it was.
type unfinishedView struct {
	RunID       string    `json:"run_id"`
	Cwd         string    `json:"cwd"`
	Account     string    `json:"account"`
	Title       string    `json:"title"`
	FirstPrompt string    `json:"first_prompt"`
	Ended       time.Time `json:"ended"`
	Working     bool      `json:"working"`  // it had work going, which goes on when it is reopened
	Shutdown    bool      `json:"shutdown"` // Windows shut down or restarted under it
}

// recentView is an ended session that can be continued.
type recentView struct {
	SessionID   string    `json:"session_id"`
	Where       string    `json:"where"`
	Cwd         string    `json:"cwd"`
	Account     string    `json:"account"`
	Title       string    `json:"title"`
	FirstPrompt string    `json:"first_prompt"`
	Ended       time.Time `json:"ended"`
	// Desktop: where it shows in the Claude desktop app.
	Desktop *desktop.Badge `json:"desktop,omitempty"`
}

type stateView struct {
	Version       string           `json:"version"`
	Lang          string           `json:"lang"`
	Home          string           `json:"home"`
	Claude        ClaudeInfo       `json:"claude"`
	ClaudePending bool             `json:"claude_pending"`
	Config        configView       `json:"config"`
	Accounts      []accountView    `json:"accounts"`
	Runs          []runView        `json:"runs"`
	Switches      []switchView     `json:"switches"`
	Jobs          []jobView        `json:"jobs"`
	RecentFolders []string         `json:"recent_folders"`
	Recent        []recentView     `json:"recent_sessions"`
	Unfinished    []unfinishedView `json:"unfinished"`
	Elevated      bool             `json:"elevated"` // running as administrator
	Installed     bool             `json:"installed"`
	CanInstall    bool             `json:"can_install"`
	Checking      bool             `json:"checking"`
	Rules         []ruleView       `json:"rules"`
	Problems      []string         `json:"problems,omitempty"`
	Update        *updateView      `json:"update,omitempty"`
	// Desktop: the Claude desktop app is on this PC, so sessions can be
	// shown in it.
	Desktop bool `json:"desktop"`
	// DesktopLogins: switching the desktop app's sign-in (nil without the
	// app and with nothing kept).
	DesktopLogins *loginsSummary `json:"desktop_logins,omitempty"`
	// Chars: where the office's own characters go, and a digest that
	// changes with them (characters.go).
	Chars charsInfo `json:"chars"`
}

func (s *Server) state() stateView {
	p := s.opt.Paths
	v := stateView{Version: s.opt.Version, Home: p.Root, Accounts: []accountView{}, Runs: []runView{},
		Switches: []switchView{}, Jobs: []jobView{}, RecentFolders: []string{}, Recent: []recentView{}, Rules: []ruleView{}, Unfinished: []unfinishedView{},
		Elevated: windows.GetCurrentProcessToken().IsElevated()}

	cfg, err := config.Load(p.Config())
	if err != nil {
		v.Problems = append(v.Problems, err.Error())
	}
	v.Config = configView{
		SwitchMode: cfg.SwitchMode, OnExhausted: cfg.OnExhausted, CooldownSeconds: cfg.CooldownSeconds,
		MaxSwitchesPerHour: cfg.MaxSwitchesPerHour, ExhaustedRetryMinutes: cfg.ExhaustedRetryMinutes,
		ContinuePrompt: cfg.ContinuePrompt, ShareUserConfig: cfg.ShareEnabled(), AllowDesktopBundle: cfg.DesktopBundleAllowed(),
		ClaudePath: cfg.ClaudePath, RemoteControl: cfg.RemoteControl, Notifications: cfg.NotifyLevel(), KeepAwake: cfg.KeepAwakeOn(),
		Office: cfg.Office, CheckUpdates: cfg.UpdateChecks(), GUILanguage: cfg.GUILanguage, GUITheme: cfg.GUITheme,
		RiskAcknowledged: cfg.RiskAcknowledged >= config.DisclosureVersion,
		DesktopLogins:    cfg.DesktopLoginsOn(), DesktopLoginsAck: cfg.DesktopLoginsAcknowledged >= config.DesktopLoginsDisclosure,
		DesktopShowAll: cfg.DesktopShowAll,
	}
	if ov := cfg.OfficeView; ov != nil {
		v.Config.OfficeLayout = officeLayoutView{Tab: ov.Tab, Popout: ov.Popout}
	}
	v.Chars = charsInfo{Dir: p.Characters(), Digest: charsDigest(p.Characters())}
	v.Lang = cfg.GUILanguage
	if v.Lang == "" {
		v.Lang = s.opt.Lang
	}

	reg, err := accounts.Load(p.Accounts())
	if err != nil {
		v.Problems = append(v.Problems, err.Error())
	}
	st, err := ledger.Load(p.State())
	if err != nil {
		v.Problems = append(v.Problems, p.State()+" is unreadable ("+err.Error()+"); usage limits and blocked marks are not shown")
	}

	s.mu.Lock()
	signingIn := map[string]bool{}
	for _, j := range s.jobs {
		v.Jobs = append(v.Jobs, j.view())
		if j.running() && (j.kind == "add" || j.kind == "login") {
			signingIn[j.target] = true
		}
	}
	signHeld := map[string]bool{}
	for name, p := range s.signPreps {
		signingIn[name], signHeld[name] = true, p.held
	}
	v.Checking = s.checking
	s.mu.Unlock()

	now := time.Now()
	orgs := s.orgsNow()
	for _, a := range byPriority(reg.Accounts) {
		ls := st.StatusOf(a.ID)
		av := accountView{ID: a.ID, Enabled: a.Enabled, DisabledAsDuplicate: a.DisabledAsDuplicate, LoggedIn: a.LoggedIn,
			Email: a.Email, Plan: a.Subscription, Org: a.OrgName, AuthMethod: a.AuthMethod, Priority: a.Priority,
			Detail: ls.Detail, SigningIn: signingIn[a.ID], SignInHeld: signHeld[a.ID], InUse: claude.BusyProfile(a.ProfileDir)}
		if u, ok := desktop.AccountUsage(p.UsageDir(), reg.Accounts, a, orgs.app); ok {
			cur := u.Current(now)
			av.Usage = &cur
		}
		if own := desktop.PlaceOf(a); own != "" {
			acct, _, _ := strings.Cut(own, "/")
			for _, l := range orgs.lists {
				if l.Account == acct && l.Key != own && len(l.Baton) == 0 {
					av.OtherOrgs = append(av.OtherOrgs, s.orgView(l, reg.Accounts, orgs.app, now))
				}
			}
		}
		av.UsageChecking = s.usageChecking(a.ID)
		if !a.CheckedAt.IsZero() {
			t := a.CheckedAt
			av.CheckedAt = &t
		}
		switch {
		case ls.Status == ledger.StatusBlocked:
			av.Status = "blocked"
		case ls.Status == ledger.StatusNeedsLogin:
			av.Status = "needs_login"
		case !a.LoggedIn:
			av.Status = "signed_out"
		case ls.Status == ledger.StatusExhausted && now.Before(ls.RetryAt):
			av.Status = "limited"
		default:
			av.Status = "ok"
		}
		if now.Before(ls.RetryAt) {
			t := ls.RetryAt
			av.RetryAt = &t
		}
		v.Accounts = append(v.Accounts, av)
	}
	for _, r := range cfg.FolderRules {
		rv := ruleView{Folder: r.Folder, Accounts: r.Accounts}
		for _, a := range r.Accounts {
			if reg.Get(a) == nil {
				rv.Missing = append(rv.Missing, a)
			}
		}
		v.Rules = append(v.Rules, rv)
	}

	// The window polls often: journals are read once per poll (and parsed
	// again only when they change), and each supervisor is checked once.
	journals := s.cache.journals(p.RunsDir())
	alive := map[string]bool{}
	// The config folders a session's conversation can also be open in: every
	// account's profile, the user's own Claude Code and the folder a running
	// session's conversation is kept in (as the session itself checks).
	var dirs []string
	acctOf := map[string]string{}
	seen := map[string]bool{}
	addDir := func(d string) {
		if k := strings.ToLower(filepath.Clean(d)); d != "" && !seen[k] {
			seen[k] = true
			dirs = append(dirs, d)
		}
	}
	for _, a := range reg.Accounts {
		addDir(a.ProfileDir)
		acctOf[strings.ToLower(filepath.Clean(a.ProfileDir))] = a.ID
	}
	addDir(share.UserHome(p.ProfilesDir()))
	for _, j := range journals {
		if proj := filepath.Dir(filepath.Dir(j.TranscriptPath)); j.State != run.StateDone && j.TranscriptPath != "" &&
			strings.EqualFold(filepath.Base(proj), "projects") {
			addDir(filepath.Dir(proj))
		}
	}
	var open map[string][]claude.LiveSession // read once per poll, when a session runs
	var badges map[string]desktop.Badge
	var threads []*desktop.Thread
	v.Desktop, badges, threads = s.deskNow()
	v.DesktopLogins = s.loginsNow(cfg, v.Desktop, v.Accounts)
	badge := func(id string) *desktop.Badge {
		if b, ok := badges[strings.ToLower(id)]; ok && id != "" {
			return &b
		}
		return nil
	}
	for _, j := range journals {
		if j.State != run.StateDone && supervisorAlive(j.SupervisorPID, j.SupervisorCreated) {
			alive[j.RunID] = true
			rv := runView{RunID: j.RunID, Account: j.Account, SwitchMode: j.SwitchMode, State: j.State, Moving: j.Moving,
				SessionID: j.SessionID, Cwd: j.Cwd, Started: j.Started, RemoteControl: j.RemoteControl, Window: j.ConsoleWindow != 0}
			if a := reg.Get(j.Account); a != nil && j.ChildPID > 0 {
				if ls, ok := claude.SessionFor(a.ProfileDir, j.ChildPID); ok && ls.Alive() {
					rv.Claude, rv.WaitingFor = ls.Status, ls.WaitingFor
				}
			}
			if j.ChildPID > 0 && j.SessionID != "" {
				if open == nil {
					open = claude.LiveByConversation(dirs)
				}
				list := open[j.SessionID]
				for _, o := range claude.Others(list, j.ChildPID) {
					if movesInstead(o, list, j, journals) {
						continue // that session moves to a copy; this one stays
					}
					rv.AlsoOpen = append(rv.AlsoOpen, elsewhereOf(o, acctOf))
				}
			}
			if st, ok := run.LoadStatus(p.Run(j.RunID)); ok {
				rv.Model, rv.Context = st.Model, st.Context
			}
			if r := cfg.RuleFor(j.Cwd); r != nil {
				rv.Allowed = r.Accounts
			}
			rv.Changes = s.changesOf(j.RunID, j.Cwd)
			rv.HasFile = j.TranscriptPath != "" && isFile(j.TranscriptPath)
			rv.Desktop = badge(j.SessionID)
			v.Runs = append(v.Runs, rv)
		}
	}
	s.forgetChanges(alive)
	sort.Slice(v.Runs, func(i, k int) bool { return v.Runs[i].Started.Before(v.Runs[k].Started) })
	for i := len(st.Switches) - 1; i >= 0 && len(v.Switches) < 10; i-- {
		sw := st.Switches[i]
		v.Switches = append(v.Switches, switchView{At: sw.At, From: sw.From, To: sw.To, Reason: sw.Reason})
	}
	v.RecentFolders = recentFolders(journals, 8)
	cut := s.unfinished(journals)
	for _, j := range cut {
		uv := unfinishedView{RunID: j.RunID, Cwd: j.Cwd, Account: j.Account, Ended: j.Updated, Working: j.Owed, Shutdown: j.EndedBy == run.EndedShutdown}
		if fi, err := os.Stat(j.TranscriptPath); err == nil {
			t := claude.Describe(j.TranscriptPath, fi)
			uv.Title, uv.FirstPrompt = t.Title, t.FirstPrompt
		}
		v.Unfinished = append(v.Unfinished, uv)
	}
	v.Recent = s.recentSessions(journals, alive, v.Runs, cut, 6, threads)
	for i := range v.Recent {
		v.Recent[i].Desktop = badge(v.Recent[i].SessionID)
	}
	v.Claude, v.ClaudePending = s.claudeInfo()
	v.Update = s.updateInfo(cfg)
	if s.opt.Installed != nil {
		v.Installed, v.CanInstall = s.opt.Installed()
	}
	return v
}

// claudeInfo returns the cached answer and refreshes it in the background
// when it is older than a minute (finding claude runs `claude --version`).
func (s *Server) claudeInfo() (ClaudeInfo, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending := s.claudeAt.IsZero()
	if time.Since(s.claudeAt) > time.Minute && s.opt.Claude != nil && !s.claudeBusy {
		s.claudeBusy = true
		gen := s.claudeGen
		go func() {
			info := s.opt.Claude()
			s.mu.Lock()
			s.claudeBusy = false
			if gen == s.claudeGen {
				s.claude, s.claudeAt = info, time.Now()
			}
			s.mu.Unlock()
		}()
	}
	return s.claude, pending
}

// claudeAgainLocked has the next state look for Claude Code again (another
// copy was chosen, or one was updated); an answer still being worked out
// from before is dropped. s.mu is held.
func (s *Server) claudeAgainLocked() {
	s.claudeAt = time.Time{}
	s.claudeGen++
}

// unfinished are the runs that were cut off and can be reopened.
func (s *Server) unfinished(journals []run.Journal) []run.Journal {
	return run.Unfinished(journals, func(j run.Journal) bool { return supervisorAlive(j.SupervisorPID, j.SupervisorCreated) }, time.Now())
}

func supervisorAlive(pid int, created time.Time) bool {
	got := winproc.ProcessCreated(pid)
	if got.IsZero() {
		return false
	}
	d := got.Sub(created)
	return d > -time.Second && d < time.Second
}

// movesInstead reports whether o, another claude with run j's conversation
// open (list: every claude with it open), is the claude of another running
// baton session that started after j's: of two baton sessions, only the
// later one moves to a copy (as the sessions themselves decide), so the row
// of the one that stays has nothing to say about it.
func movesInstead(o claude.LiveSession, list []claude.LiveSession, j run.Journal, journals []run.Journal) bool {
	var own *claude.LiveSession
	for i := range list {
		if claude.StartedBy(list[i], j.ChildPID) {
			own = &list[i]
			break
		}
	}
	if own == nil || own.StartedAt == 0 || !claude.StartedLater(o, *own) {
		return false
	}
	for _, k := range journals {
		if k.RunID != j.RunID && k.State != run.StateDone && k.ChildPID > 0 &&
			supervisorAlive(k.SupervisorPID, k.SupervisorCreated) && claude.StartedBy(o, k.ChildPID) {
			return true
		}
	}
	return false
}

// elsewhereOf says where another claude with a session's conversation runs.
func elsewhereOf(o claude.LiveSession, acctOf map[string]string) elsewhereView {
	if id, ok := acctOf[strings.ToLower(filepath.Clean(o.ConfigDir()))]; ok {
		return elsewhereView{Where: "account", Account: id}
	}
	switch o.Entrypoint {
	case "claude-desktop":
		return elsewhereView{Where: "desktop"}
	case "cli":
		return elsewhereView{Where: "terminal"}
	case "claude-vscode":
		return elsewhereView{Where: "vscode"}
	}
	return elsewhereView{Where: "other"}
}

func byPriority(in []accounts.Account) []accounts.Account {
	out := append([]accounts.Account{}, in...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// readCache keeps what the state poll read last time, by file size and
// time, so unchanged journals are not parsed again (claude.Describe does
// the same for transcripts).
type readCache struct {
	mu   sync.Mutex
	runs map[string]cachedJournal
}

type cachedJournal struct {
	size int64
	mod  time.Time
	j    run.Journal
}

func (c *readCache) journals(runsDir string) []run.Journal {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := map[string]cachedJournal{}
	var out []run.Journal
	dirs, _ := os.ReadDir(runsDir)
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(runsDir, d.Name())
		fi, err := os.Stat(run.JournalPath(dir))
		if err != nil {
			continue
		}
		e, ok := c.runs[dir]
		if !ok || e.size != fi.Size() || !e.mod.Equal(fi.ModTime()) {
			j, err := run.LoadJournal(dir)
			if err != nil {
				continue
			}
			e = cachedJournal{fi.Size(), fi.ModTime(), j}
		}
		next[dir] = e
		out = append(out, e.j)
	}
	c.runs = next
	return out
}

// recentSessions are conversations of ended runs whose transcript still
// exists, newest first, without the ones running now. A run whose
// supervisor is gone ended too (its window was closed), whatever its
// journal last said. One the user showed in the Claude desktop app
// (threads) is always listed, so it can be taken out of there again: beyond
// max too, and also after its run's folder was cleaned up. One listed there
// only because every conversation is (desktop_show_all) is not: the list of
// every conversation has it.
func (s *Server) recentSessions(journals []run.Journal, alive map[string]bool, running []runView, cut []run.Journal, max int, threads []*desktop.Thread) []recentView {
	busy := map[string]bool{}
	for _, r := range running {
		busy[r.SessionID] = true
	}
	for _, j := range cut {
		busy[j.SessionID] = true // offered for reopening instead
	}
	// Newest conversation first, by when its transcript was last written: a
	// run that ended without saving its journal (power loss) has an old
	// journal time.
	type candidate struct {
		j  run.Journal
		fi os.FileInfo
	}
	var all []candidate
	shown := map[string]bool{}
	for _, t := range threads {
		if t.Picked() {
			shown[strings.ToLower(t.Session)] = true
		}
	}
	listed := map[string]bool{}
	for _, j := range journals {
		listed[strings.ToLower(j.SessionID)] = true
		if j.TranscriptPath == "" || busy[j.SessionID] || (j.State != run.StateDone && alive[j.RunID]) {
			continue
		}
		if fi, err := os.Stat(j.TranscriptPath); err == nil && !fi.IsDir() {
			all = append(all, candidate{j, fi})
		}
	}
	for _, t := range threads {
		if id := strings.ToLower(t.Session); shown[id] && !listed[id] && !busy[t.Session] && t.Transcript != "" {
			if fi, err := os.Stat(t.Transcript); err == nil && !fi.IsDir() {
				all = append(all, candidate{run.Journal{SessionID: t.Session, TranscriptPath: t.Transcript, Cwd: t.Cwd}, fi})
			}
		}
	}
	sort.Slice(all, func(i, k int) bool { return all[i].fi.ModTime().After(all[k].fi.ModTime()) })
	where := s.configDirs()
	out := []recentView{}
	seen := map[string]bool{}
	for _, c := range all {
		j, fi := c.j, c.fi
		if seen[j.SessionID] || len(out) >= max && !shown[strings.ToLower(j.SessionID)] {
			continue
		}
		seen[j.SessionID] = true
		w := ""
		for name, d := range where {
			if rel, err := filepath.Rel(filepath.Join(d, "projects"), j.TranscriptPath); err == nil && !strings.HasPrefix(rel, "..") {
				w = name
			}
		}
		if w == "" {
			continue
		}
		t := claude.Describe(j.TranscriptPath, fi)
		out = append(out, recentView{SessionID: j.SessionID, Where: w, Cwd: j.Cwd, Account: j.Account,
			Title: t.Title, FirstPrompt: t.FirstPrompt, Ended: fi.ModTime()})
	}
	return out
}

// recentFolders are the project folders of earlier runs, newest first.
func recentFolders(journals []run.Journal, max int) []string {
	type entry struct {
		cwd     string
		started time.Time
	}
	var all []entry
	for _, j := range journals {
		if j.Cwd != "" {
			all = append(all, entry{j.Cwd, j.Started})
		}
	}
	sort.Slice(all, func(i, k int) bool { return all[i].started.After(all[k].started) })
	out := []string{}
	seen := map[string]bool{}
	for _, e := range all {
		key := strings.ToLower(filepath.Clean(e.cwd))
		if seen[key] {
			continue
		}
		seen[key] = true
		if fi, err := os.Stat(e.cwd); err != nil || !fi.IsDir() {
			continue
		}
		out = append(out, e.cwd)
		if len(out) == max {
			break
		}
	}
	return out
}
