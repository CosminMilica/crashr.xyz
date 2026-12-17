package writer

import (
	"context"
	"encoding/json"
	"time"

	"cv/internal/claude"
	"cv/internal/cvimport"
	"cv/internal/models"
)

// ImportDeadline bounds reading an uploaded CV: one try, answered within the web app's 240 s wait.
const ImportDeadline = 200 * time.Second

// ReadCV asks the model once to sort a CV's text into the profile's sections and keeps what the text backs
// (cvimport.Parse). The text is never logged.
func (w *Writer) ReadCV(ctx context.Context, text string) models.CvImport {
	failed := func(reason string, until *time.Time) models.CvImport {
		return models.CvImport{Status: models.ImportFailed, Reason: reason, Until: until}
	}
	if w.claude == nil {
		return failed(models.RulesOff, nil)
	}
	if until := w.limit(); !until.IsZero() {
		return failed(models.UsageLimit, &until)
	}
	ctx, cancel := context.WithTimeout(ctx, ImportDeadline)
	defer cancel()
	draft, ok, stop := askTimes(ctx, w, 1, "cv import", "profile-import", claude.Request{
		System: cvimport.System, Schema: cvimport.Schema(), Prompt: cvimport.Prompt(text),
	}, func(raw json.RawMessage) (models.ProfileDraft, error) {
		return cvimport.Parse(raw, text)
	})
	if stop != nil {
		return failed(stop.reason, stop.until)
	}
	if !ok {
		return failed(models.ClaudeFailed, nil)
	}
	return models.CvImport{Status: models.ImportReady, Draft: &draft}
}
