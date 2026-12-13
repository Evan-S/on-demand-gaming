// Package tests holds the bot's tests, kept apart from the code it checks.
// Run them from go/ with: go test ./tests/
//
// Go only lets tests in a separate directory use exported code, so these focus on the
// boundaries the bot depends on: the Pulumi CLI and the state directory.
package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakePulumi replaces the pulumi executable for one test. Each run of it records its
// arguments, stdin and GAME variable. It answers with the reply registered for its first two
// arguments ("stack output") or its first argument ("up"), and prints nothing otherwise.
type fakePulumi struct {
	t   *testing.T
	dir string
}

type reply struct {
	stdout string
	exit   int
}

const fakePulumiScript = `#!/bin/sh
dir=$(dirname "$0")
echo "$*" >> "$dir/calls"
echo "${GAME:-}" >> "$dir/games"
cat > "$dir/stdin"
for key in "$1_$2" "$1"; do
  if [ -f "$dir/reply/$key" ]; then
    cat "$dir/reply/$key"
    exit "$(cat "$dir/exit/$key")"
  fi
done
`

func newFakePulumi(t *testing.T, replies map[string]reply) *fakePulumi {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"reply", "exit"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for command, r := range replies {
		key := strings.ReplaceAll(command, " ", "_")
		write(t, filepath.Join(dir, "reply", key), r.stdout)
		write(t, filepath.Join(dir, "exit", key), string(rune('0'+r.exit)))
	}
	write(t, filepath.Join(dir, "pulumi"), fakePulumiScript)
	if err := os.Chmod(filepath.Join(dir, "pulumi"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return &fakePulumi{t: t, dir: dir}
}

// calls returns the arguments of every run so far, one string per run.
func (f *fakePulumi) calls() []string { return f.lines("calls") }

// games returns the GAME variable of every run so far, "" where it was unset.
func (f *fakePulumi) games() []string { return f.lines("games") }

// lastStdin returns what the most recent run read from stdin.
func (f *fakePulumi) lastStdin() string {
	data, err := os.ReadFile(filepath.Join(f.dir, "stdin"))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

func (f *fakePulumi) lines(name string) []string {
	data, err := os.ReadFile(filepath.Join(f.dir, name))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
