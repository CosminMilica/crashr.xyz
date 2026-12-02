package localread

import "slices"

// Line is one labeled line and what a reader gave for it.
type Line struct {
	Labels []Item
	Read   []Item
}

// Score is how a reader's items line up with the labels, over lines that ask something of the reader. Traits are left
// out on both sides: the match score does not count them.
type Score struct {
	Lines int
	// Labeled and Found are the labeled items and how many of them the reader gave; Read and Right are the items the
	// reader gave and how many the labels have.
	Labeled, Found, Read, Right int
	// KindRight is how many of the found items have the label's own kind.
	KindRight int
	// WithLabels are the lines that have an item that counts, and Understood how many of them the reader gave at least
	// one right item for: the line was understood even when it missed some of what it asks.
	WithLabels, Understood int
	// Empty is the lines labeled with no item that counts, and Quiet how many of them the reader left empty too.
	Empty, Quiet int
}

func counts(item Item) bool { return item.Kind != "trait" }

// Measure scores lines. A labeled item is found when the reader gave an item of the same skill on that line; an item of
// the reader's is right when the line has a label of the same skill.
func Measure(lines []Line) Score {
	var s Score
	for _, line := range lines {
		s.Lines++
		var labels, read []Item
		for _, item := range line.Labels {
			if counts(item) {
				labels = append(labels, item)
			}
		}
		for _, item := range line.Read {
			if counts(item) {
				read = append(read, item)
			}
		}
		s.Labeled += len(labels)
		s.Read += len(read)
		before := s.Found
		for _, label := range labels {
			if slices.ContainsFunc(read, func(item Item) bool { return SameSkill(item.Name, label.Name) }) {
				s.Found++
				if slices.ContainsFunc(read, func(item Item) bool { return item.Kind == label.Kind && SameSkill(item.Name, label.Name) }) {
					s.KindRight++
				}
			}
		}
		if len(labels) > 0 {
			s.WithLabels++
			if s.Found > before {
				s.Understood++
			}
		}
		for _, item := range read {
			if slices.ContainsFunc(labels, func(label Item) bool { return SameSkill(item.Name, label.Name) }) {
				s.Right++
			}
		}
		if len(labels) == 0 {
			s.Empty++
			if len(read) == 0 {
				s.Quiet++
			}
		}
	}
	return s
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 1
	}
	return float64(a) / float64(b)
}

// Recall is the share of labeled items the reader found.
func (s Score) Recall() float64 { return ratio(s.Found, s.Labeled) }

// Precision is the share of the reader's items the labels have.
func (s Score) Precision() float64 { return ratio(s.Right, s.Read) }

// LineRecall is the share of lines with something to read that the reader understood: at least one right item.
func (s Score) LineRecall() float64 { return ratio(s.Understood, s.WithLabels) }

// KindAccuracy is the share of found items given the label's kind.
func (s Score) KindAccuracy() float64 { return ratio(s.KindRight, s.Found) }

// QuietRate is the share of lines with nothing to read that the reader left empty.
func (s Score) QuietRate() float64 { return ratio(s.Quiet, s.Empty) }
