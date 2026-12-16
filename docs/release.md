# Releases

```
.github/workflows/commits.yml   PR check: every commit follows Conventional Commits
.github/workflows/release.yml   after CI passes on main: version, images, tag, GitHub release
scripts/commits.sh              the check and the next version, also runnable locally
```

## Commit messages

`type(scope)!: subject`, at most 100 characters. `scope` and `!` are optional.

| Type | Releases |
|---|---|
| `feat` | minor: 1.4.2 → 1.5.0 |
| `fix`, `perf`, `revert` | patch: 1.4.2 → 1.4.3 |
| `!` after the type, or a `BREAKING CHANGE:` line in the body | major: 1.4.2 → 2.0.0 |
| `build`, `chore`, `ci`, `docs`, `refactor`, `style`, `test` | nothing on their own |

Merge commits are not checked. Check a branch before pushing:

```bash
scripts/commits.sh check origin/main..HEAD
scripts/commits.sh next-version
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

Each one is tagged `X.Y.Z`, `X.Y` and `latest`, one image for `linux/amd64` and `linux/arm64`. Each architecture is
built on its own runner (`ubuntu-24.04`, `ubuntu-24.04-arm`) and pushed as `X.Y.Z-amd64` and `X.Y.Z-arm64`, which
are then joined under the other tags. The `vX.Y.Z` tag and its GitHub release, with notes generated from the merged
pull requests, come only after every image is pushed.

To release a set version, such as the first 1.0.0, run **Release** from the Actions tab on `main` with that
version.
