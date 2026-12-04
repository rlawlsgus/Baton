// Package usage keeps each account's plan usage (the 5-hour and weekly
// limits) as Claude Code last reported it. Claude Code passes it to the
// status line command of a session, which in a baton session is
// `baton statusline`, and answers baton's get_usage request (see
// claude.ReadUsage) between sessions; baton never asks the API for it itself.
//
// A report names the windows the plan has: Claude Code and the desktop app
// both give a window that has not started as 0% used, so a plan with
// neither window (the Free plan) is a report with no windows. A get_usage
// answer with no usage at all says Claude Code did not get it from
// Anthropic (the organization's plan has ended, or Anthropic was not
// reached): that is kept as when it happened (Usage.Unread), not as a
// report.
package usage

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"time"

	"baton/internal/claude"
	"baton/internal/envx"
	"baton/internal/fsx"
)

// Window is one limit window.
type Window struct {
	Used     float64   `json:"used"` // percent of the window used, 0-100
	ResetsAt time.Time `json:"resets_at"`
	// Latest: the report did not say when the window resets (the desktop
	// app's record), so ResetsAt is only the latest it can, one window's
	// length after the report: by then it surely has reset. When it resets
	// is not known (ResetsFrom may know it).
	Latest bool `json:"latest,omitempty"`
}

// Usage is an account's usage at one moment: the windows its plan has
// (none: a plan with neither), as of Updated (zero: no report, only Unread).
type Usage struct {
	FiveHour *Window   `json:"five_hour,omitempty"`
	SevenDay *Window   `json:"seven_day,omitempty"`
	Updated  time.Time `json:"updated,omitzero"`
	// Source is who reported it: "" Claude Code, to baton (a session's
	// status line, or the answer to get_usage); SourceDesktop the desktop
	// app, in its own record.
	Source string `json:"source,omitempty"`
	// Unread is when Claude Code last did not get the usage from Anthropic,
	// after Updated (ErrUnread); zero when its last answer had it.
	Unread time.Time `json:"unread,omitzero"`
}

// Reported: there is a report, not only a time Claude Code did not get one.
func (u Usage) Reported() bool { return !u.Updated.IsZero() }

// Checked is when the usage was last asked for and answered: the report's
// time, or the later time Claude Code did not get it.
func (u Usage) Checked() time.Time {
	if u.Unread.After(u.Updated) {
		return u.Unread
	}
	return u.Updated
}

// SourceDesktop is Usage.Source for the desktop app's record of the usage.
const SourceDesktop = "desktop"

// Window lengths, for a report that does not say when a window resets.
const (
	FiveHourLength = 5 * time.Hour
	SevenDayLength = 7 * 24 * time.Hour
)

// Newest is the later of two reports of the same limits (ok: there is one).
func Newest(a Usage, aok bool, b Usage, bok bool) (Usage, bool) {
	switch {
	case !aok:
		return b, bok
	case !bok || !b.Updated.After(a.Updated):
		return a, true
	}
	return b, true
}

// ResetsFrom is u with the time a window resets where only an earlier
// report of the same limits says it: a window reported to reset at R is the
// same window until R, so it still resets at R in a report made since,
// before R. A window of u that does not say it (Latest) gets it that way
// from one of others that does. One reported after R is a later window,
// whose reset is not known.
func (u Usage) ResetsFrom(others ...Usage) Usage {
	fix := func(w *Window, pick func(Usage) *Window) *Window {
		if w == nil || !w.Latest {
			return w
		}
		for _, o := range others {
			e := pick(o)
			if e != nil && !e.Latest && !e.ResetsAt.IsZero() && o.Reported() && !o.Updated.After(u.Updated) && u.Updated.Before(e.ResetsAt) {
				return &Window{Used: w.Used, ResetsAt: e.ResetsAt}
			}
		}
		return w
	}
	u.FiveHour = fix(u.FiveHour, func(o Usage) *Window { return o.FiveHour })
	u.SevenDay = fix(u.SevenDay, func(o Usage) *Window { return o.SevenDay })
	return u
}

// FromStatusLine reads the usage from a status line payload: rate_limits
// with five_hour and seven_day, each {used_percentage, resets_at (Unix
// seconds)}. Claude Code sends them only for a Claude subscription, and only
// after the session's first reply.
func FromStatusLine(data []byte, now time.Time) (Usage, bool) {
	type window struct {
		UsedPercentage *float64 `json:"used_percentage"`
		ResetsAt       *float64 `json:"resets_at"`
	}
	var p struct {
		RateLimits *struct {
			FiveHour *window `json:"five_hour"`
			SevenDay *window `json:"seven_day"`
		} `json:"rate_limits"`
	}
	if json.Unmarshal(data, &p) != nil || p.RateLimits == nil {
		return Usage{}, false
	}
	conv := func(w *window) *Window {
		if w == nil || w.UsedPercentage == nil || w.ResetsAt == nil || math.IsNaN(*w.UsedPercentage) {
			return nil
		}
		used := math.Max(0, math.Min(100, *w.UsedPercentage))
		return &Window{Used: used, ResetsAt: time.Unix(int64(*w.ResetsAt), 0).UTC()}
	}
	u := Usage{FiveHour: conv(p.RateLimits.FiveHour), SevenDay: conv(p.RateLimits.SevenDay), Updated: now.UTC()}
	if u.FiveHour == nil && u.SevenDay == nil {
		return Usage{}, false
	}
	return u, true
}

// FromReport reads the usage from claude.exe's answer to get_usage (see
// claude.ReadUsage): rate_limits with five_hour and seven_day, each
// {utilization (percent), resets_at (RFC 3339, null before the window
// starts)}, or null when the plan has no such window. rate_limits is null
// when Claude Code did not get the usage (ErrUnread): Anthropic refused it
// (an organization whose plan has ended) or was not reached, or plan limits
// do not apply to the sign-in (an API key, a cloud provider).
func FromReport(data []byte, now time.Time) (Usage, error) {
	type window struct {
		Utilization *float64 `json:"utilization"`
		ResetsAt    *string  `json:"resets_at"`
	}
	var p struct {
		RateLimits *struct {
			FiveHour *window `json:"five_hour"`
			SevenDay *window `json:"seven_day"`
		} `json:"rate_limits"`
	}
	if json.Unmarshal(data, &p) != nil {
		return Usage{}, errBadAnswer
	}
	if p.RateLimits == nil {
		return Usage{}, ErrUnread
	}
	bad := false
	conv := func(w *window) *Window {
		if w == nil || w.Utilization == nil {
			return nil // the plan has no such window
		}
		if math.IsNaN(*w.Utilization) {
			bad = true
			return nil
		}
		used := math.Max(0, math.Min(100, *w.Utilization))
		var resets time.Time
		if w.ResetsAt != nil {
			t, err := time.Parse(time.RFC3339Nano, *w.ResetsAt)
			if err != nil {
				bad = true
				return nil
			}
			resets = t.UTC()
		} else if used > 0 {
			bad = true // used, yet no reset: nothing to go by
			return nil
		}
		return &Window{Used: used, ResetsAt: resets}
	}
	u := Usage{FiveHour: conv(p.RateLimits.FiveHour), SevenDay: conv(p.RateLimits.SevenDay), Updated: now.UTC()}
	if bad {
		return Usage{}, errBadAnswer
	}
	return u, nil
}

// Current is u as of now: a window that has reset since counts as unused
// until Claude Code reports it again. One not started yet (no reset time)
// is unused.
func (u Usage) Current(now time.Time) Usage {
	fix := func(w *Window) *Window {
		if w == nil || now.Before(w.ResetsAt) {
			return w
		}
		return &Window{Used: 0, ResetsAt: w.ResetsAt, Latest: w.Latest}
	}
	u.FiveHour, u.SevenDay = fix(u.FiveHour), fix(u.SevenDay)
	return u
}

func path(dir, account string) string { return filepath.Join(dir, account+".json") }

// Load reads an account's last known usage: its last report, and when
// Claude Code last did not get one after it (ok: either is known).
func Load(dir, account string) (Usage, bool) {
	var u Usage
	if fsx.ReadJSON(path(dir, account), &u) != nil {
		return Usage{}, false
	}
	if !u.Unread.After(u.Updated) {
		u.Unread = time.Time{}
	}
	return u, u.Reported() || !u.Unread.IsZero()
}

// Save stores an account's usage report. The status line runs often, so an
// unchanged reading is written only once a minute (to keep "as of" fresh).
func Save(dir, account string, u Usage) error {
	u.Unread = time.Time{}
	if old, ok := Load(dir, account); ok && old.Reported() && old.Unread.IsZero() && same(old.FiveHour, u.FiveHour) &&
		same(old.SevenDay, u.SevenDay) && u.Updated.Sub(old.Updated) < time.Minute {
		return nil
	}
	return write(dir, account, u)
}

// SaveUnread keeps that Claude Code did not get an account's usage at at
// (ErrUnread), with the account's last report.
func SaveUnread(dir, account string, at time.Time) error {
	u, _ := Load(dir, account)
	u.Unread = at.UTC()
	return write(dir, account, u)
}

func write(dir, account string, u Usage) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return fsx.WriteJSONAtomic(path(dir, account), u)
}

// Remove forgets an account's usage (the account was removed).
func Remove(dir, account string) {
	_ = os.Remove(path(dir, account))
}

func same(a, b *Window) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Used == b.Used && a.ResetsAt.Equal(b.ResetsAt)
}

// ErrUnread: Claude Code did not get the account's plan usage from
// Anthropic. Anthropic refuses it for an organization whose plan has ended,
// where Claude Code cannot be used either; it is the same when Anthropic is
// not reached.
var ErrUnread = errors.New("Claude Code did not get this account's plan usage from Anthropic")

var errBadAnswer = errors.New("Claude Code's answer about plan usage is not one baton reads")

// askTimeout is how long a check may take: Claude Code starts in a few
// seconds, slower while a PC is busy. One that never answers (a version that
// passes over a request it does not know) is stopped then.
const askTimeout = 20 * time.Second

// Ask asks Claude Code (claude.exe at exe) for the plan usage of the account
// whose profile is profileDir (claude.ReadUsage) and stores it for account in
// dir, as the status line does; an answer without it (ErrUnread) is kept as
// when that was. It runs that Claude Code for a few seconds, in the
// profile's own folder.
func Ask(exe, profileDir, dir, account string) (Usage, error) {
	env, _ := envx.ForProfile(profileDir, nil)
	data, err := claude.ReadUsage(exe, profileDir, env, askTimeout)
	if err != nil {
		return Usage{}, err
	}
	now := time.Now()
	u, err := FromReport(data, now)
	if errors.Is(err, ErrUnread) {
		if serr := SaveUnread(dir, account, now); serr != nil {
			return Usage{}, serr
		}
	}
	if err != nil {
		return Usage{}, err
	}
	return u, Save(dir, account, u)
}
