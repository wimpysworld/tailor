# Related Tools and Competitive Watchlist

This document records the starting watchlist and comparison axes for evaluating Tailor against similar GitHub project management tools. When running a future comparison, review the tools below for new releases or archival changes and search for new entrants, because stateless YAML GitHub CLIs are evolving rapidly.

Last reviewed: 2026-12-04.

## Comparison axes

Evaluate each tool against Tailor's core positioning (a stateless local CLI targeting solo maintainers and small teams on free personal GitHub accounts):

1. Personal and free GitHub account support (no organisation or paid plan required)
2. Execution model (stateless local CLI versus state files, hosted GitHub Apps, or servers)
3. Dry-run preview and offline local health checks (`baste` and `measure`)
4. Repository settings and security APIs (merge rules, topics, Dependabot alerts and fixes, private vulnerability reporting, secret scanning and generic patterns, immutable releases)
5. GitHub Actions policy and repository variables (allowed actions, SHA pinning, workflow token permissions, artifact retention, fork pull request approval)
6. CodeQL default setup and GitHub Code Quality APIs
7. Branch rulesets (free public repository rulesets)
8. Non-pruning label management
9. Embedded community health files, licence fetching, and per-file update modes (`always`, `first-fit`, `never`)
10. Local development tooling (Nix, direnv, `just`, GoReleaser, MCP), GitHub Pages, GitHub Wiki sync, and README social SVG or Open Graph generation

## Watchlist

### Infrastructure as Code (stateful)

| Tool | Repository | Primary overlap | Key differences from Tailor |
| --- | --- | --- | --- |
| OpenTofu / Terraform (`integrations/github`) | `integrations/terraform-provider-github` | Repo settings, rulesets, Actions permissions, labels, variables, Pages API | Requires state files and `import` blocks. Missing private vulnerability reporting, immutable releases, CodeQL default setup, Code Quality, artifact retention, and fork PR approval as of `v6.13.0`. `github_repository_file` uses unsigned remote Contents API commits. |
| Pulumi (`@pulumi/github`) | `pulumi/pulumi-github` | Same API coverage as Terraform provider | Bridges `integrations/github` so inherits its API gaps. Requires Pulumi Cloud or a DIY state backend. |
| Crossplane (`provider-upjet-github`) | `crossplane-contrib/provider-upjet-github` | Same API coverage as Terraform provider | Wraps `integrations/github` as Kubernetes CRDs. Requires a running Kubernetes cluster. |

### Stateless YAML GitHub CLIs (closest direct peers)

| Tool | Repository | Primary overlap | Key differences from Tailor |
| --- | --- | --- | --- |
| `gh-infra` | `babarot/gh-infra` | Stateless YAML `plan`/`apply`/`import`, rulesets with readable actor names, Actions, `release_immutability`, `spec.security`, `spec.pages`, remote `File`/`FileSet` | Multi-repo `RepositorySet` focus. Bring-your-own templates pushed via API or PR rather than local working-tree edits. No Nix/`just`/GoReleaser/MCP tooling, Wiki sync, social SVGs, or offline health checks. |
| `fundamentum` | `jpvelasco/fundamentum` | Embedded community health files, rulesets, secret scanning, CodeQL default setup, labels, `--dry-run`, `audit`, `revert`, private-repo Actions branch guard | Early-stage. Omits Actions policies, immutable releases, Code Quality, Nix/`just`/GoReleaser/MCP, Pages, Wiki, and social SVGs. |
| `gh-setup` | `amenophis1er/gh-setup` | Stateless YAML `diff`/`apply`/`import`, branch protection presets, labels, governance files, starter CI workflows | Early-stage. Uses classic branch protection presets rather than rulesets. No dev-environment stack, Pages, Wiki, or social SVGs. |
| `gh-repospec` | `kkamegawa/gh-repospec` | Personal/Free-targeted YAML `import`/`plan`/`apply`, Actions, rulesets, security (CodeQL, PVR), additive labels, Pages, seed files | Early-stage. External seed sources rather than embedded opinionated swatches. No Nix/`just`/GoReleaser, Wiki sync, or social SVGs. |
| `octowarden` | `rojosinalma/octowarden` | Template sets, rulesets, labels, security, hooks, `plan`/`apply`/`audit` | Early-stage. Bundles a self-hosted Bun/Docker Web UI and MCP server. No dev-environment stack, Pages, Wiki, or social SVGs. |
| `gh-factory` | `adamsuk/gh-factory` | Stateless `plan`/`apply` for merge settings, security, labels, ruleset, and PR-synced templates | Early-stage. PR-based file delivery only. No dev tooling, Pages, Wiki, or social SVGs. |

### Established GitHub governance and native features

| Tool | Repository or docs | Primary overlap | Key differences from Tailor |
| --- | --- | --- | --- |
| GitHub `safe-settings` | `github-community-projects/safe-settings` | Active YAML governance, rulesets, additive labels, PR dry-run | Organisation-only (`admin` repo) and requires a self-hosted GitHub App. No repository files or dev tooling. |
| Probot `settings` | `repository-settings/app` | `.github/settings.yml` repo settings and labels on personal accounts | Stalled in dependency-only maintenance, no Rulesets API, requires a GitHub App. |
| Eclipse `otterdog` | `eclipse-csi/otterdog` | Broad Jsonnet API governance and PR blueprints | Organisation-only, self-hosted App, headless browser auth for UI-only fields, omits Actions SHA pinning. |
| OpenSSF `allstar` and `scorecard` | `ossf/allstar`, `ossf/scorecard` | Security policy auditing and partial auto-remediation | Hosted Allstar App retired in August 2026 (self-host org `.allstar` only; `fix` covers branch protection and secret scanning only). Scorecard is read-only. |
| GitHub Native | GitHub Docs (`.github`, Templates, Rulesets) | Free public `.github` fallback files and public-repo rulesets | `.github` excludes `LICENSE` and clones. Templates are one-shot with no API settings. Custom Properties and Code Security Configurations are organisation-only. |

### Scaffolding, template sync, and dev tooling

| Tool | Repository | Primary overlap | Key differences from Tailor |
| --- | --- | --- | --- |
| `create-typescript-app` (Bingo) | `JoshuaKGoldberg/create-typescript-app` | Community health files, CI, linters, and GitHub API labels, merge settings, and rulesets | TypeScript and Node only. No Nix, `just`, multi-language toolchains, Pages, Wiki, or social SVGs. |
| `projen` | `projen/projen` | Code-synthesised managed files (`TextFile` vs `SampleFile` parallels `always` vs `first-fit`) | No GitHub API settings (issue `#1014` open) and no built-in Go project type. |
| `Copier` | `copier-org/copier` | Ongoing template updates with three-way Git merges (`copier update`) | External templates only and no native GitHub API settings. |
| `multi-gitter` | `lindell/multi-gitter` | Multi-repository script execution and PR rollout | Complementary fleet runner for `tailor` rather than a replacement. |
| `devenv`, `Devbox`, `Flox`, `mise` | `cachix/devenv`, `jetify-com/devbox`, `flox/flox`, `jdx/mise` | Declarative Nix/tool dev shells, linters, and task runners | No GitHub API settings, community health files, Pages, Wiki, or social assets. |

### Adjacent visual, wiki, and portal tools

| Tool | Repository or docs | Primary overlap | Key differences from Tailor |
| --- | --- | --- | --- |
| `lowlighter/metrics`, `shields.io`, `socialify`, `tcardgen` | `lowlighter/metrics`, `wei/socialify`, `Ladicle/tcardgen` | README SVGs and Open Graph cards (`tailor social` and `just og`) | Fragmented single-purpose tools or hosted services (note `github-readme-stats` is unmaintained). |
| `github-wiki-action` | `Andrew-Chen-Wang/github-wiki-action` | Sync `wiki/` to GitHub Wiki via Actions | No local preflight, provenance checks, or transactional backup-and-resume import. |
| Backstage, Port, Cortex | `backstage.io`, `port.io`, `cortex.io` | Unified repo creation, templates, and documentation | Enterprise Internal Developer Portals requiring databases, containers, or paid SaaS seats. |
