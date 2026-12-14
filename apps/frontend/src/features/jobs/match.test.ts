import { describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { catalogJob } from '@/test/jobs'
import { sampleProfile } from '@/test/profile-service'
import { claimedIn, hardMissing, keywordsIn, saysNo, knockoutFor, levelLabel, lookFor, marketNote, matchBasis, matchJob, overLevel, titleFit, unreadLines, placeOf, platformLabel, postedAgo, requirementsOf, sourceLine, tagline, matchNotes, meaningFactor, personOf, areasOf, seniorityGap, seniorityLine, verdictFor } from './match'

describe('matchJob', () => {
  it('scores the requirements the skills cover, ignoring case, a must-have twice a nice-to-have', () => {
    const job = { must_have: ['Linux', 'Docker'], nice_to_have: ['Kubernetes', 'AWS'] }
    expect(matchJob(job, ['linux', 'kubernetes'])).toMatchObject({ matched: ['Linux', 'Kubernetes'], missing: ['Docker', 'AWS'], score: 50 })
    expect(matchJob(job, ['Linux', 'Docker'])).toMatchObject({ score: 67 })
    expect(matchJob(job, ['Kubernetes', 'AWS'])).toMatchObject({ score: 33 })
    expect(matchJob({ must_have: [], nice_to_have: [] }, ['x']).score).toBe(0)
    expect(requirementsOf(job)).toEqual(['Linux', 'Docker', 'Kubernetes', 'AWS'])
  })

  it('lowers the score by a tenth for each year short of what the job asks, down to half, and says so', () => {
    const job = { must_have: ['Networking', 'TCP/IP', 'Cisco'], nice_to_have: [], level: 'lead' as const, years_required: null }
    const at = (years: number) => ({ years, areas: [] })
    // Three must-haves met, drawn toward 50%: (12 + 5) / (12 + 10).
    const full = 77
    expect(matchJob(job, ['Networking', 'TCP/IP', 'Cisco']).score).toBe(100)
    const lead = matchJob(job, ['Networking', 'TCP/IP', 'Cisco'], at(2))
    expect([lead.skills, lead.score, lead.seniority]).toEqual([full, 39, { asked: 7, have: 2, level: 'lead' }])
    expect(lead.verdict).toBe(verdictFor(39))
    expect(matchJob({ ...job, level: 'senior' as const }, ['Networking', 'TCP/IP', 'Cisco'], at(2)).score).toBe(54)
    expect(matchJob({ ...job, years_required: 3 }, ['Networking', 'TCP/IP', 'Cisco'], at(2))).toMatchObject({ score: 69, seniority: { asked: 3, have: 2, level: '' } })
    expect(matchJob({ ...job, level: 'mid' as const }, ['Networking', 'TCP/IP', 'Cisco'], at(2))).toMatchObject({ score: full, seniority: null })
    expect(matchJob({ ...job, level: 'junior' as const }, ['Networking', 'TCP/IP', 'Cisco'], at(0)).seniority).toBeNull()
    expect(matchJob({ ...job, level: '' as const }, ['Networking', 'TCP/IP', 'Cisco'], at(0)).score).toBe(full)
    expect(matchJob(job, [], at(2)).score).toBe(12)
    expect(matchJob({ ...job, level: 'mid' as const, title: 'DevOps Team Leader' }, ['Networking', 'TCP/IP', 'Cisco'], at(2))).toMatchObject({ score: 39, seniority: { asked: 7, level: 'lead' } })
    expect(matchJob({ ...job, level: '' as const, title: 'Sr. Cloud Engineer' }, ['Networking', 'TCP/IP', 'Cisco'], at(2)).score).toBe(54)
    expect(matchJob({ ...job, level: 'lead' as const, title: 'Senior Engineer' }, ['Networking', 'TCP/IP', 'Cisco'], at(2)).seniority?.level).toBe('lead')
    expect(matchJob({ ...job, level: 'junior' as const, title: 'Tech Leadership Program' }, ['Networking', 'TCP/IP', 'Cisco'], at(0)).seniority).toBeNull()
  })

  it('lowers the score of a role away from the person\'s by up to 40%, less for a near area or a title they had, and says so', () => {
    const job = { must_have: ['SQL', 'Jira', 'Figma'], nice_to_have: [], areas: ['Product'], level: '' as const, years_required: null }
    const devops = { years: 4, areas: ['DevOps', 'Backend'] }
    expect(matchJob(job, ['SQL', 'Jira', 'Figma'], devops)).toMatchObject({ skills: 77, score: 46, near: null, role: { job: ['Product'], person: ['DevOps', 'Backend'] } })
    expect(matchNotes(matchJob(job, ['SQL', 'Jira', 'Figma'], devops))).toEqual(['Product role: your experience and target roles are in DevOps, Backend.'])
    const sysadmin = matchJob({ ...job, areas: ['Sysadmin'] }, ['SQL', 'Jira', 'Figma'], devops)
    expect([sysadmin.score, sysadmin.role, sysadmin.near]).toEqual([62, null, { job: ['Sysadmin'], person: ['DevOps', 'Backend'] }])
    expect(matchNotes(sysadmin)).toEqual(['Sysadmin role, close to your DevOps, Backend experience.'])
    expect(matchJob({ ...job, areas: ['DevOps'] }, ['SQL', 'Jira', 'Figma'], devops)).toMatchObject({ score: 77, role: null, near: null })
    expect(matchJob(job, ['SQL', 'Jira', 'Figma'], { years: 4, areas: [] })).toMatchObject({ score: 77, role: null, near: null })
    const owner = { years: 6, areas: ['DevOps', 'Backend'], titles: ['Product Owner'] }
    expect(matchJob({ ...job, title: 'Senior Product Owner' }, ['SQL', 'Jira', 'Figma'], owner)).toMatchObject({ score: 77, role: null, near: null })
  })

  it('scales the score by how close the ad reads to the person\'s target roles, and leaves it alone when that is not known', () => {
    const job = { must_have: ['SQL', 'Jira', 'Figma'], nice_to_have: [], areas: ['DevOps'], level: '' as const, years_required: null }
    const skills = ['SQL', 'Jira', 'Figma']
    const person = { years: 4, areas: ['DevOps'] }
    const score = (role_similarity?: number | null) => matchJob({ ...job, role_similarity }, skills, person).score
    expect([score(), score(null), score(Number.NaN)]).toEqual([77, 77, 77])
    expect([score(0.3), score(0.5), score(0.6), score(0.7), score(0.95)]).toEqual([46, 46, 65, 85, 85])
    expect([meaningFactor(0.5), meaningFactor(0.7), meaningFactor(undefined)]).toEqual([0.6, 1.1, 1])
    expect(meaningFactor(0.6)).toBeCloseTo(0.85)
    expect(matchJob({ ...job, role_similarity: 0.3 }, skills).score).toBe(matchJob(job, skills).score)
  })

  it('reads title fit from areas, then from the words a job title shares with the person\'s titles', () => {
    const person = { areas: ['DevOps'], titles: ['Platform Engineer', 'DevOps Engineer'] }
    expect(titleFit({ areas: ['DevOps'], title: 'SRE' }, person)).toBe(1)
    expect(titleFit({ areas: ['Sysadmin'], title: 'Network Engineering Operations Engineer' }, person)).toBe(0.5)
    expect(titleFit({ areas: ['Backend'], title: 'Platform Engineer III (Go)' }, person)).toBe(0.5)
    expect(titleFit({ areas: ['Backend'], title: 'Senior Platform Engineer' }, person)).toBe(1)
    expect(titleFit({ areas: ['Frontend'], title: 'Engineer' }, person)).toBe(0)
    expect(titleFit({ areas: [], title: 'Platform Engineer' }, person)).toBeNull()
    expect(titleFit({ areas: ['Backend'] }, { areas: ['DevOps'] })).toBe(0)
  })

  it('counts a matched skill fully only when a recent role shows it, directly or through a tool that proves it', () => {
    const job = { must_have: ['Kubernetes', 'CI/CD', 'Ansible'], nice_to_have: [] }
    const skills = ['Kubernetes', 'GitHub Actions', 'Ansible']
    expect(matchJob(job, skills, { years: 4, areas: [] }).score).toBe(77)
    expect(matchJob(job, skills, { years: 4, areas: [], recent: ['kubernetes', 'githubactions', 'ansible'] }).score).toBe(77)
    // Ansible only listed: (4 + 4 + 2.8 + 5) / (12 + 10)
    expect(matchJob(job, skills, { years: 4, areas: [], recent: ['kubernetes', 'githubactions'] }).score).toBe(72)
  })

  it('costs a tenth when the person has outgrown the job by two levels or more, and says so', () => {
    expect([overLevel({ level: 'junior' }, 6), overLevel({ level: 'junior' }, 3), overLevel({ level: 'mid' }, 8)]).toEqual(['junior', '', 'mid'])
    expect([overLevel({ years_required: 1 }, 5), overLevel({ title: 'Junior DevOps' }, 5), overLevel({}, 9)]).toEqual(['junior', '', ''])
    const job = { must_have: ['Linux', 'Bash', 'Git'], nice_to_have: [], level: 'junior' as const }
    const match = matchJob(job, ['Linux', 'Bash', 'Git'], { years: 6, areas: [] })
    expect([match.score, match.over]).toEqual([69, 'junior'])
    expect(matchNotes(match)).toEqual(['Junior role: you have more experience than it usually asks.'])
  })

  it('caps the score at 40% for a language, a certification or a place the profile rules out', () => {
    const job = {
      must_have: ['Linux', 'Docker', 'English', 'Terraform'], nice_to_have: [], city: 'Cluj-Napoca', work_mode: 'remote' as const,
      qualifications: ['Fluent English; German is a plus', 'CCNP certification required', 'CISSP or equivalent'],
    }
    const skills = ['Linux', 'Docker', 'Terraform']
    expect(hardMissing(job, { languages: [] })).toEqual([])
    expect(hardMissing(job, { languages: ['Engleză'], certifications: [] })).toEqual(['CCNP'])
    expect(hardMissing(job, { certifications: ['Cisco CCNP Enterprise'] })).toEqual([])
    expect(hardMissing({ must_have: ['German'], nice_to_have: [], qualifications: ['Fluent in English and French (B2)'] }, { languages: ['English'] })).toEqual(['French'])
    expect(hardMissing({ must_have: ['German'], nice_to_have: [] }, { languages: ['English'] })).toEqual(['German'])
    const soft = [
      'Fluent in English, ideally basic German', 'A strong eye for UI quality and polish.', 'French',
      'Relevant professional certifications such as CISM, CISSP, GCIH or equivalent.', 'Deep knowledge of ITIL processes',
      'Certified Credit Professional, Certified Information Privacy Professional, CISSP',
    ]
    expect(hardMissing({ must_have: [], nice_to_have: [], qualifications: soft }, { certifications: [] })).toEqual([])
    expect(hardMissing({ must_have: [], nice_to_have: [], qualifications: ['German (Required)', 'ITIL Foundation certification.'] }, { certifications: [] })).toEqual(['German', 'ITIL'])
    const free = matchJob(job, skills, { years: 4, areas: [], languages: [] })
    expect([free.score, free.hard]).toEqual([75, []])
    const capped = matchJob(job, skills, { years: 4, areas: [], certifications: [] })
    expect([capped.score, capped.hard]).toEqual([40, ['CCNP']])
    expect(matchNotes(capped)).toEqual(['Asks for CCNP, which your profile does not list, so the match stays at 40% or less.'])
    const place = { city: 'Iași', work_modes: ['hybrid' as const], open_to_relocation: false }
    const far = matchJob({ ...job, work_mode: 'hybrid' as const }, skills, { years: 4, areas: [], place })
    expect([far.score, far.place]).toEqual([40, 'Based in Cluj-Napoca, hybrid. You live in Iași and are not open to relocation.'])
    expect(matchNotes(far)).toEqual([far.place])
  })

  it('draws every score toward 50% for a person, so a few requirements met never make a full match', () => {
    const job = { must_have: ['SQL'], nice_to_have: [], areas: ['Product'], level: '' as const, years_required: null }
    expect(matchJob(job, ['SQL']).score).toBe(100)
    const thin = matchJob(job, ['SQL'], { years: 2, areas: ['Product'] })
    expect([thin.skills, thin.score, thin.read, thin.unread, thin.rough]).toEqual([64, 64, 1, 0, true])
    expect(matchNotes(thin)).toEqual(['Only 1 requirement read from this ad, so this is a rough guess.'])
    expect(matchJob(job, ['SQL'], { years: 2, areas: ['DevOps', 'Backend'] }).score).toBe(38)
    expect(matchJob({ ...job, must_have: [] }, [], { years: 2, areas: [] })).toMatchObject({ score: 0, rough: false })
    const musts = ['Linux', 'Docker', 'Terraform', 'AWS', 'Python']
    for (let n = 1; n <= musts.length; n++) {
      expect(matchJob({ must_have: musts.slice(0, n), nice_to_have: [] }, musts, { years: 9, areas: [] }).score).toBeLessThan(85)
    }
  })

  it('counts the ad\'s requirement lines it could not read as met by half, and says how much it read', () => {
    const qualifications = [
      'Hands-on k8s experience in production', 'Solid SQL and data modelling', 'CCNP certification or equivalent',
      'Excellent communication skills in English', '5+ years of experience in operations', 'What you bring:', 'BGP',
    ]
    const job = { must_have: ['SQL', 'Kubernetes'], nice_to_have: [], qualifications }
    expect(unreadLines(job)).toEqual(['CCNP certification or equivalent'])
    const match = matchJob(job, ['SQL', 'Kubernetes'], { years: 9, areas: [] })
    // (8 + (3 + 10) / 2) / (8 + 3 + 10)
    expect([match.skills, match.read, match.unread, match.rough]).toEqual([69, 2, 1, true])
    expect(matchNotes(match)).toEqual(['Only 2 of 3 requirements in this ad could be checked, so this is a rough guess.'])
    expect(matchBasis(match)).toBe('Based on 2 of 3 requirements in the ad.')
    expect(matchJob(job, ['SQL', 'Kubernetes'])).toMatchObject({ score: 100, unread: 0, rough: false })
    const wide = matchJob({ must_have: ['SQL', 'Kubernetes', 'Linux'], nice_to_have: [], qualifications: ['Python scripting for automation', 'Terraform modules for AWS'] }, ['SQL'], { years: 9, areas: [] })
    expect([wide.read, wide.unread, wide.rough]).toEqual([3, 2, false])
    expect(matchBasis({ read: 0, unread: 0 })).toBe('')
  })

  it('reads the person\'s areas from their target roles, past roles and headline', () => {
    const role = (name: string, start: string, end: string, tools: string[]) => ({ role: name, start, end, tools, bullets: [{ text: '', result: '', skills: ['SQL'] }], notes: [] })
    const experience = [role('Analist de date', '2022-01', '2022-12', ['Excel']), role('SRE', '2024-01', '', ['k8s'])]
    const person = personOf({ target_roles: ['Site Reliability Engineer'], headline: 'DevOps Engineer | Software Engineer', experience } as never, new Date('2026-11-29'))
    expect(person).toEqual({ years: 4, areas: ['DevOps', 'Data', 'Backend'], recent: ['kubernetes', 'sql'], titles: ['Site Reliability Engineer', 'Analist de date', 'SRE', 'DevOps Engineer', 'Software Engineer'] })
    const full = personOf({ ...sampleProfile({ languages: [{ name: 'English', level: 'C1' }], certifications: [] }) }, new Date('2026-11-29'))
    expect([full.languages, full.certifications, full.place?.city]).toEqual([['English'], [], 'Iași'])
    expect(areasOf('Product Owner')).toEqual(['Product'])
  })

  it('knows other names, umbrella terms and close tools', () => {
    const job = { must_have: ['CI/CD', 'Containers', 'Git', 'ArgoCD', 'GCP', 'GraphQL', 'k8s'], nice_to_have: ['Redis'] }
    const match = matchJob(job, ['GitHub Actions', 'Docker', 'FluxCD', 'AWS', 'Kubernetes', 'Valkey'])
    expect(match.matched).toEqual(['CI/CD', 'Containers', 'Git', 'k8s'])
    expect(match.related).toEqual([
      { skill: 'ArgoCD', via: ['FluxCD'], category: 'GitOps' },
      { skill: 'GCP', via: ['AWS'], category: 'cloud infrastructure' },
      { skill: 'Redis', via: ['Valkey'], category: 'in-memory caching' },
    ])
    expect(match.missing).toEqual(['GraphQL'])
    expect(match.score).toBe(70)
    expect(matchJob(job, ['Argo CD']).matched).toEqual(['CI/CD', 'ArgoCD'])
  })

  it('words the verdict by score and finds keywords in a text', () => {
    expect(verdictFor(80)).toMatch(/^Strong/)
    expect(verdictFor(60)).toMatch(/^Good/)
    expect(verdictFor(40)).toMatch(/^Partial/)
    expect(verdictFor(10)).toMatch(/^Light/)
    expect(keywordsIn('Ran CI/CD with Go', ['CI/CD', 'Go', 'Java'])).toEqual(['CI/CD', 'Go'])
    expect(keywordsIn('Built C++ and C# services on .NET', ['C++', 'C#', '.NET', 'C'])).toEqual(['C++', 'C#', '.NET'])
    const asked = ['Windows Server', 'SQL Server', 'SQL', 'PostgreSQL', 'Jenkins', 'GitHub Actions']
    expect(claimedIn('No hands-on Windows Server or SQL Server administration. My database work is PostgreSQL. The closest I came is a module that provisions SQL Server on Amazon RDS.', asked))
      .toEqual(['PostgreSQL'])
    expect(claimedIn("I didn't use Jenkins, but I ran GitHub Actions for 30 services", asked)).toEqual(['GitHub Actions'])
    expect(claimedIn('Nu am folosit Jenkins, dar am rulat GitHub Actions', asked)).toEqual(['GitHub Actions'])
    expect(claimedIn('Tuned SQL Server queries for a reporting team', asked)).toEqual(['SQL Server'])
    expect(saysNo('No, never used it')).toBe(true)
    expect(saysNo('Nu am lucrat cu Agile')).toBe(true)
    expect(saysNo('Ran two-week sprints with planning and retros, no surprises')).toBe(false)
  })
})

describe('knockoutFor', () => {
  const person = sampleProfile({ city: 'Iași', work_modes: ['remote', 'hybrid'], open_to_relocation: false })

  it('warns about a work mode the person does not want', () => {
    expect(knockoutFor({ city: 'Iași', work_mode: 'onsite' }, sampleProfile({ city: 'Iași', work_modes: ['remote'] }))).toBe('')
    expect(knockoutFor({ city: 'Cluj-Napoca', work_mode: 'onsite' }, person))
      .toBe('On-site in Cluj-Napoca. Your profile asks for remote or hybrid work, and you are not open to relocation.')
    expect(knockoutFor({ city: '', work_mode: 'remote' }, sampleProfile({ work_modes: ['onsite'] })))
      .toBe('Remote. Your profile asks for on-site work.')
  })

  it('warns about a city elsewhere when the person does not relocate', () => {
    expect(knockoutFor({ city: 'Cluj-Napoca', work_mode: 'hybrid' }, person)).toBe('Based in Cluj-Napoca, hybrid. You live in Iași and are not open to relocation.')
    expect(knockoutFor({ city: 'Cluj-Napoca', work_mode: '' }, person)).toBe('Based in Cluj-Napoca. You live in Iași and are not open to relocation.')
    expect(knockoutFor({ city: 'Cluj-Napoca', work_mode: 'remote' }, person)).toBe('')
    expect(knockoutFor({ city: 'Cluj-Napoca', work_mode: 'hybrid' }, { ...person, open_to_relocation: true })).toBe('')
    expect(knockoutFor({ city: 'Iasi', work_mode: 'hybrid' }, person)).toBe('')
  })

  it('says nothing the profile does not support', () => {
    expect(knockoutFor({ city: 'Cluj-Napoca', work_mode: 'onsite' }, sampleProfile({ city: '', work_modes: [] }))).toBe('')
  })
})

describe('job lines', () => {
  it('says how many years the job asks for, against the person’s', () => {
    expect(seniorityLine(seniorityGap({ years_required: 4, level: 'lead' }, 2))).toBe('Asks for 4+ years of experience. You have about 2.')
    expect(seniorityLine(seniorityGap({ years_required: null, level: 'lead' }, 2))).toBe('Lead role: usually 7+ years of experience. You have about 2.')
    expect(seniorityLine(seniorityGap({ years_required: 4 }, 6))).toBe('')
  })

  it('describes where a job comes from, where it is and what it asks', () => {
    expect(sourceLine(catalogJob(0))).toBe('via www.linkedin.com')
    expect(sourceLine(catalogJob(1))).toBe('Sample listing, not a real posting')
    expect(sourceLine(catalogJob(1, { sample: false }))).toBe('From the catalog')
    expect(sourceLine(catalogJob(1, { source: 'link', added_by_me: true }))).toBe('Added by you · from a link')
    expect(sourceLine(catalogJob(1, { source: 'text', added_by_me: true }))).toBe('Added by you · from pasted text')
    const now = new Date('2026-11-26T12:00:00Z')
    const imported = catalogJob(1, { source: 'import', origin: 'greenhouse', url: 'https://job-boards.eu.greenhouse.io/x/jobs/1', posted_at: '2026-11-23T09:00:00Z' })
    expect(sourceLine(imported, now)).toBe('via Greenhouse · posted 3 days ago')
    const posturi = { ...imported, origin: 'posturi-gov', url: 'https://posturi.gov.ro/joburi/x/', closes_at: '2026-12-15T21:59:59Z' }
    expect(sourceLine(posturi, now)).toBe('via posturi.gov.ro · posted 3 days ago · apply by 15 Dec')
    expect(sourceLine({ ...posturi, closes_at: '2026-11-25T21:59:59Z' }, now)).toBe('via posturi.gov.ro · posted 3 days ago')
    expect(sourceLine({ ...imported, origin: 'jobvite', url: 'https://careers.ing.com/en/job/1', posted_at: null })).toBe('via careers.ing.com')
    expect([platformLabel('smartrecruiters'), platformLabel('bamboohr'), platformLabel('workable'), platformLabel('jobvite')]).toEqual(['SmartRecruiters', 'BambooHR', 'Workable', 'jobvite'])
    expect(['2026-11-26T08:00:00Z', '2026-11-25T08:00:00Z', '2026-09-01T08:00:00Z'].map(at => postedAgo(at, now))).toEqual(['today', 'yesterday', '1 Sept'])
    expect(placeOf(catalogJob(0))).toBe('Iași, on-site')
    expect(placeOf({ city: '', work_mode: '' })).toBe('Location not given')
    expect(tagline(catalogJob(0))).toBe('DevOps, Data · Senior')
    expect(tagline({ areas: [], level: '' })).toBe('')
    expect(levelLabel('lead')).toBe('Lead')
    expect(lookFor({ must_have: ['Linux'], nice_to_have: ['AWS'] })).toEqual(['Experience with Linux.', 'AWS is a plus.'])
  })

  it('reminds the person of their market', () => {
    expect(marketNote(sampleProfile({ work_modes: ['hybrid', 'onsite'] }))).toBe('From your profile: Iași, Romania · hybrid or on-site · not relocating.')
    expect(marketNote(sampleProfile({ city: '', country: 'Romania', work_modes: [], open_to_relocation: true }))).toBe('From your profile: Romania · open to relocation.')
    expect(marketNote(sampleProfile({ city: '', country: '', work_modes: [] }))).toBe('')
  })
})

describe('in Romanian', () => {
  it('words the match, the warnings and the job lines in Romanian', () => {
    setLocale('ro')
    expect([verdictFor(90), verdictFor(65), verdictFor(45), verdictFor(5)].map(verdict => verdict.split('.')[0]!.split(',')[0]))
      .toEqual(['Potrivire puternică', 'Potrivire bună', 'Potrivire parțială', 'Potrivire slabă'])
    expect(matchJob({ must_have: ['Linux'], nice_to_have: [] }, ['Linux']).verdict).toBe('Potrivire puternică. Ai deja aproape tot ce cer.')
    const person = sampleProfile({ city: 'Iași', work_modes: ['remote', 'hybrid'], open_to_relocation: false })
    expect(knockoutFor({ city: 'Cluj-Napoca', work_mode: 'onsite' }, person))
      .toBe('La birou în Cluj-Napoca. În profil ai ales să lucrezi remote sau hibrid și nu vrei să te muți.')
    expect(knockoutFor({ city: '', work_mode: 'remote' }, sampleProfile({ work_modes: ['onsite'] }))).toBe('Remote. În profil ai ales să lucrezi la birou.')
    expect(knockoutFor({ city: 'Cluj-Napoca', work_mode: 'hybrid' }, person)).toBe('Jobul e în Cluj-Napoca, hibrid. Tu locuiești în Iași și nu vrei să te muți.')
    expect(seniorityLine(seniorityGap({ years_required: 4 }, 2))).toBe('Cere cel puțin 4 ani de experiență. Tu ai cam 2 ani.')
    expect(seniorityLine(seniorityGap({ level: 'senior' }, 2))).toBe('Rol senior: de obicei cel puțin 5 ani de experiență. Tu ai cam 2 ani.')
    expect(matchNotes({ seniority: null, role: null, read: 2, unread: 21, rough: true }))
      .toEqual(['Am putut verifica doar 2 din 23 de cerințe ale anunțului, deci e o estimare aproximativă.'])
    expect(matchNotes({ seniority: null, role: null, read: 1, unread: 0, rough: true })).toEqual(['Am citit doar 1 cerință din anunț, deci e o estimare aproximativă.'])
    expect(matchBasis({ read: 4, unread: 5 })).toBe('Calculat pe 4 din 9 cerințe ale anunțului.')
    expect(matchNotes({ seniority: null, over: 'junior', role: null, near: { job: ['Sysadmin'], person: ['DevOps'] }, hard: ['German'], place: '', read: 9, unread: 0, rough: false })).toEqual([
      'Rol junior: ai mai multă experiență decât cere de obicei.', 'Rol de Administrare sisteme, apropiat de experiența ta în DevOps.',
      'Cere German, care lipsește din profilul tău, deci potrivirea rămâne la cel mult 40%.',
    ])
    expect(placeOf(catalogJob(0))).toBe('Iași, la birou')
    expect(placeOf({ city: '', work_mode: '' })).toBe('Locație nespecificată')
    expect(tagline(catalogJob(0))).toBe('DevOps, Date · Senior')
    expect(lookFor({ must_have: ['Linux'], nice_to_have: ['AWS'] })).toEqual(['Experiență cu Linux.', 'AWS e un avantaj.'])
    expect(marketNote(sampleProfile({ work_modes: ['hybrid', 'onsite'] }))).toBe('Din profilul tău: Iași, Romania · hibrid sau la birou · fără relocare.')
    expect(marketNote(sampleProfile({ city: '', work_modes: [], open_to_relocation: true }))).toBe('Din profilul tău: Romania · cu relocare.')
  })

  it('says when and where a job was posted in Romanian', () => {
    setLocale('ro')
    const now = new Date('2026-11-26T12:00:00Z')
    expect(['2026-11-26T08:00:00Z', '2026-11-25T08:00:00Z', '2026-11-23T08:00:00Z', '2026-11-05T08:00:00Z', '2026-09-01T08:00:00Z'].map(at => postedAgo(at, now)))
      .toEqual(['azi', 'ieri', 'acum 3 zile', 'acum 21 de zile', '1 sept.'])
    const imported = catalogJob(1, { source: 'import', origin: 'greenhouse', url: 'https://job-boards.eu.greenhouse.io/x/jobs/1', posted_at: '2026-11-25T09:00:00Z' })
    expect(sourceLine(imported, now)).toBe('de pe Greenhouse · publicat ieri')
    expect(sourceLine(catalogJob(0))).toBe('de pe www.linkedin.com')
    expect(sourceLine(catalogJob(1))).toBe('Anunț de exemplu, nu unul real')
    expect(sourceLine(catalogJob(1, { sample: false }))).toBe('Din catalog')
    expect(sourceLine(catalogJob(1, { source: 'link', added_by_me: true }))).toBe('Adăugat de tine · dintr-un link')
    expect(sourceLine(catalogJob(1, { source: 'text', added_by_me: true }))).toBe('Adăugat de tine · din text lipit')
    expect(levelLabel('lead')).toBe('Lead')
  })
})
