package extract

import "regexp"

// Role is a family of job titles within an area ("Cloud" in DevOps).
type Role struct {
	Name    string
	pattern *regexp.Regexp
}

func role(name, pattern string) Role { return Role{Name: name, pattern: regexp.MustCompile(pattern)} }

// AreaRoles are the role families of the areas that have them, read from folded titles; the first family that
// matches a title wins.
var AreaRoles = map[string][]Role{
	"DevOps": {
		role("MLOps", `mlops|ml ops|\b(?:ml|ai|machine learning) (?:platform|infrastructure|ops)`),
		role("SRE", `\bsre\b|site reliability|reliability engineer`),
		role("Platform", `platform`),
		role("Cloud", `\bcloud\b|\baws\b|azure|\bgcp\b`),
		role("DevOps", `devops|dev ops`),
		role("Infrastructure", `infrastructure|kubernetes|\bk8s\b`),
		role("Release & build", `release|build engineer`),
	},
	"Backend": {
		role("Java", `\bjava\b|kotlin|scala|spring`),
		role(".NET", `\.net\b|c#|dotnet`),
		role("Node.js", `\bnode|typescript|javascript`),
		role("Python", `python|django`),
		role("Go", `\bgo\b|golang`),
		role("PHP", `\bphp\b|laravel|symfony`),
		role("C++", `c\+\+`),
		role("Ruby", `\bruby\b|rails`),
		role("Rust", `\brust\b`),
	},
	"Data": {
		role("Data science", `scientist|data science`),
		role("Data engineering", `data engineer|\betl\b|pipeline|databricks|snowflake|big data`),
		role("BI & analytics", `\bbi\b|business intelligence|power bi|tableau|analytics|reporting`),
		role("Data analysis", `analyst|analist`),
		role("Data architecture", `architect`),
	},
	"AI": {
		role("LLM & GenAI", `\bllm|gen ?ai|generative|agentic|prompt`),
		role("Machine learning", `machine learning|\bml\b`),
		role("Data science", `scientist|data science`),
		role("Computer vision", `vision`),
		role("NLP", `\bnlp\b`),
	},
	"QA": {
		role("Automation", `automation|automat|\bsdet\b|in test`),
		role("Performance", `performance|\bload\b`),
		role("Manual", `manual|tester|qa analyst|quality analyst`),
	},
	"Security": {
		role("Pentest", `penetration|pentest|offensive|red team`),
		role("AppSec", `appsec|application security|product security`),
		role("Cloud security", `cloud security`),
		role("IAM", `\biam\b|identity`),
		role("SOC & response", `\bsoc\b|incident|threat|detection|analyst`),
		role("GRC", `\bgrc\b|governance|compliance|\brisk\b`),
	},
}

// RoleOf is the area's role family for a job title, or "" when the area has none or no family matches.
func RoleOf(area, title string) string {
	folded := Fold(title)
	for _, r := range AreaRoles[area] {
		if r.pattern.MatchString(folded) {
			return r.Name
		}
	}
	return ""
}
