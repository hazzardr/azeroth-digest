package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"azeroth-digest/cmd/cli"
)

func TestOpenLogFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "sync.log") // the folder doesn't exist yet
	write := func(s string) {
		t.Helper()
		f, err := cli.OpenLogFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString(s); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) string {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	write("one\n")
	write("two\n")
	if got := read(path); got != "one\ntwo\n" {
		t.Errorf("log = %q, want both runs appended", got)
	}

	big := strings.Repeat("x", cli.LogFileMax) + "\n"
	write(big)   // now over the limit
	write("a\n") // starts afresh
	if got := read(path); got != "a\n" {
		t.Errorf("log after rotating = %q, want only the new line", got)
	}
	if got := read(path + ".old"); got != "one\ntwo\n"+big {
		t.Errorf(".old holds %d bytes, want the previous log", len(got))
	}

	write(big)
	write("b\n") // rotates again, replacing the older .old
	if got := read(path + ".old"); got != "a\n"+big {
		t.Errorf(".old after a second rotation holds %d bytes, want the log it replaced", len(got))
	}
}
