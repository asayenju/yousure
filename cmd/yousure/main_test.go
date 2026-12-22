package main

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		code       int
		stdout     string
		wantStderr bool
	}{
		{name: "version", args: []string{"version"}, code: 0, stdout: "yousure " + version + "\n"},
		{name: "no command", args: nil, code: 2, wantStderr: true},
		{name: "unknown command", args: []string{"nope"}, code: 2, wantStderr: true},
		{name: "notes alone", args: []string{"notes"}, code: 2, wantStderr: true},
		{name: "unknown notes command", args: []string{"notes", "nope"}, code: 2, wantStderr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if code := run(tt.args, t.TempDir(), strings.NewReader(""), &out, &errOut); code != tt.code {
				t.Fatalf("exit code = %d, want %d", code, tt.code)
			}
			if out.String() != tt.stdout {
				t.Errorf("stdout = %q, want %q", out.String(), tt.stdout)
			}
			if got := strings.Contains(errOut.String(), "usage:"); got != tt.wantStderr {
				t.Errorf("usage on stderr = %v, want %v", got, tt.wantStderr)
			}
		})
	}
}

func TestNotesSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"symbolic-ref", "HEAD", "refs/heads/feature/x"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	call := func(stdin string, args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := run(args, dir, strings.NewReader(stdin), &out, &errOut)
		return code, out.String(), errOut.String()
	}

	code, empty, errOut := call("", "notes", "load")
	if code != 0 || !strings.Contains(empty, `"branch": "feature/x"`) {
		t.Fatalf("load: code %d, stdout %q, stderr %q", code, empty, errOut)
	}
	// What load prints must be accepted by save.
	code, out, errOut := call(empty, "notes", "save")
	if code != 0 || !strings.Contains(out, "x.json") {
		t.Fatalf("save: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if _, again, _ := call("", "notes", "load"); again != empty {
		t.Errorf("load after save = %q, want %q", again, empty)
	}

	code, out, errOut = call("nope", "notes", "save")
	if code != 1 || out != "" || !strings.Contains(errOut, "notes:") {
		t.Errorf("bad save: code %d, stdout %q, stderr %q", code, out, errOut)
	}
}
