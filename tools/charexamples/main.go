// Command charexamples draws the office's own people as the example sprite
// sheets baton gives (internal/gui/examples: me.png, claude.png, agent.png).
// Microsoft Edge, with no window, runs office.js's sampleSheet for each and
// takes a picture of them on a clear background. Each sheet keeps a
// baton-sheet text chunk saying its cells' size and each row's pose and
// frames, as office.js's SAMPLE_POSES and SAMPLE_BOX have them (the
// character window and the server read it). Run it from the repository's
// root after the drawn people change:
//
//	go run ./tools/charexamples
//
// BATON_EDGE names msedge.exe when it is not in its usual place.
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// keys: whose sheets, as the characters folder names them.
var keys = []string{"me", "claude", "agent"}

const scale = 2 // × the office's size

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "charexamples:", err)
		os.Exit(1)
	}
}

func run() error {
	js, err := os.ReadFile(filepath.Join("internal", "gui", "web", "office.js"))
	if err != nil {
		return fmt.Errorf("run it from the repository's root: %w", err)
	}
	rows, cw, ch, err := layout(string(js))
	if err != nil {
		return err
	}
	cols := 0
	for _, r := range rows {
		cols = max(cols, r.n)
	}
	sw, sh := cols*cw, len(rows)*ch // a sheet, px
	edge, err := findEdge()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "charexamples-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := os.WriteFile(filepath.Join(tmp, "office.js"), js, 0o600); err != nil {
		return err
	}
	keysJSON, _ := json.Marshal(keys)
	page := `<!doctype html><meta charset="utf-8">
<style>html, body { margin: 0; background: transparent; overflow: hidden; } canvas { position: absolute; top: 0; }</style>
<body><script src="office.js"></script>
<script>
` + string(keysJSON) + `.forEach((key, i) => {
  const c = window.BatonOffice.sampleSheet(key, ` + strconv.Itoa(scale) + `).canvas;
  c.style.left = (i * c.width) + 'px';
  document.body.append(c);
});
</script>`
	gen := filepath.Join(tmp, "gen.html")
	shot := filepath.Join(tmp, "shot.png")
	if err := os.WriteFile(gen, []byte(page), 0o600); err != nil {
		return err
	}
	// msedge.exe hands the work to another process and returns at once:
	// the picture is there when its file stops growing.
	cmd := exec.Command(edge, "--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
		"--hide-scrollbars", "--force-device-scale-factor=1", "--default-background-color=00000000",
		"--user-data-dir="+filepath.Join(tmp, "profile"), "--virtual-time-budget=5000",
		fmt.Sprintf("--window-size=%d,%d", sw*len(keys), sh), "--screenshot="+shot, "file:///"+filepath.ToSlash(gen))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("edge: %w: %s", err, out)
	}
	data, err := waitFile(shot, 90*time.Second)
	if err != nil {
		return err
	}
	all, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if b := all.Bounds(); b.Dx() < sw*len(keys) || b.Dy() < sh {
		return fmt.Errorf("edge's picture is %v, not %dx%d", b, sw*len(keys), sh)
	}
	meta := map[string]any{"cell": [2]int{cw, ch}, "rows": rows}
	text, _ := json.Marshal(meta)
	out := filepath.Join("internal", "gui", "examples")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for i, key := range keys {
		sheet := image.NewNRGBA(image.Rect(0, 0, sw, sh))
		draw.Draw(sheet, sheet.Bounds(), all, image.Pt(i*sw, 0), draw.Src)
		if empty(sheet) {
			return fmt.Errorf("%s: the sheet is empty", key)
		}
		var b bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, sheet); err != nil {
			return err
		}
		withMeta, err := withText(b.Bytes(), "baton-sheet", string(text))
		if err != nil {
			return err
		}
		path := filepath.Join(out, key+".png")
		if err := os.WriteFile(path, withMeta, 0o644); err != nil {
			return err
		}
		fmt.Printf("%s: %dx%d, %d bytes\n", path, sw, sh, len(withMeta))
	}
	return nil
}

// row: a pose and its frames, as the sheets' text has them: ["walk", 8].
type row struct {
	pose string
	n    int
}

func (r row) MarshalJSON() ([]byte, error) { return json.Marshal([]any{r.pose, r.n}) }

// layout reads office.js's SAMPLE_POSES and SAMPLE_BOX: the rows, and a
// cell's size at scale.
func layout(js string) (rows []row, cw, ch int, err error) {
	m := regexp.MustCompile(`(?s)const SAMPLE_POSES = \[(.*?)\];`).FindStringSubmatch(js)
	b := regexp.MustCompile(`const SAMPLE_BOX = \{[^}]*\bw: (\d+), h: (\d+) \}`).FindStringSubmatch(js)
	if m == nil || b == nil {
		return nil, 0, 0, errors.New("office.js has no SAMPLE_POSES or SAMPLE_BOX")
	}
	for _, p := range regexp.MustCompile(`\['([a-z-]+)', (\d+)\]`).FindAllStringSubmatch(m[1], -1) {
		n, _ := strconv.Atoi(p[2])
		rows = append(rows, row{p[1], n})
	}
	w, _ := strconv.Atoi(b[1])
	h, _ := strconv.Atoi(b[2])
	if len(rows) == 0 || w == 0 || h == 0 {
		return nil, 0, 0, errors.New("office.js's SAMPLE_POSES or SAMPLE_BOX is not as expected")
	}
	return rows, w * scale, h * scale, nil
}

func findEdge() (string, error) {
	if p := os.Getenv("BATON_EDGE"); p != "" {
		return p, nil
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		p := filepath.Join(os.Getenv(env), "Microsoft", "Edge", "Application", "msedge.exe")
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("msedge.exe not found: set BATON_EDGE")
}

// waitFile reads path once it has stopped growing.
func waitFile(path string, limit time.Duration) ([]byte, error) {
	last := int64(-1)
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		fi, err := os.Stat(path)
		if err != nil {
			continue
		}
		if fi.Size() > 0 && fi.Size() == last {
			return os.ReadFile(path)
		}
		last = fi.Size()
	}
	return nil, errors.New("edge took no picture")
}

func empty(m *image.NRGBA) bool {
	for i := 3; i < len(m.Pix); i += 4 {
		if m.Pix[i] != 0 {
			return false
		}
	}
	return true
}

// withText puts a tEXt chunk (key, text) right after a PNG's header.
func withText(data []byte, key, text string) ([]byte, error) {
	const sig = 8
	if len(data) < sig+8 || string(data[sig+4:sig+8]) != "IHDR" {
		return nil, errors.New("not a PNG")
	}
	end := sig + 12 + int(binary.BigEndian.Uint32(data[sig:]))
	body := append([]byte("tEXt"+key+"\x00"), text...)
	var chunk bytes.Buffer
	_ = binary.Write(&chunk, binary.BigEndian, uint32(len(body)-4))
	chunk.Write(body)
	_ = binary.Write(&chunk, binary.BigEndian, crc32.ChecksumIEEE(body))
	out := append([]byte{}, data[:end]...)
	out = append(out, chunk.Bytes()...)
	return append(out, data[end:]...), nil
}
