package ship

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/asayenju/yousure/internal/git"
	"github.com/asayenju/yousure/internal/notes"
)

// comment is one line comment to publish, about the code of a note.
type comment struct {
	note notes.Note
	body string
}

// prefixes start an assumption's comment, so a reader knows if anyone checked it.
var prefixes = map[string]string{"unconfirmed": "Not checked:", "confirmed": "Confirmed:", "corrected": "Corrected:"}

// readComments returns the checked comments of file.
func readComments(root, file string) ([]comment, error) {
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("comments: %w", err)
	}
	var entries []struct {
		Note string `json:"note"`
		Body string `json:"body"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entries); err != nil {
		return nil, fmt.Errorf("comments: %w", err)
	}
	f, err := notes.Load(root)
	if err != nil {
		return nil, err
	}
	byID := map[string]notes.Note{}
	for _, n := range f.Notes {
		byID[n.ID] = n
	}

	var comments []comment
	seen := map[string]bool{}
	for _, e := range entries {
		n, ok := byID[e.Note]
		body := strings.TrimSpace(e.Body)
		switch {
		case !ok:
			return nil, fmt.Errorf("comments: there is no note %s", e.Note)
		case seen[e.Note]:
			return nil, fmt.Errorf("comments: note %s is there twice", e.Note)
		case n.Anchor == nil:
			return nil, fmt.Errorf("comments: note %s has no anchor, so no line to comment on", e.Note)
		case !anchored(root, n.Anchor):
			return nil, fmt.Errorf("comments: the code of note %s changed: update its anchor and save the notes", e.Note)
		case body == "":
			return nil, fmt.Errorf("comments: the body for note %s is empty", e.Note)
		case strings.Contains(body, "<!--"):
			return nil, fmt.Errorf("comments: the body for note %s holds an HTML comment marker", e.Note)
		case n.Type == "assumption" && !strings.HasPrefix(body, prefixes[n.Status]):
			return nil, fmt.Errorf("comments: note %s is an assumption, so its body must start with %q", e.Note, prefixes[n.Status])
		}
		if id, found := quotedNote(f, body); found {
			return nil, fmt.Errorf("comments: the body for note %s quotes the session (note %s): say it in your own words", e.Note, id)
		}
		seen[e.Note] = true
		comments = append(comments, comment{note: n, body: body})
	}
	return comments, nil
}

// anchored reports whether the noted lines still hold the noted code.
func anchored(root string, a *notes.Anchor) bool {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(a.File)))
	if err != nil {
		return false
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if a.Start > len(lines) {
		return false
	}
	return strings.Contains(strings.Join(lines[a.Start-1:min(a.End, len(lines))], "\n"),
		strings.ReplaceAll(a.Snippet, "\r\n", "\n"))
}

// reviewBody is the text of the review that holds the line comments.
const reviewBody = "Notes on the changed lines, from yousure."

// marker ends each comment, and tells a later run what was posted.
var marker = regexp.MustCompile(`<!-- yousure:note id=(.*?) code=(\S*) status=(\S+) -->`)

type lineComment struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Side      string `json:"side"`
	StartLine int    `json:"start_line,omitempty"`
	StartSide string `json:"start_side,omitempty"`
	Body      string `json:"body"`
}

// postedComment is a line comment already on the PR.
type postedComment struct {
	ID      int64  `json:"id"`
	Body    string `json:"body"`
	ReplyTo int64  `json:"in_reply_to_id"`
}

// postComments puts the comments on the PR, as one review. A comment posted
// before is left alone, or rewritten if its assumption has been answered since.
func postComments(s *State, prURL string, comments []comment, w io.Writer) error {
	if len(comments) == 0 {
		return nil
	}
	u, err := url.Parse(prURL)
	if err != nil {
		return err
	}
	// https://host/owner/repo/pull/number
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 4 || parts[2] != "pull" {
		return fmt.Errorf("%s is not a pull request URL", prURL)
	}
	repo := "repos/" + parts[0] + "/" + parts[1] + "/pulls/"
	existing, err := listComments(s.Root, u.Host, repo+parts[3]+"/comments")
	if err != nil {
		return err
	}
	ranges, err := hunks(s)
	if err != nil {
		return err
	}

	var add []lineComment
	var missed []string
	already, rewritten := 0, 0
	for _, c := range comments {
		a := c.note.Anchor
		body := fmt.Sprintf("%s\n\n<!-- yousure:note id=%s code=%s status=%s -->", c.body, c.note.ID, a.Hash, c.note.Status)

		var old *postedComment
		same := false
		for i, p := range existing {
			m := marker.FindStringSubmatch(p.Body)
			if p.ReplyTo == 0 && m != nil && m[1] == c.note.ID && m[2] == a.Hash {
				old, same = &existing[i], same || m[3] == c.note.Status
			}
		}
		switch {
		case same:
			already++
			continue
		case old != nil:
			endpoint := fmt.Sprintf("%scomments/%d", repo, old.ID)
			if err := send(s.Root, u.Host, "PATCH", endpoint, map[string]string{"body": body}); err != nil {
				return err
			}
			rewritten++
			continue
		}

		file := path.Clean(filepath.ToSlash(a.File))
		from, to, ok := fit(a.Start, a.End, ranges[file])
		if !ok {
			missed = append(missed, fmt.Sprintf("%s (%s:%d)", c.note.ID, file, a.Start))
			continue
		}
		lc := lineComment{Path: file, Line: to, Side: "RIGHT", Body: body}
		if from < to {
			lc.StartLine, lc.StartSide = from, "RIGHT"
		}
		add = append(add, lc)
	}

	if len(add) > 0 {
		head, err := git.Output(s.Root, "rev-parse", "HEAD")
		if err != nil {
			return err
		}
		review := map[string]any{"commit_id": head, "event": "COMMENT", "body": reviewBody, "comments": add}
		if err := send(s.Root, u.Host, "POST", repo+parts[3]+"/reviews", review); err != nil {
			return err
		}
		fmt.Fprintln(w, "commented on", len(add), "places")
	}
	if rewritten > 0 {
		fmt.Fprintln(w, "rewritten:", rewritten)
	}
	if already > 0 {
		fmt.Fprintln(w, "already posted:", already)
	}
	for _, m := range missed {
		fmt.Fprintln(w, "not placed:", m)
	}
	return nil
}

// listComments returns the line comments of a PR.
func listComments(root, host, endpoint string) ([]postedComment, error) {
	out, err := gh(root, "api", "--hostname", host, "--paginate", endpoint)
	if err != nil {
		return nil, err
	}
	// Some versions of gh print one list for each page.
	var all []postedComment
	dec := json.NewDecoder(strings.NewReader(out))
	for dec.More() {
		var page []postedComment
		if err := dec.Decode(&page); err != nil {
			return nil, fmt.Errorf("gh api: %w", err)
		}
		all = append(all, page...)
	}
	return all, nil
}

// send makes a GitHub API request with value as its JSON body.
func send(root, host, method, endpoint string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp("", "yousure-api-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	_, err = gh(root, "api", "--hostname", host, "--method", method, endpoint, "--input", file.Name())
	return err
}

// quotedNote returns the note whose quote from the session text repeats.
func quotedNote(f *notes.File, text string) (id string, found bool) {
	squash := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	published := squash(text)
	for _, n := range f.Notes {
		if n.Evidence == nil {
			continue
		}
		if q := squash(n.Evidence.Quote); utf8.RuneCountInString(q) >= 10 && strings.Contains(published, q) {
			return n.ID, true
		}
	}
	return "", false
}
