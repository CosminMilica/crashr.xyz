# Releases

```
.github/workflows/ci.yml   the arix pipeline (https://github.com/CosminMilica/arix): checks, tenant isolation,
                           and on main the version, images, tag and GitHub release
arix.yaml                  its configuration
```

## Commit messages

`type(scope)!: subject`, at most 100 characters. `scope` and `!` are optional.

| Type | Releases |
|---|---|
| `feat` | minor: 1.4.2 → 1.5.0 |
| `fix`, `perf`, `revert` | patch: 1.4.2 → 1.4.3 |
| `!` after the type, or a `BREAKING CHANGE:` line in the body | major: 1.4.2 → 2.0.0 |
| `build`, `chore`, `ci`, `docs`, `refactor`, `style`, `test` | nothing on their own |

arix's `commits` job checks the pull request's title and every commit; merge commits are not checked. Check a
branch before pushing with the arix CLI:

```bash
arix commits check origin/main..HEAD
arix commits next-version
```

## What a release publishes

The highest bump among the commits since the last `vX.Y.Z` tag sets the next version; with no tag yet it starts
from 0.0.0. Every image gets that version, so one release is one tested set of images:

| Image | Built from |
|---|---|
| `ghcr.io/cosminmilica/crashr-profile` | `services/profile` |
| `ghcr.io/cosminmilica/crashr-jobs` | `services/jobs` |
| `ghcr.io/cosminmilica/crashr-applications` | `services/applications` |
| `ghcr.io/cosminmilica/crashr-cv` | `services/cv` |
| `ghcr.io/cosminmilica/crashr-agents` | `services/agents` |
| `ghcr.io/cosminmilica/crashr-frontend` | `apps/frontend` |

Images are built only when a run releases, after every check and tenant isolation job of that run passed. Each
architecture is built on its own runner (`ubuntu-latest`, `ubuntu-24.04-arm`) and pushed by digest; the two are
merged into one image for `linux/amd64` and `linux/arm64`. trivy fails it on any fixable HIGH or CRITICAL
vulnerability (`.trivyignore` lists the accepted ones, each with a reason and an expiry); it is then signed with
cosign, with an SBOM per platform and build provenance, and only then tagged `X.Y.Z`, `X.Y` and `latest`. The
`vX.Y.Z` tag and its GitHub release, with notes generated from the merged pull requests and a signed
`checksums.txt` of the SBOMs, come only after every image is published.

To release a set version, such as the first 1.0.0, run **CI** from the Actions tab on `main` with that version.
