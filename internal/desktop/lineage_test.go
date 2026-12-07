package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// The desktop app's records say which conversations a session went on in,
// in the lists of every account (also one none of baton's): the ones it was
// on before (and the oldest of them, kept apart), the one before a /clear
// and one it shows only the history of. An archived session brought back
// is on unarchivedCliSessionId. baton's threads say it too. What is no
// record, or names no conversation, says nothing.
func TestLineage(t *testing.T) {
	r := newRig(t)
	id := func(n byte) string { return "c0000000-0000-4000-8000-00000000000" + string(n) }
	r.writeJSON(filepath.Join(r.placeDir(keyA), "local_a.json"), map[string]any{"sessionId": "local_a", "cliSessionId": id('3'),
		"priorCliSessionIds": []string{id('1'), id('2')}, "overflowCliSessionIds": []string{id('0')},
		"preClearCliSessionId": id('4'), "historyOnlyCliSessionId": id('5')})
	// Another account's list went on apart from the same earlier one.
	r.writeJSON(filepath.Join(r.placeDir(keyB), "local_b.json"), map[string]any{"sessionId": "local_b", "cliSessionId": id('9'),
		"priorCliSessionIds": []string{id('2')}})
	r.writeJSON(filepath.Join(r.placeDir(keyX), "local_x.json"), map[string]any{"sessionId": "local_x",
		"unarchivedCliSessionId": id('7'), "priorCliSessionIds": []string{id('6')}})
	// Says nothing: no conversation now, not a record, ids that are none,
	// itself, a half-written record, a list of something else.
	r.writeJSON(filepath.Join(r.placeDir(keyA), "local_none.json"), map[string]any{"sessionId": "local_none", "priorCliSessionIds": []string{id('8')}})
	r.writeJSON(filepath.Join(r.placeDir(keyA), "scheduled-tasks.json"), map[string]any{"cliSessionId": id('8'), "priorCliSessionIds": []string{id('8')}})
	r.writeJSON(filepath.Join(r.placeDir(keyA), "local_bad.json"), map[string]any{"cliSessionId": "nope", "priorCliSessionIds": []any{3, "x", id('3')}})
	r.writeJSON(filepath.Join(r.placeDir(keyA), "local_self.json"), map[string]any{"cliSessionId": id('8'), "priorCliSessionIds": []string{id('8')}})
	must(t, os.WriteFile(filepath.Join(r.placeDir(keyA), "local_half.json.tmp"), []byte(`{"cliSessionId":"`+id('8')+`","priorCliSessionIds":["`+id('0')+`"]}`), 0o600))
	must(t, os.WriteFile(r.d.IndexPath, []byte(`{"schema":1,"threads":[{"session":"`+sid2+`","prior":["`+sid+`"]}]}`), 0o600))

	got := r.d.Lineage()
	for _, v := range got {
		slices.Sort(v)
	}
	want := map[string][]string{
		id('0'): {id('3')}, id('1'): {id('3')}, id('2'): {id('3'), id('9')}, id('4'): {id('3')}, id('5'): {id('3')},
		id('6'): {id('7')}, sid: {sid2},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	for k, v := range want {
		if !slices.Equal(got[k], v) {
			t.Fatalf("%s: %v, want %v (all: %v)", k, got[k], v, got)
		}
	}
}

// A session the desktop app started from another names it in spawnedFrom:
// each of its conversations (the one it is on and the earlier ones) has the
// conversation the one that started it is on now as its parent, whichever
// account's list either is in. A starter that is gone, or a spawnedFrom of
// another shape, says nothing.
func TestSpawns(t *testing.T) {
	r := newRig(t)
	id := func(n byte) string { return "d0000000-0000-4000-8000-00000000000" + string(n) }
	r.writeJSON(filepath.Join(r.placeDir(keyA), "local_p.json"), map[string]any{"sessionId": "local_p", "cliSessionId": id('1'),
		"priorCliSessionIds": []string{id('0')}})
	r.writeJSON(filepath.Join(r.placeDir(keyB), "local_c.json"), map[string]any{"sessionId": "local_c", "cliSessionId": id('3'),
		"priorCliSessionIds": []string{id('2')}, "spawnedFrom": map[string]any{"sessionId": "local_p", "taskId": "t1", "sideSession": true}})
	r.writeJSON(filepath.Join(r.placeDir(keyA), "local_g.json"), map[string]any{"sessionId": "local_g", "cliSessionId": id('4'),
		"spawnedFrom": map[string]any{"sessionId": "local_gone"}})
	r.writeJSON(filepath.Join(r.placeDir(keyA), "local_odd.json"), map[string]any{"sessionId": "local_odd", "cliSessionId": id('5'),
		"spawnedFrom": "local_p"})
	got := r.d.Spawns()
	want := map[string]string{id('3'): id('1'), id('2'): id('1')}
	if len(got) != len(want) || got[id('3')] != id('1') || got[id('2')] != id('1') {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A session archived in the desktop app, in any account's list, has each of
// its conversations archived, at the record's archiveSetAtMs (or
// archivedInTerminalAtMs, the later of the two); a record without either was
// archived when its file was written. The latest archive counts. A session
// not archived, or brought back, says nothing.
func TestArchived(t *testing.T) {
	r := newRig(t)
	id := func(n byte) string { return "e0000000-0000-4000-8000-00000000000" + string(n) }
	at := time.Date(2026, 12, 7, 3, 37, 58, 0, time.UTC)
	r.writeJSON(filepath.Join(r.placeDir(keyA), "local_a.json"), map[string]any{"sessionId": "local_a", "cliSessionId": id('2'),
		"priorCliSessionIds": []string{id('1')}, "isArchived": true, "archiveSetAtMs": at.UnixMilli()})
	// Archived again later in another list, from a terminal.
	r.writeJSON(filepath.Join(r.placeDir(keyB), "local_a2.json"), map[string]any{"sessionId": "local_a2", "cliSessionId": id('2'),
		"isArchived": true, "archiveSetAtMs": at.Add(-time.Hour).UnixMilli(), "archivedInTerminalAtMs": at.Add(time.Hour).UnixMilli()})
	old := filepath.Join(r.placeDir(keyA), "local_old.json")
	r.writeJSON(old, map[string]any{"sessionId": "local_old", "cliSessionId": id('3'), "isArchived": true})
	written := at.Add(-24 * time.Hour)
	must(t, os.Chtimes(old, written, written))
	r.writeJSON(filepath.Join(r.placeDir(keyA), "local_on.json"), map[string]any{"sessionId": "local_on", "cliSessionId": id('4'),
		"isArchived": false, "archiveSetAtMs": at.UnixMilli()})
	r.writeJSON(filepath.Join(r.placeDir(keyA), "local_back.json"), map[string]any{"sessionId": "local_back",
		"unarchivedCliSessionId": id('5'), "isArchived": false})

	got := r.d.Archived()
	want := map[string]time.Time{id('1'): at, id('2'): at.Add(time.Hour), id('3'): written}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if !got[k].Equal(v) {
			t.Fatalf("%s: %v, want %v (all: %v)", k, got[k], v, got)
		}
	}
}
