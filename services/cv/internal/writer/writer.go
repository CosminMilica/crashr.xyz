// Package writer writes a queued CV: with Claude when the service is set to
// and Claude can answer, else with the rules engine (docs/plans/2026-11-25-cv-service.md, §5–6).
package writer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"cv/internal/claude"
	"cv/internal/cvdoc"
	"cv/internal/data/repositories"
	"cv/internal/grounding"
	"cv/internal/models"
	"cv/internal/pipeline"
	"cv/internal/style"
)

// Claude is the model the writer asks; *claude.Client is one.
type Claude interface {
	Run(ctx context.Context, req claude.Request) (json.RawMessage, error)
	Model() string
	HasToken() bool
}

// Attempts is how many times one CV asks Claude before the rules write it.
const Attempts = 2

// Writer writes CVs. It remembers a usage limit, so CVs queued during one go
// straight to the rules, and a dead login until a run succeeds.
type Writer struct {
	claude Claude
	now    func() time.Time

	mu           sync.Mutex
	limitedUntil time.Time
	loginNeeded  bool
	// healed are the jobs whose kept analysis's requirements were sent again.
	healed map[uuid.UUID]bool

	analyses repositories.Analyses
	jobs     JobRequirements
	// pipeline is "v2" to write with internal/pipeline; anything else writes with the one-call writer.
	pipeline string

	flying  sync.Mutex
	flights map[uuid.UUID]*flight

	// tokenFetch lets one HasToken call run at a time; tokenMu guards its answer, reused for tokenFor.
	tokenFetch sync.Mutex
	tokenMu    sync.Mutex
	token      bool
	tokenAt    time.Time
}

// tokenFor is how long an answer of Claude.HasToken is reused.
const tokenFor = 20 * time.Second

// flight is an analysis running now: callers asking for the same job while it runs share its result.
type flight struct {
	done     chan struct{}
	analysis *grounding.Analysis
	stop     *stop
	kept     bool
	// abandoned is set when the caller running the analysis gave up: its stop is not the others'.
	abandoned bool
}

// JobRequirements keeps a job's requirements as the analysis read them; the
// upstream client writes them to the jobs service.
type JobRequirements interface {
	SetRequirements(ctx context.Context, jobID uuid.UUID, must, nice []string) error
}

// KeepRequirements writes each new analysis's requirements back to the job.
func (w *Writer) KeepRequirements(jobs JobRequirements) *Writer {
	w.jobs = jobs
	return w
}

// KeepAnalyses keeps each job's analysis in store, so it is read once per job.
func (w *Writer) KeepAnalyses(store repositories.Analyses) *Writer {
	w.analyses = store
	return w
}

// UsePipeline writes with internal/pipeline when name is pipeline.Name.
func (w *Writer) UsePipeline(name string) *Writer {
	w.pipeline = strings.TrimSpace(name)
	return w
}

// New writes with claude, or only with the rules when claude is nil.
func New(claude Claude) *Writer {
	return &Writer{claude: claude, now: time.Now}
}

// FromEnv writes with Claude, through the agents service, when CV_WRITER is "claude" (see claude.ConfigFromEnv), else
// with the rules.
func FromEnv() (*Writer, error) {
	if strings.TrimSpace(os.Getenv("CV_WRITER")) != "claude" {
		return New(nil), nil
	}
	cfg, err := claude.ConfigFromEnv()
	if err != nil {
		return nil, err
	}
	return New(claude.New(cfg)).UsePipeline(os.Getenv("CV_PIPELINE")), nil
}

// Write writes the CV of task in three steps: what the job needs (read once per
// job and kept), a plan and a draft from the person's facts, and a hiring
// manager's review of the draft. It fails only when ctx ends, so a CV is never
// finished with the rules because the service is stopping.
func (w *Writer) Write(ctx context.Context, task *repositories.Task) (models.Written, models.Authorship, error) {
	job := cvdoc.ReadJob(task.Job)
	rules := cvdoc.Write(task.Profile, job, task.Request, task.CreatedAt)
	byRules := func(reason string, until *time.Time) (models.Written, models.Authorship, error) {
		return rules, models.Authorship{WrittenBy: models.WrittenByRules, RulesReason: reason, LimitUntil: until}, ctx.Err()
	}
	if w.claude == nil {
		return byRules(models.RulesOff, nil)
	}
	if until := w.limit(); !until.IsZero() {
		return byRules(models.UsageLimit, &until)
	}
	logID := task.ID.String()
	analysis, stop := w.analyze(ctx, logID, task.Job.ID, job)
	if stop != nil {
		return byRules(stop.reason, stop.until)
	}
	// The analysis reads the ad's requirements better than the rules: the CV is written around its reading.
	job = cvdoc.ReadJob(analysis.Apply(task.Job))
	rules = cvdoc.Write(task.Profile, job, task.Request, task.CreatedAt)
	catalogue := grounding.Build(task.Profile, job, task.Request, task.CreatedAt).WithRefused(task.Refused)
	if w.pipeline == pipeline.Name {
		return w.writeV2(ctx, logID, task, job, rules, catalogue, analysis)
	}
	draft, ok, stop := ask(ctx, w, logID, "write", claude.Request{
		System: grounding.System, Schema: grounding.Schema(), Prompt: catalogue.Prompt(job, task.Request, catalogue.Known, analysis),
	}, grounding.ParseAnswer)
	if stop != nil {
		return byRules(stop.reason, stop.until)
	}
	if !ok {
		return byRules(models.ClaudeFailed, nil)
	}
	final := draft
	drafted, draftRefused := catalogue.WithEquivalents(draft.Plan.Equivalents).Assemble(draft, job, rules.Tailored)
	findings := append(style.Lint(drafted, catalogue.Known).Findings, lostResults(catalogue, draft)...)
	if reviewed := w.review(ctx, logID, task, job, catalogue, analysis, draft, findings); reviewed != nil {
		final = keepReview(catalogue, job, rules.Tailored, draft, *reviewed, len(draftRefused), len(findings))
	}

	written, refused := finish(logID, task, job, rules, catalogue, analysis, final, nil)
	return written, models.Authorship{WrittenBy: models.WrittenByClaude, Model: w.claude.Model(), Refused: refused}, nil
}

// finish assembles the answer into the CV, with its ATS score; skills, when set, replace the assembled list.
func finish(logID string, task *repositories.Task, job cvdoc.Job, rules models.Written, catalogue grounding.Catalogue,
	analysis *grounding.Analysis, final grounding.Answer, skills []string) (models.Written, int) {
	catalogue = catalogue.WithEquivalents(final.Plan.Equivalents)
	tailored, refusals := catalogue.Assemble(final, job, rules.Tailored)
	for _, reason := range refusals {
		slog.Info("claude sentence refused", "for", logID, "reason", reason)
	}
	if len(skills) > 0 {
		tailored.Skills = skills
	}
	atsJob, atsRequest := job, task.Request
	if analysis != nil && len(analysis.Responsibilities) > 0 {
		atsJob.KeyResponsibilities = analysis.Indexes()
		atsRequest.Confirmed = append(append([]int{}, task.Request.Confirmed...), catalogue.Mirrored(final, atsJob.KeyResponsibilities)...)
	}
	return models.Written{
		Highlights: rules.Highlights,
		Profile:    rules.Profile,
		Tailored:   tailored,
		Ats:        cvdoc.Score(cvdoc.AtsChecks(tailored, atsJob, task.Profile, atsRequest, task.CreatedAt)),
		Tailoring:  tailoring(final, catalogue.Related),
	}, len(refusals)
}

// stopped is a stop carried through the pipeline as an error.
type stopped struct{ stop }

func (s stopped) Error() string { return "claude cannot write now: " + s.reason }

// writeV2 writes the CV with internal/pipeline; the rules write it when the plan cannot be made.
func (w *Writer) writeV2(ctx context.Context, logID string, task *repositories.Task, job cvdoc.Job, rules models.Written,
	catalogue grounding.Catalogue, analysis *grounding.Analysis) (models.Written, models.Authorship, error) {
	askStep := func(ctx context.Context, step string, request claude.Request, read func(json.RawMessage) error) error {
		_, ok, halt := ask(ctx, w, logID, step, request, func(raw json.RawMessage) (struct{}, error) { return struct{}{}, read(raw) })
		if halt != nil {
			return stopped{*halt}
		}
		if !ok {
			return pipeline.ErrNoAnswer
		}
		return nil
	}
	answer, trace, err := pipeline.Write(ctx, askStep, pipeline.Input{Catalogue: catalogue, Job: job, Request: task.Request,
		Analysis: analysis, Skills: task.Profile.Skills})
	var halt stopped
	switch {
	case errors.As(err, &halt):
		return rules, models.Authorship{WrittenBy: models.WrittenByRules, RulesReason: halt.reason, LimitUntil: halt.until, Trace: trace.JSON()}, ctx.Err()
	case err != nil:
		return rules, models.Authorship{WrittenBy: models.WrittenByRules, RulesReason: models.ClaudeFailed, Trace: trace.JSON()}, ctx.Err()
	}
	written, refused := finish(logID, task, job, rules, catalogue, analysis, answer, answer.Skills)
	return written, models.Authorship{WrittenBy: models.WrittenByClaude, Model: w.claude.Model(), Refused: refused, Trace: trace.JSON()}, nil
}

// stop is why Claude cannot write now: the rules write the CV, for reason.
type stop struct {
	reason string
	until  *time.Time
}

// run asks Claude once. It returns the output; nil and no stop for a failure
// worth retrying; or a stop when Claude cannot write now.
func (w *Writer) run(ctx context.Context, logID, step string, request claude.Request) (json.RawMessage, *stop) {
	request.Task = step
	raw, err := w.claude.Run(ctx, request)
	var limit *claude.LimitError
	switch {
	case ctx.Err() != nil:
		return nil, &stop{reason: models.ClaudeFailed}
	case errors.Is(err, claude.ErrNoToken):
		w.noteToken(false)
		return nil, &stop{reason: models.NoToken}
	case errors.Is(err, claude.ErrLoginNeeded):
		w.setLoginNeeded(true)
		return nil, &stop{reason: models.LoginNeeded}
	case errors.As(err, &limit):
		w.setLimit(limit.Until)
		return nil, &stop{reason: models.UsageLimit, until: &limit.Until}
	case err != nil:
		slog.Warn("claude run failed", "for", logID, "step", step, "error", err)
		return nil, nil
	}
	w.setLoginNeeded(false)
	w.noteToken(true)
	return raw, nil
}

// ask asks Claude up to Attempts times, until read accepts an answer. ok is false when no answer was accepted; stop
// is set when Claude cannot write now.
func ask[T any](ctx context.Context, w *Writer, logID, step string, request claude.Request, read func(json.RawMessage) (T, error)) (T, bool, *stop) {
	return askTimes(ctx, w, Attempts, logID, step, request, read)
}

// askTimes is ask with at most attempts tries.
func askTimes[T any](ctx context.Context, w *Writer, attempts int, logID, step string, request claude.Request,
	read func(json.RawMessage) (T, error)) (T, bool, *stop) {
	var none T
	for attempt := 1; attempt <= attempts; attempt++ {
		raw, halt := w.run(ctx, logID, step, request)
		if halt != nil {
			return none, false, halt
		}
		if raw == nil {
			continue
		}
		answer, err := read(raw)
		if err == nil {
			return answer, true, nil
		}
		slog.Warn("claude answer unusable", "for", logID, "step", step, "attempt", attempt, "error", err)
	}
	return none, false, nil
}

// analyze is what the job needs: kept from an earlier CV for the job, or read
// now and kept. Without one the CV is still written, from the job alone.
func (w *Writer) analyze(ctx context.Context, logID string, jobID uuid.UUID, job cvdoc.Job) (*grounding.Analysis, *stop) {
	analysis, stop, _ := w.analyzeShared(ctx, logID, jobID, job)
	return analysis, stop
}

// analyzeShared returns the job's analysis, run once for callers asking at the same time, and whether it is the kept
// one. A caller whose analysis was abandoned by the caller running it runs it again.
func (w *Writer) analyzeShared(ctx context.Context, logID string, jobID uuid.UUID, job cvdoc.Job) (*grounding.Analysis, *stop, bool) {
	for {
		w.flying.Lock()
		running, ok := w.flights[jobID]
		if !ok {
			return w.lead(ctx, logID, jobID, job)
		}
		w.flying.Unlock()
		select {
		case <-running.done:
			if running.abandoned && ctx.Err() == nil {
				continue
			}
			return running.analysis, running.stop, running.kept
		case <-ctx.Done():
			return nil, nil, false
		}
	}
}

// lead runs the job's analysis for every caller asking meanwhile; it is called with w.flying held.
func (w *Writer) lead(ctx context.Context, logID string, jobID uuid.UUID, job cvdoc.Job) (*grounding.Analysis, *stop, bool) {
	if w.flights == nil {
		w.flights = map[uuid.UUID]*flight{}
	}
	running := &flight{done: make(chan struct{})}
	w.flights[jobID] = running
	w.flying.Unlock()
	defer func() {
		w.flying.Lock()
		delete(w.flights, jobID)
		w.flying.Unlock()
		close(running.done)
	}()
	running.analysis, running.stop, running.kept = w.analyzeOnce(ctx, logID, jobID, job)
	running.abandoned = running.analysis == nil && ctx.Err() != nil
	return running.analysis, running.stop, running.kept
}

func (w *Writer) analyzeOnce(ctx context.Context, logID string, jobID uuid.UUID, job cvdoc.Job) (*grounding.Analysis, *stop, bool) {
	if kept := w.keptAnalysis(ctx, jobID, job); kept != nil {
		// A job still on the rules' requirements missed the write-back of the kept analysis.
		if job.RequirementsFrom == "rules" {
			w.sendRequirementsOnce(ctx, jobID, *kept)
		}
		return kept, nil, true
	}
	raw, stop := w.run(ctx, logID, "analyze", claude.Request{
		System: grounding.AnalyzeSystem, Schema: grounding.AnalyzeSchema(), Prompt: grounding.AnalysisPrompt(job),
	})
	if stop != nil || raw == nil {
		return nil, stop, false
	}
	analysis, err := grounding.ParseAnalysis(raw, job)
	if err != nil {
		slog.Warn("claude analysis unreadable", "for", logID, "error", err)
		return nil, nil, false
	}
	if analysis.Dropped > 0 {
		slog.Info("claude requirements dropped: their quote is not in the ad", "for", logID, "dropped", analysis.Dropped)
	}
	if w.analyses != nil {
		if err := w.analyses.SaveAnalysis(ctx, jobID, grounding.Versioned(raw), w.claude.Model()); err != nil {
			slog.Warn("job analysis not kept", "job_id", jobID, "error", err)
		}
	}
	w.sendRequirements(ctx, jobID, analysis)
	return &analysis, nil, false
}

// keptAnalysis is the job's kept analysis; nil when there is none or it must be read again (grounding.Analysis.Final).
func (w *Writer) keptAnalysis(ctx context.Context, jobID uuid.UUID, job cvdoc.Job) *grounding.Analysis {
	if w.analyses == nil {
		return nil
	}
	raw, err := w.analyses.Analysis(ctx, jobID)
	if err != nil || raw == nil {
		return nil
	}
	analysis, err := grounding.ParseAnalysis(raw, job)
	if err != nil || !analysis.Final() {
		return nil
	}
	return &analysis
}

// sendRequirements writes the analysis's requirements back to the job and reports whether the jobs service took them.
func (w *Writer) sendRequirements(ctx context.Context, jobID uuid.UUID, analysis grounding.Analysis) bool {
	must, nice, ok := analysis.Split()
	if !ok || w.jobs == nil {
		return false
	}
	if err := w.jobs.SetRequirements(ctx, jobID, must, nice); err != nil {
		slog.Warn("job requirements not kept", "job_id", jobID, "error", err)
		return false
	}
	return true
}

// sendRequirementsOnce sends a kept analysis's requirements again, once per job while the service runs; a failed send
// is tried again next time.
func (w *Writer) sendRequirementsOnce(ctx context.Context, jobID uuid.UUID, analysis grounding.Analysis) {
	w.mu.Lock()
	if w.healed == nil {
		w.healed = map[uuid.UUID]bool{}
	}
	sent := w.healed[jobID]
	w.healed[jobID] = true
	w.mu.Unlock()
	if sent || w.sendRequirements(ctx, jobID, analysis) {
		return
	}
	w.mu.Lock()
	delete(w.healed, jobID)
	w.mu.Unlock()
}

// keepReview is the review where it is no worse than the draft. The draft's positioning stays, and so does its summary
// unless the review fixed findings on it; a review that is refused or flagged more than the draft is dropped.
func keepReview(catalogue grounding.Catalogue, job cvdoc.Job, rules models.CvDocument, draft, reviewed grounding.Answer,
	refused, flagged int) grounding.Answer {
	reviewed.Plan.Positioning = draft.Plan.Positioning
	before := style.Summary(sentencesText(draft.Summary), catalogue.Known)
	if len(before) == 0 || len(style.Summary(sentencesText(reviewed.Summary), catalogue.Known)) >= len(before) {
		reviewed.Summary = draft.Summary
	}
	drafted, _ := catalogue.WithEquivalents(draft.Plan.Equivalents).Assemble(draft, job, rules)
	document, reviewRefused := catalogue.WithEquivalents(reviewed.Plan.Equivalents).Assemble(reviewed, job, rules)
	worse := len(reviewRefused) > refused || len(style.Lint(document, catalogue.Known).Findings) > flagged ||
		bulletNumbers(document, catalogue.Language) < bulletNumbers(drafted, catalogue.Language)
	if worse {
		return draft
	}
	return reviewed
}

// bulletNumbers counts the numbers in a CV's bullets: a review that drops one has dropped a result.
func bulletNumbers(document models.CvDocument, language string) int {
	n := 0
	for _, role := range document.Experience {
		n += grounding.Numbers(strings.Join(role.Bullets, " "), language)
	}
	for _, project := range document.Projects {
		n += grounding.Numbers(strings.Join(project.Bullets, " "), language)
	}
	return n
}

// lostResults are the draft's bullets with no number when a fact they rest on holds their result, for the review.
func lostResults(catalogue grounding.Catalogue, draft grounding.Answer) []style.Finding {
	findings := []style.Finding{}
	for _, section := range append(slices.Clone(draft.Roles), draft.Projects...) {
		for index, bullet := range section.Bullets {
			if id := catalogue.LostResult(bullet, section.ID, draft.Plan.Evidence); id != "" {
				findings = append(findings, style.Finding{Where: fmt.Sprintf("%s bullet %d", section.ID, index+1), Rule: "no-result",
					Text: id + " holds a result or scale this bullet leaves out"})
			}
		}
	}
	return findings
}

func sentencesText(list []grounding.Sentence) string {
	texts := make([]string, 0, len(list))
	for _, sentence := range list {
		texts = append(texts, strings.TrimSpace(sentence.Text))
	}
	return strings.Join(texts, " ")
}

// review is the draft improved by a hiring manager's reading; nil keeps the draft.
func (w *Writer) review(ctx context.Context, logID string, task *repositories.Task, job cvdoc.Job, catalogue grounding.Catalogue,
	analysis *grounding.Analysis, draft grounding.Answer, findings []style.Finding) *grounding.Answer {
	raw, stop := w.run(ctx, logID, "review", claude.Request{
		System: grounding.ReviewSystem, Schema: grounding.ReviewSchema(),
		Prompt: catalogue.ReviewPrompt(job, task.Request, catalogue.Known, analysis, draft, findings),
	})
	if stop != nil || raw == nil {
		return nil
	}
	reviewed, err := grounding.ParseAnswer(raw)
	if err != nil || len(reviewed.Summary) == 0 {
		slog.Warn("claude review unreadable", "for", logID, "error", err)
		return nil
	}
	return &reviewed
}

// ErrNoQuestions is why Questions returned none: Claude is off, has no token,
// needs a login, is at its usage limit, or could not answer.
var ErrNoQuestions = errors.New("writer: no questions now")

// Questions asks Claude what would make the person's CV stronger for the job
// (prompts/probe-system.md), from the job's analysis and the profile's facts.
func (w *Writer) Questions(ctx context.Context, job models.Job, profile models.Profile) ([]models.ProbeQuestion, error) {
	if w.claude == nil || !w.limit().IsZero() {
		return nil, ErrNoQuestions
	}
	logID := "probe " + job.ID.String()
	analysis, stop := w.analyze(ctx, logID, job.ID, cvdoc.ReadJob(job))
	// Without the analysis the questions would not be about this job.
	if stop != nil || analysis == nil {
		return nil, ErrNoQuestions
	}
	read := cvdoc.ReadJob(analysis.Apply(job))
	catalogue := grounding.Build(profile, read, models.CvRequest{}, w.now())
	return w.probe(ctx, logID, grounding.ProbeSystem, catalogue, analysis, profile.AppLanguage)
}

// ProfileQuestions asks Claude what would make every CV of the person stronger
// (prompts/profile-probe-system.md): results for the facts every CV leans on.
func (w *Writer) ProfileQuestions(ctx context.Context, profile models.Profile) ([]models.ProbeQuestion, error) {
	if w.claude == nil || !w.limit().IsZero() {
		return nil, ErrNoQuestions
	}
	catalogue := grounding.Build(profile, cvdoc.Job{}, models.CvRequest{}, w.now())
	return w.probe(ctx, "profile probe", grounding.ProfileProbeSystem, catalogue, nil, profile.AppLanguage)
}

var errNoQuestionsAsked = errors.New("no questions in the answer")

func (w *Writer) probe(ctx context.Context, logID, system string, catalogue grounding.Catalogue, analysis *grounding.Analysis,
	language string) ([]models.ProbeQuestion, error) {
	questions, ok, _ := ask(ctx, w, logID, "probe", claude.Request{
		System: system, Schema: grounding.ProbeSchema(), Prompt: catalogue.ProbePrompt(analysis, language),
	}, func(raw json.RawMessage) ([]models.ProbeQuestion, error) {
		questions, err := catalogue.ParseProbe(raw)
		if err == nil && len(questions) == 0 {
			err = errNoQuestionsAsked
		}
		return questions, err
	})
	if !ok {
		return nil, ErrNoQuestions
	}
	return questions, nil
}

// ErrNoAnalysis is why Analyze read nothing: Claude is off, cannot be asked now,
// or answered with nothing readable.
var ErrNoAnalysis = errors.New("writer: no analysis now")

// Analyze reads the job's ad, once per job: its analysis is kept and its
// requirements written back to the job.
func (w *Writer) Analyze(ctx context.Context, job models.Job) error {
	_, err := w.read(ctx, "analysis "+job.ID.String(), job)
	return err
}

// ReadAd reads a catalog job's ad as Analyze does and says how many requirements it kept and dropped.
func (w *Writer) ReadAd(ctx context.Context, job models.Job) (models.AdReading, error) {
	return w.read(ctx, "catalog "+job.ID.String(), job)
}

func (w *Writer) read(ctx context.Context, logID string, job models.Job) (models.AdReading, error) {
	if w.claude == nil || !w.limit().IsZero() {
		return models.AdReading{}, ErrNoAnalysis
	}
	analysis, stop, kept := w.analyzeShared(ctx, logID, job.ID, cvdoc.ReadJob(job))
	if stop != nil && stop.reason != models.ClaudeFailed {
		return models.AdReading{}, fmt.Errorf("%w: %w", ErrNoAnalysis, models.ErrClaudeUnavailable)
	}
	if stop != nil || analysis == nil {
		return models.AdReading{}, ErrNoAnalysis
	}
	must, nice, _ := analysis.Split()
	return models.AdReading{Kept: len(must) + len(nice), Dropped: analysis.Dropped, FromKept: kept}, nil
}

// Available reports whether Claude can be asked now.
func (w *Writer) Available() bool {
	return w.claude != nil && w.limit().IsZero() && w.hasToken()
}

// hasToken is Claude.HasToken, asked at most once per tokenFor.
func (w *Writer) hasToken() bool {
	if token, ok := w.cachedToken(); ok {
		return token
	}
	w.tokenFetch.Lock()
	defer w.tokenFetch.Unlock()
	if token, ok := w.cachedToken(); ok {
		return token
	}
	token := w.claude.HasToken()
	w.noteToken(token)
	return token
}

func (w *Writer) cachedToken() (bool, bool) {
	w.tokenMu.Lock()
	defer w.tokenMu.Unlock()
	return w.token, !w.tokenAt.IsZero() && w.now().Sub(w.tokenAt) < tokenFor
}

func (w *Writer) noteToken(token bool) {
	w.tokenMu.Lock()
	defer w.tokenMu.Unlock()
	w.token, w.tokenAt = token, w.now()
}

// tailoring is what the CV page shows about how the CV was tailored.
func tailoring(answer grounding.Answer, related []cvdoc.Related) *models.Tailoring {
	priorities := []models.TailoredPriority{}
	for _, evidence := range answer.Plan.Evidence {
		priorities = append(priorities, models.TailoredPriority{Theme: evidence.Theme, Strength: evidence.Strength})
	}
	changes := answer.Changes
	if changes == nil {
		changes = []string{}
	}
	close := []models.CloseSkill{}
	for _, item := range related {
		close = append(close, models.CloseSkill{Skill: item.Skill, Via: item.Via, Category: item.Category})
	}
	return &models.Tailoring{Positioning: answer.Plan.Positioning, Priorities: priorities, Close: close, Changes: changes}
}

// Status is how the service writes CVs now.
func (w *Writer) Status() models.WriterStatus {
	if w.claude == nil {
		return models.WriterStatus{Writer: models.WrittenByRules, State: "off"}
	}
	status := models.WriterStatus{Writer: models.WrittenByClaude, Model: w.claude.Model(), State: "ok"}
	token := w.hasToken()
	w.mu.Lock()
	defer w.mu.Unlock()
	switch {
	case !token:
		status.State = models.NoToken
	case w.now().Before(w.limitedUntil):
		until := w.limitedUntil
		status.State, status.LimitUntil = models.UsageLimit, &until
	case w.loginNeeded:
		status.State = models.LoginNeeded
	}
	return status
}

func (w *Writer) limit() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.now().Before(w.limitedUntil) {
		return w.limitedUntil
	}
	return time.Time{}
}

func (w *Writer) setLimit(until time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.limitedUntil = until
}

func (w *Writer) setLoginNeeded(dead bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.loginNeeded = dead
}

// Letter writes the cover letter and the messages to the recruiter for a ready
// CV (prompts/letter-system.md), from what the CV was written from and the CV
// itself. A letter that cannot be written now is failed, with the reason.
func (w *Writer) Letter(ctx context.Context, task *repositories.Task, cv models.Cv, recruiter string) models.Letter {
	failed := func(reason string, until *time.Time) models.Letter {
		return models.Letter{Status: models.LetterFailed, Recruiter: recruiter, Reason: reason, LimitUntil: until}
	}
	if w.claude == nil {
		return failed(models.RulesOff, nil)
	}
	if until := w.limit(); !until.IsZero() {
		return failed(models.UsageLimit, &until)
	}
	logID := "letter " + cv.ID.String()
	analysis, stop := w.analyze(ctx, logID, task.Job.ID, cvdoc.ReadJob(task.Job))
	if stop != nil {
		return failed(stop.reason, stop.until)
	}
	job := cvdoc.ReadJob(analysis.Apply(task.Job))
	catalogue := grounding.Build(task.Profile, job, task.Request, task.CreatedAt).WithJob(job).WithRefused(task.Refused)
	document := models.CvDocument{}
	if cv.Tailored != nil {
		document = *cv.Tailored
	}
	if cv.Tailoring != nil {
		catalogue = catalogue.WithEquivalents(grounding.Closes(cv.Tailoring.Close))
	}
	to := grounding.Addressing{Person: task.Profile.Name, Recruiter: recruiter, Company: job.Company, Title: job.Title, Language: task.Request.Language}
	type assembled struct {
		texts    models.LetterTexts
		refusals []string
	}
	letter, ok, stop := ask(ctx, w, logID, "letter", claude.Request{
		System: grounding.LetterSystem, Schema: grounding.LetterSchema(), Prompt: catalogue.LetterPrompt(analysis, job, document, cv.Tailoring),
	}, func(raw json.RawMessage) (assembled, error) {
		answer, err := grounding.ParseLetter(raw)
		if err != nil {
			return assembled{}, err
		}
		texts, refusals := catalogue.AssembleLetter(answer, to)
		for _, reason := range refusals {
			slog.Info("claude sentence refused", "for", logID, "reason", reason)
		}
		if texts.CoverLetter == "" {
			return assembled{}, errLetterRefused
		}
		return assembled{texts, refusals}, nil
	})
	if stop != nil {
		return failed(stop.reason, stop.until)
	}
	if !ok {
		return failed(models.ClaudeFailed, nil)
	}
	return models.Letter{Status: models.LetterReady, Recruiter: recruiter, Texts: &letter.texts, Model: w.claude.Model(), Refused: len(letter.refusals)}
}

var errLetterRefused = errors.New("every sentence of the letter was refused")

// Interview writes the interview prep for a job and round (prompts/interview-system.md), from the job's analysis, the
// current profile's facts with the ad's, the latest ready CV for the job and the person's story bank. A bank story
// whose cited facts no longer hold is not offered and comes back in Rewrite. A prep that cannot be written now is
// failed, with the reason; a prep is never written by the rules.
func (w *Writer) Interview(ctx context.Context, source models.InterviewSource) models.InterviewPrep {
	language := cvdoc.LanguageOf(source.Language)
	failed := func(reason string, until *time.Time) models.InterviewPrep {
		return models.InterviewPrep{JobID: source.Job.ID, Language: language, Round: source.Round, Status: models.InterviewFailed, Reason: reason, LimitUntil: until}
	}
	if w.claude == nil {
		return failed(models.RulesOff, nil)
	}
	if until := w.limit(); !until.IsZero() {
		return failed(models.UsageLimit, &until)
	}
	logID := "interview " + source.Job.ID.String()
	analysis, stop := w.analyze(ctx, logID, source.Job.ID, cvdoc.ReadJob(source.Job))
	if stop != nil {
		return failed(stop.reason, stop.until)
	}
	job := cvdoc.ReadJob(analysis.Apply(source.Job))
	catalogue := grounding.Build(source.Profile, job, models.CvRequest{Language: language}, w.now()).WithJob(job).WithRefused(source.Refused)
	var document *models.CvDocument
	if source.CV != nil && source.CV.Tailored != nil {
		document = source.CV.Tailored
		if source.CV.Tailoring != nil {
			catalogue = catalogue.WithEquivalents(grounding.Closes(source.CV.Tailoring.Close))
		}
	}
	prep := grounding.Prep{Round: source.Round}
	rewrite := []uuid.UUID{}
	for _, story := range source.Bank {
		if story.Status != models.StoryOK {
			continue
		}
		if held, ok := catalogue.HoldStory(story); ok {
			prep.Bank = append(prep.Bank, held)
		} else {
			rewrite = append(rewrite, story.ID)
		}
	}
	type assembled struct {
		content  models.InterviewContent
		refusals []string
	}
	written, ok, stop := ask(ctx, w, logID, "interview", claude.Request{
		System: grounding.InterviewSystem, Schema: grounding.InterviewSchema(), Prompt: catalogue.InterviewPrompt(analysis, job, document, prep),
	}, func(raw json.RawMessage) (assembled, error) {
		answer, err := grounding.ParseInterview(raw)
		if err != nil {
			return assembled{}, err
		}
		content, refusals := catalogue.AssembleInterview(answer, prep)
		for _, reason := range refusals {
			slog.Info("claude sentence refused", "for", logID, "reason", reason)
		}
		if len(content.Questions) == 0 {
			return assembled{}, errInterviewRefused
		}
		return assembled{content, refusals}, nil
	})
	result := failed(models.ClaudeFailed, nil)
	switch {
	case stop != nil:
		result = failed(stop.reason, stop.until)
	case ok:
		result = models.InterviewPrep{JobID: source.Job.ID, Language: language, Round: source.Round, Status: models.InterviewReady, Model: w.claude.Model(),
			Refused: len(written.refusals), Written: &models.InterviewWritten{InterviewContent: written.content}}
	}
	result.Rewrite = rewrite
	return result
}

// Stories writes the person's story bank (prompts/stories-system.md) from the current profile's facts, beside the
// stories they edited. A bank that cannot be written now is failed, with the reason.
func (w *Writer) Stories(ctx context.Context, source models.StorySource) models.StoryBank {
	language := cvdoc.LanguageOf(source.Language)
	failed := func(reason string, until *time.Time) models.StoryBank {
		return models.StoryBank{Language: language, Status: models.InterviewFailed, Reason: reason, LimitUntil: until}
	}
	if w.claude == nil {
		return failed(models.RulesOff, nil)
	}
	if until := w.limit(); !until.IsZero() {
		return failed(models.UsageLimit, &until)
	}
	limit := grounding.StoriesToWrite(len(source.Kept))
	if limit == 0 {
		return models.StoryBank{Language: language, Status: models.InterviewReady, Model: w.claude.Model(), Stories: []models.Story{}}
	}
	catalogue := grounding.Build(source.Profile, cvdoc.Job{}, models.CvRequest{Language: language}, w.now()).WithRefused(source.Refused)
	type assembled struct {
		stories  []models.Story
		refusals []string
	}
	logID := "stories " + language
	bank, ok, stop := ask(ctx, w, logID, "stories", claude.Request{
		System: grounding.StoriesSystem, Schema: grounding.StoriesSchema(), Prompt: catalogue.StoriesPrompt(source.Kept),
	}, func(raw json.RawMessage) (assembled, error) {
		answer, err := grounding.ParseStories(raw)
		if err != nil {
			return assembled{}, err
		}
		stories, refusals := catalogue.AssembleStories(answer, limit)
		for _, reason := range refusals {
			slog.Info("claude sentence refused", "for", logID, "reason", reason)
		}
		if len(stories) == 0 {
			return assembled{}, errStoriesRefused
		}
		return assembled{stories, refusals}, nil
	})
	if stop != nil {
		return failed(stop.reason, stop.until)
	}
	if !ok {
		return failed(models.ClaudeFailed, nil)
	}
	return models.StoryBank{Language: language, Status: models.InterviewReady, Model: w.claude.Model(), Refused: len(bank.refusals), Stories: bank.stories}
}

var errStoriesRefused = errors.New("every story of the bank was refused")

// Practice writes the feedback on one answer of a practice session (prompts/practice-system.md), from the job's
// analysis, the current profile's facts with the ad's, the latest ready CV for the job and the bank's stories whose
// facts still hold. Feedback that cannot be written now has the reason instead.
func (w *Writer) Practice(ctx context.Context, source models.PracticeSource) models.PracticeOutcome {
	if w.claude == nil {
		return models.PracticeOutcome{Reason: models.RulesOff}
	}
	if until := w.limit(); !until.IsZero() {
		return models.PracticeOutcome{Reason: models.UsageLimit}
	}
	logID := "practice " + source.Job.ID.String()
	analysis, stop := w.analyze(ctx, logID, source.Job.ID, cvdoc.ReadJob(source.Job))
	if stop != nil {
		return models.PracticeOutcome{Reason: stop.reason}
	}
	job := cvdoc.ReadJob(analysis.Apply(source.Job))
	language := cvdoc.LanguageOf(source.Language)
	catalogue := grounding.Build(source.Profile, job, models.CvRequest{Language: language}, w.now()).WithJob(job).WithRefused(source.Refused)
	var document *models.CvDocument
	if source.CV != nil && source.CV.Tailored != nil {
		document = source.CV.Tailored
		if source.CV.Tailoring != nil {
			catalogue = catalogue.WithEquivalents(grounding.Closes(source.CV.Tailoring.Close))
		}
	}
	bank := []models.Story{}
	for _, story := range source.Bank {
		if held, ok := catalogue.HoldStory(story); ok && story.Status == models.StoryOK {
			bank = append(bank, held)
		}
	}
	type assembled struct {
		feedback models.PracticeFeedback
		refusals []string
	}
	written, ok, stop := ask(ctx, w, logID, "practice", claude.Request{
		System: grounding.PracticeSystem, Schema: grounding.PracticeSchema(),
		Prompt: catalogue.PracticePrompt(analysis, job, document, source.Round, bank, source.Question, source.Answer),
	}, func(raw json.RawMessage) (assembled, error) {
		answer, err := grounding.ParsePractice(raw)
		if err != nil {
			return assembled{}, err
		}
		feedback, refusals, err := catalogue.AssemblePractice(answer, source.Answer)
		for _, reason := range refusals {
			slog.Info("claude sentence refused", "for", logID, "reason", reason)
		}
		return assembled{feedback, refusals}, err
	})
	switch {
	case stop != nil:
		return models.PracticeOutcome{Reason: stop.reason}
	case !ok:
		return models.PracticeOutcome{Reason: models.ClaudeFailed}
	}
	return models.PracticeOutcome{Feedback: &written.feedback, Refused: len(written.refusals)}
}

var errInterviewRefused = errors.New("every question of the interview prep was refused")
