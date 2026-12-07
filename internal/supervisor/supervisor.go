// Package supervisor runs one interactive Claude Code session and moves it to
// another account when the current one hits its usage limit:
//
//	StopFailure hook (error=rate_limit) -> wait until claude is idle ->
//	CTRL_BREAK (claude saves and exits) -> restore the console ->
//	claude --resume "<transcript.jsonl>" "<continue prompt>" on the next profile.
//
// Resuming by absolute transcript path (not by id) is what makes this work
// across CLAUDE_CONFIG_DIRs: the session id stays the same and every account
// appends to the one transcript file.
package supervisor

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"baton/internal/accounts"
	"baton/internal/app"
	"baton/internal/classify"
	"baton/internal/claude"
	"baton/internal/config"
	"baton/internal/envx"
	"baton/internal/fsx"
	"baton/internal/ledger"
	"baton/internal/run"
	"baton/internal/sched"
	"baton/internal/share"
	"baton/internal/winproc"
	"baton/internal/winui"
)

type Options struct {
	Paths      app.Paths
	Config     config.Config
	ClaudeExe  string
	BatonExe   string
	Account    string // --account; empty lets baton pick
	ClaudeArgs claude.Args
	Cwd        string
	Out        io.Writer // notices between claude runs (stderr)
	In         io.Reader // confirm prompts (stdin)
	// Attention, when set, is set to true when the session ended without the
	// user asking (no usable account, every account limited, a failed start):
	// its window must stay open so the reason can be read.
	Attention *bool
	// Restore reopens a session that was cut off (its run's journal): its
	// conversation, its options and, if it was working, the task. Prefer is
	// the account to start on if it can be used now.
	Restore *run.Journal
	Prefer  string
	// AutoCopyOf: the start goes on in a copy (--fork-session) of this
	// conversation only because it is open somewhere else, not because the
	// user asked for a copy. Where the conversation shows in the Claude
	// desktop app then follows the session into the copy.
	AutoCopyOf string
}

type reason string

const (
	reasonLimit  reason = "usage_limit"
	reasonAuth   reason = "authentication_failed"
	reasonManual reason = "manual"
	reasonStop   reason = "stop" // `baton stop` / the GUI: end the session, no switch
	// reasonElsewhere: another Claude Code opened the conversation too. Not a
	// switch: the session goes on on its account, in a copy of the
	// conversation (no question, not counted, nothing in the ledger).
	reasonElsewhere reason = "open_elsewhere"
	// reasonSignIn: the window signs the account in again. claude stops after
	// its turn (a running claude would keep the old sign-in), the session
	// waits until the account can be used again and goes on on it: no
	// question, not counted, nothing in the ledger.
	reasonSignIn reason = "sign_in"
)

type pending struct {
	reason reason
	target string // a specific account the user asked for
	detail string // message claude showed
	reset  time.Time
	holder *claude.LiveSession // reasonElsewhere: the other claude
}

type Supervisor struct {
	opt       Options
	userEnded bool // the user ended the session (Ctrl+C, `baton stop`)
	abandoned bool // it ended without the user asking: see Options.Attention
	reg       accounts.Registry
	console   *winproc.ConsoleState
	runID     string
	runDir    string
	journal   run.Journal
	tail      *run.Tail
	guard     sched.RateGuard
	in        *bufio.Reader
	signals   chan os.Signal
	logf      func(format string, a ...any)
	logFile   *os.File // baton.log, closed when the run is done (finish)

	acct       accounts.Account
	child      *winproc.Child
	launchedAt time.Time
	claudePID  int  // claude's pid as hooks report it (differs from child.PID behind a shim)
	started    bool // SessionStart seen for the current child
	anyStart   bool // SessionStart seen at all in this run, i.e. hooks work
	userQuit   bool // SessionEnd(prompt_input_exit) for the current child
	contOwed   bool // current child got the continue prompt and has not finished a turn yet
	session    string
	transcr    string
	forkSource string // transcript a --fork-session start forked from, until the fork has a file
	modeFile   string // transcript the current child resumed, and its size at launch:
	modeFrom   int64  // permission-mode rows before that offset are from an earlier run
	knownMode  string // the mode baton last knew the session in (set at relaunch, kept across /clear)
	pend       *pending
	declined   bool                           // the user said no to a confirm prompt
	broke      bool                           // the last stop interrupted a busy turn
	marks      map[string]ledger.AccountState // marks the shared ledger could not record
	lastState  *ledger.State                  // the ledger as last read, for when it cannot be read
	blocked    []string                       // accounts marked blocked during this run
	rule       *config.FolderRule             // the folder rule this session keeps to (nil: none)

	// While the user is away (attention.go).
	window     uintptr       // the session's console window
	watch      claudeWatch   // what Claude Code is doing
	awake      winproc.Awake // keeps the PC from sleeping while there is work
	cfgAt      time.Time     // when the settings were last read for these
	noteKo     bool          // notifications in Korean
	registered bool          // baton was registered for notifications in this run
	clickable  bool          // a click on a notification brings this window forward
	waited     bool          // the next launch comes after waiting for a limit to reset
	confirmed  bool          // the user said yes to this switch in the session window
	endNoted   bool          // a notification already said why the session ended
	owedSwitch bool          // the switch under way owes the next account the task
	signNoted  string        // the account a notification said must sign in again (once per wait)

	// Another claude that has this conversation open too (lookElsewhere):
	// when baton last looked, which claude, whether the user was told the
	// move waits for a response, since when Claude is idle, and missed reads
	// of this session's own status meanwhile. cleanFile and cleanSize are the
	// transcript and its size at the last look that found nobody else;
	// yieldedTo is another baton session's claude that moves instead of this
	// one.
	elsewhereAt time.Time
	held        *claude.LiveSession
	heldTold    bool
	heldIdle    time.Time
	heldMisses  int
	cleanFile   string
	cleanSize   int64
	yieldedTo   int
	// copyOf: the next launch goes on in a copy of this transcript, in mode
	// copyMode, because another Claude Code has it open.
	copyOf   string
	copyMode string
	// followFrom: the conversation the session left for a copy it went on
	// in by itself; once the copy has its id, where the session shows in the
	// Claude desktop app moves to it (desktop.go).
	followFrom string
	desk       *deskWork
	// opens: the conversation file the first launch opens (resumes, or
	// forks a copy from), named in the journal before the run waits for an
	// account (nameWhatItOpens). "" for a new conversation.
	opens string

	// The permission mode this session's claude reported itself (ownMode):
	// the mode its last Stop hook gave, and the transcript and its size then.
	// From offset foreignAt of transcript foreignFile on, mode rows can be
	// another Claude Code's: a claude in a terminal writes its own mode into
	// the conversation, even one that only opens it and quits.
	stopMode    string
	stopFile    string
	stopAt      int64
	foreignFile string
	foreignAt   int64
}

// Run supervises until the user quits claude (returning claude's exit code)
// or baton has to stop.
func Run(opt Options) (int, error) {
	reg, err := accounts.Load(opt.Paths.Accounts())
	if err != nil {
		return 1, err
	}
	if len(reg.Accounts) == 0 {
		return 1, errors.New("no accounts yet; add one with: baton add <name>")
	}
	// Without the ledger baton would treat limited and blocked accounts as fine.
	if _, err := ledger.Load(opt.Paths.State()); err != nil {
		return 1, fmt.Errorf("%s is unreadable (%v); fix or delete it (it records usage limits and blocked accounts)",
			opt.Paths.State(), err)
	}
	console, err := winproc.SaveConsole()
	if err != nil {
		return 1, fmt.Errorf("baton run must be started from a console window (Windows Terminal, PowerShell, cmd): %w", err)
	}
	defer console.Close()

	s := &Supervisor{
		opt:     opt,
		reg:     reg,
		console: console,
		guard: sched.RateGuard{
			Cooldown:   time.Duration(opt.Config.CooldownSeconds) * time.Second,
			MaxPerHour: opt.Config.MaxSwitchesPerHour,
		},
		in:      bufio.NewReader(opt.In),
		signals: make(chan os.Signal, 4),
	}
	// Ctrl+C reaches claude as a key while its TUI runs (raw console). In the
	// gaps between runs it would become a console event and kill baton, which
	// would orphan the session, so baton catches it. It stops a wait or a
	// question, so it must arrive even if baton's parent had it switched off.
	winproc.EnableCtrlC()
	// SIGTERM is the window being closed: Windows ends baton a few seconds
	// later, which leaves time to record that the session ended.
	signal.Notify(s.signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(s.signals)

	if err := s.prepareRun(); err != nil {
		return 1, err
	}
	defer s.awake.Close()
	defer s.finish()
	defer s.recoverPanic()
	code, err := s.loop()
	if !s.userEnded && !s.endNoted && (s.abandoned || code != 0 || err != nil) {
		s.notify(noteProblem, s.say("The session ended unexpectedly. See why in the session window.",
			"세션이 예기치 않게 끝났습니다. 세션 창에서 이유를 확인하세요."))
	}
	if opt.Attention != nil && code == 0 && err == nil && s.abandoned {
		*opt.Attention = true
	}
	return code, err
}

// recoverPanic keeps a baton bug from orphaning claude on the shared console:
// it stops claude cleanly, restores the console, then re-raises the panic.
func (s *Supervisor) recoverPanic() {
	r := recover()
	if r == nil {
		return
	}
	s.logf("panic: %v", r)
	if s.child != nil && !s.child.Exited() {
		_ = s.child.CtrlBreak()
		if !s.child.WaitExit(15 * time.Second) {
			s.child.Kill()
		}
	}
	s.console.Restore()
	s.console.ResetTerminal()
	s.printResumeHint()
	panic(r)
}

func (s *Supervisor) prepareRun() error {
	if err := s.opt.Paths.Ensure(); err != nil {
		return err
	}
	pruneRuns(s.opt.Paths.RunsDir(), 30*24*time.Hour)
	now := time.Now()
	s.runID = run.NewID(now)
	s.runDir = s.opt.Paths.Run(s.runID)
	if err := os.MkdirAll(s.runDir, 0o700); err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(s.runDir, "baton.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	s.logFile = logFile
	s.logf = func(format string, a ...any) {
		fmt.Fprintf(logFile, "%s "+format+"\n", append([]any{time.Now().Format("15:04:05.000")}, a...)...)
	}
	if err := claude.WriteRunSettings(run.SettingsPath(s.runDir), s.opt.BatonExe, s.runDir, nil); err != nil {
		return err
	}
	s.tail = run.NewTail(s.runDir)
	s.journal = run.Journal{
		RunID:             s.runID,
		SupervisorPID:     os.Getpid(),
		SupervisorCreated: winproc.ProcessCreated(os.Getpid()),
		State:             run.StateRunning,
		Cwd:               s.opt.Cwd,
		Started:           now,
		RemoteControl:     claude.HasFlag(s.opt.ClaudeArgs.Persistent, "--remote-control", "--rc"),
		Args:              s.opt.ClaudeArgs.Persistent,
	}
	s.window = winui.ConsoleWindow()
	s.journal.ConsoleWindow = uint64(s.window)
	s.awake.Reason = "baton: Claude Code is working in " + filepath.Base(s.opt.Cwd)
	s.noteKo = notesInKorean(s.opt.Config)
	s.rule = s.opt.Config.RuleFor(s.opt.Cwd)
	s.logf("run %s cwd=%q claude=%q", s.runID, s.opt.Cwd, s.opt.ClaudeExe)
	return nil
}

func (s *Supervisor) finish() {
	if s.journal.EndedBy == "" && winui.ShuttingDown() {
		// Windows is restarting or signing out: the session can be reopened.
		s.journal.EndedBy = run.EndedShutdown
	}
	s.journal.State = run.StateDone
	s.saveJournal()
	s.desk.wait(3 * time.Second) // the desktop app's records catch up with the last turn
	// The process can live on a while (its window shows the last of the
	// session until the user closes it), and an open log keeps the run's
	// folder from moving: a delete of the conversation takes it to the
	// Recycle Bin. A line the desktop worker logs after this is lost.
	if s.logFile != nil {
		s.logFile.Close()
	}
}

func (s *Supervisor) saveJournal() {
	s.journal.Account = s.acct.ID
	s.journal.SwitchMode = s.opt.Config.SwitchMode // this run's own: it only ever gets stricter
	s.journal.SessionID = s.session
	s.journal.TranscriptPath = s.transcr
	// What a copy that has no file yet starts from: a delete of it waits.
	s.journal.ForkOf = s.forkSource
	if s.journal.ForkOf == "" {
		s.journal.ForkOf = s.copyOf
	}
	s.journal.PermissionMode = s.permissionMode(s.transcr) // for a restore: see restoreArgs
	s.journal.Owed = s.owed()
	if s.child != nil {
		s.journal.ChildPID = s.child.PID
	}
	if err := run.SaveJournal(s.runDir, s.journal); err != nil {
		s.logf("journal: %v", err)
	}
	s.updateAwake()
}

func (s *Supervisor) notice(format string, a ...any) {
	fmt.Fprintf(s.opt.Out, "baton: "+tr(format)+"\n", a...)
	s.logf("notice: "+format, a...)
}

func (s *Supervisor) loop() (int, error) {
	s.nameWhatItOpens()
	first, ok := s.initialAccount()
	if !ok {
		if s.userEnded {
			return 0, nil // stopped while waiting for a first account
		}
		return 1, nil
	}
	s.acct = *first
	s.warnBeforeStart()
	s.copyTrustForFirstLaunch()
	args, err := s.firstArgs()
	if errors.Is(err, errInBaton) {
		s.userEnded = true // nothing went wrong: that session goes on in its own window
		return 0, nil
	}
	if errors.Is(err, errDeleted) {
		s.notice("this conversation was deleted while the session waited, so it did not start")
		s.endNoted, s.abandoned = true, true // the notification says why; the window stays to be read
		s.notify(noteProblem, s.say("The conversation was deleted while this session waited, so the session did not start.",
			"세션이 기다리는 동안 대화가 삭제되어 세션을 시작하지 않았습니다."))
		return 0, nil
	}
	if errors.Is(err, errGone) {
		s.notice("the conversation file is no longer at %s (deleted or moved while the session waited), so the session did not start", s.opens)
		s.endNoted, s.abandoned = true, true
		s.notify(noteProblem, s.say("The conversation file was deleted or moved while this session waited, so the session did not start.",
			"세션이 기다리는 동안 대화 파일이 삭제되었거나 옮겨져서 세션을 시작하지 않았습니다."))
		return 0, nil
	}
	if err != nil {
		return 1, err
	}
	withPrompt := s.opt.Restore != nil && s.opt.Restore.Owed
	for {
		if err := s.launch(args, withPrompt); err != nil {
			s.printResumeHint()
			return 1, err
		}
		if exited := s.supervise(); exited {
			return s.childExited(), nil
		}
		p := s.pend
		s.pend = nil
		s.owedSwitch = s.owed() || p.reason == reasonLimit || p.reason == reasonAuth
		if s.stopChild(p) {
			// claude ended by itself while baton waited for it to go idle:
			// the user quit, which wins over the pending switch.
			return s.childExited(), nil
		}
		if p.reason == reasonStop {
			s.notice("session ended as requested")
			s.printResumeHint()
			return 0, nil
		}
		next, ok := s.chooseNext(p)
		if !ok || s.stopRequested() {
			s.abandoned = !s.userEnded // e.g. every account limited
			s.printResumeHint()
			return 0, nil
		}
		s.prepareSwitch(p, next)
		args, withPrompt = s.relaunchArgs(p)
		// Preparing can take seconds (a holder check): a stop that came in
		// meanwhile must not start the next account.
		if s.stopRequested() {
			s.printResumeHint()
			return 0, nil
		}
	}
}

// warnBeforeStart reports account problems while the console still belongs
// to baton. (Hook blocking is checked before every launch, in launch.)
func (s *Supervisor) warnBeforeStart() {
	if s.rule != nil {
		s.notice("folder rule: sessions in %s use only %s", s.rule.Folder, strings.Join(s.rule.Accounts, ", "))
	}
	if m := s.acct.AuthMethod; m != "" && m != "claude.ai" {
		s.notice("warning: account %q signs in with %q, not a Claude subscription", s.acct.ID, m)
	}
	if !s.acct.LoggedIn {
		s.notice("warning: account %q was not signed in at the last check (sign in with: baton login %s)", s.acct.ID, s.acct.ID)
	}
}

// childExited handles claude ending on its own (user quit, crash, external kill).
func (s *Supervisor) childExited() int {
	code := s.child.ExitCode()
	s.child.Close()
	s.logf("claude exited by itself, code %d, user quit %v", code, s.userQuit)
	s.console.Restore()
	if !s.userQuit {
		// A crash or kill skips claude's own terminal cleanup.
		s.console.ResetTerminal()
	}
	switch {
	case s.started:
	case code != 0 && time.Since(s.launchedAt) < 10*time.Second:
		s.notice("Claude Code exited during startup (exit code %d); see its message above", code)
	default:
		s.notice("Claude Code never reported to baton on %q, so usage limits could not be detected there "+
			"(hooks disabled by settings or policy, or the folder trust prompt was not answered)", s.acct.ID)
		s.abandoned = true // worth reading even after a clean quit
	}
	s.printResumeHint()
	return code
}

// ---- launching -------------------------------------------------------------

// firstArgs is the user's command line in their own order (claude parses
// variadic options greedily, so regrouping could swallow the prompt), with
// baton's generated --session-id in front.
func (s *Supervisor) firstArgs() ([]string, error) {
	if s.opens != "" {
		if err := s.opensStill(); err != nil {
			return nil, err
		}
	}
	if r := s.opt.Restore; r != nil {
		return s.restoreArgs(r)
	}
	a := s.opt.ClaudeArgs
	args := append([]string{}, a.Original...)
	if a.Resumes {
		if p := a.ResumeArg; p != "" && fileExists(p) && strings.EqualFold(filepath.Ext(p), ".jsonl") {
			if claude.HasFlag(a.FirstOnly, "--fork-session") {
				s.forkSource = p
				// A copy the user asked for starts afresh; one made because
				// the conversation is open elsewhere takes it along.
				if id := strings.ToLower(s.opt.AutoCopyOf); id != "" &&
					strings.EqualFold(id, strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))) {
					s.followFrom = id
				}
				return args, nil
			}
			// Track the user's transcript from the start: on a resume-by-path
			// claude's SessionStart reports a path that does not exist.
			s.transcr = p
			// Claude Code names the files in lower case (and its registry has
			// the id so); a path typed by hand can be in any case.
			s.session = strings.ToLower(strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)))
			copyIt, err := s.startHeld(p, s.session)
			if err != nil {
				return nil, err
			}
			if copyIt {
				s.forkSource = p
				s.followFrom = s.session
				s.transcr, s.session = "", ""
				return claude.AsCopy(args), nil
			}
		}
		return args, nil
	}
	for i, t := range a.FirstOnly {
		if t == "--session-id" && i+1 < len(a.FirstOnly) {
			s.session = a.FirstOnly[i+1]
		} else if v, ok := strings.CutPrefix(t, "--session-id="); ok {
			s.session = v
		}
	}
	if s.session == "" {
		s.session = run.NewSessionID()
		args = append([]string{"--session-id", s.session}, args...)
	}
	return args, nil
}

// relaunchArgs builds the next launch; it reports whether it includes the
// continue prompt.
func (s *Supervisor) relaunchArgs(p *pending) ([]string, bool) {
	args := append([]string{}, s.opt.ClaudeArgs.Persistent...)
	if src := s.copyOf; src != "" {
		// Another Claude Code has the conversation open: go on in a copy, in
		// the mode the session was in, with what a relaunch in place gets.
		args = s.withMode(args, s.copyMode)
		args = append(args, "--resume", src, "--fork-session")
		return s.withPrompt(args, p)
	}
	if t := s.currentTranscript(); t != "" {
		// claude does not restore the permission mode on a resume; without this
		// the next account would fall back to its default mode (and an
		// unattended continue could stop at the first approval prompt).
		args = s.withMode(args, s.permissionMode(t))
		args = append(args, "--resume", t)
		return s.withPrompt(args, p)
	}
	if s.forkSource != "" && fileExists(s.forkSource) {
		// A fork that has no turn yet has no file: fork the source again here,
		// in the fork's own mode (the source's rows describe another session).
		args = s.withMode(args, s.permissionMode(""))
		return append(args, "--resume", s.forkSource, "--fork-session"), false
	}
	// No turn finished anywhere yet, so there is no transcript: start fresh
	// under the same session id on the new account, in the mode it started in.
	args = s.withMode(args, s.permissionMode(""))
	if s.session != "" {
		args = append(args, "--session-id", s.session)
	}
	return args, false
}

// withPrompt adds the prompt a relaunch owes: the continue prompt after a
// limit or a failed login (or one the stopped claude had not finished), or
// the restart prompt when the stop interrupted a running turn.
func (s *Supervisor) withPrompt(args []string, p *pending) ([]string, bool) {
	var cp string
	switch {
	case (p.reason == reasonLimit || p.reason == reasonAuth) && !s.declined,
		(p.reason == reasonManual || p.reason == reasonElsewhere || p.reason == reasonSignIn) && s.contOwed:
		cp = s.opt.Config.ContinuePrompt
	case s.broke:
		cp = restartPrompt // the stop had to interrupt a running turn
	}
	if cp != "" {
		if strings.HasPrefix(cp, "-") {
			args = append(args, "--", cp) // never let the prompt be read as an option
		} else {
			args = append(args, cp)
		}
	}
	return args, cp != ""
}

const restartPrompt = "The session was restarted while you were working. " +
	"Continue the task you were working on; do not repeat work that is already complete."

// permissionMode is the mode the session is in as far as baton can tell: what
// its claude reported since this launch (ownMode), else the mode baton last
// knew (from a relaunch, or from before a /clear), else the --permission-mode
// the user started with.
func (s *Supervisor) permissionMode(transcript string) string {
	if m := s.ownMode(transcript); m != "" {
		return m
	}
	if s.knownMode != "" {
		return s.knownMode
	}
	fo := s.opt.ClaudeArgs.FirstOnly
	for i, t := range fo {
		if t == "--permission-mode" && i+1 < len(fo) {
			return fo[i+1]
		}
		if v, ok := strings.CutPrefix(t, "--permission-mode="); ok {
			return v
		}
	}
	return ""
}

// noteModeOffset records where the transcript about to be resumed ends: mode
// rows before that point are from earlier runs.
func (s *Supervisor) noteModeOffset() {
	s.modeFile, s.modeFrom = "", 0
	if s.transcr != "" {
		if fi, err := os.Stat(s.transcr); err == nil {
			s.modeFile, s.modeFrom = s.transcr, fi.Size()
		}
	}
}

// ownMode is the permission mode the current claude last reported: a
// permission-mode row it wrote in the transcript since its last Stop (it
// writes one per prompt), else the mode that Stop hook gave (the mode at the
// end of the turn, so also one changed while Claude worked), else a row since
// the launch. Rows written before the launch are skipped (claude did not
// restore that mode), and so are rows from where another Claude Code could
// write too (foreignAt): it may be in another mode. "" when it reported none.
func (s *Supervisor) ownMode(transcript string) string {
	if transcript == "" {
		return s.stopMode
	}
	var from int64
	if strings.EqualFold(transcript, s.modeFile) {
		from = s.modeFrom
	}
	to := int64(-1)
	if s.foreignFile != "" && strings.EqualFold(transcript, s.foreignFile) {
		to = s.foreignAt
	}
	if s.stopMode == "" {
		return claude.LastPermissionModeIn(transcript, from, to)
	}
	if strings.EqualFold(transcript, s.stopFile) && s.stopAt > from {
		from = s.stopAt // the rows before it were written before that Stop
	}
	if m := claude.LastPermissionModeIn(transcript, from, to); m != "" {
		return m
	}
	return s.stopMode
}

// noteStopMode keeps the mode a Stop hook reports: the session's own word
// for its mode, which no other Claude Code can write over.
func (s *Supervisor) noteStopMode(p run.Payload) {
	if p.PermissionMode == "" {
		return
	}
	s.stopMode, s.stopFile, s.stopAt = p.PermissionMode, s.transcr, 0
	if fi, err := os.Stat(s.transcr); s.transcr != "" && err == nil {
		s.stopAt = fi.Size()
	}
}

// markForeign notes that from now on another Claude Code can write into the
// transcript, from its size at the last look that found nobody else (rows
// of this session's own after that are lost to ownMode, but the next Stop
// says the mode again). Only the first mark counts, so a hold that comes and
// goes cannot move it past the other side's rows.
func (s *Supervisor) markForeign() {
	t := s.transcr
	if t == "" || (s.foreignFile != "" && strings.EqualFold(t, s.foreignFile)) {
		return
	}
	s.foreignFile, s.foreignAt = t, 0
	if strings.EqualFold(t, s.cleanFile) {
		s.foreignAt = s.cleanSize
	}
}

// withMode adds the permission mode the session continues in. A
// --dangerously-skip-permissions from the start would override it, so once the
// session has left bypass mode that flag becomes
// --allow-dangerously-skip-permissions, which only keeps bypass on offer.
func (s *Supervisor) withMode(args []string, mode string) []string {
	if mode == "" {
		return args
	}
	s.knownMode = mode
	if mode != "bypassPermissions" && claude.HasFlag(args, "--dangerously-skip-permissions") {
		out := make([]string, 0, len(args)+1)
		for _, t := range args {
			if t != "--dangerously-skip-permissions" {
				out = append(out, t)
			}
		}
		if !claude.HasFlag(out, "--allow-dangerously-skip-permissions") {
			out = append(out, "--allow-dangerously-skip-permissions")
		}
		args = out
	}
	return append(args, "--permission-mode", mode)
}

// bypassRequested reports whether a launch asks for bypass-permissions mode.
func bypassRequested(args []string) bool {
	for i, t := range args {
		switch {
		case t == "--dangerously-skip-permissions" || t == "--allow-dangerously-skip-permissions":
			return true
		case t == "--permission-mode" && i+1 < len(args) && args[i+1] == "bypassPermissions",
			t == "--permission-mode=bypassPermissions":
			return true
		}
	}
	return false
}

func (s *Supervisor) currentTranscript() string {
	if s.transcr != "" && fileExists(s.transcr) {
		return s.transcr
	}
	if s.session != "" {
		if t := claude.FindTranscript(s.profileDirs(), s.session); t != "" {
			s.transcr = t
			s.forkSource = ""
			return t
		}
	}
	return ""
}

// findClaudeAgain looks for Claude Code again when the claude.exe in use is
// gone, and reports whether it found another. The desktop app keeps its
// Claude Code in a folder named after the version and removes the old one
// when it updates, which can happen between two launches.
func (s *Supervisor) findClaudeAgain() bool {
	if fileExists(s.opt.ClaudeExe) {
		return false
	}
	base, _ := envx.Build(os.Environ(), nil)
	inst, _, _, err := claude.ResolveUsable(s.opt.Config.ClaudePath, s.opt.Config.DesktopBundleAllowed(), base)
	if err != nil || strings.EqualFold(inst.Path, s.opt.ClaudeExe) {
		return false
	}
	s.notice("Claude Code moved (app update?); now using %s", inst.Path)
	s.opt.ClaudeExe = inst.Path
	return true
}

// startProcess is winproc.Start; tests replace it.
var startProcess = winproc.Start

// startClaude starts claude.exe, and once more with the copy found instead
// when it was removed between launch's check and the start.
func (s *Supervisor) startClaude(args, env []string) (*winproc.Child, error) {
	child, err := startProcess(s.opt.ClaudeExe, args, claude.ExeEnv(s.opt.ClaudeExe, env), s.opt.Cwd)
	if err != nil && s.findClaudeAgain() {
		child, err = startProcess(s.opt.ClaudeExe, args, claude.ExeEnv(s.opt.ClaudeExe, env), s.opt.Cwd)
	}
	return child, err
}

func (s *Supervisor) launch(args []string, withPrompt bool) error {
	s.reloadConfig()
	s.findClaudeAgain()
	if s.opt.Config.ShareEnabled() && !claude.BusyProfile(s.acct.ProfileDir) {
		if res, err := share.Sync(share.UserHome(s.opt.Paths.ProfilesDir()), s.acct.ProfileDir); err != nil {
			s.logf("share %s: %v", s.acct.ID, err)
		} else if len(res.Linked)+len(res.Copied) > 0 {
			s.logf("share %s: linked=%v copied=%v kept=%v", s.acct.ID, res.Linked, res.Copied, res.Kept)
		}
	}
	// Checked after sharing, for every account: a disableAllHooks copied in or
	// set on this profile would leave baton blind on it.
	if why := claude.HooksBlocked(s.acct.ProfileDir, s.opt.Cwd); why != "" {
		s.notice("warning: %s, so Claude Code will not report usage limits to baton on %q", why, s.acct.ID)
	}
	// A `baton switch` written while baton was switching is stale now.
	if req := s.takeSwitch(); req != nil {
		s.notice("ignored a `baton switch` request made while the previous switch was in progress")
	}
	// The user accepted the bypass-permissions warning once already (on some
	// account); carry that over so the new account does not stop on it.
	extra := map[string]any{}
	if bypassRequested(args) && claude.BypassAccepted(append(s.profileDirs(), share.UserHome(s.opt.Paths.ProfilesDir()))...) {
		extra["skipDangerousModePermissionPrompt"] = true
	}
	// baton's status line shows the account and its usage, and records the
	// usage for the baton window; a status line of the user's own stays.
	if !claude.UserStatusLine(s.acct.ProfileDir, s.opt.Cwd) {
		extra["statusLine"] = claude.StatusLine(s.opt.BatonExe)
	}
	if err := claude.WriteRunSettings(run.SettingsPath(s.runDir), s.opt.BatonExe, s.runDir, extra); err != nil {
		return err
	}
	env, _ := envx.ForProfile(s.acct.ProfileDir, map[string]string{"BATON_RUN": s.runID})
	s.noteModeOffset()
	winui.SetConsoleTitle(s.title(""))
	// baton's own options go first so a user "--" can never swallow them.
	full := append([]string{"--settings", run.SettingsPath(s.runDir)}, args...)
	s.logf("launch account=%s args=%q", s.acct.ID, full)
	s.launchedAt = time.Now()
	child, err := s.startClaude(full, env)
	if err != nil {
		return fmt.Errorf("start claude: %w", err)
	}
	s.child = child
	s.claudePID, s.started, s.userQuit = 0, false, false
	s.watch, s.waited, s.confirmed, s.owedSwitch = claudeWatch{}, false, false, false
	s.declined, s.broke, s.pend = false, false, nil
	s.copyOf, s.cleanFile, s.cleanSize, s.yieldedTo = "", "", 0, 0
	s.setHeld(nil)
	// This claude has reported nothing yet, and nobody else has written into
	// what it resumes since it started.
	s.stopMode, s.stopFile, s.stopAt, s.foreignFile, s.foreignAt = "", "", 0, "", 0
	s.contOwed = withPrompt
	s.journal.State, s.journal.Moving = run.StateRunning, false
	s.journal.Opens = "" // the session's own fields name what it has open from now on
	s.saveJournal()
	_ = ledger.Update(s.opt.Paths.State(), s.opt.Paths.StateLock(), func(st *ledger.State) error {
		a := st.Account(s.acct.ID)
		if a.Status == ledger.StatusExhausted && !time.Now().Before(a.RetryAt) {
			a.Status = ledger.StatusOK
		}
		return nil
	})
	return nil
}

// supervise watches hook events and switch requests until claude exits by
// itself (true) or a switch is pending (false).
func (s *Supervisor) supervise() bool {
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-s.child.Done():
			s.handleEvents()
			return true
		case sig := <-s.signals:
			// Ctrl+C while claude starts or exits; never let it kill baton.
			if sig == syscall.SIGTERM {
				s.logf("the session window is closing")
				s.finish() // claude is closing with it; baton has seconds left
			}
		case <-tick.C:
			s.handleEvents()
			if run.TakeStop(s.runDir) {
				s.logf("stop requested")
				s.pend = &pending{reason: reasonStop}
				return false
			}
			if s.takeSignIn() && s.pend == nil {
				s.pend = &pending{reason: reasonSignIn}
			}
			if req := s.takeSwitch(); req != nil {
				switch {
				case s.pend != nil && s.pend.reason == reasonElsewhere:
					// The move to a copy becomes this switch (still into a copy).
					if s.manualTargetUsable(req.Target) {
						s.pend = &pending{reason: reasonManual, target: req.Target}
					}
				case s.pend != nil:
					if req.Target != "" {
						s.pend.target = req.Target // the user's choice beats the automatic pick
					}
				case s.manualTargetUsable(req.Target):
					s.pend = &pending{reason: reasonManual, target: req.Target}
				}
			}
			if s.pend != nil {
				return false
			}
			if time.Since(s.watch.lastLook) >= time.Second {
				s.lookAtClaude()
			}
		}
	}
}

// takeSignIn takes a request from the window to make way for a new sign-in
// of this session's account. It counts only while the account cannot be
// used: once it can, the sign-in it was for is done (a request taken late,
// after a relaunch).
func (s *Supervisor) takeSignIn() bool {
	acct := run.TakeSignIn(s.runDir)
	if acct == "" || !strings.EqualFold(acct, s.acct.ID) {
		return false
	}
	s.reloadRegistry()
	if a := s.reg.Get(s.acct.ID); a == nil || s.usable(a) {
		s.logf("sign-in of %s requested, but it can be used: nothing to make way for", acct)
		return false
	}
	s.logf("sign-in of %s requested: making way for it", acct)
	return true
}

func (s *Supervisor) takeSwitch() *run.SwitchRequest {
	req, err := run.TakeSwitch(s.runDir)
	if err != nil {
		s.logf("switch request: %v", err)
		return nil
	}
	if req != nil {
		s.logf("switch requested target=%q", req.Target)
	}
	return req
}

// manualTargetUsable checks a `baton switch` request against the current
// registry before claude is stopped for it.
func (s *Supervisor) manualTargetUsable(target string) bool {
	s.reloadRegistry()
	if target == "" {
		best, _, _ := sched.Pick(s.choosable(), s.loadState(), time.Now(), s.acct.ID)
		if best == nil {
			s.logf("switch request ignored: no other usable account")
		}
		return best != nil
	}
	if a := s.reg.Get(target); a == nil || target == s.acct.ID || !s.usable(a) {
		// (Retrying the current account is only offered while waiting; see waitUntil.)
		s.logf("switch request ignored: %q is unknown, current, disabled, signed out, blocked or not allowed in this folder", target)
		return false
	}
	return true
}

// usable: enabled, signed in, not blocked and allowed by the folder rule (a
// limited account still counts: the user may know better).
func (s *Supervisor) usable(a *accounts.Account) bool {
	st := s.loadState().StatusOf(a.ID).Status
	return a.Enabled && a.LoggedIn && st != ledger.StatusBlocked && st != ledger.StatusNeedsLogin && s.rule.Allows(a.ID)
}

// choosable is what baton picks the next account from: every account, or
// only the ones the folder rule allows.
func (s *Supervisor) choosable() accounts.Registry {
	if s.rule == nil {
		return s.reg
	}
	out := accounts.Registry{Schema: s.reg.Schema}
	for _, a := range s.reg.Accounts {
		if s.rule.Allows(a.ID) {
			out.Accounts = append(out.Accounts, a)
		}
	}
	return out
}

func (s *Supervisor) handleEvents() {
	for _, ev := range s.tail.Next() {
		if ev.TS.Before(s.launchedAt) {
			continue // from a previous claude
		}
		if ev.ClaudePID != 0 {
			if s.claudePID == 0 {
				s.claudePID = ev.ClaudePID
			} else if ev.ClaudePID != s.claudePID {
				continue
			}
		}
		p := ev.Decode()
		s.logf("event %s session=%s source=%s reason=%s error=%s", ev.Event, p.SessionID, p.Source, p.Reason, p.Error)
		switch ev.Event {
		case "SessionStart":
			s.onSessionStart(p)
		case "Stop":
			s.contOwed = false
			s.adoptTranscript(p)
			s.noteStopMode(p)
			s.followCopy()
			s.deskTouch()
		case "StopFailure":
			s.contOwed = false
			s.onStopFailure(p)
		case "SessionEnd":
			s.adoptTranscript(p)
			if p.Reason == "prompt_input_exit" || p.Reason == "logout" {
				s.userQuit = true
			}
		}
	}
}

// adoptTranscript takes a reported transcript path when it really exists
// (only SessionStart on a resume-by-path reports a wrong one).
func (s *Supervisor) adoptTranscript(p run.Payload) {
	if p.SessionID != "" {
		s.session = p.SessionID
	}
	if p.TranscriptPath != "" && fileExists(p.TranscriptPath) {
		s.transcr = p.TranscriptPath
		if s.forkSource != "" {
			// A fork that has its own file is resumed like any session; the
			// journal stops naming its source at once, which a delete of the
			// source waits for.
			s.forkSource = ""
			s.saveJournal()
		}
	}
}

func (s *Supervisor) onSessionStart(p run.Payload) {
	s.started, s.anyStart = true, true
	changed := p.SessionID != "" && p.SessionID != s.session
	left := s.session
	if p.SessionID != "" {
		s.session = p.SessionID
	}
	defer func() {
		// Where the session shows in the desktop app goes along when it goes
		// on in another conversation: after /clear, and in a copy it moved
		// to by itself. Not after /resume: that is another conversation the
		// user picked.
		switch {
		case s.followFrom != "":
			s.followCopy()
		case p.Source == "clear" && changed && left != "":
			s.deskFollow(left, p.SessionID, p.TranscriptPath)
		}
	}()
	switch {
	case p.Source != "resume" && p.TranscriptPath != "":
		// startup / clear / compact: the path is in the current profile
		// (the file itself appears after the first turn).
		if p.Source == "clear" {
			// /clear starts an empty transcript; the session is no longer the
			// fork it may have been.
			s.leaveTranscript(p.TranscriptPath)
			s.forkSource = ""
		}
		s.transcr = p.TranscriptPath
	case changed || s.transcr == "" || !fileExists(s.transcr):
		// On resume-by-path claude reports a path in the *new* profile that
		// never exists; look for the real file instead.
		if t := claude.FindTranscript(s.profileDirs(), s.session); t != "" {
			s.leaveTranscript(t) // an in-session /resume
			s.transcr = t
			if !strings.EqualFold(t, s.modeFile) {
				// Picked after launch (-r picker, /resume): the mode rows already
				// in it are from earlier runs.
				s.noteModeOffset()
			}
		}
	}
	s.saveJournal()
}

// leaveTranscript remembers the mode of the conversation the session is
// leaving for next (/clear, /resume): claude keeps its mode, and next has no
// row for it yet.
func (s *Supervisor) leaveTranscript(next string) {
	if s.transcr != "" && !strings.EqualFold(s.transcr, next) {
		if m := s.ownMode(s.transcr); m != "" {
			s.knownMode = m
		}
	}
}

func (s *Supervisor) onStopFailure(p run.Payload) {
	s.adoptTranscript(p)
	s.reloadConfig() // e.g. switch_mode turned off since the run started
	kind := classify.Error(p.Error, p.LastAssistantMessage)
	s.logf("stop failure classified as %s", kind)
	now := time.Now()
	switch kind {
	case classify.UsageLimit:
		reset, ok := classify.ResetTime(p.LastAssistantMessage, now)
		if !ok {
			reset = now.Add(time.Duration(s.opt.Config.ExhaustedRetryMinutes) * time.Minute)
		}
		s.markAccount(ledger.StatusExhausted, reset, p.LastAssistantMessage)
		if s.opt.Config.SwitchMode != config.ModeOff && (s.pend == nil || s.pend.reason == reasonElsewhere) {
			s.pend = &pending{reason: reasonLimit, detail: p.LastAssistantMessage, reset: reset}
		}
	case classify.NeedsLogin:
		s.markAccount(ledger.StatusNeedsLogin, time.Time{}, p.LastAssistantMessage)
		if s.opt.Config.SwitchMode != config.ModeOff && (s.pend == nil || s.pend.reason == reasonElsewhere) {
			s.pend = &pending{reason: reasonAuth, detail: p.LastAssistantMessage}
		}
	case classify.Blocked:
		// Never move to another account here; the user must look at it.
		s.markAccount(ledger.StatusBlocked, time.Time{}, p.LastAssistantMessage)
		s.notify(noteProblem, s.say("%s has an account problem (on hold, billing or sign-in), so baton did not switch. See the session window.",
			"%s 계정에 문제(정지, 결제, 로그인)가 있어 전환하지 않았습니다. 세션 창을 확인하세요.", s.acct.ID))
	}
	s.saveJournal()
}

// markAccount records an account's state in the shared ledger, and also in
// memory: if another program holds state.json so the write fails, this run
// still knows not to switch back to the limited account.
func (s *Supervisor) markAccount(status string, retry time.Time, detail string) {
	as := ledger.AccountState{Status: status, LimitedAt: time.Now(), RetryAt: retry, Detail: truncate(detail, 300)}
	if s.marks == nil {
		s.marks = map[string]ledger.AccountState{}
	}
	err := ledger.Update(s.opt.Paths.State(), s.opt.Paths.StateLock(), func(st *ledger.State) error {
		cur := st.Account(s.acct.ID)
		if retry.IsZero() && time.Now().Before(cur.RetryAt) {
			// A login or block problem on a limited account: keep the limit, so
			// fixing the problem later does not make the account look free.
			as.RetryAt = cur.RetryAt
		}
		*cur = as
		return nil
	})
	if err != nil {
		// Kept in memory only when the shared write failed; otherwise the
		// ledger is the truth, so a later `baton login`/`enable` wins.
		s.marks[s.acct.ID] = as
		s.logf("ledger: %v", err)
	} else {
		delete(s.marks, s.acct.ID)
	}
	if status == ledger.StatusBlocked && !slices.Contains(s.blocked, s.acct.ID) {
		s.blocked = append(s.blocked, s.acct.ID)
	}
}

// ---- stopping --------------------------------------------------------------

// stopChild ends claude gracefully: it waits until claude is fully started (a
// break during startup leaves the terminal in the alternate screen) and idle,
// then sends CTRL_BREAK; a kill is the last resort. It returns true when
// claude exited on its own first.
func (s *Supervisor) stopChild(p *pending) bool {
	s.journal.State = run.StateStopping
	if p.reason == reasonStop {
		s.journal.State = run.StateEnding
	}
	s.journal.Moving = moving(p)
	s.saveJournal()
	s.reloadConfig() // e.g. switched to confirm mode since this claude started
	c := s.child
	wait := 10 * time.Second
	switch {
	case p.reason == reasonManual && s.opt.Config.SwitchMode == config.ModeConfirm:
		wait = 30 * time.Minute // the user will be asked anyway; never cut a turn short for it
	case p.reason == reasonManual, p.reason == reasonSignIn:
		wait = 60 * time.Second // let the current turn finish
	case p.reason == reasonElsewhere:
		wait = 30 * time.Minute // it waited for idle already; never cut a turn short for it
	}
	start := time.Now()
	deadline := start.Add(wait)
	busy, misses := false, 0
	for time.Now().Before(deadline) && !c.Exited() {
		if !s.started && time.Since(start) > 60*time.Second {
			break // claude never reported (hooks blocked, dialog open): no turn to wait for
		}
		s.handleEvents()
		if req := s.takeSwitch(); req != nil && req.Target != "" {
			p.target = req.Target // a later `baton switch <name>` changes where to go
			if s.journal.Moving {
				s.journal.Moving = false // a switch now, still into a copy
				s.saveJournal()
			}
		}
		if p.reason != reasonStop && run.TakeStop(s.runDir) {
			// `baton stop` during a switch: end instead, after at most the
			// wait a stop gets.
			s.logf("stop requested while stopping for %s", p.reason)
			p.reason = reasonStop
			s.journal.State, s.journal.Moving = run.StateEnding, false
			s.saveJournal()
			if d := time.Now().Add(10 * time.Second); d.Before(deadline) {
				deadline = d
			}
		}
		if s.started {
			s.lookElsewhere(time.Now()) // the turn being waited for still writes
			pid := s.claudePID
			if pid == 0 {
				pid = c.PID
			}
			ls, ok := claude.SessionFor(s.acct.ProfileDir, pid)
			if !ok {
				// The registry file can be mid-rewrite; only a lasting miss counts.
				if misses++; misses >= 10 {
					busy = false
					break
				}
			} else {
				misses = 0
				if busy = ls.Status != "idle"; !busy { // busy, waiting (permission prompt) or shell
					break
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if c.Exited() {
		s.handleEvents()
		return true
	}
	// The target is settled from here on: later requests are told the session
	// is switching right now instead of being accepted and then dropped.
	s.journal.State = run.StateSwitching
	if p.reason == reasonStop {
		s.journal.State = run.StateEnding
	}
	s.journal.Moving = moving(p)
	s.saveJournal()
	if req := s.takeSwitch(); req != nil && req.Target != "" {
		p.target = req.Target
	}
	s.broke = busy
	early := !s.started
	if err := c.CtrlBreak(); err != nil {
		s.logf("ctrl-break: %v", err)
	}
	killed := false
	if !c.WaitExit(20 * time.Second) {
		s.logf("claude did not exit after CTRL_BREAK; killing it")
		c.Kill()
		c.WaitExit(5 * time.Second)
		killed = true
	}
	s.handleEvents()
	c.Close()
	s.logf("claude stopped code=%d killed=%v early=%v interrupted=%v", c.ExitCode(), killed, early, s.broke)
	s.console.Restore()
	if killed || early {
		s.console.ResetTerminal()
	}
	s.console.FlushInput()
	// A limit (or login failure) that arrived while a manual switch waited for
	// the turn to finish still owes the new account the continue prompt.
	// So does one that came while a move to a copy waited (the switch then
	// goes on in a copy: the other claude still has the conversation open).
	if s.pend != nil && (p.reason == reasonManual || p.reason == reasonElsewhere) && (s.pend.reason == reasonLimit || s.pend.reason == reasonAuth) {
		p.reason, p.detail, p.reset = s.pend.reason, s.pend.detail, s.pend.reset
		s.journal.Moving = false // a switch to another account now (into a copy)
	}
	s.pend = nil
	if p.reason != reasonStop && run.TakeStop(s.runDir) {
		s.logf("stop requested while switching")
		p.reason = reasonStop
	}
	return false
}

// moving reports whether p is a move to a copy on the same account (the
// window and `baton switch` call it that), not a switch of accounts.
func moving(p *pending) bool {
	return p.reason == reasonElsewhere && p.target == ""
}

// stopRequested takes a `baton stop` that arrived after claude was stopped
// for a switch: the session ends instead of moving on.
func (s *Supervisor) stopRequested() bool {
	if !run.TakeStop(s.runDir) {
		return false
	}
	s.logf("stop requested")
	s.notice("session ended as requested")
	s.userEnded = true
	return true
}

// ---- choosing the next account ---------------------------------------------

func (s *Supervisor) initialAccount() (*accounts.Account, bool) {
	if s.opt.Account != "" {
		a := s.reg.Get(s.opt.Account)
		if a == nil {
			s.notice("no account named %q (see: baton list)", s.opt.Account)
			return nil, false
		}
		if !s.rule.Allows(a.ID) {
			s.notice("this folder's rule allows only %s, not %q (change it with: baton rules)", strings.Join(s.rule.Accounts, ", "), a.ID)
			return nil, false
		}
		st := s.loadState().StatusOf(a.ID)
		switch {
		case st.Status == ledger.StatusNeedsLogin:
			s.notice("account %q needs to sign in again: baton login %s", a.ID, a.ID)
			return nil, false
		case st.Status == ledger.StatusBlocked:
			s.notice("account %q was blocked (%s); once that is resolved, run: baton enable %s", a.ID, orUnknown(st.Detail), a.ID)
			return nil, false
		case st.Status == ledger.StatusExhausted && time.Now().Before(st.RetryAt):
			s.notice("account %q is limited until %s; starting on it anyway as requested", a.ID, clock(st.RetryAt))
		}
		return a, true
	}
	st := s.loadState()
	for _, a := range s.reg.Accounts {
		if a.Enabled && st.StatusOf(a.ID).Status == ledger.StatusBlocked {
			s.notice("skipping %q: marked blocked (%s); once resolved, run: baton enable %s", a.ID, orUnknown(st.StatusOf(a.ID).Detail), a.ID)
		}
	}
	if p := s.reg.Get(s.opt.Prefer); p != nil && s.usable(p) {
		if ok, _ := sched.Eligible(*p, st.StatusOf(p.ID), time.Now()); ok {
			return p, true
		}
	}
	a, _, ok := s.pickWithWait("", "")
	return a, ok
}

// chooseNext decides where the session continues after claude was stopped.
func (s *Supervisor) chooseNext(p *pending) (*accounts.Account, bool) {
	if moving(p) {
		// Not a switch: the session stays on its account (no question in
		// confirm mode, and the switch rate guard does not count it).
		return &s.acct, true
	}
	if p.reason == reasonElsewhere {
		p.reason = reasonManual // a `baton switch <name>` came while it stopped
	}
	s.journal.Moving = false
	s.signNoted = "" // each stop tells of a sign-in it waits for once
	if p.reason == reasonSignIn {
		s.reloadRegistry()
		if a := s.reg.Get(p.target); p.target == "" || a == nil || !s.usable(a) {
			next, ok, switched := s.waitSignIn(p)
			if !switched {
				return next, ok
			}
		}
		p.reason = reasonManual // a `baton switch <name>` came while it stopped or waited
	}
	userAsked := false // a `baton switch` ended a rate-limit wait: the user decided
	for {
		s.reloadRegistry()
		s.reloadConfig()
		next, named, ok := s.pickFor(p)
		if !ok {
			return nil, false
		}
		s.journal.State = run.StateSwitching
		s.saveJournal()
		s.reloadConfig() // the pick may have waited for hours
		if p.reason != reasonManual && !named && s.opt.Config.SwitchMode == config.ModeOff {
			s.declined = true
			s.notice("automatic switching is off; staying on %q", s.acct.ID)
			return &s.acct, true
		}
		// Every automatic relaunch counts, onto the same account too, so an
		// account that looks free but is limited again cannot cause a restart
		// storm. After waiting, pick again: things may have changed meanwhile.
		if !named && !userAsked && p.reason != reasonManual {
			if allowed, at := s.guard.Allow(time.Now()); !allowed {
				s.notice("switching too often (at most %d per hour, %ds apart); continuing at %s (or `baton switch <name>`)",
					s.opt.Config.MaxSwitchesPerHour, s.opt.Config.CooldownSeconds, clock(at))
				s.journal.State = run.StateWaiting
				s.saveJournal()
				s.notify(noteLimited, s.say("Switching too often; the session continues at %s.", "전환이 너무 잦아 %s에 이어 갑니다.", clock(at)))
				res := s.waitUntil(at)
				if !res.ok {
					return nil, false
				}
				p.target, userAsked = res.target, res.requested
				continue
			}
		}
		// In confirm mode nothing moves the session without a yes in this
		// window, including `baton switch` requests.
		if s.opt.Config.SwitchMode == config.ModeConfirm && next.ID != s.acct.ID {
			if s.stopRequested() {
				return nil, false
			}
			s.journal.State = run.StateAsking
			s.saveJournal()
			s.notify(noteAsking, s.why(p, s.acct.ID)+" "+s.say("Answer in the session window to continue on %s.",
				"%s 계정에서 이어 갈지 세션 창에서 답하세요.", next.ID))
			q := fmt.Sprintf(tr("%s. Continue this session on %q? [Y/n] "), describe(p, s.acct.ID), next.ID)
			yes, stop := s.confirm(q)
			if stop {
				fmt.Fprintln(s.opt.Out)
				s.notice("stopped")
				s.userEnded = true
				return nil, false
			}
			if s.stopRequested() {
				return nil, false // asked to end while the question was open
			}
			if !yes {
				s.declined = true
				s.notice("staying on %q", s.acct.ID)
				return &s.acct, true
			}
			s.confirmed = true
		}
		return next, true
	}
}

// pickFor makes the account choice for a pending switch; named reports that
// the user picked the account themselves.
func (s *Supervisor) pickFor(p *pending) (acct *accounts.Account, named bool, ok bool) {
	if p.target != "" {
		if a := s.reg.Get(p.target); a != nil && s.usable(a) {
			return a, true, true
		}
		s.notice("cannot switch to %q (unknown, disabled, signed out, blocked or not allowed in this folder)", p.target)
		p.target = ""
		if p.reason == reasonManual {
			return &s.acct, true, true
		}
	}
	if p.reason == reasonManual {
		best, _, _ := sched.Pick(s.choosable(), s.loadState(), time.Now(), s.acct.ID)
		if best == nil {
			s.notice("no other account is available; staying on %q", s.acct.ID)
			return &s.acct, true, true
		}
		return best, false, true
	}
	return s.pickWithWait(s.acct.ID, describe(p, s.acct.ID))
}

// pickWithWait picks an eligible account, waiting for the soonest reset when
// on_exhausted is "wait". why is printed before waiting. target reports that
// the user named the account with `baton switch` during the wait.
func (s *Supervisor) pickWithWait(exclude, why string) (acct *accounts.Account, target bool, ok bool) {
	resetNoted, waitedFor := "", "" // the reset the window and a notification last told of, and whose
	for {
		s.reloadRegistry()
		st := s.loadState()
		now := time.Now()
		choosable := s.choosable()
		best, soonest, at := sched.Pick(choosable, st, now, exclude)
		if best == nil && exclude != "" {
			// The current account may be usable again, or the one that frees first.
			if cur := choosable.Get(exclude); cur != nil {
				if yes, at2 := sched.Eligible(*cur, st.StatusOf(cur.ID), now); yes {
					best = cur
				} else if !at2.IsZero() && (soonest == nil || at2.Before(at)) {
					soonest, at = cur, at2
				}
			}
		}
		if best != nil {
			if waitedFor != "" && best.ID != waitedFor {
				s.waited = false // not a reset: signed in again meanwhile, which the user knows
			}
			return best, false, true
		}
		if why != "" {
			s.notice("%s", why)
			why = ""
		}
		if soonest == nil && s.opt.Config.OnExhausted != config.ExhaustedStop {
			// Only a sign-in stands in the way: wait for it, as for a reset,
			// and go on by itself once the account is signed in again.
			if fix := s.signInWouldFix(choosable, st); fix != "" {
				s.waitForSignInOf(fix)
				res := s.waitUntil(time.Now().Add(time.Second))
				if !res.ok {
					return nil, false, false
				}
				if res.target != "" {
					if a := s.reg.Get(res.target); a != nil && s.usable(a) {
						return a, true, true
					}
					s.notice("cannot switch to %q (unknown, disabled, signed out, blocked or not allowed in this folder); still waiting", res.target)
				}
				continue
			}
		}
		if soonest == nil {
			s.endNoted = true
			if s.rule != nil {
				s.notice("no usable account among the ones this folder's rule allows (%s): each is disabled, signed out or blocked", strings.Join(s.rule.Accounts, ", "))
				s.notify(noteProblem, s.say("None of the accounts this folder's rule allows (%s) can be used, so the session stopped.",
					"이 폴더의 규칙이 허용하는 계정(%s)을 쓸 수 없어 세션을 멈췄습니다.", strings.Join(s.rule.Accounts, ", ")))
				return nil, false, false
			}
			s.notice("no usable account: every account is disabled, signed out or blocked (see: baton list)")
			s.notify(noteProblem, s.say("No account can be used, so the session stopped. Check the accounts in baton.",
				"쓸 수 있는 계정이 없어 세션을 멈췄습니다. baton에서 계정을 확인하세요."))
			return nil, false, false
		}
		if s.opt.Config.OnExhausted == config.ExhaustedStop {
			s.notice("every account is limited; %q frees up first, at %s", soonest.ID, clock(at))
			s.endNoted = true
			s.notify(noteLimited, s.say("Every account is limited, so the session stopped. %s frees up first, at %s.",
				"모든 계정이 한도에 걸려 세션을 멈췄습니다. %s 계정이 %s에 가장 먼저 풀립니다.", soonest.ID, clock(at)))
			return nil, false, false
		}
		if key := soonest.ID + "@" + at.String(); key != resetNoted {
			resetNoted, waitedFor = key, soonest.ID
			s.notice("every account is limited; waiting for %q at %s (Ctrl+C to stop, or `baton switch <name>`)", soonest.ID, clock(at))
			s.journal.State = run.StateWaiting
			s.saveJournal()
			s.waited = true
			s.notify(noteLimited, s.say("Every account is limited. The session continues on %s at %s.",
				"모든 계정이 한도에 걸렸습니다. %s 계정이 풀리는 %s에 이어 갑니다.", soonest.ID, clock(at)))
		}
		until := at.Add(30 * time.Second)
		if s.signInWouldFix(choosable, st) != "" && time.Until(until) > 5*time.Second {
			until = time.Now().Add(5 * time.Second) // an account signed in again meanwhile goes on sooner
		}
		res := s.waitUntil(until)
		if !res.ok {
			return nil, false, false
		}
		if res.target != "" {
			if a := s.reg.Get(res.target); a != nil && s.usable(a) {
				return a, true, true
			}
			s.notice("cannot switch to %q (unknown, disabled, signed out, blocked or not allowed in this folder); still waiting", res.target)
		}
	}
}

// signInWouldFix names an account that only a new sign-in keeps from being
// used (signed out, or its login failed), this session's own first: "" when
// none. A blocked, duplicate or turned-off account needs more than that.
func (s *Supervisor) signInWouldFix(reg accounts.Registry, st ledger.State) string {
	fixable := func(a accounts.Account) bool {
		status := st.StatusOf(a.ID).Status
		return a.Enabled && !a.DisabledAsDuplicate && status != ledger.StatusBlocked &&
			(!a.LoggedIn || status == ledger.StatusNeedsLogin)
	}
	if a := reg.Get(s.acct.ID); a != nil && fixable(*a) {
		return a.ID
	}
	list := slices.Clone(reg.Accounts)
	slices.SortStableFunc(list, func(x, y accounts.Account) int {
		if x.Priority != y.Priority {
			return y.Priority - x.Priority
		}
		return strings.Compare(x.ID, y.ID)
	})
	for _, a := range list {
		if fixable(a) {
			return a.ID
		}
	}
	return ""
}

// waitForSignInOf says, once per account, that the session waits for it to be
// signed in again: in the window, and in a notification, the one thing the
// user has to do.
func (s *Supervisor) waitForSignInOf(id string) {
	s.journal.State = run.StateWaiting
	s.saveJournal()
	if s.signNoted == id {
		return
	}
	s.signNoted = id
	s.notice("%q must sign in again; the session goes on once it has (baton login %s, or the baton window; Ctrl+C to stop)", id, id)
	s.notify(noteProblem, s.say("%s must sign in again. Sign it in again in baton and the session goes on.",
		"%s 계정의 로그인이 끊겼습니다. baton에서 다시 로그인하면 세션이 이어집니다.", id))
}

// waitSignIn waits, its claude stopped, while the window signs the account in
// again, then goes on on it. A sign-in left unfinished keeps it waiting: it
// goes on whenever the account is signed in. A `baton switch` meanwhile to
// an account that can be used makes p that switch (switched: chooseNext goes
// on with it, asking in confirm mode); a stop or Ctrl+C ends the session.
func (s *Supervisor) waitSignIn(p *pending) (next *accounts.Account, ok, switched bool) {
	id := s.acct.ID
	s.journal.State = run.StateWaiting
	s.saveJournal()
	s.notice("%q is signing in again; the session goes on once it has (Ctrl+C to stop)", id)
	for {
		s.reloadRegistry()
		a := s.reg.Get(id)
		if a == nil {
			s.notice("account %q was removed", id)
			return nil, false, false
		}
		if s.usable(a) {
			s.notice("%q is signed in again; the session goes on", id)
			return a, true, false
		}
		res := s.waitUntil(time.Now().Add(time.Second))
		if !res.ok {
			return nil, false, false
		}
		if !res.requested {
			continue
		}
		target := res.target
		if target == "" {
			if best, _, _ := sched.Pick(s.choosable(), s.loadState(), time.Now(), id); best != nil {
				target = best.ID
			}
		}
		if b := s.reg.Get(target); b != nil && s.usable(b) {
			p.reason, p.target = reasonManual, b.ID
			return nil, false, true
		}
		s.notice("no account to switch to that can be used; still waiting for %q to sign in again", id)
	}
}

// prepareSwitch readies the target profile and checks nobody else is writing
// the session: if another Claude Code still has the conversation open, the
// session goes on in a copy of it instead (it never ends over that).
func (s *Supervisor) prepareSwitch(p *pending, next *accounts.Account) {
	if p.reason == reasonElsewhere {
		// Moving to a copy on the same account: no switch to record.
		if p.holder != nil && s.goOnInCopy(*p.holder) {
			s.notice("this conversation was also opened in %s, so this session goes on in a copy; the original stays there", s.placeIn(*p.holder, korean))
			s.notify(noteElsewhere, s.say(
				"This conversation was also opened in %s, so baton moved this session to a copy so neither side overwrites the other. The original stays there; the copy has everything said so far.",
				"이 대화가 %s에서도 열려서, 서로 덮어쓰지 않도록 baton 세션을 사본으로 옮겼습니다. 원래 대화는 그쪽에 그대로 있고, 사본에는 지금까지의 내용이 모두 들어 있습니다.",
				s.placeOf(*p.holder)))
		}
		return
	}
	from, session := s.acct.ID, s.session
	if next.ID != from {
		s.prepareProfile(next)
	}
	o, held := s.openAfterStop()
	copied := held && s.goOnInCopy(o)
	now := time.Now()
	if p.reason != reasonManual && p.reason != reasonSignIn && !s.declined {
		s.guard.Record(now) // a declined switch moved nothing, so it does not count
	}
	if next.ID != from {
		_ = ledger.Update(s.opt.Paths.State(), s.opt.Paths.StateLock(), func(st *ledger.State) error {
			st.LogSwitch(ledger.Switch{At: now, From: from, To: next.ID, Session: session, Reason: string(p.reason)})
			return nil
		})
		s.notice("%s -> continuing on %q", describe(p, from), next.ID)
	}
	switch {
	case copied:
		s.notice("the conversation is also open in %s, so it goes on in a copy on %q; the original stays there", s.placeIn(o, korean), next.ID)
		// News even when the user asked for the switch: where the work goes on.
		s.notify(noteSwitched, s.why(p, from)+" "+s.say(
			"The conversation is also open in %s, so it goes on in a copy on %s; the original stays there.",
			"대화가 %s에서도 열려 있어 %s 계정에서 사본으로 이어 갑니다. 원래 대화는 그쪽에 그대로 있습니다.",
			s.placeOf(o), next.ID))
	case next.ID != from && p.reason != reasonManual && !s.confirmed:
		s.notify(noteSwitched, s.why(p, from)+" "+s.say("Continuing on %s.", "%s 계정에서 이어 갑니다.", next.ID))
	case next.ID == from && s.waited:
		s.notify(noteSwitched, s.say("%s is free again; the session continues.", "%s 계정의 한도가 풀려 세션을 이어 갑니다.", next.ID))
	}
	s.acct = *next
}

// openAfterStop names another claude that still has the conversation open
// once this session's claude has stopped. It waits a few seconds for the
// registry to drop the stopped claude (it, or the child Claude Code
// relaunched itself as, can stay listed for a moment); after that only an
// entry that names the conversation counts, not one caught mid-rewrite.
func (s *Supervisor) openAfterStop() (claude.LiveSession, bool) {
	if s.session == "" {
		return claude.LiveSession{}, false
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(claude.Holders(s.holderDirs(), s.session)) > 0 && time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
	}
	others := claude.OpenElsewhere(s.holderDirs(), s.session)
	if len(others) == 0 {
		return claude.LiveSession{}, false
	}
	o := others[0]
	s.logf("the conversation is still open in pid %d (entrypoint %q, %s) after the stop", o.PID, o.Entrypoint, o.ConfigDir())
	return o, true
}

// goOnInCopy makes the next launch go on in a copy of the conversation
// (--resume <it> --fork-session, adopted like any fork once it has a file):
// the claude in o has it open, and two writers would split it. The original
// is not written again. The copy goes on in the mode this session's claude
// was in as it said itself, never in one the other side wrote. It reports
// false when there is no file to copy yet.
func (s *Supervisor) goOnInCopy(o claude.LiveSession) bool {
	src := s.currentTranscript()
	if src == "" {
		s.logf("the conversation is open in pid %d but has no file yet: nothing to copy", o.PID)
		return false
	}
	s.markForeign() // in case it came while claude was stopping
	mode := s.permissionMode(src)
	s.logf("going on in a copy of %s, in mode %q", src, mode)
	s.copyOf, s.copyMode = src, mode
	// Until the copy has a file of its own: FindTranscript must not land
	// on the original again, and a relaunch before then forks it again.
	s.forkSource = src
	if s.followFrom == "" {
		s.followFrom = s.session // the desktop app's records follow into the copy
	}
	s.transcr, s.session = "", ""
	s.setHeld(nil)
	return true
}

// errInBaton: the conversation a start would open is running in another
// baton session; that session's window was brought forward instead.
var errInBaton = errors.New("the conversation is running in another baton session")

// errDeleted: a delete of the conversation a start would open holds on at
// the launch: it went to the Recycle Bin while the run waited for an
// account, or is going there now.
var errDeleted = errors.New("the conversation was deleted while the session waited")

// errGone: the conversation a start would open is no longer where the run
// named it, nor anywhere baton looks. Something deleted or moved it (baton's
// own delete refuses while the run's journal names it, and leaves nothing
// to tell by once it is done), so which of the two is unknown.
var errGone = errors.New("the conversation file is no longer there")

// nameWhatItOpens names the conversation the first launch opens in the
// journal, before anything else: the wait for a first account can be long
// (every account limited), and a delete of the conversation meanwhile must
// wait for this run, as it does for one that runs it. A delete that began
// before is seen at the launch (firstArgs). A file that is not there now is
// left to claude, as before.
func (s *Supervisor) nameWhatItOpens() {
	if r := s.opt.Restore; r != nil {
		if r.TranscriptPath == "" || !fileExists(r.TranscriptPath) {
			return
		}
		s.opens, s.journal.Opens = r.TranscriptPath, r.TranscriptPath
	} else if a := s.opt.ClaudeArgs; a.Resumes {
		p := a.ResumeArg
		if p == "" || !strings.EqualFold(filepath.Ext(p), ".jsonl") || !fileExists(p) {
			return
		}
		s.opens = p
		if claude.HasFlag(a.FirstOnly, "--fork-session") {
			s.forkSource = p // a copy starts from it: the journal says so (ForkOf)
		} else {
			s.journal.Opens = p
		}
	}
	if s.opens != "" {
		s.saveJournal()
	}
}

// deletingWait is how long a start waits out a delete of the conversation
// it opens before it looks whether the file is still there.
var deletingWait = 10 * time.Second

// opensStill checks the conversation the run named before its wait
// (nameWhatItOpens) at the first launch. A delete holds its marker for a
// moment even when it refuses (this run's journal stops it), so the marker
// is waited out briefly; one that holds on is deleting it (errDeleted). A
// file no longer where the run named it may only have moved: removing an
// account keeps its conversations in the user's own folder. The start then
// goes on from where baton finds it now. Found nowhere, or what is left of a
// delete that stopped half way (the rest of it is the delete's to finish),
// it does not start (errGone).
func (s *Supervisor) opensStill() error {
	p := s.opens
	id := strings.ToLower(strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)))
	for end := time.Now().Add(deletingWait); run.Deleting(s.opt.Paths.Root, id) && time.Now().Before(end); {
		time.Sleep(100 * time.Millisecond)
	}
	if run.Deleting(s.opt.Paths.Root, id) {
		return errDeleted
	}
	if fileExists(p) {
		return nil
	}
	found := claude.FindTranscript(s.holderDirs(), id)
	if found == "" || run.Left(s.opt.Paths.Root, id) {
		return errGone
	}
	s.logf("%s moved to %s while the run waited", p, found)
	s.notice("the conversation moved while the session waited; it goes on from where it is now, %s", found)
	if r := s.opt.Restore; r != nil {
		r.TranscriptPath = found
	} else {
		s.opt.ClaudeArgs.ReplaceResume(found)
	}
	// The journal names it where it is now, as nameWhatItOpens did: a delete
	// of it waits for this run.
	s.opens = found
	if s.journal.Opens != "" {
		s.journal.Opens = found
	}
	if s.forkSource != "" {
		s.forkSource = found
	}
	s.saveJournal()
	return nil
}

// startHeld checks the conversation a start would open in place. When
// another Claude Code has it open, the start goes on in a copy (copyIt), and
// says so; when that is a baton session, nothing starts (errInBaton) and its
// window comes to the front. s.transcr must be set: its folder is checked.
func (s *Supervisor) startHeld(transcript, sessionID string) (copyIt bool, err error) {
	h := run.HeldBy(s.holderDirs(), s.opt.Paths.RunsDir(), sessionID, supervisorAlive)
	switch {
	case h.Run != nil:
		s.logf("%s is running in baton's run %s", transcript, h.Run.RunID)
		if h.Run.ConsoleWindow != 0 && winui.FocusShown(uintptr(h.Run.ConsoleWindow)) == nil {
			s.notice("This conversation is already running in baton; its window is in front now.")
		} else {
			s.notice("This conversation is already running in baton (session %s).", h.Run.RunID)
		}
		return false, errInBaton
	case len(h.Holders) > 0:
		o := h.Holders[0]
		for _, x := range h.Holders {
			if strings.EqualFold(x.SessionID, sessionID) {
				o = x // one that names it says best where it is open
				break
			}
		}
		s.logf("%s is open in pid %d (entrypoint %q, %s): going on in a copy", transcript, o.PID, o.Entrypoint, o.ConfigDir())
		s.notice("It is open in %s, so it continues in a copy: everything said so far, going on separately from the original.", s.placeIn(o, korean))
		return true, nil
	}
	return false, nil
}

// prepareProfile lets an unattended relaunch start without first-run
// dialogs: onboarding is marked done, and folder trust is carried over only
// if the user already trusted this folder on one of their accounts.
func (s *Supervisor) prepareProfile(next *accounts.Account) {
	trustedSomewhere := s.trustedByUser()
	for _, a := range s.reg.Accounts {
		if claude.IsTrusted(a.ProfileDir, s.opt.Cwd) {
			trustedSomewhere = true
			break
		}
	}
	if claude.BusyProfile(next.ProfileDir) {
		// Another claude runs on it: only the folder trust may be written.
		if claude.IsTrusted(next.ProfileDir, s.opt.Cwd) {
			return
		}
		if trustedSomewhere {
			_, err := claude.TrustFolder(next.ProfileDir, s.opt.Cwd)
			if err == nil {
				s.logf("trusted the folder on %s (in use elsewhere)", next.ID)
				return
			}
			s.logf("trust on %s: %v", next.ID, err)
		}
		s.notice("claude may ask whether you trust this folder on %q; choose \"Yes, I trust this folder\" to continue", next.ID)
		return
	}
	res, err := claude.SeedProfile(next.ProfileDir, s.opt.Cwd, true, trustedSomewhere)
	switch {
	case err != nil:
		s.logf("seed %s: %v", next.ID, err)
	case res.Trust || res.Onboarding:
		s.logf("seeded %s onboarding=%v trust=%v", next.ID, res.Onboarding, res.Trust)
	}
	if !trustedSomewhere && !claude.IsTrusted(next.ProfileDir, s.opt.Cwd) {
		s.notice("claude may ask whether you trust this folder on %q; choose \"Yes, I trust this folder\" to continue", next.ID)
	}
}

// copyTrustForFirstLaunch carries folder trust the user already gave on one of
// their accounts over to the account the session starts on. Without it the
// trust dialog appears before any hook can run. Onboarding screens are left
// alone here: the user is present for the first launch.
func (s *Supervisor) copyTrustForFirstLaunch() {
	if claude.IsTrusted(s.acct.ProfileDir, s.opt.Cwd) {
		return
	}
	// The profile may be in use by another claude: trust alone is safe to add.
	from := ""
	if s.trustedByUser() {
		from = "your own Claude Code setup"
	}
	for _, a := range s.reg.Accounts {
		if from == "" && a.ID != s.acct.ID && claude.IsTrusted(a.ProfileDir, s.opt.Cwd) {
			from = a.ID
		}
	}
	if from == "" {
		return
	}
	if _, err := claude.TrustFolder(s.acct.ProfileDir, s.opt.Cwd); err != nil {
		s.logf("copy trust to %s: %v", s.acct.ID, err)
		s.notice("claude may ask whether you trust this folder on %q; choose \"Yes, I trust this folder\" to continue", s.acct.ID)
	} else {
		s.logf("copied folder trust from %s to %s", from, s.acct.ID)
	}
}

// trustedByUser reports that the user already trusted this folder in their
// own Claude Code (the desktop app's Code tab uses the same setup).
func (s *Supervisor) trustedByUser() bool {
	h := share.UserHome(s.opt.Paths.ProfilesDir())
	return h != "" && claude.IsTrusted(claude.UserClaudeJSONDir(h), s.opt.Cwd)
}

// confirm asks a [Y/n] question in baton's window. stop reports Ctrl+C, which
// stops baton as it does during a wait.
func (s *Supervisor) confirm(question string) (yes, stop bool) {
	if !winproc.StdinIsConsole() {
		return true, false
	}
	// Only a deliberate answer counts: drop keys typed earlier (an Enter
	// pressed during an hours-long wait must not answer this).
	s.console.FlushInput()
	if n := s.in.Buffered(); n > 0 {
		_, _ = s.in.Discard(n)
	}
	// The window may be in the background: ring and mark the title.
	winui.SetConsoleTitle(s.title(tr("[answer needed] ")))
	fmt.Fprint(s.opt.Out, "\a")
	fmt.Fprint(s.opt.Out, "baton: "+question)
	line, err := s.in.ReadString('\n')
	winui.SetConsoleTitle(s.title(""))
	if err != nil {
		// Ctrl+C ends the console read with nothing; its signal follows.
		select {
		case <-s.signals:
			return false, true
		case <-time.After(500 * time.Millisecond):
			return false, false
		}
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "" || ans == "y" || ans == "yes", false
}

type waitResult struct {
	ok        bool   // false: the user stopped baton (Ctrl+C)
	requested bool   // a `baton switch` request ended the wait
	target    string // the account it named ("" if untargeted)
}

// waitUntil sleeps until t. Ctrl+C aborts; a `baton switch` request ends the
// wait early (with its target, if it named one).
func (s *Supervisor) waitUntil(t time.Time) waitResult {
	timer := time.NewTimer(time.Until(t))
	defer timer.Stop()
	poll := time.NewTicker(250 * time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case <-timer.C:
			return waitResult{ok: true}
		case <-s.signals:
			s.notice("stopped while waiting")
			s.userEnded = true
			return waitResult{}
		case <-poll.C:
			if run.TakeStop(s.runDir) {
				s.notice("session ended as requested")
				s.userEnded = true
				return waitResult{}
			}
			if req := s.takeSwitch(); req != nil {
				return waitResult{ok: true, requested: true, target: req.Target}
			}
		}
	}
}

func (s *Supervisor) printResumeHint() {
	for _, id := range s.blocked {
		s.notice("%q was marked blocked (on hold, billing problem or revoked login); "+
			"baton will not use it until you fix that and run: baton enable %s", id, id)
	}
	s.blocked = nil
	t := s.currentTranscript()
	if t == "" {
		t = s.copyOf // it was to go on in a copy of this, which never started
	}
	if t != "" {
		fmt.Fprintf(s.opt.Out, "baton: "+tr("continue later with:  baton run -- --resume \"%s\"")+"\n", t)
	}
}

// ---- helpers ---------------------------------------------------------------

// title names the session window: folder and account.
func (s *Supervisor) title(prefix string) string {
	return prefix + "baton · " + filepath.Base(s.opt.Cwd) + " · " + s.acct.ID
}

// strictness orders switch modes; a running session only ever gets stricter.
var strictness = map[string]int{config.ModeAuto: 0, config.ModeConfirm: 1, config.ModeOff: 2}

// reloadConfig picks up `baton config` changes made while this run is going.
// The switch mode can only become stricter mid-run (auto -> confirm -> off):
// otherwise anything running inside the session could quietly turn the
// user's confirm mode back to auto. Loosening takes effect on the next run.
func (s *Supervisor) reloadConfig() {
	cfg, err := config.Load(s.opt.Paths.Config())
	if err != nil {
		s.logf("config: %v", err)
		return
	}
	if cur := s.opt.Config.SwitchMode; cfg.SwitchMode == "" || strictness[cfg.SwitchMode] < strictness[cur] {
		cfg.SwitchMode, cfg.RiskAcknowledged = cur, s.opt.Config.RiskAcknowledged
	}
	s.opt.Config = cfg
	if next := cfg.RuleFor(s.opt.Cwd); !sameRule(next, s.rule) && config.Stricter(next, s.rule) {
		s.logf("folder rule now %+v", next)
		s.rule = next
	}
	s.guard.Cooldown = time.Duration(cfg.CooldownSeconds) * time.Second
	s.guard.MaxPerHour = cfg.MaxSwitchesPerHour
}

func sameRule(a, b *config.FolderRule) bool {
	return a == nil && b == nil || a != nil && b != nil && slices.Equal(a.Accounts, b.Accounts)
}

// holderDirs are the config folders whose session registries can show a
// claude writing this session: every account, the folder that holds the
// transcript (it may be the user's normal ~/.claude) and the normal setup.
func (s *Supervisor) holderDirs() []string {
	dirs := s.profileDirs()
	if s.transcr != "" {
		if proj := filepath.Dir(filepath.Dir(s.transcr)); strings.EqualFold(filepath.Base(proj), "projects") {
			dirs = append(dirs, filepath.Dir(proj))
		}
	}
	if h := share.UserHome(s.opt.Paths.ProfilesDir()); h != "" {
		dirs = append(dirs, h)
	}
	return dirs
}

func (s *Supervisor) reloadRegistry() {
	if reg, err := accounts.Load(s.opt.Paths.Accounts()); err == nil {
		s.reg = reg // pick up enable/disable/login/add done meanwhile
		if a := reg.Get(s.acct.ID); a != nil {
			s.acct = *a
		}
	}
}

// loadState is the shared ledger with this run's own, newer marks on top. If
// state.json cannot be read, the last good copy stands in: an empty ledger
// would make limited and blocked accounts look fine.
func (s *Supervisor) loadState() ledger.State {
	st, err := ledger.Load(s.opt.Paths.State())
	if err != nil {
		s.logf("ledger: %v", err)
		if s.lastState != nil {
			st = s.lastState.Clone()
		}
	} else {
		c := st.Clone()
		s.lastState = &c
	}
	for id, m := range s.marks {
		if cur := st.StatusOf(id); cur.LimitedAt.Before(m.LimitedAt) {
			*st.Account(id) = m
		}
	}
	return st
}

func (s *Supervisor) profileDirs() []string {
	dirs := make([]string, 0, len(s.reg.Accounts))
	for _, a := range s.reg.Accounts {
		dirs = append(dirs, a.ProfileDir)
	}
	return dirs
}

// pruneRuns deletes run folders older than maxAge whose supervisor is gone.
func pruneRuns(runsDir string, maxAge time.Duration) {
	entries, _ := os.ReadDir(runsDir)
	for _, e := range entries {
		dir := filepath.Join(runsDir, e.Name())
		fi, err := e.Info()
		if err != nil || !e.IsDir() || time.Since(fi.ModTime()) < maxAge {
			continue
		}
		if j, err := run.LoadJournal(dir); err == nil && j.State != run.StateDone {
			if created := winproc.ProcessCreated(j.SupervisorPID); !created.IsZero() &&
				created.Sub(j.SupervisorCreated).Abs() < time.Second {
				continue // still supervising
			}
		}
		_ = fsx.RemoveTreeSafe(dir)
	}
}

func describe(p *pending, account string) string {
	switch p.reason {
	case reasonLimit:
		if !p.reset.IsZero() {
			return fmt.Sprintf(tr("usage limit on %q (resets %s)"), account, clock(p.reset))
		}
		return fmt.Sprintf(tr("usage limit on %q"), account)
	case reasonAuth:
		return fmt.Sprintf(tr("login failed on %q (fix with: baton login %s)"), account, account)
	default:
		return fmt.Sprintf(tr("switch requested from %q"), account)
	}
}

func clock(t time.Time) string {
	t = t.Local()
	if time.Until(t) > 20*time.Hour {
		return t.Format("Jan 2 15:04")
	}
	return t.Format("15:04")
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

func orUnknown(s string) string {
	if s == "" {
		return "no details"
	}
	return truncate(s, 120)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
