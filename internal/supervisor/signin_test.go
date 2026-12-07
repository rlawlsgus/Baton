package supervisor

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/accounts"
	"baton/internal/config"
	"baton/internal/ledger"
	"baton/internal/run"
)

// signInRig is a session on account a (b is the other one) whose registry
// is saved, so the supervisor's reloads see it; edit changes it first.
func signInRig(t *testing.T, edit func(r *accounts.Registry)) (*Supervisor, *bytes.Buffer) {
	t.Helper()
	s := newTest(t)
	out := &bytes.Buffer{}
	s.opt.Out = out
	setExhausted(t, s, config.ExhaustedWait)
	if _, err := accounts.Update(s.opt.Paths.Accounts(), s.opt.Paths.AccountsLock(), func(r *accounts.Registry) error {
		r.Accounts = append([]accounts.Account{}, s.reg.Accounts...)
		if edit != nil {
			edit(r)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.reloadRegistry()
	return s, out
}

func setStatus(t *testing.T, s *Supervisor, id, status string, retry time.Time) {
	t.Helper()
	if err := ledger.Update(s.opt.Paths.State(), s.opt.Paths.StateLock(), func(st *ledger.State) error {
		a := st.Account(id)
		a.Status, a.RetryAt, a.LimitedAt = status, retry, time.Now()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

type chosen struct {
	acct *accounts.Account
	ok   bool
}

func chooseAsync(s *Supervisor, p *pending) chan chosen {
	done := make(chan chosen, 1)
	go func() {
		a, ok := s.chooseNext(p)
		done <- chosen{a, ok}
	}()
	return done
}

// stillWaiting fails if chooseNext has returned; the journal says waiting.
func stillWaiting(t *testing.T, s *Supervisor, done chan chosen) {
	t.Helper()
	select {
	case r := <-done:
		t.Fatalf("went on without a sign-in: %+v", r)
	default:
	}
	if j, err := run.LoadJournal(s.runDir); err != nil || j.State != run.StateWaiting {
		t.Fatalf("journal state = %q (%v), want waiting", j.State, err)
	}
}

func wantAccount(t *testing.T, done chan chosen, id string, within time.Duration) {
	t.Helper()
	select {
	case r := <-done:
		if !r.ok || r.acct == nil || r.acct.ID != id {
			t.Fatalf("chooseNext = %+v, want %q", r, id)
		}
	case <-time.After(within):
		t.Fatalf("still waiting; want it to go on on %q", id)
	}
}

// A request from the window to make way for a sign-in is honored only while
// the account cannot be used, for this session's account only.
func TestTakeSignIn(t *testing.T) {
	s, _ := signInRig(t, nil)
	for _, c := range []struct {
		target, status string
		want           bool
	}{
		{"A", ledger.StatusOK, false}, // already usable: nothing to make way for
		{"b", ledger.StatusNeedsLogin, false},
		{"A", ledger.StatusNeedsLogin, true},
		{"a", ledger.StatusBlocked, true},
	} {
		setStatus(t, s, "a", c.status, time.Time{})
		if err := run.RequestSignIn(s.runDir, c.target); err != nil {
			t.Fatal(err)
		}
		if got := s.takeSignIn(); got != c.want {
			t.Errorf("%s with a %s: %v, want %v", c.target, c.status, got, c.want)
		}
		if run.TakeSignIn(s.runDir) != "" {
			t.Errorf("%s with a %s: the request was left behind", c.target, c.status)
		}
	}
	if s.takeSignIn() {
		t.Error("no request taken as one")
	}
}

// After making way for a sign-in, the session waits (no question in confirm
// mode, no notification: the user is signing in) and goes on on the same
// account once the sign-in is done.
func TestMakingWayForASignInGoesOnAfterIt(t *testing.T) {
	s, out := signInRig(t, nil)
	s.opt.Config.SwitchMode = config.ModeConfirm
	setStatus(t, s, "a", ledger.StatusNeedsLogin, time.Time{})
	mark := notes()
	p := &pending{reason: reasonSignIn}
	done := chooseAsync(s, p)
	time.Sleep(1500 * time.Millisecond)
	stillWaiting(t, s, done)
	setStatus(t, s, "a", ledger.StatusOK, time.Time{})
	wantAccount(t, done, "a", 5*time.Second)
	if n := notesSince(mark); n != "" {
		t.Errorf("notified: %s", n)
	}
	if !strings.Contains(out.String(), "signed in again") {
		t.Errorf("out: %s", out.String())
	}
	s.contOwed = true
	if args, ok := s.withPrompt(nil, p); !ok || !slices.Equal(args, []string{s.opt.Config.ContinuePrompt}) {
		t.Errorf("owed continue prompt: %q %v", args, ok)
	}
	s.contOwed = false
	if args, ok := s.withPrompt(nil, p); ok {
		t.Errorf("nothing owed, yet: %q", args)
	}
}

// A `baton switch` while it waits for the sign-in moves the session there.
func TestSwitchWhileWaitingForASignIn(t *testing.T) {
	s, _ := signInRig(t, nil)
	setStatus(t, s, "a", ledger.StatusNeedsLogin, time.Time{})
	p := &pending{reason: reasonSignIn}
	done := chooseAsync(s, p)
	time.Sleep(700 * time.Millisecond)
	if err := run.RequestSwitch(s.runDir, run.SwitchRequest{Target: "b", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	wantAccount(t, done, "b", 5*time.Second)
	if p.reason != reasonManual {
		t.Errorf("reason = %q, want a manual switch", p.reason)
	}
}

// A failed login with no other account to go to: the session waits for the
// account to be signed in again, says so once (window and notification),
// and goes on by itself once it is.
func TestOnlyASignInStandsInTheWay(t *testing.T) {
	s, out := signInRig(t, func(r *accounts.Registry) { r.Get("b").Enabled = false })
	setStatus(t, s, "a", ledger.StatusNeedsLogin, time.Time{})
	mark := notes()
	done := chooseAsync(s, &pending{reason: reasonAuth})
	time.Sleep(2500 * time.Millisecond)
	stillWaiting(t, s, done)
	n := notesSince(mark)
	if strings.Count(n, "\n") != 1 || !strings.Contains(n, "problem") {
		t.Fatalf("want one notification, got: %s", n)
	}
	setStatus(t, s, "a", ledger.StatusOK, time.Time{})
	wantAccount(t, done, "a", 5*time.Second)
	if c := strings.Count(out.String(), "must sign in again"); c != 1 {
		t.Errorf("said %d times: %s", c, out.String())
	}
}

// Waiting for another account's reset, a sign-in of this one meanwhile
// makes the session go on right away, not at the reset; the wait is told
// of once.
func TestASignInBeatsTheReset(t *testing.T) {
	s, out := signInRig(t, nil)
	setStatus(t, s, "a", ledger.StatusNeedsLogin, time.Time{})
	setStatus(t, s, "b", ledger.StatusExhausted, time.Now().Add(2*time.Hour))
	done := chooseAsync(s, &pending{reason: reasonAuth})
	time.Sleep(1 * time.Second)
	stillWaiting(t, s, done)
	setStatus(t, s, "a", ledger.StatusOK, time.Time{})
	wantAccount(t, done, "a", 8*time.Second)
	if c := strings.Count(out.String(), "every account is limited"); c != 1 {
		t.Errorf("told %d times: %s", c, out.String())
	}
	if s.waited {
		t.Error("would notify that a's limit reset")
	}
}

// With on_exhausted=stop the session still ends when no account can be used.
func TestSignInWaitHonorsStop(t *testing.T) {
	s, out := signInRig(t, func(r *accounts.Registry) { r.Get("b").Enabled = false })
	setExhausted(t, s, config.ExhaustedStop)
	setStatus(t, s, "a", ledger.StatusNeedsLogin, time.Time{})
	done := chooseAsync(s, &pending{reason: reasonAuth})
	select {
	case r := <-done:
		if r.ok {
			t.Fatalf("chooseNext = %+v", r)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("waited although on_exhausted is stop")
	}
	if !strings.Contains(out.String(), "no usable account") {
		t.Errorf("out: %s", out.String())
	}
}
