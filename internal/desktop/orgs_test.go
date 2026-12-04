package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"baton/internal/usage"
)

// The organizations' four rules (orgs.go). The places are baton's
// accounts' (by priority) and the desktop app's lists (by account and
// organization). The app is on the organization of its newest record, in
// the account it is signed in to. An organization is named by the user's
// own Claude Code, baton's accounts, or the kept sign-ins, in that order,
// the same in every account. A place's usage is its newest report: the
// app's record counts for the place of the one account it keeps a list for
// in that organization (for none when there are two), and its windows reset
// when an earlier report of Claude Code's says, if after the record, and
// surely a window's length after it. A later time Claude Code did not get
// the usage goes with the place's usage.
func TestOrgRules(t *testing.T) {
	r := newRig(t)
	orgA2 := "a0000000-0000-4000-8000-0000000000a2"
	keyA2, keyXA := acctA+"/"+orgA2, acctX+"/"+orgA
	r.d.Accounts[2].OrgID = orgA2 // a2: the same Claude account as a, in another organization
	for _, k := range []string{keyA2, keyX, keyXA} {
		must(t, os.MkdirAll(r.placeDir(k), 0o700)) // lists of the app's (X is in A's organization too)
	}
	r.writeJSON(filepath.Join(filepath.Dir(r.home), ".claude.json"), map[string]any{"oauthAccount": map[string]any{
		"accountUuid": acctA, "organizationUuid": orgA2, "organizationName": "Team A2", "emailAddress": "own@example.com"}})
	r.d.Known = func(acct string) (string, string, bool) {
		if acct == acctX {
			return orgX, "x@example.com", true
		}
		return "", "", false
	}
	r.d.KnownOrg = func(org string) string {
		if org == orgX {
			return "X's org"
		}
		return ""
	}
	now := time.Now()
	ms := func(d time.Duration) float64 { return float64(now.Add(-d).UnixMilli()) }
	r.appRecords(
		map[string]any{"t": ms(8 * time.Hour), "org": orgA, "u": map[string]any{"fh": 10, "sd": 20}}, // two accounts in A's organization
		map[string]any{"t": ms(7 * time.Hour), "org": orgX, "u": map[string]any{"fh": 30, "sd": 35}}, // only X: its 5 hours are over
		map[string]any{"t": ms(time.Hour), "org": orgA2, "u": map[string]any{"fh": 40, "sd": 50}},    // the newest: where the app is
	)

	type got struct {
		key, name, email string
		baton            []string
		app, current     bool
	}
	var lists []got
	for _, l := range r.d.OrgLists() {
		lists = append(lists, got{l.Key, l.Name, l.Email, l.Baton, l.App, l.Current})
	}
	want := []got{
		{keyA, "A's org", "own@example.com", []string{"a"}, true, false},
		{keyB, "", "", []string{"b"}, false, false},
		{keyA2, "Team A2", "own@example.com", []string{"a2"}, true, true},
		{keyXA, "A's org", "x@example.com", nil, true, false},
		{keyX, "X's org", "x@example.com", nil, true, false},
	}
	if !slices.EqualFunc(lists, want, func(a, b got) bool {
		return a.key == b.key && a.name == b.name && a.email == b.email && slices.Equal(a.baton, b.baton) && a.app == b.app && a.current == b.current
	}) {
		t.Fatalf("places:\n got %+v\nwant %+v", lists, want)
	}

	app := r.d.AppUsage()
	if _, ok := app[keyA]; ok || len(app) != 2 {
		t.Fatalf("a record of an organization two accounts are in counted: %+v", app)
	}
	x := app[keyX]
	if x.Source != usage.SourceDesktop || !x.FiveHour.Latest || x.FiveHour.Used != 30 || !x.SevenDay.ResetsAt.Equal(now.Add(-7*time.Hour).Add(usage.SevenDayLength).Truncate(time.Millisecond)) {
		t.Fatalf("X's record: %+v %+v %+v", x, x.FiveHour, x.SevenDay)
	}
	if c := x.Current(now); c.FiveHour.Used != 0 || c.SevenDay.Used != 35 {
		t.Fatalf("X's record as of now: 5h %+v, week %+v", c.FiveHour, c.SevenDay)
	}

	// The newest report: the app's record of a2's place, until Claude Code
	// reports to baton later; a's place has only baton's.
	dir := filepath.Join(r.root, "usage")
	must(t, usage.Save(dir, "a", usage.Usage{SevenDay: &usage.Window{Used: 5, ResetsAt: now.Add(time.Hour)}, Updated: now.Add(-3 * time.Hour)}))
	must(t, usage.Save(dir, "a2", usage.Usage{SevenDay: &usage.Window{Used: 7, ResetsAt: now.Add(time.Hour)}, Updated: now.Add(-2 * time.Hour)}))
	// The record's weekly window resets when baton's earlier report says (an
	// hour from now, after the record); its 5 hours only by when they surely
	// have.
	if u, ok := AccountUsage(dir, r.d.Accounts, r.d.Accounts[2], app); !ok || u.Source != usage.SourceDesktop || u.FiveHour.Used != 40 ||
		!u.FiveHour.Latest || u.SevenDay.Used != 50 || u.SevenDay.Latest || !u.SevenDay.ResetsAt.Equal(now.Add(time.Hour).UTC()) {
		t.Fatalf("a2: %+v 5h %+v week %+v", u, u.FiveHour, u.SevenDay)
	}
	if u, ok := AccountUsage(dir, r.d.Accounts, r.d.Accounts[0], app); !ok || u.Source != "" || u.SevenDay.Used != 5 {
		t.Fatalf("a: %+v", u)
	}
	must(t, usage.Save(dir, "a2", usage.Usage{SevenDay: &usage.Window{Used: 9, ResetsAt: now.Add(time.Hour)}, Updated: now}))
	if u, ok := PlaceUsage(dir, r.d.Accounts, keyA2, app); !ok || u.Source != "" || u.SevenDay.Used != 9 {
		t.Fatalf("a2 after baton's report: %+v", u)
	}
	if u, ok := PlaceUsage(dir, r.d.Accounts, keyXA, app); ok {
		t.Fatalf("a place with no report: %+v", u)
	}
	// Claude Code did not get the usage after the newest report: the place's
	// usage says when, with that report; a place with none says only when.
	must(t, usage.SaveUnread(dir, "a2", now.Add(time.Minute)))
	if u, ok := PlaceUsage(dir, r.d.Accounts, keyA2, app); !ok || u.SevenDay.Used != 9 || !u.Unread.Equal(now.Add(time.Minute).UTC()) {
		t.Fatalf("a2 after none was got: %+v", u)
	}
	must(t, usage.SaveUnread(dir, "b", now))
	if u, ok := PlaceUsage(dir, r.d.Accounts, keyB, app); !ok || u.Reported() || !u.Unread.Equal(now.UTC()) {
		t.Fatalf("b, none ever got: %+v", u)
	}

	// No record, or one of a version baton does not read: nothing is known.
	r.writeJSON(filepath.Join(r.data, appUsageFile), map[string]any{"version": 3, "samples": []any{map[string]any{"t": ms(0), "org": orgA2}}})
	records.Lock()
	records.path = ""
	records.Unlock()
	if app := r.d.AppUsage(); len(app) != 0 {
		t.Fatalf("another version read: %+v", app)
	}
	for _, l := range r.d.OrgLists() {
		if l.Current {
			t.Fatalf("where the app is, from another version: %+v", l)
		}
	}
}
