package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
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
			if code := run(tt.args, t.TempDir(), noEnv, strings.NewReader(""), &out, &errOut); code != tt.code {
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

func noEnv(string) string { return "" }

func TestNotesSaveChecksQuotesAgainstTheSession(t *testing.T) {
	dir, config := t.TempDir(), t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"symbolic-ref", "HEAD", "refs/heads/main"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	project := filepath.Join(config, "projects", "p")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	transcript := `{"type":"user","message":{"content":"retry the API calls when they fail"}}` + "\n"
	if err := os.WriteFile(filepath.Join(project, "abc.jsonl"), []byte(transcript), 0o644); err != nil {
		t.Fatal(err)
	}
	session := map[string]string{"CLAUDE_CONFIG_DIR": config, "CLAUDE_CODE_SESSION_ID": "abc"}

	save := func(env map[string]string, quote string) (int, string) {
		data := `{"version":1,"branch":"main","intents":[{"id":"i1","text":"t"}],"notes":[{
			"id":"n1","intent":"i1","type":"change","text":"t","why":"w","risk":"high",
			"evidence":{"speaker":"user","quote":"` + quote + `"},"decidedBy":"user",
			"anchor":null,"status":"unconfirmed","answer":null,"previous":null}]}`
		var out, errOut bytes.Buffer
		getenv := func(k string) string { return env[k] }
		code := run([]string{"notes", "save"}, dir, getenv, strings.NewReader(data), &out, &errOut)
		return code, errOut.String()
	}

	if code, errOut := save(session, "words nobody ever said"); code != 1 || !strings.Contains(errOut, "n1") {
		t.Errorf("invented quote: code %d, stderr %q", code, errOut)
	}
	if code, errOut := save(session, "retry the API calls"); code != 0 || errOut != "" {
		t.Errorf("real quote: code %d, stderr %q", code, errOut)
	}
	// Outside a session nothing can be checked, but saving still works.
	if code, errOut := save(nil, "a different quote here"); code != 0 || !strings.Contains(errOut, "warning") {
		t.Errorf("no session: code %d, stderr %q", code, errOut)
	}
}

func TestNotesGaps(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"symbolic-ref", "HEAD", "refs/heads/main"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	call := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := run(args, dir, noEnv, strings.NewReader(""), &out, &errOut)
		return code, out.String(), errOut.String()
	}

	if code, out, errOut := call("notes", "gaps"); code != 0 || out != "[]\n" {
		t.Errorf("clean: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := call("notes", "gaps")
	if code != 0 || !strings.Contains(out, `"file": "a.txt"`) || !strings.Contains(out, "no reason recorded") {
		t.Errorf("new file: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, _, errOut := call("notes", "gaps", "--base", "nope"); code != 1 || !strings.Contains(errOut, "no common commit") {
		// There are no commits yet, so any base is unknown.
		t.Errorf("unknown base: code %d, stderr %q", code, errOut)
	}
	if code, _, _ := call("notes", "gaps", "--base"); code != 2 {
		t.Errorf("--base without a value: code %d, want 2", code)
	}
}

func TestStatusBranchAndDiff(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"symbolic-ref", "HEAD", "refs/heads/main"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	call := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := run(args, dir, noEnv, strings.NewReader(""), &out, &errOut)
		return code, out.String(), errOut.String()
	}

	if code, _, errOut := call("branch", "task"); code != 0 {
		t.Fatalf("branch: %q", errOut)
	}
	if code, out, errOut := call("status"); code != 0 || !strings.Contains(out, `"branch": "task"`) || !strings.Contains(out, `"path": "a.txt"`) {
		t.Errorf("status: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, out, errOut := call("diff"); code != 0 || !strings.Contains(out, "+hello") {
		t.Errorf("diff: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, _, _ := call("branch"); code != 2 {
		t.Errorf("branch without a name: code %d, want 2", code)
	}
}

func TestShipArguments(t *testing.T) {
	for _, args := range [][]string{
		{"ship"},
		{"ship", "--title", "t", "--", "a"},
		{"ship", "--body-file", "b", "--", "a"},
		{"ship", "--title", "t", "--body-file", "b"},
		{"ship", "--nope", "--", "a"},
	} {
		var out, errOut bytes.Buffer
		if code := run(args, t.TempDir(), noEnv, strings.NewReader(""), &out, &errOut); code != 2 {
			t.Errorf("%v: code %d, want 2", args, code)
		}
	}
	var out, errOut bytes.Buffer
	args := []string{"ship", "--title", "t", "--body-file", "b", "--trailer", "x", "--include-default-commits", "--", "a"}
	if code := run(args, t.TempDir(), noEnv, strings.NewReader(""), &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "git repository") {
		t.Errorf("full ship: code %d, stderr %q", code, errOut.String())
	}
}

func TestShipReadsTheCommentsFile(t *testing.T) {
	o, ok := shipOptions([]string{"--title", "t", "--body-file", "b", "--comments", "c.json", "--", "a"})
	if !ok || o.CommentsFile != "c.json" {
		t.Errorf("%v %q", ok, o.CommentsFile)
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
		code := run(args, dir, noEnv, strings.NewReader(stdin), &out, &errOut)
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
