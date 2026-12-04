package desktop

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"baton/internal/accounts"
	"baton/internal/claude"
	"baton/internal/fsx"
	"baton/internal/usage"
)

// Organizations. A Claude account can be in several organizations, each
// with plan limits of its own. The desktop app is signed in to one account
// at a time and is on one organization of it, which it switches without
// signing in again, and it keeps a Code tab list for each account and
// organization it was on: a place, <accountUuid>/<orgUuid>. A baton account
// is a Claude Code sign-in, which is to one organization: one place. Four
// rules say all baton shows of them:
//
//  1. The places are baton's accounts' and the ones the app keeps a list
//     for (OrgLists; the desktop dialog and every-conversation lists offer
//     these).
//  2. The place the app is on is the account it is signed in to
//     (config.json) in the organization of its newest record of its usage
//     (plan-usage-history.json, which it writes as it enters an
//     organization and every quarter of an hour while it runs), as long as
//     it keeps a list for that place: it makes one as it enters an
//     organization, so a record of an organization it keeps no list of for
//     that account is one it made on another account (appOrg). Otherwise
//     the organization is not known, and any list of that account may be
//     the one it shows (probe.isCurrent).
//  3. A place's usage is its newest report: what Claude Code reported to
//     baton for a baton account on it, or the app's record (PlaceUsage).
//     The app records only an organization, so a record is a place's when
//     exactly one account the app keeps a list for is in that organization.
//     It does not say when a window resets: one resets when a report of
//     Claude Code's from before the record says, if that is after the
//     record (usage.Usage.ResetsFrom), and is otherwise not known; it has
//     surely reset a window's length after the record (usage.Window.Latest).
//     When Claude Code did not get a baton account's usage after the newest
//     report, the place's usage says when (usage.Usage.Unread).
//  4. An organization's name is what the user's own Claude Code, baton's
//     accounts, or the sign-ins baton keeps (in that order) call that
//     organization (orgName).
//
// None of it is a sign-in: the app's record holds organization ids and
// percentages only.

// OrgList is one place (rule 1).
type OrgList struct {
	Key     string   `json:"key"` // <accountUuid>/<orgUuid>
	Account string   `json:"account"`
	Org     string   `json:"org"`
	Name    string   `json:"name,omitempty"`  // the organization's name, when known (rule 4)
	Email   string   `json:"email,omitempty"` // the account's email address, when known
	Baton   []string `json:"baton,omitempty"` // baton's accounts on it
	App     bool     `json:"app,omitempty"`   // the desktop app keeps a list for it
	// Current: the desktop app is on it (rule 2; false while that is not
	// known).
	Current bool `json:"current,omitempty"`
}

// OrgLists are the places (rule 1): baton's accounts' first (by
// priority), then the others the desktop app keeps a list for (by account
// and organization).
func (d *Desk) OrgLists() []OrgList {
	ix, _ := LoadIndex(d.IndexPath)
	return d.orgLists(&ix, Active(d.Data()))
}

func (d *Desk) orgLists(ix *Index, active string) []OrgList {
	org := d.appOrg(ix, active)
	var out []OrgList
	at := map[string]int{}
	add := func(key string) int {
		if i, ok := at[key]; ok {
			return i
		}
		acct, o, _ := strings.Cut(key, "/")
		at[key] = len(out)
		out = append(out, OrgList{Key: key, Account: acct, Org: o, Name: d.orgName(o), Email: d.accountEmail(acct),
			Current: acct == active && o == org})
		return len(out) - 1
	}
	for _, a := range byPriority(d.Accounts) {
		if key, why, _ := accountPlace(a); why == "" {
			i := add(key)
			out[i].Baton = append(out[i].Baton, a.ID)
		}
	}
	for _, key := range d.appKeys(ix) {
		out[add(key)].App = true
	}
	return out
}

// appKeys are the places the desktop app keeps a list for in its data
// folder, by account and organization. A folder baton made to show a
// session there is the app's once the app has something of its own in it
// (Index.appUsed).
func (d *Desk) appKeys(ix *Index) []string {
	if d.Data() == "" {
		return nil
	}
	root := filepath.Join(d.Data(), sessionsDir)
	var out []string
	accts, _ := os.ReadDir(root)
	for _, a := range accts {
		if !a.IsDir() {
			continue
		}
		orgs, _ := os.ReadDir(filepath.Join(root, a.Name()))
		for _, o := range orgs {
			key := strings.ToLower(a.Name()) + "/" + strings.ToLower(o.Name())
			if o.IsDir() && validKey(key) && ix.appUsed(key, filepath.Join(root, a.Name(), o.Name())) {
				out = append(out, key)
			}
		}
	}
	return out
}

// appOrg is the organization the desktop app is on, signed in to account
// acct (rule 2); "" when that is not known.
func (d *Desk) appOrg(ix *Index, acct string) string {
	recs := appRecords(d.Data())
	if acct == "" || len(recs) == 0 {
		return ""
	}
	org := recs[len(recs)-1].org
	if key := acct + "/" + org; ix.appUsed(key, d.placeDir(key)) {
		return org
	}
	return ""
}

// OrgName is what organization org is called ("" when nothing names it):
// rule 4.
func (d *Desk) OrgName(org string) string { return d.orgName(strings.ToLower(org)) }

// orgName is what organization org is called, when anything names it
// (rule 4).
func (d *Desk) orgName(org string) string {
	if d.UserHome != "" {
		if o, n := claude.OAuthOrg(claude.UserClaudeJSONDir(d.UserHome)); o == org && n != "" {
			return n
		}
	}
	for _, a := range byPriority(d.Accounts) {
		if strings.EqualFold(a.OrgID, org) && a.OrgName != "" {
			return a.OrgName
		}
	}
	if d.KnownOrg != nil {
		return d.KnownOrg(org)
	}
	return ""
}

// accountEmail is account acct's email address, when anything names it:
// the user's own Claude Code, baton's accounts, the sign-in baton keeps.
func (d *Desk) accountEmail(acct string) string {
	if d.UserHome != "" {
		if a, _, e := claude.OAuthIdentity(claude.UserClaudeJSONDir(d.UserHome)); a == acct && e != "" {
			return e
		}
	}
	for _, a := range byPriority(d.Accounts) {
		if strings.EqualFold(a.AccountUUID, acct) && a.Email != "" {
			return a.Email
		}
	}
	if d.Known != nil {
		_, e, _ := d.Known(acct)
		return e
	}
	return ""
}

// AppUsage is the desktop app's newest record of each place's usage, by
// place key (rule 3).
func (d *Desk) AppUsage() map[string]usage.Usage {
	recs := appRecords(d.Data())
	if len(recs) == 0 {
		return nil
	}
	ix, _ := LoadIndex(d.IndexPath)
	in := map[string][]string{} // organization -> the accounts the app keeps a list for in it
	for _, key := range d.appKeys(&ix) {
		acct, org, _ := strings.Cut(key, "/")
		in[org] = append(in[org], acct)
	}
	out := map[string]usage.Usage{}
	for _, r := range recs { // oldest first: the newest stays
		if accts := in[r.org]; len(accts) == 1 {
			out[accts[0]+"/"+r.org] = r.usage()
		}
	}
	return out
}

// PlaceUsage is the usage of place key (rule 3): the newest of what Claude
// Code reported to baton for each of accts on it (kept in dir) and the
// desktop app's record of it (app, from AppUsage), with the reset times
// Claude Code's reports know, and the last time after it that Claude Code
// did not get the usage.
func PlaceUsage(dir string, accts []accounts.Account, key string, app map[string]usage.Usage) (usage.Usage, bool) {
	r, ok := app[key]
	var own []usage.Usage
	var unread time.Time
	for _, a := range accts {
		if k, why, _ := accountPlace(a); why == "" && k == key {
			u, found := usage.Load(dir, a.ID)
			if !found {
				continue
			}
			if u.Unread.After(unread) {
				unread = u.Unread
			}
			if u.Unread = (time.Time{}); u.Reported() {
				own = append(own, u)
				r, ok = usage.Newest(r, ok, u, true)
			}
		}
	}
	r = r.ResetsFrom(own...)
	if unread.After(r.Updated) {
		r.Unread, ok = unread, true
	}
	return r, ok
}

// AccountUsage is baton account a's usage: its place's (rule 3), or what
// Claude Code reported for it when it has none (an API key, a cloud
// provider).
func AccountUsage(dir string, accts []accounts.Account, a accounts.Account, app map[string]usage.Usage) (usage.Usage, bool) {
	if key, why, _ := accountPlace(a); why == "" {
		return PlaceUsage(dir, accts, key, app)
	}
	return usage.Load(dir, a.ID)
}

// PlaceOf is the place of baton account a ("" when it has none: an API
// key, a cloud provider, ids not known yet).
func PlaceOf(a accounts.Account) string {
	key, _, _ := accountPlace(a)
	return key
}

// appUsageFile is the desktop app's record of its plan usage, in its data
// folder.
const appUsageFile = "plan-usage-history.json"

// appRecord is one of the desktop app's records of its plan usage: the
// organization it was on at the time, and the percentages of the 5-hour
// and weekly limits it saw then (each only when it saw one).
type appRecord struct {
	org      string
	at       time.Time
	fiveHour *float64
	sevenDay *float64
}

func (r appRecord) usage() usage.Usage {
	u := usage.Usage{Updated: r.at.UTC(), Source: usage.SourceDesktop}
	if r.fiveHour != nil {
		u.FiveHour = &usage.Window{Used: *r.fiveHour, ResetsAt: r.at.Add(usage.FiveHourLength).UTC(), Latest: true}
	}
	if r.sevenDay != nil {
		u.SevenDay = &usage.Window{Used: *r.sevenDay, ResetsAt: r.at.Add(usage.SevenDayLength).UTC(), Latest: true}
	}
	return u
}

// appRecordsVersion is the version of the record baton reads: another may
// mean something else by the same names.
const appRecordsVersion = 2

// records keeps the app's records read, by file size and time: the window
// asks for them every poll.
var records struct {
	sync.Mutex
	path string
	size int64
	mod  time.Time
	recs []appRecord
}

// appRecords are the desktop app's records in data folder data, oldest
// first: none when it has none, or keeps them in a version baton does not
// read.
func appRecords(data string) []appRecord {
	if data == "" {
		return nil
	}
	path := filepath.Join(data, appUsageFile)
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || fi.Size() > 16<<20 {
		return nil
	}
	records.Lock()
	defer records.Unlock()
	if records.path == path && records.size == fi.Size() && records.mod.Equal(fi.ModTime()) {
		return records.recs
	}
	b, err := fsx.ReadFileShared(path)
	if err != nil {
		return nil // another program holds it now: read again next time
	}
	var f struct {
		Version int `json:"version"`
		Samples []struct {
			T   any            `json:"t"`
			Org any            `json:"org"`
			U   map[string]any `json:"u"`
		} `json:"samples"`
	}
	var recs []appRecord
	if json.Unmarshal(fsx.StripBOM(b), &f) == nil && f.Version == appRecordsVersion {
		pct := func(v any) *float64 {
			f, ok := v.(float64)
			if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil
			}
			f = math.Max(0, math.Min(100, f))
			return &f
		}
		for _, s := range f.Samples {
			ms, ok := s.T.(float64)
			org, isStr := s.Org.(string)
			org = strings.ToLower(strings.TrimSpace(org))
			if !ok || !isStr || ms <= 0 || !validID(org) {
				continue
			}
			recs = append(recs, appRecord{org: org, at: time.UnixMilli(int64(ms)), fiveHour: pct(s.U["fh"]), sevenDay: pct(s.U["sd"])})
		}
		sort.SliceStable(recs, func(i, j int) bool { return recs[i].at.Before(recs[j].at) })
	}
	records.path, records.size, records.mod, records.recs = path, fi.Size(), fi.ModTime(), recs
	return recs
}
