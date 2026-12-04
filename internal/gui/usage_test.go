package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"baton/internal/accounts"
	"baton/internal/usage"
)

// The window asks Claude Code for accounts' plan usage between sessions:
// when the Accounts tab shows (only accounts whose numbers are old, a
// signed-in subscription, never twice within a minute), and after a reply
// of the user's own Claude Code ended (the baton accounts that are its
// Claude account, whatever their numbers). The state says which account is
// being asked for.
func TestUsageChecks(t *testing.T) {
	const (
		acctW = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		acctF = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		org   = "a0000000-0000-4000-8000-00000000000a"
	)
	r := newRig(t)
	prof := func(id string) string { return filepath.Join(r.paths.Root, "profiles", id) }
	reg := accounts.Registry{Accounts: []accounts.Account{
		{ID: "work", ProfileDir: prof("work"), Enabled: true, LoggedIn: true, AuthMethod: "claude.ai", AccountUUID: acctW, OrgID: org},
		{ID: "fresh", ProfileDir: prof("fresh"), Enabled: true, LoggedIn: true, AuthMethod: "claude.ai", AccountUUID: acctF, OrgID: org},
		{ID: "key", ProfileDir: prof("key"), Enabled: true, LoggedIn: true, AuthMethod: "api_key"},
		{ID: "out", ProfileDir: prof("out"), Enabled: true, AuthMethod: "claude.ai"},
	}}
	if err := accounts.Save(r.paths.Accounts(), reg); err != nil {
		t.Fatal(err)
	}
	if err := usage.Save(r.paths.UsageDir(), "fresh", usage.Usage{SevenDay: &usage.Window{Used: 5, ResetsAt: time.Now().Add(time.Hour)}, Updated: time.Now()}); err != nil {
		t.Fatal(err)
	}
	r.srv.mu.Lock()
	r.srv.claude, r.srv.claudeAt = ClaudeInfo{Found: true, Path: `C:\stand-in\claude.exe`, Version: "2.1.331"}, time.Now()
	r.srv.mu.Unlock()
	var mu sync.Mutex
	var asked []string
	release := make(chan struct{})
	r.srv.opt.AskUsage = func(exe, profileDir, dir, account string) (usage.Usage, error) {
		<-release
		mu.Lock()
		asked = append(asked, account)
		mu.Unlock()
		if exe != `C:\stand-in\claude.exe` || profileDir != prof(account) || dir != r.paths.UsageDir() {
			t.Errorf("asked with %q %q %q", exe, profileDir, dir)
		}
		u := usage.Usage{FiveHour: &usage.Window{Used: 34, ResetsAt: time.Now().Add(time.Hour)}, Updated: time.Now()}
		return u, usage.Save(dir, account, u)
	}
	got := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
	r.login()
	t.Cleanup(r.srv.waitBackground)

	code, body := r.do("POST", "/api/usage/refresh", `{}`, nil)
	if code != 200 || body == "" {
		t.Fatalf("refresh: %d %s", code, body)
	}
	read := func() map[string]bool {
		var st struct { // a new one each time: a false usage_checking is left out
			Accounts []struct {
				ID            string       `json:"id"`
				Usage         *usage.Usage `json:"usage"`
				UsageChecking bool         `json:"usage_checking"`
			} `json:"accounts"`
		}
		_, body := r.do("GET", "/api/state", "", nil)
		if err := json.Unmarshal([]byte(body), &st); err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, a := range st.Accounts {
			out[a.ID] = a.UsageChecking
		}
		return out
	}
	if checking := read(); !checking["work"] || checking["fresh"] || checking["key"] || checking["out"] {
		t.Fatalf("checking while asked: %v", checking)
	}
	close(release)
	r.srv.waitBackground()
	if a := got(); !slices.Equal(a, []string{"work"}) {
		t.Fatalf("asked %v, want only work (fresh is new, key no subscription, out signed out)", a)
	}
	if checking := read(); checking["work"] {
		t.Fatalf("still checking: %v", checking)
	}
	// Shown again soon: nothing is old, nothing asked twice.
	r.do("POST", "/api/usage/refresh", `{}`, nil)
	r.srv.waitBackground()
	if a := got(); len(a) != 1 {
		t.Fatalf("asked again: %v", a)
	}

	// A reply of the user's own Claude Code ends: its Claude account's baton
	// accounts are asked for, though their numbers are new.
	usageAfterTurn = 0
	t.Cleanup(func() { usageAfterTurn = 3 * time.Second })
	home := filepath.Join(r.paths.Root, "userclaude")
	writeJSON := func(p string, v any) {
		b, _ := json.Marshal(v)
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON(filepath.Join(home, ".claude.json"), map[string]any{"oauthAccount": map[string]any{"accountUuid": acctF, "organizationUuid": org}})
	entry := filepath.Join(home, "sessions", strconv.Itoa(os.Getpid())+".json")
	session := func(status string) {
		writeJSON(entry, map[string]any{"pid": os.Getpid(), "sessionId": "own-1", "entrypoint": "claude-desktop", "status": status})
	}
	session("busy")
	r.srv.watchTurns() // the first look
	session("waiting") // asks the user something: still its turn
	r.srv.watchTurns()
	r.srv.waitBackground()
	if a := got(); len(a) != 1 {
		t.Fatalf("asked before the reply ended: %v", a)
	}
	session("busy")
	r.srv.watchTurns()
	session("idle")
	r.srv.watchTurns()
	r.srv.waitBackground()
	if a := got(); !slices.Equal(a, []string{"work", "fresh"}) {
		t.Fatalf("after the reply: asked %v", a)
	}

	// A session that says nothing of what it is doing (an older Claude Code
	// does not, for the desktop app's sessions): its reply ended once its
	// conversation file stopped growing.
	usageQuiet = 0
	t.Cleanup(func() { usageQuiet = 5 * time.Second })
	r.srv.mu.Lock()
	delete(r.srv.asks.asked, "fresh") // asked a moment ago
	r.srv.mu.Unlock()
	const quiet = "0ld00000-0000-4000-8000-000000000001"
	writeJSON(filepath.Join(home, "sessions", strconv.Itoa(os.Getpid()+1)+".json"),
		map[string]any{"pid": os.Getpid() + 1, "sessionId": quiet, "entrypoint": "claude-desktop"})
	transcript := filepath.Join(home, "projects", "C--proj", quiet+".jsonl")
	if err := os.MkdirAll(filepath.Dir(transcript), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(transcript, []byte(`{"type":"user"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.srv.watchTurns() // seen for the first time: not grown
	r.srv.waitBackground()
	if a := got(); len(a) != 2 {
		t.Fatalf("asked for a file seen for the first time: %v", a)
	}
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(transcript, []byte(`{"type":"user"}`+"\n"+`{"type":"assistant"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.srv.watchTurns() // it grows: a reply
	r.srv.watchTurns() // quiet since
	r.srv.waitBackground()
	if a := got(); !slices.Equal(a, []string{"work", "fresh", "fresh"}) {
		t.Fatalf("after a quiet file: asked %v", a)
	}
}

// An answer without the usage (Anthropic did not give it: an organization
// whose plan has ended) counts as a check: the account is not asked again
// for usageStale, not every minute, and the state says when.
func TestUsageNotGotIsNotAskedEveryMinute(t *testing.T) {
	r := newRig(t)
	reg := accounts.Registry{Accounts: []accounts.Account{{ID: "team", ProfileDir: filepath.Join(r.paths.Root, "profiles", "team"),
		Enabled: true, LoggedIn: true, AuthMethod: "claude.ai", AccountUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		OrgID: "a0000000-0000-4000-8000-00000000000a"}}}
	if err := accounts.Save(r.paths.Accounts(), reg); err != nil {
		t.Fatal(err)
	}
	r.srv.mu.Lock()
	r.srv.claude, r.srv.claudeAt = ClaudeInfo{Found: true, Path: `C:\stand-in\claude.exe`, Version: "2.1.334"}, time.Now()
	r.srv.mu.Unlock()
	var mu sync.Mutex
	asked := 0
	r.srv.opt.AskUsage = func(exe, profileDir, dir, account string) (usage.Usage, error) {
		mu.Lock()
		asked++
		mu.Unlock()
		if err := usage.SaveUnread(dir, account, time.Now()); err != nil {
			t.Error(err)
		}
		return usage.Usage{}, usage.ErrUnread
	}
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return asked
	}
	r.login()
	t.Cleanup(r.srv.waitBackground)
	refresh := func() {
		r.srv.mu.Lock()
		r.srv.asks.asked = nil // as if a minute (usageGap) went by
		r.srv.mu.Unlock()
		r.do("POST", "/api/usage/refresh", `{}`, nil)
		r.srv.waitBackground()
	}
	refresh()
	refresh()
	if n := count(); n != 1 {
		t.Fatalf("asked %d times, want once within usageStale", n)
	}
	var st struct {
		Accounts []struct {
			Usage *usage.Usage `json:"usage"`
		} `json:"accounts"`
	}
	_, body := r.do("GET", "/api/state", "", nil)
	if err := json.Unmarshal([]byte(body), &st); err != nil || len(st.Accounts) != 1 {
		t.Fatalf("state: %v %s", err, body)
	}
	if u := st.Accounts[0].Usage; u == nil || u.Reported() || u.Unread.IsZero() || time.Since(u.Unread) > time.Minute {
		t.Fatalf("usage in the state: %+v", u)
	}
	if err := usage.SaveUnread(r.paths.UsageDir(), "team", time.Now().Add(-usageStale-time.Second)); err != nil {
		t.Fatal(err)
	}
	refresh()
	if n := count(); n != 2 {
		t.Fatalf("asked %d times, want again after usageStale", n)
	}
}
