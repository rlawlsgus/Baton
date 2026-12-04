package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"baton/internal/accounts"
	"baton/internal/usage"
)

// The Accounts tab, by internal/desktop's rules for organizations: a baton
// account's usage is its place's newest report, the desktop app's record
// when that is newer than what Claude Code reported to baton; its card
// lists the other organizations of its Claude account the app keeps a list
// for, none of baton's, each with its usage and the one the app is on
// marked; and the sign-in card lists every place of each account.
func TestOrgsOnTheAccountsTab(t *testing.T) {
	const (
		acct = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		orgE = "e0000000-0000-4000-8000-00000000000e" // baton's account is signed in here
		orgN = "10000000-0000-4000-8000-000000000001" // the app is on this one now
		org3 = "c0000000-0000-4000-8000-00000000000c" // a plan with no 5-hour or weekly limit (Free)
	)
	r := newRig(t)
	data := filepath.Join(t.TempDir(), "Claude-Data", "claude_test")
	t.Setenv("BATON_DESKTOP_DATA", data)
	writeJSON := func(p string, v any) {
		b, _ := json.Marshal(v)
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reg := accounts.Registry{Accounts: []accounts.Account{{ID: "jh", ProfileDir: filepath.Join(r.paths.Root, "profiles", "jh"),
		Enabled: true, LoggedIn: true, AuthMethod: "claude.ai", Email: "jh@example.com", AccountUUID: acct, OrgID: orgE, OrgName: "Embodied"}}}
	if err := accounts.Save(r.paths.Accounts(), reg); err != nil {
		t.Fatal(err)
	}
	for _, o := range []string{orgE, orgN, org3} {
		_ = os.MkdirAll(filepath.Join(data, "claude-code-sessions", acct, o), 0o700)
	}
	writeJSON(filepath.Join(data, "config.json"), map[string]any{"lastKnownAccountUuid": acct})
	writeJSON(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), ".claude.json"), map[string]any{"oauthAccount": map[string]any{
		"accountUuid": acct, "organizationUuid": orgN, "organizationName": "NC AI", "emailAddress": "jh@example.com"}})
	now := time.Now()
	ms := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	writeJSON(filepath.Join(data, "plan-usage-history.json"), map[string]any{"version": 2, "samples": []any{
		map[string]any{"t": ms(2 * time.Hour), "org": orgE, "u": map[string]any{"fh": 54, "sd": 49}},
		map[string]any{"t": ms(time.Hour), "org": org3, "u": map[string]any{}},
		map[string]any{"t": ms(10 * time.Minute), "org": orgN, "u": map[string]any{"fh": 45, "sd": 8}},
	}})
	// What Claude Code last reported to baton for jh is older than the app's record.
	if err := usage.Save(r.paths.UsageDir(), "jh", usage.Usage{SevenDay: &usage.Window{Used: 3, ResetsAt: now.Add(time.Hour)},
		Updated: now.Add(-3 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	r.login()

	var st struct {
		Accounts []struct {
			ID        string       `json:"id"`
			Usage     *usage.Usage `json:"usage"`
			OtherOrgs []orgView    `json:"other_orgs"`
		} `json:"accounts"`
	}
	_, body := r.do("GET", "/api/state", "", nil)
	if err := json.Unmarshal([]byte(body), &st); err != nil || len(st.Accounts) != 1 {
		t.Fatalf("state: %v %s", err, body)
	}
	a := st.Accounts[0]
	// The app's weekly window resets when Claude Code's earlier report said
	// (after the record): the same window. Its 5 hours: not known.
	if u := a.Usage; u == nil || u.Source != usage.SourceDesktop || u.FiveHour == nil || u.FiveHour.Used != 54 || !u.FiveHour.Latest ||
		u.SevenDay.Used != 49 || u.SevenDay.Latest || !u.SevenDay.ResetsAt.Equal(now.Add(time.Hour).UTC()) {
		t.Fatalf("jh's usage: %+v", u)
	}
	others := map[string]orgView{}
	for _, o := range a.OtherOrgs {
		others[o.Org] = o
	}
	n, three := others[orgN], others[org3]
	if len(a.OtherOrgs) != 2 || !n.Current || n.Name != "NC AI" || n.Usage == nil || n.Usage.FiveHour.Used != 45 ||
		three.Current || three.Name != "" || three.Usage == nil || three.Usage.FiveHour != nil || three.Usage.SevenDay != nil {
		t.Fatalf("other organizations: %+v", a.OtherOrgs)
	}

	var card struct {
		Orgs map[string][]orgView `json:"orgs"`
	}
	code, body := r.do("GET", "/api/desktop/logins", "", nil)
	if err := json.Unmarshal([]byte(body), &card); code != 200 || err != nil {
		t.Fatalf("sign-in card: %d %v %s", code, err, body)
	}
	var keys []string
	for _, o := range card.Orgs[acct] {
		keys = append(keys, o.Org)
		if o.Org == orgE && (!slices.Equal(o.Baton, []string{"jh"}) || o.Current || o.Usage == nil || o.Usage.FiveHour.Used != 54) {
			t.Fatalf("baton's place on the card: %+v", o)
		}
	}
	if !slices.Equal(keys, []string{orgE, orgN, org3}) {
		t.Fatalf("the account's places on the card: %v", keys)
	}
}
