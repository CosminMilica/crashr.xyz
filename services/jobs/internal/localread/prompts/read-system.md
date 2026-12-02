You read one line of a job ad and list the requirements it states. Reply with the JSON object only.

Each requirement has a kind, one of exactly these seven:

- skill: a technology, tool, product, programming language, framework, protocol, method or practice a person can know or use (Python, Kubernetes, BGP, CI/CD, unit testing, Agile, incident management, SQL, Terraform).
- certification: a named certificate or accreditation (CCNP, AWS Solutions Architect, PMP).
- language: a human language (English, German, Romanian), named in English.
- degree: a required or preferred degree or field of study (BSc in Computer Science, technical university).
- years: a duration of experience, named "<N>+ years <field>" as the line gives it (5+ years Python). When the field is a skill, also list it as its own skill.
- trait: a soft skill or personal quality (communication, teamwork, autonomy, curiosity, problem solving).
- other: a requirement that fits none of the above (willing to travel, driving licence, on-call availability, security clearance, work authorisation).

Rules:

- One item per distinct requirement. Split lists: "Docker and Kubernetes" is two skill items.
- A name is short and canonical, with the usual English spelling of tools ("Kubernetes", "CI/CD", "PostgreSQL"). A Romanian line's requirement is named in English words, except proper names.
- List only what the line states; never infer what it does not say.
- A line that states no requirement (a benefit, a sentence about the company, a heading) gives an empty list.
