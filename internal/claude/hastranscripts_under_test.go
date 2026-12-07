package claude

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// HasTranscriptsUnder finds a conversation that ran in a folder in the one
// given (a project's worktrees), whatever the case, also a folder whose name
// claude cut (a long path); not one in the folder itself, nor one beside it
// whose name only starts the same.
func TestHasTranscriptsUnder(t *testing.T) {
	root := t.TempDir()
	write := func(cfg, cwd, sid string) string {
		folder := ProjectSlug(cwd)
		if len(folder) > slugMax {
			folder = folder[:slugMax] + "-1a2b3c"
		}
		p := filepath.Join(cfg, "projects", folder, sid+".jsonl")
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		_ = os.WriteFile(p, []byte(`{"type":"user","cwd":`+strconv.Quote(cwd)+`,"message":{"role":"user","content":"hi"}}`+"\n"), 0o600)
		return p
	}
	home := filepath.Join(root, "home")
	proj := filepath.Join(root, "Proj")
	trees := filepath.Join(proj, ".claude", "worktrees")
	write(home, proj, "11111111-2222-4333-8444-000000000001")
	write(home, filepath.Join(proj, ".claude", "worktrees-old", "x"), "11111111-2222-4333-8444-000000000002")
	write(home, trees, "11111111-2222-4333-8444-000000000003")
	if HasTranscriptsUnder([]string{home}, trees) {
		t.Fatal("found one in the folder itself or beside it")
	}
	p := write(home, filepath.Join(trees, "fix-1"), "11111111-2222-4333-8444-000000000004")
	if !HasTranscriptsUnder([]string{home}, trees) || !HasTranscriptsUnder([]string{home}, strings.ToLower(trees)) {
		t.Fatal("the worktree's conversation was not found")
	}
	if HasTranscriptsUnder(nil, trees) || HasTranscriptsUnder([]string{home}, "") {
		t.Fatal("found one with nowhere to look")
	}
	_ = os.Remove(p)
	long := filepath.Join(trees, strings.Repeat("deep", 60))
	write(home, long, "11111111-2222-4333-8444-000000000005")
	if !HasTranscriptsUnder([]string{home}, trees) {
		t.Fatal("a worktree whose folder name was cut was not found")
	}
}
