package gui

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"baton/internal/accounts"
	"baton/internal/ledger"
	"baton/internal/run"
	"baton/internal/winproc"
)

// busyAccount adds account id with the given ledger status and a Claude Code
// running on its profile (this test process); it returns the session file.
func (r *rig) busyAccount(id, status string) string {
	r.t.Helper()
	prof := filepath.Join(r.paths.ProfilesDir(), id)
	if _, err := accounts.Update(r.paths.Accounts(), r.paths.AccountsLock(), func(reg *accounts.Registry) error {
		return reg.Add(accounts.Account{ID: id, ProfileDir: prof, Enabled: true, LoggedIn: true})
	}); err != nil {
		r.t.Fatal(err)
	}
	if err := ledger.Update(r.paths.State(), r.paths.StateLock(), func(st *ledger.State) error {
		st.Account(id).Status = status
		return nil
	}); err != nil {
		r.t.Fatal(err)
	}
	pid := os.Getpid()
	f := filepath.Join(prof, "sessions", strconv.Itoa(pid)+".json")
	_ = os.MkdirAll(filepath.Dir(f), 0o700)
	if err := os.WriteFile(f, []byte(`{"pid":`+strconv.Itoa(pid)+`,"sessionId":"s1","startedAt":`+
		strconv.FormatInt(winproc.ProcessCreated(pid).UnixMilli(), 10)+`}`), 0o600); err != nil {
		r.t.Fatal(err)
	}
	return f
}

func (r *rig) account(id string) accountView {
	r.t.Helper()
	var st stateView
	_, body := r.do("GET", "/api/state", "", nil)
	if err := json.Unmarshal([]byte(body), &st); err != nil {
		r.t.Fatal(err)
	}
	for _, a := range st.Accounts {
		if a.ID == id {
			return a
		}
	}
	r.t.Fatalf("no account %q", id)
	return accountView{}
}

func (r *rig) consoles() [][]string {
	r.spawn.mu.Lock()
	defer r.spawn.mu.Unlock()
	return slices.Clone(r.spawn.console)
}

// Signing in again an account a baton session runs on: the window never
// refuses. The session is asked to make way, and the sign-in opens by
// itself once nothing uses the account; the user is told nothing meanwhile.
func TestSignInAgainMakesWay(t *testing.T) {
	r := newRig(t)
	r.login()
	sess := r.busyAccount("x", ledger.StatusNeedsLogin)
	id := "20261207-101500-abc123"
	dir := r.paths.Run(id)
	_ = os.MkdirAll(dir, 0o700)
	pid := os.Getpid()
	if err := run.SaveJournal(dir, run.Journal{RunID: id, SupervisorPID: pid, SupervisorCreated: winproc.ProcessCreated(pid),
		State: run.StateRunning, Account: "x", Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if code, body := r.do("POST", "/api/accounts/login", `{"name":"x"}`, nil); code != http.StatusAccepted {
		t.Fatalf("login: %d %s", code, body)
	}
	if got := run.TakeSignIn(dir); got != "x" {
		t.Fatalf("the session was not asked to make way: %q", got)
	}
	if a := r.account("x"); !a.SigningIn || a.SignInHeld {
		t.Fatalf("while it makes way: signing_in=%v held=%v", a.SigningIn, a.SignInHeld)
	}
	if code, body := r.do("POST", "/api/accounts/login", `{"name":"x"}`, nil); code != http.StatusConflict || !strings.Contains(body, "signin_open") {
		t.Fatalf("second sign-in: %d %s", code, body)
	}
	time.Sleep(700 * time.Millisecond)
	if c := r.consoles(); len(c) != 0 {
		t.Fatalf("opened under a running claude: %q", c)
	}
	_ = os.Remove(sess) // the session's claude stopped
	for i := 0; i < 50 && len(r.consoles()) == 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	c := r.consoles()
	if len(c) != 1 || !slices.Equal(c[0][:3], []string{"login", "x", "--result-file"}) {
		t.Fatalf("consoles: %q", c)
	}
}

// What runs on the account is no session of baton's: the account says the
// one thing to do (close it), and the sign-in still opens by itself after.
func TestSignInAgainHeldByAnotherClaude(t *testing.T) {
	r := newRig(t)
	r.login()
	sess := r.busyAccount("y", ledger.StatusNeedsLogin)
	if code, body := r.do("POST", "/api/accounts/login", `{"name":"y"}`, nil); code != http.StatusAccepted {
		t.Fatalf("login: %d %s", code, body)
	}
	if a := r.account("y"); !a.SigningIn || !a.SignInHeld {
		t.Fatalf("signing_in=%v held=%v", a.SigningIn, a.SignInHeld)
	}
	_ = os.Remove(sess)
	for i := 0; i < 50 && len(r.consoles()) == 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if c := r.consoles(); len(c) != 1 {
		t.Fatalf("consoles: %q", c)
	}
}

// An account that works is never stopped for a sign-in.
func TestSignInAgainOfAWorkingAccountInUse(t *testing.T) {
	r := newRig(t)
	r.login()
	r.busyAccount("z", ledger.StatusOK)
	if code, body := r.do("POST", "/api/accounts/login", `{"name":"z"}`, nil); code != http.StatusConflict || !strings.Contains(body, "in_use") {
		t.Fatalf("login: %d %s", code, body)
	}
	if a := r.account("z"); a.SigningIn {
		t.Fatal("signing in")
	}
}
