package gui

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"baton/internal/fsx"
	"baton/internal/recycle"
)

// The office's own characters: image files the user puts in baton's
// characters folder take the place of the people the office draws. The
// page (office.js) cuts each out of a plain background, trims it and draws
// it as tall as the drawn people, so any size will do. A name says whom:
//
//	me                 the user
//	claude             every Claude
//	claude-<account>   Claude on that baton account
//	agent              every subagent
//	agent-<type>       a subagent of that type (agent-explore)
//
// A subagent's character may have other looks: agent~2, agent-explore~3 …
// (up to ~99). The office gives each subagent of a kind one of them, the
// one fewest of those there have, so that several look different.
//
// One picture is <name>.png (and <name>-back.png, seen from behind). A
// folder <name>\ holds a character's poses, as a game's sprites: each file
// is named for a pose (charPose), with a number for each frame of a moving
// one: stand.png, walk-1.png … walk-4.png, sit.png, back-sit.png, work-1.png.
//
// PNG, WebP, GIF (its first frame) or JPEG; the names' letters in any case.
//
// A character's folder may hold its name too, the first line of name.txt:
// the office calls the person by it (Claude, the user, a subagent's kind
// otherwise).
//
// Settings has a window for them too (Office characters → Edit): it sends a
// character's pictures pose by pose, a sprite sheet already cut into its
// frames, and its name, and baton names the files (apiOfficeCharsSave).

const (
	charMaxBytes = 5 << 20 // a file
	charMaxFiles = 4096    // image files looked at: some fifty characters with every pose
)

// charMaxTotal: what all the pictures may come to together (a var: tests
// make it smaller).
var charMaxTotal = 128 << 20

// charNameFile: a character's name, in its folder; charNameMax: its letters.
const (
	charNameFile = "name.txt"
	charNameMax  = 40
)

var charExts = map[string]int{".png": 0, ".webp": 1, ".gif": 2, ".jpg": 3, ".jpeg": 4}

// charRest: what may follow claude- or agent- (office.js makes an account or
// an agent type into these letters the same way).
var charRest = regexp.MustCompile(`^[a-z0-9._-]+$`)

// charVariant: another look of a subagent's character, ~2 to ~99.
var charVariant = regexp.MustCompile(`^(agent(?:-[a-z0-9._-]+)?)~(?:[2-9]|[1-9][0-9])$`)

type charFile struct {
	File  string `json:"file"`            // its path in the folder: me.png, claude\walk-1.png
	Key   string `json:"key,omitempty"`   // me, claude, claude-<account>, agent or agent-<type>
	Pose  string `json:"pose,omitempty"`  // stand, walk, back-sit-work, … (charPose)
	Frame int    `json:"frame,omitempty"` // its place among the pose's frames
	Mime  string `json:"mime,omitempty"`
	Data  []byte `json:"data,omitempty"` // base64 in JSON
	// Skip says why it is not used: name (no one has it, or no pose),
	// type (not a picture), big (over 5 MB), twice (another file is the
	// same pose) or many (the pictures before it came to 128 MB).
	Skip string `json:"skip,omitempty"`
	rank int
}

type charsInfo struct {
	Dir    string `json:"dir"`
	Digest string `json:"digest"` // changes with the files; "" when there are none
}

// charKey reads whom a file is for from its name (without the extension):
// back is the -back at its end.
func charKey(base string) (key string, back, ok bool) {
	key = strings.ToLower(strings.TrimSpace(base))
	if k, found := strings.CutSuffix(key, "-back"); found {
		key, back = k, true
	}
	name := key // without its ~2
	if m := charVariant.FindStringSubmatch(key); m != nil {
		name = m[1]
	}
	switch name {
	case "me", "claude", "agent":
		return key, back, true
	}
	for _, p := range []string{"claude-", "agent-"} {
		if rest, found := strings.CutPrefix(name, p); found && charRest.MatchString(rest) {
			return key, back, true
		}
	}
	return "", false, false
}

// The poses the office has words for, besides stand and sit (office.js
// says which pose is which).
var poseActs = map[string]bool{"walk": true, "work": true, "read": true, "think": true, "talk": true, "wave": true}

var (
	poseSplit = regexp.MustCompile(`[-_ .]+`)
	poseNum   = regexp.MustCompile(`^([a-z]*?)([0-9]{1,3})$`)
)

// charPose reads a pose from a file name in a character's folder: back,
// sit and one of stand, walk, work, read, think, talk and wave, in any
// order, joined by - or _, then the frame's number ("back-walk-2",
// "sit_work", "walk3"). The pose comes back as back-sit-<act> with what is
// not there left out, "stand" when nothing is.
func charPose(base string) (pose string, frame int, ok bool) {
	var back, sit bool
	act := ""
	toks := poseSplit.Split(strings.ToLower(strings.TrimSpace(base)), -1)
	for i, t := range toks {
		if m := poseNum.FindStringSubmatch(t); m != nil {
			if i != len(toks)-1 {
				return "", 0, false // the number comes last
			}
			frame, _ = strconv.Atoi(m[2])
			if t = m[1]; t == "" {
				continue
			}
		}
		switch {
		case t == "":
		case t == "back" && !back:
			back = true
		case t == "sit" && !sit:
			sit = true
		case (t == "stand" || poseActs[t]) && act == "":
			act = t
		default:
			return "", 0, false
		}
	}
	if sit && (act == "walk" || act == "stand") {
		return "", 0, false
	}
	var parts []string
	if back {
		parts = append(parts, "back")
	}
	if sit {
		parts = append(parts, "sit")
	}
	if act != "" && act != "stand" {
		parts = append(parts, act)
	}
	if len(parts) == 0 {
		return "stand", frame, true
	}
	return strings.Join(parts, "-"), frame, true
}

// charEntry is an image file in the folder, or a folder no one has.
type charEntry struct {
	rel  string // its path in the folder
	key  string // a character's folder: whose; "" for a file at the top
	bad  bool   // a folder no one has
	info os.FileInfo
}

func isPic(name string) bool {
	_, ok := charExts[strings.ToLower(filepath.Ext(name))]
	return ok
}

// charEntries: the folder's image files, and those in its characters'
// folders, at most charMaxFiles, in name order.
func charEntries(dir string) []charEntry {
	all, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []charEntry
	add := func(e charEntry) bool {
		out = append(out, e)
		return len(out) < charMaxFiles
	}
	for _, e := range all {
		name := e.Name()
		switch {
		case e.IsDir() && strings.EqualFold(name, charExamplesName):
			// baton's examples (charexamples.go): not for the office
		case e.IsDir():
			key, back, ok := charKey(name)
			if !ok || back {
				fi, _ := e.Info()
				if !add(charEntry{rel: name + string(filepath.Separator), bad: true, info: fi}) {
					return out
				}
				continue
			}
			sub, err := os.ReadDir(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			for _, f := range sub {
				if !f.Type().IsRegular() || !isPic(f.Name()) {
					continue
				}
				fi, err := f.Info()
				if err != nil {
					continue
				}
				if !add(charEntry{rel: filepath.Join(name, f.Name()), key: key, info: fi}) {
					return out
				}
			}
		case e.Type().IsRegular() && isPic(name):
			fi, err := e.Info()
			if err != nil {
				continue
			}
			if !add(charEntry{rel: name, info: fi}) {
				return out
			}
		}
	}
	return out
}

// charNames: the characters' names, from their folders' name.txt.
func charNames(dir string) map[string]string {
	out := map[string]string{}
	all, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range all {
		if !e.IsDir() || strings.EqualFold(e.Name(), charExamplesName) {
			continue
		}
		key, back, ok := charKey(e.Name())
		if !ok || back {
			continue
		}
		data, err := readCapped(filepath.Join(dir, e.Name(), charNameFile), 4<<10)
		if err != nil {
			continue
		}
		if n := cleanCharName(string(data)); n != "" {
			out[key] = n
		}
	}
	return out
}

// cleanCharName: a name as the office shows it: its first line, without
// what cannot be shown, at most charNameMax letters.
func cleanCharName(s string) string {
	s = strings.TrimPrefix(s, "\ufeff") // Notepad's mark
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > charNameMax {
		s = strings.TrimSpace(string([]rune(s)[:charNameMax]))
	}
	return s
}

// charsDigest changes whenever a character file comes, goes or changes, or
// a name: the page loads them again then.
func charsDigest(dir string) string {
	es, names := charEntries(dir), charNames(dir)
	if len(es) == 0 && len(names) == 0 {
		return ""
	}
	h := sha256.New()
	for _, e := range es {
		if e.info == nil {
			fmt.Fprintf(h, "%s\n", e.rel)
			continue
		}
		fmt.Fprintf(h, "%s|%d|%d\n", e.rel, e.info.Size(), e.info.ModTime().UnixNano())
	}
	keys := make([]string, 0, len(names))
	for k := range names {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(h, "name|%s|%s\n", k, names[k])
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// loadChars reads the folder: every image file, with why it is not used
// where it is not.
func loadChars(dir string) []charFile {
	var out []charFile
	for _, e := range charEntries(dir) {
		f := charFile{File: e.rel}
		if e.bad {
			f.Skip = "name"
			out = append(out, f)
			continue
		}
		base := filepath.Base(e.rel)
		ext := filepath.Ext(base)
		f.rank = charExts[strings.ToLower(ext)]
		ok := true
		if e.key != "" {
			f.Key = e.key
			f.Pose, f.Frame, ok = charPose(strings.TrimSuffix(base, ext))
		} else {
			var back bool
			f.Key, back, ok = charKey(strings.TrimSuffix(base, ext))
			f.Pose = "stand"
			if back {
				f.Pose = "back"
			}
			f.rank += 10 // a character's folder comes first
		}
		switch {
		case !ok:
			f.Key, f.Pose, f.Frame, f.Skip = "", "", 0, "name"
		case e.info.Size() > charMaxBytes:
			f.Skip = "big"
		default:
			data, err := readCapped(filepath.Join(dir, e.rel), charMaxBytes)
			if err != nil {
				continue // gone meanwhile
			}
			switch mime := http.DetectContentType(data); mime {
			case "image/png", "image/webp", "image/gif", "image/jpeg":
				f.Mime, f.Data = mime, data
			default:
				f.Skip = "type"
			}
		}
		out = append(out, f)
	}
	// One file for each frame of each pose: one in the character's folder
	// before one at the top, PNG before WebP, GIF and JPEG.
	order := make([]int, len(out))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return out[order[a]].rank < out[order[b]].rank })
	taken := map[string]bool{}
	for _, i := range order {
		f := &out[i]
		if f.Skip != "" {
			continue
		}
		id := fmt.Sprintf("%s|%s|%d", f.Key, f.Pose, f.Frame)
		if taken[id] {
			f.Skip, f.Mime, f.Data = "twice", "", nil
			continue
		}
		taken[id] = true
	}
	total := 0
	for i := range out {
		f := &out[i]
		if f.Skip != "" {
			continue
		}
		if total += len(f.Data); total > charMaxTotal {
			f.Skip, f.Mime, f.Data = "many", "", nil
		}
	}
	return out
}

func readCapped(path string, max int64) ([]byte, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	data, err := io.ReadAll(io.LimitReader(fh, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("%s: over %d bytes", path, max)
	}
	return data, nil
}

// apiOfficeChars: the character files, pictures and all, and their names.
func (s *Server) apiOfficeChars(w http.ResponseWriter, r *http.Request) {
	dir := s.opt.Paths.Characters()
	files := loadChars(dir)
	if files == nil {
		files = []charFile{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"dir": dir, "digest": charsDigest(dir), "files": files, "names": charNames(dir)})
}

// ---- saving from the window ---------------------------------------------------------------

const (
	charSaveMaxFrames = 64       // a pose's frames
	charSaveMaxBody   = 64 << 20 // a request: base64 makes the pictures a third bigger
)

// charSaveMu: one save at a time.
var charSaveMu sync.Mutex

var charMimeExt = map[string]string{"image/png": ".png", "image/webp": ".webp", "image/gif": ".gif", "image/jpeg": ".jpg"}

type charSavePose struct {
	Pose   string   `json:"pose"`   // as charPose writes it: stand, back-walk, sit-work, …
	Frames [][]byte `json:"frames"` // base64 in JSON, in order; none: the pose goes
}

type charSaveReq struct {
	Key   string         `json:"key"`
	Reset bool           `json:"reset"` // every picture of the character goes first
	Poses []charSavePose `json:"poses"`
	Name  *string        `json:"name"` // its name; "": none (left as it was without)
}

// apiOfficeCharsSave puts a character's pictures in its folder, one file
// for each frame (stand.png, walk-1.png …), and its name, and answers as
// apiOfficeChars does. What they take the place of goes to the Recycle Bin.
func (s *Server) apiOfficeCharsSave(w http.ResponseWriter, r *http.Request) {
	var req charSaveReq
	if !readJSONMax(w, r, &req, charSaveMaxBody) {
		return
	}
	key, back, ok := charKey(req.Key)
	if !ok || back || key != req.Key {
		fail(w, http.StatusBadRequest, "bad_value", "no such character", "")
		return
	}
	if !req.Reset && len(req.Poses) == 0 && req.Name == nil {
		fail(w, http.StatusBadRequest, "bad_value", "nothing to save", "")
		return
	}
	var name *string
	if req.Name != nil {
		n := cleanCharName(*req.Name)
		name = &n
	}
	seen, frames := map[string]bool{}, 0
	for _, p := range req.Poses {
		pose, frame, ok := charPose(p.Pose)
		if !ok || frame != 0 || pose != p.Pose || seen[pose] {
			fail(w, http.StatusBadRequest, "bad_value", "no such pose: "+p.Pose, "")
			return
		}
		seen[pose] = true
		if len(p.Frames) > charSaveMaxFrames {
			fail(w, http.StatusBadRequest, "bad_value", "too many frames", "")
			return
		}
		frames += len(p.Frames)
		for _, d := range p.Frames {
			if len(d) > charMaxBytes {
				fail(w, http.StatusBadRequest, "chars_big", "a picture is over 5 MB", "")
				return
			}
			if charMimeExt[http.DetectContentType(d)] == "" {
				fail(w, http.StatusBadRequest, "chars_type", "not a picture", "")
				return
			}
		}
	}
	if frames > charMaxFiles {
		fail(w, http.StatusBadRequest, "bad_value", "too many frames", "")
		return
	}
	charSaveMu.Lock()
	err := charSave(s.opt.Paths.Characters(), key, req.Reset, req.Poses, name, recycle.New())
	charSaveMu.Unlock()
	if err != nil {
		fail(w, http.StatusInternalServerError, "chars_save", "could not save the pictures", "")
		return
	}
	s.apiOfficeChars(w, r)
}

// charSave writes the poses' frames into dir\<key>\, after the pictures
// they take the place of (in the folder or at the top, any frame and kind)
// went to the bin; with reset, all the character's files go but its name.
// A name (not nil) is written to its name.txt, or "" sends that to the bin.
// The new files are written first under names the office passes over and
// take their places only once the old ones are gone: a failure leaves the
// old ones.
func charSave(dir, key string, reset bool, poses []charSavePose, name *string, bin recycle.Bin) error {
	folder := filepath.Join(dir, key)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	want := map[string]bool{}
	for _, p := range poses {
		want[p.Pose] = true
	}
	var old []string
	if ents, err := os.ReadDir(folder); err == nil {
		for _, e := range ents {
			fn := e.Name()
			if !e.Type().IsRegular() {
				continue
			}
			if strings.EqualFold(fn, charNameFile) {
				if name != nil && *name == "" {
					old = append(old, filepath.Join(folder, fn))
				}
				continue
			}
			if !reset && !isPic(fn) {
				continue
			}
			if pose, _, ok := charPose(strings.TrimSuffix(fn, filepath.Ext(fn))); reset || (ok && want[pose]) {
				old = append(old, filepath.Join(folder, fn))
			}
		}
	}
	if ents, err := os.ReadDir(dir); err == nil {
		for _, e := range ents {
			fn := e.Name()
			if !e.Type().IsRegular() || !isPic(fn) {
				continue
			}
			k, back, ok := charKey(strings.TrimSuffix(fn, filepath.Ext(fn)))
			pose := "stand"
			if back {
				pose = "back"
			}
			if ok && k == key && (reset || want[pose]) {
				old = append(old, filepath.Join(dir, fn))
			}
		}
	}
	type move struct{ from, to string }
	var moves []move
	undo := func() {
		for _, m := range moves {
			_ = os.Remove(m.from)
		}
	}
	for _, p := range poses {
		for i, d := range p.Frames {
			fn := p.Pose
			if len(p.Frames) > 1 {
				fn += "-" + strconv.Itoa(i+1)
			}
			to := filepath.Join(folder, fn+charMimeExt[http.DetectContentType(d)])
			m := move{to + ".new", to}
			if err := os.WriteFile(m.from, d, 0o600); err != nil {
				undo()
				return err
			}
			moves = append(moves, m)
		}
	}
	if name != nil && *name != "" {
		to := filepath.Join(folder, charNameFile)
		m := move{to + ".new", to}
		if err := os.WriteFile(m.from, []byte(*name+"\r\n"), 0o600); err != nil {
			undo()
			return err
		}
		moves = append(moves, m)
	}
	if len(old) > 0 {
		if _, err := bin.Recycle(old); err != nil {
			undo()
			return err
		}
	}
	for _, m := range moves {
		if err := fsx.Replace(m.from, m.to); err != nil {
			undo()
			return err
		}
	}
	if len(moves) == 0 {
		_ = os.Remove(folder) // only when nothing is left in it
	}
	return nil
}
