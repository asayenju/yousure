// Package session reads what was said in a Claude Code session, so that a quote
// in a note can be checked. The transcript format is internal to Claude Code and
// may change, so everything that knows about it lives here.
package session

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// minQuote is the shortest quote that proves anything. "yes" would match almost
// any session.
const minQuote = 10

var (
	validID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	// Text that Claude Code puts into a user message but nobody typed.
	injected = regexp.MustCompile(`(?s)<(system-reminder|local-command-caveat|local-command-stdout|local-command-stderr|command-name|command-message|ide_opened_file|ide_selection)>.*?</(system-reminder|local-command-caveat|local-command-stdout|local-command-stderr|command-name|command-message|ide_opened_file|ide_selection)>`)
)

// Transcript holds the messages of one session, by who wrote them.
type Transcript struct {
	said map[string][]string // "user" or "agent"
}

// Load reads the session id from the Claude Code config folder, including its
// subagents. It fails if there is nothing to check quotes against.
func Load(config, id string) (*Transcript, error) {
	// The id goes into a glob pattern.
	if !validID.MatchString(id) {
		return nil, errors.New("session: no usable session id")
	}
	main, err := filepath.Glob(filepath.Join(config, "projects", "*", id+".jsonl"))
	if err != nil || len(main) == 0 {
		return nil, fmt.Errorf("session: no transcript for session %s", id)
	}
	subagents, err := filepath.Glob(filepath.Join(config, "projects", "*", id, "subagents", "*.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("session: %w", err)
	}

	t := &Transcript{said: map[string][]string{}}
	for _, path := range main {
		if err := t.read(path, false); err != nil {
			return nil, err
		}
	}
	for _, path := range subagents {
		if err := t.read(path, true); err != nil {
			return nil, err
		}
	}
	if len(t.said) == 0 {
		return nil, fmt.Errorf("session: no messages recognized in the transcript of %s", id)
	}
	return t, nil
}

// Contains reports whether speaker, "user" or "agent", wrote quote in one
// message. Runs of whitespace count as one space.
func (t *Transcript) Contains(speaker, quote string) bool {
	quote = normalize(quote)
	if utf8.RuneCountInString(quote) < minQuote {
		return false
	}
	for _, message := range t.said[speaker] {
		if strings.Contains(message, quote) {
			return true
		}
	}
	return false
}

func normalize(s string) string { return strings.Join(strings.Fields(s), " ") }

type origin struct{ Kind string }

// human reports whether a person wrote the message. Older entries have no origin.
func (o *origin) human() bool { return o == nil || o.Kind == "human" }

type entry struct {
	Type             string
	IsMeta           bool
	IsCompactSummary bool
	Origin           *origin
	Message          struct{ Content json.RawMessage }
	ToolUseResult    json.RawMessage
	Attachment       struct {
		Type   string
		Origin *origin
		Prompt json.RawMessage
	}
}

type block struct {
	Type      string
	Text      string
	ID        string
	Name      string
	ToolUseID string `json:"tool_use_id"`
}

// blocks reads content that is either a string or a list of blocks.
func blocks(content json.RawMessage) []block {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return []block{{Type: "text", Text: s}}
	}
	var list []block
	_ = json.Unmarshal(content, &list)
	return list
}

func (t *Transcript) add(speaker, text string) {
	if text = normalize(injected.ReplaceAllString(text, " ")); text != "" {
		t.said[speaker] = append(t.said[speaker], text)
	}
}

// read adds the messages of one transcript file. In a subagent's file the
// prompts were written by the agent, so everything in it counts as the agent.
func (t *Transcript) read(path string, subagent bool) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("session: %w", err)
	}
	defer file.Close()

	user := "user"
	if subagent {
		user = "agent"
	}
	questions := map[string]bool{} // ids of AskUserQuestion calls
	r := bufio.NewReader(file)     // lines can be too long for a Scanner
	for {
		line, err := r.ReadBytes('\n')
		var e entry
		// A line that does not parse, such as one still being written, is skipped.
		if json.Unmarshal(line, &e) == nil {
			switch {
			case e.Type == "assistant":
				for _, b := range blocks(e.Message.Content) {
					switch {
					case b.Type == "text":
						t.add("agent", b.Text)
					case b.Type == "tool_use" && b.Name == "AskUserQuestion":
						questions[b.ID] = true
					}
				}
			case e.Type == "user" && !e.IsMeta && !e.IsCompactSummary && e.Origin.human():
				for _, b := range blocks(e.Message.Content) {
					switch {
					case b.Type == "text":
						t.add(user, b.Text)
					case b.Type == "tool_result" && questions[b.ToolUseID]:
						// The only tool result that holds the user's own words.
						var result struct{ Answers map[string]string }
						_ = json.Unmarshal(e.ToolUseResult, &result)
						for _, answer := range result.Answers {
							t.add(user, answer)
						}
					}
				}
			case e.Type == "attachment" && e.Attachment.Type == "queued_command" &&
				e.Attachment.Origin != nil && e.Attachment.Origin.Kind == "human":
				// A message typed while the agent was working.
				for _, b := range blocks(e.Attachment.Prompt) {
					if b.Type == "text" {
						t.add(user, b.Text)
					}
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("session: %w", err)
		}
	}
}
