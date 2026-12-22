package main

import (
	"bytes"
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if code := run(tt.args, &out, &errOut); code != tt.code {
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
