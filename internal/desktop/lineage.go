package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Lineage says which conversations went on in which, as far as the desktop
// app's lists and baton's index tell: it maps a conversation (in lower case)
// to the ones it went on in. A session of the app's goes on in a new
// conversation now and then (when its context ran out and it goes on from a
// summary, after /clear), and its record names the ones it was on before
// (see head.earlier); the app shows the session once, under the one it is
// on now. A session of baton's went on from Thread.Prior. Every list of
// every data folder of the app is read, whichever account it is signed in
// to: a record of another account's names the same conversations.
func (d *Desk) Lineage() map[string][]string {
	out := map[string][]string{}
	add := func(from, to string) {
		from, to = strings.ToLower(from), strings.ToLower(to)
		if validID(from) && validID(to) && from != to && !slices.Contains(out[from], to) {
			out[from] = append(out[from], to)
		}
	}
	if d.IndexPath != "" && isFile(d.IndexPath) {
		if ix, err := LoadIndex(d.IndexPath); err == nil {
			for _, t := range ix.Threads {
				for _, p := range t.Prior {
					add(p, t.Session)
				}
			}
		}
	}
	d.eachRecord(func(h head, _ string) {
		if h.current() == "" {
			return
		}
		for _, p := range h.earlier() {
			add(p, h.current())
		}
	})
	return out
}

// Spawns says which conversations a session of the desktop app's started
// from another session (its records' spawnedFrom): it maps each conversation
// of the session started (in lower case) to the conversation the one that
// started it is on now. Every list of every data folder is read, as by
// Lineage.
func (d *Desk) Spawns() map[string]string {
	type spawn struct {
		by    string // the app's id of the session that started it
		convs []string
	}
	on := map[string]string{} // the app's session id -> the conversation it is on now
	var spawns []spawn
	d.eachRecord(func(h head, _ string) {
		cur := strings.ToLower(h.current())
		if h.SessionID != "" && validID(cur) {
			on[h.SessionID] = cur
		}
		if by := h.spawner(); by != "" && validID(cur) {
			spawns = append(spawns, spawn{by: by, convs: append([]string{cur}, h.earlier()...)})
		}
	})
	out := map[string]string{}
	for _, s := range spawns {
		parent := on[s.by]
		if parent == "" {
			continue // the session that started it is gone
		}
		for _, c := range s.convs {
			if c = strings.ToLower(c); validID(c) && c != parent {
				out[c] = parent
			}
		}
	}
	return out
}

// Archived says which conversations the user archived in the desktop app,
// and when: it maps each conversation of an archived session (in lower case:
// the one it is on and the earlier ones) to when it was archived (the
// record's archiveSetAtMs, else when its file was written). Every list of
// every data folder is read, as by Lineage, and an archive in any of them
// counts: the latest, when more lists archived it.
func (d *Desk) Archived() map[string]time.Time {
	out := map[string]time.Time{}
	d.eachRecord(func(h head, path string) {
		if !h.Archived {
			return
		}
		var at time.Time
		if ms := max(number(h.ArchiveSet), number(h.ArchiveTerm)); ms > 0 {
			at = time.UnixMilli(ms)
		} else if fi, err := os.Stat(path); err == nil {
			at = fi.ModTime()
		} else {
			return
		}
		for _, c := range append([]string{h.current()}, h.earlier()...) {
			if c = strings.ToLower(c); validID(c) && at.After(out[c]) {
				out[c] = at
			}
		}
	})
	return out
}

// eachRecord calls fn with every session record in every list of every data
// folder of the desktop app, and its file.
func (d *Desk) eachRecord(fn func(h head, path string)) {
	dirs, _ := d.allData()
	for _, data := range dirs {
		root := filepath.Join(data, sessionsDir)
		accts, _ := os.ReadDir(root)
		for _, a := range accts {
			if !a.IsDir() {
				continue
			}
			orgs, _ := os.ReadDir(filepath.Join(root, a.Name()))
			for _, o := range orgs {
				if !o.IsDir() {
					continue
				}
				dir := filepath.Join(root, a.Name(), o.Name())
				recs, _ := os.ReadDir(dir)
				for _, e := range recs {
					n := e.Name()
					if e.IsDir() || !strings.HasPrefix(n, "local_") || !strings.HasSuffix(n, ".json") {
						continue
					}
					p := filepath.Join(dir, n)
					if h, ok := readHead(p); ok {
						fn(h, p)
					}
				}
			}
		}
	}
}
