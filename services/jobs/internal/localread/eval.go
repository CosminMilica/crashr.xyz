package localread

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// Labeled is a line of an ad with the requirements it was labeled with (tests/unit/testdata/local-llm).
type Labeled struct {
	ID       string `json:"id"`
	JobID    string `json:"job_id"`
	JobTitle string `json:"job_title"`
	Section  string `json:"section"`
	Line     string `json:"line"`
	Items    []Item `json:"items"`
}

// LoadLabeled reads the labeled lines from path.
func LoadLabeled(path string) ([]Labeled, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var lines []Labeled
	if err := json.Unmarshal(raw, &lines); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return lines, nil
}

// Finder finds the skills named in a text; *extract.Dictionary is one.
type Finder interface {
	Find(text string) []string
}

// Part is a share of the lines: "train" is the even-numbered ones, "val" the odd-numbered, "all" every one. A prompt is
// tuned on the train lines and then measured on the val lines it never saw.
func Part(lines []Labeled, part string) ([]Labeled, error) {
	var out []Labeled
	for i, line := range lines {
		switch part {
		case "all":
			out = append(out, line)
		case "train":
			if i%2 == 0 {
				out = append(out, line)
			}
		case "val":
			if i%2 == 1 {
				out = append(out, line)
			}
		default:
			return nil, fmt.Errorf("unknown part %q: train, val or all", part)
		}
	}
	return out, nil
}

// Unread are the lines the dictionary reads no skill from: what the model is asked about.
func Unread(lines []Labeled, dictionary Finder) []Labeled {
	var unread []Labeled
	for _, line := range lines {
		if len(dictionary.Find(line.Line)) == 0 {
			unread = append(unread, line)
		}
	}
	return unread
}

// Result is what a reader gave for a line: its items, or the reason it gave none.
type Result struct {
	ID     string `json:"id"`
	Read   []Item `json:"read"`
	Error  string `json:"error,omitempty"`
	Millis int64  `json:"millis"`
}

// LoadResults reads the results kept in a JSON lines file, by line id; a file that does not exist is no results.
func LoadResults(path string) (map[string]Result, error) {
	results := map[string]Result{}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return results, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		var result Result
		if err := json.Unmarshal(scanner.Bytes(), &result); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		results[result.ID] = result
	}
	return results, scanner.Err()
}

// Keep appends a result to a JSON lines file.
func Keep(path string, result Result) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(result)
	if err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.Write(append(raw, '\n')); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// Run reads each line not already in done, one at a time, and hands each result to keep. A reader that cannot be
// reached stops the run with ErrUnavailable; a line it cannot read is a result with its error, and the run goes on.
func Run(ctx context.Context, reader *Reader, lines []Labeled, done map[string]Result, keep func(Result) error) error {
	for _, line := range lines {
		if _, ok := done[line.ID]; ok {
			continue
		}
		started := time.Now()
		items, err := reader.Read(ctx, line.JobTitle, line.Section, line.Line)
		if errors.Is(err, ErrUnavailable) || ctx.Err() != nil {
			return fmt.Errorf("%w (after %d lines)", ErrUnavailable, len(done))
		}
		result := Result{ID: line.ID, Read: items, Millis: time.Since(started).Milliseconds()}
		if err != nil {
			result.Error = err.Error()
		}
		done[line.ID] = result
		if err := keep(result); err != nil {
			return err
		}
	}
	return nil
}

// Evaluation is a reader's score on the lines it was asked about.
type Evaluation struct {
	Score  Score
	Failed int
	// Asked is how many lines had a result; Seconds is their mean time.
	Asked   int
	Seconds float64
}

// Evaluate scores the results against the labels. A line with no result is left out; a line whose read failed counts as
// read empty, so a model that fails loses recall.
func Evaluate(lines []Labeled, results map[string]Result) Evaluation {
	var scored []Line
	var e Evaluation
	var millis int64
	for _, line := range lines {
		result, ok := results[line.ID]
		if !ok {
			continue
		}
		e.Asked++
		millis += result.Millis
		if result.Error != "" {
			e.Failed++
		}
		scored = append(scored, Line{Labels: line.Items, Read: result.Read})
	}
	e.Score = Measure(scored)
	if e.Asked > 0 {
		e.Seconds = float64(millis) / float64(e.Asked) / 1000
	}
	return e
}

// Passes is whether an evaluation meets the gate of the plan: precision and recall at least these.
func (e Evaluation) Passes(precision, recall float64) bool {
	return e.Score.Precision() >= precision && e.Score.Recall() >= recall
}

// Row is an evaluation as one line of a table.
func (e Evaluation) Row(name string) string {
	s := e.Score
	return fmt.Sprintf("%-10s %5d %6d %9.3f %7.3f %6.3f %6.3f %6.3f %7.3f %6.1fs", name, e.Asked, e.Failed, s.Precision(), s.Recall(), s.LineRecall(), s.KindAccuracy(), s.QuietRate(), float64(s.Read)/float64(max(e.Asked, 1)), e.Seconds)
}

// Header heads the table of Row.
const Header = "alias       lines failed precision  recall  lines   kind  quiet items/line  s/line"

// Misses lists what a reader missed and what it added that the labels lack, for a person to read: at most n lines.
func Misses(lines []Labeled, results map[string]Result, n int) []string {
	var out []string
	for _, line := range lines {
		result, ok := results[line.ID]
		if !ok {
			continue
		}
		var missed, added []string
		for _, label := range line.Items {
			if label.Kind != "trait" && !hasSkill(result.Read, label.Name) {
				missed = append(missed, label.Name)
			}
		}
		for _, item := range result.Read {
			if item.Kind != "trait" && !hasSkill(line.Items, item.Name) {
				added = append(added, item.Name)
			}
		}
		if len(missed) > 0 || len(added) > 0 {
			sort.Strings(missed)
			sort.Strings(added)
			out = append(out, fmt.Sprintf("%q missed [%s] added [%s]", clip(line.Line, 90), strings.Join(missed, "; "), strings.Join(added, "; ")))
		}
	}
	return out[:min(len(out), n)]
}

func hasSkill(items []Item, name string) bool {
	for _, item := range items {
		if item.Kind != "trait" && SameSkill(item.Name, name) {
			return true
		}
	}
	return false
}

func clip(text string, n int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= n {
		return string(runes)
	}
	return string(runes[:n]) + "…"
}
