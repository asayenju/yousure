package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// transcript is a made-up session with one example of each kind of entry.
var transcript = []string{
	`{"type":"user","origin":{"kind":"human"},"message":{"content":"please retry the API   calls\nwhen they fail"}}`,
	`{"type":"user","message":{"content":[{"type":"text","text":"and keep the old timeout value"},{"type":"text","text":"<system-reminder>the reminder text here</system-reminder>"}]}}`,
	`{"type":"user","message":{"content":"<command-name>/yousure</command-name><command-args>add backoff between tries</command-args>"}}`,
	`{"type":"user","message":{"content":"<local-command-stdout>output of a local command</local-command-stdout>"}}`,
	`{"type":"user","isMeta":true,"message":{"content":"injected skill instructions"}}`,
	`{"type":"user","isCompactSummary":true,"message":{"content":"summary of the earlier work"}}`,
	`{"type":"user","origin":{"kind":"task-notification"},"message":{"content":"the background task finished"}}`,
	`{"type":"attachment","attachment":{"type":"queued_command","origin":{"kind":"human"},"prompt":"also log every failed attempt"}}`,
	`{"type":"attachment","attachment":{"type":"queued_command","origin":{"kind":"peer"},"prompt":"a message from another agent"}}`,
	`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"private reasoning here"},{"type":"text","text":"This endpoint only reads, so retrying is safe."},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"text inside a tool call"}}]}}`,
	`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"text inside a file that was read"}]},"toolUseResult":{"stdout":"text inside a file that was read"}}`,
	`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t2","name":"AskUserQuestion","input":{}}]}}`,
	`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t2","content":"x"}]},"toolUseResult":{"answers":{"How many tries?":"three tries is plenty"}}}`,
	`this line is not JSON`,
}

func config(t *testing.T, files map[string][]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, lines := range files {
		path := filepath.Join(dir, "projects", "-some-project", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestContains(t *testing.T) {
	s, err := Load(config(t, map[string][]string{
		"abc.jsonl": transcript,
		"abc/subagents/agent-1.jsonl": {
			`{"type":"user","isSidechain":true,"message":{"content":"prompt written by the agent"}}`,
			`{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"the subagent found a race"}]}}`,
		},
	}), "abc")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		speaker, quote string
		want           bool
	}{
		{"user", "retry the API calls when they fail", true},
		{"user", "  retry the API\ncalls  ", true},
		{"user", "keep the old timeout", true},
		{"user", "add backoff between tries", true},
		{"user", "also log every failed attempt", true},
		{"user", "three tries is plenty", true},
		{"agent", "This endpoint only reads", true},
		{"agent", "prompt written by the agent", true},
		{"agent", "the subagent found a race", true},

		{"user", "Retry the API calls", false},      // case differs
		{"user", "This endpoint only reads", false}, // said by the agent
		{"agent", "retry the API calls", false},     // said by the user
		{"user", "the reminder text here", false},
		{"user", "output of a local command", false},
		{"user", "injected skill instructions", false},
		{"user", "summary of the earlier work", false},
		{"user", "the background task finished", false},
		{"user", "a message from another agent", false},
		{"user", "prompt written by the agent", false},
		{"agent", "private reasoning here", false},
		{"agent", "text inside a tool call", false},
		{"agent", "text inside a file that was read", false},
		{"user", "text inside a file that was read", false},
		{"user", "How many tries?", false},
		{"user", "please", false}, // too short to prove anything
		{"tool", "retry the API calls", false},
	}
	for _, tt := range tests {
		if got := s.Contains(tt.speaker, tt.quote); got != tt.want {
			t.Errorf("Contains(%q, %q) = %v, want %v", tt.speaker, tt.quote, got, tt.want)
		}
	}
}

func TestLoadFails(t *testing.T) {
	dir := config(t, map[string][]string{"empty.jsonl": {"not json", `{"type":"mode"}`}})
	for name, id := range map[string]string{"no id": "", "no file": "missing", "nothing recognized": "empty", "pattern as id": "*"} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(dir, id); err == nil {
				t.Error("loaded")
			}
		})
	}
}
