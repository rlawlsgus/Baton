package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"baton/internal/accounts"
	"baton/internal/app"
	"baton/internal/desktop"
	"baton/internal/run"
	"baton/internal/usage"
)

// cmdStatusLine is the status line of a baton session: Claude Code runs it
// with a JSON payload on stdin and shows what it prints under the prompt. It
// shows the account the session runs on and its plan usage, and records the
// usage, the model and how full the context is for the baton window. It must
// be quick and never fail loudly.
func cmdStatusLine() {
	data, _ := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	account := ""
	var u usage.Usage
	ok := false
	if p, err := app.DefaultPaths(); err == nil {
		// The account is the one whose profile this claude runs in.
		reg, err := accounts.Load(p.Accounts())
		if err == nil {
			account = accountForProfile(reg, os.Getenv("CLAUDE_CONFIG_DIR"))
		}
		if u, ok = usage.FromStatusLine(data, time.Now()); ok && account != "" {
			_ = usage.Save(p.UsageDir(), account, u)
		}
		// The model and context for the baton window's session list.
		if id := os.Getenv("BATON_RUN"); runIDPattern.MatchString(id) {
			if st, found := run.StatusFromLine(data, time.Now()); found {
				if fi, err := os.Stat(p.Run(id)); err == nil && fi.IsDir() {
					_ = run.SaveStatus(p.Run(id), st)
				}
			}
		}
		if !ok && account != "" {
			// Not reported yet in this claude (it comes with a reply): the
			// last known of its place, also the desktop app's (see
			// desktop.AccountUsage), if still current.
			if a := reg.Get(account); a != nil {
				last, found := desktop.AccountUsage(p.UsageDir(), reg.Accounts, *a, desktop.New(p, reg).AppUsage())
				if found && time.Since(last.Updated) < 6*time.Hour {
					u, ok = last.Current(time.Now()), true
				}
			}
		}
	}
	fmt.Println(statusText(account, u, ok))
}

var runIDPattern = regexp.MustCompile(`^\d{8}-\d{6}-[0-9a-f]{6}$`)

func accountForProfile(reg accounts.Registry, profileDir string) string {
	if profileDir == "" {
		return ""
	}
	for _, a := range reg.Accounts {
		if strings.EqualFold(filepath.Clean(a.ProfileDir), filepath.Clean(profileDir)) {
			return a.ID
		}
	}
	return ""
}

// statusText is the line under Claude Code's prompt, e.g.
// "baton · work · 5h 34% · week 12%".
func statusText(account string, u usage.Usage, ok bool) string {
	parts := []string{"baton"}
	if account != "" {
		parts = append(parts, account)
	}
	if ok {
		if w := u.FiveHour; w != nil {
			parts = append(parts, fmt.Sprintf(say("5h %d%%", "5시간 %d%%"), int(math.Round(w.Used))))
		}
		if w := u.SevenDay; w != nil {
			parts = append(parts, fmt.Sprintf(say("week %d%%", "주간 %d%%"), int(math.Round(w.Used))))
		}
	}
	return strings.Join(parts, " · ")
}
