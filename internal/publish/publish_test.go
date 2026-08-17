package publish

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"qingdan/internal/errs"
)

func TestBodyJoinsTheLinesAndEndsWithANewline(t *testing.T) {
	if got := Body(nil); got != "" {
		t.Fatalf("没有内容时是 %q，应当是空", got)
	}
	if got, want := Body([]string{"甲"}), "甲\n"; got != want {
		t.Fatalf("一行是 %q，应当是 %q", got, want)
	}
	if got, want := Body([]string{"甲", "乙", "丙"}), "甲\n乙\n丙\n"; got != want {
		t.Fatalf("三行是 %q，应当是 %q", got, want)
	}
}

func TestCountDoesNotCountAnEmptyLineAfterTheLastNewline(t *testing.T) {
	cases := map[string]int{
		"":         0,
		"甲":        1,
		"甲\n":      1,
		"甲\n乙":     2,
		"甲\n乙\n":   2,
		"甲\n\n乙\n": 3,
		"\n":       1,
	}
	for body, want := range cases {
		if got := count(body); got != want {
			t.Fatalf("%q 是 %d 行，应当是 %d 行", body, got, want)
		}
	}
}

func TestWritePutsTheReportOnDiskAndReadsItBack(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "报告.txt")
	lines := []string{"清单 main", "组件 12 个", "不合规 6 处"}
	got, err := Write(path, lines)
	if err != nil {
		t.Fatalf("写出错：%v", err)
	}
	if got.Name != "报告.txt" {
		t.Fatalf("文件名是 %q", got.Name)
	}
	if want := len(Body(lines)); got.Bytes != want {
		t.Fatalf("%d 字节，应当是 %d 字节", got.Bytes, want)
	}
	if got.Lines != len(lines) {
		t.Fatalf("%d 行，应当是 %d 行", got.Lines, len(lines))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读回出错：%v", err)
	}
	if string(raw) != Body(lines) {
		t.Fatalf("盘上是 %q，应当是 %q", string(raw), Body(lines))
	}
}

func TestWriteRefusesAnEmptyPath(t *testing.T) {
	for _, path := range []string{"", "   "} {
		_, err := Write(path, []string{"甲"})
		if err == nil {
			t.Fatalf("落盘位置为 %q 竟然写成了", path)
		}
		if got := errs.CodeOf(err); got != errs.CodeUsage {
			t.Fatalf("失败代码是 %s，应当是 %s", got, errs.CodeUsage)
		}
	}
}

func TestWriteReportsAReadWriteFailureAsSuch(t *testing.T) {
	// 目录不存在，写不进去。
	path := filepath.Join(t.TempDir(), "没这个目录", "报告.txt")
	_, err := Write(path, []string{"甲"})
	if err == nil {
		t.Fatalf("写进不存在的目录竟然成了")
	}
	if got := errs.CodeOf(err); got != errs.CodeIO {
		t.Fatalf("失败代码是 %s，应当是 %s", got, errs.CodeIO)
	}
	if !errs.Transient(err) {
		t.Fatalf("读写失败应当值得重试：%v", err)
	}
	if got := errs.ExitOf(err); got != 6 {
		t.Fatalf("退出状态是 %d，应当是 6", got)
	}
}

func TestWriteAnEmptyReportLeavesAnEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "空报告.txt")
	got, err := Write(path, nil)
	if err != nil {
		t.Fatalf("写出错：%v", err)
	}
	if got.Bytes != 0 || got.Lines != 0 {
		t.Fatalf("%d 字节 %d 行，应当都是 0", got.Bytes, got.Lines)
	}
}

func TestReadBackCountsWhatIsActuallyInTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "报告.txt")
	if err := os.WriteFile(path, []byte("甲\n乙\n丙"), 0o600); err != nil {
		t.Fatalf("摆一个文件出错：%v", err)
	}
	got, err := ReadBack(path)
	if err != nil {
		t.Fatalf("读回出错：%v", err)
	}
	if got.Lines != 3 {
		t.Fatalf("%d 行，应当是 3 行", got.Lines)
	}
	if got.Bytes != len("甲\n乙\n丙") {
		t.Fatalf("%d 字节，应当是 %d 字节", got.Bytes, len("甲\n乙\n丙"))
	}
}

func TestReadBackReportsAMissingFileAsAReadFailure(t *testing.T) {
	_, err := ReadBack(filepath.Join(t.TempDir(), "没这个文件.txt"))
	if err == nil {
		t.Fatalf("读一个不存在的文件竟然成了")
	}
	if got := errs.CodeOf(err); got != errs.CodeIO {
		t.Fatalf("失败代码是 %s，应当是 %s", got, errs.CodeIO)
	}
}

func TestDirMakesSomewhereToWriteAndDropTakesItAway(t *testing.T) {
	dir, err := Dir("qingdan-test-")
	if err != nil {
		t.Fatalf("建目录出错：%v", err)
	}
	if !strings.Contains(filepath.Base(dir), "qingdan-test-") {
		t.Fatalf("目录名是 %q", filepath.Base(dir))
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("目录没建出来：%v", err)
	}
	if _, err := Write(filepath.Join(dir, "报告.txt"), []string{"甲"}); err != nil {
		Drop(dir)
		t.Fatalf("往新目录里写出错：%v", err)
	}
	Drop(dir)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("目录没被拿走：%v", err)
	}
	Drop("")
	Drop(dir)
}

func TestLineReadsOutTheRecord(t *testing.T) {
	cases := map[Written]string{
		{Name: "报告.txt", Bytes: 976, Lines: 19}: "报告.txt 976 字节 19 行",
		{Name: "空.txt", Bytes: 0, Lines: 0}:     "空.txt 0 字节 0 行",
		{Name: "一.txt", Bytes: 1, Lines: 1}:     "一.txt 1 字节 1 行",
	}
	for one, want := range cases {
		if got := one.Line(); got != want {
			t.Fatalf("印出来是 %q，应当是 %q", got, want)
		}
	}
}

func TestItoaWritesEveryCountTheSameWayTheLibraryDoes(t *testing.T) {
	cases := map[int]string{
		0: "0", 1: "1", 9: "9", 10: "10", 19: "19", 976: "976",
		1000000: "1000000", -1: "-1", -976: "-976",
	}
	for n, want := range cases {
		if got := itoa(n); got != want {
			t.Fatalf("%d 印作 %q，应当是 %q", n, got, want)
		}
	}
}
