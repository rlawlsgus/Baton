package office

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The desktop app gives each session started without a folder a folder of
// its own (scratch-workspaces\<account>\<org>\scratch-<date>-<id>). They
// share one floor, flagged as having no folder and without a name; the
// floors they had one by one before become that one (the lowest number),
// and a number let go goes to the next new project.
func TestNoFolderFloor(t *testing.T) {
	w := newWorld(t)
	now := time.Now()
	ws := filepath.Join(w.root, "Claude-Data", "claude_x", "scratch-workspaces", "acct", "org")
	a, b := filepath.Join(ws, "scratch-2026-12-03-7f6b28"), filepath.Join(ws, "scratch-2026-12-02-433c97")
	proj := filepath.Join(w.root, "proj")
	old := func(p string) string { return strings.ToLower(filepath.Clean(p)) }
	w.tr.floors.m = map[string]int{old(proj): 1, old(b): 2, old(a): 3}
	w.tr.floors.begun = true
	const ida, idb = "aaaaaaaa-0000-4000-8000-000000000001", "bbbbbbbb-0000-4000-8000-000000000002"
	w.conversation(w.home, a, ida, "draft a letter", now.Add(-time.Hour))
	w.conversation(w.home, b, idb, "plan a trip", now.Add(-2*time.Hour))
	w.conversation(w.home, proj, "cccccccc-0000-4000-8000-000000000003", "fix it", now.Add(-3*time.Hour))
	w.look(now)
	r := w.poll("", 0)
	var nf *Floor
	for i := range r.Building.Floors {
		if r.Building.Floors[i].NoFolder {
			nf = &r.Building.Floors[i]
		}
	}
	if nf == nil || nf.Floor != 2 || nf.Name != "" || len(nf.Sessions) != 2 || len(r.Building.Floors) != 2 {
		t.Fatalf("floors %s, no folder %+v", numbers(r.Building), nf)
	}
	if v := w.poll(ida, 0).View; v == nil || !v.NoFolder {
		t.Fatalf("view %+v", v)
	}
	if f := floorOf(r.Building, proj); f == nil || f.NoFolder || f.Floor != 1 {
		t.Fatalf("project floor %+v", f)
	}
	w.tr.mu.Lock()
	m := w.tr.floors.m
	w.tr.mu.Unlock()
	if m[old(a)] != 0 || m[old(b)] != 0 || m[noFolderKey] != 2 {
		t.Fatalf("numbers %v", m)
	}
	saved, _ := os.ReadFile(filepath.Join(w.root, "office.json"))
	if strings.Contains(string(saved), "scratch-2026") {
		t.Fatalf("office.json %s", saved)
	}
	next := filepath.Join(w.root, "next")
	w.conversation(w.home, next, "dddddddd-0000-4000-8000-000000000004", "start", now)
	w.rescan(now.Add(time.Second))
	if f := floorOf(w.poll("", 0).Building, next); f == nil || f.Floor != 3 {
		t.Fatalf("the number let go: %+v", f)
	}
}

// A conversation says which one it came from: the session that started it
// (the desktop app's spawnedFrom, given as Sources.Parents) or, else, the
// one it is a fork of (its first rows were written by that one), with that
// one's title.
func TestConversationParents(t *testing.T) {
	w := newWorld(t)
	now := time.Now()
	proj := filepath.Join(w.root, "proj")
	const parent, fork, child = "aaaaaaaa-0000-4000-8000-000000000001", "bbbbbbbb-0000-4000-8000-000000000002", "cccccccc-0000-4000-8000-000000000003"
	w.conversation(w.home, proj, parent, "the parent", now.Add(-3*time.Hour))
	k := newKit(now.Add(-2 * time.Hour))
	p := w.transcript(w.home, proj, fork)
	appendTo(t, p, k.user(0, "the parent", map[string]any{"cwd": proj, "sessionId": parent})+k.asst(1, "end_turn", text("ok"))+
		k.user(2, "and now this", map[string]any{"cwd": proj, "sessionId": fork}))
	_ = os.Chtimes(p, now.Add(-2*time.Hour), now.Add(-2*time.Hour))
	w.conversation(w.home, proj, child, "a side task", now.Add(-time.Hour))
	w.parents = map[string]string{child: parent}
	w.look(now)
	f := floorOf(w.poll("", 0).Building, proj)
	if f == nil || len(f.Sessions) != 3 {
		t.Fatalf("floor %+v", f)
	}
	got := map[string]SessionItem{}
	for _, s := range f.Sessions {
		got[s.ID] = s
	}
	if s := got[parent]; s.Parent != "" || s.ParentKind != "" {
		t.Errorf("parent %+v", s)
	}
	if s := got[fork]; s.Parent != parent || s.ParentKind != "fork" || s.ParentTitle != "the parent" {
		t.Errorf("fork %+v", s)
	}
	if s := got[child]; s.Parent != parent || s.ParentKind != "spawn" || s.ParentTitle != "the parent" {
		t.Errorf("child %+v", s)
	}
}

// continued writes a conversation of cwd that went on from another, from a
// summary that names the other's transcript (as the desktop app does when
// one runs out of context), named title, last written at mod.
func (w *world) continued(dir, cwd, id, from, title string, mod time.Time) {
	w.t.Helper()
	k := newKit(mod.Add(-5 * time.Second))
	p := w.transcript(dir, cwd, id)
	summary := "This session is being continued from a previous conversation that ran out of context. " +
		"If you need specific details, read the full transcript at: " + filepath.Join(dir, "projects", "x", from+".jsonl") + "\nContinue."
	appendTo(w.t, p, jsonl(map[string]any{"type": "custom-title", "customTitle": title, "sessionId": id})+
		k.user(0, summary, map[string]any{"cwd": cwd, "sessionId": id, "isCompactSummary": true})+k.asst(1, "end_turn", text("ok")))
	if err := os.Chtimes(p, mod, mod); err != nil {
		w.t.Fatal(err)
	}
}

// A session that went on in new conversations (the desktop app's lists say
// so, Sources.Later, or a conversation that begins with a summary of the one
// before) shows once, as its newest conversation; one that another session
// started shows under that session's newest. A conversation the user hid
// while each showed by itself does not hide its session; the session hidden
// stays hidden as it goes on, and a pinned view goes with it.
func TestOneSessionOneRow(t *testing.T) {
	w := newWorld(t)
	now := time.Now()
	proj := filepath.Join(w.root, "proj")
	const (
		a1, a2, a3 = "aaaaaaaa-0000-4000-8000-000000000001", "aaaaaaaa-0000-4000-8000-000000000002", "aaaaaaaa-0000-4000-8000-000000000003"
		a4         = "aaaaaaaa-0000-4000-8000-000000000004"
		other      = "bbbbbbbb-0000-4000-8000-000000000001"
		child      = "cccccccc-0000-4000-8000-000000000001"
	)
	w.conversation(w.home, proj, a1, "the task", now.Add(-5*time.Hour))
	w.conversation(w.home, proj, a2, "the task, on", now.Add(-4*time.Hour))
	w.continued(w.home, proj, a3, a2, "the session", now.Add(-3*time.Hour))
	w.conversation(w.home, proj, other, "something else", now.Add(-2*time.Hour))
	w.conversation(w.home, proj, child, "a side task", now.Add(-time.Hour))
	w.later = map[string][]string{a1: {a2}}
	w.parents = map[string]string{child: a1} // started by the session when it was on a1
	w.look(now)
	rows := func() map[string]SessionItem {
		t.Helper()
		f := floorOf(w.poll("", 0).Building, proj)
		if f == nil {
			t.Fatal("no floor")
		}
		got := map[string]SessionItem{}
		for _, s := range f.Sessions {
			got[s.ID] = s
		}
		if len(got) != 3 || f.Count != 3 {
			t.Fatalf("rows %+v (count %d)", f.Sessions, f.Count)
		}
		return got
	}
	got := rows()
	if s, ok := got[a3]; !ok || s.Title != "the session" || s.Hidden || len(s.HiddenParts) != 0 {
		t.Fatalf("the session %+v (rows %+v)", s, got)
	}
	if s := got[child]; s.Parent != a3 || s.ParentKind != "spawn" || s.ParentTitle != "the session" {
		t.Fatalf("child %+v", s)
	}

	// Hidden one by one before: the session shows.
	w.hiddenS = []string{a1, a2}
	w.tr.discover(now)
	if s := rows()[a3]; s.Hidden || strings.Join(s.HiddenParts, ",") != a1+","+a2 {
		t.Fatalf("hidden before %+v", s)
	}
	// The session hidden (its row): it stays hidden when it goes on.
	w.hiddenS = []string{a1, a2, a3}
	w.tr.discover(now)
	if s := rows()[a3]; !s.Hidden {
		t.Fatalf("hidden %+v", s)
	}
	if b, _ := os.ReadFile(filepath.Join(w.root, "office.json")); !strings.Contains(string(b), a3) || strings.Contains(string(b), a2) {
		t.Fatalf("office.json %s", b)
	}
	w.continued(w.home, proj, a4, a3, "the session", now)
	w.rescan(now.Add(time.Second))
	got = rows()
	if s, ok := got[a4]; !ok || !s.Hidden || strings.Join(s.HiddenParts, ",") != a1+","+a2+","+a3 {
		t.Fatalf("went on %+v (rows %+v)", s, got)
	}
	// Shown again, with the parts the user hid (as the page asks).
	w.hiddenS = nil
	w.tr.discover(now.Add(2 * time.Second))
	if s := rows()[a4]; s.Hidden {
		t.Fatalf("shown %+v", s)
	}
	// A view pinned to where the session was goes on with it.
	if v := w.poll(a3, 0).View; v == nil || v.ID != a4 {
		t.Fatalf("view %+v", v)
	}
}
