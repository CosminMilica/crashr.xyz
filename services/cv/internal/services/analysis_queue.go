package services

import (
	"sync"

	"github.com/google/uuid"
)

const (
	// AnalysesPerPerson and Analyses are how many analyses run at once for one person and in the whole service.
	AnalysesPerPerson = 1
	Analyses          = 2
)

// analysisQueue runs analyses in the order they were asked for, within AnalysesPerPerson and Analyses: one that cannot
// start yet waits, and the ones behind it of other people go first.
type analysisQueue struct {
	mu      sync.Mutex
	waiting []queuedAnalysis
	running map[uuid.UUID]int
	total   int
}

type queuedAnalysis struct {
	person uuid.UUID
	run    func()
}

func newAnalysisQueue() *analysisQueue {
	return &analysisQueue{running: map[uuid.UUID]int{}}
}

func (q *analysisQueue) add(person uuid.UUID, run func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.waiting = append(q.waiting, queuedAnalysis{person: person, run: run})
	q.dispatch()
}

// dispatch starts the waiting analyses that fit, oldest first; q.mu is held.
func (q *analysisQueue) dispatch() {
	for i := 0; i < len(q.waiting) && q.total < Analyses; {
		next := q.waiting[i]
		if q.running[next.person] >= AnalysesPerPerson {
			i++
			continue
		}
		q.waiting = append(q.waiting[:i], q.waiting[i+1:]...)
		q.running[next.person]++
		q.total++
		go func() {
			defer q.done(next.person)
			next.run()
		}()
	}
}

func (q *analysisQueue) done(person uuid.UUID) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.running[person]--; q.running[person] == 0 {
		delete(q.running, person)
	}
	q.total--
	q.dispatch()
}

func (q *analysisQueue) idle() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.total == 0 && len(q.waiting) == 0
}
