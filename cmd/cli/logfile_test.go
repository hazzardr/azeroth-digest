package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"azeroth-digest/cmd/cli"
)

func openLog(t *testing.T, path string) *cli.LogFile {
	t.Helper()
	l, err := cli.OpenLogFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func writeLog(t *testing.T, l *cli.LogFile, s string) {
	t.Helper()
	if _, err := l.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLogFileAppends(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "sync.log") // the folder doesn't exist yet
	l := openLog(t, path)
	writeLog(t, l, "one\n")
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	writeLog(t, openLog(t, path), "two\n")
	if got := readFile(t, path); got != "one\ntwo\n" {
		t.Errorf("log = %q, want both runs appended", got)
	}
}

// TestLogFileRotates: a tray left running for months moves its log aside as it writes.
func TestLogFileRotates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync.log")
	l := openLog(t, path)
	writeLog(t, l, "one\ntwo\n")
	big := strings.Repeat("x", cli.LogFileMax-5) + "\n" // with the 8 bytes there, 4 past the limit
	writeLog(t, l, big)                                 // the log so far moves aside first
	if got := readFile(t, path+".old"); got != "one\ntwo\n" {
		t.Errorf(".old = %q, want the log before the big write", got)
	}
	writeLog(t, l, "a\n") // fits
	last := strings.Repeat("y", 20) + "\n"
	writeLog(t, l, last) // doesn't: moves aside again, replacing the older .old
	if got := readFile(t, path); got != last {
		t.Errorf("log after the second rotation holds %d bytes, want only the last line", len(got))
	}
	if got := readFile(t, path+".old"); got != big+"a\n" {
		t.Errorf(".old after the second rotation holds %d bytes, want the log it replaced", len(got))
	}
}

// TestLogFileStartsAfresh: a log already over the limit when opened, say from an older version.
func TestLogFileStartsAfresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync.log")
	if err := os.WriteFile(path, []byte(strings.Repeat("z", cli.LogFileMax+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	writeLog(t, openLog(t, path), "fresh\n")
	if got := readFile(t, path); got != "fresh\n" {
		t.Errorf("log opened over the limit holds %d bytes, want a fresh one", len(got))
	}
	if n := len(readFile(t, path+".old")); n != cli.LogFileMax+1 {
		t.Errorf(".old holds %d bytes, want the old log's %d", n, cli.LogFileMax+1)
	}
}

// TestLogFileRotateFails: when the log can't be moved aside (on Windows, another copy of the program has it
// open), the older .old survives and logging carries on in the same file.
func TestLogFileRotateFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync.log")
	// A folder where .old goes makes the rename fail here, as an open file does on Windows.
	if err := os.MkdirAll(filepath.Join(path+".old", "keep"), 0o700); err != nil {
		t.Fatal(err)
	}
	l := openLog(t, path)
	writeLog(t, l, "one\n")
	writeLog(t, l, strings.Repeat("x", cli.LogFileMax)+"\n") // past the limit: tries to rotate
	if _, err := os.Stat(filepath.Join(path+".old", "keep")); err != nil {
		t.Errorf("a failed rotation lost what .old held: %v", err)
	}
	writeLog(t, l, "two\n")
	if got := readFile(t, path); !strings.HasPrefix(got, "one\n") || !strings.HasSuffix(got, "two\n") {
		t.Errorf("after a failed rotation the log holds %d bytes; want everything appended", len(got))
	}
}
