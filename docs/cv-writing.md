# How crashr writes a CV

The rules behind the prompt (`services/cv/internal/grounding/prompts/cv-system.md`), the checks
(`internal/grounding/check.go`, `internal/cvdoc/document.go`) and the export (`internal/render`).

| Rule | Where it lives | Source |
| --- | --- | --- |
| Write only from the person's facts; every sentence cites them; numbers (by value), skills (under every name in `skillmap.json`), tools and companies are checked | checks | crashr's own rule: a CV with invented skills fails the first interview |
| A skill-map tool the person does not show is never named, unless a cited fact names it | `skillmap.json`, checks | crashr's own rule |
| Notes are raw material, rewritten and combined with highlights, never printed as they are | prompt | the owner, 2026-11-25 |
| A tool proves its umbrella term (GitHub Actions proves CI/CD). A tool the person has not used is never named; the CV shows the kind of work beside the person's own tool instead ("GitOps delivery with FluxCD" for a job that asks for Argo CD) | `skillmap.json`, prompt, checks | the owner, 2026-11-25 |
| One idea per bullet, in the person's own words adapted where it fits; no glued clauses, tool lists or forced terms | prompt | the owner, 2026-11-25 |
| Each bullet: what was done, how, and so what (result, scale, who it served) | prompt | [5] |
| Active, specific verbs; no pronouns; no "responsible for"; "express, not impress" | prompt | [1] |
| At most two tools in a bullet; the rest live in the skills list | prompt, `internal/style`, review | the eval, 2026-11-25 |
| A kind of work (CI/CD, GitOps, security scanning) is not a tool; no tool is credited with work it does not do (name the family: "the Grafana stack") | prompt, `internal/style` (`cvdoc.IsPractice`), review | the eval, 2026-11-28 |
| No participle tacked onto a sentence (", delivering…"), no stock words, varied bullet shapes and first words | prompt, `internal/style`, review | the eval, 2026-11-25 |
| The summary is an angle, not "<title> with N years of experience" and not the bullets again | prompt, `internal/style`, review | the eval, 2026-11-25 |
| The summary is the person's own profile in three sentences, built from their summary (`S2`): who they are (title and field), what they have done in broad strokes, how they work with people (from a fact that shows them working with others; without one, what else `S2` or their notes say about how they work). No single achievement, figures, employer or first person; at most two tools or platforms; the person as subject; no example sentences in the prompts to copy | `grounding/prompts/summary-rules.md`, the same in every step that writes, repairs or reviews it; `internal/style` (`summary-tools`, `first-person`, `figures`, `fragments`, `formula`) | the owner, 2026-12-03 |
| The job's priorities, terms and focus go to the bullets and skills; the plan's positioning orders the bullets and never writes the summary; the review keeps the draft's summary and positioning unless it fixes a style finding, and a review worse than the draft is dropped | prompts, `writer.keepReview`, `pipeline` | the owner, 2026-12-03 |
| A bullet keeps the result its facts give: a note's result joins the CV line it describes; when a bullet runs long, the second tool and side detail go first, never the result; code flags a bullet with no number when a fact it rests on holds one (`no-result`), and a review or repair that drops a number is not kept | prompts, `grounding.LostResult`, `writer.keepReview`, `pipeline` review guard | the owner, 2026-12-03 |
| When two facts give different numbers for the same thing, the CV uses the CV line's, never both or a mix, and the questions ask the person which is right | prompts, probe prompts | the owner, 2026-12-03 |
| No example sentence in the prompts in the person's own field: the model copied them word for word | prompts | the owner, 2026-12-03 |
| The ATS check looks for the job's title in the headline and counts the job's keywords in the bullets and skills, never in the summary, so a summary in the person's own words is not marked down | `cvdoc.AtsChecks` | the owner, 2026-12-03 |
| When no summary sentence passes the checks, the CV keeps the person's own summary as written, never a formula from the rules | `cvdoc.Write` | the owner, 2026-12-03 |
| The summary echoes the job lightly and never claims it: work next to the job's is described as what it is, in the job's direction; no figures in the summary, numbers stay in the bullets | prompt, `internal/style` (`figures`), review | the owner, 2026-11-29 |
| Every skill the jobs service reads from an ad has a place in the skill map (a name, an umbrella with the tools that prove it, a family of close tools, or `own`); a new one fails `TestEveryJobSkillHasAPlaceInTheSkillMap` until it is placed. Whether the person has a requirement reads their skills, tools, the languages they speak and the fields they studied (`MatchingSkills`); the CV's skills list stays their skills | `skillmap.json`, `cvdoc.MatchingSkills`, `matchingSkills` in the web app | the owner, 2026-12-03 |
| Each skill named once, whatever its spelling | `skillmap.json`, code | the eval, 2026-11-25 |
| Quantify with the person's own numbers, never added ones; numbers written as words ("twelve", "doubled", "thousands of", "înjumătățit") count as numbers | prompt, checks | [1], [5] |
| Keep what bounds a claim ("SQL Server on Amazon RDS", test or production, the scale); name only tools in the person's skills or the job's matched requirements; no padding | prompt, review | the owner, 2026-11-29 |
| The job's terms, in the job's spelling, woven into real sentences; no keyword lists in bullets | prompt | [1], [2], [5] |
| Every requirement the person has appears in at least one sentence | prompt, ATS check | [2], [4] |
| No generic AI filler or unproven praise | prompt | [5] |
| One column, standard headings, no tables, images, headers or footers; contact in the body | export | [1], [2] |
| Arial or Liberation Sans, 10 pt | export | [2] (10–12 pt) |
| One page under eight years of experience, two from then on | `cvdoc.PageLimit` | [5] retires the one-page rule for experienced people; one page stays the norm early on |
| DOCX and PDF both offered | export | [2] prefers DOCX; [1] says check that a PDF reads as text |

Code lints every draft for these patterns (`internal/style`) and the review must fix each finding. The evaluation in
`services/cv/eval` measured the change on five cases in three fields: findings per sentence 0.80 → 0.15, the judge's
mean 3.60 → 3.88 (human 3.40 → 3.80), and a blind comparison preferred the new CVs in 4 cases, with 1 tie.

The articles disagree on keyword use: [4] says screeners reward job-description terms, [5] that mechanical
mirroring no longer works. crashr uses the job's terms only where the person's facts support them.

## Romanian CVs

A CV is written in English or in Romanian, picked on Prepare your CV: by default the language the person uses the app
in, whatever the ad's; for an ad in Romanian a CV in English offers a one-click switch to Romanian. Claude gets the language with the job and writes every sentence in it: Romanian with its diacritics, in the
plain, formal register of a Romanian CV, past tense for finished work, keeping the names of tools, products, companies,
certifications and job titles as the facts write them. The headings follow the language (Profil, Competențe, Experiență
profesională, Educație …), the style check knows Romanian stock words, clichés and the "<titlu> cu N ani de experiență"
formula, and numbers are compared by value, read with Romanian decimal commas (180,000 or 180 000 in the facts is
180.000 in Romanian, 1.5 is 1,5, and 1500 may be 1,5 mii). The rules write
English only: a refused sentence of a Romanian CV is left out rather than replaced by their English rewrite, and when
Claude does not write, the CV keeps the person's own words under Romanian headings. The cover letter and the messages
follow the CV's language, with Romanian greetings and sign-offs ("Stimată echipă …", "Bună ziua, …", "Cu stimă,").

## Cover letters and messages to recruiters

| Rule | Where | Source |
| --- | --- | --- |
| Open with a short introduction: who the person is (in their own summary's words), the role, and who they work with when a fact shows it; the proof comes in the second paragraph | prompt | the owner, 2026-12-03 (replaces opening with the strongest proof, [6], [7]) |
| 200–300 words in 3 or 4 short paragraphs; two or three stories with outcomes, not the CV again | prompt | [6], [8] |
| Never hand the ad back ("You need…", "The ad asks…") or answer it requirement by requirement | prompt | the eval, 2026-11-25 |
| End on a specific question or offer, not "I would welcome a conversation about the role" | prompt, checks | [7], the eval |
| At most two tools in a sentence, no trailing participles, no stock phrases | prompt, checks, `internal/style` | the eval, 2026-11-25 |
| One sentence on why this kind of work draws the person, from their own facts, with the ad only as the direction; never the company's customers or partners, never the ad's claims about itself; the closing offer does not presume the job. A sentence in the person's voice ("I", "my", "am") that cites only `J` facts may hold none of the ad's numbers, tools or missing skills | prompt, `J` facts, checks | the owner, 2026-12-03 |
| No clichés or generic AI phrasing ("passionate", "team player", "perfect fit") | prompt, checks | [6], [7] |
| A message after applying: under 100 words, the role, one proof told as context rather than achievements, an easy ask | prompt | [9], [10] |
| A connection note within LinkedIn's 300 characters | prompt, checks | the platform's limit |
| One follow-up, one to two weeks after applying (crashr reminds after two): the role, one reason they fit, a question about next steps | prompt, page hint | [11], [12] |
| The same facts, checks and naming rules as the CV | checks | crashr's own rule |

## Interview prep

| Rule | Where | Source |
| --- | --- | --- |
| 6–10 likely questions (`role`, `technical`, `behavioral`, `gap`), 3–5 STAR stories, 3–5 questions to ask, and the questions the facts cannot answer | prompt | the plan, 2026-12-09 |
| A question's `why` cites the ad (`J` facts); its numbers, tools and skills come only from what it cites, and a missing or related requirement is named only when a cited `J` fact names it | prompt, `grounding.AssembleInterview` | the plan, 2026-12-09 |
| A `technical` question names only skill-map tools the ad requires or names | prompt, checks | the plan, 2026-12-09 |
| A story from a role or project passes the same check as that entry's CV bullet: its facts only, their numbers, no missing, related or unknown tool, not the company applied to; a story about the person as a whole cites only facts about the person | prompt, `CheckStory` | the plan, 2026-12-09 |
| A story with a part left empty by the checks is dropped whole, and its question goes to We need from you: a STAR story with a gap misleads | checks | the plan, 2026-12-09 |
| A `gap` answer says plainly the person has not used the skill, without naming it, and names the close tool they do use; it never claims the skill | prompt, checks | the plan, 2026-12-09 |
| A question to ask cites the ad and passes the letter's checks | prompt, `CheckLetter` | the plan, 2026-12-09 |
| Nothing refused is replaced by a rules sentence; an item over an edit limit is refused whole, never cut | checks | the plan, 2026-12-09 |
| No example answers in the person's field in the prompt | prompt | the owner, 2026-12-03 |
| In Romanian: the interviewer says "dumneavoastră", the app's notes say "tu", the stories are first person in the plain, formal register, numbers with the decimal comma; files print Romanian headings and STAR labels | prompt, checks, export | the plan, 2026-12-09 |

Sources, read 2026-11-25:
1. Harvard FAS Mignone Center, [Create a strong resume](https://careerservices.fas.harvard.edu/resources/create-a-strong-resume/)
2. Empire Group, [How AI is changing the resume game](https://www.empiregroup.com.au/how-ai-is-changing-the-resume-game/)
3. NJEA, [How artificial intelligence is changing the job hunt](https://www.njea.org/how-artificial-intelligence-is-changing-the-job-hunt/)
4. Findem, [AI for resume screening](https://www.findem.ai/blog/ai-for-resume-screening)
5. Career Impressions, [Executive resume trends for 2026](https://careerimpressions.ca/executive-resume-trends-for-2026-what-works-and-what-to-retire/)
6. Built In, [How to write a cover letter](https://builtin.com/articles/how-to-write-a-cover-letter)
7. Toptal, [How to write a cover letter that gets you an interview](https://www.toptal.com/resume/career-center/how-to-write-a-cover-letter-that-gets-you-an-interview)
8. Enhancv, [Cover letter tips](https://enhancv.com/blog/cover-letter-tips/)
9. Duke Career Hub, [How to message recruiters to connect on LinkedIn](https://careerhub.students.duke.edu/blog/2024/11/01/how-to-message-recruiters-to-connect-on-linkedin-with-examples/)
10. Resume Worded, [How to contact recruiters on LinkedIn](https://resumeworded.com/contact-recruiters-on-linkedin-key-advice)
11. The Muse, [How to follow up on a job application](https://www.themuse.com/advice/how-to-follow-up-on-a-job-application-an-email-template)
12. Jobscan, [How to follow up on a job application](https://www.jobscan.co/blog/how-to-follow-up-on-a-job-application)
