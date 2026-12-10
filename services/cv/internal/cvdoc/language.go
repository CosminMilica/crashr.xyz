package cvdoc

// The languages a CV is written in: English unless the request asks for Romanian.
const (
	English  = "en"
	Romanian = "ro"
)

// LanguageOf is the language a request's value names; anything but Romanian is English.
func LanguageOf(value string) string {
	if value == Romanian {
		return Romanian
	}
	return English
}

// Headings are a CV's section titles in its language.
type Headings struct {
	Summary, Skills, Experience, Projects, Education, Certifications, Languages, Additional string
}

// HeadingsFor gives the section titles of a language, the ones recruiters and ATS parsers expect in it.
func HeadingsFor(language string) Headings {
	if LanguageOf(language) == Romanian {
		return Headings{Summary: "Profil", Skills: "Competențe", Experience: "Experiență profesională", Projects: "Proiecte",
			Education: "Educație", Certifications: "Certificări", Languages: "Limbi străine", Additional: "Informații suplimentare"}
	}
	return Headings{Summary: "Summary", Skills: "Skills", Experience: "Experience", Projects: "Projects",
		Education: "Education", Certifications: "Certifications", Languages: "Languages", Additional: "Additional information"}
}

// Labels are the words a CV prints beside its dates, in its language.
type Labels struct {
	Present, Issued, Expires string
}

// LabelsFor gives the date words of a language.
func LabelsFor(language string) Labels {
	if LanguageOf(language) == Romanian {
		return Labels{Present: "Prezent", Issued: "Emis", Expires: "Expiră"}
	}
	return Labels{Present: "Present", Issued: "Issued", Expires: "Expires"}
}
