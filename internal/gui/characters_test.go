package gui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"baton/internal/recycle"
)

func TestCharKey(t *testing.T) {
	cases := []struct {
		base, key string
		back, ok  bool
	}{
		{"me", "me", false, true},
		{"ME", "me", false, true},
		{"me-back", "me", true, true},
		{"Claude", "claude", false, true},
		{"claude-work", "claude-work", false, true},
		{"Claude-Work-Back", "claude-work", true, true},
		{"agent", "agent", false, true},
		{"agent-Explore", "agent-explore", false, true},
		{"agent-general-purpose", "agent-general-purpose", false, true},
		{"agent-plugin-reviewer-back", "agent-plugin-reviewer", true, true},
		{"claude-", "", false, false},
		{"agent-한글", "", false, false},
		{"back", "", false, false},
		{"-back", "", false, false},
		{"mee", "", false, false},
		{"claudework", "", false, false},
		{"character", "", false, false},
		{"agent~2", "agent~2", false, true},
		{"Agent-Explore~3-back", "agent-explore~3", true, true},
		{"agent-general-purpose~99", "agent-general-purpose~99", false, true},
		{"agent-explore~1", "", false, false},
		{"agent-explore~02", "", false, false},
		{"agent-explore~100", "", false, false},
		{"agent-explore~", "", false, false},
		{"me~2", "", false, false},
		{"claude~2", "", false, false},
		{"claude-work~2", "", false, false},
	}
	for _, c := range cases {
		key, back, ok := charKey(c.base)
		if key != c.key || back != c.back || ok != c.ok {
			t.Errorf("%q: got %q %v %v, want %q %v %v", c.base, key, back, ok, c.key, c.back, c.ok)
		}
	}
}

func TestCharPose(t *testing.T) {
	cases := []struct {
		base, pose string
		frame      int
		ok         bool
	}{
		{"stand", "stand", 0, true},
		{"Stand", "stand", 0, true},
		{"1", "stand", 1, true},
		{"walk-1", "walk", 1, true},
		{"walk_12", "walk", 12, true},
		{"walk3", "walk", 3, true},
		{"Walk 2", "walk", 2, true},
		{"back", "back", 0, true},
		{"back-walk-2", "back-walk", 2, true},
		{"walk-back-2", "back-walk", 2, true},
		{"sit", "sit", 0, true},
		{"sit-work", "sit-work", 0, true},
		{"work_sit_2", "sit-work", 2, true},
		{"back-sit-read", "back-sit-read", 0, true},
		{"think", "think", 0, true},
		{"talk-1", "talk", 1, true},
		{"wave", "wave", 0, true},
		{"stand-back", "back", 0, true},
		{"sit-walk", "", 0, false},
		{"sit-stand", "", 0, false},
		{"walk-work", "", 0, false},
		{"back-back", "", 0, false},
		{"walk-1-back", "", 0, false},
		{"walk-1234", "", 0, false},
		{"run", "", 0, false},
		{"idle", "", 0, false},
		{"", "stand", 0, true},
	}
	for _, c := range cases {
		pose, frame, ok := charPose(c.base)
		if pose != c.pose || frame != c.frame || ok != c.ok {
			t.Errorf("%q: got %q %d %v, want %q %d %v", c.base, pose, frame, ok, c.pose, c.frame, c.ok)
		}
	}
}

func TestLoadCharFolders(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "characters")
	pic := pngBytes(t)
	writeChars(t, dir, map[string][]byte{"me.png": pic, "me-back.png": pic, "claude.png": pic})
	writeChars(t, filepath.Join(dir, "Claude"), map[string][]byte{
		"stand.png": pic, "walk-1.png": pic, "walk-2.png": pic, "Back_Walk1.png": pic, "sit.png": pic,
		"sit-work-1.png": pic, "run.png": pic, "walk-2.webp": pic, "notes.txt": []byte("x"),
	})
	writeChars(t, filepath.Join(dir, "me"), map[string][]byte{"walk-1.png": pic})
	writeChars(t, filepath.Join(dir, "bob"), map[string][]byte{"stand.png": pic})
	writeChars(t, filepath.Join(dir, "claude-back"), map[string][]byte{"stand.png": pic})
	// Another look of a subagent, a folder and a picture; not of the others.
	writeChars(t, filepath.Join(dir, "Agent-Explore~2"), map[string][]byte{"walk-1.png": pic})
	writeChars(t, dir, map[string][]byte{"agent~3-back.png": pic, "me~2.png": pic})
	writeChars(t, filepath.Join(dir, "claude~2"), map[string][]byte{"stand.png": pic})

	type got struct {
		key, pose string
		frame     int
		skip      string
	}
	all := map[string]got{}
	for _, f := range loadChars(dir) {
		all[f.File] = got{f.Key, f.Pose, f.Frame, f.Skip}
	}
	j := filepath.Join
	want := map[string]got{
		"me.png":                                   {"me", "stand", 0, ""},
		"me-back.png":                              {"me", "back", 0, ""},
		j("me", "walk-1.png"):                      {"me", "walk", 1, ""},
		"claude.png":                               {"claude", "stand", 0, "twice"}, // the folder has a stand
		j("Claude", "stand.png"):                   {"claude", "stand", 0, ""},
		j("Claude", "walk-1.png"):                  {"claude", "walk", 1, ""},
		j("Claude", "walk-2.png"):                  {"claude", "walk", 2, ""},
		j("Claude", "walk-2.webp"):                 {"claude", "walk", 2, "twice"},
		j("Claude", "Back_Walk1.png"):              {"claude", "back-walk", 1, ""},
		j("Claude", "sit.png"):                     {"claude", "sit", 0, ""},
		j("Claude", "sit-work-1.png"):              {"claude", "sit-work", 1, ""},
		j("Claude", "run.png"):                     {"", "", 0, "name"},
		"bob" + string(filepath.Separator):         {"", "", 0, "name"},
		"claude-back" + string(filepath.Separator): {"", "", 0, "name"},
		j("Agent-Explore~2", "walk-1.png"):         {"agent-explore~2", "walk", 1, ""},
		"agent~3-back.png":                         {"agent~3", "back", 0, ""},
		"me~2.png":                                 {"", "", 0, "name"},
		"claude~2" + string(filepath.Separator):    {"", "", 0, "name"},
	}
	for name, w := range want {
		if g, ok := all[name]; !ok {
			t.Errorf("%s: missing", name)
		} else if g != w {
			t.Errorf("%s: %+v, want %+v", name, g, w)
		}
	}
	if len(all) != len(want) {
		t.Errorf("files: %v", all)
	}
	d := charsDigest(dir)
	writeChars(t, filepath.Join(dir, "Claude"), map[string][]byte{"wave.png": pic})
	if charsDigest(dir) == d {
		t.Errorf("digest kept after a new pose")
	}
}

// Characters with every pose, several looks of the subagents among them,
// all come: none is left out for being one too many.
func TestLoadCharsEveryPose(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "characters")
	pic := pngBytes(t)
	rows := []struct {
		pose string
		n    int
	}{{"stand", 1}, {"back", 1}, {"walk", 8}, {"back-walk", 8}, {"sit", 1}, {"back-sit", 1},
		{"work", 1}, {"back-work", 1}, {"sit-work", 4}, {"back-sit-work", 4}, {"read", 1}, {"back-read", 1},
		{"sit-read", 1}, {"back-sit-read", 1}, {"think", 1}, {"back-think", 1}, {"sit-think", 1}, {"back-sit-think", 1},
		{"talk", 8}, {"back-talk", 8}, {"sit-talk", 8}, {"back-sit-talk", 8}, {"wave", 4}, {"back-wave", 4}}
	keys := []string{"agent", "agent~2", "agent~3", "agent~4", "agent~5", "agent-explore", "agent-explore~2", "claude", "me"}
	poses := map[string]byte{}
	for _, r := range rows {
		for i := 1; i <= r.n; i++ {
			name := r.pose
			if r.n > 1 {
				name += "-" + strconv.Itoa(i)
			}
			poses[name+".png"] = 0
		}
	}
	for _, k := range keys {
		files := map[string][]byte{}
		for name := range poses {
			files[name] = pic
		}
		writeChars(t, filepath.Join(dir, k), files)
	}
	got := map[string]int{}
	for _, f := range loadChars(dir) {
		if f.Skip != "" {
			t.Fatalf("%s: left out (%s)", f.File, f.Skip)
		}
		got[f.Key]++
	}
	for _, k := range keys {
		if got[k] != len(poses) {
			t.Errorf("%s: %d pictures, want %d", k, got[k], len(poses))
		}
	}
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.NRGBA{255, 0, 0, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func writeChars(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadChars(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "characters")
	if got := loadChars(dir); got != nil {
		t.Fatalf("no folder: %+v", got)
	}
	if d := charsDigest(dir); d != "" {
		t.Fatalf("no folder: digest %q", d)
	}
	pic := pngBytes(t)
	gif := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	webp := append([]byte("RIFF\x10\x00\x00\x00WEBPVP8 "), make([]byte, 16)...)
	jpg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 16)...)
	writeChars(t, dir, map[string][]byte{
		"me.png":                 pic,
		"me.gif":                 gif,  // the PNG has the name
		"Claude-Work.PNG":        pic,  // any case
		"claude.webp":            webp, //
		"agent-explore-back.jpg": jpg,  //
		"hello.png":              pic,  // no one's name
		"agent.png":              []byte("not a picture at all"),
		"notes.txt":              []byte("ignored"), // not a picture's extension: not listed
		"desktop.ini":            []byte("[.ShellClassInfo]"),
	})
	big := make([]byte, charMaxBytes+1)
	copy(big, pic)
	writeChars(t, dir, map[string][]byte{"claude-big.png": big})

	got := map[string]charFile{}
	for _, f := range loadChars(dir) {
		got[f.File] = f
	}
	want := map[string]struct {
		key  string
		pose string
		mime string
		skip string
	}{
		"me.png":                 {"me", "stand", "image/png", ""},
		"me.gif":                 {"me", "stand", "", "twice"},
		"Claude-Work.PNG":        {"claude-work", "stand", "image/png", ""},
		"claude.webp":            {"claude", "stand", "image/webp", ""},
		"agent-explore-back.jpg": {"agent-explore", "back", "image/jpeg", ""},
		"hello.png":              {"", "", "", "name"},
		"agent.png":              {"agent", "stand", "", "type"},
		"claude-big.png":         {"claude-big", "stand", "", "big"},
	}
	if len(got) != len(want) {
		t.Errorf("files: %d, want %d: %v", len(got), len(want), got)
	}
	for name, w := range want {
		f, ok := got[name]
		if !ok {
			t.Errorf("%s: missing", name)
			continue
		}
		if f.Key != w.key || f.Pose != w.pose || f.Mime != w.mime || f.Skip != w.skip {
			t.Errorf("%s: %+v, want %+v", name, f, w)
		}
		if (f.Skip == "") != (len(f.Data) > 0) {
			t.Errorf("%s: skip %q with %d bytes", name, f.Skip, len(f.Data))
		}
	}
	if !bytes.Equal(got["me.png"].Data, pic) {
		t.Errorf("me.png: data differs")
	}

	// Past the total, the rest wait (in name order).
	was := charMaxTotal
	charMaxTotal = len(pic) + len(jpg) // by name: Claude-Work.PNG, agent-explore-back.jpg, …, claude.webp, …, me.png
	for _, f := range loadChars(dir) {
		switch f.File {
		case "Claude-Work.PNG", "agent-explore-back.jpg":
			if f.Skip != "" {
				t.Errorf("%s: %q under the total", f.File, f.Skip)
			}
		case "claude.webp", "me.png":
			if f.Skip != "many" || f.Data != nil {
				t.Errorf("%s: %+v over the total", f.File, f)
			}
		}
	}
	charMaxTotal = was

	// The digest follows the files.
	d1 := charsDigest(dir)
	if d1 == "" || charsDigest(dir) != d1 {
		t.Fatalf("digest %q", d1)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(filepath.Join(dir, "me.png"), later, later); err != nil {
		t.Fatal(err)
	}
	d2 := charsDigest(dir)
	if d2 == d1 {
		t.Errorf("digest kept after a change")
	}
	writeChars(t, dir, map[string][]byte{"notes2.txt": []byte("x")})
	if charsDigest(dir) != d2 {
		t.Errorf("digest changed for a text file")
	}
	for name := range want {
		_ = os.Remove(filepath.Join(dir, name))
	}
	if d := charsDigest(dir); d != "" {
		t.Errorf("no pictures left: digest %q", d)
	}
}

func TestCharsAPI(t *testing.T) {
	r := newRig(t)
	var opened []string
	r.srv.opt.Open = func(p string) error { opened = append(opened, p); return nil }
	r.login()
	dir := r.paths.Characters()

	state := func() charsInfo {
		_, body := r.do("GET", "/api/state", "", nil)
		var st stateView
		if err := json.Unmarshal([]byte(body), &st); err != nil {
			t.Fatal(err)
		}
		return st.Chars
	}
	if ci := state(); ci.Dir != dir || ci.Digest != "" {
		t.Fatalf("state before: %+v", ci)
	}
	code, body := r.do("GET", "/api/office/characters", "", nil)
	if code != 200 || !bytes.Contains([]byte(body), []byte(`"files":[]`)) {
		t.Fatalf("empty: %d %s", code, body)
	}

	// Open folder makes the folder first.
	if code, b := r.do("POST", "/api/open", `{"what":"characters"}`, nil); code != 200 {
		t.Fatalf("open: %d %s", code, b)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() || len(opened) != 1 || opened[0] != dir {
		t.Fatalf("opened %q (%v)", opened, err)
	}

	pic := pngBytes(t)
	writeChars(t, dir, map[string][]byte{"me.png": pic, "oops.png": pic})
	ci := state()
	if ci.Digest == "" || ci.Digest != charsDigest(dir) {
		t.Fatalf("state after: %+v", ci)
	}
	code, body = r.do("GET", "/api/office/characters", "", nil)
	var resp struct {
		Dir    string     `json:"dir"`
		Digest string     `json:"digest"`
		Files  []charFile `json:"files"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil || code != 200 {
		t.Fatalf("%d %s (%v)", code, body, err)
	}
	if resp.Dir != dir || resp.Digest != ci.Digest || len(resp.Files) != 2 {
		t.Fatalf("response: %+v", resp)
	}
	for _, f := range resp.Files {
		switch f.File {
		case "me.png":
			if f.Key != "me" || f.Skip != "" || !bytes.Equal(f.Data, pic) || f.Mime != "image/png" {
				t.Errorf("me.png: %+v", f)
			}
		case "oops.png":
			if f.Skip != "name" || len(f.Data) != 0 {
				t.Errorf("oops.png: %+v", f)
			}
		default:
			t.Errorf("unexpected %q", f.File)
		}
	}

	// Without a token, nothing.
	r.token = ""
	if code, _ := r.do("GET", "/api/office/characters", "", nil); code != 403 {
		t.Errorf("no token: %d", code)
	}
}

// The window saves a character pose by pose: baton names the files, and
// what they take the place of goes to the Recycle Bin.
func TestCharsSave(t *testing.T) {
	r := newRig(t)
	bin := filepath.Join(t.TempDir(), "bin")
	t.Setenv("BATON_RECYCLE", bin)
	r.login()
	dir := r.paths.Characters()
	me := filepath.Join(dir, "me")
	pic, jpg := pngBytes(t), []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00")
	// Noise: a picture over the 64 KB other requests may be.
	big := image.NewNRGBA(image.Rect(0, 0, 200, 200))
	x := uint32(1)
	for i := range big.Pix {
		x = x*1664525 + 1013904223
		big.Pix[i] = byte(x >> 24)
	}
	var bb bytes.Buffer
	if err := png.Encode(&bb, big); err != nil || bb.Len() < 100<<10 {
		t.Fatalf("noise: %d bytes (%v)", bb.Len(), err)
	}
	writeChars(t, dir, map[string][]byte{"me.png": pic, "me-back.png": pic, "claude.png": pic})
	writeChars(t, me, map[string][]byte{"walk-1.png": pic, "walk-2.png": pic, "walk_3.webp": pic, "sit.png": pic, "notes.txt": []byte("x")})

	save := func(body any) (int, string, []charFile) {
		t.Helper()
		b, _ := json.Marshal(body)
		code, resp := r.do("POST", "/api/office/characters/save", string(b), nil)
		var out struct {
			Files []charFile `json:"files"`
		}
		_ = json.Unmarshal([]byte(resp), &out)
		return code, resp, out.Files
	}
	names := func(d string) []string {
		t.Helper()
		ents, _ := os.ReadDir(d)
		var out []string
		for _, e := range ents {
			out = append(out, e.Name())
		}
		return out
	}
	binned := func() []string {
		t.Helper()
		m, err := recycle.ReadManifest(bin)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range m {
			rel, _ := filepath.Rel(dir, e.From)
			out = append(out, rel)
		}
		sort.Strings(out)
		return out
	}
	type poseReq struct {
		Pose   string   `json:"pose"`
		Frames [][]byte `json:"frames"`
	}

	// Standing and walking: the old standing picture at the top and the old
	// walk, any kind, go; sitting and the note stay.
	code, body, files := save(map[string]any{"key": "me", "poses": []poseReq{
		{"stand", [][]byte{bb.Bytes()}}, {"walk", [][]byte{pic, jpg}}}})
	if code != 200 {
		t.Fatalf("save: %d %s", code, body)
	}
	if got, want := names(me), []string{"notes.txt", "sit.png", "stand.png", "walk-1.png", "walk-2.jpg"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("me\\: %v, want %v", got, want)
	}
	if got, want := binned(), []string{"me.png", `me\walk-1.png`, `me\walk-2.png`, `me\walk_3.webp`}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("binned %v, want %v", got, want)
	}
	if got, _ := os.ReadFile(filepath.Join(me, "stand.png")); !bytes.Equal(got, bb.Bytes()) {
		t.Errorf("stand.png: %d bytes", len(got))
	}
	used := map[string]string{}
	for _, f := range files {
		if f.Skip == "" {
			used[f.File] = f.Key + "/" + f.Pose + "/" + strconv.Itoa(f.Frame)
		}
	}
	if used[`me\stand.png`] != "me/stand/0" || used[`me\walk-2.jpg`] != "me/walk/2" || used["me-back.png"] != "me/back/0" || used["claude.png"] != "claude/stand/0" {
		t.Errorf("answer: %v", used)
	}

	// A pose with no frames goes.
	if code, body, _ := save(map[string]any{"key": "me", "poses": []poseReq{{"sit", nil}, {"back", nil}}}); code != 200 {
		t.Fatalf("drop: %d %s", code, body)
	}
	if _, err := os.Stat(filepath.Join(me, "sit.png")); err == nil {
		t.Errorf("sit.png kept")
	}
	if _, err := os.Stat(filepath.Join(dir, "me-back.png")); err == nil {
		t.Errorf("me-back.png kept")
	}

	// A new character gets its folder; one frame has no number.
	if code, body, _ := save(map[string]any{"key": "agent-explore", "poses": []poseReq{{"back-sit-work", [][]byte{pic}}}}); code != 200 {
		t.Fatalf("new: %d %s", code, body)
	}
	if got := names(filepath.Join(dir, "agent-explore")); fmt.Sprint(got) != "[back-sit-work.png]" {
		t.Errorf("agent-explore\\: %v", got)
	}
	// Its other look, a folder of its own.
	if code, body, files := save(map[string]any{"key": "agent-explore~2", "poses": []poseReq{{"stand", [][]byte{pic}}}}); code != 200 {
		t.Fatalf("another look: %d %s", code, body)
	} else if got := names(filepath.Join(dir, "agent-explore~2")); fmt.Sprint(got) != "[stand.png]" {
		t.Errorf("agent-explore~2\\: %v", got)
	} else {
		n := 0
		for _, f := range files {
			if f.Key == "agent-explore~2" && f.Pose == "stand" && f.Skip == "" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("answer: %+v", files)
		}
	}
	if code, body, _ := save(map[string]any{"key": "agent-explore~2", "reset": true}); code != 200 {
		t.Fatalf("another look, reset: %d %s", code, body)
	}

	// Back to the drawn one: all of it goes, and the folder.
	if code, body, _ := save(map[string]any{"key": "me", "reset": true}); code != 200 {
		t.Fatalf("reset: %d %s", code, body)
	}
	if _, err := os.Stat(me); err == nil {
		t.Errorf("me\\ kept: %v", names(me))
	}
	if got := names(dir); fmt.Sprint(got) != "[agent-explore claude.png]" {
		t.Errorf("left: %v", got)
	}

	// What is refused, changing nothing.
	before := binned()
	for _, c := range []struct {
		body any
		code string
	}{
		{map[string]any{"key": "Me", "poses": []poseReq{{"stand", [][]byte{pic}}}}, "bad_value"},
		{map[string]any{"key": "me-back", "poses": []poseReq{{"stand", [][]byte{pic}}}}, "bad_value"},
		{map[string]any{"key": "bob", "poses": []poseReq{{"stand", [][]byte{pic}}}}, "bad_value"},
		{map[string]any{"key": "me~2", "poses": []poseReq{{"stand", [][]byte{pic}}}}, "bad_value"},
		{map[string]any{"key": "agent~1", "poses": []poseReq{{"stand", [][]byte{pic}}}}, "bad_value"},
		{map[string]any{"key": "me"}, "bad_value"},
		{map[string]any{"key": "me", "poses": []poseReq{{"walk-1", [][]byte{pic}}}}, "bad_value"},
		{map[string]any{"key": "me", "poses": []poseReq{{"walk-back", [][]byte{pic}}}}, "bad_value"},
		{map[string]any{"key": "me", "poses": []poseReq{{"sit-walk", [][]byte{pic}}}}, "bad_value"},
		{map[string]any{"key": "me", "poses": []poseReq{{"stand", [][]byte{pic}}, {"stand", nil}}}, "bad_value"},
		{map[string]any{"key": "me", "poses": []poseReq{{"stand", [][]byte{[]byte("hello")}}}}, "chars_type"},
		{map[string]any{"key": "me", "poses": []poseReq{{"walk", make([][]byte, charSaveMaxFrames+1)}}}, "bad_value"},
		{map[string]any{"key": "me", "extra": 1}, "bad_request"},
	} {
		code, body, _ := save(c.body)
		if code != 400 || !strings.Contains(body, `"code":"`+c.code+`"`) {
			t.Errorf("%v: %d %s", c.body, code, body)
		}
	}
	if _, err := os.Stat(me); err == nil {
		t.Errorf("a refused save made me\\")
	}
	if fmt.Sprint(binned()) != fmt.Sprint(before) {
		t.Errorf("a refused save binned %v", binned())
	}

	// Without a token, nothing.
	r.token = ""
	if code, _, _ := save(map[string]any{"key": "claude", "reset": true}); code != 403 {
		t.Errorf("no token: %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "claude.png")); err != nil {
		t.Errorf("claude.png gone without a token")
	}
}

// A character's name: the first line of name.txt in its folder, shown as
// the office shows it; saved and taken away from the window.
func TestCharNames(t *testing.T) {
	for in, want := range map[string]string{
		"패치":                     "패치",
		"\ufeff  퍼블리 \r\nsecond": "퍼블리",
		"a\tb\u2028c":            "abc",
		"":                       "",
		strings.Repeat("가", 50):  strings.Repeat("가", charNameMax),
		"bad\xffbytes":           "badbytes",
	} {
		if got := cleanCharName(in); got != want {
			t.Errorf("cleanCharName(%q) = %q, want %q", in, got, want)
		}
	}

	r := newRig(t)
	bin := filepath.Join(t.TempDir(), "bin")
	t.Setenv("BATON_RECYCLE", bin)
	r.login()
	dir := r.paths.Characters()
	pic := pngBytes(t)
	writeChars(t, filepath.Join(dir, "claude"), map[string][]byte{"stand.png": pic, "name.txt": []byte("\ufeff패치\r\n")})
	writeChars(t, filepath.Join(dir, "agent~2"), map[string][]byte{"name.txt": []byte("치트")})
	writeChars(t, filepath.Join(dir, "examples", "agent"), map[string][]byte{"name.txt": []byte("no")})
	writeChars(t, filepath.Join(dir, "bob"), map[string][]byte{"name.txt": []byte("no")})
	writeChars(t, filepath.Join(dir, "me"), map[string][]byte{"name.txt": []byte("  \r\n")})
	if got := fmt.Sprint(charNames(dir)); got != "map[agent~2:치트 claude:패치]" {
		t.Errorf("names: %s", got)
	}

	type answer struct {
		Digest string            `json:"digest"`
		Names  map[string]string `json:"names"`
		Files  []charFile        `json:"files"`
	}
	read := func(code int, body string) answer {
		t.Helper()
		var a answer
		if err := json.Unmarshal([]byte(body), &a); err != nil || code != 200 {
			t.Fatalf("%d %s (%v)", code, body, err)
		}
		return a
	}
	save := func(body string) answer {
		t.Helper()
		return read(r.do("POST", "/api/office/characters/save", body, nil))
	}
	first := read(r.do("GET", "/api/office/characters", "", nil))
	if first.Names["claude"] != "패치" || first.Names["agent~2"] != "치트" || len(first.Names) != 2 {
		t.Fatalf("answer: %v", first.Names)
	}

	// A name alone: written, and the digest changes with it.
	a := save(`{"key":"agent","name":"  퍼블리\n"}`)
	if a.Names["agent"] != "퍼블리" || a.Digest == first.Digest {
		t.Errorf("named: %v %s", a.Names, a.Digest)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "agent", charNameFile)); string(b) != "퍼블리\r\n" {
		t.Errorf("agent\\name.txt: %q", b)
	}

	// Back to the drawn one: the pictures go, the name stays.
	a = save(`{"key":"claude","reset":true}`)
	if a.Names["claude"] != "패치" {
		t.Errorf("reset took the name: %v", a.Names)
	}
	if _, err := os.Stat(filepath.Join(dir, "claude", "stand.png")); err == nil {
		t.Errorf("reset left stand.png")
	}
	// An empty name: name.txt to the bin, and the empty folder goes.
	a = save(`{"key":"claude","name":""}`)
	if _, ok := a.Names["claude"]; ok {
		t.Errorf("unnamed: %v", a.Names)
	}
	if _, err := os.Stat(filepath.Join(dir, "claude")); err == nil {
		t.Errorf("claude\\ kept")
	}
	if m, _ := recycle.ReadManifest(bin); len(m) != 2 {
		t.Errorf("binned %+v", m)
	}
	// A name for no one, refused.
	if code, body := r.do("POST", "/api/office/characters/save", `{"key":"bob","name":"x"}`, nil); code != 400 {
		t.Errorf("bob: %d %s", code, body)
	}
	// Only names: the state's digest is still not "".
	_ = save(`{"key":"agent","name":"퍼블리"}`)
	for _, k := range []string{"agent~2", "me"} {
		_ = os.RemoveAll(filepath.Join(dir, k))
	}
	if charsDigest(dir) == "" {
		t.Errorf("names alone: no digest")
	}
}

// The examples: baton's drawn people as sheets, laid out with a folder of
// poses each, which the office passes over and a copy of which is a
// character.
func TestCharExamples(t *testing.T) {
	// The sheets are as office.js draws them now (go run ./tools/charexamples).
	js, err := fs.ReadFile(webFS, "web/office.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)const SAMPLE_POSES = \[(.*?)\];`).FindSubmatch(js)
	if m == nil {
		t.Fatal("office.js has no SAMPLE_POSES")
	}
	var want []string
	frames := 0
	for _, p := range regexp.MustCompile(`\['([a-z-]+)', (\d+)\]`).FindAllSubmatch(m[1], -1) {
		want = append(want, string(p[1])+"/"+string(p[2]))
		n, _ := strconv.Atoi(string(p[2]))
		frames += n
	}
	for _, k := range charExampleKeys {
		data, err := charExampleFS.ReadFile("examples/" + k + ".png")
		if err != nil {
			t.Fatal(err)
		}
		meta, err := sheetMeta(data)
		if err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		var got []string
		for r := range meta.Rows {
			pose, n, err := meta.pose(r)
			if err != nil {
				t.Fatalf("%s: %v", k, err)
			}
			got = append(got, pose+"/"+strconv.Itoa(n))
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s.png's rows %v, office.js's %v: go run ./tools/charexamples", k, got, want)
		}
	}

	dir := filepath.Join(t.TempDir(), "characters")
	if err := charExamples(dir); err != nil {
		t.Fatal(err)
	}
	ex := filepath.Join(dir, charExamplesName)
	for _, k := range charExampleKeys {
		ents, err := os.ReadDir(filepath.Join(ex, k))
		if err != nil || len(ents) != frames {
			t.Fatalf("%s\\: %d files, want %d (%v)", k, len(ents), frames, err)
		}
		for _, name := range []string{"stand.png", "walk-1.png", "walk-8.png", "back-sit-work-4.png", "wave-4.png"} {
			f, err := os.Open(filepath.Join(ex, k, name))
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(f)
			f.Close()
			if err != nil || img.Bounds().Dx() != 80 || img.Bounds().Dy() != 128 {
				t.Fatalf("%s\\%s: %v (%v)", k, name, img.Bounds(), err)
			}
			drawn := false
			for y := 0; y < 128 && !drawn; y++ {
				for x := 0; x < 80; x++ {
					if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
						drawn = true
						break
					}
				}
			}
			if !drawn {
				t.Errorf("%s\\%s is empty", k, name)
			}
		}
		if _, err := os.Stat(filepath.Join(ex, k+"-sheet.png")); err != nil {
			t.Error(err)
		}
	}
	readme, err := os.ReadFile(filepath.Join(ex, "README.txt"))
	if err != nil || !bytes.Contains(readme, []byte("back-walk-1 … back-walk-8,")) || !bytes.Contains(readme, []byte("예시 캐릭터")) {
		t.Errorf("README.txt: %v\n%s", err, readme)
	}

	// The office passes over them.
	if got := loadChars(dir); len(got) != 0 {
		t.Errorf("examples read as characters: %v", got[0].File)
	}
	if d := charsDigest(dir); d != "" {
		t.Errorf("digest %q with only the examples", d)
	}

	// Laid out once: again only when they differ.
	stand := filepath.Join(ex, "me", "stand.png")
	_ = os.WriteFile(stand, []byte("mine"), 0o600)
	if err := charExamples(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(stand); string(b) != "mine" {
		t.Errorf("written again although the same")
	}
	_ = os.WriteFile(filepath.Join(ex, ".baton"), []byte("older"), 0o600)
	if err := charExamples(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(stand); string(b) == "mine" {
		t.Errorf("not written again for another baton's")
	}

	// A copy of one is a character, every frame of it.
	if err := os.CopyFS(filepath.Join(dir, "claude"), os.DirFS(filepath.Join(ex, "claude"))); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range loadChars(dir) {
		if f.Key != "claude" || f.Skip != "" || f.Mime != "image/png" {
			t.Fatalf("%+v", f)
		}
		n++
	}
	if n != frames {
		t.Errorf("claude\\: %d frames used, want %d", n, frames)
	}
}

// Settings' button for the examples lays them out and opens their folder.
func TestCharExamplesOpen(t *testing.T) {
	r := newRig(t)
	var opened []string
	r.srv.opt.Open = func(p string) error { opened = append(opened, p); return nil }
	r.login()
	dir := r.paths.Characters()
	if code, b := r.do("POST", "/api/open", `{"what":"character-examples"}`, nil); code != 200 {
		t.Fatalf("open: %d %s", code, b)
	}
	ex := filepath.Join(dir, charExamplesName)
	if len(opened) != 1 || opened[0] != ex {
		t.Fatalf("opened %q", opened)
	}
	if _, err := os.Stat(filepath.Join(ex, "claude", "walk-1.png")); err != nil {
		t.Fatal(err)
	}
	// Open folder lays them out too.
	_ = os.RemoveAll(ex)
	if code, b := r.do("POST", "/api/open", `{"what":"characters"}`, nil); code != 200 || opened[1] != dir {
		t.Fatalf("open: %d %s %q", code, b, opened)
	}
	if _, err := os.Stat(filepath.Join(ex, "me-sheet.png")); err != nil {
		t.Fatal(err)
	}
}
