package office

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A worktree is found whatever the case of its letters, also after letters
// whose lower case is longer or shorter (İ, ẞ): the project is cut where the
// worktrees folder begins in the path itself.
func TestProjectFolderLetters(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`C:\İstanbul\Proj\.claude\worktrees\a`, `C:\İstanbul\Proj`},
		{`C:\ẞtraße\İİ\.CLAUDE\WorkTrees\b\sub`, `C:\ẞtraße\İİ`},
		{`C:\İ\.claude\worktrees-old\a`, `C:\İ\.claude\worktrees-old\a`},
		{`\\server\share\Proj\.claude\worktrees\c`, `\\server\share\Proj`},
	} {
		if got := projectFolder(c.in); got != c.want {
			t.Errorf("projectFolder(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// Floors held by worktrees go to their project: the lowest number, unless
// the project has one; the others are free again. Other floors stay.
func TestRekeyWorktrees(t *testing.T) {
	proj, other := `c:\work\proj`, `c:\work\other`
	wt := func(n string) string { return proj + `\.claude\worktrees\` + n }
	f := &floors{m: map[string]int{other: 1, wt("a"): 5, wt("b"): 3}}
	if !f.rekey(projectKey) || len(f.m) != 2 || f.m[proj] != 3 || f.m[other] != 1 {
		t.Fatalf("no number of its own: %v", f.m)
	}
	f = &floors{m: map[string]int{proj: 4, wt("a"): 2}}
	if !f.rekey(projectKey) || len(f.m) != 1 || f.m[proj] != 4 {
		t.Fatalf("a number of its own: %v", f.m)
	}
	if f.rekey(projectKey) {
		t.Fatal("moved again")
	}
}

// A project whose only conversations left are in its worktrees keeps its
// floor number when they are out of the office's list (older than the newest
// 200): it is not vacant. A folder beside the worktrees one is no worktree.
func TestVacantWorktree(t *testing.T) {
	w := newWorld(t)
	now := time.Now()
	proj := filepath.Join(w.root, "Proj")
	w.look(now) // nothing yet: the office knows no conversation
	key := projectKey(proj)
	vacant := func() bool {
		w.tr.mu.Lock()
		defer w.tr.mu.Unlock()
		return w.tr.vacant(key)
	}
	if !vacant() {
		t.Fatal("a project with no conversations is not vacant")
	}
	beside := w.conversation(w.prof, filepath.Join(proj, ".claude", "worktrees-old", "x"), "aaaaaaaa-0000-4000-8000-000000000001", "old", now)
	if !vacant() {
		t.Fatal("a folder beside the worktrees one kept the number")
	}
	p := w.conversation(w.home, filepath.Join(proj, ".claude", "worktrees", "fix-1", "sub"), "bbbbbbbb-0000-4000-8000-000000000002", "fix", now)
	if vacant() {
		t.Fatal("a worktree's conversation did not keep the number")
	}
	for _, f := range []string{p, beside} {
		if err := os.Remove(f); err != nil {
			t.Fatal(err)
		}
	}
	if !vacant() {
		t.Fatal("still not vacant with every conversation gone")
	}
}

// A worktree session's view names its project (Project), on the project's
// floor; a session in the project itself has none. Hiding the project's floor
// hides the worktree's sessions too, and follow mode skips them.
func TestWorktreeViewAndHiddenFloor(t *testing.T) {
	w := newWorld(t)
	now := time.Now()
	proj := filepath.Join(w.root, "Proj")
	tree := filepath.Join(proj, ".claude", "worktrees", "side-1")
	const parent, child = "aaaaaaaa-0000-4000-8000-000000000001", "cccccccc-0000-4000-8000-000000000002"
	w.conversation(w.home, proj, parent, "the parent", now.Add(-time.Hour))
	w.conversation(w.home, tree, child, "a side task", now)
	w.look(now)
	cv, pv := w.poll(child, 0).View, w.poll(parent, 0).View
	if cv == nil || pv == nil || cv.Project != proj || cv.Path != tree || pv.Project != "" || cv.Floor == 0 || cv.Floor != pv.Floor {
		t.Fatalf("child view %+v\nparent view %+v", cv, pv)
	}
	w.hiddenF = []string{ProjectKey(tree)} // the page sends the floor's path; any folder of it names the floor
	w.tr.discover(now.Add(time.Second))
	r := w.poll("", 0)
	f := floorOf(r.Building, proj)
	if f == nil || !f.Hidden || len(r.Building.Floors) != 1 {
		t.Fatalf("floors %+v", r.Building.Floors)
	}
	w.tr.mu.Lock()
	hid, follow := w.tr.hidden(child), w.tr.follow
	w.tr.mu.Unlock()
	if !hid || follow != "" {
		t.Fatalf("hidden %v, following %q", hid, follow)
	}
}

// Two sessions that went on apart from one conversation show as one row (its
// newest). Only an archived row hides it: the other session archived does
// not hide the row that is not.
func TestArchivedBranch(t *testing.T) {
	w := newWorld(t)
	now := time.Now()
	proj := filepath.Join(w.root, "proj")
	const (
		e = "eeeeeeee-0000-4000-8000-000000000001"
		a = "aaaaaaaa-0000-4000-8000-000000000002"
		b = "bbbbbbbb-0000-4000-8000-000000000003"
	)
	w.conversation(w.home, proj, e, "the start", now.Add(-5*time.Hour))
	pa := w.conversation(w.home, proj, a, "one way", now.Add(-3*time.Hour))
	// b written after a, but before a was archived: not used since by the
	// archive's time, yet not archived itself.
	w.conversation(w.home, proj, b, "the other way", now.Add(-3*time.Hour+30*time.Second))
	w.later = map[string][]string{e: {a, b}}
	at := now.Add(-3*time.Hour + time.Minute)
	w.archived = map[string]time.Time{e: at, a: at} // a archived (with what it went on from)
	w.look(now)
	row := func(why string) SessionItem {
		t.Helper()
		f := floorOf(w.poll("", 0).Building, proj)
		if f == nil || len(f.Sessions) != 1 {
			t.Fatalf("%s: floor %+v", why, f)
		}
		return f.Sessions[0]
	}
	if s := row("b newest"); s.ID != b || s.Hidden || s.Archived {
		t.Fatalf("the row not archived is hidden: %+v", s)
	}
	// a the newest, as its time says (written just before it was archived).
	if err := os.Chtimes(pa, at.Add(-10*time.Second), at.Add(-10*time.Second)); err != nil {
		t.Fatal(err)
	}
	w.conversation(w.home, proj, b, "the other way", now.Add(-4*time.Hour))
	w.rescan(now.Add(time.Second))
	if s := row("a newest"); s.ID != a || !s.Hidden || !s.Archived {
		t.Fatalf("the archived row shows: %+v", s)
	}
	if strings.Contains(w.poll("", 0).Building.Floors[0].Sessions[0].ID, b) {
		t.Fatal("b listed apart")
	}
}
