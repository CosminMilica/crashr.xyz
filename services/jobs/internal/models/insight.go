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
	Trend      []TrendPoint `json:"trend"`
}

// TitleCount is a job title, its seniority and team suffixes left out, and the open jobs that carry it.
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
	Change30d *int    `json:"change_30d"`
}

// TrendPoint is one day's snapshot; Day is YYYY-MM-DD.
type TrendPoint struct {
	Day    string `json:"day"`
	Open   int    `json:"open"`
	New    int    `json:"new"`
	Closed int    `json:"closed"`
}

// InsightQuery is what the repository counts: the catalog jobs in Areas (folded; all when empty), new and closed
// since Since, the top Limit skills, the snapshots from day From on, and the skills' latest snapshot on or before
// day Past (none when Past is zero).
type InsightQuery struct {
	Areas []string
	Since time.Time
	Limit int
	From  time.Time
	Past  time.Time
}

// InsightCounts is what the repository counted for an InsightQuery; Skills hold Must, Nice and New7d, Titles the
// titles of the open jobs. Past maps a
// lower-cased skill to its open jobs in the query's Past snapshot; it is nil when there is no snapshot that old.
type InsightCounts struct {
	Open   int
	New    int
	Closed int
	Areas  []AreaCount
	Skills []SkillCount
	Past   map[string]int
	Titles []string
	Trend  []TrendPoint
}
