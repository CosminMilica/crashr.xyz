package cvimport

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"strings"
)

// System is the system prompt of a CV import run.
//
//go:embed prompts/import-system.md
var System string

//go:embed prompts/import.schema.json
var schema []byte

// Schema is the JSON schema of the run's answer, on one line.
func Schema() string {
	var out bytes.Buffer
	if err := json.Compact(&out, schema); err != nil {
		panic(err)
	}
	return out.String()
}

// Prompt fences the CV's text as data; a fence inside the text is taken out.
func Prompt(text string) string {
	text = strings.NewReplacer("<cv>", "", "</cv>", "").Replace(text)
	return "The CV:\n\n<cv>\n" + text + "\n</cv>\n"
}
