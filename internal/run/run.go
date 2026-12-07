// Package run is the on-disk contract of one supervised session:
//
//	runs\<id>\settings.json   --settings file with baton's hooks
//	runs\<id>\events.jsonl    one line per hook call (written by `baton hook`)
//	runs\<id>\run.json        journal: who supervises, which account/session
//	runs\<id>\switch.json     a pending `baton switch` request
package run

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"baton/internal/fsx"
)

func SettingsPath(dir string) string { return filepath.Join(dir, "settings.json") }
func EventsPath(dir string) string   { return filepath.Join(dir, "events.jsonl") }
func JournalPath(dir string) string  { return filepath.Join(dir, "run.json") }
func StatusPath(dir string) string   { return filepath.Join(dir, "status.json") }
func ControlPath(dir string) string  { return filepath.Join(dir, "switch.json") }
func StopPath(dir string) string     { return filepath.Join(dir, "stop.json") }
func SignInPath(dir string) string   { return filepath.Join(dir, "signin.json") }

// NewID returns a sortable run id: UTC time plus random suffix.
func NewID(now time.Time) string {
	var b [3]byte
	_, _ = rand.Read(b[:])
	return now.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b[:])
}

var idRx = regexp.MustCompile(`^\d{8}-\d{6}-[0-9a-f]{6}$`)

// ValidID reports whether id has NewID's form (so it is safe in a path).
func ValidID(id string) bool { return idRx.MatchString(id) }

// NewSessionID returns a random RFC 4122 v4 UUID for --session-id.
func NewSessionID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// ---- hook events -----------------------------------------------------------

type Event struct {
	TS        time.Time       `json:"ts"`
	Event     string          `json:"event"`
	ClaudePID int             `json:"claude_pid,omitempty"`
	Payload   json.RawMessage `json:"payload"`
}

// Payload holds the hook input fields baton uses.
type Payload struct {
	SessionID            string `json:"session_id"`
	TranscriptPath       string `json:"transcript_path"`
	Cwd                  string `json:"cwd"`
	Source               string `json:"source"` // SessionStart: startup | resume | clear | compact
	Reason               string `json:"reason"` // SessionEnd
	Error                string `json:"error"`  // StopFailure
	LastAssistantMessage string `json:"last_assistant_message"`
	// PermissionMode: the mode the claude was in at the end of its turn (a
	// Stop says it; StopFailure and SessionStart do not).
	PermissionMode string `json:"permission_mode"`
}

func (e Event) Decode() Payload {
	var p Payload
	_ = json.Unmarshal(e.Payload, &p)
	return p
}

// AppendEvent adds one line to events.jsonl. O_APPEND writes of one line are
// not interleaved, so concurrent hook processes are safe.
func AppendEvent(dir string, ev Event) error {
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(EventsPath(dir), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// Tail reads events appended since the last call.
type Tail struct {
	path   string
	offset int64
	buf    []byte
}

func NewTail(dir string) *Tail { return &Tail{path: EventsPath(dir)} }

func (t *Tail) Next() []Event {
	f, err := os.Open(t.path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if _, err := f.Seek(t.offset, io.SeekStart); err != nil {
		return nil
	}
	data, _ := io.ReadAll(f)
	t.offset += int64(len(data))
	t.buf = append(t.buf, data...)
	var out []Event
	for {
		i := bytes.IndexByte(t.buf, '\n')
		if i < 0 {
			break
		}
		line := t.buf[:i]
		t.buf = t.buf[i+1:]
		var ev Event
		if json.Unmarshal(line, &ev) == nil {
			out = append(out, ev)
		}
	}
	return out
}

// ---- journal ---------------------------------------------------------------

const (
	StateRunning   = "running"
	StateStopping  = "stopping" // a switch is due; baton waits for claude's current turn to end
	StateSwitching = "switching"
	StateWaiting   = "waiting" // claude stopped; baton waits for a reset or the switch rate limit
	StateAsking    = "asking"  // claude stopped; baton asks the user in its window
	StateEnding    = "ending"  // `baton stop`: baton waits for claude's current turn, then ends the session
	StateDone      = "done"
)

type Journal struct {
	RunID             string    `json:"run_id"`
	SupervisorPID     int       `json:"supervisor_pid"`
	SupervisorCreated time.Time `json:"supervisor_created"`
	State             string    `json:"state"`
	Account           string    `json:"account"`
	SwitchMode        string    `json:"switch_mode,omitempty"`
	ChildPID          int       `json:"child_pid,omitempty"`
	RemoteControl     bool      `json:"remote_control,omitempty"` // claude runs with --remote-control
	// ConsoleWindow is the session's console window (a window handle), which
	// the baton window and a click on a notification bring to the front.
	ConsoleWindow  uint64 `json:"console_window,omitempty"`
	SessionID      string `json:"session_id,omitempty"`
	TranscriptPath string `json:"transcript_path,omitempty"`
	// ForkOf: the transcript a copy starts from, until the copy has a file
	// of its own. A relaunch before then forks that transcript again, so it
	// must not be deleted meanwhile.
	ForkOf string `json:"fork_of,omitempty"`
	// Opens: the conversation file the run resumes at its first launch,
	// named while it waits for an account first (SessionID and
	// TranscriptPath name it only from that launch on). A delete of it
	// waits.
	Opens string `json:"opens,omitempty"`
	// Moving: the switch under way (State stopping or switching) is a move to
	// a copy on the same account, because another Claude Code opened the
	// conversation, not a switch to another account.
	Moving  bool      `json:"moving,omitempty"`
	Cwd     string    `json:"cwd"`
	Started time.Time `json:"started"`
	Updated time.Time `json:"updated"`

	// For reopening a session that was cut off (restore.go): the Claude Code
	// options it keeps across relaunches, whether it had work going (a
	// response, or the continue prompt a switch owes), how it ended, and
	// whether it was reopened since or the user chose not to.
	Args []string `json:"args,omitempty"`
	Owed bool     `json:"owed,omitempty"`
	// PermissionMode: the mode the session was in, from its own claude's
	// reports. The transcript can have another Claude Code's mode rows by the
	// time it is reopened, from a claude that opened the conversation since.
	PermissionMode string `json:"permission_mode,omitempty"`
	EndedBy        string `json:"ended_by,omitempty"`
	RestoredBy     string `json:"restored_by,omitempty"`
	Dismissed      bool   `json:"dismissed,omitempty"`
}

func SaveJournal(dir string, j Journal) error {
	j.Updated = time.Now()
	return fsx.WriteJSONAtomic(JournalPath(dir), j)
}

func LoadJournal(dir string) (Journal, error) {
	var j Journal
	err := fsx.ReadJSON(JournalPath(dir), &j)
	return j, err
}

// All reads every run's journal.
func All(runsDir string) []Journal {
	dirs, _ := os.ReadDir(runsDir)
	var out []Journal
	for _, d := range dirs {
		if d.IsDir() {
			if j, err := LoadJournal(filepath.Join(runsDir, d.Name())); err == nil {
				out = append(out, j)
			}
		}
	}
	return out
}

// Active lists runs whose supervisor is still alive. alive(pid, created)
// must compare the process creation time, not just the pid.
func Active(runsDir string, alive func(pid int, created time.Time) bool) []Journal {
	dirs, _ := os.ReadDir(runsDir)
	var out []Journal
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		j, err := LoadJournal(filepath.Join(runsDir, d.Name()))
		if err != nil || j.State == StateDone {
			continue
		}
		if alive(j.SupervisorPID, j.SupervisorCreated) {
			out = append(out, j)
		}
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Started.Before(out[k].Started) })
	return out
}

// ---- control ---------------------------------------------------------------

type SwitchRequest struct {
	Target string    `json:"target,omitempty"` // empty: let baton pick
	At     time.Time `json:"at"`
}

func RequestSwitch(dir string, req SwitchRequest) error {
	return fsx.WriteJSONAtomic(ControlPath(dir), req)
}

// TakeSwitch returns and removes a pending request.
func TakeSwitch(dir string) (*SwitchRequest, error) {
	p := ControlPath(dir)
	var req SwitchRequest
	if err := fsx.ReadJSON(p, &req); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		os.Remove(p)
		return nil, fmt.Errorf("bad switch request: %w", err)
	}
	if err := os.Remove(p); err != nil {
		return nil, err
	}
	return &req, nil
}

// RequestStop asks the run to end its session (`baton stop`, the GUI).
func RequestStop(dir string) error {
	return fsx.WriteJSONAtomic(StopPath(dir), SwitchRequest{At: time.Now()})
}

// TakeStop reports and clears a pending stop request.
func TakeStop(dir string) bool {
	if _, err := os.Stat(StopPath(dir)); err != nil {
		return false
	}
	_ = os.Remove(StopPath(dir))
	return true
}

// RequestSignIn asks the run to make way for a new sign-in of account: its
// claude stops after the turn it is in, and the session goes on on that
// account once it can be used again (the window asks it before signing in).
func RequestSignIn(dir, account string) error {
	return fsx.WriteJSONAtomic(SignInPath(dir), SwitchRequest{Target: account, At: time.Now()})
}

// TakeSignIn returns and clears a pending sign-in request: the account it
// is for ("" when there is none, or it cannot be read).
func TakeSignIn(dir string) string {
	p := SignInPath(dir)
	var req SwitchRequest
	err := fsx.ReadJSON(p, &req)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	_ = os.Remove(p)
	if err != nil {
		return ""
	}
	return req.Target
}

// ReadLimited reads at most n bytes from r (hook stdin).
func ReadLimited(r io.Reader, n int64) ([]byte, error) {
	return io.ReadAll(bufio.NewReader(io.LimitReader(r, n)))
}
