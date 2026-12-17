package models

import "time"

// Statuses of a CV import.
const (
	ImportReady  = "ready"
	ImportFailed = "failed"
)

// CvImport is what an uploaded CV says, sorted into the profile's sections; nothing of it is kept. A failed import
// carries the reason (RulesOff, NoToken, LoginNeeded, UsageLimit or ClaudeFailed) and, for a usage limit, its end.
type CvImport struct {
	Status string        `json:"status"`
	Reason string        `json:"reason,omitempty"`
	Until  *time.Time    `json:"until,omitempty"`
	Draft  *ProfileDraft `json:"draft,omitempty"`
}

// ProfileDraft has the shapes of the profile service's inputs, so the web app sends its parts as they are.
type ProfileDraft struct {
	Name           string               `json:"name"`
	Headline       string               `json:"headline"`
	About          string               `json:"about"`
	Email          string               `json:"email"`
	Phone          string               `json:"phone"`
	GitHub         string               `json:"github"`
	LinkedIn       string               `json:"linkedin"`
	City           string               `json:"city"`
	Country        string               `json:"country"`
	Skills         []string             `json:"skills"`
	Experience     []DraftExperience    `json:"experience"`
	Projects       []DraftProject       `json:"projects"`
	Education      []DraftEducation     `json:"education"`
	Certifications []DraftCertification `json:"certifications"`
	Languages      []DraftLanguage      `json:"languages"`
}

type DraftBullet struct {
	Text   string `json:"text"`
	Result string `json:"result"`
}

type DraftExperience struct {
	Role     string        `json:"role"`
	Company  string        `json:"company"`
	Location string        `json:"location"`
	Start    string        `json:"start"`
	End      string        `json:"end"`
	Tools    []string      `json:"tools"`
	Bullets  []DraftBullet `json:"bullets"`
}

type DraftProject struct {
	Name    string        `json:"name"`
	Role    string        `json:"role"`
	URL     string        `json:"url"`
	Start   string        `json:"start"`
	End     string        `json:"end"`
	Tools   []string      `json:"tools"`
	Bullets []DraftBullet `json:"bullets"`
}

type DraftEducation struct {
	Level     string `json:"level"`
	Field     string `json:"field"`
	Degree    string `json:"degree"`
	School    string `json:"school"`
	StartYear string `json:"start_year"`
	EndYear   string `json:"end_year"`
}

type DraftCertification struct {
	Name         string `json:"name"`
	Issuer       string `json:"issuer"`
	Issued       string `json:"issued"`
	Expires      string `json:"expires"`
	CredentialID string `json:"credential_id"`
	URL          string `json:"url"`
}

type DraftLanguage struct {
	Name  string `json:"name"`
	Level string `json:"level"`
}
