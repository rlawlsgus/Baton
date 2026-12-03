package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"baton/internal/fsx"
)

// TrustKey is how claude keys a folder in .claude.json "projects": the cwd
// string exactly as the process got it, with '\' turned into '/'. Drive-letter
// and path case matter; a trailing slash or an 8.3 short path does not match.
func TrustKey(cwd string) string {
	return strings.ReplaceAll(cwd, `\`, "/")
}

func claudeJSON(profileDir string) string { return filepath.Join(profileDir, ".claude.json") }

func readClaudeJSON(profileDir string) (map[string]any, error) {
	data, err := os.ReadFile(claudeJSON(profileDir))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(fsx.StripBOM(data)))
	dec.UseNumber() // keep large integers (timestamps) byte-exact
	m := map[string]any{}
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	return m, nil
}

// OAuthIdentity is the claude.ai account a config folder was last signed in
// as, from the oauthAccount Claude Code keeps in its .claude.json: the
// account and organization ids (lower case) and the email address. They are
// the ids the Claude desktop app names its per-account folders after. No
// token is in that file, and nothing else is kept.
func OAuthIdentity(dir string) (accountUUID, orgUUID, email string) {
	o := oauthAccount(dir)
	return strings.ToLower(o.account), strings.ToLower(o.org), o.email
}

// OAuthOrg is the organization the Claude Code of config folder dir is
// signed in to: its id (lower case) and name.
func OAuthOrg(dir string) (orgUUID, name string) {
	o := oauthAccount(dir)
	return strings.ToLower(o.org), o.orgName
}

// signedIn is what oauthAccount says of the account Claude Code is signed
// in to.
type signedIn struct{ account, org, orgName, email string }

// signedInRead keeps the last oauthAccount read of each .claude.json, by
// file size and time: the window asks for it every poll, and the file can
// be large.
var signedInRead struct {
	sync.Mutex
	m map[string]signedInFile
}

type signedInFile struct {
	size int64
	mod  time.Time
	o    signedIn
}

func oauthAccount(dir string) signedIn {
	path := claudeJSON(dir)
	fi, err := os.Stat(path)
	if err != nil {
		return signedIn{}
	}
	signedInRead.Lock()
	c, ok := signedInRead.m[path]
	signedInRead.Unlock()
	if ok && c.size == fi.Size() && c.mod.Equal(fi.ModTime()) {
		return c.o
	}
	m, err := readClaudeJSON(dir)
	if err != nil {
		return signedIn{} // being written: read again next time
	}
	o, _ := m["oauthAccount"].(map[string]any)
	str := func(k string) string {
		s, _ := o[k].(string)
		return strings.TrimSpace(s)
	}
	v := signedIn{account: str("accountUuid"), org: str("organizationUuid"), orgName: str("organizationName"), email: str("emailAddress")}
	signedInRead.Lock()
	if signedInRead.m == nil || len(signedInRead.m) > 100 {
		signedInRead.m = map[string]signedInFile{}
	}
	signedInRead.m[path] = signedInFile{fi.Size(), fi.ModTime(), v}
	signedInRead.Unlock()
	return v
}

// TrustKeys lists the .claude.json keys claude accepts as trusting cwd,
// nearest first. Inside a git repository claude only looks from cwd up to the
// repository root (and, for a worktree, the main repository's root); outside
// one it looks all the way up to the drive root.
func TrustKeys(cwd string) []string {
	root, mainRoot := gitRoots(cwd)
	var keys []string
	stop := ""
	if root != "" {
		stop = TrustKey(root)
	}
	for key := TrustKey(cwd); key != ""; key = parentKey(key) {
		keys = append(keys, key)
		if stop != "" && key == stop {
			break
		}
	}
	if mainRoot != "" {
		keys = append(keys, TrustKey(mainRoot))
	}
	return keys
}

// gitRoots finds the repository containing dir: the folder holding ".git",
// and when ".git" is a file (a linked worktree) the main repository's root.
// Paths keep dir's own spelling so they compare with claude's keys.
func gitRoots(dir string) (root, mainRoot string) {
	d := filepath.Clean(dir)
	for {
		fi, err := os.Lstat(filepath.Join(d, ".git"))
		if err == nil {
			if !fi.IsDir() {
				mainRoot = mainWorktreeRoot(filepath.Join(d, ".git"))
			}
			return d, mainRoot
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", ""
		}
		d = parent
	}
}

func mainWorktreeRoot(gitFile string) string {
	data, err := os.ReadFile(gitFile)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(data))
	gitdir, ok := strings.CutPrefix(line, "gitdir:")
	if !ok {
		return ""
	}
	gitdir = filepath.Clean(strings.TrimSpace(gitdir))
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(filepath.Dir(gitFile), gitdir)
	}
	// <main>\.git\worktrees\<name>
	sep := string(filepath.Separator)
	if i := strings.LastIndex(strings.ToLower(gitdir), strings.ToLower(sep+".git"+sep+"worktrees"+sep)); i > 0 {
		return gitdir[:i]
	}
	return ""
}

// IsTrusted reports whether claude would start in cwd under this profile
// without asking "Do you trust this folder?".
func IsTrusted(profileDir, cwd string) bool {
	m, err := readClaudeJSON(profileDir)
	if err != nil {
		return false
	}
	projects, _ := m["projects"].(map[string]any)
	for _, key := range TrustKeys(cwd) {
		if p, ok := projects[key].(map[string]any); ok {
			if v, _ := p["hasTrustDialogAccepted"].(bool); v {
				return true
			}
		}
	}
	return false
}

func parentKey(key string) string {
	k := strings.TrimSuffix(key, "/")
	i := strings.LastIndex(k, "/")
	if i < 0 {
		return ""
	}
	if i == 2 && k[1] == ':' { // "C:/x" -> "C:/"
		if len(k) == 3 {
			return ""
		}
		return k[:3]
	}
	return k[:i]
}

// SeedResult says what SeedProfile changed.
type SeedResult struct {
	Onboarding bool
	Trust      bool
}

// SeedProfile makes a profile launchable without first-run dialogs in cwd:
// it can mark onboarding complete and trust cwd. Without this an unattended
// relaunch stops on the trust dialog, whose default answer exits claude. Mark
// onboarding only while no claude session uses the profile (TrustFolder may
// run while one does); every other key is kept, and claude's own config lock
// is held while writing.
func SeedProfile(profileDir, cwd string, onboarding, trust bool) (SeedResult, error) {
	var res SeedResult
	unlock, err := lockClaudeConfig(profileDir)
	if err != nil {
		return res, err
	}
	defer unlock()
	m, err := readClaudeJSON(profileDir)
	if err != nil {
		return res, err
	}
	if v, _ := m["hasCompletedOnboarding"].(bool); onboarding && !v {
		m["hasCompletedOnboarding"] = true
		res.Onboarding = true
	}
	if trust && !IsTrusted(profileDir, cwd) {
		projects, _ := m["projects"].(map[string]any)
		if projects == nil {
			projects = map[string]any{}
		}
		key := TrustKey(cwd)
		entry, _ := projects[key].(map[string]any)
		if entry == nil {
			entry = map[string]any{}
		}
		entry["hasTrustDialogAccepted"] = true
		projects[key] = entry
		m["projects"] = projects
		res.Trust = true
	}
	if !res.Onboarding && !res.Trust {
		return res, nil
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return res, err
	}
	return res, fsx.WriteFileAtomic(claudeJSON(profileDir), append(data, '\n'), 0o600)
}

// TrustFolder marks cwd trusted in the profile and changes nothing else. It
// may run while a claude uses the profile: claude saves .claude.json under
// the same lock, applying its change to the file as it is on disk then and
// keeping the projects it did not touch, so the entry is not lost.
func TrustFolder(profileDir, cwd string) (bool, error) {
	res, err := SeedProfile(profileDir, cwd, false, true)
	return res.Trust, err
}

// lockClaudeConfig takes the lock claude itself uses for .claude.json (a
// "<file>.lock" directory, proper-lockfile style; stale after 10 s).
func lockClaudeConfig(profileDir string) (func(), error) {
	lock := claudeJSON(profileDir) + ".lock"
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := os.Mkdir(lock, 0o700)
		if err == nil {
			return func() { os.Remove(lock) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if fi, serr := os.Stat(lock); serr == nil && time.Since(fi.ModTime()) > 10*time.Second {
			os.Remove(lock) // left behind by a crashed writer
			continue
		}
		if time.Now().After(deadline) {
			return nil, errors.New("claude is writing " + claudeJSON(profileDir) + "; try again")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// ProfileHasTranscripts reports whether conversation data lives in this
// profile: transcripts (a conversation stays in the profile that started it,
// even after other accounts continue it) or per-session folders such as saved
// tool outputs and subagent logs that transcripts elsewhere point to.
func ProfileHasTranscripts(profileDir string) bool {
	if m, _ := filepath.Glob(filepath.Join(profileDir, "projects", "*", "*.jsonl")); len(m) > 0 {
		return true
	}
	for _, sub := range []string{"tool-results", "subagents"} {
		if m, _ := filepath.Glob(filepath.Join(profileDir, "projects", "*", "*", sub)); len(m) > 0 {
			return true
		}
	}
	return false
}
