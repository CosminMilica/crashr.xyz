package a2ui

import (
	"encoding/json"

	"github.com/google/uuid"

	"cv/internal/models"
)

// SurfaceID is the surface of practice session id.
func SurfaceID(id uuid.UUID) string { return "practice-" + id.String() }

// Asked is the question on screen: its 1-based number among total.
type Asked struct {
	Question models.PracticeQuestion
	Number   int
	Total    int
}

func encode(messages ...Message) []json.RawMessage {
	out := make([]json.RawMessage, 0, len(messages))
	for _, message := range messages {
		message.Version = Version
		raw, err := json.Marshal(message)
		if err != nil {
			panic(err)
		}
		out = append(out, raw)
	}
	return out
}

func tree(surface string, components ...Component) Message {
	return Message{UpdateComponents: &UpdateComponents{SurfaceID: surface, Components: components}}
}

func column(id string, ids ...string) Component {
	return Component{"id": id, "component": "Column", "children": ids}
}

func button(id, name, variant string, context map[string]any) []Component {
	if context == nil {
		context = map[string]any{}
	}
	return []Component{
		{"id": id, "component": "Button", "child": id + "_label", "variant": variant, "action": map[string]any{"event": map[string]any{"name": name, "context": context}}},
		{"id": id + "_label", "component": "Text", "text": Bind(labels + "/" + id)},
	}
}

// actions is the row of buttons named, with their labels.
func actions(names ...string) []Component {
	row := Component{"id": "actions", "component": "Row", "children": names, "justify": "end"}
	out := []Component{row}
	for _, name := range names {
		switch name {
		case "submit":
			out = append(out, button(name, models.ActionSubmitAnswer, "primary", map[string]any{"answer": Bind("/answer")})...)
		case "next", "retry":
			out = append(out, button(name, name, "primary", nil)...)
		default:
			out = append(out, button(name, name, "borderless", nil)...)
		}
	}
	return out
}

func question(asked Asked) Component {
	c := Component{"id": "question", "component": "PracticeQuestion", "number": asked.Number, "total": asked.Total, "text": asked.Question.Text,
		"why": asked.Question.Why}
	if asked.Question.Source != "" {
		c["source"] = asked.Question.Source
	}
	return c
}

// given is the person's answer, as they sent it.
func given(answer string) []Component {
	return []Component{
		{"id": "given", "component": "Card", "child": "given_text"},
		{"id": "given_text", "component": "Text", "text": answer},
	}
}

// Start creates the surface of session id and asks its first question.
func Start(id uuid.UUID, asked Asked) []json.RawMessage {
	surface := SurfaceID(id)
	return append(encode(Message{CreateSurface: &CreateSurface{SurfaceID: surface, CatalogID: PracticeCatalog}}), Question(surface, asked)...)
}

// Question asks a question with an empty answer box.
func Question(surface string, asked Asked) []json.RawMessage {
	components := []Component{column("root", "question", "answer", "actions"), question(asked),
		{"id": "answer", "component": "TextField", "label": Bind(labels + "/answer"), "value": Bind("/answer"),
			"placeholder": Bind(labels + "/answerPlaceholder"), "variant": "longText"}}
	components = append(components, actions("submit", "skip", "finish")...)
	return encode(tree(surface, components...), Message{UpdateDataModel: &UpdateDataModel{SurfaceID: surface, Path: "/answer", Value: ""}})
}

// Thinking shows the answer while its feedback is written.
func Thinking(surface string, asked Asked, answer string) []json.RawMessage {
	components := append([]Component{column("root", "question", "given", "status"), question(asked)}, given(answer)...)
	components = append(components, Component{"id": "status", "component": "PracticeStatus", "state": "thinking"})
	return encode(tree(surface, components...))
}

// Failed says why the feedback could not be written, and offers to try again, skip or finish.
func Failed(surface string, asked Asked, answer, reason string) []json.RawMessage {
	components := append([]Component{column("root", "question", "given", "status", "actions"), question(asked)}, given(answer)...)
	components = append(components, Component{"id": "status", "component": "PracticeStatus", "state": "failed", "reason": reason})
	components = append(components, actions("retry", "skip", "finish")...)
	return encode(tree(surface, components...))
}

// Feedback shows the feedback on the answer.
func Feedback(surface string, asked Asked, answer string, feedback models.PracticeFeedback) []json.RawMessage {
	components := append([]Component{column("root", "question", "given", "feedback", "actions"), question(asked)}, given(answer)...)
	components = append(components, Component{"id": "feedback", "component": "AnswerFeedback", "verdict": feedback.Verdict,
		"landed": nonNil(feedback.Landed), "sharpen": nonNil(feedback.Sharpen), "stronger": nonNil(feedback.Stronger)})
	components = append(components, actions("next", "finish")...)
	return encode(tree(surface, components...))
}

// Summary lists every question of the session with how its answer went.
func Summary(surface string, questions []models.PracticeQuestion, answers []models.PracticeTurn) []json.RawMessage {
	list := []map[string]any{}
	for i, q := range questions {
		verdict := models.VerdictSkipped
		if i < len(answers) && answers[i].Verdict != "" {
			verdict = answers[i].Verdict
		}
		list = append(list, map[string]any{"number": i + 1, "text": q.Text, "verdict": verdict})
	}
	return encode(tree(surface, column("root", "summary"), Component{"id": "summary", "component": "PracticeSummary", "items": list}))
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
