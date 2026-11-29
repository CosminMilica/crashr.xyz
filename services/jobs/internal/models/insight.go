package models

import "time"

// Insights is GET /insights: the open catalog jobs, by area and by skill, and their daily trend.
type Insights struct {
	AsOf     time.Time    `json:"as_of"`
	Open     int          `json:"open"`
	New7d    int          `json:"new_7d"`
	Closed7d int          `json:"closed_7d"`
	Areas    []AreaCount  `json:"areas"`
	Skills   []SkillCount `json:"skills"`
	Titles   []TitleCount `json:"titles"`
	// Roles are the role families of the one area asked (extract.AreaRoles); RolesOther the open jobs in none.
	Roles      []TitleCount `json:"roles"`
	RolesOther int          `json:"roles_other"`
	// Levels, WorkModes and Cities count the scope's open jobs; "" is a job that does not say.
	Levels    []TitleCount `json:"levels"`
	WorkModes []TitleCount `json:"work_modes"`
	Cities    []TitleCount `json:"cities"`
	Trend     []TrendPoint `json:"trend"`
	// Postings are the jobs posted each day of the trend window, open or closed, zero days included.
	Postings []PostingPoint `json:"postings"`
}

// TitleCount is a name (a job title without its seniority and team suffixes, a role family, a level, a work mode or
// a city) and the open jobs that carry it.
type TitleCount struct {
	Name string `json:"name"`
	Open int    `json:"open"`
}

type AreaCount struct {
	Name  string `json:"name"`
	Open  int    `json:"open"`
	New7d int    `json:"new_7d"`
}

// SkillCount counts the open jobs that ask for a skill: Must in must_have, Nice only in nice_to_have.
type SkillCount struct {
	Name      string  `json:"name"`
	Open      int     `json:"open"`
	Must      int     `json:"must"`
	Nice      int     `json:"nice"`
	Share     float64 `json:"share"`
	New7d     int     `json:"new_7d"`
	Change7d  *int    `json:"change_7d"`
	Change30d *int    `json:"change_30d"`
}

// PostingPoint is how many catalog jobs were posted on Day (YYYY-MM-DD).
type PostingPoint struct {
	Day string `json:"day"`
	New int    `json:"new"`
}

// TrendPoint is one day's snapshot; Day is YYYY-MM-DD.
type TrendPoint struct {
	Day    string `json:"day"`
	Open   int    `json:"open"`
	New    int    `json:"new"`
	Closed int    `json:"closed"`
}

// InsightQuery is what the repository counts: the catalog jobs in Areas (folded; all when empty), new and closed
// since Since, the top Limit skills, the snapshots from day From on, and the skills' open jobs in PastArea (folded,
// ” for all) in the latest snapshot on or before day Past and day Past7 (none when zero).
type InsightQuery struct {
	Areas    []string
	Since    time.Time
	Limit    int
	From     time.Time
	Past     time.Time
	Past7    time.Time
	PastArea string
}

// InsightCounts is what the repository counted for an InsightQuery; Skills hold Must, Nice and New7d. Titles,
// Cities, Levels and WorkModes hold one value per open job, in the same order. Past and Past7 map a lower-cased skill
// to its open jobs in the query's Past and Past7 snapshots; nil when there is no snapshot that old.
type InsightCounts struct {
	Open                              int
	New                               int
	Closed                            int
	Areas                             []AreaCount
	Skills                            []SkillCount
	Past, Past7                       map[string]int
	Titles, Cities, Levels, WorkModes []string
	Trend                             []TrendPoint
	// Postings maps a day (YYYY-MM-DD) from the query's From on to the jobs posted that day.
	Postings map[string]int
}
