// Package localread reads the requirements of an ad line with a model, for the lines the skills dictionary leaves
// unread (docs/plans/2026-12-02-local-llm.md, phase 2). The model answers a closed schema: a kind from a list and a
// short name. The prompt lists the kinds, because the schema alone does not show them to the model.
package localread

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"jobs/internal/extract"
)

// Kinds a requirement can have; the schema and the prompt list the same seven.
var Kinds = []string{"skill", "certification", "language", "degree", "years", "trait", "other"}

// MaxItems is how many requirements one line gives; the schema holds the model to it, Parse to the rest.
const MaxItems = 8

// MaxName is the longest name Parse keeps.
const MaxName = 80

// Task is the name a run carries in the agents service's record.
const Task = "requirements"

//go:embed prompts/read-system.md
var System string

//go:embed prompts/read.schema.json
var schemaRaw []byte

// Schema is the answer's JSON schema on one line.
func Schema() string {
	var out bytes.Buffer
	if err := json.Compact(&out, schemaRaw); err != nil {
		panic(err)
	}
	return out.String()
}

// Item is one requirement.
type Item struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// Request is one run: the prompts and schema, and where to run them.
type Request struct {
	Task     string
	System   string
	Prompt   string
	Schema   string
	Provider string
	Model    string
}

// Runner runs a request and returns the structured answer; *Agents is one.
type Runner interface {
	Run(ctx context.Context, req Request) (json.RawMessage, error)
}

// Failures of a read.
var (
	// ErrUnavailable: the model did not answer; the caller keeps what the dictionary read.
	ErrUnavailable = errors.New("localread: model unavailable")
	// ErrFailed: the model answered, and the answer is unusable.
	ErrFailed = errors.New("localread: run failed")
)

// Prompt is the user message for one line: the ad's title, whether the line asks or only hopes, and the line.
func Prompt(title, section, line string) string {
	asks := "requirements"
	if section == "bonuses" {
		asks = "nice to have"
	}
	return fmt.Sprintf("Ad: %s\nSection: %s\nLine: %s", strings.TrimSpace(title), asks, strings.TrimSpace(line))
}

// Parse reads an answer into its items: kinds from Kinds, names filled and at most MaxName long, no repeats, at most
// MaxItems. An answer that is not an object with an items list is an error.
func Parse(raw json.RawMessage) ([]Item, error) {
	var answer struct {
		Items *[]Item `json:"items"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil || answer.Items == nil {
		return nil, fmt.Errorf("%w: no items list", ErrFailed)
	}
	items := []Item{}
	for _, item := range *answer.Items {
		item.Name = strings.TrimSpace(item.Name)
		if !slices.Contains(Kinds, item.Kind) || item.Name == "" || len([]rune(item.Name)) > MaxName {
			return nil, fmt.Errorf("%w: bad item %+v", ErrFailed, item)
		}
		if !slices.Contains(items, item) {
			items = append(items, item)
		}
	}
	if len(items) > MaxItems {
		return nil, fmt.Errorf("%w: %d items", ErrFailed, len(items))
	}
	return items, nil
}

// Reader reads lines with a model.
type Reader struct {
	runner   Runner
	provider string
	model    string
	system   string
}

// NewReader reads with runner on provider and model; an empty model is the provider's default.
func NewReader(runner Runner, provider, model string) *Reader {
	return &Reader{runner: runner, provider: provider, model: model, system: System}
}

// WithSystem reads with another system prompt, to try a wording before it replaces System.
func (r *Reader) WithSystem(system string) *Reader {
	copied := *r
	copied.system = system
	return &copied
}

// Read lists the requirements of one line of the ad titled title; section is "qualifications" or "bonuses".
func (r *Reader) Read(ctx context.Context, title, section, line string) ([]Item, error) {
	raw, err := r.runner.Run(ctx, Request{Task: Task, System: r.system, Prompt: Prompt(title, section, line), Schema: Schema(), Provider: r.provider, Model: r.model})
	if err != nil {
		return nil, err
	}
	return Parse(raw)
}

// words folds a skill name to its words, so "CI/CD" and "ci cd" are one name.
func words(name string) string {
	folded := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' || r == '#' {
			return r
		}
		return ' '
	}, extract.Fold(name))
	return " " + strings.Join(strings.Fields(folded), " ") + " "
}

// SameSkill is whether two names are one skill: equal, or one is whole words of the other ("REST" in "REST APIs"); two
// longer names, of three words or more, are one when at least half their words are shared ("BSc and MSc in Computer
// Science" and "BSc/MSc in Computer Science or a related field").
func SameSkill(a, b string) bool {
	wa, wb := words(a), words(b)
	if wa == wb || strings.Contains(wa, wb) || strings.Contains(wb, wa) {
		return true
	}
	ta, tb := strings.Fields(wa), strings.Fields(wb)
	if len(ta) < 3 && len(tb) < 3 {
		return false
	}
	shared := 0
	for _, word := range slices.Compact(slices.Sorted(slices.Values(ta))) {
		if slices.Contains(tb, word) {
			shared++
		}
	}
	union := len(slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(ta), tb...)))))
	return union > 0 && float64(shared)/float64(union) >= 0.5
}
