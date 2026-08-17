// Package publish writes a run report out and reads it straight back.
//
// The read-back is not decoration: a report nobody can read again is a report that was
// not written, so the writer checks its own work and reports a disagreement as a
// failure rather than leaving a short file behind.
package publish

import (
	"os"
	"path/filepath"
	"strings"

	"qingdan/internal/errs"
)

// Written is what one report on disk turned out to hold.
type Written struct {
	// Name is the file's name, without the directory it sits in.
	Name string
	// Bytes is how many bytes the file holds.
	Bytes int
	// Lines is how many lines the file holds.
	Lines int
}

// Line writes the record the way the boards print it.
func (w Written) Line() string {
	return w.Name + " " + itoa(w.Bytes) + " 字节 " + itoa(w.Lines) + " 行"
}

// itoa keeps the printing of a count in one place.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	at := len(b)
	for n > 0 {
		at--
		b[at] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		at--
		b[at] = '-'
	}
	return string(b[at:])
}

// Dir makes a directory to write into.
func Dir(prefix string) (string, error) {
	dir, err := os.MkdirTemp("", prefix)
	if err != nil {
		return "", errs.Wrap(errs.CodeIO, err, "无法建立临时目录")
	}
	return dir, nil
}

// Drop removes a directory and everything under it.
func Drop(dir string) {
	if dir == "" {
		return
	}
	_ = os.RemoveAll(dir)
}

// Body turns a run report into the text that goes on disk.
func Body(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// Write puts a run report on disk and reads it back.
func Write(path string, lines []string) (Written, error) {
	if strings.TrimSpace(path) == "" {
		return Written{}, errs.New(errs.CodeUsage, "落盘位置为空")
	}
	body := Body(lines)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return Written{}, errs.Wrap(errs.CodeIO, err, "无法写入 %s", filepath.Base(path))
	}
	said := Written{Name: filepath.Base(path), Bytes: len(body), Lines: count(body)}
	back, err := ReadBack(path)
	if err != nil {
		return Written{}, err
	}
	if back.Bytes != said.Bytes || back.Lines != said.Lines {
		return Written{}, errs.New(errs.CodeIO,
			"%s 写出时是 %d 字节 %d 行，读回却是 %d 字节 %d 行",
			said.Name, said.Bytes, said.Lines, back.Bytes, back.Lines)
	}
	return back, nil
}

// ReadBack reads one report and counts what is actually in it.
func ReadBack(path string) (Written, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Written{}, errs.Wrap(errs.CodeIO, err, "无法读回 %s", filepath.Base(path))
	}
	body := string(raw)
	return Written{Name: filepath.Base(path), Bytes: len(raw), Lines: count(body)}, nil
}

// count counts the lines a body holds. A body ending in a newline does not count an
// empty line after it.
func count(body string) int {
	if body == "" {
		return 0
	}
	n := strings.Count(body, "\n")
	if !strings.HasSuffix(body, "\n") {
		n++
	}
	return n
}
