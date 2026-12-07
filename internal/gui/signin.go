package gui

import (
	"strings"
	"time"

	"baton/internal/accounts"
	"baton/internal/claude"
	"baton/internal/ledger"
	"baton/internal/run"
)

// Signing an account in again while Claude Code runs on it. A sign-in under a
// running claude would swap its login mid-session (and the claude may write
// its old one back), so `baton login` refuses then. The window does not ask
// the user to sort that out: baton's own sessions on the account make way
// (they stop after their turn, wait, and go on on it by themselves once it is
// signed in again: supervisor's reasonSignIn), and the sign-in opens as soon
// as nothing uses the account. Only a Claude Code baton did not start has to
// be closed by the user, and the account says so.

// signPrepMax is how long the window waits for the account to be free before
// it gives up on opening the sign-in (the button is back; the sessions that
// made way keep waiting for a sign-in).
const signPrepMax = 10 * time.Minute

// signPrepHeld is how long baton's own sessions get to make way (the turn
// they are in: up to a minute, then the stop) before what still runs on the
// account counts as something the user has to close.
const signPrepHeld = 90 * time.Second

// signPrep is a sign-in waiting to open.
type signPrep struct {
	since time.Time
	held  bool // what still runs on the account is no session of baton's
}

// needsSignIn: only a new sign-in brings the account back (the window offers
// one then); an account that works is never stopped for one.
func needsSignIn(a accounts.Account, st ledger.AccountState) bool {
	return !a.LoggedIn || a.DisabledAsDuplicate || st.Status == ledger.StatusNeedsLogin || st.Status == ledger.StatusBlocked
}

// signInWhenFree asks baton's sessions on the account to make way, then
// opens the sign-in (console job args, writing resultFile) once no Claude
// Code uses its profile.
func (s *Server) signInWhenFree(name, profile string, args []string, resultFile string) {
	p := &signPrep{since: time.Now()}
	s.mu.Lock()
	if s.signPreps == nil {
		s.signPreps = map[string]*signPrep{}
	}
	s.signPreps[name] = p
	s.mu.Unlock()
	ours := false
	for _, j := range run.Active(s.opt.Paths.RunsDir(), supervisorAlive) {
		if !strings.EqualFold(j.Account, name) || j.State == run.StateWaiting || j.State == run.StateAsking {
			continue // another account's, or its claude is stopped
		}
		if err := run.RequestSignIn(s.opt.Paths.Run(j.RunID), name); err != nil {
			s.logf("sign-in of %s: asking session %s to make way: %v", name, j.RunID, err)
			continue
		}
		ours = true
	}
	if !ours {
		s.mu.Lock()
		p.held = true
		s.mu.Unlock()
	}
	go func() {
		tick := time.NewTicker(500 * time.Millisecond)
		defer tick.Stop()
		for range tick.C {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return
			}
			if !claude.BusyProfile(profile) {
				err := s.consoleJob("login", name, s.opt.Paths.Root, args, resultFile)
				s.mu.Lock()
				delete(s.signPreps, name) // after the job is listed: it signs in from here
				s.mu.Unlock()
				if err != nil {
					s.logf("sign-in of %s: %v", name, err)
				}
				return
			}
			waited := time.Since(p.since)
			if waited > signPrepMax {
				s.mu.Lock()
				delete(s.signPreps, name)
				s.mu.Unlock()
				s.logf("sign-in of %s: Claude Code still uses the account after %s; not opening it", name, signPrepMax)
				return
			}
			if waited > signPrepHeld {
				s.mu.Lock()
				p.held = true
				s.mu.Unlock()
			}
		}
	}()
}
