// Package a2ui builds the A2UI v1.0 messages (https://a2ui.org) that draw the practice surface, and checks them and
// the actions the renderer sends against the practice catalog.
package a2ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Version is the A2UI version every message carries.
const Version = "1.0"

// PracticeCatalog is the catalog the practice surface is drawn with.
const PracticeCatalog = "crashr.xyz:practice/v1"

// Message is one agent-to-renderer message; exactly one body is set.
type Message struct {
	Version          string            `json:"version"`
	CreateSurface    *CreateSurface    `json:"createSurface,omitempty"`
	UpdateComponents *UpdateComponents `json:"updateComponents,omitempty"`
	UpdateDataModel  *UpdateDataModel  `json:"updateDataModel,omitempty"`
	DeleteSurface    *DeleteSurface    `json:"deleteSurface,omitempty"`
}

type CreateSurface struct {
	SurfaceID string `json:"surfaceId"`
	CatalogID string `json:"catalogId"`
}

type UpdateComponents struct {
	SurfaceID  string      `json:"surfaceId"`
	Components []Component `json:"components"`
}

type UpdateDataModel struct {
	SurfaceID string `json:"surfaceId"`
	Path      string `json:"path"`
	Value     any    `json:"value"`
}

type DeleteSurface struct {
	SurfaceID string `json:"surfaceId"`
}

// Component is one component of a surface: its id, its catalog name under "component" and its properties.
type Component map[string]any

// Bind is a value read from the surface's data model at path.
func Bind(path string) map[string]any { return map[string]any{"@path": path} }

// ClientMessage is a renderer-to-agent message; the practice surface sends only actions.
type ClientMessage struct {
	Version string  `json:"version"`
	Action  *Action `json:"action"`
}

// Action is a tap on a component whose action names an event.
type Action struct {
	Name              string         `json:"name"`
	SurfaceID         string         `json:"surfaceId"`
	SourceComponentID string         `json:"sourceComponentId"`
	Timestamp         string         `json:"timestamp"`
	Context           map[string]any `json:"context"`
}

type kind int

const (
	text kind = iota
	dynamic
	integer
	children
	child
	action
	texts
	items
)

type prop struct {
	kind     kind
	required bool
	enum     []string
}

var (
	justify = []string{"start", "center", "end", "spaceBetween", "spaceAround", "spaceEvenly", "stretch"}
	align   = []string{"start", "center", "end", "stretch"}
)

// catalog is crashr.xyz:practice/v1: each component and the properties it takes.
var catalog = map[string]map[string]prop{
	"Column":    {"children": {kind: children, required: true}, "justify": {kind: text, enum: justify}, "align": {kind: text, enum: align}},
	"Row":       {"children": {kind: children, required: true}, "justify": {kind: text, enum: justify}, "align": {kind: text, enum: align}},
	"Card":      {"child": {kind: child, required: true}},
	"Text":      {"text": {kind: dynamic, required: true}, "variant": {kind: text, enum: []string{"body", "caption"}}},
	"Divider":   {},
	"Button":    {"child": {kind: child, required: true}, "variant": {kind: text, enum: []string{"default", "primary", "borderless"}}, "action": {kind: action, required: true}},
	"TextField": {"label": {kind: dynamic, required: true}, "value": {kind: dynamic, required: true}, "placeholder": {kind: dynamic}, "variant": {kind: text, enum: []string{"longText"}}},
	"PracticeQuestion": {"number": {kind: integer, required: true}, "total": {kind: integer, required: true}, "text": {kind: text, required: true},
		"why": {kind: text}, "source": {kind: text, required: true, enum: []string{"ad", "round"}}},
	"AnswerFeedback": {"verdict": {kind: text, required: true, enum: []string{"strong", "solid", "gap"}}, "landed": {kind: texts, required: true},
		"sharpen": {kind: texts, required: true}, "stronger": {kind: texts, required: true}},
	"PracticeStatus":  {"state": {kind: text, required: true, enum: []string{"thinking", "failed"}}, "reason": {kind: text}},
	"PracticeSummary": {"items": {kind: items, required: true}},
}

// labels is the part of the data model the renderer fills with the app's words; the server never writes it.
const labels = "/labels"

// Validate checks one message against A2UI v1.0 and the practice catalog. An updateComponents holds the whole tree:
// a root, every id once, and every child it names.
func Validate(raw json.RawMessage) error {
	var message map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&message); err != nil {
		return err
	}
	if message["version"] != Version {
		return fmt.Errorf("version %v is not %s", message["version"], Version)
	}
	if len(message) != 2 {
		return errors.New("a message has a version and one body")
	}
	for name, body := range message {
		if name == "version" {
			continue
		}
		object, ok := body.(map[string]any)
		if !ok {
			return fmt.Errorf("%s is not an object", name)
		}
		if surface, _ := object["surfaceId"].(string); surface == "" {
			return fmt.Errorf("%s has no surfaceId", name)
		}
		switch name {
		case "createSurface":
			return only(object, "createSurface", func(key string) bool { return key == "catalogId" }, func() error {
				if object["catalogId"] != PracticeCatalog {
					return fmt.Errorf("catalog %v is not %s", object["catalogId"], PracticeCatalog)
				}
				return nil
			})
		case "updateComponents":
			return only(object, "updateComponents", func(key string) bool { return key == "components" }, func() error {
				return validateTree(object["components"])
			})
		case "updateDataModel":
			return only(object, "updateDataModel", func(key string) bool { return key == "path" || key == "value" }, func() error {
				path, _ := object["path"].(string)
				if _, ok := object["value"]; !ok {
					return errors.New("updateDataModel has no value")
				}
				if !strings.HasPrefix(path, "/") || path == "/" || path == labels || strings.HasPrefix(path, labels+"/") {
					return fmt.Errorf("updateDataModel may not write %q", path)
				}
				return nil
			})
		case "deleteSurface":
			return only(object, "deleteSurface", func(string) bool { return false }, func() error { return nil })
		}
		return fmt.Errorf("unknown message %s", name)
	}
	return nil
}

// only checks that object holds surfaceId and the keys allowed, then runs check.
func only(object map[string]any, name string, allowed func(string) bool, check func() error) error {
	for key := range object {
		if key != "surfaceId" && !allowed(key) {
			return fmt.Errorf("%s has an unknown key %s", name, key)
		}
	}
	return check()
}

func validateTree(value any) error {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return errors.New("components is not a list of components")
	}
	ids, referenced := map[string]bool{}, []string{}
	for i, item := range list {
		component, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("component %d is not an object", i)
		}
		id, _ := component["id"].(string)
		if id == "" || ids[id] {
			return fmt.Errorf("component %d has no id or repeats %q", i, id)
		}
		ids[id] = true
		refs, err := validateComponent(component)
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		referenced = append(referenced, refs...)
	}
	if !ids["root"] {
		return errors.New("no root component")
	}
	for _, id := range referenced {
		if !ids[id] {
			return fmt.Errorf("%q is named but not sent", id)
		}
	}
	return nil
}

// validateComponent checks one component's properties and returns the ids it names.
func validateComponent(component map[string]any) ([]string, error) {
	name, _ := component["component"].(string)
	props, ok := catalog[name]
	if !ok {
		return nil, fmt.Errorf("unknown component %q", name)
	}
	refs := []string{}
	for key, value := range component {
		if key == "id" || key == "component" {
			continue
		}
		spec, ok := props[key]
		if !ok {
			return nil, fmt.Errorf("%s takes no %s", name, key)
		}
		named, err := validateProp(spec, value)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", name, key, err)
		}
		refs = append(refs, named...)
	}
	for key, spec := range props {
		if _, ok := component[key]; spec.required && !ok {
			return nil, fmt.Errorf("%s needs %s", name, key)
		}
	}
	return refs, nil
}

func validateProp(spec prop, value any) ([]string, error) {
	switch spec.kind {
	case text:
		s, ok := value.(string)
		if !ok || (spec.enum != nil && !slices.Contains(spec.enum, s)) {
			return nil, fmt.Errorf("%v is not allowed", value)
		}
	case dynamic:
		if !isDynamic(value) {
			return nil, errors.New("is not a string or a binding")
		}
	case integer:
		number, ok := value.(json.Number)
		if _, err := number.Int64(); !ok || err != nil {
			return nil, errors.New("is not an integer")
		}
	case child:
		id, ok := value.(string)
		if !ok || id == "" {
			return nil, errors.New("is not an id")
		}
		return []string{id}, nil
	case children:
		return stringList(value, true)
	case texts:
		_, err := stringList(value, false)
		return nil, err
	case action:
		return nil, validateAction(value)
	case items:
		return nil, validateItems(value)
	}
	return nil, nil
}

func isDynamic(value any) bool {
	switch v := value.(type) {
	case string:
		return true
	case map[string]any:
		path, ok := v["@path"].(string)
		return ok && len(v) == 1 && strings.HasPrefix(path, "/")
	}
	return false
}

func stringList(value any, ids bool) ([]string, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, errors.New("is not a list")
	}
	out := []string{}
	for _, item := range list {
		s, ok := item.(string)
		if !ok || (ids && s == "") {
			return nil, errors.New("holds something other than text")
		}
		out = append(out, s)
	}
	return out, nil
}

func validateAction(value any) error {
	object, ok := value.(map[string]any)
	event, isEvent := object["event"].(map[string]any)
	if !ok || len(object) != 1 || !isEvent {
		return errors.New("is not an event")
	}
	if name, _ := event["name"].(string); name == "" {
		return errors.New("event has no name")
	}
	for key, value := range event {
		switch key {
		case "name":
		case "context":
			context, ok := value.(map[string]any)
			if !ok {
				return errors.New("context is not an object")
			}
			for _, entry := range context {
				if binding, ok := entry.(map[string]any); ok && !isDynamic(binding) {
					return errors.New("context holds an object that is not a binding")
				}
			}
		default:
			return fmt.Errorf("event takes no %s", key)
		}
	}
	return nil
}

func validateItems(value any) error {
	list, ok := value.([]any)
	if !ok {
		return errors.New("is not a list")
	}
	verdicts := []string{"strong", "solid", "gap", "skipped"}
	for _, entry := range list {
		item, ok := entry.(map[string]any)
		if !ok || len(item) != 3 {
			return errors.New("an item is not {number, text, verdict}")
		}
		if _, err := validateProp(prop{kind: integer}, item["number"]); err != nil {
			return err
		}
		if _, err := validateProp(prop{kind: text}, item["text"]); err != nil {
			return err
		}
		if _, err := validateProp(prop{kind: text, enum: verdicts}, item["verdict"]); err != nil {
			return err
		}
	}
	return nil
}
