package unit_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"jobs/internal/extract"
)

// exampleAd and linkDemoAd are the prototype's ads (docs/design/prototype.dc.html).
var exampleAd = strings.Join([]string{"DevOps Engineer", "Firma: Carpathia Systems, Brașov (hibrid)",
	"Căutăm un coleg care să ne ajute să automatizăm infrastructura și să avem lansări mai sigure.",
	"Responsabilități", "- Administrezi servere Linux și containere Docker.", "- Automatizezi infrastructura cu Ansible și Terraform.",
	"- Configurezi monitorizare și alerte cu Prometheus.", "- Scrii documentație pentru echipa de gardă.",
	"Cerințe", "- Minimum 3 ani experiență în DevOps sau administrare de sisteme.", "- Bash sau Python pentru automatizări.", "- Experiență cu CI/CD în GitLab.",
	"Constituie un avantaj", "- Kubernetes", "- AWS"}, "\n")

var linkDemoAd = strings.Join([]string{"Platform Engineer", "Northwind Cloud · Cluj-Napoca, hybrid",
	"We run the infrastructure behind Northwind payment products and we want releases to be boring.",
	"Responsibilities", "- Run and evolve our Kubernetes clusters on AWS.", "- Build CI/CD pipelines with GitHub Actions and Terraform.",
	"- Improve monitoring and on-call with Prometheus and Grafana.", "- Write runbooks and help developers ship safely.",
	"Requirements", "- 4+ years in DevOps or platform engineering.", "- Strong Linux and Docker skills.", "- Kubernetes and Terraform in production.", "- Python or Go for automation.",
	"Nice to have", "- Helm and Kafka.", "- PostgreSQL."}, "\n")

func years(n int) *int { return &n }

type expected struct {
	title, company, city, country, workMode, level string
	years                                          *int
	must, nice, responsibilities                   []string
	about                                          string
}

func checkResult(t *testing.T, name string, got extract.Result, want expected) {
	t.Helper()
	gotYears, wantYears := "nil", "nil"
	if got.YearsRequired != nil {
		gotYears = fmt.Sprint(*got.YearsRequired)
	}
	if want.years != nil {
		wantYears = fmt.Sprint(*want.years)
	}
	checks := []struct {
		field     string
		got, want any
	}{
		{"title", got.Title, want.title}, {"company", got.Company, want.company}, {"city", got.City, want.city},
		{"country", got.Country, want.country}, {"work_mode", got.WorkMode, want.workMode}, {"level", got.Level, want.level},
		{"years", gotYears, wantYears}, {"about", got.About, want.about},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: %s = %q, want %q", name, c.field, c.got, c.want)
		}
	}
	for _, list := range []struct {
		field     string
		got, want []string
	}{{"must_have", got.MustHave, want.must}, {"nice_to_have", got.NiceToHave, want.nice},
		{"responsibilities", got.Responsibilities, want.responsibilities}} {
		if list.got == nil || !slices.Equal(list.got, list.want) {
			t.Errorf("%s: %s = %q, want %q", name, list.field, list.got, list.want)
		}
	}
}

func TestReadPrototypeAds(t *testing.T) {
	checkResult(t, "exampleAd", extract.Read(exampleAd, extract.Hints{}), expected{
		title: "DevOps Engineer", company: "Carpathia Systems", city: "Brașov", country: "Romania", workMode: "hybrid",
		level: "mid", years: years(3),
		must: []string{"Linux", "Containers", "Docker", "Ansible", "Terraform", "Monitoring", "Prometheus", "Bash", "Python", "CI/CD", "GitLab CI"},
		nice: []string{"Kubernetes", "AWS"},
		responsibilities: []string{"Administrezi servere Linux și containere Docker.", "Automatizezi infrastructura cu Ansible și Terraform.",
			"Configurezi monitorizare și alerte cu Prometheus.", "Scrii documentație pentru echipa de gardă."},
		about: "Căutăm un coleg care să ne ajute să automatizăm infrastructura și să avem lansări mai sigure.",
	})
	checkResult(t, "linkDemoAd", extract.Read(linkDemoAd, extract.Hints{Title: "Platform Engineer", Company: "Northwind Cloud"}), expected{
		title: "Platform Engineer", company: "Northwind Cloud", city: "Cluj-Napoca", country: "Romania", workMode: "hybrid",
		level: "mid", years: years(4),
		must: []string{"Kubernetes", "AWS", "CI/CD", "GitHub Actions", "Terraform", "Monitoring", "Prometheus", "Grafana", "Linux", "Docker", "Python", "Go"},
		nice: []string{"Helm", "Kafka", "PostgreSQL"},
		responsibilities: []string{"Run and evolve our Kubernetes clusters on AWS.", "Build CI/CD pipelines with GitHub Actions and Terraform.",
			"Improve monitoring and on-call with Prometheus and Grafana.", "Write runbooks and help developers ship safely."},
		about: "We run the infrastructure behind Northwind payment products and we want releases to be boring.",
	})
}

func TestReadEnglishAndRomanianAds(t *testing.T) {
	english := strings.Join([]string{
		"Senior Backend Engineer (Remote)",
		"Company: Acme Payments Ltd",
		"Acme builds payment rails for small online shops across Europe and keeps them boring.",
		"Short line.",
		"## What you'll do:",
		"1. Design services in golang and Postgres.",
		"2) Keep our K8s fleet healthy with IaC.",
		"**Requirements**",
		"* 6+ years building backend systems",
		"* You will go fast with Go and TypeScript, not JavaScript or Java.",
		"Bonus",
		"- Kafka, React Native",
		"- Also: Go",
	}, "\n")
	checkResult(t, "english", extract.Read(english, extract.Hints{}), expected{
		title: "Senior Backend Engineer (Remote)", company: "Acme Payments Ltd", workMode: "remote", level: "senior",
		years:            years(6),
		must:             []string{"PostgreSQL", "Kubernetes", "Infrastructure as Code", "TypeScript", "JavaScript", "Java"},
		nice:             []string{"Kafka", "React", "React Native", "Go"},
		responsibilities: []string{"Design services in golang and Postgres.", "Keep our K8s fleet healthy with IaC."},
		about:            "Acme builds payment rails for small online shops across Europe and keeps them boring.",
	})

	romanian := strings.Join([]string{
		"Administrator de rețea Jr.",
		"Angajator: Rețele Vest SRL",
		"Lucrăm la birou în Timisoara, lângă Iulius Town, cu o echipă mică și prietenoasă.",
		"Cerințele postului:",
		"- Cunoștințe de rețele, DNS și DHCP",
		"- Experiență cu Windows Server și Active Directory",
		"Ar fi un plus",
		"- PowerShell",
		"Ce vei face",
		"- Administrezi rețelele și firewall-urile clienților",
	}, "\n")
	checkResult(t, "romanian", extract.Read(romanian, extract.Hints{}), expected{
		title: "Administrator de rețea Jr.", company: "Rețele Vest SRL", city: "Timișoara", country: "Romania",
		workMode: "onsite", level: "junior",
		must:             []string{"Networking", "DNS", "DHCP", "Windows Server", "Active Directory", "Firewalls"},
		nice:             []string{"PowerShell"},
		responsibilities: []string{"Administrezi rețelele și firewall-urile clienților"},
		about:            "Lucrăm la birou în Timisoara, lângă Iulius Town, cu o echipă mică și prietenoasă.",
	})

	unsectioned := "Data Engineer\nWe use Snowflake, dbt and Airflow every day, from our office in Bucuresti or de acasă.\n1 year of SQL is enough."
	checkResult(t, "no sections", extract.Read(unsectioned, extract.Hints{Title: "  Data Engineer ", Company: "Hint Co"}), expected{
		title: "Data Engineer", company: "Hint Co", city: "Bucharest", country: "Romania", workMode: "remote",
		level: "junior", years: years(1),
		must: []string{"Snowflake", "dbt", "Airflow", "SQL"}, nice: []string{}, responsibilities: []string{},
		about: "We use Snowflake, dbt and Airflow every day, from our office in Bucuresti or de acasă.",
	})
}

func TestReadEdgeCases(t *testing.T) {
	empty := extract.Read("   \n\n", extract.Hints{})
	checkResult(t, "empty", empty, expected{must: []string{}, nice: []string{}, responsibilities: []string{}})

	for _, tc := range []struct{ title, level string }{
		{"Sr. Data Engineer", "senior"}, {"Jr Developer", "junior"}, {"Entry-level QA", "junior"},
		{"Tech Lead", "lead"}, {"Principal Engineer", "lead"}, {"Staff SRE", "lead"}, {"Head of Platform", "lead"},
		{"Engineer", ""}, {"Leader of the pack", ""},
	} {
		if got := extract.Read(tc.title, extract.Hints{}).Level; got != tc.level {
			t.Errorf("level of %q = %q, want %q", tc.title, got, tc.level)
		}
	}
	for _, tc := range []struct {
		text  string
		years *int
		level string
	}{
		{"Engineer\n5 years", years(5), "senior"}, {"Engineer\n2 yrs", years(2), "mid"},
		{"Engineer\n0 years", years(0), "junior"}, {"Engineer\nMinimum 3 ani", years(3), "mid"},
		{"Engineer\nfounded 2024 years ago", nil, ""}, {"Engineer\n41 years", nil, ""},
		{"Engineer\n10+ YEARS of Go", years(10), "senior"},
	} {
		got := extract.Read(tc.text, extract.Hints{})
		if (got.YearsRequired == nil) != (tc.years == nil) || (got.YearsRequired != nil && *got.YearsRequired != *tc.years) || got.Level != tc.level {
			t.Errorf("years of %q = %v %q", tc.text, got.YearsRequired, got.Level)
		}
	}
	for _, tc := range []struct{ text, mode string }{
		{"Remote first, hybrid possible", "hybrid"}, {"Office-based in Arad", "onsite"}, {"On site", "onsite"},
		{"Lucrezi de acasă", "remote"}, {"Work remotely", "remote"}, {"Hybridization of crops", "hybrid"}, {"No mode", ""},
	} {
		if got := extract.Read("Title\n"+tc.text, extract.Hints{}).WorkMode; got != tc.mode {
			t.Errorf("work mode of %q = %q, want %q", tc.text, got, tc.mode)
		}
	}

	long := strings.Repeat("Responsibility text that is long enough. ", 20)
	var many []string
	for i := range 35 {
		many = append(many, fmt.Sprintf("- %d %s", i, long))
	}
	clipped := extract.Read(strings.Repeat("T", 200)+"\n"+strings.Repeat("About line with many words. ", 200)+
		"\nResponsibilities\n"+strings.Join(many, "\n"), extract.Hints{Company: strings.Repeat("C", 130)})
	if len([]rune(clipped.Title)) != extract.MaxTitle || len([]rune(clipped.Company)) != extract.MaxCompany ||
		len(clipped.Responsibilities) != extract.MaxResponsibilities || len([]rune(clipped.Responsibilities[0])) > extract.MaxResponsibility ||
		len([]rune(clipped.About)) > extract.MaxAbout {
		t.Fatalf("draft limits: title %d company %d responsibilities %d about %d", len([]rune(clipped.Title)),
			len([]rune(clipped.Company)), len(clipped.Responsibilities), len([]rune(clipped.About)))
	}
	headingTooLong := "Title\nRequirements for this role are listed below in detail, please read them all\n- Kubernetes"
	if got := extract.Read(headingTooLong, extract.Hints{}); len(got.MustHave) != 1 || len(got.Responsibilities) != 0 {
		t.Fatalf("a long line is not a heading: %+v", got)
	}
	bulletHeading := "Title\n- Requirements\n- Kafka\nNice to have\n- Redis"
	if got := extract.Read(bulletHeading, extract.Hints{}); !slices.Equal(got.MustHave, []string{}) || !slices.Equal(got.NiceToHave, []string{"Redis"}) {
		t.Fatalf("a list item is not a heading, and body skills are not read once sections exist: %+v", got)
	}
}

func TestSkillsDictionary(t *testing.T) {
	dictionary := extract.Skills()
	cases := []struct {
		text string
		want []string
	}{
		{"K8s, IaC and Postgres", []string{"Kubernetes", "Infrastructure as Code", "PostgreSQL"}},
		{"golang, Go, GO, go", []string{"Go"}},
		{"let's go", []string{}},
		{"GO-based services", []string{}},
		{"JavaScript only", []string{"JavaScript"}},
		{"C++, C# and .NET (ASP.NET Core)", []string{"C++", "C#", ".NET"}},
		{"GitHub Actions, not GitLab", []string{"GitHub Actions", "GitLab CI"}},
		{"git and GIT", []string{"Git"}},
		{"rețele, retele, REȚELE, reţele", []string{"Networking"}},
		{"monitorizare și virtualizare", []string{"Monitoring", "Virtualization"}},
		{"Swift and swift delivery", []string{"Swift"}},
		{"Node.js, nodejs, Vue", []string{"Node.js", "Vue.js"}},
		{"CI/CD and continuous delivery", []string{"CI/CD"}},
		{"", []string{}},
	}
	for _, tc := range cases {
		got := dictionary.Find(tc.text)
		if !slices.Equal(got, tc.want) && !(len(got) == 0 && len(tc.want) == 0) {
			t.Errorf("Find(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestPlaceAndFold(t *testing.T) {
	for _, tc := range []struct{ text, city, country string }{
		{"Iasi, on-site", "Iași", "Romania"}, {"IAȘI", "Iași", "Romania"}, {"București", "Bucharest", "Romania"},
		{"Bucharest or Cluj", "Bucharest", "Romania"}, {"Cluj then Bucharest", "Cluj-Napoca", "Romania"},
		{"Targu Mures", "Târgu Mureș", "Romania"}, {"Tg. Mureș", "Târgu Mureș", "Romania"}, {"Ploiești", "Ploiești", "Romania"},
		{"Constanța, Craiova, Galați", "Constanța", "Romania"}, {"Oradea", "Oradea", "Romania"}, {"Sibiu", "Sibiu", "Romania"},
		{"Remote in România", "", "Romania"}, {"Berlin, Germany", "", ""}, {"Charade", "", ""}, {"Romanian speakers", "", ""},
	} {
		if city, country := extract.Place(tc.text); city != tc.city || country != tc.country {
			t.Errorf("Place(%q) = %q %q, want %q %q", tc.text, city, country, tc.city, tc.country)
		}
	}
	for _, tc := range []struct{ value, name string }{
		{"iasi", "Iași"}, {" Bucuresti ", "Bucharest"}, {"cluj", "Cluj-Napoca"}, {"Paris", ""}, {"", ""},
		{"Lugoj", "Lugoj"}, {"VATRA DORNEI", "Vatra Dornei"}, {"Rîmnicu Vîlcea", "Râmnicu Vâlcea"}, {"Ramnicu Valcea", "Râmnicu Vâlcea"},
		{"Tg. Jiu", "Târgu Jiu"}, {"Tirgu-Jiu", "Târgu Jiu"}, {"Municipiul Slatina", "Slatina"}, {"Oraș Voluntari", "Voluntari"},
		{"Drobeta Turnu Severin", "Drobeta-Turnu Severin"}, {"Insuratei", "Însurăței"}, {"Sebis", "Sebiș"}, {"Ciugud", ""},
	} {
		if got := extract.CityName(tc.value); got != tc.name {
			t.Errorf("CityName(%q) = %q, want %q", tc.value, got, tc.name)
		}
	}
	for _, tc := range []struct{ places, name string }{
		{"Lipova, Arad", "Lipova"}, {"Bucharest - Dacia One", "Bucharest"}, {"Salonta · Bihor", "Salonta"},
		{"Comuna Ciugud, Alba", ""}, {"Remote, Romania", ""}, {"RO-Bucureşti-Bucharest", ""},
	} {
		if got := extract.Locality(tc.places); got != tc.name {
			t.Errorf("Locality(%q) = %q, want %q", tc.places, got, tc.name)
		}
	}
	if got := extract.Fold("ĂÂÎȘŞȚŢ ăâîșşțţ Iași"); got != "aaissttaaisstt iasi" && got != "aaisstt aaisstt iasi" {
		t.Errorf("Fold = %q", got)
	}
}

func TestReadHeadingVocabularyAndIgnoredSections(t *testing.T) {
	ad := strings.Join([]string{
		"Backend Engineer",
		"Company: Northwind Cloud",
		"Northwind Cloud builds payment infrastructure for small online shops in Europe.",
		"Key Responsibilities",
		"- Design APIs in Go",
		"Who You’ll Work With",
		"- A small team using Redis",
		"What We’re Looking For:",
		"- 3+ years with PostgreSQL",
		"It’s a plus",
		"- Kafka",
		"Benefits",
		"- Remote-friendly, 25 years of history, Python lunches",
		"About Northwind Cloud",
		"- Founded by Java developers in Iași",
		"Equal Opportunity",
		"We welcome everyone; Docker is our mascot.",
	}, "\n")
	checkResult(t, "vocabulary", extract.Read(ad, extract.Hints{}), expected{
		title: "Backend Engineer", company: "Northwind Cloud", level: "mid", years: years(3),
		must:             []string{"Go", "Redis", "PostgreSQL"},
		nice:             []string{"Kafka"},
		responsibilities: []string{"Design APIs in Go", "Who You'll Work With", "A small team using Redis"},
		about:            "Northwind Cloud builds payment infrastructure for small online shops in Europe.",
	})
	romanian := "Inginer DevOps\nDespre noi\nSuntem în Cluj, lucrăm hibrid, folosim Java de 20 de ani.\n" +
		"Profilul candidatului\n- Linux și Ansible\nReprezintă un avantaj\n- Terraform\nAtribuții\n- Administrezi servere\nBeneficii\n- Abonament Python"
	checkResult(t, "romanian vocabulary", extract.Read(romanian, extract.Hints{}), expected{
		title: "Inginer DevOps", must: []string{"Linux", "Ansible"}, nice: []string{"Terraform"},
		responsibilities: []string{"Administrezi servere"},
	})
	for _, heading := range []string{"Minimum qualifications", "Qualifications:", "What we look for", "What you bring",
		"What you’ll bring", "What you'll need", "What you need", "What we require", "What makes you a great fit", "Who you are", "About you", "You have", "Skills and experience",
		"Must-have", "Cerințe", "Ce căutăm", "Ce aduci"} {
		if got := extract.Read("T\n"+heading+"\n- Docker\nPreferred qualifications\n- Helm", extract.Hints{}); !slices.Equal(got.MustHave, []string{"Docker"}) ||
			!slices.Equal(got.NiceToHave, []string{"Helm"}) {
			t.Errorf("%q opens the requirements: %+v", heading, got)
		}
	}
	for _, heading := range []string{"Responsibilities", "What you will do", "What you'll be doing", "What you will be doing",
		"Your role", "Your responsibilities", "In this role", "The role", "Ce vei face", "Responsabilități"} {
		if got := extract.Read("T\n"+heading+"\n- Ship Docker images", extract.Hints{}); !slices.Equal(got.Responsibilities, []string{"Ship Docker images"}) {
			t.Errorf("%q opens the responsibilities: %+v", heading, got)
		}
	}
	for _, heading := range []string{"Nice to have", "Bonus points", "Extra points", "Constituie un avantaj", "Ar fi un plus"} {
		if got := extract.Read("T\n"+heading+"\n- Helm", extract.Hints{}); !slices.Equal(got.NiceToHave, []string{"Helm"}) {
			t.Errorf("%q opens the nice to have: %+v", heading, got)
		}
	}
	for _, heading := range []string{"What we offer", "Perks", "Why join us", "About us", "Our culture", "Apply for this job",
		"How to apply", "Ce oferim", "Why you'll love it"} {
		if got := extract.Read("T\nRequirements\n- Go\n"+heading+"\n- Rust, remote, 9 years", extract.Hints{}); !slices.Equal(got.MustHave, []string{"Go"}) ||
			got.WorkMode != "" || got.YearsRequired != nil {
			t.Errorf("%q is ignored: %+v", heading, got)
		}
	}
}

func TestReadBankAndRomanianHeadings(t *testing.T) {
	// A Société Générale ad as its page lays it out.
	ad := strings.Join([]string{
		"Misiune", "Responsabilitati:", "· Analizeaza specificatiile business si dezvolta aplicatii BI;",
		"Profil", "Cunostinte de specialitate:", "ü Windows, AIX, Informix / Oracle/SAS ;", "ü Baze de date relationale;",
		"· Cunostinte si experienta in utilizarea conceptelor de ETL;",
		"Evoluţie", "- A multinational working environment", "Descriere", "BRD is committed to promote diversity.",
	}, "\n")
	got := extract.Read(ad, extract.Hints{})
	if !slices.Equal(got.Responsibilities, []string{"Analizeaza specificatiile business si dezvolta aplicatii BI;"}) ||
		!slices.Equal(got.Qualifications, []string{"Windows, AIX, Informix / Oracle/SAS ;", "Baze de date relationale;",
			"Cunostinte si experienta in utilizarea conceptelor de ETL;"}) ||
		!slices.Equal(got.Perks, []string{"A multinational working environment"}) || got.AboutCompany != "BRD is committed to promote diversity." {
		t.Errorf("the bank's sections: %+v", got)
	}
	for _, heading := range []string{"Skills", "Skills:", "Profile required", "Profil", "Profilul tău", "Candidate profile",
		"What we need from you:", "What are we looking for:", "Required Qualifications", "REQUIRED SKILLS AND QUALIFICATIONS",
		"The Requirements", "WE WOULD BE DELIGHTED TO SEE THAT YOU HAVE:", "Dacă știi despre tine că ai:"} {
		if got := extract.Read("T\n"+heading+"\n- Docker", extract.Hints{}); !slices.Equal(got.Qualifications, []string{"Docker"}) {
			t.Errorf("%q opens the requirements: %+v", heading, got)
		}
	}
	for _, heading := range []string{"Well-being & Benefits", "We Offer:", "OUR OFFER FOR YOU:", "Compensation & benefits",
		"Ce vei primi în schimb?", "💛 Ce îți oferim?"} {
		if got := extract.Read("T\nRequirements\n- Go\n"+heading+"\n- Lunch tickets", extract.Hints{}); !slices.Equal(got.Perks, []string{"Lunch tickets"}) {
			t.Errorf("%q opens the perks: %+v", heading, got)
		}
	}
	if got := extract.Read("T\nDescriere\n- Build Go services", extract.Hints{}); got.AboutCompany != "" {
		t.Errorf("a Descriere opening the ad is the job's: %+v", got)
	}
	if got := extract.Read("T\nProfilul companiei\n- Build Go services", extract.Hints{}); len(got.Qualifications) != 0 {
		t.Errorf("a longer line starting with a one-word heading opens nothing: %+v", got)
	}
}

func TestReadKeepsTheAdsOwnLines(t *testing.T) {
	// An Endava ad as the SmartRecruiters reader joins its sections.
	ad := strings.Join([]string{
		"Development is the largest discipline at Endava. Our developers design, build, and release software products.",
		"Responsibilities:", "- Develop functionalities according to defined acceptance criteria;", "- Write reusable, testable, and efficient code;",
		"Requirements", "- 6+ years of experience working in Python;", "- Familiarity with some ORM (Object Relational Mapper) libraries;",
		"- Good unit test and debugging skills;", "Nice to have:", "- Experience with Linux, Docker and Kubernetes;",
		"What we offer", "- Finance: Competitive salary package, share plan;", "- Health: Global internal wellbeing programme in Bucharest;",
		"About us", "Technology is our how. And people are our why.", "We partner with leading brands. We use Java everywhere.",
		"Equal opportunity", "We welcome applications from everyone.",
	}, "\n")
	got := extract.Read(ad, extract.Hints{Title: "Senior Developer (Python)", Company: "Endava"})
	if !slices.Equal(got.Qualifications, []string{"6+ years of experience working in Python;", "Familiarity with some ORM (Object Relational Mapper) libraries;", "Good unit test and debugging skills;"}) ||
		!slices.Equal(got.Bonuses, []string{"Experience with Linux, Docker and Kubernetes;"}) ||
		!slices.Equal(got.Perks, []string{"Finance: Competitive salary package, share plan;", "Health: Global internal wellbeing programme in Bucharest;"}) ||
		got.AboutCompany != "Technology is our how. And people are our why. We partner with leading brands. We use Java everywhere." {
		t.Fatalf("the ad's own lines: %+v", got)
	}
	if slices.Contains(got.MustHave, "Java") || got.City != "" || len(got.Responsibilities) != 2 {
		t.Fatalf("what the ad says about the company and its perks feeds no other field: %+v", got)
	}
	if about := extract.Read("T\nAbout Endava\n- Founded in 2000", extract.Hints{Company: "Endava"}); about.AboutCompany != "Founded in 2000" {
		t.Fatalf("About {company}: %+v", about)
	}
}

func TestTheWebAppHoldsTheAreaPatterns(t *testing.T) {
	raw, err := os.ReadFile("../../../../apps/frontend/src/features/jobs/areas.json")
	if err != nil {
		t.Fatal(err)
	}
	var theirs map[string]string
	if err := json.Unmarshal(raw, &theirs); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(theirs, extract.AreaPatterns()) {
		t.Fatal("apps/frontend/src/features/jobs/areas.json must hold extract.AreaPatterns(); regenerate it from the Go patterns")
	}
}

func TestReadRomanianPublicSectorAds(t *testing.T) {
	for _, heading := range []string{"Condiții generale de participare", "CONDIŢIILE SPECIFICE NECESARE PENTRU OCUPAREA POSTULUI:",
		"Conditii specifice:", "- Condiții specifice de participare", "Alte cerințe"} {
		got := extract.Read("Economist\n"+heading+"\n- Cunoștințe de contabilitate și Excel\nCalendarul concursului\n- Proba scrisă: Python",
			extract.Hints{})
		if !slices.Equal(got.MustHave, []string{"Accounting", "Excel"}) {
			t.Errorf("%q opens the requirements and the calendar is ignored: %+v", heading, got.MustHave)
		}
	}
	for _, heading := range []string{"Atribuții", "ATRIBUTIILE POSTULUI:", "Sarcini de serviciu", "Sarcini"} {
		if got := extract.Read("T\n"+heading+"\n- Întocmește statele de salarii", extract.Hints{}); !slices.Equal(got.Responsibilities,
			[]string{"Întocmește statele de salarii"}) {
			t.Errorf("%q opens the responsibilities: %+v", heading, got)
		}
	}
	for _, heading := range []string{"Constituie avantaj", "- Reprezintă avantaj:", "REPREZINTA UN AVANTAJ"} {
		if got := extract.Read("T\nCerințe\n- Excel\n"+heading+"\n- SAP", extract.Hints{}); !slices.Equal(got.NiceToHave, []string{"SAP"}) {
			t.Errorf("%q opens the nice to have: %+v", heading, got)
		}
	}
	for _, heading := range []string{"Bibliografie", "Bibliografia și tematica:", "Tematică", "Dosarul de concurs", "Acte necesare",
		"Documentele necesare înscrierii", "Date de contact", "- Calendarul de desfășurare a concursului:"} {
		if got := extract.Read("T\nCondiții specifice\n- Excel\n"+heading+"\n- Legea contabilității, Codul fiscal", extract.Hints{}); !slices.Equal(got.MustHave, []string{"Excel"}) {
			t.Errorf("%q is ignored: %+v", heading, got.MustHave)
		}
	}

	paragraph := "Primăria organizează concurs, conform HG nr. 1336/2022. Numărul de posturi: 1 Condiții specifice de participare la " +
		"concurs: Studii superioare economice, cunoștințe de contabilitate și operare Excel, permis de conducere categoria B. " +
		"Calendarul concursului: proba scrisă pe 12.12.2026, bibliografia include Legea achizițiilor publice și Codul fiscal."
	got := extract.Read(paragraph, extract.Hints{Title: "Economist"})
	if !slices.Equal(got.MustHave, []string{"Accounting", "Excel", "Driving licence B"}) ||
		!slices.Equal(got.Qualifications, []string{"Studii superioare economice, cunoștințe de contabilitate și operare Excel, permis de conducere categoria B."}) {
		t.Errorf("an inline heading in one long paragraph: %+v", got)
	}
	inline := extract.Read("T\nConcurs pentru ocuparea a șapte posturi vacante (post unic)Condiții specifice (conform fișelor de post atașate anunțului)\n- Excel", extract.Hints{})
	if !slices.Equal(inline.MustHave, []string{"Excel"}) || inline.About != "Concurs pentru ocuparea a șapte posturi vacante (post unic)" {
		t.Errorf("a heading glued to the text before it: %+v", inline)
	}
	advantage := extract.Read("T\nCerințe\n- Excel\nConstituie avantaj experiența în SAP", extract.Hints{})
	if !slices.Equal(advantage.MustHave, []string{"Excel"}) || !slices.Equal(advantage.NiceToHave, []string{"SAP"}) {
		t.Errorf("the words after a nice-to-have heading are the nice to have: %+v", advantage)
	}
	lowercase := extract.Read("T\nCerințe\n- îndeplinește condițiile specifice postului, Excel", extract.Hints{})
	if !slices.Equal(lowercase.MustHave, []string{"Excel"}) || len(lowercase.Qualifications) != 1 {
		t.Errorf("a lower-case phrase inside a sentence is no heading: %+v", lowercase)
	}
}

func TestReadSplitsAHeadingFromItsText(t *testing.T) {
	got := extract.Read("T\nCerințe: studii superioare, Excel\nBeneficii: tichete de masă, Python", extract.Hints{})
	if !slices.Equal(got.MustHave, []string{"Excel"}) || !slices.Equal(got.Qualifications, []string{"studii superioare, Excel"}) ||
		!slices.Equal(got.Perks, []string{"tichete de masă, Python"}) {
		t.Errorf("a heading and its text on one line: %+v", got)
	}
	for _, line := range []string{"Company: Acme", "- Requirements: Kafka", "Requirements:", "Requirements for this role are listed below in detail, please: Kafka"} {
		if got := extract.Read("T\n"+line, extract.Hints{}); len(got.Qualifications) != 0 {
			t.Errorf("%q is not split: %+v", line, got)
		}
	}
	prose := extract.Read("T\nWe need 1-3 years of experience in General Ledger, Record to Report or Collections, and SQL.\nNice to have\n- Kafka\nBenefits\n- Python lunches",
		extract.Hints{})
	if !slices.Equal(prose.MustHave, []string{"General ledger", "Record to report", "Collections", "SQL"}) || !slices.Equal(prose.NiceToHave, []string{"Kafka"}) {
		t.Errorf("an ad without requirements or responsibilities headings asks in its prose: %+v", prose)
	}
}

func TestDictionaryBeyondIT(t *testing.T) {
	dictionary := extract.Skills()
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"Limba engleză nivel B2, cunoașterea limbii germane", []string{"English", "German"}},
		{"Permis de conducere categoria B, pachetul Microsoft Office (Word, Excel)", []string{"Driving licence B", "MS Office", "Word", "Excel"}},
		{"contabilitate de gestiune, SAP FI/CO, Saga, salarizare, Revisal, legislația muncii", []string{"Accounting", "Cost accounting", "SAP", "SAP FI/CO", "SAGA", "Payroll", "Revisal", "Labour law"}},
		{"achiziții publice, audit public intern, managementul riscurilor, KYC/AML", []string{"Public procurement", "Internal audit", "Risk management", "KYC", "AML"}},
		{"experiență în vânzări, rețelistică, administrare rețele, baze de date", []string{"Sales", "Networking", "Databases"}},
		{"Sales team, sales targets, windows of time, in conformitate cu legea, certificat de securitate", []string{}},
		{"Fluent English and Romanian, Windows 10, controlling area, regulatory compliance", []string{"English", "Romanian", "Windows", "Controlling", "Compliance"}},
		{"Spring MVC and SpringBoot, local GAAP", []string{"Spring Framework", "Spring Boot", "Local GAAP"}},
	} {
		got := dictionary.Find(tc.text)
		if !slices.Equal(got, tc.want) && !(len(got) == 0 && len(tc.want) == 0) {
			t.Errorf("Find(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestCandidates(t *testing.T) {
	ad := "Analist\nDespre noi\n- Folosim ClickHouse\nCerințe\n- Experiență în Anaplan și OneStream\n- Cunoștințe solide de PowerDesigner, SQL\n" +
		"- Knowledge of Dun & Bradstreet; experience with Python\n- Lucru cu SNMP, QoS și Excel\nBeneficii\n- Abonament MedLife"
	if got := extract.Candidates(ad); !slices.Equal(got, []string{"Anaplan", "OneStream", "PowerDesigner", "Dun & Bradstreet", "SNMP", "QoS"}) {
		t.Errorf("Candidates = %q", got)
	}
	unsectioned := "Data Analyst\nYou bring hands-on experience with Metabase dashboards and a strong understanding of the medallion architecture."
	if got := extract.Candidates(unsectioned); !slices.Equal(got, []string{"Metabase dashboards"}) {
		t.Errorf("Candidates without sections = %q", got)
	}
	if got := extract.Candidates("T\nCerințe\n- CONDIȚII GENERALE ALE POSTULUI ANAF\n- Experiență în SQL"); len(got) != 0 {
		t.Errorf("a line in capitals and a known skill are no candidates: %q", got)
	}
}
