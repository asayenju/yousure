package notes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFile writes content to the doc example's anchor file in the repository.
func writeFile(t *testing.T, dir, content string) {
	t.Helper()
	path := filepath.Join(dir, "sync", "client.py")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func level(risk string) func(*Note) {
	return func(n *Note) { n.Risk = risk }
}

// The doc example's anchor snippet.
const code = "for attempt in range(3):\n"

func TestSaveKeepsTheRiskOfUnchangedCode(t *testing.T) {
	twoLines := func(risk string) func(*Note) {
		return func(n *Note) {
			n.Risk, n.Anchor.Snippet = risk, "for attempt in range(3):\n    call_api()"
		}
	}
	unanchored := func(risk, text string) func(*Note) {
		return func(n *Note) { n.Risk, n.Text, n.Anchor = risk, text, nil }
	}
	for name, tt := range map[string]struct {
		before, after    func(*Note)
		oldCode, newCode string // newCode "" deletes the file
		rejected         bool
	}{
		"high to low":    {level("high"), level("low"), code, code, true},
		"high to medium": {level("high"), level("medium"), code, code, true},
		"medium to low":  {level("medium"), level("low"), code, code, true},
		"raised":         {level("low"), level("high"), code, code, false},
		"moved code":     {level("high"), level("low"), code, "import time\n\n" + code, true},
		"changed code":   {level("high"), level("low"), code, "for attempt in range(5):\n", false},
		"deleted file":   {level("high"), level("low"), code, "", false},
		"windows line endings": {
			twoLines("high"), twoLines("low"),
			"for attempt in range(3):\r\n    call_api()\r\n",
			"for attempt in range(3):\r\n    call_api()\r\n", true,
		},
		"new anchor on other code": {level("high"), func(n *Note) {
			n.Risk, n.Anchor.Snippet = "low", "import time"
		}, code, "import time\n" + code, true},
		"no anchor, same claim": {
			unanchored("high", "Retry is safe"), unanchored("low", "Retry is safe"), code, code, true,
		},
		"no anchor, new claim": {
			unanchored("high", "Retry is safe"), unanchored("low", "Logs were renamed"), code, code, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := repo(t, "main")
			writeFile(t, dir, tt.oldCode)
			if _, _, err := Save(dir, with(t, tt.before), saidAll{}); err != nil {
				t.Fatal(err)
			}
			writeFile(t, dir, tt.newCode)
			if tt.newCode == "" {
				if err := os.Remove(filepath.Join(dir, "sync", "client.py")); err != nil {
					t.Fatal(err)
				}
			}
			_, _, err := Save(dir, with(t, tt.after), saidAll{})
			switch {
			case !tt.rejected && err != nil:
				t.Errorf("rejected: %v", err)
			case tt.rejected && (err == nil || !strings.Contains(err.Error(), "n1")):
				t.Errorf("error = %v, want one naming n1", err)
			}
		})
	}
}
