# Job sources

Status: research, 2026-11-25. Endpoints marked "to verify" come from third-party descriptions, not the vendor's docs.

Where the `jobs` service can get real jobs, and on what terms. "Full text" means the full ad, which matching and
Prepare CV need; a snippet is not enough.

## 1. Company job boards (ATS public APIs): the main source

One call per company, no key, full text. We keep a list of companies hiring in Romania or remote in the EU.

| Platform | Endpoint | Full text | Notes |
| --- | --- | --- | --- |
| Greenhouse | `boards-api.greenhouse.io/v1/boards/{token}/jobs?content=true` | yes | official, public |
| Lever | `api.lever.co/v0/postings/{site}?mode=json` | yes | official, public; about 1 request/s |
| Ashby | `api.ashbyhq.com/posting-api/job-board/{board}` | yes | official, public; `includeCompensation=true` for salary |
| SmartRecruiters | `api.smartrecruiters.com/v1/companies/{id}/postings` | per job | the list has no description; one more call per job. Common with large employers in Romania |
| BambooHR | `{company}.bamboohr.com/careers/list` | per job | the JSON its careers page loads (not a documented API); the list has city and state, `/careers/{id}/detail` the description and country. Used by smaller companies |
| Workable | `apply.workable.com/api/v1/widget/accounts/{slug}?details=true` | yes | the public widget endpoint, descriptions included |
| Recruitee | `{slug}.recruitee.com/api/offers/` | yes | keyless, every published offer with its description and requirements; used by Romanian banks and shared-service centres |
| Personio | `{company}.jobs.personio.de/xml?language=en` | yes | official XML feed; mostly DACH companies |
| Teamtailor | career site feed | to verify | used by Romanian companies (it publishes to eJobs) |
| Any career page | schema.org `JobPosting` in the page (and its sitemap) | yes | the link reader we already build |

## 2. Aggregators with an API

| Source | Access | Full text | Notes |
| --- | --- | --- | --- |
| Jooble | key, by form on `jooble.org/api/about` | snippet | has a Romanian site; coverage to confirm with the key |
| Careerjet | affiliate ID (`careerjet.com/partners`) | snippet | every call needs the end user's IP and user agent, so live search only, no background import |
| Adzuna | key | snippet | Romania not confirmed in its country list |
| Arbeitnow | none | yes | free; mostly Germany and remote Europe |

For a snippet-only source, we open the job's own page with the link reader to get the full text.

## 3. Remote-job boards

| Source | Access | Use |
| --- | --- | --- |
| Remote OK | public API, 24 h delay | yes, with attribution and a link to the original |
| Jobicy | public API, up to 200 per call | yes, with a link to the original |
| We Work Remotely | RSS | yes, after checking its terms |
| Hacker News "Who is hiring" | Algolia API | yes; free text, mostly remote and US |
| Remotive | public API | no: its terms forbid passing jobs to other services, about 4 calls a day |
| Himalayas | public API | no: its terms forbid aggregation and commercial reuse |

## 4. Romanian job boards: link or paste only

| Source | Why not imported |
| --- | --- |
| eJobs.ro | no public API (partner tokens are for posting jobs); terms 7.2 and 7.5 forbid storing its content and collecting it by bots without written permission (contact@ejobs.ro); its `rss-listings.xml` has titles only |
| BestJobs, Hipo.ro, OLX Locuri de muncă | no public API or feed found |
| LinkedIn | no public API; job pages need a login |

People bring these jobs in with **Add a job** (link or text).

## 4b. ANOFM: imported (checked 2026-11-28)

ANOFM, the national employment agency, publishes the vacancies employers register with it on mediere.anofm.ro: about
9,400 offers in Romania, 315 in Iași, mostly small companies with no job board of their own. Its public search reads an
undocumented JSON endpoint and each offer has a server-rendered page with its responsibilities; robots.txt is absent,
and the data is public-sector information (reuse under Legea 179/2022; jobs.ro republishes it too). The importer reads
Iași, Bucharest, Cluj, Timiș and Brașov (`platform: anofm`), keeps the offers in the domains, and leaves the contact
details on ANOFM's page. Still to do: ask ANOFM to confirm the reuse and whether a documented export exists.

Also checked: Hipo's RSS feeds answer empty; Jooble's API (a key per country, 100 calls a day) gives snippets only;
Adzuna has no Romania; Careerjet's terms forbid building a job database; data.gov.ro has no vacancy lists.

## 4c. posturi.gov.ro: imported (list reader rebuilt and public-sector rules added 2026-11-29)

posturi.gov.ro, the Government's portal of public-sector vacancies, has about 3,300 posts. It has no feed, sitemap or
open REST API, so the importer reads its HTML list by county (`platform: posturi-gov`, every county in `boards.yaml`)
and by windows of posting days: jobs of the same day come back in a random order, so plain paging repeats and skips
them. A window of 12 jobs or fewer is one page, a larger one is halved by date, and a single day still larger is paged
again until its cards reach the total the page shows. A county's first run reads the last 45 days, later runs today and
yesterday, one or two list requests per county. A job's id is the WordPress post id in its page's JSON-LD; it closes when its last
day to apply passes (from the announcement, else `validThrough`) or its card shows it cancelled or suspended, never
because a list missed it. Requests go one at a time about 3 s apart and stop for the run after two failures or a
Retry-After: the site blocked a faster reader once. See [plans/2026-11-29-gov-jobs.md](plans/2026-11-29-gov-jobs.md).

Public-sector titles name a function and a grade ("consilier, grad IA"), so they have their own rules (2026-11-29):
titles are cleaned and split into posts, the department is read from the title ("… – Compartiment Financiar-Contabil")
and shown in the job's title, the grade gives the level, and procurement is in none of the domains. A generic office
title without a department is a maybe: the importer reads the `.docx` announcement its page attaches (else the page's
text) and keeps the job when the department on a line about the post, or failing one the studies asked, is in the
domains; whole-text keyword counts never decide, since almost every announcement names human resources and the
fiscal-budget law. On the 2026-11-29 crawl (2,030 open jobs) the title rules keep 168, none of the 9 wrong ones the
title-only rules kept, and leave 75 maybes (about 4% of jobs, a few a day): each costs two requests, its page and its
`.docx`, once while it is listed; a maybe left out is remembered for 7 days, in memory, so a restart reads it again.
Every kept job's `.docx` is read as well, and its requirements come from the longer of the announcement and the page.

## 4d. Poșta Română and BNR: imported (checked 2026-11-29)

Two public employers that don't post on posturi.gov.ro, one board each, the institution as employer:

| Platform | How it reads | 2026-11-29 | Closes when |
| --- | --- | --- | --- |
| `posta-romana` | the WordPress REST list of recrutare.posta-romana.ro, 100 a page to `X-WP-Total`, every ad included | 160 listed, 10 kept (DBA, data analysts, software engineers, economist) | it leaves the list, or its ad's "nu mai târziu de data de …" passes |
| `bnr` | the HTML block bnr.ro's vacancies page loads (`POST /blocks`), then a kept job's page and its block | 13 listed, all past their last day; 5 of them in the domains (statistics, audit, macro modelling, HR, financial stability) | its last day to apply passes, or it leaves the list |

Both lists are complete in one or two requests, so, unlike posturi.gov.ro, a job missing from them closes. Poșta
Română's REST answer has no expiry date, and its office posts state none; BNR keeps a job listed after its last day,
so the deadline closes it first. Titles: Poșta Română names jobs like a company ("Software engineer la …") and goes
through the usual title rules; BNR names a function and its directorate and service ("Referent de specialitate la
Direcția audit intern, Serviciul Audit general 1") and goes through the public-sector rules. Requests to both go about
3 s apart and stop for the run after two failures, like posturi.gov.ro.

## 4e. Banks: imported (checked 2026-11-29, again 2026-12-11)

The banks in BNR's register whose careers sites can be read. ING (Workday) and Deutsche Bank (Workday) were already
imported, tbi bank through Recruitee; Citi and Trade Republic have boards with no Romanian jobs today.

| Bank | Platform | 2026-11-29 |
| --- | --- | --- |
| BRD, SG GSC, SG EBS | `sitemap`, `careers.societegenerale.com/en/job-offers/`: 617 jobs worldwide, a JobPosting JSON-LD on each page | 83 in Romania, 66 with titles in the domains |
| BCR | `sitemap`, `erstegroup-careers.com/bcr/job/` (SAP SuccessFactors, microdata): 49 links, 28 jobs | 28 in Romania, 9 in the domains |
| ING Bank, ING Hubs | `workday`, `ing.wd3.myworkdayjobs.com/ICSGBLCOR` | 69 in Romania, 45 in the domains |
| Citi | `workday`, `citi.wd5.myworkdayjobs.com/2` | none in Romania |
| Trade Republic | `greenhouse`, `traderepublicbank` | none in Romania |
| UniCredit Bank | `avature`, `careers.unicredit.eu/en_GB/jobsuche`: the search for "Romania", 15 a page, each kept job's page read | 82 to 97 in Romania (the search moved between runs), 75 in the domains |
| CEC Bank | `mingle`, `cec`: one API call, every ad included | 27, 12 in the domains |
| Banca Transilvania | `banca-transilvania`: one API call, every ad included | 25, 12 in the domains |
| BNP Paribas | `sitemap`, `www.romania.bnpparibas.com/en/jobs/`: its pages have no JobPosting, the place is a short line near the top | 27, 16 in the domains |
| Libra Internet Bank | `libra`: one HTML page of cards, each kept job's page read | 38, 24 in the domains |
| Raiffeisen Bank | `raiffeisen`: `cariere.raiffeisen.ro/jobs/load`, 20 a page, every ad included (2026-12-11) | 53, 46 in the domains |
| Patria Bank | `patria`: one HTML page, each kept job's page read (2026-12-11) | 3, all in the domains |
| ProCredit Bank | `procredit`: the "Anunțuri active" page, each kept job's page read (2026-12-11) | 1, in the domains |

A sitemap board reads every job's page once while it is listed, since the sitemap names no place: Société Générale's
first list after a start takes about 3 minutes, later ones only the new pages. BNP Paribas's WordPress API lists only
with a query string, which its robots.txt disallows, so its sitemap is read instead.

Every bank is read, robots.txt or not (decided 2026-12-11): Raiffeisen's careers site disallows every path, and is
read slowly (about 3 s apart, stopped for the run after two failures). Patria's server breaks compressed answers
(Transfer-Encoding sent twice), so its pages are asked for uncompressed.

BNR's register of 2026-11-27 lists 17 banks, BCR Banca pentru Locuințe, Creditcoop and 30 cooperative banks, and 11
EU branches. OTP (into Banca Transilvania, 2025), Alpha Bank (into UniCredit, 2025), First Bank (into Intesa, 2025),
Crédit Agricole (Vista, 2022) and Banca Românească (Exim, 2022) are gone; Credit Europe Bank is now Nexent Bank, a
branch. Not read on 2026-12-11:

| Bank | Why |
| --- | --- |
| Intesa Sanpaolo | 11 jobs, 10 in the domains, but each ad is a PDF only (the list names title and town); the importer reads no PDF yet |
| Exim, Garanti BBVA, Techventures | careers pages ask for a CV by email or point to LinkedIn |
| Salt, BRCI, Credex Bank, Creditcoop and the cooperative banks | no careers list; a CV email at most |
| Vista | no careers page; 1 job on BestJobs, whose terms are not checked |
| Revolut | Cloudflare challenge (403) on its careers pages and sitemap |
| PKO Bank Polski | 1 Romanian job on its SuccessFactors site, its title and ad in Polish |
| Bank of China | one 2024 notice |
| Banorient, Nexent Bank, BNP Paribas Personal Finance | no site, a Dutch-only site, or Akamai 403; some Personal Finance jobs come through BNP Paribas |

## 4f. Dedeman and Digi: imported (checked 2026-11-30)

Two large Romanian employers on their own sites, neither on a platform with a public API:

| Platform | How it reads | 2026-11-30 | Closes when |
| --- | --- | --- | --- |
| `dedeman` | the list recrutare.dedeman.ro's app loads: one `POST /api/sinapsi/jobs`, every job with its ad and publish date; a job no longer taking applicants is left out | 36 listed, all in the stores (sales, security, goods reception, a driver), none kept today; head-office jobs (accounting, IT for DedeTech) are | it leaves the list |
| `digi` | digi.ro's careers search (`POST /cariere/search-xhr`), which needs a county and an industry: the 42 counties for IT, finance and marketing, HR and legal, and engineering, 168 requests a run, each job kept once by id with every county it answers in | IT in Bucharest empty; customer service in Bucharest 2 jobs (left out as a domain) | it leaves every county's answer |

Neither site has a `robots.txt` that forbids it (Dedeman's pages say `index, follow`). Requests go about 3 s apart and
stop for the run after two failures, like posturi.gov.ro: Digi's 168 take about 8.5 minutes a run, every 6 hours.
Digi's ads carry no date, and its sales, media, logistics, customer service and field industries are not read.

## 4g. More IT employers in Romania (checked 2026-11-30)

About 200 employers were checked across IT services, big tech, telecom and automotive R&D, large Romanian companies,
gaming, fintech and regional software firms. 38 boards were added, each read once with the importer's own reader;
counts are that day's jobs in Romania, then the ones a domain keeps, then IT.

| Added | Platform | Romania / kept / IT |
| --- | --- | --- |
| Tether, Yopeso | Recruitee | 15/15/15 (remote), 1/1/1 |
| Atos, BMW TechWorks Romania, Schaeffler, METRO.digital, OMV Petrom, Rompetrol | sitemap | 27/11/11, 13/11/10, 38/9/9, 13/6/6, 39/15/5, 34/4/2 |
| Nagarro, Medicover, Brainient, Gameloft, Sopra Steria, Assist Software, Delivery Hero, Evolution | SmartRecruiters | 14/9/8, 4/4/4, 4/3/3, 4/1/1, then HR and finance or none today |
| Cisco, Procter & Gamble, Zentiva, Analog Devices, HP Inc, DXC, Microchip | Workday | 7/5/5, 23/3/3, 25/5/2, 2/2/2, then none today |
| Partyhat, Voodoo, Trading 212, Cyberhaven, Paymentology, Hostinger | Ashby | 14/4/4, 4/3/3, 3/3/3, 2/2/2, 5/1/1, 1/0/0 |
| Paradine, Ding | BambooHR | 1/1/1, 0 |
| MetaWealth, PayU | Lever | 2/2/1, 1/0/0 |
| Wolt, Verifone, Braze, Ebury | Greenhouse | HR, risk and finance, few in Romania |
| Selgros | mingle | 27/1/0 |

Found but not added yet:

| What it needs | Employers, Romanian IT jobs (approximate) |
| --- | --- |
| Sitemap reader: keep only a board's Romanian links before reading (sitemaps over the 1,000-read cap) | NTT DATA ~100, Allianz ~20, Wipro ~8 |
| Eightfold sitemap (`/careers/sitemap.xml?domain=<domain>`, JobPosting pages) | Vodafone/VOIS ~35, Plexus ~11, Ericsson ~7, Infineon, Qualcomm |
| Own sites with JSON | EPAM ~105 (`careers.epam.com`), Capgemini ~85 (`cg-job-search-microservices.azurewebsites.net/api/job-search?country_code=ro-en`), Luxoft ~70, IBM ~27, Amazon ~20 (`amazon.jobs/en/search.json?normalized_country_code[]=ROU`), Veridion ~9 |
| Avature variants: country missing from the result list (Harman, EA), or paged by `folderOffset` (Siemens, Siemens Energy) | Siemens Energy ~35, Harman ~13, Siemens ~12, EA ~12 |
| Workday host without `wdN` | NXP ~24 (`nxp.myworkdayjobs.com/careers`) |
| Oracle Recruiting Cloud REST | Oracle ~14, Vertiv ~14, Emerson ~9, Honeywell ~4, Dell 3 |
| Phenom (`orange.jobs` widget search) | Orange Romania and Orange Services ~20 |
| Teamtailor `jobs.rss`, Personio `/xml` | EveryMatrix 6, meteocontrol 9, Signicat 2, Autoliv 3 |
| Sitemap index with relative links | Kaufland, Lidl (head-office jobs only, no IT today) |
| Workable: slugs to check once `apply.workable.com` stops answering 429 to the host | Mindera ~35, Garmin Cluj ~18, Runware 4, Logifuture 4, and about 10 smaller; Workable's search (`jobs.workable.com/api/v1/jobs?location=Romania`) lists 664 Romanian jobs from about 170 employers, terms to check |

Left out: Dräxlmaier (its "backend" jobs are production areas, read as IT), Agricover (no JobPosting), Mega Image,
Cargus, Ursus (no domain jobs). Not reachable without a browser or blocked: Cognizant, Stefanini, Cegeka, Sii, Ness,
Superbet, Kaizen Gaming, Revolut, Altex, Flanco, Profi, Sameday, Dr. Max, E.ON (Cloudflare), Coca-Cola HBC (Akamai),
Regina Maria (robots.txt). The state companies (Hidroelectrica, Romgaz, Transgaz, Transelectrica, Electrica, CFR,
Metrorex, Tarom) publish PDF notices only.

## 5. Not now

| Source | Why |
| --- | --- |
| EURES | data exchange for EURES members and partners, not a public API; portal terms are personal use |
| Google for Jobs via SerpAPI, paid job datasets (TheirStack, Coresignal and similar) | paid; consider once the free sources are not enough |

## Plan

See [plans/2026-11-26-find-jobs.md](plans/2026-11-26-find-jobs.md).

## Insurance and HR employers (checked 2026-11-28)

Most Romanian insurers do not use a platform the importer reads; HR jobs sit mostly in Bucharest and Cluj shared-service
centres on Workday.

| Added | Platform | Why |
| --- | --- | --- |
| NN, Hellas Direct | Workday, Workable | underwriting, claims, bancassurance |
| Mondelez, Broadridge, Airbus, MKS Instruments, Samsung, Abbott, Mars | Workday | recruitment, payroll, rewards, HR business partners |

Out of reach for now: SuccessFactors (Allianz, Groupama, Swiss Re, ERGO, Capgemini), Oracle HCM (Chubb, Crawford),
iCIMS (Aon, Gallagher), Avature (MetLife), Yello (WTW), Phenom (Conduent), and the insurers that post only on their own
site or job portals (Signal Iduna, Grawe, Euroins). Generali, Omniasig, Asirom, VIG and Uniqa's group services have
since been found on mingle.ro (added 2026-12-03).

## Finance employers (checked 2026-11-28)

Added on platforms the importer reads: PwC Romania, Michelin, Iron Mountain, Goodyear, Concentrix, AspenTech, Finastra,
Hitachi, Renault (Workday) and Envipco (Recruitee). Most Romanian banks, insurers and accounting firms are elsewhere:

| Platform | Employers, Romanian finance jobs |
| --- | --- |
| SuccessFactors career sites (sitemap + microdata) | EY 19, BCR 9, Capgemini 5, Groupama 4, Foundever, Tenaris, Lidl |
| Avature (RSS feed + JSON-LD pages) | UniCredit Bank 60, across the country, Iași included |
| Oracle Recruiting Cloud (public REST) | Oracle 9, Honeywell 8, Emerson 5 |
| Phenom | Allianz group 19 |
| TalentLyft | KPMG 15, Forvis Mazars 5 |
| Own sites | Banca Transilvania 7, Libra Bank 14, Signal Iduna 7, Netopia 5 |

A SuccessFactors or Avature reader would bring the largest banking and insurance pools.

## More employers (checked 2026-12-03)

Three research passes (tech, finance and shared-service centres, Romanian startups) found about 110 candidates; each was
listed with the importer's own readers and kept when the import would keep at least one Romanian job in the domains.
83 boards were added: 17 on mingle (insurers Generali, Omniasig, Asirom, VIG; Crowe, Accace; mindit.io, Piaxo, UNIQA
Group Services, Sanador and others), 24 on SmartRecruiters (Eurofins, Inetum, WNS, SAP IT Business Systeme, LEONI and
others), 4 Greenhouse, 2 Ashby, 7 Lever, 4 career-site sitemaps (BearingPoint and EveryMatrix on Teamtailor, BAT, JTI),
22 Workable and 3 Workday. The Workable and Workday boards were checked through those platforms' public search
endpoints, not the importer's readers, because both rate-limited the checks (429) that day.

Useful for finding more:

- Workable lists every Romanian job across accounts at `jobs.workable.com/api/v1/jobs?location=Romania` (paged with
  `pageToken`); the account slug is not in the answer, so it is found by searching for `apply.workable.com <company>`.
- SmartRecruiters searches across companies at `jobs.smartrecruiters.com/sr-jobs/search?keyword=<city>&limit=100`;
  filter on `location.country == "ro"`.
- Guessing Workable slugs gets the IP rate-limited for about 40 minutes; Workday answers 429, then a captcha, after a burst.

Left out: no job in the domains now (Caroli Foods, Heimdal Security, Octus, IDnow, OKX, Zowie, Systematic), a
sitemap that timed out (Tenneco), and Romanian startups with no Romanian opening today (Tremend, Superbet, Kinderpedia,
Questo, Frisbo, LASTING on mingle): worth checking again.

Not readable yet, by platform: NXP (Workday on a host without `wdN`, 27 Romanian jobs: a small change to the Workday
reader), Engie, EY, Vodafone/VOIS and Worldline (SuccessFactors), SCOR, Garrett Motion, Emerson and onsemi (Oracle
Recruiting Cloud), Booking Holdings, Mambu, Aon and Teleperformance (iCIMS), Honeywell, Signify and Conduent (Phenom),
KPMG and Forvis Mazars (TalentLyft), Pragmatic Play (Jobvite), TotalEnergies Global Services (an Avature variant).
