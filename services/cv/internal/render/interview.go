package render

import (
	"bytes"
	htmltemplate "html/template"
	"strings"

	"cv/internal/cvdoc"
	"cv/internal/models"
)

// Interview is an interview prep to export: the CV's header, the prep's language, its content as the person edited it
// and the person's story bank its questions point to.
type Interview struct {
	Header   models.CvDocument
	Language string
	Content  models.InterviewContent
	Bank     []models.Story
}

// interviewWords are the prep's headings and labels in its language.
type interviewWords struct {
	Title, Pitch, Questions, Why, Reply, Answer, Stories, Situation, Task, Action, Result, Ask, Source string
}

var interviewIn = map[string]interviewWords{
	cvdoc.English: {Title: "Interview prep", Pitch: "Your pitch", Questions: "Likely questions", Why: "Why they ask", Reply: "Your answer", Answer: "Answer with",
		Stories: "Your stories", Situation: "Situation", Task: "Task", Action: "Action", Result: "Result",
		Ask: "Questions to ask", Source: "Source"},
	cvdoc.Romanian: {Title: "Pregătire pentru interviu", Pitch: "Prezentarea ta", Questions: "Întrebări probabile", Why: "De ce întreabă",
		Reply: "Răspunsul tău", Answer: "Răspunde cu",
		Stories: "Poveștile tale", Situation: "Situația", Task: "Sarcina", Action: "Acțiunea", Result: "Rezultatul",
		Ask: "Întrebări pentru intervievator", Source: "Sursa"},
}

// MaxSourceFact is how much of a cited fact a source line prints.
const MaxSourceFact = 80

// interviewQuestion is a question as printed, with the title of the story that answers it.
type interviewQuestion struct {
	Text, Why, Reply, Answer string
}

// interviewStory is a story as printed, with its source line.
type interviewStory struct {
	Title, Situation, Task, Action, Result, Source string
}

// printable is the prep as the files print it.
func (i Interview) printable() (interviewWords, []interviewQuestion, []interviewStory) {
	words := interviewIn[cvdoc.LanguageOf(i.Language)]
	titles := map[string]string{}
	for _, story := range i.Bank {
		titles[story.ID.String()] = story.Title
	}
	stories := []interviewStory{}
	for _, story := range i.Content.Stories {
		titles[story.ID] = story.Title
		stories = append(stories, interviewStory{Title: story.Title, Situation: story.Situation, Task: story.Task,
			Action: story.Action, Result: story.Result, Source: sourceLine(story, i.Content.Sources)})
	}
	questions := []interviewQuestion{}
	for _, question := range i.Content.Questions {
		printed := interviewQuestion{Text: question.Text, Why: question.Why, Reply: strings.Join(question.Answer, " ")}
		if question.Story != nil {
			printed.Answer = titles[*question.Story]
		}
		questions = append(questions, printed)
	}
	return words, questions, stories
}

// sourceLine names where a story comes from and, briefly, the facts it cites.
func sourceLine(story models.InterviewStory, sources map[string]string) string {
	parts := []string{}
	for _, id := range story.Facts {
		text := strings.TrimSuffix(strings.TrimSpace(sources[id]), ".")
		if text == "" || strings.HasPrefix(text, story.From) && story.From != "" {
			continue
		}
		if runes := []rune(text); len(runes) > MaxSourceFact {
			text = strings.TrimSpace(string(runes[:MaxSourceFact])) + "…"
		}
		parts = append(parts, text)
	}
	line := strings.Join(parts, "; ")
	if story.From != "" {
		line = strings.TrimSuffix(story.From+": "+line, ": ")
	}
	return line
}

const interviewCSS = `
  .title { margin: 10pt 0 0; font-size: 12pt; font-weight: 700; }
  .question { margin-top: 5pt; break-inside: avoid; }
  .label { font-weight: 700; }
  .source { margin-top: 2pt; font-size: 8.5pt; font-style: italic; color: #444444; }
  ol { margin: 1pt 0 0; padding-left: 15pt; }
`

var interviewPage = htmltemplate.Must(htmltemplate.New("interview").Funcs(htmltemplate.FuncMap{"join": strings.Join}).Parse(`<!doctype html>
<html lang="{{.Language}}">
<head>
<meta charset="utf-8">
<title>{{if .Header.Name}}{{.Header.Name}} – {{.Words.Title}}{{else}}{{.Words.Title}}{{end}}</title>
<style>
{{.CSS}}
</style>
</head>
<body>
<header>
{{- if .Header.Name}}
  <p class="name">{{.Header.Name}}</p>
  <p class="headline">{{.Header.Headline}}</p>
{{- else}}
  <p class="name">{{.Header.Headline}}</p>
{{- end}}
{{- if .Header.Contact}}
  <p class="line">{{join .Header.Contact " · "}}</p>
{{- end}}
{{- if .Header.Links}}
  <p class="line">{{join .Header.Links " · "}}</p>
{{- end}}
</header>
<p class="title">{{.Words.Title}}</p>
{{- if .Pitch}}
<section>
  <h2>{{.Words.Pitch}}</h2>
  <p>{{join .Pitch " "}}</p>
</section>
{{- end}}
{{- if .Questions}}
<section>
  <h2>{{.Words.Questions}}</h2>
{{- range .Questions}}
  <div class="question">
    <h3>{{.Text}}</h3>
{{- if .Why}}
    <p><span class="label">{{$.Words.Why}}:</span> {{.Why}}</p>
{{- end}}
{{- if .Reply}}
    <p><span class="label">{{$.Words.Reply}}:</span> {{.Reply}}</p>
{{- end}}
{{- if .Answer}}
    <p><span class="label">{{$.Words.Answer}}:</span> {{.Answer}}</p>
{{- end}}
  </div>
{{- end}}
</section>
{{- end}}
{{- if .Stories}}
<section>
  <h2>{{.Words.Stories}}</h2>
{{- range .Stories}}
  <div class="entry">
    <h3>{{.Title}}</h3>
    <p><span class="label">{{$.Words.Situation}}:</span> {{.Situation}}</p>
    <p><span class="label">{{$.Words.Task}}:</span> {{.Task}}</p>
    <p><span class="label">{{$.Words.Action}}:</span> {{.Action}}</p>
    <p><span class="label">{{$.Words.Result}}:</span> {{.Result}}</p>
{{- if .Source}}
    <p class="source">{{$.Words.Source}}: {{.Source}}</p>
{{- end}}
  </div>
{{- end}}
</section>
{{- end}}
{{- if .Ask}}
<section>
  <h2>{{.Words.Ask}}</h2>
  <ol>{{range .Ask}}<li>{{.}}</li>{{end}}</ol>
</section>
{{- end}}
</body>
</html>
`))

// InterviewHTML is the prep as a printable page in one of the Templates.
func InterviewHTML(interview Interview, template string) (string, error) {
	words, questions, stories := interview.printable()
	var out bytes.Buffer
	err := interviewPage.Execute(&out, struct {
		Header    models.CvDocument
		Language  string
		Words     interviewWords
		Pitch     []string
		Questions []interviewQuestion
		Stories   []interviewStory
		Ask       []string
		CSS       htmltemplate.CSS
	}{interview.Header, cvdoc.LanguageOf(interview.Language), words, interview.Content.Pitch, questions, stories, interview.Content.Ask,
		htmltemplate.CSS(baseCSS) + lookOf(template).css + interviewCSS})
	return out.String(), err
}

// labeled is a paragraph that starts with a bold label.
func labeled(label, text string) string {
	return `<w:p><w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">` + escape(label+": ") + `</w:t></w:r>` +
		`<w:r><w:t xml:space="preserve">` + escape(text) + `</w:t></w:r></w:p>`
}

// InterviewDOCX is the prep as a Word document in one of the Templates.
func InterviewDOCX(interview Interview, template string) ([]byte, error) {
	look := lookOf(template).docx
	words, questions, stories := interview.printable()
	var b strings.Builder
	add := func(style, text string, bold bool) {
		if strings.TrimSpace(text) != "" {
			b.WriteString(paragraph(style, text, bold))
		}
	}
	h := interview.Header
	if h.Name != "" {
		add("Title", h.Name, false)
		add("Contact", h.Headline, !look.centered)
	} else {
		add("Title", h.Headline, false)
	}
	add("Contact", strings.Join(h.Contact, " · "), false)
	add("Contact", strings.Join(h.Links, " · "), false)
	add("Heading2", words.Title, false)
	if len(interview.Content.Pitch) > 0 {
		add("Heading1", words.Pitch, false)
		add("Normal", strings.Join(interview.Content.Pitch, " "), false)
	}
	if len(questions) > 0 {
		add("Heading1", words.Questions, false)
		for _, question := range questions {
			add("Heading2", question.Text, false)
			if question.Why != "" {
				b.WriteString(labeled(words.Why, question.Why))
			}
			if question.Reply != "" {
				b.WriteString(labeled(words.Reply, question.Reply))
			}
			if question.Answer != "" {
				b.WriteString(labeled(words.Answer, question.Answer))
			}
		}
	}
	if len(stories) > 0 {
		add("Heading1", words.Stories, false)
		for _, story := range stories {
			add("Heading2", story.Title, false)
			b.WriteString(labeled(words.Situation, story.Situation))
			b.WriteString(labeled(words.Task, story.Task))
			b.WriteString(labeled(words.Action, story.Action))
			b.WriteString(labeled(words.Result, story.Result))
			if story.Source != "" {
				b.WriteString(`<w:p><w:r><w:rPr><w:i/><w:sz w:val="17"/></w:rPr><w:t xml:space="preserve">` +
					escape(words.Source+": "+story.Source) + `</w:t></w:r></w:p>`)
			}
		}
	}
	if len(interview.Content.Ask) > 0 {
		add("Heading1", words.Ask, false)
		for _, item := range interview.Content.Ask {
			add("ListBullet", item, false)
		}
	}
	return pack(look, document(b.String()), nil)
}
