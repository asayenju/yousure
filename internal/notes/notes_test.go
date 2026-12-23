package notes

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// docExample returns the example in the format doc, so the two cannot drift apart.
func docExample(t *testing.T) []byte {
	t.Helper()
	doc, err := os.ReadFile("../../docs/notes-format.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)```json\n(.*?)```").FindSubmatch(doc)
	if m == nil {
		t.Fatal("no json example in the format doc")
	}
	return m[1]
}

type object = map[string]any

// edit returns the doc example after change has been applied to it.
// note is the second note: high risk, no evidence and no recorded reason.
func edit(t *testing.T, change func(file, note object)) []byte {
	t.Helper()
	var file object
	if err := json.Unmarshal(docExample(t), &file); err != nil {
		t.Fatal(err)
	}
	change(file, file["notes"].([]any)[1].(object))
	out, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestParseKeepsEveryField(t *testing.T) {
	f, err := Parse(docExample(t))
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(docExample(t), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip changed the file:\n%s", out)
	}
}

func TestParseAccepts(t *testing.T) {
	tests := map[string]func(file, note object){
		"low risk reason without a quote": func(_, n object) {
			n["risk"], n["why"] = "low", "Seemed tidier"
		},
		"high risk reason with a quote": func(_, n object) {
			n["why"] = "The endpoint only reads"
			n["evidence"] = object{"speaker": "agent", "quote": "this endpoint only reads"}
		},
		"corrected with an answer": func(_, n object) {
			n["status"], n["answer"] = "corrected", "It is not safe"
		},
		"low risk decided by user without a quote": func(_, n object) {
			n["risk"], n["decidedBy"] = "low", "user"
		},
		"modified note": func(_, n object) {
			n["previous"] = object{"text": "Old claim", "status": "confirmed", "answer": nil}
		},
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(edit(t, change)); err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestParseRejects(t *testing.T) {
	tests := map[string]struct {
		change func(file, note object)
		want   string // must appear in the error
	}{
		"wrong version":      {func(f, _ object) { f["version"] = 2 }, "version"},
		"empty branch":       {func(f, _ object) { f["branch"] = "" }, "branch"},
		"missing file field": {func(f, _ object) { delete(f, "intents") }, "intents"},
		"null notes":         {func(f, _ object) { f["notes"] = nil }, "notes"},
		"missing note field": {func(_, n object) { delete(n, "answer") }, "answer"},
		"unknown field":      {func(_, n object) { n["rsik"] = "high" }, "rsik"},
		"duplicate note id":  {func(_, n object) { n["id"] = "n1" }, "duplicate"},
		"duplicate intent id": {func(f, _ object) {
			f["intents"] = append(f["intents"].([]any), object{"id": "i1", "text": "x"})
		}, "duplicate"},
		"unknown intent": {func(_, n object) { n["intent"] = "i9" }, "intent"},
		"bad type":       {func(_, n object) { n["type"] = "guess" }, "type"},
		"bad risk":       {func(_, n object) { n["risk"] = "critical" }, "risk"},
		"bad status":     {func(_, n object) { n["status"] = "done" }, "status"},
		"bad decidedBy":  {func(_, n object) { n["decidedBy"] = "agreed" }, "decidedBy"},
		"empty text":     {func(_, n object) { n["text"] = " " }, "text"},
		"two line text":  {func(_, n object) { n["text"] = "a\nb" }, "text"},
		"empty why":      {func(_, n object) { n["why"] = "" }, "why"},
		"high risk reason without a quote": {func(_, n object) {
			n["why"] = "It seemed safe"
		}, "no reason recorded"},
		"medium risk reason without a quote": {func(_, n object) {
			n["risk"], n["why"] = "medium", "It seemed safe"
		}, "no reason recorded"},
		"decided by user, no quote": {func(_, n object) { n["decidedBy"] = "user" }, "decidedBy"},
		"decided by user, agent quote": {func(_, n object) {
			n["decidedBy"], n["evidence"] = "user", object{"speaker": "agent", "quote": "q"}
		}, "decidedBy"},
		"empty quote": {func(_, n object) {
			n["evidence"] = object{"speaker": "user", "quote": ""}
		}, "quote"},
		"bad speaker": {func(_, n object) {
			n["evidence"] = object{"speaker": "tool", "quote": "q"}
		}, "speaker"},
		"missing evidence field": {func(_, n object) {
			n["evidence"] = object{"quote": "q"}
		}, "speaker"},
		"anchor without snippet": {func(_, n object) { n["anchor"].(object)["snippet"] = "" }, "snippet"},
		"anchor start of zero":   {func(_, n object) { n["anchor"].(object)["start"] = 0 }, "start"},
		"anchor ends early":      {func(_, n object) { n["anchor"].(object)["end"] = 1 }, "end"},
		"absolute anchor path":   {func(_, n object) { n["anchor"].(object)["file"] = "/etc/passwd" }, "file"},
		"anchor path escapes":    {func(_, n object) { n["anchor"].(object)["file"] = "../x" }, "file"},
		"corrected, no answer":   {func(_, n object) { n["status"] = "corrected" }, "answer"},
		"confirmed with answer":  {func(_, n object) { n["answer"] = "yes" }, "answer"},
		"bad previous status": {func(_, n object) {
			n["previous"] = object{"text": "Old", "status": "stale", "answer": nil}
		}, "previous"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(edit(t, tt.change))
			if err == nil {
				t.Fatal("accepted")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not mention %q", err, tt.want)
			}
		})
	}
}

func TestParseRejectsBadJSON(t *testing.T) {
	for name, data := range map[string]string{
		"not json":      "nope",
		"trailing data": string(docExample(t)) + "{}",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(data)); err == nil {
				t.Error("accepted")
			}
		})
	}
}
