package gui

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The examples baton gives for making characters: the people the office
// draws, as pictures (tools/charexamples draws them from office.js). Opening
// the characters folder lays them out in its examples\ folder, which the
// office passes over: a sprite sheet for each (me-sheet.png, …) and the same
// frames as a folder of poses (me\stand.png, me\walk-1.png, …), named as
// the office reads them. The office itself still draws its people.

//go:embed examples/*.png
var charExampleFS embed.FS

// charExampleKeys: whose examples, as the characters folder names them.
var charExampleKeys = []string{"me", "claude", "agent"}

const charExamplesName = "examples"

// charSheet is what an example sheet's baton-sheet text says: its cells'
// size, and each row's pose and frames (["walk", 8]), top to bottom.
type charSheet struct {
	Cell [2]int  `json:"cell"`
	Rows [][]any `json:"rows"`
}

// sheetMeta reads a PNG's baton-sheet text.
func sheetMeta(data []byte) (charSheet, error) {
	var m charSheet
	for p := 8; p+12 <= len(data); {
		n := int(binary.BigEndian.Uint32(data[p:]))
		if p+12+n > len(data) {
			break
		}
		if string(data[p+4:p+8]) == "tEXt" {
			if key, text, ok := bytes.Cut(data[p+8:p+8+n], []byte{0}); ok && string(key) == "baton-sheet" {
				if err := json.Unmarshal(text, &m); err != nil {
					return m, err
				}
				if m.Cell[0] <= 0 || m.Cell[1] <= 0 || len(m.Rows) == 0 {
					return m, errors.New("baton-sheet: no cells")
				}
				return m, nil
			}
		}
		p += 12 + n
	}
	return m, errors.New("no baton-sheet text")
}

// pose reads a row: its pose and frames.
func (m charSheet) pose(r int) (string, int, error) {
	if len(m.Rows[r]) != 2 {
		return "", 0, fmt.Errorf("baton-sheet row %d", r)
	}
	pose, _ := m.Rows[r][0].(string)
	n, _ := m.Rows[r][1].(float64)
	if p, frame, ok := charPose(pose); !ok || p != pose || frame != 0 || n < 1 || n > charSaveMaxFrames {
		return "", 0, fmt.Errorf("baton-sheet row %d: %v", r, m.Rows[r])
	}
	return pose, int(n), nil
}

// charExamples lays the examples out in dir\examples, again whenever this
// baton's differ from those there (a mark file says which they are).
func charExamples(dir string) error {
	ex := filepath.Join(dir, charExamplesName)
	sheets := map[string][]byte{}
	h := sha256.New()
	for _, k := range charExampleKeys {
		b, err := charExampleFS.ReadFile("examples/" + k + ".png")
		if err != nil {
			return err
		}
		sheets[k] = b
		h.Write(b)
	}
	readme, err := charExamplesReadme(sheets[charExampleKeys[0]])
	if err != nil {
		return err
	}
	h.Write([]byte(readme))
	sum := hex.EncodeToString(h.Sum(nil))[:16]
	mark := filepath.Join(ex, ".baton")
	if b, err := os.ReadFile(mark); err == nil && string(b) == sum {
		return nil
	}
	for _, k := range charExampleKeys {
		if err := charExampleWrite(ex, k, sheets[k]); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(ex, "README.txt"), []byte(readme), 0o600); err != nil {
		return err
	}
	return os.WriteFile(mark, []byte(sum), 0o600)
}

// charExampleWrite writes one example: its sheet, and its frames cut out
// of it, one file each.
func charExampleWrite(ex, key string, data []byte) error {
	m, err := sheetMeta(data)
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	folder := filepath.Join(ex, key)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(ex, key+"-sheet.png"), data, 0o600); err != nil {
		return err
	}
	cw, ch := m.Cell[0], m.Cell[1]
	for r := range m.Rows {
		pose, n, err := m.pose(r)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		for i := range n {
			cell := image.NewNRGBA(image.Rect(0, 0, cw, ch))
			draw.Draw(cell, cell.Bounds(), img, image.Pt(i*cw, r*ch), draw.Src)
			var b bytes.Buffer
			if err := png.Encode(&b, cell); err != nil {
				return err
			}
			name := pose
			if n > 1 {
				name += "-" + strconv.Itoa(i+1)
			}
			if err := os.WriteFile(filepath.Join(folder, name+".png"), b.Bytes(), 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}

// charExamplesReadme: what the examples are and how to use them, in
// English and Korean, the names listed from a sheet's rows.
func charExamplesReadme(sheet []byte) (string, error) {
	m, err := sheetMeta(sheet)
	if err != nil {
		return "", err
	}
	var names []string
	for r := range m.Rows {
		pose, n, err := m.pose(r)
		if err != nil {
			return "", err
		}
		if n == 1 {
			names = append(names, pose)
		} else {
			names = append(names, fmt.Sprintf("%s-1 … %s-%d", pose, pose, n))
		}
	}
	list := wrapList(names, 92)
	size := fmt.Sprintf("%d × %d", m.Cell[0], m.Cell[1])
	text := `baton: example characters
=========================

These are the people baton's office draws, made into pictures, to show how characters are
made. The office does not use this folder. baton may write over it when baton is updated,
so copy what you want to change somewhere else first.

me\  claude\  agent\
    A folder of poses each, named as the office reads them. Copy one into the characters
    folder (one level up) and that person in the office becomes these pictures: me\ is you,
    claude\ is Claude, agent\ is the subagents. Delete the copy to have the drawn one back.
    Another copy of a subagent's, named agent~2 (agent~3 …, or agent-explore~2 for one kind),
    is another look: several subagents take turns with them. A name.txt in a character's
    folder is its name: the office calls the person by it.

me-sheet.png  claude-sheet.png  agent-sheet.png
    The same pictures as sprite sheets, one row for each pose. In baton: Settings > Office
    characters > Edit > Sprite sheet. The rows' poses fill in by themselves.

The names, which are also the sheets' rows from the top:
` + list + `
back- is seen from behind, sit- is sitting, and a number is the frame of a pose that moves.
Every picture is ` + size + ` px with the feet in the same place, so the poses line up.

-----------------------------------------------------------------------------------------

baton: 예시 캐릭터
==================

baton 사무실이 그리는 사람들을 그림으로 만든 것입니다. 캐릭터를 어떻게 만드는지 보여 주는 예시입니다.
사무실은 이 폴더를 쓰지 않습니다. baton을 업데이트하면 이 폴더를 다시 쓸 수 있으니, 고쳐 쓰려면
먼저 다른 곳에 복사하세요.

me\  claude\  agent\
    동작마다 그림이 든 폴더입니다. 파일 이름은 사무실이 읽는 그대로입니다. 하나를 characters 폴더(한
    단계 위)에 복사하면 사무실의 그 사람이 이 그림으로 바뀝니다. me\는 나, claude\는 Claude, agent\는
    서브에이전트입니다. 복사한 폴더를 지우면 원래 그림으로 돌아갑니다. 서브에이전트 것을 agent~2
    (agent~3 …, 한 종류만이면 agent-explore~2)라는 이름으로 하나 더 두면 또 다른 모습이 되어, 서브에이전트
    여럿이 번갈아 씁니다. 캐릭터 폴더에 name.txt를 두면 그 안의 이름으로 사무실에 나옵니다.

me-sheet.png  claude-sheet.png  agent-sheet.png
    같은 그림을 스프라이트 시트로 만든 것입니다. 한 줄이 한 동작입니다. baton의 설정 > 사무실 캐릭터 >
    꾸미기 > 스프라이트 시트로 불러오면 줄마다 동작이 저절로 채워집니다.

이름은 위와 같고, 시트의 줄도 위에서부터 이 순서입니다. back-은 뒷모습, sit-은 앉은 모습이고, 숫자는
움직이는 동작의 프레임 번호입니다. 그림은 모두 ` + size + ` px이고 발 위치가 같아서 동작이 바뀌어도
캐릭터가 튀지 않습니다.
`
	return "\ufeff" + strings.ReplaceAll(text, "\n", "\r\n"), nil
}

// wrapList joins names with ", " in lines of at most width, indented.
func wrapList(names []string, width int) string {
	var b strings.Builder
	line := "   "
	for i, n := range names {
		part := " " + n
		if i < len(names)-1 {
			part += ","
		}
		if len(line)+len(part) > width {
			b.WriteString(line + "\n")
			line = "   "
		}
		line += part
	}
	return b.String() + line
}
