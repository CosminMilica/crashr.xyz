package unit_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"jobs/internal/data/repositories"
	"jobs/internal/extract"
	"jobs/internal/fetch"
	"jobs/internal/importer"
	"jobs/internal/models"
)

// knownWrong are the 2026-11-29 titles the title-only rules kept by mistake: Romanian words read as English ("ai",
// "asist. soc", a company named Security) and suspended ads.
var knownWrong = []string{
	"Expert asistent soc și monitoriz serv îngrijire; Expert organiz activ socio; Îngrijitor la domiciliu",
	"psiholog, asistent med, asist. soc, lucrator social, terapeut ocupational,infirmiera",
	"Asist med, asist soc., logoped, fizioterapeut, psiholog",
	"MEDIC SPEC., ASIST. MED. GEN., LUCRĂTOR SOC, INSTR. ED, ÎNGRIJ., SUPR. NOAPTE, ASIST. SOC, PSIHOLOG",
	"Administrator-SC MUNICIPAL SECURITY SRL",
	"3 ADMINISTRATORI ai Societăţii URBAN TITU S.R.L",
	"Membri ai Consiliului de Administrație",
	"(Anunțul a fost suspendat) Contabil Șef gr.II",
	"(Anunțul a fost suspendat) POST VACANT PERMANENT ADMINISTRATOR FINANCIAR- CONTABIL ȘEF",
}

func TestPublicTitlesOfTheWholeCrawl(t *testing.T) {
	raw, err := os.ReadFile("testdata/posturi/titles-2026-11-29.json")
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	if err := json.Unmarshal(raw, &titles); err != nil {
		t.Fatal(err)
	}
	kept, maybes, suspended := 0, 0, 0
	areas := map[string]int{}
	for _, title := range titles {
		post := extract.Public(title)
		switch {
		case post.Suspended:
			suspended++
		case post.Maybe:
			maybes++
		}
		if len(post.Domains) > 0 {
			kept++
			for _, area := range post.Areas {
				areas[area]++
			}
		}
		if (post.Suspended || post.Maybe) && len(post.Domains) > 0 {
			t.Errorf("%q: a suspended ad or a maybe is in no domain yet: %+v", title, post)
		}
	}
	for _, title := range knownWrong {
		if !slices.Contains(titles, title) {
			t.Errorf("%q is not in the crawl", title)
		}
		if post := extract.Public(title); len(post.Domains) > 0 {
			t.Errorf("%q is kept: %v", title, post.Areas)
		}
	}
	split := []string{}
	for _, area := range extract.Areas {
		if areas[area] > 0 {
			split = append(split, fmt.Sprintf("%s %d", area, areas[area]))
		}
	}
	t.Logf("%d jobs: %d kept (%s), %d maybes, %d suspended", len(titles), kept, strings.Join(split, ", "), maybes, suspended)
	if len(titles) != 2030 || kept < 150 || kept > 190 || suspended != 23 || maybes < 40 || maybes > 120 {
		t.Fatalf("about 170 kept from the crawl's 2,030 open jobs: %d kept, %d maybes, %d suspended", kept, maybes, suspended)
	}
}

func TestPublicReadsATitle(t *testing.T) {
	type want struct {
		domains, areas []string
		title, level   string
		maybe          bool
	}
	none := []string{}
	for title, w := range map[string]want{
		"consilier, grad profesional IA-Compartiment Financiar-Contabil si Raportari": {[]string{"accounting"}, []string{"General accounting"},
			"Consilier IA · Compartiment Financiar-Contabil si Raportari", "senior", false},
		"1 post de Analist programator II(S)/Direcția Tehnologia Informației și Comunicații": {[]string{"it"}, []string{"Backend"},
			"Analist programator II · Direcția Tehnologia Informației și Comunicații", "junior", false},
		"– inspector, clasa I, grad profesional principal – Compartiment Resurse umane": {[]string{"hr"}, []string{"HR generalist"},
			"Inspector principal · Compartiment Resurse umane", "mid", false},
		"Concurs economist debutant – Serviciul RUNOS": {[]string{"accounting", "hr"}, []string{"General accounting", "HR generalist"},
			"Economist debutant · Serviciul RUNOS", "junior", false},
		"REFERENT DE SPECIALITATE I – Studii Superioare, in cadrul Serviciului RUNOS – Salarizare": {[]string{"accounting", "hr"},
			[]string{"Payroll", "Compensation & benefits"}, "REFERENT DE SPECIALITATE I · Serviciul RUNOS – Salarizare", "mid", false},
		"Post vacant de execuţie de REFERENT DE SPECIALITATE DEBUTANT în Compartimentul S-1 Personal.": {[]string{"hr"}, []string{"HR generalist"},
			"REFERENT DE SPECIALITATE DEBUTANT · Compartimentul S-1 Personal", "junior", false},
		"Consilier relații III, nivel S, marca C37 în Compartimentul IT/DFLRU": {[]string{"it"}, []string{"Sysadmin"},
			"Consilier relații III · Compartimentul IT/DFLRU", "junior", false},
		"Auditor public intern gr. I (S) în cadrul Compartimentului Audit Public Intern": {[]string{"finance"}, []string{"Audit"},
			"Auditor public intern I · Compartimentul Audit Public Intern", "mid", false},
		"Economist specialist IA în compartimentul salarizare și decontări – U.M. 02068": {[]string{"accounting", "hr"},
			[]string{"General accounting", "Compensation & benefits"}, "Economist specialist IA · Compartimentul salarizare și decontări", "senior", false},
		"asistent medical, tehnician de radiologie, economist": {[]string{"accounting"}, []string{"General accounting"}, "Economist", "", false},
		"Economist I – Financiar-Contabilitate si Economist I – Achiziții publice": {[]string{"accounting"}, []string{"General accounting"},
			"Economist I – Financiar-Contabilitate", "mid", false},
		"Administrator financiar – 0,5 normă": {[]string{"accounting"}, []string{"General accounting"}, "Administrator financiar", "", false},
		"Aadministrator financiar (contabil)": {[]string{"accounting"}, []string{"General accounting"}, "Aadministrator financiar (contabil)", "", false},
		"Administrator financiar S III (contabil șef)": {[]string{"accounting"}, []string{"General accounting"},
			"Administrator financiar III (contabil șef)", "junior", false},
		"ADMINISTRATOR FINANCIAR/CONTABIL ȘEF – PROMOVARE PE POST DINTRE ANGAJAȚII UNITĂȚII": {[]string{"accounting"}, []string{"General accounting"},
			"ADMINISTRATOR FINANCIAR/CONTABIL ȘEF", "", false},
		"Responsabil financiar, Responsabil educational limba română – 2 posturi": {[]string{"accounting"}, []string{"General accounting"},
			"Responsabil financiar", "", false},
		"DIRECTOR ECONOMIC":                   {[]string{"accounting"}, []string{"General accounting"}, "DIRECTOR ECONOMIC", "", false},
		"Informatician (0,25 norma)":          {[]string{"it"}, []string{"Sysadmin"}, "Informatician", "", false},
		"Inginer de sistem, gradul IA":        {[]string{"it"}, []string{"Sysadmin"}, "Inginer de sistem IA", "senior", false},
		"Analist IT":                          {[]string{"it"}, []string{"Sysadmin"}, "Analist IT", "", false},
		"Inspector RU si Gestionar depozit I": {[]string{"hr"}, []string{"HR administration"}, "Inspector RU", "", false},
		"Expert dezvoltare, implementare și administrare infrastructuri securitate cibernetică": {[]string{"it"}, []string{"Security"},
			"Expert dezvoltare, implementare și administrare infrastructuri securitate cibernetică", "", false},
		"ECONOMIST S I A":    {[]string{"accounting"}, []string{"General accounting"}, "ECONOMIST IA", "senior", false},
		"Contabil Șef gr.II": {[]string{"accounting"}, []string{"General accounting"}, "Contabil Șef II", "junior", false},
		"Un post contabil IA si trei posturi muncitor I": {[]string{"accounting"}, []string{"General accounting"}, "Contabil IA", "senior", false},

		"Inspector de specialitate (S)-IA – 1 post, durată nedeterminată": {none, none, "Inspector de specialitate IA", "senior", true},
		"consilier, grad debutant":                    {none, none, "Consilier debutant", "junior", true},
		"Inspector clasa I grad profesional asistent": {none, none, "Inspector asistent", "junior", true},
		"Referent IA și Referent debutant":            {none, none, "Referent IA și Referent debutant", "senior", true},
		"Referent treapta II":                         {none, none, "Referent treapta II", "junior", true},
		"consilier grad II în cadrul Serviciului Administrare Buget – Compartimentul Achiziții Publice…": {none, none,
			"Consilier II · Compartimentul Achiziții Publice", "junior", false},
		"Referent Clasa a III-a, grad profesional Superior Compartimentul Registru Agricol": {none, none,
			"Referent Superior · Compartimentul Registru Agricol", "senior", false},
		"Medic specialist – Compartiment Cabinete Medicale Şcolare şi Personal pentru Deservire Şcoli": {none, none,
			"Medic specialist · Compartiment Cabinete Medicale Şcolare şi Personal", "", false},
		"MUNCITOR CALIFICAT/FOCHIST – Compartiment Personal Nedidactic": {none, none,
			"MUNCITOR CALIFICAT/FOCHIST · Compartiment Personal Nedidactic", "", false},
		"Referent de specialitate, Consilier juridic": {none, none, "Referent de specialitate, Consilier juridic", "", false},
		"Consilier, grad profesional debutant – Cămin Cultural “Ion Saragea”": {none, none,
			"Consilier debutant – Cămin Cultural “Ion Saragea”", "junior", false},
		"Inspector de specialitate, cu atributii PSI si SSM": {none, none, "Inspector de specialitate, cu atributii PSI si SSM", "", false},
		"12 posturi de medic rezident ultimul an/specialist": {none, none, "Medic rezident ultimul an/specialist", "", false},
		"Muncitor calificat IV (zidar/zugrav) COR 711205 și Muncitor calificat IV (mecanic auto) COR 723103": {none, none,
			"Muncitor calificat IV (zidar/zugrav) și Muncitor calificat IV (mecanic auto)", "", false},
		"Membri ai Consiliului de Administrație": {none, none, "Membri ai Consiliului de Administrație", "", false},
	} {
		got := extract.Public(title)
		if !slices.Equal(got.Domains, w.domains) || !slices.Equal(got.Areas, w.areas) || got.Title != w.title || got.Level != w.level || got.Maybe != w.maybe {
			t.Errorf("%s:\n got %v %v %q %q maybe=%v\nwant %v %v %q %q maybe=%v", title, got.Domains, got.Areas, got.Title, got.Level, got.Maybe,
				w.domains, w.areas, w.title, w.level, w.maybe)
		}
	}
	if s := extract.Public("(Anunțul a fost suspendat) informatician IIS"); !s.Suspended || len(s.Domains) != 0 || s.Maybe {
		t.Fatalf("a suspended ad: %+v", s)
	}
	same(t, extract.PublicLevel("Economist specialist IA"), "senior")
}

func TestClassifyLeavesRomanianWordsThatLookEnglish(t *testing.T) {
	for _, title := range []string{"Membri ai Consiliului de Administrație", "3 ADMINISTRATORI ai Societăţii URBAN TITU S.R.L",
		"Asist med, asist soc., logoped", "LUCRĂTOR SOC", "Administrator-SC MUNICIPAL SECURITY SRL"} {
		if got := extract.Classify(title); len(got.Domains) != 0 {
			t.Errorf("%s: %v", title, got.Areas)
		}
	}
	for title, area := range map[string]string{"AI Engineer": "AI", "Head of AI": "AI", "SOC Analyst": "Security", "Security Engineer": "Security",
		"Informatician": "Sysadmin", "Administrator financiar": "General accounting", "Inspector RU": "HR administration"} {
		if got := extract.Classify(title); !slices.Contains(got.Areas, area) {
			t.Errorf("%s: %v, want %s", title, got.Areas, area)
		}
	}
}

func TestRomanianSourcesReadNoEnglishAbbreviations(t *testing.T) {
	for platform, titles := range map[string][]string{
		"posturi-gov": {"Specialitatea boli infecțioase la Cabinet BI", "3 posturi asistent medical generalist AI nedeterminata",
			"01 ANUNT ocupare fct publica de executie temp vacanta insp debutant comp as soc", "3 ADMINISTRATORI ai Societăţii URBAN TITU S.R.L",
			"Administrator-SC MUNICIPAL SECURITY SRL", "Medic specialist ML", "Referent IAM"},
		"anofm": {"Masinist la masini mobile pentru transporturi interioare", "Auditor de mediu", "Asistent medical BI"},
	} {
		for _, title := range titles {
			if got, _ := importer.Classified(platform, title); len(got.Domains) != 0 {
				t.Errorf("%s %s: %v %v", platform, title, got.Domains, got.Areas)
			}
		}
	}
	for _, tc := range []struct{ platform, title, area string }{
		{"posturi-gov", "Analist programator II", "Backend"},
		{"posturi-gov", "Informatician", "Sysadmin"},
		{"posturi-gov", "Expert securitate cibernetica", "Security"},
		{"posturi-gov", "Expert IA · Serviciul tehnologia informației și transformare digitală", "Sysadmin"},
		{"posturi-gov", "Expert inteligență artificială", "AI"},
		{"posturi-gov", "CONSILIER,CLASA 1, GRAD SUPERIOR,Compartimentului Taxe și Impozite, Contabilitate și Achizitii publ", "Tax"},
		{"anofm", "Inginer de date complexe (big data)", "Data"},
		{"anofm", "Programator de sistem informatic", "Backend"},
		{"anofm", "Dezvoltator aplicatii mobile", "Mobile"},
		{"anofm", "Auditor intern", "Audit"},
		{"greenhouse", "AI Engineer", "AI"},
		{"greenhouse", "BI Developer", "Data"},
		{"greenhouse", "Mobile Developer", "Mobile"},
		{"greenhouse", "SOC Analyst", "Security"},
		{"greenhouse", "IAM Engineer", "Security"},
	} {
		if got, _ := importer.Classified(tc.platform, tc.title); !slices.Contains(got.Areas, tc.area) {
			t.Errorf("%s %s: %v, want %s", tc.platform, tc.title, got.Areas, tc.area)
		}
	}
	for _, title := range []string{"Auditor de mediu", "Auditor energetic", "Auditor de calitate", "Environmental Auditor", "Quality Auditor"} {
		if got := extract.Classify(title); slices.Contains(got.Domains, "finance") {
			t.Errorf("%s is no financial audit: %v", title, got.Areas)
		}
	}
	if got, maybe := importer.Classified("posturi-gov", "Consilier IA"); !maybe || len(got.Domains) != 0 {
		t.Errorf("a generic post waits for its announcement: %v %v", got, maybe)
	}
}

func TestRelabelsPutStoredJobsUnderTheCurrentRules(t *testing.T) {
	id := func(n int) uuid.UUID { return uuid.MustParse(fmt.Sprintf("00000000-0000-4000-8000-%012d", n)) }
	open := []repositories.ImportedTitle{
		{ID: id(1), Origin: "posturi-gov", Title: "Specialitatea boli infecțioase la Cabinet BI", Domains: []string{"it"}, Areas: []string{"Data"}},
		{ID: id(2), Origin: "anofm", Title: "Programator", Domains: []string{"it"}, Areas: []string{"Backend"}},
		{ID: id(3), Origin: "anofm", Title: "Programator", Domains: []string{"it"}, Areas: []string{"Sysadmin"}},
		{ID: id(4), Origin: "posturi-gov", Title: "Consilier IA", Domains: []string{"accounting"}, Areas: []string{"General accounting"}},
		{ID: id(5), Origin: "greenhouse", Title: "AI Engineer", Domains: []string{"it"}, Areas: []string{"AI"}},
	}
	got := importer.Relabels(open)
	want := []repositories.Relabel{{ID: id(1), Domains: []string{}, Areas: []string{}}, {ID: id(3), Domains: []string{"it"}, Areas: []string{"Backend"}}}
	if len(got) != len(want) {
		t.Fatalf("relabels: %+v", got)
	}
	for i := range want {
		if got[i].ID != want[i].ID || !slices.Equal(got[i].Domains, want[i].Domains) || !slices.Equal(got[i].Areas, want[i].Areas) {
			t.Fatalf("relabel %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestImportRunLabelsStoredJobsAgain(t *testing.T) {
	stale := repositories.ImportedTitle{ID: uuid.New(), Origin: "anofm", Title: "Masinist la masini mobile pentru transporturi interioare",
		Domains: []string{"it"}, Areas: []string{"Mobile"}}
	kept := repositories.ImportedTitle{ID: uuid.New(), Origin: "anofm", Title: "Programator", Domains: []string{"it"}, Areas: []string{"Backend"}}
	store := &memoryImports{jobs: map[string]models.ImportedJob{}, open: []repositories.ImportedTitle{stale, kept}}
	im := importer.New(store, &fakeLister{}, nil, nil, freeLock, time.Millisecond)
	im.RunOnce(context.Background())
	if len(store.relabelled) != 1 || store.relabelled[0].ID != stale.ID || len(store.relabelled[0].Domains) != 0 {
		t.Fatalf("the stale job closes, the other stays: %+v", store.relabelled)
	}
	store.open, store.relabelled = []repositories.ImportedTitle{kept}, nil
	im.RunOnce(context.Background())
	if len(store.relabelled) != 0 {
		t.Fatalf("nothing changed, nothing written: %+v", store.relabelled)
	}
	store.open, store.relabelErr = []repositories.ImportedTitle{stale}, errors.New("database down")
	store.openErr = nil
	if im.RunOnce(context.Background()) == nil {
		t.Fatal("a failed relabel is only logged")
	}
	store.openErr = errors.New("database down")
	if im.RunOnce(context.Background()) == nil {
		t.Fatal("a failed read is only logged")
	}
}

// Announcements as posturi.gov.ro attaches them, trimmed: where to file (Direcția Resurse Umane, for every post), the
// conditions, the post and its duties.
const (
	filing = "Dosarele de înscriere la concurs se depun la sediul ministerului, Direcția Resurse Umane.\n" +
		"f) nu a fost condamnată pentru infracțiuni de corupție sau de serviciu, incompatibile cu exercitarea funcției contractuale;\n" +
		"Legea nr. 141/2025 privind unele măsuri fiscal bugetare. Informații: resurse umane."
	hrAnnouncement = filing + "\nAtribuțiile corespunzătoare funcției contractuale vacante de consilier, grad debutant - (1 post) la Serviciul " +
		"Sinteză și Metodologie – Direcția Resurse Umane – Direcția Generală Management Instituțional, conform fișei postului:\n" +
		"1. Asigură gestionarea dosarelor profesionale."
	patrimonyAnnouncement = filing + "\nAtribuțiile corespunzătoare funcției contractuale vacante de consilier, grad IA - (1 post) la " +
		"Serviciul Patrimoniu și Suport Tehnic – Direcția Administrativ și Patrimoniu, conform fișei postului:"
)

func TestPublicMaybeReadsItsAnnouncement(t *testing.T) {
	maybe := extract.Public("consilier, grad debutant")
	hr := maybe.Announced(hrAnnouncement)
	if !slices.Equal(hr.Domains, []string{"hr"}) || hr.Title != "Consilier debutant · Direcția Resurse Umane" || hr.Maybe ||
		hr.Department != "Direcția Resurse Umane" || hr.Level != "junior" {
		t.Fatalf("the post's department, from the duties: %+v", hr)
	}
	for name, text := range map[string]string{
		"a department in no domain":                patrimonyAnnouncement,
		"only where to file, and whole-text words": filing + "\nResurse umane, resurse umane, resurse umane.",
		"another post's department":                filing + "\nAtribuțiile postului de inspector la Serviciul Financiar-Contabil:",
		"the issuing department's letterhead, then the post's": "DIRECȚIA JURIDIC-CONTENCIOS ȘI RESURSE UMANE SERVICIUL RESURSE UMANE\n" +
			"Pentru funcția de execuție vacantă de consilier, grad IA din structura Serviciului Comunicare, Registratură, Relații cu Publicul:",
		"procurement": "Atribuțiile postului de consilier din cadrul Compartimentului Achiziții Publice – Direcția Economică:",
	} {
		if got := maybe.Announced(text); len(got.Domains) != 0 || got.Maybe {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for text, area := range map[string]string{
		"Condiții specifice: studii universitare de licență în domeniul științe economice;":    "General accounting",
		"Condiții specifice: studii superioare în domeniul informatică sau calculatoare;":      "Sysadmin",
		"Atribuțiile consilierului din Compartimentul Audit Public Intern:\n- studii juridice": "Audit",
	} {
		if got := maybe.Announced(text); !slices.Equal(got.Areas, []string{area}) {
			t.Errorf("%q: %v, want %s", text, got.Areas, area)
		}
	}
	if kept := extract.Public("Economist IA"); !reflectEqual(kept.Announced(patrimonyAnnouncement), kept) {
		t.Fatal("a post the title decides is not read again")
	}
	same(t, extract.Public("Insp. de specialitate").Announced("Atribuțiile postului de inspector de specialitate, Biroul Contabilitate:").Areas,
		[]string{"General accounting"})
}

func reflectEqual(a, b extract.PublicPost) bool {
	return a.Title == b.Title && a.Maybe == b.Maybe && slices.Equal(a.Domains, b.Domains) && slices.Equal(a.Areas, b.Areas)
}

// docx is a Word document whose paragraphs are lines; a tab and a break inside a paragraph read as a space and a line.
func docx(t *testing.T, lines ...string) []byte {
	t.Helper()
	var body strings.Builder
	for _, line := range lines {
		body.WriteString(`<w:p><w:pPr><w:jc w:val="both"/></w:pPr>`)
		for i, part := range strings.Split(line, "\t") {
			if i > 0 {
				body.WriteString(`<w:r><w:tab/></w:r>`)
			}
			body.WriteString(`<w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">` + xmlEscape(part) + `</w:t></w:r>`)
		}
		body.WriteString(`</w:p>`)
	}
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	for name, content := range map[string]string{
		"[Content_Types].xml": `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:wp="drawing"><w:body>` +
			`<w:p><w:r><wp:posOffset>4381506</wp:posOffset><w:t>ANUNȚ</w:t><w:br/><w:t>CONCURS</w:t></w:r></w:p>` + body.String() +
			`<w:sectPr/></w:body></w:document>`,
	} {
		f, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(content))
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// maybeSite is a county whose two generic posts attach their announcement as a .docx, and a third whose page is its
// announcement.
func maybeSite(t *testing.T) (*fakePosturi, *httptest.Server) {
	t.Helper()
	site := "https://posturi.gov.ro/joburi/"
	uploads := "/wp-content/uploads/2026/11/"
	withDocx := func(id, title, file string) string {
		page := posturiJobPage(id, title, "Funcții de execuție", "2099-12-16", "")
		return strings.Replace(page, "https://posturi.gov.ro/wp-content/uploads/2026/11/anunt.pdf", "https://posturi.gov.ro"+uploads+file, 1)
	}
	f := &fakePosturi{jobs: []siteJob{
		{"2026-11-29", site + "consilier-grad-debutant-3/", "Sector 1, București", "Ministerul Economiei", "consilier, grad debutant", ""},
		{"2026-11-29", site + "consilier-grad-ia/", "Sector 1, București", "Ministerul Economiei", "consilier, grad IA", ""},
		{"2026-11-29", site + "referent-de-specialitate/", "București", "Primăria", "Referent de specialitate", ""},
		{"2026-11-29", site + "economist/", "București", "Primăria", "Economist IA", ""},
	}, pages: map[string]string{
		"/joburi/consilier-grad-debutant-3/": withDocx("60263", "consilier, grad debutant", "j_60263_c_59844_anunt_145564.docx"),
		"/joburi/consilier-grad-ia/":         withDocx("60283", "consilier, grad IA", "j_60283_c_59844_anunt_257895.docx"),
		"/joburi/referent-de-specialitate/":  posturiJobPage("60300", "Referent de specialitate", "Funcții de execuție", "2099-12-16", ""),
		"/joburi/economist/":                 withDocx("60301", "Economist IA", "j_60301_c_1_anunt_1.docx"),
	}, files: map[string][]byte{
		uploads + "j_60263_c_59844_anunt_145564.docx": docx(t, strings.Split(hrAnnouncement, "\n")...),
		uploads + "j_60283_c_59844_anunt_257895.docx": docx(t, strings.Split(patrimonyAnnouncement, "\n")...),
		uploads + "j_60301_c_1_anunt_1.docx":          docx(t, "Economist"),
	}}
	return f, f.serve(t)
}

func TestPosturiReadsEveryAnnouncementOnceThroughTheGuard(t *testing.T) {
	f, server := maybeSite(t)
	reader, waits := posturiReader(server)
	store := &memoryImports{jobs: map[string]models.ImportedJob{}, backfilled: map[string]bool{"posturi-gov/bucuresti": true}}
	board := importer.Board{Company: "Posturi.gov.ro", Platform: "posturi-gov", Board: "bucuresti"}
	im := importer.New(store, reader, []importer.Board{board}, nil, freeLock, time.Millisecond).WithClock(func() time.Time { return posturiNow })

	r := im.Import(context.Background(), board)
	if r.Err != nil || r.Listed != 4 || r.Kept != 3 || r.New != 3 || r.Unread != 0 {
		t.Fatalf("result: %+v", r)
	}
	hr, ok := store.jobs["60263"]
	if !ok || hr.Title != "Consilier debutant · Direcția Resurse Umane" || !slices.Equal(hr.Domains, []string{"hr"}) || hr.Level != "junior" ||
		hr.Company != "Ministerul Economiei" {
		t.Fatalf("the HR post, found from its announcement: %+v", hr)
	}
	same(t, store.rereads, []string{"60263", "60300", "60301"})
	if economist := store.jobs["60301"]; economist.Title != "Economist IA" || economist.Level != "senior" {
		t.Fatalf("a post the title decides: %+v", economist)
	}
	if referent := store.jobs["60300"]; !slices.Equal(referent.Areas, []string{"General accounting"}) || referent.Title != "Referent de specialitate" {
		t.Fatalf("a maybe without a .docx reads its page, whose only clue is the studies it asks for: %+v", referent)
	}
	same(t, f.opened, []string{"/joburi/consilier-grad-debutant-3/", "/wp-content/uploads/2026/11/j_60263_c_59844_anunt_145564.docx",
		"/joburi/consilier-grad-ia/", "/wp-content/uploads/2026/11/j_60283_c_59844_anunt_257895.docx", "/joburi/referent-de-specialitate/",
		"/joburi/economist/", "/wp-content/uploads/2026/11/j_60301_c_1_anunt_1.docx"})
	for _, d := range *waits {
		if d < 3*time.Second {
			t.Fatalf("the announcements wait like the pages: %v", *waits)
		}
	}
	if len(*waits) != len(f.opened) {
		t.Fatalf("every request after the list waits: %d waits, %d requests", len(*waits), len(f.opened))
	}

	f.opened = nil
	store.fresh = map[string]bool{"https://posturi.gov.ro/joburi/consilier-grad-debutant-3/": true, "https://posturi.gov.ro/joburi/economist/": true,
		"https://posturi.gov.ro/joburi/referent-de-specialitate/": true}
	if r := im.Import(context.Background(), board); r.Err != nil || r.Kept != 3 || len(f.opened) != 0 {
		t.Fatalf("maybes whose announcement named none of the domains are not read again: %+v %v", r, f.opened)
	}
	// The store remembers them: a restarted importer does not read them again either, past Refresh too.
	later := posturiNow.Add(importer.Refresh + time.Hour)
	restarted := importer.New(store, reader, []importer.Board{board}, nil, freeLock, time.Millisecond).WithClock(func() time.Time { return later })
	if r := restarted.Import(context.Background(), board); r.Err != nil || len(f.opened) != 0 {
		t.Fatalf("a restarted importer remembers the maybes passed over: %+v %v", r, f.opened)
	}
	// A maybe the list shows otherwise is read again.
	f.jobs[1].place = "Sector 2, București"
	if restarted.Import(context.Background(), board); !slices.Contains(f.opened, "/joburi/consilier-grad-ia/") {
		t.Fatalf("a maybe listed otherwise is read again: %v", f.opened)
	}
	f.opened = nil
	if restarted.Import(context.Background(), board); len(f.opened) != 0 {
		t.Fatalf("and passed over again: %v", f.opened)
	}
	latest := later.Add(repositories.PassedFor + time.Hour)
	restarted.WithClock(func() time.Time { return latest })
	if restarted.Import(context.Background(), board); !slices.Contains(f.opened, "/joburi/consilier-grad-ia/") {
		t.Fatalf("after PassedFor a maybe is read again: %v", f.opened)
	}
}

func TestPosturiAnnouncementFailures(t *testing.T) {
	ctx := context.Background()
	f, server := maybeSite(t)
	reader, _ := posturiReader(server)
	postings, _, err := reader.List(ctx, "posturi-gov", "bucuresti", importer.Romania)
	if err != nil {
		t.Fatal(err)
	}
	plain := postings[2]
	if err := reader.Describe(ctx, &plain); err != nil {
		t.Fatal(err)
	}
	f.opened = nil
	if err := reader.Announce(ctx, &plain); err != nil || plain.Page.Announcement != "" || len(f.opened) != 0 {
		t.Fatalf("a page without a .docx is its own announcement, with no request: %v %v", err, f.opened)
	}
	job, ok := importer.Job(importer.Board{Platform: "posturi-gov", Board: "bucuresti"}, plain)
	if !ok || !slices.Equal(job.Domains, []string{"accounting"}) {
		t.Fatalf("a maybe whose page asks for economic studies: %+v", job)
	}

	broken := postings[0]
	if err := reader.Describe(ctx, &broken); err != nil {
		t.Fatal(err)
	}
	f.files["/wp-content/uploads/2026/11/j_60263_c_59844_anunt_145564.docx"] = []byte("not a zip")
	if err := reader.Announce(ctx, &broken); reason(t, err) != fetch.NoJobData || broken.Page.Announcement != "" {
		t.Fatalf("a file that is no Word document: %v", err)
	}
	empty := docx(t)
	f.files["/wp-content/uploads/2026/11/j_60263_c_59844_anunt_145564.docx"] = zipOf(t, "word/other.xml", "<x/>")
	if err := reader.Announce(ctx, &broken); reason(t, err) != fetch.NoJobData {
		t.Fatalf("an archive without word/document.xml: %v", err)
	}
	f.files["/wp-content/uploads/2026/11/j_60263_c_59844_anunt_145564.docx"] = zipOf(t, "word/document.xml", "<w:document><w:t>open")
	if err := reader.Announce(ctx, &broken); reason(t, err) != fetch.NoJobData {
		t.Fatalf("a broken document: %v", err)
	}
	f.files["/wp-content/uploads/2026/11/j_60263_c_59844_anunt_145564.docx"] = empty
	if err := reader.Announce(ctx, &broken); err != nil || broken.Page.Announcement != "ANUNȚ\nCONCURS" {
		t.Fatalf("runs, breaks and paragraphs; drawing offsets are no text: %v %q", err, broken.Page.Announcement)
	}

	delete(f.files, "/wp-content/uploads/2026/11/j_60263_c_59844_anunt_145564.docx")
	if err := reader.Announce(ctx, &broken); reason(t, err) != fetch.FetchFailed {
		t.Fatalf("a .docx that is gone: %v", err)
	}
}

func xmlEscape(s string) string {
	var out strings.Builder
	_ = xml.EscapeText(&out, []byte(s))
	return out.String()
}

func zipOf(t *testing.T, name, content string) []byte {
	t.Helper()
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	w, err := archive.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(content))
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestImportStopsAtAnAnnouncementWhenThePlatformPauses(t *testing.T) {
	f, server := maybeSite(t)
	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".docx") {
			w.Header().Set("Retry-After", "600")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		server.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(limited.Close)
	reader, _ := posturiReader(limited)
	store := &memoryImports{jobs: map[string]models.ImportedJob{}, backfilled: map[string]bool{"posturi-gov/bucuresti": true}}
	board := importer.Board{Company: "Posturi.gov.ro", Platform: "posturi-gov", Board: "bucuresti"}
	im := importer.New(store, reader, []importer.Board{board}, nil, freeLock, time.Millisecond).WithClock(func() time.Time { return posturiNow })
	r := im.Import(context.Background(), board)
	if !errors.Is(r.Err, fetch.ErrPaused) || !r.Partial || r.Kept != 0 || len(store.jobs) != 0 {
		t.Fatalf("a Retry-After on an announcement stops the board for the run: %+v", r)
	}
	if slices.Contains(f.opened, "/joburi/consilier-grad-ia/") {
		t.Fatalf("nothing more is asked once paused: %v", f.opened)
	}
}
