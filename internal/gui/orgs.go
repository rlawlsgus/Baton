package gui

import (
	"net/http"
	"time"

	"baton/internal/accounts"
	"baton/internal/desklogin"
	"baton/internal/desktop"
	"baton/internal/usage"
)

// Organizations of the Claude accounts, as internal/desktop's rules say
// (desktop.OrgLists): each place (an account in one organization) once,
// with its usage (desktop.PlaceUsage), on the Accounts tab: a baton
// account's card names the other organizations of its Claude account, and
// the desktop app's sign-in card each organization of each account.

// orgView is one place for the window.
type orgView struct {
	Key     string   `json:"key"`
	Org     string   `json:"org"`
	Name    string   `json:"name,omitempty"`
	Current bool     `json:"current,omitempty"` // the desktop app is on it
	Baton   []string `json:"baton,omitempty"`   // baton's accounts on it
	// Usage is its newest report as of now (nil: none yet).
	Usage *usage.Usage `json:"usage,omitempty"`
}

// orgsLook is one look at the places and the desktop app's record of
// their usage.
type orgsLook struct {
	lists []desktop.OrgList
	app   map[string]usage.Usage
}

func (s *Server) orgsNow() orgsLook {
	data, _, _ := s.deskIndex() // the app's data folder, looked for at most every half a minute
	d := s.desk()
	d.SetData(data)
	return orgsLook{lists: d.OrgLists(), app: d.AppUsage()}
}

func (s *Server) orgView(l desktop.OrgList, accts []accounts.Account, app map[string]usage.Usage, now time.Time) orgView {
	v := orgView{Key: l.Key, Org: l.Org, Name: l.Name, Current: l.Current, Baton: l.Baton}
	if u, ok := desktop.PlaceUsage(s.opt.Paths.UsageDir(), accts, l.Key, app); ok {
		cur := u.Current(now)
		v.Usage = &cur
	}
	return v
}

// loginsCardView is the sign-in card's look: the kept sign-ins, and the
// places of each account (by account id). A sign-in is to an account: the
// app switches between its organizations without signing in again.
type loginsCardView struct {
	desklogin.View
	Orgs map[string][]orgView `json:"orgs"`
}

func (s *Server) apiLogins(w http.ResponseWriter, r *http.Request) {
	v, err := s.loginsView()
	if err != nil {
		s.loginsBroke(w, err)
		return
	}
	reg, _ := accounts.Load(s.opt.Paths.Accounts())
	o, now := s.orgsNow(), time.Now()
	out := loginsCardView{View: v, Orgs: map[string][]orgView{}}
	for _, l := range o.lists {
		out.Orgs[l.Account] = append(out.Orgs[l.Account], s.orgView(l, reg.Accounts, o.app, now))
	}
	writeJSON(w, http.StatusOK, out)
}
