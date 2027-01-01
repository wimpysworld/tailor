# Tailor Specification v0.3

## Overview

Tailor is a local terminal CLI for managing project templates across GitHub repositories. It provides bespoke fitting for new projects and alterations for existing projects. Running `tailor` with no arguments displays help.

## Prerequisites

Tailor requires a valid GitHub authentication token. This can be provided in two ways:

1. **Environment variable**: Set `GH_TOKEN` or `GITHUB_TOKEN`. This works without the `gh` binary installed.
2. **GitHub CLI**: Install and authenticate the [GitHub CLI](https://cli.github.com/) (`gh`). Run `gh auth login` to authenticate. The `gh` binary is also used as a fallback for keyring-based token access when no environment variable is set.

The `fit`, `alter`, `baste`, and `revert` commands require a valid authentication token: a token must exist and the effective host must accept it (`GET /user`). `fit` verifies the token at startup. `alter` and `baste` check token presence at startup and perform the `GET /user` verification after config parsing, before any write. If the token is missing or rejected, the command exits with an error before any local file change.

`alter --local-only` is an explicit exception: it refreshes selected existing owned files without authentication, repository discovery, or network access. Its scope and safety rules appear under `alter` below.

`measure` and `docket` are exempt from the authentication requirement. `measure` performs purely local file inspection and needs no network access or authentication. `docket` can report unauthenticated state without erroring - it displays the auth state rather than requiring it.

## Intended Workflow

### New project

`fit` creates the project directory and writes `.tailor.yml` with the full default swatch set in one command, with a `license: BlueOak-1.0.0` default. Use `--license=<id>` to select a different licence or `--license=none` to opt out. Change into `<path>`, then run `alter` to copy the swatch files and apply repository settings.

### Existing project

`measure` checks which community health files are present or missing - run it first to see what a project needs. If no `.tailor.yml` exists, run `tailor fit .` to create one (the directory already exists, so `fit` proceeds without error), or create `.tailor.yml` manually. Edit `.tailor.yml` directly to add or remove swatches or change alteration modes, then run `alter` to bring the project into sync with the current swatches. Re-run the CLI after upgrading Tailor to apply updated `always` swatches.

## Core Concepts

**Swatches**: Template files stored in `swatches/`. Most files are copied verbatim. `.github/FUNDING.yml` uses `{{GITHUB_USERNAME}}`. `SECURITY.md` uses `{{ADVISORY_URL}}`. `.github/ISSUE_TEMPLATE/config.yml` uses `{{SUPPORT_URL}}`. Go, Pages, and wiki support also render content from project settings.

**Swatch names**: Swatch references use the full source path relative to `swatches/`, including the file extension where one exists. Extensionless files are referenced as-is. For example, `swatches/.github/dependabot.yml` is referenced as `.github/dependabot.yml`. `swatches/SECURITY.md` is referenced as `SECURITY.md`. `swatches/justfile` is referenced as `justfile` without an extension.

**Swatch Mapping**: Each swatch has a defined source-to-destination mapping:

| Source | Destination |
|---|---|
| `.gitignore` | `.gitignore` |
| `.envrc` | `.envrc` |
| `SECURITY.md` | `SECURITY.md` |
| `CODE_OF_CONDUCT.md` | `CODE_OF_CONDUCT.md` |
| `CONTRIBUTING.md` | `CONTRIBUTING.md` |
| `SUPPORT.md` | `SUPPORT.md` |
| `flake.nix` | `flake.nix` |
| `justfile` | `justfile` |
| `.shellcheckrc` | `.shellcheckrc` |
| `.editorconfig` | `.editorconfig` |
| `.oxlintrc.json` | `.oxlintrc.json` |
| `.prettierrc.json` | `.prettierrc.json` |
| `.prettierignore` | `.prettierignore` |
| `.golangci.yml` | `.golangci.yml` |
| `.goreleaser.yaml` | `.goreleaser.yaml` |
| `.github/workflows/build-go.yml` | `.github/workflows/build-go.yml` |
| `.github/workflows/tailor-vendor-hash.yml` | `.github/workflows/tailor-vendor-hash.yml` |
| `Dockerfile` | `Dockerfile` |
| `cubic.yaml` | `cubic.yaml` |
| `.github/FUNDING.yml` | `.github/FUNDING.yml` |
| `.github/dependabot.yml` | `.github/dependabot.yml` |
| `.github/ISSUE_TEMPLATE/bug_report.yml` | `.github/ISSUE_TEMPLATE/bug_report.yml` |
| `.github/ISSUE_TEMPLATE/feature_request.yml` | `.github/ISSUE_TEMPLATE/feature_request.yml` |
| `.github/ISSUE_TEMPLATE/config.yml` | `.github/ISSUE_TEMPLATE/config.yml` |
| `.github/pull_request_template.md` | `.github/pull_request_template.md` |
| `pages/index.html` | `<pages.path>/index.html` |
| `pages/style.css` | `<pages.path>/style.css` |
| `pages/theme.js` | `<pages.path>/theme.js` |
| `pages/icon.svg` | `<pages.path>/icon.svg` |
| `wiki/Home.md` | `wiki/Home.md` |
| `wiki/_Sidebar.md` | `wiki/_Sidebar.md` |
| `wiki/_Footer.md` | `wiki/_Footer.md` |
| `.github/workflows/tailor-wiki.yml` | `.github/workflows/tailor-wiki.yml` |
| `.tailor.yml` | `.tailor.yml` |

Swatch-to-path mappings are hardcoded in the source. Licences are not swatches - they are fetched via the GitHub REST API (`GET /licenses/{id}`) at `alter` time and written to `LICENSE`.

**Repository Settings**: Tailor can manage GitHub repository settings declaratively via the `repository` section in `.tailor.yml`. Field names match the GitHub REST API field names exactly (snake_case). Settings are applied via `PATCH /repos/{owner}/{repo}` as a single API call, with additional fields applied via their own separate API endpoints. Repository settings are always applied idempotently on every `alter` run - there is no `first-fit` concept for API settings. If the `repository` section remains absent after the merge decision, repository settings are skipped entirely. A default merge for `always`, or `first-fit` with `--recut`, restores an absent section and manages it in the same run.

**Actions policy**: Tailor manages repository GitHub Actions policy through the top-level `actions` section. The built-in defaults enable Actions, use `allowed_actions: all`, and disable SHA pinning. The default config omits the three selected-action fields. Default merging adds the complete section when it is absent.

**Labels**: Tailor can manage GitHub issue labels declaratively via the `labels` section in `.tailor.yml`. Labels are a top-level config key alongside `repository:` and `swatches:`, not a field within `repository:`. The reconciliation strategy is create and update only - labels present on GitHub but absent from config are left untouched. No pruning. Label name matching is case-insensitive. When a label's name differs only in casing from the config, tailor updates the casing to match. The default config includes 12 labels (9 GitHub defaults plus `dependencies`, `github_actions`, and `hacktoberfest-accepted`) with colours from the Catppuccin Latte accent palette. If the `labels` section remains absent after the merge decision, label management is skipped entirely. A default merge for `always`, or `first-fit` with `--recut`, restores an absent or empty section and manages all default labels in the same run.

**Immutable releases**: The top-level `immutable_releases` section manages `enabled` (Boolean), which defaults to `false` in every config that `fit` creates. The section uses the endpoint response field name, not an invented repository PATCH field. Tailor runs this stage after repository settings and before Actions policy. An absent section or `enabled` key stays unmanaged, including during default merging and `--recut`. Explicit `true` and `false` values stay unchanged in config. `fit` uses the embedded default without reading the live value.

Tailor reads `GET /repos/{owner}/{repo}/immutable-releases`, which returns required Boolean fields `enabled` and `enforced_by_owner`. A `404` means disabled only after repository admin access and token Administration-read access are confirmed through repository and workflow permission reads. Otherwise, the value stays unknown. Access errors produce `would skip (insufficient scope)` in both `baste` and `alter`. A disabled declaration with `enforced_by_owner: true` produces `would skip (enforced by owner)` in both commands, without a write.

When the declared value differs, Tailor enables with `PUT` or disables with `DELETE` on the same endpoint, without a request body. Successful writes return `204`. A `409` is a conflict, not a setup-in-progress response, and stops the command with the API error. Other non-access errors also stop the command. Reads require Administration-read permission, and writes require Administration-write permission. `baste` performs no writes. Tailor never edits releases, tags, assets, or owner policy.

Enabling immutability protects future releases only. Disabling does not unlock existing immutable releases. Before enabling it, change release CI to create a draft, upload every asset, then publish. Workflows that upload or replace assets after publication will fail. See the [GitHub REST contract](https://docs.github.com/en/rest/repos/repos#check-if-immutable-releases-are-enabled-for-a-repository).

Supported repository settings:

| Field | Type | Description |
|---|---|---|
| `description` | string | Repository description |
| `homepage` | string | Repository homepage URL |
| `has_wiki` | bool | Enable wiki |
| `has_discussions` | bool | Enable discussions |
| `has_projects` | bool | Enable projects |
| `has_issues` | bool | Enable issues |
| `pull_request_creation_policy` | string | Who can create pull requests (`all` or `collaborators_only`) |
| `allow_merge_commit` | bool | Allow merge commits |
| `allow_squash_merge` | bool | Allow squash merging |
| `allow_rebase_merge` | bool | Allow rebase merging |
| `squash_merge_commit_title` | string | Squash merge commit title (`PR_TITLE`, `COMMIT_OR_PR_TITLE`) |
| `squash_merge_commit_message` | string | Squash merge commit message (`PR_BODY`, `COMMIT_MESSAGES`, `BLANK`) |
| `merge_commit_title` | string | Merge commit title (`PR_TITLE`, `MERGE_MESSAGE`) |
| `merge_commit_message` | string | Merge commit message (`PR_TITLE`, `PR_BODY`, `BLANK`) - values match the GitHub REST API |
| `delete_branch_on_merge` | bool | Delete branch on merge |
| `allow_update_branch` | bool | Allow updating PR branches |
| `allow_auto_merge` | bool | Allow auto-merge |
| `web_commit_signoff_required` | bool | Require sign-off on web commits |
| `private_vulnerability_reporting_enabled` | bool | Allow users to privately report potential security vulnerabilities |
| `vulnerability_alerts_enabled` | bool | Enable Dependabot vulnerability alerts and the dependency graph |
| `automated_security_fixes_enabled` | bool | Enable Dependabot automated security fix pull requests |
| `topics` | string array | Repository topics for discoverability (replace-all semantics) |
| `default_workflow_permissions` | string | Default GITHUB_TOKEN permissions (`read` or `write`) |
| `can_approve_pull_request_reviews` | bool | Allow `GITHUB_TOKEN` workflows to create pull requests and submit approval reviews |
| `secret_scanning` | string | Secret scanning alerts (`enabled` or `disabled`) |
| `secret_scanning_push_protection` | string | Secret scanning push protection (`enabled` or `disabled`) |
| `secret_scanning_non_provider_patterns` | string | Secret scanning generic patterns (`enabled` or `disabled`) |

Several fields use separate API endpoints rather than the repository PATCH call. Tailor handles this transparently - they appear in `.tailor.yml` alongside other repository settings but are applied via their own API calls:

| Field | Read | Write |
|---|---|---|
| `private_vulnerability_reporting_enabled` | `GET /repos/{owner}/{repo}/private-vulnerability-reporting` | `PUT`/`DELETE /repos/{owner}/{repo}/private-vulnerability-reporting` |
| `vulnerability_alerts_enabled` | `GET /repos/{owner}/{repo}/vulnerability-alerts` (`204` means enabled) | `PUT`/`DELETE /repos/{owner}/{repo}/vulnerability-alerts` |
| `automated_security_fixes_enabled` | `GET /repos/{owner}/{repo}/automated-security-fixes` (`200` JSON contains `enabled` and `paused`) | `PUT`/`DELETE /repos/{owner}/{repo}/automated-security-fixes` |
| `topics` | Read from `GET /repos/{owner}/{repo}` response (no extra call) | `PUT /repos/{owner}/{repo}/topics` with `{"names": [...]}` |
| `default_workflow_permissions`, `can_approve_pull_request_reviews` | `GET /repos/{owner}/{repo}/actions/permissions/workflow` | `PUT /repos/{owner}/{repo}/actions/permissions/workflow` (both fields atomically) |
| `secret_scanning`, `secret_scanning_push_protection`, `secret_scanning_non_provider_patterns` | Read from the `security_and_analysis` block of `GET /repos/{owner}/{repo}` (no extra call) | `PATCH /repos/{owner}/{repo}` with `security_and_analysis` carrying only the declared keys |

**Topics**: The PUT endpoint replaces the entire topics list. The config declares the complete desired set; omitted topics are removed on apply. Topics are project-specific and not included in the default config template. Topic names must start with a lowercase letter or number, contain only lowercase alphanumerics and hyphens, and be 50 characters or fewer. The `topics` field uses `*[]string` semantics: nil (absent) means skip, empty list means clear all topics.

**Security settings**: The built-in defaults set the three Boolean security settings to `true` and the three secret scanning string settings to `enabled`, so generated configs expose all six security settings. Each Boolean field uses `*bool` semantics: nil means unmanaged before default merging, and a Boolean value declares the required state. Before strict validation and default merging, Tailor normalises the automated security fixes prerequisite. When `automated_security_fixes_enabled` is `true` and `vulnerability_alerts_enabled` is absent or `false`, Tailor sets `vulnerability_alerts_enabled` to `true` in memory and emits `warning: set vulnerability_alerts_enabled to true because automated_security_fixes_enabled requires vulnerability alerts`. `alter` and `alter --recut` write the corrected `.tailor.yml` before security API changes. `baste` reports `would update` and writes nothing. `measure` and `docket` accept the pair and write nothing. Default merging then appends other missing security settings and never changes an unrelated explicit value. Tailor applies only security endpoint settings whose live values differ, except for vulnerability alerts declared `true`.

When `vulnerability_alerts_enabled` is `true`, `alter` and `alter --recut` repeat `PUT /repos/{owner}/{repo}/vulnerability-alerts`, even when GET returns `204` (alerts enabled). This includes values set by prerequisite normalisation. GitHub documents that the [enable endpoint](https://docs.github.com/en/rest/repos/repos#enable-vulnerability-alerts) enables both vulnerability alerts and the dependency graph. Tailor has no independent read of dependency graph state and adds no separate setting. A successful request confirms the endpoint response, not independent verification of the graph.

For an already-enabled alerts value, the result retains `Before: true` and carries the annotation `reapply enable request for Dependency Graph`. `baste` reports the planned request without writes. A matching `false` remains `no change`. A field that remains absent after normalisation and default merging stays unmanaged. Unknown reads and access errors retain the skip behaviour below.

GitHub can use `404` for a disabled feature or denied access. A private vulnerability reporting `404` always leaves the value unknown and produces an access warning. A vulnerability alerts or automated fixes `404` means disabled only when the repository response confirms `permissions.admin: true` and the Actions workflow permission read confirms Administration-read access. Otherwise, Tailor leaves the value unknown and produces an access warning. The automated fixes GET uses the `enabled` value from the official `200` JSON response and does not treat `204` as a GET result.

When Tailor enables alerts and automated fixes together, it enables alerts first. If the alerts read is unknown, or the write fails or is skipped, Tailor does not enable automated fixes. When Tailor disables both, it disables automated fixes first. If the automated fixes read is unknown, or the write fails or is skipped, Tailor does not disable alerts. Tailor warns about the prerequisite only when automated fixes are required and alerts will remain disabled. Other access errors produce skip results, and other API errors stop the command.

**Secret scanning**: `secret_scanning`, `secret_scanning_push_protection`, and `secret_scanning_non_provider_patterns` accept `enabled` or `disabled`. The key names and values match the `security_and_analysis` object of the repository PATCH body. Tailor sends only the declared keys, so keys outside Tailor policy keep the value set in the GitHub UI. The built-in defaults set all three to `enabled`. Push protection requires secret scanning. When `secret_scanning_push_protection` is `enabled` and `secret_scanning` is absent or `disabled`, Tailor sets `secret_scanning` to `enabled` in memory and emits `warning: set secret_scanning to enabled because secret_scanning_push_protection requires secret scanning`. The write path for this warning matches the automated security fixes prerequisite. The `security_and_analysis` block is absent from the repository response when the token lacks admin access. Tailor then leaves all three values unknown and produces an access warning.

**Generic patterns**: `secret_scanning_non_provider_patterns` turns on the generic patterns that GitHub maintains, such as private keys, database connection strings, and HTTP authorisation headers. The GitHub UI calls the feature "Generic patterns", and the API key keeps the older name "non-provider patterns". There is nothing to configure beyond the toggle. Custom patterns need a Secret Protection licence and stay out of scope. Alerts from generic patterns have lower confidence than alerts from provider patterns. Push protection does not block them, so they raise alerts only. The feature is free on a public repository with secret scanning enabled. Generic patterns require secret scanning. When `secret_scanning_non_provider_patterns` is `enabled` and `secret_scanning` is absent or `disabled`, Tailor sets `secret_scanning` to `enabled` in memory and emits `warning: set secret_scanning to enabled because secret_scanning_non_provider_patterns requires secret scanning`. The write path for this warning matches the push protection prerequisite.

**Actions workflow permissions**: `default_workflow_permissions` accepts `read` or `write`. The PUT endpoint sends both `default_workflow_permissions` and `can_approve_pull_request_reviews` atomically. GitHub labels the latter setting “Allow GitHub Actions to create and approve pull requests”. Tailor keeps the REST API field name because repository config keys map directly to API fields. Enabling it permits the repository `GITHUB_TOKEN` to create pull requests and submit approval reviews when the workflow has `pull-requests: write`. The setting does not permit merges, bypass branch rules, or affect personal access tokens or separate GitHub App tokens. The tailor defaults (`read` and `false`) follow the principle of least privilege. If the API rejects the read or write, Tailor reports `would skip (insufficient scope)` in `baste` and skips the operation in `alter`. Use a token with the required repository permissions.

Supported settings in the top-level `actions` section:

| Field | Type | Description |
|---|---|---|
| `enabled` | bool | Enable GitHub Actions for the repository |
| `allowed_actions` | string | Allowed policy: `all`, `local_only`, or `selected` |
| `sha_pinning_required` | bool | Require full-length commit SHAs for actions. Defaults to `false` |
| `github_owned_allowed` | bool | Allow GitHub-owned actions under the selected policy |
| `verified_allowed` | bool | Allow actions from verified creators under the selected policy |
| `patterns_allowed` | string array | Complete set of allowed action and reusable workflow patterns |
| `artifact_and_log_retention.days` | integer | Opt-in retention for new artifacts and logs, from 1 to 90 days, within the live owner cap |
| `fork_pr_contributor_approval.approval_policy` | string | Contributors whose fork pull request workflows require approval. Defaults to `first_time_contributors` |

Tailor reads and writes `enabled`, `allowed_actions`, and `sha_pinning_required` through `/repos/{owner}/{repo}/actions/permissions`. Tailor uses `/repos/{owner}/{repo}/actions/permissions/selected-actions` for `github_owned_allowed`, `verified_allowed`, and `patterns_allowed`. The three selected-action fields are valid only with `allowed_actions: selected`. The selected endpoint replaces `patterns_allowed`; comparison sorts both lists because GitHub order has no policy meaning.

Each Actions policy field uses pointer semantics, so default merging preserves explicit Boolean values, an explicit custom list, and an explicit empty list. When the section is absent, Tailor adds the complete default policy. When an existing config declares `selected`, Tailor appends each missing selected-action field. A missing `patterns_allowed` field receives the six compatibility defaults: `freerangebytes/setup-actionlint@*`, `golang/govulncheck-action@*`, `golangci/golangci-lint-action@*`, `nick-fields/retry@*`, `robherley/go-test-action@*`, and `softprops/action-gh-release@*`. Missing `github_owned_allowed` and `verified_allowed` fields receive `true`. After default merging, a selected policy must include `github_owned_allowed`, `verified_allowed`, and `patterns_allowed`. To switch an existing config to `all`, the user must remove `github_owned_allowed`, `verified_allowed`, and `patterns_allowed`. SHA pinning is a separate choice. Default merging never replaces an explicit policy or SHA pinning value, including under `--recut`. For `all` or `local_only`, Tailor appends missing core fields and the approval default, but leaves selected-action fields absent.

Fork pull request approval controls which external contributors need approval before their workflows run. The optional string `actions.fork_pr_contributor_approval.approval_policy` accepts exactly three values:

| Policy | Approval required for |
|---|---|
| `first_time_contributors_new_to_github` | First-time contributors who are new to GitHub |
| `first_time_contributors` | All first-time contributors (the Tailor default) |
| `all_external_contributors` | All external contributors |

`fit` writes `first_time_contributors` without reading the live approval policy. Default merging adds it when `actions`, the approval object, or `approval_policy` is absent or null. An empty approval object also receives the default. Explicit policies remain unchanged, including under `--recut`, regardless of the core Actions policy. Local validation rejects empty strings, other policy values, wrong YAML types, and unknown approval keys before any mutation.

For existing `.tailor.yml` files, default merging runs with `alteration: always`, or `first-fit` with `--recut`. It does not run for `never` or an absent `.tailor.yml` swatch entry. Without a merge, an absent or null approval policy stays unmanaged and causes no approval API calls. A restored default becomes managed in the same run. Approval alone requires no core, selected-action, or retention fields.

Tailor reads `GET /repos/{owner}/{repo}/actions/permissions/fork-pr-contributor-approval` and writes `PUT` to the same endpoint with only `approval_policy`. Approval never travels through the core, selected-actions, or retention endpoints. It does not change workflow token permissions or private-fork permissions.

`baste` reports a difference as `actions.fork_pr_contributor_approval.approval_policy = first_time_contributors` with the `would set` label, without writes. Apply sends one approval PUT for a difference and none for a match. A successful write returns `204`. A second apply makes no approval write when the live policy still matches. Approval writes follow core, selected-action, and retention writes. A hard failure in an earlier stage prevents later writes.

Before reading approval, Tailor reads repository visibility through `GET /repos/{owner}/{repo}`. A confirmed private repository produces `would skip (not available)`, without an approval GET or PUT. Tailor continues other settings. Default merging remains unchanged, including the approval default on private repositories. Approval API errors, including HTTP `422`, remain fatal unless existing access-skip rules apply.

An approval read with a missing, null, empty, or unrecognised live policy stays unknown and produces `would skip (insufficient scope)`, without a write. Access-denied or unavailable reads and writes also produce skips. Approval skips do not suppress unrelated settings, and skips on other endpoints do not suppress approval. Rate limits and other API errors stop the command.

Artifact and log retention is opt-in. A retention-only declaration requires no core or selected-action fields:

```yaml
actions:
  artifact_and_log_retention:
    days: 30
```

`days` is an optional integer. Local validation rejects values outside 1 to 90 before any mutation. An absent retention object or absent or null `days` leaves retention unmanaged and causes no retention calls. Bootstrap, default merging, and `--recut` never insert active retention defaults. Default merging preserves explicit days and applies the core, selected-action, and approval defaults independently.

Tailor reads `GET /repos/{owner}/{repo}/actions/permissions/artifact-and-log-retention` to obtain `days` and `maximum_allowed_days`. Both live fields must be present and positive. A declared value above `maximum_allowed_days` stops the command before the retention write, with the allowed maximum in the error. The cap is read-only, not a config key. Denied or unavailable reads stay unknown, produce `would skip (insufficient scope)`, and cannot cause a retention write. Missing or invalid live fields stop the command.

`baste` reports a difference as `actions.artifact_and_log_retention.days = 30` with the `would set` label, without writes. Apply sends one `PUT` to the same retention endpoint for a difference and none for a match. The PUT body contains only `days`, and success returns `204`. Retention never travels through the core or selected-actions endpoint. Retention writes follow core and selected-action writes without changing their order. Access failures produce skip results, and other API failures stop the command.

Retention changes affect only new artifacts and logs. Tailor does not change existing artifacts, logs, caches, or owner policy. See the [GitHub retention REST contract](https://docs.github.com/en/rest/actions/permissions#set-artifact-and-log-retention-settings-for-a-repository).

The table summarises valid core and selected-action write orders. `core` means `/repos/{owner}/{repo}/actions/permissions`, and `selected` means the matching `/selected-actions` endpoint. Tailor writes only changed endpoint groups, except for temporary `core` writes that keep a partial failure fail-closed.

| Current and requested state | Write order |
|---|---|
| Enabled `all` to enabled `selected` | 1. `core`: select `selected` and preserve active SHA pinning when the request relaxes it<br>2. `selected`: apply requested restrictions<br>3. `core`: relax SHA pinning when requested |
| `all` or `local_only` to `selected`, except for the case above | 1. `core`: disable Actions and select `selected`<br>2. `selected`: apply requested restrictions<br>3. `core`: apply the requested final policy |
| Existing `selected`, both endpoint groups change, Actions are enabled, and selected restrictions broaden or the final policy disables Actions | 1. `core`: disable Actions<br>2. `selected`: apply requested restrictions<br>3. `core`: apply the requested final policy |
| Existing `selected`, both endpoint groups change, and no pre-disable is needed | 1. `selected`: apply requested restrictions<br>2. `core`: apply the requested final policy |
| Any other valid update | Write each changed endpoint group. If both groups change, `core` precedes `selected`. |

When Tailor changes an enabled `all` policy to an enabled `selected` policy, it first writes `allowed_actions: selected`. If the requested policy disables active SHA pinning, this write preserves `sha_pinning_required: true`. Tailor then writes the complete selected restrictions and writes `sha_pinning_required: false` in a final core request. If SHA pinning stays the same or becomes stricter, the first request uses the requested value and Tailor omits the final request. A hard first-request failure leaves `all` active. A selected-policy failure leaves the narrower `selected` policy active and preserves SHA pinning. A final SHA request failure leaves the selected restrictions and SHA pinning active. Tailor returns an explicit error for each hard failure.

For other transitions from `all` or `local_only` to `selected`, Tailor disables Actions before it writes the complete selected restrictions and the requested final core policy. For an existing selected policy, Tailor writes changed selected restrictions before a core write that broadens access, including disabling SHA pinning. When an enabled policy combines selected broadening with core tightening, Tailor first disables Actions. Selected broadening means newly allowing GitHub-owned actions, verified actions, or patterns. Core tightening means enabling SHA pinning or disabling Actions. Tailor then writes the selected restrictions and final core policy. Tailor also disables Actions before any selected update whose final policy disables Actions. If either later write fails, Tailor returns an explicit error and leaves Actions disabled. If the selected-policy read fails while the effective policy stays selected, Tailor skips dependent core broadening. Organisation policy can restrict repository choices. Other access errors produce clear skip results, and hard errors stop the command.

**Code scanning**: Tailor manages CodeQL default setup through the top-level `code_scanning` section. Tailor reads `GET /repos/{owner}/{repo}/code-scanning/default-setup` and writes `PATCH /repos/{owner}/{repo}/code-scanning/default-setup` with only the declared fields.

| Field | Type | Description |
|---|---|---|
| `state` | string | `configured` or `not-configured` |
| `query_suite` | string | `default` or `extended` |
| `threat_model` | string | `remote` or `remote_and_local` |
| `languages` | string array | Complete set of languages to analyse. An empty list means GitHub detects them. Accepts `actions`, `c-cpp`, `csharp`, `go`, `java-kotlin`, `javascript-typescript`, `python`, `ruby`, `swift` |

The built-in defaults set `state: configured`, `query_suite: default`, `threat_model: remote`, and `languages: []`. An empty `languages` list means Tailor sends no `languages` field, so GitHub detects the languages on enable and keeps the current set afterwards. A non-empty list is the complete set, compared as a set and sent on a difference. This differs from `topics`, where an empty list clears all topics. `fit` always writes `languages: []`, because GitHub does not report whether a live list was detected or chosen. A successful write returns `202` and starts a validation run. Tailor reports the field as set. A `409` means a validation run is in progress. Tailor reports `would skip (setup in progress)` and continues. A `403` means the feature is not available to the repository. Tailor reports `would skip (not available)` and continues. `runner_type` and `runner_label` are not managed. Default setup does not conflict with workflows that upload SARIF results, such as Scorecard. Default merging adds the complete section when it is absent and otherwise fills missing fields without changing explicit values. A default merge for `always`, or `first-fit` with `--recut`, restores an absent section and manages it in the same run.

**Code Quality**: Tailor manages GitHub Code Quality through the top-level `code_quality` section. Tailor reads `GET /repos/{owner}/{repo}/code-quality/setup` and writes `PATCH /repos/{owner}/{repo}/code-quality/setup` with only the declared fields.

| Field | Type | Description |
|---|---|---|
| `state` | string | `configured` or `not-configured` |
| `languages` | string array | Complete set of languages to analyse. An empty list means GitHub detects them. Accepts `csharp`, `go`, `java-kotlin`, `javascript-typescript`, `python`, `ruby` |

The built-in default sets `state: not-configured` and `languages: []`. The `languages` rules and the write responses follow the code scanning rules. `ai_findings_option`, `runner_type`, and `runner_label` are not managed, so AI findings stay as the GitHub UI set them. Default merging follows the code scanning rule: it adds the complete section when it is absent, otherwise fills missing fields without changing explicit values, and restores an absent section for `always`, or `first-fit` with `--recut`, in the same run.

**Ruleset**: Tailor manages one branch ruleset named `Tailor` through the top-level `ruleset` section. The name is fixed in source. Tailor lists `GET /repos/{owner}/{repo}/rulesets`, finds the ruleset by name, and reads it with `GET /repos/{owner}/{repo}/rulesets/{ruleset_id}`. When the ruleset is absent, Tailor creates it with `POST /repos/{owner}/{repo}/rulesets`. When a managed field differs, Tailor replaces it with `PUT /repos/{owner}/{repo}/rulesets/{ruleset_id}`. Every write sends the complete ruleset: `name`, `target: branch`, `enforcement`, `bypass_actors`, `conditions`, and `rules`. Before any write, validation requires `enforcement`, `bypass_actors`, both `ref_name` lists, the six Boolean rule keys, `enabled` on `pull_request`, `required_status_checks`, and `code_scanning`, and every parameter of an enabled rule, because an absent field would clear the live value without a report line. Tailor owns the `Tailor` ruleset entirely. A rule, bypass actor, or condition added by hand to that ruleset is removed on the next write. Hand-made rules belong in a separate ruleset, which Tailor never reads or writes. Tailor never deletes the `Tailor` ruleset. A default merge for `always`, or `first-fit` with `--recut`, restores an absent section and manages it in the same run.

| Field | Type | Description |
|---|---|---|
| `enforcement` | string | `active` or `disabled`. `disabled` keeps the ruleset on GitHub, and GitHub ignores it. `evaluate` is Enterprise only and is rejected |
| `bypass_actors` | list | Complete set of bypass actors. Each entry requires `bypass_mode` (`always`, `pull_request`, or `exempt`) and either explicit `actor_type` (`RepositoryRole`, `Team`, `User`, `Integration`, or `DeployKey`) with `actor_id` (integer, absent or null for `DeployKey`), or one mutually exclusive shorthand field: `role` (`maintain`, `write`, or `admin`), `app` (public GitHub App slug), or `team` (organisation team slug). `RepositoryRole` ids are `2` maintain, `4` write, `5` admin. An empty list means no bypass |
| `conditions.ref_name.include` | string array | Branch names, `refs/heads/` fnmatch patterns, `~DEFAULT_BRANCH`, or `~ALL`. At least one entry |
| `conditions.ref_name.exclude` | string array | Branch names or `refs/heads/` fnmatch patterns. `~DEFAULT_BRANCH` and `~ALL` are rejected |
| `rules.creation` | bool | Restrict creations |
| `rules.update` | bool | Restrict updates. The `update_allows_fetch_and_merge` parameter is not managed |
| `rules.deletion` | bool | Restrict deletions |
| `rules.required_linear_history` | bool | Require linear history. GitHub requires squash or rebase merging to be allowed, so validation rejects `true` with an enabled pull request rule whose `allowed_merge_methods` is `merge` only |
| `rules.required_signatures` | bool | Require signed commits |
| `rules.non_fast_forward` | bool | Block force pushes |
| `rules.pull_request.enabled` | bool | Require a pull request before merging |
| `rules.pull_request.parameters` | object | `required_approving_review_count` (0 to 10), `dismiss_stale_reviews_on_push`, `require_code_owner_review`, `require_last_push_approval`, `required_review_thread_resolution`, `require_extra_approval_for_unattributed_changes` (bools), and `allowed_merge_methods` (any combination of `merge`, `squash`, `rebase`, at least one) |
| `rules.required_status_checks.enabled` | bool | Require status checks to pass |
| `rules.required_status_checks.parameters` | object | `strict_required_status_checks_policy` and `do_not_enforce_on_create` (bools), and `required_status_checks`, a list of `context` (check name, not empty) and optional `integration_id` (positive integer) |
| `rules.code_scanning.enabled` | bool | Require code scanning results before merging. At least one tool when `true` |
| `rules.code_scanning.parameters` | object | `code_scanning_tools`, a list of `tool` (tool name as GitHub shows it, for example `CodeQL`, not empty, unique), `alerts_threshold` (`none`, `errors`, `errors_and_warnings`, or `all`), and `security_alerts_threshold` (`none`, `critical`, `high_or_higher`, `medium_or_higher`, or `all`). All three keys are required per entry |

The `rules` map is Tailor's form of the API `rules` list. Each key is an API rule `type`. A Boolean key sends `{"type": "<key>"}` when `true` and nothing when `false`. The `enabled` key on `pull_request`, `required_status_checks`, and `code_scanning` is Tailor's own, because these three rules carry parameters that stay in the config while the rule is off. The `parameters` keys match the API exactly. The built-in defaults reproduce the GitHub UI default ruleset: `deletion`, `non_fast_forward`, and `pull_request` on, with one required approval, stale review dismissal, thread resolution, the extra approval for unattributed changes, and squash or rebase merging, bypassed by the repository admin role, and targeting the default branch. `required_status_checks` is off with an empty list, because a required check that never reports blocks every merge, and no other repository has Tailor's CI job names. Enable it per repository and name an aggregating job, for example one that depends on every other job and fails when any of them failed.

The `code_scanning` rule is the free route to the "Check runs failure threshold" merge gate on the Advanced Security settings page. That page setting has no repository API. The rule blocks a merge until the tool has results for both the pull request commit and the base branch, so a new repository has no results yet. `code_scanning` is therefore off with one entry, `CodeQL` at `errors` and `high_or_higher`, which matches the GitHub UI defaults "Only errors" and "High or higher". Turning the gate on is a one-line change to `enabled`. Tailor does not cross-check the rule against the top-level `code_scanning.state`, because advanced setup also reports as the `CodeQL` tool while default setup stays `not-configured`.

Each `bypass_actors` entry requires `bypass_mode` and one identifier form: explicit `actor_type` (with `actor_id` for every type except `DeployKey`, which rejects `actor_id` and `bypass_mode: pull_request`), or one shorthand field (`role`, `app`, or `team`). The shorthand fields are mutually exclusive with each other and cannot be combined with `actor_type` or `actor_id`. `role` accepts `maintain` (`2`), `write` (`4`), or `admin` (`5`). `app` and `team` slugs must be non-empty, must not be `.` or `..`, and must not contain control characters, whitespace, or `/`, `\`, `?`, `#`, `%`. Static validation rejects duplicate actors before API calls, including a `role` entry that duplicates an explicit `RepositoryRole` entry with the same numeric ID. Built-in defaults keep the numeric `RepositoryRole` entry (`5`), and config writes preserve declared shorthand fields.

During `baste` and `alter`, Tailor reads the live `Tailor` ruleset first so `403` and omitted-`bypass_actors` skips occur before any lookup calls. Tailor then resolves declared shorthands into an in-memory copy of the ruleset without mutating the parsed config: `role` maps locally to `RepositoryRole`, `app` resolves via `GET /apps/{app_slug}` to `Integration`, and `team` resolves via `GET /orgs/{owner}/teams/{team_slug}` (using the repository owner) to `Team`. Lookup path segments are URL-escaped, and responses must return a positive integer ID. After resolution, Tailor rejects duplicate canonical `(actor_type, actor_id)` entries before comparison or writes. Comparison and `POST`/`PUT` payloads use the resolved numeric entries, so shorthands cause no false differences against live rulesets.

Tailor compares only managed fields: `enforcement`, `bypass_actors` as a set, `include` and `exclude` as sets, the presence of each rule, the managed `pull_request` parameters, the managed `required_status_checks` parameters with the check list as a set, and `enabled` on `code_scanning` with the tool list as a set. Parameters that GitHub fills in on read and Tailor does not manage, such as `dismissal_restriction` and `required_reviewers`, never cause a write. GitHub blocks a merge when the ruleset allows a method that the repository disables. When `allowed_merge_methods` names a method whose `repository` setting is `false` in the same config, validation emits `warning: ruleset allows <method> merging but repository.<field> is false`, and continues. Tailor does not rewrite either value.

`POST` returns `201` and `PUT` returns `200`. Tailor reports the fields as set. A `403` on a ruleset read or write means rulesets are not available to the repository. Tailor reports `would skip (not available)` and continues. A read that omits `bypass_actors` means the token lacks write access to the ruleset. Tailor reports `would skip (insufficient scope)` for the section and continues. Shorthand lookups (`GET /apps/{app_slug}` and `GET /orgs/{owner}/teams/{team_slug}`) run only after that read succeeds, and every lookup failure (`404`, `403`, `5xx`, network error, or non-positive ID) stops the command as a hard error rather than skipping. Rate-limit responses return a rate-limit error. A `422` means GitHub rejected the ruleset body, and Tailor stops with the API error, because the cause is the config. Other errors stop the command.

**Free features only**: Tailor exposes no setting that needs a paid GitHub plan, a GitHub Advanced Security or Secret Protection licence, a self-hosted runner, or AI credit spend on a public repository. Every request body carries only the fields that Tailor manages, so a setting outside Tailor policy keeps the value set in the GitHub UI. This rule excludes the `security_and_analysis` keys other than `secret_scanning`, `secret_scanning_push_protection`, and `secret_scanning_non_provider_patterns`, the `runner_type` and `runner_label` fields of default setup endpoints, and `ai_findings_option`.

Settings deliberately excluded due to risk or org-level scope: `visibility`, `default_branch`, `name`, `archived`, `is_template`, `allow_forking`. Additional API areas considered and deferred: autolinks, general deployment environments, custom properties (org-level), and Dependabot secrets. Pages manages only the `github-pages` environment. Classic branch protection rules are out of scope. Rulesets replace them, and Tailor manages one ruleset through the `ruleset` section. Rulesets outside the `Tailor` ruleset are out of scope.

### Model Context Protocol support

The top-level `mcp` section declares Model Context Protocol integrations. Blender Agent Bridge and Playwright are supported:

```yaml
mcp:
  blender: true
  playwright: true
```

`mcp` must be a map. Its accepted keys are `blender` and `playwright`, each with a Boolean value. Tailor rejects null sections, null values, duplicate or unknown keys, and non-Boolean values. An empty `mcp: {}` mapping preserves the section but leaves both integrations undeclared.

New configurations contain false declarations for `languages.go`, `languages.python`, `languages.rust`, `languages.shell`, `languages.javascript`, `pages.enabled`, `mcp.blender`, and `mcp.playwright`. Default merging preserves an absent `mcp` section, an empty mapping, and explicit Boolean values. Configuration writes preserve each form across later runs.

The declaration is independent of `pages`. Playwright can be true when Pages is false or absent. A true declaration provisions the Playwright package fragment and renders four MCP client starters from `fixedManagedMCPRegistry`. Pages publishing and the optional `just pages` preview remain separate. The registry also contains `blender-agent-bridge`. Each setting remains independently absent, false, or true.

Blender owns `nix/blender.nix`, `nix/lib/blender.nix`, and `nix/patches/blender-agent-bridge-local-glb.patch`. The helper builds the Python bridge and extension ZIP from one patched source with the supplied `pkgs`. The latest stable upstream pin remains `0.5.6`, revision `8ef8fc8e0c8220dc812427f9ab89a4634b36cd78`, with the unchanged archive hash. The owned patch adds `import_local_glb` and `capture_matched_views` to both sides. It applies with zero fuzz. No flake input, Blender application, scientific Python libraries, hook, or Just recipe is added.

New flake roots expose `packages.<system>.blender-agent-bridge-extension` when the helper exists. Existing roots require manual adoption of `(import ./nix/lib/blender.nix { inherit pkgs; }).extension` under that package name. Use the same overridden `pkgs` as both loaders. Build with `nix build .#blender-agent-bridge-extension`, then install the resulting ZIP separately after approval.

All four clients name the server `blender-agent-bridge` and run `blender-bridge --bridge-url http://127.0.0.1:8765`. True creates missing shared starters and reconciles all three owned Blender files. False removes the owned fragment, helper, and patch, preserves clients, and warns about the missing command. An absent Blender setting preserves all three destinations. Shared clients remain uninspected when neither integration is enabled.

The user must separately install and enable the matching patched extension in Blender 4.2 or later and start its loopback listener. For local GLB imports, save the scene or explicitly configure the import root for an unsaved blank scene. Keep the import root blank otherwise. Imports require contained, static GLB files with embedded resources. Tailor never starts Blender or grants trust. Keep `BLENDER_BRIDGE_TOKEN` in a private client secret mechanism, never tracked files or arguments. Without a token, reachable local processes can call the listener. Keep **Trust Agent Scripts** off unless explicitly approved. That grant allows filesystem, network, subprocess, and Python access. Use one active connection. Fresh-client acceptance must check secret forwarding, loopback access, proxy inheritance, and extension compatibility without weakening a sandbox.

The Blender Pi entry uses native `type: "stdio"` and `enabled: true`. Pi 1.1.0 and the installed adapter's Pi 0.99+ translation support these fields. No adapter-only lifecycle or direct-tool guarantee applies. Existing Playwright fields and proxy bytes remain unchanged. Tailor neither creates a fifth destination nor migrates existing client files.

#### Managed development files

Tailor uses one fixed internal registry for development roots, loaders, and fragments. It adds no configuration keys, flags, environment controls, or public registry overrides.

| Policy | Active destinations |
| --- | --- |
| Protected roots | `justfile`, `flake.nix` |
| Loaders and core | `just/loader.just`, `nix/loader.nix`, `just/tailor.just`, `nix/ntrecord.nix` |
| Go fragments | `just/go.just`, `nix/go.nix` |
| Python fragments | `just/python.just`, `nix/python.nix` |
| Rust fragments | `just/rust.just`, `nix/rust.nix` |
| Shell fragments | `just/shell.just`, `nix/shell.nix` |
| JavaScript fragments | `just/javascript.just`, `nix/javascript.nix` |
| Pages fragments | `just/pages.just`, `nix/pages.nix` |
| Playwright package fragment | `nix/playwright.nix` |
| Blender package and support | `nix/blender.nix`, `nix/lib/blender.nix`, `nix/patches/blender-agent-bridge-local-glb.patch` |
| Shared MCP client starters | `.mcp.json`, `.codex/config.toml`, `opencode.json`, `.pi/mcp.json` |

The registry contains 37 ordinary swatches. Fresh configurations with all languages disabled contain 25 active swatches. The `justfile` and `flake.nix` entries control only missing-root creation. Managed templates are a separate class and add no swatch entries.

The `flake.nix` starter has only the `nixpkgs` input. It does not add Tailor as a flake input or put the `tailor` package in the development shell, so a Tailor release cannot break a project's shell. Maintainers install Tailor outside the project. Existing roots keep any Tailor input until the maintainer removes the `tailor.url` input, the `tailor` output argument, and the package line by hand, then runs `nix flake lock`.

Tailor reconciles both loaders and `just/tailor.just` on every `baste`, `alter`, and `alter --recut` run. The fixed Just loader does not change. Tailor renders the `build`, `test`, and `lint` dependencies from the current reconciliation plan, not by parsing live configuration when Just runs. The Go, Python, Rust, Shell, JavaScript, Pages, Blender, and Playwright package declarations have this exact lifecycle:

| Declaration | Fragment action |
| --- | --- |
| `true` | Create a missing fragment, or replace an owned regular file or final symlink. |
| `false` | Remove an owned regular file or final symlink. A missing destination causes no change. |
| Absent | Do not inspect, report, replace, or remove the fragment. |

An owned loader, core file, or fragment starts with the exact first line `# Managed by Tailor: <registered path>`. The marker must end with LF or CRLF. A partial, misplaced, or wrong-path marker does not grant ownership. An unmarked regular file causes an ownership conflict, including before removal. Tailor replaces or removes a final symlink without reading its target. Registration grants no ownership of sibling files or the containing directory.

For each client, Tailor aggregates all selected server definitions into one destination. It orders servers by lexical server name and materialises each destination once. Each server must define Claude, Codex, OpenCode, and Pi output. Registry validation rejects duplicate names or providers, missing providers, invalid UTF-8, control characters, unresolved `[[TAILOR_` tokens, and unsupported provider fields. Printable strings and the literal Pi proxy command remain unchanged through serialisation.

When `mcp.playwright` is true, Tailor creates each missing MCP client starter. Tailor preserves an existing regular file or final symlink and reports missing client entries or required manual verification. Tailor inspects supported client syntax for guidance only. It never merges or replaces these shared files. A false declaration preserves all four client files and removes only an owned `nix/playwright.nix`, through the existing Nix fragment lifecycle. Tailor warns in preview and apply that retained client settings can refer to a missing `playwright-mcp` executable. An absent declaration does not inspect or change the client destinations or package fragment. Shared-file adoption is not implemented.

A [future MCP entry adoption contract](design/mcp-adoption.md) defines explicit per-entry consent. The proposed `--adopt-mcp` and `--release-mcp` flags are not implemented. Tailor will not infer consent from declarations, file contents, swatch modes, or `--recut`. The future design uses a local ownership ledger bound to the canonical project root. Entry edits preserve all non-target client bytes, and release preserves all client file bytes. Release is blocked while a transaction is pending. Reviewed recovery comes first. Client-version acceptance and adoption implementation remain separate follow-on work.

The protected roots have no ownership marker. Tailor preserves an existing regular file or final symlink, including a dangling symlink, for `always`, `first-fit`, `never`, `--recut`, and an omitted swatch entry. It reports the existing root as preserved and inspects supported syntax for state-aware guidance in each case. Tailor creates a missing root only when its swatch entry is `always` or `first-fit`. A missing root with an omitted entry or `never` produces no root result or adoption guidance.

Tailor never rewrites a preserved root. Read-only inspection distinguishes detected setup, confirmed missing setup within supported syntax, and unknown setup. Detected setup suppresses redundant adoption instructions. Missing setup produces specific manual edits. Unknown setup produces verification instructions, not a claim that an entry is missing.

Inspection accepts regular files of at most 1 MiB. It rejects final and parent symlinks, unsafe paths, non-regular files, unreadable files, and files that change during inspection. These cases produce unknown state. No-follow inspection is unavailable on non-Unix platforms, so preserved files require manual verification there. JSON inspection rejects duplicate keys, trailing values, and excessive nesting. TOML inspection requires a valid server table.

Just inspection recognises literal top-level loader imports. Unsupported expressions and indirect composition can require manual verification. Nix inspection recognises limited literal development-shell forms for the package loader, core hook, enabled Android output, and enabled Blender extension output. It does not evaluate Nix or establish runtime compatibility. Preserve existing overrides, use the same overridden `pkgs` for both loaders, and keep custom hooks last.

For supported client files, Tailor suggests only absent enabled server names, with provider-specific snippets and a preview/restart check. An existing name counts as present, including a disabled entry. Tailor neither validates its runtime configuration nor suggests replacement. Unknown client syntax produces verification guidance without an adoption snippet. Existing and disabled entries remain untouched.

The `.envrc` starter keeps `nix_direnv_manual_reload` and registers `watch_file` for `nix`, `nix/hooks`, `nix/lib`, `nix/shells`, and existing `.nix` files directly within those directories before `use flake`. Directory watches cover fragment creation and removal. Watches on absent directories cover initial creation. File watches cover edits to package and hook fragments and their loaders. Existing first-fit `.envrc` files require manual adoption. After review, users approve a changed `.envrc` through normal direnv approval and run `nix-direnv-reload` to rebuild a stale cache. Tailor never grants approval or rebuilds the cache automatically.

The generated root requires Just 1.23.0 or later and owns the sole `default` recipe. The core provides exactly three quality commands: `build`, `test`, and `lint`. It also keeps the operational `setup` and `release` commands. Call `tailor alter`, `tailor baste`, and `tailor measure` directly, without Just wrappers. Pages owns `pages`. `just/go.just` is an empty compatibility import with no recipes.

Typed registry metadata selects embedded shell bodies for explicitly enabled capabilities. The renderer places those bodies directly in the core in lexical capability order. Preflight checks each selected body in the core. False and absent Go declarations exclude Go bodies. Go, Python, Rust, Shell, and unified JavaScript/TypeScript are the supported quality ecosystems. Empty build and test commands print guidance, then run an optional project script. Workflow lint runs once when a YAML workflow exists, otherwise it prints a skip message. Missing tools and command failures remain errors.

A `never` mode for `justfile` or `.golangci.yml` does not disable Go bodies selected by `languages.go: true`. Remove old quality recipes and aliases from preserved roots and project fragments before loader adoption. Move project-specific quality work into the optional scripts below. Retained marked Go fragments with legacy quality recipes require explicit Go enablement for migration, or manual removal of those recipes. Do not rename legacy helpers into another quality API. Release remains independent of language declarations and keeps its existing local tag flow.

The fixed managed registry separates Nix package-list fragments from hook-string fragments with typed metadata. `nix/loader.nix` never imports hook strings. `nix/hooks.nix` aggregates registered strings, skips missing optional files, and defines shared helpers before imports. The core host hook runs last, after component hooks, so host drivers take priority over component libraries and existing path entries. Tailor always reconciles `nix/hooks.nix` and `nix/hooks/core.nix`. Go selects `nix/hooks/go.nix`, and ffmpeg-statigo selects `nix/hooks/go-ffmpeg-statigo.nix`. These private nested templates do not change the ordinary swatch count.

New flake starters import the hook companion. Existing roots require manual `shellHook = (import ./nix/hooks.nix { inherit pkgs; }) + "\n" + existingHook;` composition. Preserve existing content last and pass the same overridden `pkgs` to both loaders. Tailor does not rewrite target roots.

Graphics package selection and component runtime library prepends apply on all Linux hosts. Only host-driver discovery requires runtime `ID=nixos`, parsed from `/etc/os-release` without sourcing it. `TAILOR_NIXOS_DRIVERS=0` disables host-driver discovery only, not component runtime paths or CGO policy. The core prepends an existing `/run/opengl-driver/lib` and defaults unset `VK_DRIVER_FILES` to sorted, readable host ICD manifests. This core behaviour also supports Ebitengine without ffmpeg-statigo. The shared path helper removes duplicates and empty entries and supports repeated entry under `set -eu`.

The component packages are `pkg-config`, `git`, `curl`, and `jq`, plus Linux-only `vulkan-loader`, `intel-media-driver`, and `vpl-gpu-rt`. Its library paths are oneVPL, Intel media, then Vulkan, after the host path and before existing entries. Unset-only defaults select oneVPL libraries, system DRI or Intel DRI fallback, and sorted readable system Vulkan ICD manifests through linked driver directories. Preserve explicit empty values and custom values for `ONEVPL_SEARCH_PATH`, `LIBVA_DRIVERS_PATH`, and `VK_DRIVER_FILES`. Do not inspect hardware vendors or set `LIBVA_DRIVER_NAME`.

The Nix loader returns only a package list. It passes the existing `pkgs` set to each fragment and does not add inputs, change outputs, or update the lock file. This packages-only guarantee covers packages available through the existing flake inputs, except for the pinned ntrecord binary described below. The Go fragment supplies Go, golangci-lint, govulncheck, GoReleaser, gocyclo, goperf, and Staticcheck. Staticcheck uses the caller's Go and has a `2026.2.2` floor. Package versions at or above that floor retain the caller's source and overrides, including forks. Older versions use the pinned upstream fallback. The Playwright fragment supplies `playwright-mcp` with Chromium only. It excludes Firefox, WebKit, and the Chromium headless shell.

The core `nix/ntrecord.nix` fragment is always selected and has no configuration key. It supplies the ntrecord terminal recorder, plus `ffmpeg-headless`, `gifsicle`, and `oxipng`. ntrecord is a prebuilt release binary, fetched with `fetchurl` and a fixed SHA-256 hash for `x86_64-linux`, `aarch64-linux`, `x86_64-darwin`, and `aarch64-darwin`. On other systems, the fragment omits ntrecord and keeps the other tools. A wrapper sets `XDG_DATA_HOME` to static Fira Code for the ntrecord process only, so tapes can use `Set FontFamily "Fira Code"`. The wrapper defaults `NTRECORD_FONT_PATH` to Fira Code, Nerd Fonts Symbols Only, and DejaVu fallback roots. It does not export either variable into the shell, add a hook, or ship recording recipes.

Shell and JavaScript follow the Go tool-ownership pattern: Nix supplies fixed tools and the shared Just core runs checks and corrections. The Shell package fragment supplies ShellCheck and shfmt. The JavaScript package fragment supplies Node.js, Oxlint, and Prettier from the caller's `pkgs`. Both fragments remain list-valued and add no inputs, lock changes, hooks, or installers.

The Go body of `build` uses `go list` and both `go build` commands under the same `GOOS`, `GOARCH`, `GOFLAGS`, and build-tag environment. It validates all packages without writing an executable in the project root. A library-only module succeeds without creating `bin/`. For executable packages, it rejects duplicate Go output names, a symlinked `bin`, and symlink, directory, or special-file output destinations before compilation. It builds and validates every package in a temporary directory before it publishes any executable. Publication replaces existing regular `bin/<name>` executables and rechecks the destinations first. Output names follow Go directory builds, including `.exe` for Windows and the parent name for semantic `/v2` or later import paths.

The Pages recipe binds miniserve to `127.0.0.1:18473`. Static preview serves the effective `pages.path`. Hugo preview serves `<pages.path>/public`, and Jekyll preview serves `<pages.path>/_site`. The selected directory must contain `index.html`. The recipe tells the user to run `hugo --source <pages.path>` or `bundle exec jekyll build --source <pages.path> --destination <pages.path>/_site` when built output is absent. When `miniserve` is not on `PATH`, the recipe exits non-zero before the `index.html` check and names three likely causes with fixes: a failed Nix dev shell build, a stale or missing direnv cache, and a Nix file that Git does not track.

Before any local or remote mutation, Tailor inspects every active destination and builds the complete managed-file plan. This preflight runs after configuration, Go, and Pages render preparation, but before repository context, authentication, and Pages readiness. It rejects a linked parent, directory, or special file at an active destination. Protected final symlinks are the exception described above. A conflict at any active destination stops the run before mutation.

Tailor applies the plan after the licence stage and immediately before ordinary swatches. Plan and apply order is loaders, protected roots, core and enabled fragments, then disabled fragments. Paths within each group use lexical order.

Each write uses an exclusive sibling temporary file, file sync, close, atomic rename, and directory sync within the project root. Tailor rechecks the parent and destination before each mutation. The guarantee applies to one file, not the complete plan. If a later operation fails, successful earlier operations remain and the report includes their confirmed results. A partial managed-file apply can leave Just imports or dependencies temporarily invalid. Fix the reported error, then retry the Tailor CLI command to reconcile the remaining differences.

When `baste` plans a new Nix file, or `alter` confirms its creation, Tailor tells the user to review and add the file to Git. Nix flakes exclude untracked files. Tailor does not inspect or change the Git index.

Synthetic rendered bytes, malformed or duplicate registries, and injected failures enter through package-private test seams. Synthetic tests compose other servers and cover false and absent states. Production options, configuration, flags, and environment variables do not expose these seams, and tests do not mutate a global registry.

The four embedded client starters remain byte-parity references and manual-copy sources. Runtime composition reads the fixed registry, not the embedded starters. The current OpenCode starter format remains unchanged.

The four client starters configure `playwright-mcp --headless --isolated`. The MCP server owns and launches its browser. The configuration contains no manual stdio process, CDP endpoint, dynamic port, runtime package download, or Playwright Just fragment. MCP tool calls remain subject to the client's normal approval controls.

The Pi starter alone maps a non-empty inherited `HTTPS_PROXY` to Playwright's `--proxy-server` argument. An empty or absent value adds no proxy argument. Tailor makes no proxy claim for Claude, Codex, or OpenCode. Documentation and reports must not expose proxy credentials.

After file creation, the user reviews and adds the files to Git, adopts the loader expressions in preserved roots, and enters the Nix development shell. The user then reloads the MCP configuration or starts a new client instance. Existing client processes do not prove that the new configuration loaded. Browser validation must use the configured MCP server, not a manual stdio or CDP process.

Managed development files do not change Pages publishing, Pages source files, ordinary Go swatches, or CLI prerequisites. See the [MCP composition extension design](design/mcp-composition.md) for internal extension steps and deferred provider, version, and adoption work.

### Ebitengine ecosystem support

`languages.go.ebitengine` accepts a Boolean or a mapping with required Boolean `enabled` and optional `android`. Enabled Ebitengine always supplies desktop, web, and base tools, and requires enabled Go. Omission preserves files; explicit component or Go false removes only owned files. Boolean true removes an earlier Android selection. Reject unknown keys, nulls, wrong types, duplicate keys, and enabled children under disabled parents. Preserve authored forms and omitted fields during writing and default merging.

```yaml
languages:
  go:
    enabled: true
    ebitengine: true
```

To add Android, replace `ebitengine: true` with `ebitengine: {enabled: true, android: {enabled: true}}`.

Android accepts only a mapping with the required Boolean `enabled`. Enabling Android accepts the Android SDK licence terms. Only the dedicated shell imports a private SDK package set with scoped licence acceptance and an Android-only unfree predicate. Global Nix settings remain unchanged. Android uses fixed platform `"35"`, build-tools `"35.0.0"`, and NDK `"28.2.13676358"`. There are no desktop, web, assets, delivery, licence, or version switches. Default shells do not evaluate the SDK, even when Android is enabled. Unsupported package attributes or versions fail rather than silently omit tools. Different versions require a project-owned shell.

The four owned destinations are `nix/go-ebitengine.nix`, `nix/lib/go-ebitengine-runtime.nix`, `nix/hooks/go-ebitengine.nix`, and optional `nix/shells/go-ebitengine-android.nix`. Support and shell kinds never enter automatic package or hook loaders. Missing support files leave the desktop hook inactive. An incomplete Android shell fails with reconciliation guidance. Existing ownership, symlink, preflight, preview, and protected-root rules apply. The ordinary swatch count is 37. No quality body, setup body, or Just alias is added.

Base tools include Bash, GNU tools, Git, curl, gzip, zip, unzip, and `tailor-ebitenmobile`. Generic Go supplies Staticcheck. Linux adds nine ALSA, GL, and X11 client libraries, mesa-demos, pciutils, and Avahi. Runtime libraries enter `LD_LIBRARY_PATH` on all Linux hosts through the shared path helper. NixOS host drivers remain first. Brotli and miniserve are always included; the project must use its selected Go's `wasm_exec.js`. Common tools always include FFmpeg (`ffmpeg-headless`), ImageMagick, Vorbis tools, Git LFS, standalone `android-tools`, Node.js, Wrangler, Butler, OpenSSH, rsync, and OpenSSL. Python, NumPy, Pillow, Matplotlib, Blender, and Pyright are not included. Android SDK, NDK, JDK, and Gradle remain exclusive to the enabled Android shell. Engine pins and forks, asset content and processing, application recipes, signing, and deployment remain project-owned. Blender bridge support requires the separate `mcp.blender` declaration. Reusable tooling is supplied by Tailor rather than retained as a project default. Ebitengine does not enable ffmpeg-statigo.

Android is restricted to x86_64-linux and supplies the pinned SDK/NDK, JDK21, Gradle8 >=8.13, caller Go, base tools, Go quality tools, and desktop runtime dependencies. It excludes emulators, images, sources, and CMake. Shared hooks run once before CGO=1. SDK and NDK variables use the same SDK root. SDK platform-tools and build-tools precede other tools in PATH, followed by `jdk.home/bin`. `JAVA_HOME` uses `jdk.home`. Standalone `android-tools` is excluded from this shell. Missing-root starters add an optional `android` output. Existing roots remain unchanged and receive manual composition guidance. Existing Android outputs require deliberate migration after comparison of SDK versions and overrides. Replace the existing shell body with the managed shell import, not another `android` attribute. Remove duplicate SDK, adb, Java, and shared hook declarations. Append required custom hooks last with `.overrideAttrs`. Both loaders and the Android shell receive the same overridden `pkgs`.

`tailor-ebitenmobile` resolves `.Module.Dir` through the caller's Go graph, including replacements. It compiles that module's `./cmd/ebitenmobile` into a private temporary directory for the host, with GOWORK=off, CGO=0, and no inherited target flags. Module operations use read-only flags. Binding preserves the caller's directory, workspace, flags, and arguments, but explicitly sets CGO=1 even under a managed Just export of zero. Exit and signal paths clean temporary files. There is no independent engine pin, `go install`, or `@latest`. Existing effective CGO policy remains unchanged.

Alteration and shell hooks never run Go, installers, SDK managers, signing, devices, or cloud commands. Explicit builds can fetch pinned Go or Gradle dependencies. iOS binding requires macOS and a separately installed, selected, licensed Xcode. Tailor supplies no iOS application or SDK. Real cross-builds, browser, graphics, audio, controllers, devices, signing, macOS, Windows, and iOS remain separate platform acceptance checks.

### Python ecosystem support

`languages.python` accepts only a Boolean. New configurations default to false. Default merging preserves omission. True selects owned Python Nix and empty compatibility Just fragments, inline setup and quality bodies, and two ordinary first-fit starters: `ruff.toml` and `pyrightconfig.json`. False removes only owned fragments. Helpers are private embedded sources, not ordinary swatches. Alteration needs no Python installation.

Support is limited to one named root uv package with a build backend, regular non-symlink `pyproject.toml` and `uv.lock`, and an explicit Python floor. Reject workspaces, ancestor workspace membership, local, URL, and VCS dependency sources. Python metadata uses `packaging` for PEP 440. Require an explicit non-wildcard `>=`, `~=`, or `==` floor. A version file supports one `3.MINOR` or `3.MINOR.PATCH` value. Both selected and project interpreters must satisfy metadata. This does not verify the minimum version with a newer compatible interpreter.

Nix supplies Python with `packaging` and `pip-audit`, uv, Ruff, and BasedPyright from coherent `pkgs`. The `tailor-python` wrapper selects that interpreter independently of an active environment's `python3`. The `pip-audit` package uses the same overridden Python. No application libraries or project pytest are supplied. Projects declare pytest in the default development group. No tool installer, interpreter download, implicit environment sync, or lock regeneration is permitted.

Explicit setup validates metadata, runs `uv lock --check`, and runs `uv sync --locked --python "$selected_nix_python" --no-python-downloads`. All Python recipes export `UV_PYTHON_DOWNLOADS=never`. Reject conflicting `UV_PROJECT_ENVIRONMENT`. Quality requires safe `.venv` directories, regular `pyvenv.cfg`, and executable `.venv/bin/python`. Preserve the absolute environment interpreter path without resolving its normal symlink. Preflight runs `uv lock --check`, then `uv sync --check --locked --python "$project_python" --no-python-downloads`.

Build runs `uv build --python "$project_python" --no-python-downloads`, never `uv build --locked`. Isolated build dependencies are not pinned by the project lock. The backend can write metadata and distributions. Test runs `"$project_python" -m pytest`, with no global fallback. Lint runs `ruff format --check .`, `ruff check --no-fix .`, and `basedpyright --pythonpath "$project_python" --baselinemode=lock`. Correction first runs `ruff check --fix --no-unsafe-fixes .` and `ruff format .`. It never changes dependencies or type baselines.

Audit uses a securely created temporary file and an exit cleanup trap. Export uses `uv export --locked --format requirements-txt --no-emit-project --no-hashes`. The selected Nix interpreter runs `-m pip_audit --requirement FILE --no-deps --disable-pip --strict`. Require identical `packaging.markers.default_environment()` maps for project and audit Python, including full Python versions, implementation, and platform fields. Probe the project interpreter with the managed `packaging` module without installing it in `.venv`. Reject mismatches before any quality command or environment sync and require an explicit `.venv` rebuild through setup. Coverage is the root package dependencies and default groups on the active platform, not every extra or platform. All export, collection, network, and vulnerability failures fail lint. Cache writes remain permitted.

The canonical Ruff starter uses 88 columns, stable correctness rules, safe fixes, and runtime typing preservation. The type starter selects `standard` and `failOnWarnings: false`. Shared TOML-aware discovery checks root, ancestors, and nested policy files. Never shadow alternative Ruff or BasedPyright policies, including recut and `always`. Preserve Black and mypy policy, skip conflicting starters, and report adoption guidance. Quality requires explicit Ruff and BasedPyright policies and never substitutes recommended defaults. Ruff can use nested policies. The root BasedPyright invocation requires a root or ancestor policy and does not load nested policies. Preserve nested type policies and require manual root adoption before lint. Measure uses the same preservation discovery and reports equivalent policies as present, not as proof that root lint can use them. Project hooks run after successful workflows and enabled ecosystem bodies in lexical capability order.

### Go ecosystem support

The top-level `languages` section selects language-specific development support. Its supported keys are `go`, `python`, `rust`, `shell`, `javascript`, and the `typescript` alias:

```yaml
languages:
  go: true
```

`languages` must be a map. Each supported key accepts only a Boolean, except `go`, which also accepts the mapping below. Reject null sections, null values, duplicate keys, unknown keys, and invalid types. An empty map leaves all languages unspecified. Pointer fields preserve absent, false, and true states.

`javascript` is canonical. `typescript` is an alternative spelling for the same capability, not a separate language state. Reject both keys in one mapping, regardless of their values, including equal values, false, null, or invalid types. Internally, one `JavaScript *bool` stores the normalised value. Separate metadata records the authored alias spelling. Both configuration writers preserve that spelling and never emit both keys. `Shell *bool` is independent.

New configurations declare `go`, `python`, `rust`, `shell`, and `javascript` as false and omit `typescript`. Default merging preserves absent sections, empty maps, absent language keys, explicit values, and the authored JavaScript alias, including under `--recut`. It never adds `javascript` beside `typescript` or infers language selection from source files or CodeQL settings. `code_scanning.languages` and `code_quality.languages` remain independent.

Explicit `languages.go: true` or `languages.go: {enabled: true}` activates `.golangci.yml`, `.goreleaser.yaml`, `.github/workflows/build-go.yml`, `.github/workflows/tailor-vendor-hash.yml`, and `Dockerfile`. All five are development swatches. `.github/workflows/tailor-vendor-hash.yml` defaults to `always`, and the other four default to `first-fit`. The registry contains these entries even when Go is inactive. Default merging appends missing entries only when the config swatch mode permits merging, without changing existing modes.

False or absent Go selection skips the five destinations without deletion or replacement, including with `--recut`. Existing workflows continue to run on GitHub. Disabling Go in Tailor does not disable a workflow. Active Go swatches use the ordinary `always`, `first-fit`, `never`, and `--recut` rules. Existing customised first-fit files remain unchanged during normal alterations.

`languages.go` also accepts a mapping with required Boolean `enabled` and optional keys `cgo`, `ffmpeg-statigo`, and `ebitengine`. The `cgo` and `ffmpeg-statigo` values must be Booleans. The `ebitengine` value accepts a Boolean or the mapping described in [Ebitengine ecosystem support](#ebitengine-ecosystem-support). Reject unknown keys, nulls, and missing `enabled`. Preserve the authored form and omitted options during serialisation and default merging. Enabled ffmpeg-statigo requires enabled Go and rejects explicit `cgo: false`. Omitted CGO resolves to true for the component, otherwise no policy. Render the effective CGO policy once as a top-level `export CGO_ENABLED` in the always-managed `just/tailor.just`, never in per-ecosystem subshells or `just/go.just`. False exports `"0"` and true exports `"1"`. The export overrides the caller environment for all managed, imported, and root recipes and project scripts, including setup and source commands. Disabled Go or absent policy emits no export and leaves the caller environment unchanged. Keep the same policy in the Go shell hook for direct shell commands and in the Go builder workflow. Regenerate managed files after a policy change. Reload the development shell for direct shell commands. Just reads its export on each invocation and needs no shell reload. Do not change release or source discovery defaults, which remain `CGO_ENABLED=0`.

Component true reconciles owned Just, package-list, and hook fragments. Component false removes them. Component absent preserves them unless Go is explicitly false. Go absent preserves all Go and component fragments. Go false removes owned Go and component fragments. Ownership conflicts still block mutation.

The typed setup operation provides one argument-free `setup` recipe. It inlines trusted embedded component shell bodies in lexical capability order, each in a separate Bash subshell. A failed component stops setup. `just/go-ffmpeg-statigo.just` is an empty owned compatibility import, with the same capability lifecycle as before. No public or private component setup recipe exists. Empty setup succeeds with guidance. No build, test, lint, shell entry, or Tailor command invokes setup. Setup does not invoke project quality scripts. Explicit `just setup` changes local Git configuration (`pull.ff=only`, `submodule.recurse=true`), initialises submodules, fetches and checks out the latest stable tag, removes old `lib/*/libffmpeg.a` archives when the tag changes, stages the submodule, and downloads libraries. These operations can use the network. Reject the ffmpeg-statigo source root. This is a consumer component, not support for cross-platform FFmpeg releases.

Go selection also controls Dependabot and the managed Go fragments. Every generated Dependabot file contains `github-actions` and `nix`. Explicit true adds `gomod`; explicit false omits it. The `gomod` entry groups all modules into one pull request, so open Go pull requests do not conflict on the `vendorHash` line. A missing file with an absent Go declaration uses the Go-enabled variant for legacy compatibility.

Dependabot uses [whole-file ownership](design/dependabot-ownership.md). An owned file starts with the exact first line `# Managed by Tailor: .github/dependabot.yml`, ending with LF or CRLF. The marker grants consent to complete-file replacement. A byte-order mark, leading blank line, partial marker, wrong path, extra text, or missing newline does not grant ownership. Matching unmarked canonical content also does not grant ownership.

For `first-fit` and `always`, with or without `--recut`, Tailor creates a missing file, reconciles an owned file, and preserves an unmarked regular file byte-for-byte. Back up a custom file before adding the marker because reconciliation discards custom schedules, groups, registries, comments, commit-message settings, and other custom fields. A language declaration, active mode, or `--recut` never grants ownership.

An omitted Dependabot entry or `never` skips both allowed filenames without inspection. Active management rejects any entry at `.github/dependabot.yaml`; linked parents; final symlinks; directories; special files; read failures; and input or output above 1 MiB. Preview reports the plan and performs no filesystem write.

For an owned file, explicit true or false selects the current canonical body. With an absent declaration, Tailor retains a state recognised from a finite set of current and historical canonical bodies. Unknown, changed, or ambiguous owned content is a conflict. Recognition accepts an LF or CRLF marker newline independently from an exact LF or whole-body CRLF body. Rendering always writes the LF marker and current LF body.

Dependabot preflight runs after default merging and before repository context, authentication, wiki enablement, or other writes. Publication occurs in the swatch stage after the licence stage. Before publication, Tailor rechecks the project root, both names, parent identity, destination identity and type, marker state, and exact bytes. Missing-file publication does not replace a file that appears after preflight.

When this run creates a missing `.github` parent for Pages or wiki, Dependabot accepts only the same privately captured directory identity and never replaces a concurrent parent. Linux and macOS support no-replace parent publication. Other platforms return `errors.ErrUnsupported` when Dependabot publication needs the missing parent; no runtime acceptance is claimed there.

Replacement uses a sibling temporary file, file sync, close, atomic rename, and directory sync. The final check-to-rename race remains, and the wider run is not transactional. Close and post-publication errors are returned. Reports retain a confirmed Dependabot result when publication succeeded before a later error.

The `just/go.just` and `nix/go.nix` fragment lifecycle follows the managed-file rules above. During migration, an absent Go declaration can retain an older owned `just/go.just` that defines `build` or `test`. Tailor detects that collision before writes and directs the user to enable Go for migration, or remove or rename the legacy recipe. The ordinary Go swatches retain their alteration modes. A language change alone never replaces an existing first-fit ordinary swatch.

#### Shared Go policy and commands

The canonical lint path is `.golangci.yml`, an ordinary first-fit swatch without an ownership marker. With Go enabled, Tailor deploys the shared default to a missing destination. Customise that file directly. Normal first-fit alterations preserve existing content. `always` and `--recut` replace eligible files with the shared default, while `never` preserves them.

Lint and format commands select `.golangci.yml` explicitly. Tailor does not migrate or merge an alternate `.golangci.yaml`. Review and move any required custom policy to the canonical path manually before using these commands.

The initial default uses Nyala's reviewed policy, including `intrange`, explicit `govet` and `ineffassign`, and `gofumpt`. It does not enable `modernize` or enforce `gocyclo`. The default retains `G306`, three scoped gosec exclusions with reason comments, and the reviewed path exclusions. These exceptions are shared default policy, not generated per-project decisions. Review their security scope before reuse. Standalone `go vet ./...` retains full vet coverage outside lint exclusions.

| Command | Behaviour |
|---|---|
| `just build` | Validate Go packages and publish executable packages to `bin/` |
| `just test` | Run full `go vet ./...` once, then `go test -cover -covermode=atomic ./...` with console coverage |
| `just lint` | Read-only checks, identical to `just lint check` |
| `just lint correct` | Run core workflow lint, then tidy and format enabled ecosystems before their validation checks |

Core workflow lint runs once before ecosystem checks, even when no language is enabled. For Go, subsequent checks run sequentially: `go mod tidy -diff`, the `vendorHash` check, `golangci-lint fmt --config .golangci.yml --diff`, `golangci-lint run --config .golangci.yml`, `govulncheck -show verbose ./...`, then diagnostic `gocyclo`. Each failure stops later commands. Lint does not run vet or tests. Test coverage stays in the console and creates no `coverage.out`. Lint rejects modes other than `check` and `correct` before any work.

The `vendorHash` check compares the literal `vendorHash` in the project-owned `nix/package.nix` with the hash of the Go module vendor directory. It runs `go mod vendor -o <tmpdir>` in a temporary directory outside the project, then `nix hash path --sri <tmpdir>`, and removes the temporary directory afterwards. Check mode is read-only. On a mismatch it fails and prints the file path, the declared hash, and the computed hash. `just lint correct` replaces the declared hash in place. The check is skipped with a message when `nix/package.nix` is absent, has no single literal `vendorHash`, sets `vendorHash = null`, sets `proxyVendor = true`, `modRoot`, or `overrideModAttrs`, or when `nix` is unavailable. `go mod vendor` reads the module cache and can download missing modules.

Optional project-owned scripts at `just/project/build.sh`, `just/project/test.sh`, and `just/project/lint.sh` run with Bash after their managed commands succeed. Scripts run from the project root. The lint script receives `check` or `correct` as its first argument. Keep its check mode read-only. Missing scripts are skipped. Symlinks and non-regular scripts, or linked or non-directory parents, fail visibly. Tailor does not generate or overwrite these scripts. Do not expose alternative quality recipes through wrappers.

Go commands, including `go mod vendor` in the `vendorHash` check, can download modules and write caches. Vulnerability checks can use the network. Setup and release remain separate operational commands. Benchmark and profile commands remain future work.

#### Go release discovery and preflight

When `.goreleaser.yaml` needs rendering, Tailor discovers executable packages through local Go syntax trees in the root module. It requires a root `go.mod` and real `package main` declarations with a `main` function. It creates one build per executable, with unique build and binary names. It never executes project code, calls `go list`, or accesses the network for discovery.

Discovery skips symlinks, vendor directories, testdata, nested modules, and `*_test.go` files. It also skips files and directories with a dot or underscore prefix. The root `go.mod` must be a readable regular file with a module declaration.

Discovery limits are 100,000 entries, 1 MiB per file, and 64 MiB of source. The targets are Linux and Darwin, each on amd64 and arm64, with `CGO_ENABLED=0`. Tailor checks file constraints with `go/build.MatchFile` for each target.

Tailor selects directories with a `package main` function that matches at least one release target. It excludes directories whose main declarations match no release target, including ignored generators. Each selected executable needs one eligible `main` function per target, without a receiver, arguments, results, or type parameters. Tailor checks executable signatures only in eligible `package main` files. Tailor rejects eligible C imports, mixed packages, and missing or duplicate entry points. Tailor does not resolve or type-check dependencies.

Root executables use the module basename without a final `/vN` segment. Other executables use their directory basename. Names contain ASCII letters, digits, hyphens, and underscores. Stable numeric suffixes resolve collisions.

An existing first-fit release configuration does not require discovery. A `never` entry, an absent swatch entry, or inactive Go support also skips discovery. Required discovery completes before token verification and all writes. If a required release configuration has no supported executable, Tailor stops before writes. `baste` performs these checks without writes.

Before Tailor creates or overwrites the builder workflow, it checks `.golangci.yml` and `.goreleaser.yaml`. Each dependency must already be a regular file, or Tailor must plan to create it. Existing dependency files cannot be symlinks. Tailor does not parse their contents. An existing first-fit builder workflow or a `never` entry skips these checks.

Before Tailor creates or overwrites `.goreleaser.yaml`, it checks `Dockerfile` with the same regular-file or planned-creation requirement. An existing first-fit release configuration or a `never` entry skips this check. Tailor does not parse custom Dockerfiles or check their compatibility with the generated release configuration.

Library-only projects can retain `.golangci.yml` and set `.goreleaser.yaml`, `.github/workflows/build-go.yml`, and `Dockerfile` to `never`.

#### Go release outputs

The default release configuration uses free GoReleaser features and disables CGO. It retains archives for Linux and macOS, each on amd64 and arm64.

The nFPM configuration produces `deb`, `rpm`, `apk`, and `archlinux` packages for Linux on amd64 and arm64. Each package includes all discovered executables. GitHub Releases contain the archives, native packages, and checksums.

The default package maintainer is `{{ .Env.GITHUB_REPOSITORY_OWNER }}`. Projects can replace `nfpms[].maintainer` with their maintainer's name and email address before publication.

Tailor sets the package `description` from `repository.description` and the package `license` from `license` when it renders the release configuration. Tailor omits each field when its value is empty, and omits `license` when the value is `none`. Tailor quotes both values as YAML strings, and writes a description that contains `{{` as a GoReleaser template string literal.

Each executable also produces one multi-platform GHCR image for Linux on amd64 and arm64. A single executable uses `ghcr.io/<owner>/<repo>`, in lowercase. Tailor replaces each `_` and `.` in the repository name with a hyphen. Tailor adds `image` before a leading hyphen and after a trailing hyphen. Other repository names remain unchanged apart from case.

Multiple executables append a hyphen and a normalised binary name. Tailor lowercases binary names, collapses non-alphanumeric runs to hyphens, and trims leading and trailing hyphens. Stable numeric suffixes resolve collisions. Version tags apply to all releases. Only stable releases update `latest`.

The Dockerfile swatch uses a digest-pinned Chainguard static base. It accepts a `BINARY` argument and copies the selected platform's executable to a fixed application entrypoint. The image runs as a non-root user. Existing custom first-fit Dockerfiles remain unchanged during normal alterations, and `never` always preserves them. Tailor's root Dockerfile uses a digest-pinned Chainguard Git base, which supplies Git and its runtime dependencies for repository detection and wiki reads. Both bases support `linux/amd64` and `linux/arm64`. Mounted checkouts require a matching user ID so that Git accepts their ownership.

The digests fix the base images for reproducible builds. Tailor maintainers review newer upstream digests and update each Dockerfile when they accept a refresh. The generated Dependabot configuration does not manage Docker images. Existing projects must review and update their Dockerfile digest explicitly because normal `first-fit` alterations preserve it.

The generated release configuration requires `GITHUB_REPOSITORY` and `GITHUB_REPOSITORY_OWNER` at runtime. GitHub Actions supplies both variables. Local GoReleaser runs must set them explicitly. Use GoReleaser v2.18.0 or later for local snapshots. Local snapshots require Docker with a running daemon and Docker Buildx.

#### Go builder workflow

The builder workflow runs tests, coverage, lint checks, and govulncheck. The security job runs one govulncheck scan, converts its JSON output to text to enforce findings, and converts the same output to SARIF when upload is allowed. Pull requests and default-branch pushes build GoReleaser snapshots and upload archives, native packages, and checksums without publication. Snapshot jobs build container images locally, but do not push images or include them in downloadable artifacts. Tags that match `v*.*.*` publish GitHub Releases and GHCR images. Default-branch handling must use the repository's default branch, not a fixed `main` or `master` branch.

The Go release templates use GitHub-hosted runners and do not require GoReleaser Pro. When the project has `flake.nix` and `nix/package.nix`, the test job installs Nix on Linux and Apple Silicon runners and runs `nix build --no-link .#default`, so a stale `vendorHash` fails CI and the `Sentinel` job. When the project has `flake.nix`, the test job also runs `nix develop --command true`, so a development shell that does not build fails CI. Both steps are skipped on Intel macOS, and when the flake has no default package or shell for the runner system. Projects without `flake.nix` skip every Nix step. The release job authenticates to GHCR with the existing GitHub token and grants `packages: write`. No extra secrets are required. The templates do not configure signing or external package repositories. Go support does not change Tailor's independent CodeQL default setup.

#### Go vendorHash workflow

`.github/workflows/tailor-vendor-hash.yml` fixes a stale `vendorHash` in `nix/package.nix` on Dependabot Go pull requests. It has no substitution tokens and defaults to `always`. A project that does not want it sets the entry to `never`.

The workflow runs on `pull_request` events `opened`, `synchronize`, and `reopened`. It never uses `pull_request_target`. Both jobs act only when the pull request author is `dependabot[bot]`, the head repository is the base repository, the branch starts with `dependabot/go_modules/`, and the actor is `dependabot[bot]`. The actor check skips runs on the fix commit, so the workflow cannot loop.

The top-level permissions are empty. The `compute` job has `contents: read`. It checks out the head commit without credentials and does nothing without `flake.nix`, a regular `nix/package.nix`, and exactly one literal `vendorHash = "sha256-...";` line. Otherwise it builds `.#default.goModules` with a fake `outputHash` and reads the true hash from the Nix mismatch error. This method uses the package's own `buildGoModule` settings, so it covers `proxyVendor`, `modRoot`, and `overrideModAttrs`.

The `push` job runs only when the hashes differ. It has `contents: write` and runs no pull request code. It checks that both hashes are `sha256-` SRI values and that the old hash occurs exactly once, then replaces that exact string. It commits as `github-actions[bot]` with `[dependabot skip]` in the message, so Dependabot can still rebase over the commit. It pushes the head commit without force, so a branch that moved rejects the push. The workflow grants no `actions`, `pull-requests`, or `statuses` write and uses no secrets.

The workflow uses only `GITHUB_TOKEN`. GitHub holds the `pull_request` runs for a commit pushed with that token until a user with write access selects "Approve workflows to run". Merge automation, such as `gh-bot-merge`, must not merge a Dependabot pull request before the approved runs pass. Do not add the workflow's jobs to `ruleset` required status checks, because both jobs skip on most pull requests.

### Shell and JavaScript ecosystem support

`languages.shell: true` enables Shell support independently of other languages. Either `languages.javascript: true` or `languages.typescript: true` enables the same combined JavaScript and TypeScript support. Both spellings select identical tools, managed destinations, quality bodies, and lifecycle behaviour.

True creates or updates owned fragments. False removes only owned fragments. Omission preserves fragments without inspection. Shell uses `just/shell.just` and `nix/shell.nix`. JavaScript uses `just/javascript.just` and `nix/javascript.nix`, including when the authored key is `typescript`. The Just fragments are empty compatibility imports. Existing protected roots and ownership checks follow the shared managed-file rules.

Shell lint uses ShellCheck for checks and shfmt for formatting. JavaScript lint uses standalone Oxlint for JavaScript and TypeScript checks and Prettier for formatting. Check mode does not change source files. Correction applies formatter changes first, after source path validation, then runs the same checks once. Oxlint and ShellCheck do not run before formatting. Tailor never enables Oxlint fixes or typed checks. Missing tools and command failures stop later bodies and project scripts. Workflow lint still runs once, and enabled ecosystem bodies run in lexical capability order.

Source discovery uses NUL-delimited Git paths, including untracked files and excluding Git-ignored files even when tracked. JavaScript selects `.js`, `.jsx`, `.mjs`, `.cjs`, `.ts`, `.tsx`, `.mts`, and `.cts`. Shell selects `.sh`, `.bash`, and extensionless files with sh/bash shebangs, without requiring executable permission. Shell fragments without an extension or shebang and shell embedded in YAML require the project lint hook. Empty selections print scope guidance and do not invoke source tools.

Both capabilities include authored sources in hidden directories and in `config` or `configs` directories. They exclude specific metadata, dependency, vendor, output, credential, and secret paths. Tool configuration filenames such as `.prettierrc.*`, `.eslintrc.*`, `.babelrc.*`, and `*.config.*` remain excluded, alongside generated and minified filenames and TypeScript declarations. Generated markers (`@generated`, `Code generated`, or `DO NOT EDIT`) exclude files only within leading header comments in the first 50 lines. Strings and comments after source code do not exclude files. Project ignore rules must cover other generated or sensitive outputs. Native tool ignores remain active. Oxlint uses `--deny-warnings` and permits a selection that its native ignores exclude completely. Each tool receives explicit source paths, never a whole-repository formatting request.

Git submodule entries and untracked nested repository directories are skipped without recursion. A tracked regular source file replaced by a directory still fails validation. Source files must be regular files without symlinks. Their parents within the project must be directories without symlinks. Symlinked workspace ancestors outside the project are permitted. Missing tracked files are skipped.

ShellCheck retains project rc policy without a blanket `-x`. shfmt uses only `--apply-ignore` with `-d` or `-w`. Existing EditorConfig settings remain project-owned, including any semantic formatting options that the project explicitly enables. Tailor adds no EditorConfig parser or command-line style override. The Shell starters below apply only to missing destinations. Prettier retains project configuration, including responsibility for local plugins. Alteration never evaluates configuration code. It parses only package metadata to detect existing policy keys. Lint preflight checks tool availability and source paths before workflow or ecosystem commands.

Neither capability adds automatic build, test, setup, or release commands. Project-specific builds and tests use the existing optional project scripts. JavaScript support requires no npm dependencies, npm scripts, local ESLint installation, or TypeScript parser plugin. Tailor does not install packages, select package managers or lint backends, generate framework configuration, or automate typed lint and compiler checks. Existing project configuration remains project-owned. No target project migration is implicit.

#### Shell policy starters

`languages.shell: true` activates `.shellcheckrc` and `.editorconfig` as ordinary development swatches with `first-fit` defaults. False or omission preserves both files. Default merging adds their entries only with Shell enabled and preserves existing modes. Fresh language-disabled configurations still contain 25 active swatches.

These starters create missing destinations only. Existing root files, including empty and comments-only files, stay byte-for-byte unchanged under `first-fit`, `always`, and `--recut`. Tailor never appends, merges, or rewrites them. `never` skips inspection and creation. Protected creation does not replace a destination that appears during publication.

The `.shellcheckrc` starter contains exactly these comments, with a final newline:

```ini
# Keep the default checks and infer the dialect from each script.
# Supply sourced files explicitly, or use -x in a project-specific hook.

# Add only after checking that runtime source paths are script-relative:
# source-path=SCRIPTDIR

# Enable only after reviewing intentional conditional function calls:
# enable=check-set-e-suppressed
```

The absence of active directives is intentional. The starter retains ShellCheck defaults and script dialect inference. It does not enable external sources, disable checks, or force Bash. Review the commented options per project before enabling them.

A comments-only rc still shadows inherited policy. Inspection follows ShellCheck 0.11 native precedence: `.shellcheckrc`, then `shellcheckrc`, in the project directory and each ancestor. The first candidate wins. If none exists, Unix lookup checks `$HOME/.shellcheckrc`, then `$XDG_CONFIG_HOME/shellcheckrc`. An absent or relative XDG directory uses `$HOME/.config/shellcheckrc`. An inherited candidate prevents a competing root starter. Nested rc files remain untouched and are not searched. Non-empty `SHELLCHECK_OPTS`, unknown home paths, and unsupported Windows fallback lookup require manual verification before missing-root creation. Tailor never parses or executes rc directives.

The `.editorconfig` starter contains exactly this Shell-only section, with a final newline:

```ini
[*.{sh,bash}]
indent_style = space
indent_size = 4
switch_case_indent = true
simplify = false
minify = false
```

Four-space indentation is a personal style choice, not a correctness requirement. Use the supported shfmt key `switch_case_indent`, not the newer master key `case_indent`. The starter has no `root = true`, global `[*]` section, or forced dialect. Safe ancestor EditorConfig files do not block creation, so other-language settings continue to inherit. Existing shared EditorConfig files require manual review of the Shell section unless their bytes exactly match the starter. Tailor does not infer equivalent coverage from globs, section order, or `unset`. Add exact sections for extensionless scripts manually in project-owned configuration. Tailor creates no `.shfmtrc` and adds no shfmt style flags.

Inspection checks only fixed root, ancestor, home, and XDG paths. It uses bounded no-follow reads of regular files up to 1 MiB. Symlinks, non-regular files, inaccessible paths, oversized files, and unsupported inspection produce manual-adoption warnings, never absence claims. `baste` remains read-only. `measure` reports inherited rc policy as present and unsafe or unverified policy as warnings, without misleading missing or not-configured findings. Presence establishes no runtime compatibility.

Native lookup follows the [ShellCheck 0.11 manual](https://github.com/koalaman/shellcheck/blob/v0.11.0/shellcheck.1.md#rc-files) and its [implementation](https://github.com/koalaman/shellcheck/blob/v0.11.0/shellcheck.hs).

#### JavaScript policy starters

Either JavaScript spelling activates three ordinary development swatches with `first-fit` defaults: `.oxlintrc.json`, `.prettierrc.json`, and `.prettierignore`. False or omission makes these starters inactive without deleting existing files. Normal alterations preserve canonical files. Explicit `always` and `--recut` can replace canonical files unless inspection finds an alternate, conflicting, or unsafe policy.

The Oxlint starter contains exactly:

```json
{
  "plugins": ["typescript", "unicorn", "oxc"],
  "categories": {"correctness": "error"}
}
```

The Prettier starter records syntax defaults without selecting a parser. It omits `printWidth`, `tabWidth`, `useTabs`, and `endOfLine`. Existing EditorConfig width, indentation, and line-ending policy continues to apply. Without that policy, Prettier uses its defaults.

```json
{
  "$schema": "https://www.schemastore.org/prettierrc.json",
  "semi": true,
  "singleQuote": false,
  "trailingComma": "all",
  "bracketSpacing": true,
  "arrowParens": "always"
}
```

The ignore starter contains these lines with a final newline:

```text
node_modules/
vendor/
third_party/
third-party/
generated/
dist/
build/
coverage/
*.min.*
*.map
```

Inspection checks fixed filenames at the project root and ancestors only, never descendants. Alternative or inherited native Prettier filename variants and top-level `prettier` entries in `package.json` or `package.yaml` prevent competing configuration and ignore starters. A root canonical `.prettierrc.json` does not block creation or restoration of `.prettierignore`, including in the same alteration. Existing `.oxlintrc.json` policies prevent a competing Oxlint starter. `.oxlintrc.jsonc`, `oxlint.config.ts`, and `oxlint.config.mts` require manual adoption without claims about runtime acceptance. ESLint legacy or flat configurations, package `eslintConfig`, and Biome JSON or JSONC policies prevent all three starters and require manual adoption. Tailor never translates these policies or selects another backend. Native Oxlint and Prettier lint bodies remain enabled, so review policy before running lint.

Inspection preserves symlinks, non-regular files, unreadable files, and unsupported or ambiguous metadata. Metadata reads are limited to 1 MiB. Read or parse failures produce manual-adoption warnings, never absence claims. Canonical JSON policy files need no rule validation. `baste` stays read-only. `measure` reports equivalent policies as present and adoption cases as warnings, suppressing misleading `not-configured` findings. Presence alone proves no policy or runtime compatibility.

Projects can extend native configuration with browser, Node.js, or framework scopes. Tailor adds no universal globals, framework rules, typed checks, compiler checks, or npm dependencies. Build and test policy stays in project hooks. Editor configuration and Nix package policy remain project-owned.

The baselines follow [Oxlint configuration](https://oxc.rs/docs/guide/usage/linter/config), [Oxlint plugins](https://oxc.rs/docs/guide/usage/linter/plugins), and Prettier [options](https://prettier.io/docs/options), [configuration](https://prettier.io/docs/configuration), and [ignores](https://prettier.io/docs/ignore).

### Rust ecosystem support

Explicit `languages.rust: true` enables one root Cargo package or host-compatible workspace. False removes owned `just/rust.just` and `nix/rust.nix` fragments. Omission preserves them without inspection. The Just fragment is an empty compatibility import. New configurations declare false. Default merging and serialisation preserve omission and explicit values. Cargo files never activate Rust automatically.

| Command | Rust body |
| --- | --- |
| `just build` | `cargo build --workspace --locked` |
| `just test` | `cargo test --workspace --locked` |
| `just lint check` | `cargo fmt --all -- --check`, then `cargo clippy --workspace --all-targets --locked -- -D warnings`, then `cargo audit --file Cargo.lock` |
| `just lint correct` | `cargo fmt --all`, then the complete check sequence |

Rust preflight requires regular root `Cargo.toml` and `Cargo.lock` files, rejects symlinks and unsafe parents, and checks required executables before quality commands. Build and test require Cargo and rustc. Lint also requires rustfmt, cargo-fmt, cargo-clippy, clippy-driver, and cargo-audit. Failures stop later commands and project hooks. Workflow lint still runs once before ecosystem commands. Go runs before Rust, and project hooks run last. Setup and release remain unchanged.

Commands use default features and every workspace member, including members outside `default-members`. Normal Cargo tests retain documentation tests. Libraries and multiple binaries need no special handling. Outputs stay in Cargo's `target/` directory or its configured alternative. Tailor never copies Rust executables to `bin/`.

`--locked` prevents lockfile resolution changes but permits downloads. Checks can write caches and build outputs. Audit can fetch its advisory database. Check mode does not intentionally change source or lockfiles. Correction formats source only, without dependency updates, Clippy fixes, or lockfile generation. Cargo configuration and build scripts remain project-owned and are not sandboxed.

The list-valued Nix fragment selects `rustc`, `cargo`, `rustfmt`, `clippy`, and `cargo-audit` from the supplied `pkgs`. It adds no inputs, lock changes, toolchain files, hooks, setup, or release support. Projects that override toolchains must supply a coherent overridden `pkgs` to the loader. Native dependencies remain project-owned.

Existing `justfile` and `flake.nix` roots remain protected, including under `always` and `--recut`. Add missing loader imports manually. Add `target/` to the project's ignore file manually where required. Rust adds no automatic ignore rules or Dependabot changes. Ordinary first-fit files keep their existing alteration rules.

### GitHub wiki

The wiki publication job uses `ubuntu-slim` with an explicit 15-minute timeout, which matches the runner's hard limit. The runner provides Git and Python 3 for publication.

`repository.has_wiki: true` activates four wiki swatches on public repositories. No separate config section or command exists. Every config that `fit` creates uses `has_wiki: false`, including for repositories with an enabled wiki. An omitted setting leaves wiki files unmanaged, even when default merging adds `false` during that run.

The fixed sources are `wiki/Home.md`, `wiki/_Sidebar.md` and `wiki/_Footer.md`, with `first-fit` defaults. Starter generation preserves existing destinations, including recut and an explicit `always` mode. An automatic import can replace same-path files with backups. `never` skips starter creation. `.github/workflows/tailor-wiki.yml` defaults to `always`, starts with `# Managed by Tailor: wiki`, and uses resolved-content comparison. A protected `first-fit` or `never` workflow must match the generated YAML semantics. An unmarked workflow blocks enabled setup before writes, including recut. The four paths are development swatches, excluded from generic processing and local health checks but included in config comparison. The registry contains 37 swatches.

Local safety preflight runs before writes. It rejects source symlinks, Git metadata, non-regular files and unsafe workflow destinations or parents through rooted filesystem access. Pages preflight also completes before wiki enablement. Tailor reads repository privacy, the current default branch and `has_wiki`. Known private repositories and projects without repository context skip wiki files. Unavailable or incomplete repository metadata blocks readiness.

For a declared public wiki, `alter` enables a disabled wiki through a repository PATCH containing only `has_wiki: true`, then continues in the same run. This is the sole remote write before readiness. Tailor then checks the remote wiki, local adoption and pending import state. Whatever the state of the remote wiki, `alter` does the required work automatically, without a prompt or a flag. A blocker stops normal alterations before config updates, retired workflow removal and all remaining local or remote writes. Confirmed enablement remains in effect after a later failure. Tailor reports that change. An enablement failure stops the command.

Inspect the public wiki through isolated, anonymous Git reads in temporary storage. Ready, adopted sources remain untouched, including dirty local edits. A pending import prevents normal readiness even when the baseline otherwise passes. For a readable unadopted wiki, prepare an import pinned to remote HEAD. Eligible reimports include independent remote changes, incomplete imports and unavailable published source history. Malformed baselines, unsafe content and unknown inspection states require manual review, not automatic repair.

`alter` applies the complete pinned import automatically, in interactive and noninteractive runs and with or without `--recut`. The import keeps every safety check below. `tailor baste --verbose` shows the full plan before the run. `--adopt-wiki` is no longer required. `alter` accepts it for compatibility, and it has no effect. `--local-only` rejects `--adopt-wiki`. Normal declared alterations follow after the import. The CLI never stages, commits, pushes wiki changes or changes remote wiki history.

GitHub creates the wiki Git repository only when the first page is saved. Until then, an anonymous Git read answers "not found" or asks for credentials. When repository metadata confirms `private: false` and `has_wiki: true`, including a wiki that this run enabled, Tailor classifies that answer as a confirmed empty wiki. Without that metadata, the answer remains an unknown access state. A confirmed empty wiki does not block the run. `alter` creates the local starter pages and the wiki workflow, applies all other declared alterations, and reports the browser step as guidance. The user creates and saves the first page at the repository's exact `/wiki` URL, then runs `tailor alter` again to import it. Tailor does not use a first-page API or attempt an initial push. Report other access or network errors separately rather than claiming that the wiki is missing.

`baste` never prompts or writes persistent data. Temporary isolated Git reads remain permitted. It reports import plans, the empty-wiki browser step or readiness blockers and continues the full preview. For a blocker, guidance follows the preview and states that other changes wait until wiki readiness passes. Readiness blockers alone do not change the preview's successful exit status.

A disabled wiki requires enablement before remote readiness can be checked. Its next steps start with `tailor alter`, which enables the wiki through the API and imports existing pages automatically. First-page creation remains conditional until then. Guidance uses the repository's exact `/wiki` URL. Do not claim that a disabled wiki has no pages.

Access and network blockers give check-and-retry instructions, without page creation or import instructions. If Tailor cannot distinguish absence from denied access, because metadata does not confirm a public repository with an enabled wiki, direct the user to check access at the exact `/wiki` URL. Only after access works does that guidance suggest first-page creation, if no page exists. It gives no import instructions for this unknown state.

Reconcile ready wiki files after Pages and before the licence. Pages and its source directory remain independent. `measure` and `docket` add no wiki requests.

The generated workflow runs for default-branch changes to `wiki/**` or itself, and manual dispatch on that branch. It checks current wiki availability, public visibility and the current default branch before publishing. When the wiki has no pages, the clone answers "not found" or returns no commits. The workflow then logs that it skips publication until the first page exists, and succeeds. The workflow uses a GitHub-hosted runner and built-in `GITHUB_TOKEN` with `contents: write`. Upstream implementation evidence supports token access. Tests use offline fixtures, not live adoption or publication acceptance. Tailor does not provision secrets or personal access tokens.

Read snapshot blobs directly from Git objects without checkout filters. Preserve binary bytes and executable modes. Reject symlinks, submodules, unsupported modes, unsafe or reserved paths, case or Unicode path collisions, and unresolved conflict markers. The snapshot limits are 10,000 files, 16 MiB per blob, 64 MiB total content, 8 MiB tree output, 4096 bytes per path and 64 path components. These limits do not bound clone-history disk use. Validate local-only paths and combined path collisions before the import. Local-only files and identical files remain unchanged.

Before replacements, preserve original bytes and modes in `tailor/wiki-imports/<transaction>` under the actual per-worktree Git directory. Keep recovery data outside project files and `wiki/`, including for linked worktrees. Stage source bytes and backups before installing files. Write `wiki/.tailor-wiki-base` last as the full 40-character lowercase hexadecimal remote commit ID. Retain journals and backups after completion. The user reviews and commits imported files, the baseline and workflow through the normal project workflow.

Resume only a valid interrupted plan bound to the same project, remote and pinned HEAD. Check journal structure, stored sources, backups, modes and before/after hashes. Valid incomplete staging can resume when missing stored data matches the recorded plan. `alter` resumes a valid plan automatically. Changed remote or local data, corrupt state, unknown backups, missing valid journals and detected unsafe races stop adoption with recovery guidance. Preserve recovery data for manual review rather than discarding it.

Use an exclusive import lock and recheck destinations, parents and remote HEAD before publication and baseline installation. Safe import locking is explicitly unsupported on non-Unix platforms. Supported releases target Linux and macOS. File publication does not make the import or complete `alter` run atomic. A later failure can leave completed writes in place. Do not promise rollback or a filesystem compare-and-swap against concurrent editors.

Reserved `.tailor-wiki-*` artefacts block adoption and publication, except the root `wiki/.tailor-wiki-base`. This includes abandoned publication temporary files. Retain such artefacts for manual review before retrying. Starter pages alone never authorise replacement.

Readiness accepts initial adoption or explicit reimport when the baseline matches remote HEAD and every remote file path exists as a regular local source file. Local edits remain permitted. Otherwise, readiness requires exactly one valid `Tailor-Wiki-Source` trailer and a source commit that is an ancestor of local HEAD. Remote file modes and Git object IDs must match that commit's wiki tree, excluding the baseline. Independent remote edits or unknown source history block readiness and require reviewed reimport. These checks do not prove successful publication. The user checks the generated workflow run after the push.

After adoption, publishing replaces the wiki tree with the source subtree, excluding the baseline, and preserves commit history through a normal fast-forward push. No force-push is permitted. Each publication records the source commit in a `Tailor-Wiki-Source` trailer. Subsequent runs require one valid trailer, source ancestry and an exact match between the remote tree and the previous published source. Independent wiki edits require reimport and a new baseline. Stale source runs and concurrent remote writes fail without overwriting newer work.

Explicit `repository.has_wiki: false` retains all source files and removes only the marked workflow, regardless of recut. An unmarked workflow stays unchanged with manual-removal guidance. Commit and push the workflow removal to stop future runs. No remote wiki content or history is deleted. An omitted declaration does not remove the workflow.

### GitHub Pages

Static upload and all deployment jobs use `ubuntu-slim` with explicit 15-minute timeouts, which match the runner's hard limit. Hugo and Jekyll build jobs retain `ubuntu-24.04` for Go modules, Ruby dependencies and longer builds.

Pages is opt-in and supports free public repositories only. These settings control publication and optional static-site links:

```yaml
pages:
  enabled: false
  generator: static
  path: pages
  # branch: main
  # cname: www.example.com
  # Static only. Omit links to leave the page unchanged; {} clears its marked links.
  # Use full HTTPS URLs, or a bare address for email. Empty values add no icon.
  # links:
  #   website: https://example.com
  #   email: hello@example.com
```

An omitted section, an empty mapping, an absent `enabled` key, or `enabled: false` makes no Pages-related changes to settings, workflows, environments, ignores or homepages. Bootstrap, default merging and recut never activate Pages. New configurations contain `pages.enabled: false`, `generator: static`, and `path: pages`. Default merging preserves an absent `pages` section and an absent `enabled` key. For an existing `pages` mapping, it adds missing `generator` and `path` defaults, but never adds `enabled` or personal `links`. Explicit values and empty mappings survive configuration writes. Unknown keys, wrong types and unknown generators are errors.

`path` is an existing project-relative source directory. Reject absolute paths, traversal, all source and parent symlinks, and unsafe workflow interpolation. Config loading checks syntax only. Before any remote write, validate the source, dependency declarations and workflow ownership. An omitted `branch` resolves to the current repository default branch on each run. Explicit branches must be valid Git branch names. Escape workflow filter metacharacters so the branch matches literally. Neither path nor branch is a legacy Pages API source setting.

Static requires `index.html` in an existing site, or creates the starter in a missing or empty directory. It uploads authored URLs unchanged. The site must already support its deployment base path. Hugo requires recognised configuration and local themes or pinned module/submodule declarations, and builds to `<path>/public`. Modules require pinned `go.mod` requirements and matching `go.sum` entries. Module replacements are unsupported. Unpopulated theme submodules require a `.gitmodules` declaration and a pinned Git index entry. Jekyll requires `_config.yml`, `Gemfile` and `Gemfile.lock`, including Jekyll 4.4.1 and dependencies, and builds to `<path>/_site`. Git dependencies require pinned commits. Path dependencies must exist inside the source directory. Inspected input files must be regular files no larger than 1 MiB. Use Hugo Extended 0.165.0 and Ruby 3.3.12. Dependency installation failures fail CI. No implicit Node, Sass or arbitrary build commands are supported. Only static Pages has a starter.

One registered development swatch, `.github/workflows/tailor-pages.yml`, defaults to `always` and selects an embedded static, Hugo or Jekyll variant. General swatch processing excludes this destination. Generated content starts with `# Managed by Tailor: pages`. An existing unmarked destination is an ownership conflict, including under recut. `always` compares resolved content. `first-fit` creates a missing workflow and preserves compatible content unless recut applies. `never` never writes and requires an existing workflow. Protected workflows must match the generated YAML semantics, including execution and permissions. Comments and formatting can differ. An incompatible protected workflow blocks Pages setup before writes. Generator changes replace the same marked destination. Other workflows remain untouched.

Workflows run only on selected-branch pushes, never pull requests or untrusted refs. Use separate build and deployment jobs with `needs`, GitHub-hosted Ubuntu and Pages concurrency. Build permissions are `contents: read`. Deployment permissions are only `pages: write` and `id-token: write`. Configure-pages metadata supplies Hugo's full base URL and Jekyll's base path and origin, including project prefixes and custom domains. The environment URL comes from deploy-pages output. Pin verified full commit SHAs with release comments for checkout 7.0.1, configure-pages 6.0.0, upload-pages-artifact 5.0.0, deploy-pages 5.0.1 and setup-ruby 1.321.0.

Read `/repos/{owner}/{repo}/pages`. Create confirmed absence with POST and exactly `{"build_type":"workflow"}`. Migrate legacy publishing with PUT. Never send `source`, local path or branch. Creation returns 201, updates return 204. Never delete Pages. A 404 alone does not prove absence. Prove access through an accessible public repository, classic `repo` scope in `X-OAuth-Scopes`, and an admin or maintain role. Environment creation and branch-policy writes require admin access. Fine-grained token grants remain unknown and skip Pages with insufficient scope. Skip private, unavailable and denied reads. Re-read creation conflicts once. Ordinary validation errors stop, and failed writes never report success.

Preflight availability and environment compatibility before dependent Pages changes. Create only `github-pages` when absent, with a custom deployment policy for the selected branch. Preserve secrets, reviewers, timers and unrelated patterns. Add an absent branch to an existing custom policy. If protected-branch-only rules exclude it, report the conflict without weakening protection. Never change repository-wide workflow permissions or bypass Actions policy. Report restrictions that block the required actions.

An omitted `cname` preserves the remote domain. An empty string clears it through API `cname: null`. A non-empty value is a DNS domain without scheme or path. No `CNAME` file is required. Set the domain through a subsequent update before DNS guidance. Enforce HTTPS when the certificate covers the effective domain and GitHub accepts enforcement. Pending DNS, domain verification and certificate issuance are pending states, not failed deployments. Re-read and retry on a later `alter`. Do not suppress unrelated 422 errors.

Show only remaining manual work. A subdomain uses CNAME target `<owner>.github.io`, without a repository path. Apex domains link GitHub's published DNS instructions. Ownership verification links account or organisation Pages settings and explains the TXT step. Account-level verification and DNS administration remain manual. A pending certificate tells the user to wait and rerun `tailor alter`.

Explicit `repository.homepage`, including an empty value, takes precedence. Otherwise replace the live homepage only when it equals this repository's GitHub URL. Use the effective custom-domain URL or GitHub's reported Pages URL. Preserve other values, including an empty live homepage. Track an inferred homepage separately from its value through config merging and round trips. The value-bound inline comment `# tailor: inferred homepage <URL>` marks an inferred value. Removing the comment or changing the URL makes the value explicit. Apply homepage changes only after successful Pages reconciliation, and never restore an inferred repository URL on later runs.

When enabled, append the escaped, anchored generator output rule to `.gitignore`: `/pages/public/` for Hugo or `/pages/_site/` for Jekyll with the default path. Static adds nothing. This Pages step is an additive exception to ordinary `.gitignore` protection. It can replace a final `.gitignore` symlink without following its target, then append to the new regular file. Preserve existing regular-file text and prior rules, avoid duplicate rule lines, and never untrack files. An explicit `.gitignore` mode of `never` skips the addition without inspection or a write. Add the rule after ordinary swatches so recut cannot remove it. Duplicate detection does not move an existing rule, so a later negation can still override that rule. Tailor does not resolve this pattern-order case.

This paragraph describes shipped behaviour. The [future adopted-section contract](#future-adopted-ignore-sections) will preserve an unadopted root and show a snippet instead of appending.

Insert Pages reconciliation after variables and before the licence, preserving other stage order. Return confirmed partial progress after failures. `baste` previews settings, workflow, environment, ignore and homepage changes without writes. `measure` remains local and excludes the development workflow from health checks. Its config comparison includes the registered Pages path, even when Pages is disabled. Authenticated `docket` already verifies the token with `GET /user`. Pages adds no requests to either inspection command. Disabled Pages never deletes sites, workflows or environments. Private Pages, paid features, self-hosted runners and general environment management remain out of scope.

**Repository Actions variables**: The optional top-level `variables` section is a sequence of `name` and `value` entries. These values are non-secret. Tailor creates missing declared variables and updates changed declared values. It leaves undeclared variables unchanged. Tailor never deletes or renames variables.

Names match `[A-Za-z_][A-Za-z0-9_]*`. The `GITHUB_` prefix is reserved, without case sensitivity. Tailor rejects duplicate names without case sensitivity. It adds no maximum name length and accepts the `RUNNER_` prefix. A difference in name casing alone causes no write.

Both fields must be YAML string scalars. Tailor rejects missing or null values, numbers, Booleans, nested values, unknown entry keys, malformed entries and a map instead of a sequence. Quoted strings, explicitly string-tagged scalars and block strings are valid. An explicit `""` is a valid empty value.

Tailor compares values byte-for-byte without trimming, case conversion or token substitution. Config output always double-quotes declared values. Write/load round trips preserve whitespace, newlines, quotes, backslashes and Unicode.

Tailor accepts at most 500 declarations and 48 × 1024 UTF-8 bytes per value. The byte limit is Tailor's binary interpretation of GitHub's documented 48 KB limit. GitHub enforces total repository capacity and concurrent changes. GitHub also limits organisation and repository variables to 256 KB combined per workflow run. Tailor does not query organisation variables to enforce that limit.

An omitted section or `variables: []` makes no variable requests. `fit` writes only a commented non-secret example with quoted values and an explicit empty value. It never reads live variables. Default merging and `--recut` preserve declarations without adding defaults. Secrets, organisation variables and environment variables are outside this feature.

Tailor reads every page of `GET /repos/{owner}/{repo}/actions/variables?per_page=30&page=N` before any variable write. The response must contain `total_count` and `variables`. A failed page or malformed response leaves no usable collection. Tailor never treats an incomplete list as proof that a variable is absent.

Missing variables use `POST /repos/{owner}/{repo}/actions/variables` with exactly `name` and `value`, including empty values. Changed variables use `PATCH /repos/{owner}/{repo}/actions/variables/{name}` with only `value` and the escaped live name. Successful responses are `201` for creates and `204` for updates. Repeated application makes no writes when declared values already match.

Variables run after labels and before the licence and swatches. Without repository context, Tailor skips variables with a warning. `measure` stays local and makes no variable requests.

Variable results follow labels and precede file results. They use the `variable.` prefix. `baste` previews creates and old/new value differences with quoted, escaped strings and makes no writes. `alter` reports each successful create or update. Skipped or failed writes never appear as successful.

List access failures skip variable management without writes. Individual write access failures skip the affected variable and continue. Rate limits, `422`, transport errors and other hard failures stop the command. A PATCH `404` is a hard error, not a reason to create the variable. After partial writes, errors include applied and remaining counts. Tailor does not retry writes automatically.

**Alteration Modes**:

- `always`: Tailor compares the embedded swatch content against the on-disk file on every `alter` run and overwrites if they differ. For `.tailor.yml` specifically, `always` means "migrate retired entries and append missing defaults" rather than "overwrite content", because `.tailor.yml` content is user-managed. The config is rewritten only when migration or default merging changes it
- `first-fit`: Tailor copies this file only if it does not already exist; never overwrites
- `never`: Tailor skips this swatch entirely. Tailor does not write or compare the destination. Use this mode to keep a swatch visible in the config without managing its destination

### Current `.gitignore` behaviour

`.gitignore` is a protected ordinary root. In ordinary swatch processing, an existing regular file or final symlink remains byte-for-byte unchanged under `always`, `first-fit`, and `--recut`. Tailor checks only the destination type. It does not read or hash a regular file, or follow a final symlink. A missing active destination with `always` or `first-fit` uses the managed writer with atomic no-clobber publication. A destination that appears during publication is preserved if it is a regular file or final symlink. A directory or special file is rejected.

Tailor preflights a configured, active `.gitignore` before repository context and authentication, then checks it again during ordinary swatch dispatch. A directory or special file stops the command before those remote checks or any mutation. `never` is an unconditional veto, so Tailor does not inspect or write `.gitignore`. The later Pages ignore step is the separate additive exception described above.

### Future adopted ignore sections

This section specifies a future contract. The current behaviour above remains authoritative until the parser, planner, one-writer integration, and migration tests ship. The [design document](design/ignore-sections.md) records implementation boundaries, rejected alternatives, recovery steps, and the full acceptance matrix.

Reserve `tailor:ignore:` for exact standalone marker pairs named `base`, `go`, and `pages`:

```gitignore
# tailor:ignore:base:start
# tailor:ignore:base:end
# tailor:ignore:go:start
# tailor:ignore:go:end
# tailor:ignore:pages:start
# tailor:ignore:pages:end
```

No marker means unadopted. Reject partial, duplicate, reversed, nested, inline, unknown, or whitespace-modified reserved markers before any local or remote mutation. A final end marker can omit its newline. Do not use the whole-file managed marker as section consent.

Tailor owns only bytes between one valid pair. Preserve marker bytes and all external bytes, including comments, blank lines, pattern order, duplicates, mixed line endings, and final-newline state. Render each changed body with the start marker's newline. Limit both input and planned output to 1 MiB (1,048,576 bytes). Reject unreadable or oversized input.

Put sections in `base`, `go`, `pages` order only when creating a root. Project rules follow. Keep adopted sections in their existing positions, warn about earlier project rules, and never move or deduplicate patterns. Missing sections in an existing root require manual adoption, including when another section is adopted.

The effective swatch scope is the value after default merging. Default merging can restore an omitted swatch entry, so `never` is the durable opt-out.

| Effective `.gitignore` scope | Missing root | Existing root | Inspection |
| --- | --- | --- | --- |
| `always` | Create `base` and explicitly enabled sections. | Reconcile adopted sections only. | Validate the root. |
| `first-fit` | Create `base` and explicitly enabled sections. | Reconcile adopted sections only. | Validate the root. |
| Either active mode with `--recut` | Same action as its normal mode. | Same ownership limits as its normal mode. | Validate the root. |
| Omitted | Do not create. | Reconcile existing adopted sections only. | Inspect only an existing root. |
| `never` | Do nothing. | Do nothing. | Do not inspect. |

`always`, `first-fit`, and recut do not grant ownership. Omitted scope prevents missing-root creation but does not revoke consent from existing markers. `never` overrides all declarations.

| Section | Declaration | Adopted body | Missing section in existing root |
| --- | --- | --- | --- |
| `base` | Active or omitted scope | Replace with fixed embedded base rules. | Preserve the file and suggest the exact pair. |
| `base` | `never` | Do not inspect or write. | Do not inspect or write. |
| `go` | `languages.go: true` | Replace the body with only `*.test`. | Preserve the file and suggest the exact pair. |
| `go` | `languages.go: false` | Empty the body and retain markers. | Preserve the file. |
| `go` | `languages.go` absent | Preserve the body. | Preserve the file. |
| `pages` | Enabled Hugo or Jekyll, and Pages available | Replace with the escaped output rule and preview removed exclusions. | Preserve the file and suggest the exact pair. |
| `pages` | False, absent, static, unavailable, or skipped | Preserve the body. | Preserve the file. |

The initial Go body contains exactly one rule, `*.test`. It contains no executable-name or coverage-profile patterns.

Never infer language selection. A permitted missing root includes `base` and each explicitly enabled optional section. False or absent optional declarations do not create a section.

Later Git rules can override managed rules. A negation cannot re-include a file while an ancestor directory remains excluded, so users must re-include the ancestor first. Historical rules and duplicates outside markers stay unchanged and can keep a path ignored after managed removal.

The future Pages path replaces the current append writer. An unadopted existing root receives an adoption snippet, not an appended rule. Static, false, absent, unavailable, and skipped Pages make no Pages-section change. The migration does not remove historical appended rules.

Build one rooted snapshot and complete plan before any local or remote mutation. One writer must replace ordinary ignore dispatch and Pages appending. Recheck destination identity, type, and bytes before publication, and report drift as a conflict without silent replanning. Preserve final symlinks and request manual action. Reject linked parents, directories, special files, unreadable files, and oversized files.

Use an exclusive sibling temporary file, file sync, close, rename, and directory sync. Missing-root publication must not clobber a destination that appears. Snapshot checks provide compare-and-swap discipline, not an atomic filesystem compare-and-swap. An unrelated writer can change the destination between the final check and rename. Atomicity covers one file, not remote operations or the complete run.

**Default Alteration Modes**:

| Swatch | Default mode |
|---|---|
| `.gitignore` | `first-fit` |
| `.envrc` | `first-fit` |
| `SECURITY.md` | `always` |
| `CODE_OF_CONDUCT.md` | `always` |
| `CONTRIBUTING.md` | `always` |
| `SUPPORT.md` | `always` |
| `.github/FUNDING.yml` | `first-fit` |
| `.github/ISSUE_TEMPLATE/bug_report.yml` | `always` |
| `.github/ISSUE_TEMPLATE/feature_request.yml` | `always` |
| `.github/ISSUE_TEMPLATE/config.yml` | `first-fit` |
| `.github/pull_request_template.md` | `never` |
| `.github/dependabot.yml` | `first-fit` |
| `.github/workflows/tailor-pages.yml` | `always` |
| `pages/index.html` | `first-fit` |
| `pages/style.css` | `first-fit` |
| `pages/theme.js` | `first-fit` |
| `pages/icon.svg` | `first-fit` |
| `wiki/Home.md` | `first-fit` |
| `wiki/_Sidebar.md` | `first-fit` |
| `wiki/_Footer.md` | `first-fit` |
| `.github/workflows/tailor-wiki.yml` | `always` |
| `justfile` | `first-fit` |
| `cubic.yaml` | `first-fit` |
| `flake.nix` | `first-fit` |
| `.shellcheckrc` (only when `languages.shell: true`) | `first-fit` |
| `.editorconfig` (only when `languages.shell: true`) | `first-fit` |
| `.oxlintrc.json` (JavaScript enabled through either spelling) | `first-fit` |
| `.prettierrc.json` (JavaScript enabled through either spelling) | `first-fit` |
| `.prettierignore` (JavaScript enabled through either spelling) | `first-fit` |
| `.golangci.yml` (only when `languages.go: true`) | `first-fit` |
| `.goreleaser.yaml` (only when `languages.go: true`) | `first-fit` |
| `.github/workflows/build-go.yml` (only when `languages.go: true`) | `first-fit` |
| `.github/workflows/tailor-vendor-hash.yml` (only when `languages.go: true`) | `always` |
| `Dockerfile` (only when `languages.go: true`) | `first-fit` |
| `.tailor.yml` | `always` |

**Swatch Categories**: Each swatch is designated either `health` or `development`. This designation is an internal attribute used by `measure` to scope its file presence checks.

**Health swatches** (community health files tracked by GitHub):

- `LICENSE` (fetched via the GitHub REST API `GET /licenses/{id}`, not an embedded swatch)
- `SECURITY.md`
- `CODE_OF_CONDUCT.md`
- `CONTRIBUTING.md`
- `SUPPORT.md`
- `.github/FUNDING.yml`
- `.github/ISSUE_TEMPLATE/bug_report.yml`
- `.github/ISSUE_TEMPLATE/feature_request.yml`
- `.github/ISSUE_TEMPLATE/config.yml`
- `.github/pull_request_template.md`
- `.github/dependabot.yml`

**Development swatches** (dev environment and project tooling):

- `.github/workflows/tailor-pages.yml` (only when Pages is enabled)
- `wiki/Home.md` (only when wiki publishing is enabled)
- `wiki/_Sidebar.md` (only when wiki publishing is enabled)
- `wiki/_Footer.md` (only when wiki publishing is enabled)
- `.github/workflows/tailor-wiki.yml` (only when wiki publishing is enabled)
- `.gitignore`
- `.envrc`
- `flake.nix`
- `justfile`
- `.shellcheckrc`
- `.editorconfig`
- `.oxlintrc.json`
- `.prettierrc.json`
- `.prettierignore`
- `ruff.toml`
- `pyrightconfig.json`
- `.golangci.yml`
- `.goreleaser.yaml`
- `.github/workflows/build-go.yml`
- `.github/workflows/tailor-vendor-hash.yml`
- `Dockerfile`
- `cubic.yaml`
- `.tailor.yml`

#### Static Pages links

`pages.links` manages optional connection icons for `generator: static` only. Non-empty values with Hugo or Jekyll are validation errors. An omitted generator means static.

```yaml
pages:
  enabled: true
  generator: static
  links:
    website: https://example.com
    mastodon: https://fosstodon.org/@example
    email: hello@example.com
    feed: https://example.com/feed.xml
```

The supported keys are `website`, `x`, `bluesky`, `mastodon`, `discord`, `matrix`, `irc`, `telegram`, `slack`, `linkedin`, `youtube`, `twitch`, `podcast`, `instagram`, `pixelfed`, `tiktok`, `peertube`, `steam`, `itchio`, `patreon`, `github_sponsors`, `kofi`, `forum`, `email`, and `feed`. Use full HTTPS URLs without credentials. `email` takes a bare address without mail headers. Icons follow the key order in `pages.links`. Tailor preserves this order when it writes the config. Empty strings add no icon. Unknown keys, nulls and non-string values are rejected.

Put these markers on separate lines inside the footer of `<pages.path>/index.html`:

```html
<!-- tailor:links:start -->
<!-- tailor:links:end -->
```

Tailor owns only the content between the markers. It replaces that content with labelled icon links and preserves all other bytes, including under `--recut`. Missing, repeated, reversed or inline markers stop preflight before local or remote writes. The input must be a regular file no larger than 1 MiB, with no symlinked parents. The output also stays within that limit.

Omit `links` to leave the page untouched. Use `links: {}` or all-empty values to clear the marked section. New configs include Martin Wimpress’s published links from <https://wimpysworld.link/>. Services without a matching personal URL stay empty. Default merging never adds these links to existing configs and preserves explicit declarations, including an empty mapping. Disabled Pages leaves links unmanaged. A skipped Pages setup also skips the links update. `baste` reports `would overwrite` for a changed page without writing; `alter` reports `overwritten`. Repeated application makes no change. An empty mapping with Hugo or Jekyll has no effect.

The generated section includes its own minimal layout and CSS masks, so it needs no JavaScript or project-specific icon classes. It uses pinned Simple Icons 16.30.0 and Octicons 19.36.0 CDN URLs. Slack and LinkedIn use generic organisation and briefcase icons. Other service links use brand icons; website, irc, podcast, forum, email and feed use generic icons. GitHub navigation stays separate from these optional connections.

#### Static Pages starter

When Pages is enabled with `generator: static`, Tailor creates a starter in a missing or empty `pages.path` (default `pages`). The four embedded sources are `pages/index.html`, `pages/style.css`, `pages/theme.js` and `pages/icon.svg`. Their destination names stay fixed beneath `pages.path`.

The starter uses the default azure theme from µCSS 1.4.9 (`@digicreon/mucss@1.4.9/dist/mu.css`), Work Sans and Fira Code, with pinned CDN dependencies. Custom presentation uses µCSS theme variables for light, dark and system modes. A labelled native selector lets visitors choose System, Light or Dark. System follows live operating system changes and clears the stored override. Explicit choices persist when browser storage is available. Theme colour metadata uses the matching µCSS page background. Without JavaScript, the selector stays hidden and the site follows the operating system. The skip link moves focus to `main`, where a compact marker on the first heading replaces the full-container outline. It needs no build step. Edit the HTML for your introduction, features and installation instructions. Replace `icon.svg` to use your project icon. One icon supplies the header, footer and favicon.

`pages/icon.svg` is also the canonical project icon path across repositories, including repositories with Pages disabled, so `README.md` and Haberdasher package pages can reuse it consistently. Store a real, self-contained square (`1:1`) SVG with an explicit `viewBox` that reads clearly on both light and dark surfaces, or a square `pages/icon.png` fallback when a project uses a photographic or raster mark. Never use a symlink, because GitHub's Contents API returns symlink target text rather than file bytes and Windows checkouts break symlinks.

The starter includes optional examples for a three-slide CSS scroll-snap gallery, a screenshot with a caption, a lazy YouTube embed and a native HTML FAQ. The gallery uses keyboard-accessible links without automatic rotation. Video playback is user-initiated. Users edit or remove these sections directly in HTML, with no additional configuration fields.

Store examples use publisher-hosted graphics for App Store, Google Play, Mac App Store, Microsoft Store, Snap Store, Flathub, Steam and itch.io. They preserve the original colours and proportions and contain no placeholder product links. Users add their own product URLs. These remote graphics are not embedded swatches or pinned dependencies.

Tailor substitutes the repository name, configured description and repository URLs only when it creates the starter. The copyright year is dynamic. Edit the copyright holder in the footer. No author identity is inferred from the repository owner.

The starter files default to `first-fit`. Tailor never replaces an existing site with starter content, including with `--recut` or `always`. It updates only the opted-in marked sections. A non-empty directory without `index.html` remains an error. Missing assets in an existing site are not added. If any required starter file uses `never`, creation stops before writes. Supply an existing site to use that mode.

`baste` reports all four proposed files without writing them. Disabled or skipped Pages creates no files. Hugo and Jekyll do not use this starter. The starter sources are excluded from generic swatch processing and use the Pages stage instead.

#### Static Pages navigation

Static sites can opt into repository navigation with one pair of standalone `<!-- tailor:navigation:start -->` and `<!-- tailor:navigation:end -->` markers. These enclose list items inside the header navigation list. No markers leaves navigation unmanaged. Partial, repeated, reversed or inline markers stop preflight before writes.

Render the README link first, using `?tab=readme-ov-file`. When `repository.has_wiki` is true, label the README `Overview` and append `Documentation` pointing to `/wiki`. Otherwise, label the README `Documentation`. When `repository.has_discussions` is true, append `Discussions` pointing to `/discussions` after both documentation links. Always append `Download` pointing to `/releases` in the header. Omitted or false flags omit the corresponding feature link. Build URLs from the repository that Tailor manages.

Navigation is independent of `pages.links` and needs no new configuration field. Both marked sections share one page result and write. Preserve all bytes outside the sections, enforce the existing input and output limits, and keep previews read-only. Disabled or skipped Pages and Hugo or Jekyll sites receive no navigation changes.

The footer uses `<!-- tailor:footer-navigation:start -->` and `<!-- tailor:footer-navigation:end -->` inside its Resources list. It follows the same README, Wiki and Discussions order. Append `Support` linking to `/blob/HEAD/SUPPORT.md` when either Wiki or Discussions is disabled or omitted. Hide Support only when both are enabled. Releases stays in the separate Project list.

The optional `<!-- tailor:license:start -->` and `<!-- tailor:license:end -->` markers enclose the footer licence list item. Render its label as `License` and its URL as the managed repository URL plus `?tab=<license>-1-ov-file`. URL-encode the configured identifier. An empty `license` or `none` clears this section. Unmarked links stay unchanged. Apply the same preflight, preview and file-preservation rules as navigation, with one shared page write.

### Social Assets

Social assets are opt-in and follow Tailor's three-state lifecycle (`true`, `false`, or omitted).

```yaml
social:
  enabled: false
  theme: dark
  accent: ""
  background: ""
  platforms: ""
  og:
    output: pages/og.png
    include_preview: false
    image: ""
    terminal: []
  readme:
    header: true
    preferred_links: []
    community: auto
    packages: []
    stats: true
    star_history:
      enabled: true
      min_stars: 25
      min_days: 30
    sponsors: auto
    demo: true
    contributors: true
    footer: true
  live:
    branch: social-assets
    schedule: "0 4 * * *"
```

An omitted `social` section, an empty mapping, or an absent `enabled` key leaves social assets untouched. Setting `social.enabled: true` activates managed fragments, workflow management, static SVG generation, and README marker updates. Setting `social.enabled: false` removes only the owned `nix/og.nix`, `just/og.just`, and `.github/workflows/tailor-social.yml` files, and preserves authored assets and README files. Default merging never adds an absent `social` section and never sets an omitted `social.enabled` key.

Project title, tagline, and icon are inherited rather than duplicated in `.tailor.yml`. Tailor reads the title from the repository name, the tagline from `repository.description` with trailing emoji removed, and the icon from `pages/icon.svg` or `pages/icon.png`.

#### Storage model

Social assets separate the Open Graph preview image from the README SVG suite:

- `pages/og.png` (default `social.og.output`) lives on the default branch (`main`) and is generated locally with `just og`. Oversized demo images (`> 512 KiB`) also stay on `main` as relative `<img src="pages/demo.webp">` (or `pages/demo-still.png`) fallbacks.
- All 10 README SVG sets (`hero`, `link-*`, `community`, `stats`, `pkg-*`, `sponsors`, `demo`, `stars`, `contributors`, and `footer`) live on an orphan branch (default `social-assets`). `.github/workflows/tailor-social.yml` regenerates both static and live SVGs (`tailor social --static --live --output-dir ...`) on `social.live.schedule`, `workflow_dispatch`, and pushes to `main` touching `.tailor.yml`, `pages/style.css`, `pages/icon.*`, `pages/demo.*`, or `.github/workflows/tailor-social.yml`. The workflow pushes only to the orphan branch and never commits or pushes to protected `main`.
- When a GitHub repository owner and name are known, `README.md` links all 10 SVG sets to `https://raw.githubusercontent.com/<owner>/<repo>/<ref>/<name>-{dark,light}.svg` (where `<ref>` is `--assets-sha` when set, else `social.live.branch`, else `social-assets`). Relative `<pages.path>/social/<name>-{dark,light}.svg` paths are used only as a fallback for local repositories without a GitHub remote.

#### Open Graph preview image (`og.png`)

The generated Open Graph image is `1280 x 640` pixels, keeps all content inside a `1120 x 520` safe zone, and stays below `1 MB`. `social.og.output` defaults to `pages/og.png` and must be a safe project-relative `.png` path. `social.og.include_preview` defaults to `false`. When enabled, the card can show a project-relative screenshot from `social.og.image` (`.png`, `.webp`, `.jpg`, `.jpeg`, or `.avif`) or up to 8 terminal lines from `social.og.terminal` (at most 80 characters each, with no control characters).

`pages/og.png` is generated by project tooling and is not registered in the swatch registry. Tailor's static `pages/index.html` starter includes Open Graph and Twitter Card meta tags that reference `og.png`.

#### Pure-Go README SVG suite and marker blocks

Tailor generates dark and light SVG pairs in pure Go without external browser dependencies for README presentation:

- Hero banner (`hero-dark.svg`, `hero-light.svg`) controlled by `social.readme.header`.
- Preferred link pills controlled by `social.readme.preferred_links` (up to 4 unique keys from `pages.links`).
- Community banner controlled by `social.readme.community` (`auto`, `none`, `discord`, `telegram`, `matrix`, `slack`, `irc`, `forum`, or `discussions`).
- Haberdasher package tiles controlled by `social.readme.packages` (unique entries from `apt`, `rpm`, `pkg`, `apk`, `flatpak`, `brew`, `scoop`, and `nix`).
- Live 4-column project health strip (`stats-dark.svg`, `stats-light.svg`) showing `Commits`, `Issues` (open and closed), `Pull Requests` (merged and open), and `Established` (month and year), linking to `/pulse`, controlled by `social.readme.stats` (Boolean, default `true`).
- Live animated star history chart (`stars-dark.svg`, `stars-light.svg`) controlled by `social.readme.star_history` (`enabled`, `min_stars >= 0`, `min_days >= 0`). The chart animates a racing yellow star along the growth curve, triggers an apex burst at the peak, and resets with a rope-collapse animation. Below `min_stars` or `min_days`, Tailor renders a themed "Star this repository" CTA card with drifting stars instead.
- Sponsors banner controlled by `social.readme.sponsors` (`auto`, `true`, or `false`).
- Framed demo showcase (`demo-dark.svg`, `demo-light.svg`) controlled by `social.readme.demo` (Boolean, default `true`). When `demo.webp` or `demo-still.png` is `<= 512 KiB`, Tailor embeds it inside a themed window-chrome SVG. Larger files fall back to a plain `<img>` element.
- Live floating-balloon contributors banner (`contributors-dark.svg`, `contributors-light.svg`) controlled by `social.readme.contributors` (Boolean, default `true`). It renders inline human-only contributor avatars (bots excluded) with a thank-you message and links to `/graphs/contributors`.
- Slim "Fitted by Tailor" footer banner (`footer-dark.svg`, `footer-light.svg`) controlled by `social.readme.footer` (Boolean, default `true`). It links to `https://tailor.wimpys.world` and sits last at the bottom of `README.md`, below `contributors`.

Tailor updates only content between explicit standalone `<!-- tailor:social-<name>:start -->` and `<!-- tailor:social-<name>:end -->` marker pairs in `README.md`, and preserves all surrounding authored prose. Supported marker names are `header`, `links`, `community`, `stats`, `packages`, `sponsors`, `demo`, `stars`, `contributors`, and `footer`. Place `<!-- tailor:social-demo:start -->` and `<!-- tailor:social-demo:end -->` in the Quick start section. Always place `<!-- tailor:social-footer:start -->` and `<!-- tailor:social-footer:end -->` last at the bottom of `README.md`, linking to `https://tailor.wimpys.world`.

#### Subcommand, managed files, and measurement

- The `tailor social` subcommand renders static and live social SVGs and updates declared README marker blocks.
- When `social.enabled: true`, Tailor manages `nix/og.nix` and `just/og.just` for local Open Graph card rendering, and `.github/workflows/tailor-social.yml` using `social.live.branch` and the 5-field cron expression in `social.live.schedule` (default `0 4 * * *`). The workflow runs `tailor social --static --live --output-dir ...` on schedule, `workflow_dispatch`, and theme, config, icon, or demo pushes to the default branch, pushes all README SVGs only to `social.live.branch`, and never commits or pushes to protected `main`.
- `tailor measure` validates an existing `og.png` at the configured output path, checking that its dimensions are `1280 x 640` or `1200 x 630` and that its size is under `1 MB`.

## Commands

Commands divide into three categories: bootstrap commands, which create the project and initial configuration; apply commands, which read `.tailor.yml` and modify project files; and inspection commands, which check the project without modifying anything.

**Bootstrap commands**: `fit`
**Apply commands**: `alter`
**Inspection commands**: `baste`, `measure`, `docket`

### Output formats

`--format=auto` is the default. On terminal standard output with `TERM` other than `dumb`, it selects the terminal layout. Pipes, redirected streams, and `TERM=dumb` use border-free concise reports. Explicit `--format=plain` selects the legacy result rows documented below. Their order, escaping, streams, partial-write reporting, and exit codes stay unchanged. Guidance uses inspection-based instructions. Plain output has no ANSI or cursor controls. Help, version, parse errors, warnings, and fatal errors keep their existing streams and formats.

Concise output uses typed results, notices, ordered guidance, and summary totals. Results record domain, category, outcome, action, name, before and after values, reason, and provenance. The renderer does not infer status from display text.

Reports show command and context, the command's preview or execution mode, notices, attention, changes, and totals. Default reports hide preserved, excluded, and unchanged details, except for identity details in `docket`. `--verbose` shows every result.

The terminal layout uses a command header, context, and a mode badge. Attention appears first under `Needs attention`. Default changes appear under `Proposed changes` for `baste`, or `Results` for other commands. `Reapply requests` has a separate panel and count, outside the alteration count. `docket` shows unchanged identity results under `Identity`. Panels have one frame depth. Default rows use readable names and domain headings, with category qualifiers where needed. Verbose reports put totals below the mode badge, without repeated totals at the end. Domains with changes precede matching-only domains. Within each domain, results appear once under proposed, applied, created, reapply, matching, preserved, and excluded headings, in that order. Preserved and excluded results share each reason once, followed by their paths. Reasons use lexical order, with source order retained within each reason. Ruleset parameters use qualified subsection headings and exact leaf identifiers. Matching values have no unchanged-value arrow. Preserved and excluded totals have no reason breakdown in the terminal layout.

Border-free concise reports group results by outcome and use provenance-qualified names. Preserved and excluded totals include reason counts. Both layouts wrap prose without splitting backtick commands or long paths. Source snippets retain indentation and complete lines. Terminal widths below 60 columns use labelled sections without frames. Oversized result rows use a labelled detail block outside their domain frame. The frame retains a readable reference to that block. Typed list values wrap between items, never within an item. Exact keys, paths, commands, and indented source snippets stay complete, without truncation. Oversized guidance stays unboxed. A planned reapply request shows `would reapply`, the value, and the exact reason without an unchanged-value arrow.

Preservation means that policy keeps an existing item, such as a first-fit file, protected root, or unowned Dependabot file. Exclusion means that management is disabled, such as `never` or inactive Dependabot management. Neither outcome is an actionable blocker by itself. Ownership conflicts and access or setup blockers appear under attention.

Guidance uses deduplicated action blocks ordered by their explicit order value, with final advice last. Equal order values retain input order. Source numbering stays intact without an extra numbered wrapper. Required manual edits or verification steps replace generic final advice. The terminal layout puts required guidance or final advice in `Next`. Optional and informational guidance follow `Next` under `Additional guidance` and do not suppress the next action. Missing MCP entries include their location, a copyable provider snippet, and a preview/restart check. Dependabot adoption is optional. When `.tailor.yml` does not list an active default swatch whose default mode is `always`, optional guidance names it. An entry with `always` uses the file, and an entry with `never` hides the guidance. The `.tailor.yml`, Pages, and wiki workflow swatches are exempt. Default concise output shows only the first line of multiline optional guidance and a command-specific verbose hint. `--verbose` shows the full adoption steps and safeguards, including backup, template review, explicit Go state, exact-marker, alternate-path, preview, and approval steps. Legacy plain reports append the same state-aware guidance.

Colour does not carry meaning. The terminal layout uses the user's palette without background queries. Identity and suggested commands use palette index 5, changes use 6, attention uses 3, and reapply requests use 4. Matching-only domain frames use palette index 2. Every frame has a non-grey semantic accent when colour is enabled. Matching, preserved, and excluded values use normal-weight supporting text in the terminal's foreground, without faint intensity. Explicit backtick spans and indented guidance commands or source snippets receive code highlighting. Backtick delimiters remain visible, including in monochrome output.

`--color=auto|always|never` controls colour on capable terminals only. `NO_COLOR` disables automatic colour without changing the terminal layout, while `always` overrides it. `--color=never` also retains the layout. Locale detection checks `LC_ALL`, then `LC_CTYPE`, then `LANG`. Without a UTF-8 locale, frames and transition arrows use ASCII characters. Redirected output, `TERM=dumb`, and `--format=plain` have no colour, including with `--color=always`. Tailor escapes control characters in presentation fields before styling them.

`--quiet` prints totals, attention details, notices, and essential manual edits or verification steps. It omits optional and informational guidance, and routine final advice without attention. Quiet takes precedence over verbose and selects concise output even with `--format=plain`. Warnings and fatal errors remain on standard error. `--no-progress` disables live progress without changing final output. `--format=plain` disables progress regardless of the other flags.

### Progress

`fit`, `baste`, `alter`, `measure`, and `docket` publish typed stage events around meaningful local and GitHub operations. An automatic-format command on capable terminals writes one inline Bubble Tea display to standard error and never enters the alternate screen. Stage text appears promptly. The spinner starts only after the active stage lasts about 300 milliseconds. Tailor uses one indeterminate spinner because the GitHub request count can change. Tailor does not show a percentage unless planning supplies a fixed total.

The live display contains at most three lines and stops before final standard output. Tailor suspends the display around warnings and errors, then redraws the active stage. Non-terminal standard error, `TERM=dumb`, `--format=plain`, and `--no-progress` emit no animation or cursor controls. Verbose mode retains the same delayed spinner and emits no append-only stage records. Non-terminal verbose reports emit no progress records. Durable command results use standard output. Warnings and fatal errors use standard error.

### `fit <path>`

By default, `fit` creates a project directory and writes `.tailor.yml` from the embedded `swatches/.tailor.yml` defaults, including for existing projects. Only repository `description` and `homepage` come from GitHub. Pass `--import` on an existing repository checkout to populate `.tailor.yml` from live GitHub settings instead of embedded defaults. `fit` does not copy swatch files or apply settings. After `fit`, change into `<path>`, review `.tailor.yml`, and run `baste` before `alter`.

Without `--import`, the defaults can disable an existing wiki, Code Quality and immutable releases, and replace an existing `Tailor` ruleset when `alter` applies them. Edit the generated config before `alter` to preserve different settings, or run `fit <path> --import` to start from live GitHub state. Topics stay unmanaged under default `fit` because the embedded defaults omit them.

The default swatch set contains 37 registered destinations:

- `.github/workflows/tailor-pages.yml`
- `pages/index.html`
- `pages/style.css`
- `pages/theme.js`
- `pages/icon.svg`
- `wiki/Home.md`
- `wiki/_Sidebar.md`
- `wiki/_Footer.md`
- `.github/workflows/tailor-wiki.yml`
- `.github/dependabot.yml`
- `.github/FUNDING.yml`
- `.github/ISSUE_TEMPLATE/bug_report.yml`
- `.github/ISSUE_TEMPLATE/feature_request.yml`
- `.github/ISSUE_TEMPLATE/config.yml`
- `.github/pull_request_template.md`
- `SECURITY.md`
- `CODE_OF_CONDUCT.md`
- `CONTRIBUTING.md`
- `SUPPORT.md`
- `justfile`
- `.shellcheckrc`
- `.editorconfig`
- `.oxlintrc.json`
- `.prettierrc.json`
- `.prettierignore`
- `ruff.toml`
- `pyrightconfig.json`
- `.golangci.yml`
- `.goreleaser.yaml`
- `.github/workflows/build-go.yml`
- `.github/workflows/tailor-vendor-hash.yml`
- `Dockerfile`
- `flake.nix`
- `.gitignore`
- `.envrc`
- `cubic.yaml`
- `.tailor.yml`

A `license` key is included in `.tailor.yml` by default (`license: BlueOak-1.0.0`). Use `--license=<id>` to select a different licence or `--license=none` to opt out entirely.

`--license=<id>` records the licence identifier in `.tailor.yml`. Defaults to `BlueOak-1.0.0` if not specified. `--license=none` records `license: none`, opting out of licence creation. The identifier is used to fetch licence text via the GitHub REST API (`GET /licenses/{id}`) at `alter` time; any licence supported by the GitHub API is valid. `fit` does not validate the identifier - validation is deferred to `alter`.

`--description=<text>` sets the `description` field in the `repository` section of `.tailor.yml`, overriding any value from GitHub. `fit` does not apply the description - it is applied at `alter` time.

`--import` imports live GitHub repository settings into a new `.tailor.yml` instead of populating managed GitHub sections from the embedded defaults.

**Repository settings resolution at `fit` time**: `fit` detects repository context by querying GitHub remotes in `<path>`. If a GitHub remote exists, the project has repository context. If no remote is found, no repository context exists. Repository context detection reads git remotes (via `go-gh`), so `git` must be present when a GitHub remote exists - which is always the case in practice, since the remote implies a git repository.

When several remotes exist, Tailor prefers `origin`, then `github`, then `upstream`, then any other remote. This deliberately reverses the gh CLI order: Tailor manages the repository the user administers and pushes to, so in a fork clone the fork (`origin`) wins over the parent (`upstream`). A default repository recorded by `gh repo set-default` (the `remote.<name>.gh-resolved` git config) overrides this priority. This selection applies to every command that uses repository context (`fit`, `alter`, `baste`, `docket`).

Without `--import`, default `fit` behaviour is unchanged. When repository context exists, `fit` reads `GET /repos/{owner}/{repo}` and copies only `description` and `homepage`, exactly, including empty strings. An explicit `--description` overrides the GitHub description. Empty metadata does not trigger a fallback to the repository name or URL. Non-empty imported homepages retain the inferred marker for the Pages safeguards described above. An imported empty homepage stays explicit and unchanged by Pages.

All other managed settings come from the embedded defaults. Default `fit` makes no import-only reads for security features, Actions workflow permissions, immutable releases, CodeQL, Code Quality, the `Tailor` ruleset, labels, or variables. When no repository context exists, `description` defaults to the project directory name unless `--description` is explicit, and `homepage` stays omitted. `alter` applies declared settings regardless of their source.

**Live-state import (`--import`)**:

- **Preconditions**: `<path>` must already exist and be a directory, with a detected GitHub remote using the remote priority above, valid GitHub authentication for the repository host (`GET /user`), and no existing `.tailor.yml`. `--import` does not create directories. If `<path>` does not exist or is not a directory, `fit` fails with a directory access error before any write. If `<path>` has no GitHub remote, `fit` exits with `--import requires a GitHub repository remote in <path>`. If `.tailor.yml` already exists, `fit` exits with `.tailor.yml already exists at <path>; edit it directly to change swatch configuration`.
- **Imported live endpoints**: `fit --import` calls the ten existing GitHub read clients in `internal/gh/`:
  1. Repository settings (`ReadRepoSettings`): `GET /repos/{owner}/{repo}` (repository fields, `topics`, and `security_and_analysis` when admin access is present), `GET /repos/{owner}/{repo}/actions/permissions/workflow`, `GET /repos/{owner}/{repo}/private-vulnerability-reporting`, `GET /repos/{owner}/{repo}/vulnerability-alerts`, and `GET /repos/{owner}/{repo}/automated-security-fixes`.
  2. Immutable releases (`ReadImmutableReleases`): `GET /repos/{owner}/{repo}/immutable-releases` (with the admin-verified `404`-as-disabled probe).
  3. Actions policy (`ReadActionsPolicy` with selected actions): `GET /repos/{owner}/{repo}/actions/permissions` and, when `allowed_actions` is `selected`, `GET /repos/{owner}/{repo}/actions/permissions/selected-actions`.
  4. Actions artifact and log retention (`ReadActionsRetention`): `GET /repos/{owner}/{repo}/actions/permissions/artifact-and-log-retention`.
  5. Fork pull request contributor approval (`ReadForkPRContributorApproval`): repository visibility via `GET /repos/{owner}/{repo}` (skipping private repositories as unavailable) and `GET /repos/{owner}/{repo}/actions/permissions/fork-pr-contributor-approval`.
  6. Code scanning default setup (`ReadCodeScanningSetup`): `GET /repos/{owner}/{repo}/code-scanning/default-setup`.
  7. Code Quality setup (`ReadCodeQualitySetup`): `GET /repos/{owner}/{repo}/code-quality/setup`.
  8. Branch ruleset (`ReadTailorRuleset`): `GET /repos/{owner}/{repo}/rulesets?per_page=100&includes_parents=false&targets=branch` and, when a repository-owned branch ruleset named `Tailor` exists, `GET /repos/{owner}/{repo}/rulesets/{ruleset_id}?includes_parents=false`.
  9. Labels (`ReadLabels`): paginated `GET /repos/{owner}/{repo}/labels`.
  10. Repository Actions variables (`ReadVariables`): paginated `GET /repos/{owner}/{repo}/actions/variables`.

  `license`, `swatches`, `languages`, `mcp`, `pages`, and `social` retain the embedded defaults (with `--license` overriding `license`). Non-`Tailor` rulesets, classic branch protection, secrets, Pages, Wiki, local languages, and MCP settings are not imported.
- **Omitted sections without fallback**: `fit --import` clears the embedded defaults for all eight live-imported sections (`repository`, `immutable_releases`, `actions`, `code_scanning`, `code_quality`, `ruleset`, `labels`, and `variables`) before applying live values. Any section or field that is absent on GitHub, blocked by insufficient scope (`403`/`404` on sub-endpoints or omitted `security_and_analysis` or `bypass_actors`), unavailable (such as CodeQL, Code Quality, rulesets, or fork pull request approval on a private repository), or dropped during validation stays omitted instead of falling back to embedded defaults. `--description` still overrides the live GitHub description, and a non-empty imported `homepage` keeps the inferred homepage marker for Pages safeguards (while an empty imported `homepage` stays explicit). Both `code_scanning` and `code_quality` write `languages: []` when imported, or are omitted when skipped or invalid. Empty `labels` or `variables` lists omit those sections, and `repository` or `actions` is omitted when no fields remain.
- **Unimportable-value filtering and warnings**: Tailor prints one `warning: <reason>` line to `stderr` for each skipped section, dropped field, or skipped item:
  - `repository`: omits `description` or `homepage` with a warning when it contains control characters (unless `--description` supplies `description`), omits empty enum strings silently (`squash_merge_commit_title`, `squash_merge_commit_message`, `merge_commit_title`, `merge_commit_message`, `default_workflow_permissions`, `secret_scanning`, `secret_scanning_push_protection`, and `secret_scanning_non_provider_patterns`), omits unsupported non-empty enum values with a warning, and omits `topics` with a warning if topic validation fails.
  - `actions`: omits `allowed_actions` and selected-action fields (`github_owned_allowed`, `verified_allowed`, `patterns_allowed`) silently when `enabled` is `false` or `allowed_actions` is empty. When reading `selected-actions` fails with insufficient scope, omits `allowed_actions` and all three selected-action fields (with the access warning). Omits `allowed_actions` and selected-action fields with a warning when `allowed_actions` is `selected` and selected-action fields are incomplete or `patterns_allowed` contains control characters, or when `allowed_actions` has an unsupported value. Omits `artifact_and_log_retention` with a warning when `days` is missing or outside 1 to 90. Omits `fork_pr_contributor_approval` with a warning when `approval_policy` is missing, unsupported, or unavailable.
  - `code_scanning` and `code_quality`: omit the section with a warning when `state` is missing or validation fails.
  - `ruleset`: omits the section with a warning when it fails `ValidateRuleset` or `ValidateCompleteRuleset` (for example `enforcement: evaluate`, which is Enterprise-only).
  - `labels`: validates each live label with Tailor's label rules (including non-empty description, valid hex colour, length limits, and case-insensitive uniqueness) and the 1000-label limit, omitting invalid or excess entries individually with one warning per label while keeping valid labels.
- **Hard errors**: Rate limits (`429` or rate-limit `403`), network errors, HTTP `5xx` responses, and other non-access read errors stop `fit --import` immediately and return the error without writing `.tailor.yml`.
- **Interaction with `MergeDefaults`**: A newly fitted `.tailor.yml` sets its own swatch entry to `alteration: always`. On a subsequent `tailor baste` or `tailor alter`, `MergeDefaults` restores absent sections and nil fields that have built-in defaults (`repository` fields other than `description`, `homepage`, and `topics`, `actions` core fields and `fork_pr_contributor_approval`, `code_scanning`, `code_quality`, `ruleset`, and an absent or empty `labels` section) and manages them in the same run. (`immutable_releases`, `actions.artifact_and_log_retention`, `variables`, and `repository` metadata stay unmanaged when omitted.) To keep sections omitted by `--import` unmanaged on later runs, review `.tailor.yml` before `tailor alter` and either declare explicit values or set the `.tailor.yml` swatch entry to `alteration: first-fit` (skips default merging unless `--recut` is passed) or `alteration: never` (skips default merging permanently, including under `--recut`).

This policy applies only when `fit` creates a config. Existing configs retain their declared values, including values that an earlier `fit` copied from GitHub. Default merging remains append-only, including with `--recut`. Edit an existing config directly to change those values.

```bash
# Default licence (BlueOak-1.0.0)
tailor fit ./my-project

# Explicit licence selection
tailor fit ./my-project --license=Apache-2.0

# Opt out of licence entirely
tailor fit ./my-project --license=none

# Set description (overrides any value from GitHub)
tailor fit ./my-project --description="My awesome project"

# Import live GitHub repository settings into a new .tailor.yml
tailor fit . --import
```

Without `--import`, if `<path>` already exists and does not contain `.tailor.yml`, `fit` proceeds without error and creates the configuration, creating any missing intermediate directories in `<path>`. With `--import`, `<path>` must already exist and no directories are created. In both modes, if `<path>` already contains `.tailor.yml`, `fit` exits with an error: `.tailor.yml already exists at <path>; edit it directly to change swatch configuration`.

Generates:

- Project directory at `<path>` (without `--import` only)
- `.tailor.yml` at `<path>/.tailor.yml`, starting with `# Initially fitted by tailor on <DATE>` (YYYY-MM-DD, no time). Without `--import`, it contains embedded defaults for all managed settings and each active default swatch at its default alteration mode, with the licence flag and metadata rules above as the only overrides, and `languages: []` for both `code_scanning` and `code_quality`. With `--import`, it populates the live-imported sections from GitHub (omitting absent, blocked, or unimportable sections without falling back to embedded defaults) while keeping embedded defaults for `swatches`, `languages`, `mcp`, `pages`, `social`, and `license` (unless `--license` is given).

### `alter`

Applies swatch alterations to the local project.

#### Local-only refresh

```bash
tailor alter --local-only --directory /path/to/project \
  --path .github/dependabot.yml --path nix/hooks/go.nix --path just/tailor.just
```

This mode requires at least one explicit `--path`. The initial fixed allowlist contains only the three paths above. Duplicate and unsupported paths fail. `--directory` defaults to the current directory. Both flags require `--local-only`, and this mode rejects `--recut` and `--adopt-wiki`.

The command reads the existing `.tailor.yml` and uses the normal template renderers. It does not resolve authentication or repository context, call GitHub, run external commands, or access the network. It does not merge defaults, migrate config, bootstrap files, remove files, or change the Git index. Repository settings, licences, Pages, wiki, and other destinations remain untouched.

Each selected destination must already be a regular file with its exact Tailor ownership marker. Missing files, unowned files, symlinks, unsafe parents, directories, and special files fail before writes. The project root must be a directory, not a final symlink. The command holds destination parent handles and rechecks parent identity, file identity, and exact content before replacement. Files larger than 1 MiB fail inspection. Publication uses the normal atomic managed-file writer and preserves file permissions.

The existing policies still apply. Dependabot must have an explicit `first-fit` or `always` entry. Its ownership-aware reconciliation updates marked files under either mode. An absent entry or `never` fails without inspecting that destination. The alternate `.github/dependabot.yaml` blocks an update. `nix/hooks/go.nix` requires enabled Go support. `just/tailor.just` remains an always-reconciled core fragment. No first-fit protection for ordinary unowned swatches is bypassed.

All requested files pass preflight before the first write. Each replacement is atomic, but the set is not a transaction. A later I/O failure reports prior successful updates and stops. Repeated application makes no changes when the generated bytes match. Output lists only updated paths, or reports `no local changes`.

#### Normal alteration

Without `--local-only`, `alter` checks at startup that an authentication token is present for the effective host and exits with an error if the token is missing. It then reads `.tailor.yml` in the current working directory. No upward traversal is performed. The API verification of the token (`GET /user`) happens after config parsing and normalisation, before the config write and any other local file change; if the effective host rejects the token, `alter` exits with the API error. Implementation Note 9 gives the full execution order.

```bash
tailor alter               # Apply changes
tailor alter --recut       # Apply and override first-fit protection
```

`alter` imports an existing wiki automatically, without a prompt. `--adopt-wiki` is no longer required. `alter` accepts it for compatibility, and it has no effect. See [GitHub wiki](#github-wiki) for import and recovery rules.

Behaviour:

- If `.tailor.yml` is missing or malformed, exits immediately with the error described in Error Handling.
- **Retired workflow migration**: before strict path and mode validation, `alter` removes both retired paths from the in-memory config. The paths are `.github/workflows/tailor-automerge.yml` and `.github/workflows/tailor.yml`. This migration accepts the historical `triggered` mode only on these retired entries. The migration ignores the entry mode and the mode of the `.tailor.yml` swatch.
- **Config update**: after migration, Tailor normalises the security prerequisites (automated security fixes, secret scanning push protection, and secret scanning non-provider patterns) and emits their warnings before validation. `alter` then writes a changed config once. The write uses a `# Refitted by tailor on <DATE>` header comment (YYYY-MM-DD). It combines security prerequisite normalisation and all retired-entry removals with built-in defaults merged in the same run. The write occurs after any automatic wiki import and before repository API changes, except the early wiki enablement described above. Wiki readiness must pass first. If the config did not change, `alter` does not write it. The default merge runs when `.tailor.yml` has `alteration: always`. The `alteration: first-fit` mode skips the merge. Sections restored by the merge are managed in the same run, so omission alone does not disable them. Security prerequisite normalisation is independent of the config swatch mode. See "Header comment" below for the comment format. The merge rules are:
  - **Swatches**: appends each missing default swatch with the default alteration mode. The merge does not modify active entries.
  - **Repository settings**: fills nil fields only from built-in defaults; never overwrites non-nil fields. This appends missing security settings with the built-in defaults (`true` for the Boolean settings and `enabled` for the secret scanning settings) and preserves explicit `false` or `disabled` values except for the automated security fixes, secret scanning push protection, and secret scanning non-provider patterns prerequisites described above. `Description`, `Homepage`, and `Topics` are excluded from this merge because they are project-specific.
  - **Actions policy**: adds the complete default section when absent. Otherwise, it fills missing core fields and missing or null approval policies without changing explicit values. It fills missing selected-action fields only when the effective policy is `selected`.
  - **Code scanning**: adds the complete default section when absent. Otherwise, it fills missing fields without changing explicit values.
  - **Code Quality**: adds the complete default section when absent. Otherwise, it fills missing fields without changing explicit values.
  - **Ruleset**: adds the complete default section when absent. Otherwise, it fills missing fields without changing explicit values.
  - **Labels**: populated only when the labels section is entirely absent or empty (all-or-nothing). If the config already has any labels defined, no defaults are merged.
  - **Variables**: no defaults. Merging preserves existing declarations and empty values.
  - **Languages**: preserves an absent section, an absent `go` key, and explicit values. Go swatch entries follow the swatch merge rule.
- For repository settings: if a `repository` section is present in `.tailor.yml`, reads the current repository settings via `GET /repos/{owner}/{repo}` and additional endpoints, compares each declared field against the live value, and applies changes via `PATCH /repos/{owner}/{repo}` plus separate API calls for fields with dedicated endpoints. Repository settings are the first API stage after local migration cleanup. If no GitHub repository context exists (no remote), repository settings are skipped with a warning. `--recut` has no special effect on repository settings - they are always applied declaratively.
- For Actions policy: after any default merge, if an `actions` section is present, reads the current policy, compares each declared field, and applies only endpoint groups that differ. The Actions policy runs after repository settings and before code scanning. If the section remains absent because default merging is disabled, Tailor makes no Actions policy calls. `--recut` has no other special effect.
- For code scanning: if a `code_scanning` section is present, reads the current default setup via `GET /repos/{owner}/{repo}/code-scanning/default-setup`, compares each declared field, and writes only the declared fields that differ via `PATCH /repos/{owner}/{repo}/code-scanning/default-setup`. An empty `languages` list sends no `languages` field. Code scanning runs after the Actions policy and before Code Quality. A `409` or `403` response produces a skip result and does not stop the command.
- For Code Quality: if a `code_quality` section is present, reads the current setup via `GET /repos/{owner}/{repo}/code-quality/setup`, compares each declared field, and writes only the declared fields that differ via `PATCH /repos/{owner}/{repo}/code-quality/setup`. The `languages` and response rules follow code scanning. Code Quality runs after code scanning and before the ruleset.
- For the ruleset: if a `ruleset` section is present, lists the repository rulesets via `GET /repos/{owner}/{repo}/rulesets`, finds the ruleset named `Tailor`, and reads it via `GET /repos/{owner}/{repo}/rulesets/{ruleset_id}`. A `403` response, or a read that omits `bypass_actors`, produces a skip result and does not stop the command. After that read succeeds, Tailor resolves any shorthand bypass actors into an in-memory copy (`role` locally to `RepositoryRole`, `app` via `GET /apps/{app_slug}` to `Integration`, and `team` via `GET /orgs/{owner}/teams/{team_slug}` to `Team`), rejects post-resolution duplicates before writes, and stops with a hard error if a lookup fails. When the ruleset is absent, Tailor creates it via `POST /repos/{owner}/{repo}/rulesets`. When a managed field differs, Tailor replaces the complete ruleset via `PUT /repos/{owner}/{repo}/rulesets/{ruleset_id}` with resolved numeric bypass actors. The ruleset runs after Code Quality and before labels. A `422` response stops the command.
- For labels: if a `labels` section is present in `.tailor.yml`, reads the current labels via paginated `GET /repos/{owner}/{repo}/labels`, diffs desired vs current using case-insensitive name matching, creates missing labels via `POST`, and updates changed labels (colour or description differs) via `PATCH`. Labels present on GitHub but absent from config are left untouched. Labels are applied after the ruleset and before variables, licences and swatches. If no GitHub repository context exists (no remote), labels are skipped with a warning.
- **Pre-apply API snapshot**: before each revertable remote API stage in a Git worktree (early `has_wiki: true` enablement before wiki readiness, repository settings, immutable releases, Actions policy/retention/fork approval, code scanning, Code Quality, the `Tailor` ruleset, labels, variables, and Pages `homepage` updates), `alter` captures the live pre-apply values for every remote field it is about to change and atomically writes a single snapshot at `<gitDir>/tailor/api-snapshots/latest.json` (`0o700` private directories, `0o600` file, `1 MiB` limit, outside the tracked working tree). Each field retains its first pre-apply value within a run, and partial failures preserve the captured rollback point. Repeated `vulnerability_alerts_enabled` `true -> true` Dependency Graph reapply requests are excluded. No-op `alter` runs, `baste`, and `alter --local-only` never create or overwrite `latest.json`.
- For `always` swatches other than `.tailor.yml`: compares the SHA-256 of the embedded swatch content against the on-disk file. Tailor overwrites the file if the hashes differ. For a token-bearing swatch configured as `always`, Tailor resolves `{{GITHUB_USERNAME}}`, `{{ADVISORY_URL}}`, or `{{SUPPORT_URL}}` before the comparison. The resolved content can produce `no change` when it matches the on-disk file. The token-bearing swatches are `.github/FUNDING.yml`, `SECURITY.md`, and `.github/ISSUE_TEMPLATE/config.yml`.
- For `first-fit` swatches: copies only if the destination file does not exist; never overwrites. If the destination exists, the swatch is skipped entirely - no SHA-256 comparison is performed.
- For `never` swatches: skips entirely. No file is written or compared.
- Shell policy starters are protected exceptions: existing `.shellcheckrc` and `.editorconfig` files remain unchanged in every mode, including `--recut`. Inherited rc policy prevents a competing root starter.
- For licences: if `.tailor.yml` contains a `license` key with a value other than `none`, and no `LICENSE` file exists on disk, fetches the licence text via the GitHub REST API (`GET /licenses/{id}`) and writes it to `LICENSE`. The text is written verbatim as returned by GitHub - no token substitution is performed. Always treated as `first-fit`; the on-disk `LICENSE` file is never overwritten. If the licence fetch fails (e.g. unrecognised licence identifier), `alter` exits with the API error.
- For `.github/FUNDING.yml`: substitutes `{{GITHUB_USERNAME}}` before writing. `{{GITHUB_USERNAME}}` is resolved through `GET /user`. Tailor returns the API error if the request fails. The Sponsorships checkbox under Settings > General > Features is not exposed via the GitHub API. After alter places `.github/FUNDING.yml`, enable sponsorships manually in repository settings.
- For `SECURITY.md`: substitutes `{{ADVISORY_URL}}` before writing. `{{ADVISORY_URL}}` is constructed at `alter` time as `https://github.com/<owner>/<name>/security/advisories/new` from the repository context (owner/name). If no GitHub repository context exists (e.g. a brand-new project with no remote), `{{ADVISORY_URL}}` is left unsubstituted in the written file. `alter` will resolve and substitute it on a subsequent run once the repository has a remote.
- For `.github/ISSUE_TEMPLATE/config.yml`: substitutes `{{SUPPORT_URL}}` before writing. `{{SUPPORT_URL}}` is constructed at `alter` time as `https://github.com/<owner>/<name>/blob/HEAD/SUPPORT.md` from the repository context (owner/name). If no GitHub repository context exists, `{{SUPPORT_URL}}` is left unsubstituted in the written file.
- With `--recut`: overrides `first-fit` with `always` semantics, but still skips `never` swatches. It overwrites a `first-fit` swatch file even if the file exists and has local modifications. Use with care. The licence file is exempt from `--recut` and is never overwritten, because it is fetched content, not an embedded swatch. For `.tailor.yml`, `--recut` enables the default merge when its mode is `first-fit`. Retired entries are removed, and missing defaults are appended. Other existing entries are never modified or overwritten. When `--recut` writes a token-bearing swatch, it resolves the token before writing.
- If no `license` key is present in `.tailor.yml` (or its value is `none`) and no `LICENSE` file exists in the project root, emits a warning: "No licence file found and no licence configured. Add `license: BlueOak-1.0.0` (or another identifier) to `.tailor.yml` and run `tailor alter`." Warning only; does not block execution.
- Creates intermediate directories as needed before writing any swatch whose destination path requires directories that do not yet exist.
- After the config stage, removes each retired workflow file that exists. Cleanup uses the fixed paths even when `.tailor.yml` does not list them. Cleanup does not depend on an alteration mode. An absent retired file produces no result.
- Keeps retired workflow paths rooted in the project directory. Tailor does not follow a symlink in a parent directory. For a symlink destination, Tailor removes the link and does not touch its target. For a directory destination, Tailor returns an error and removes no content. Tailor does not remove empty parent directories.
- Never touches files not listed in `.tailor.yml`, except for the two fixed retired workflow paths
- Modifies files only; does not commit or push

### `baste`

Previews what `alter` would do without making any changes.

`baste` checks at startup that an authentication token is present for the effective host and exits with an error if the token is missing. It then reads `.tailor.yml` in the current working directory. No upward traversal is performed. The API verification of the token (`GET /user`) happens after config parsing and normalisation, in the same order as `alter`; if the effective host rejects the token, `baste` exits with the API error. `baste` writes nothing in any case.

```bash
tailor baste
tailor baste --diff
tailor baste --diff --include-envrc
```

Behaviour:

- If `.tailor.yml` is missing or malformed, exits immediately with the error described in Error Handling.
- Before strict validation, `baste` applies the same in-memory retired workflow migration and security prerequisite normalisation as `alter`. It accepts historical `triggered` entries only for the two retired paths. It emits the normalisation warning and reports `would update: .tailor.yml` without writing.
- `baste` performs the same comparison and file-safety checks as `alter` but writes and removes nothing. It reports what `alter` would do.

Legacy result-row contract (`--format=plain`) - repository settings, Actions policy settings, code scanning settings, Code Quality settings, and ruleset settings are shown first, then labels, then variables, then file results. Actions policy fields use the `actions.` prefix. Code scanning fields use the `code_scanning.` prefix, and Code Quality fields use the `code_quality.` prefix, for example `code_scanning.state = configured` and `code_quality.state (already not-configured)`. Ruleset fields use the `ruleset.` prefix, for example `ruleset.enforcement = active`, `ruleset.rules.pull_request (already enabled)`, `ruleset.rules.required_status_checks.parameters.required_status_checks = Sentinel 👁️`, `ruleset.rules.code_scanning (already disabled)`, and `ruleset.rules.code_scanning.parameters.code_scanning_tools = CodeQL (errors, high_or_higher)`. File results include the licence, the `.tailor.yml` default merge, and swatches. `baste` uses planned labels. `alter` and `alter --recut` use completed labels, and report each label only after the change succeeds. Informational and access-warning labels are the same for all three commands.

| Result | `baste` | `alter` and `alter --recut` |
|---|---|---|
| Repository setting differs | `would set` | `set` |
| Label is absent | `would create` | `created` |
| Label differs | `would update` | `updated` |
| `.tailor.yml` gains built-in defaults, loses retired entries, or normalises the security prerequisite | `would update` | `updated` |
| Retired workflow file exists | `would remove` | `removed` |
| Licence or swatch destination is absent | `would copy` | `copied` |
| Swatch destination is replaced | `would overwrite` | `overwritten` |
| Licence exists, or a `first-fit` swatch exists without `--recut` | `skipped: <path> (first-fit, exists)` | `skipped: <path> (first-fit, exists)` |
| Swatch mode is `never` | `skipped: <path> (mode never)` | `skipped: <path> (mode never)` |

Repository settings output uses the following categories:

`baste`:

```
would set:                           repository.has_wiki = false
no change:                           repository.allow_squash_merge (already true)
```

`alter` and `alter --recut`:

```
set:                                 repository.has_wiki = false
no change:                           repository.allow_squash_merge (already true)
```

`would set` - declared value differs from the live repository setting in `baste`.
`set` - `alter` or `alter --recut` changed the declared value.
`no change` - declared value matches the live repository setting.

Repository setting entries are sorted by category, with `would set` or `set` first, `no change` second, and `would skip` variants last. Entries are sorted lexicographically by field name within each category.

Label output uses the following categories:

`baste`:

```
would create:                              label.bug = #d20f39 "Something isn't working"
would update:                              label.documentation = #04a5e5 "Documentation improvement"
no change:                                 label.enhancement (already #1e66f5 "New feature request")
would skip (insufficient scope: <detail>): create label "bug"
```

`alter` and `alter --recut`:

```
created:                             label.bug = #d20f39 "Something isn't working"
updated:                             label.documentation = #04a5e5 "Documentation improvement"
no change:                           label.enhancement (already #1e66f5 "New feature request")
```

`would create` - label does not exist on GitHub in `baste`.
`created` - `alter` or `alter --recut` created the label.
`would update` - label exists on GitHub but colour or description differs from config in `baste`.
`updated` - `alter` or `alter --recut` updated the label.
`no change` - label exists on GitHub and matches config.
`would skip (insufficient scope: <detail>)` - operation could not be applied because the token lacks the required scope or permission. Use a token with the required repository permissions.

Label entries are sorted by category: `would create` or `created` first, `would update` or `updated` second, `no change` third, then `would skip` variants. Entries are sorted lexicographically by label name within each category.

File output uses the following categories:

`baste`:

```
would update:                               .tailor.yml
would remove:                               .github/workflows/tailor-automerge.yml
would remove:                               .github/workflows/tailor.yml
would copy:                                 LICENSE
would overwrite:                            SECURITY.md
no change:                                  CODE_OF_CONDUCT.md
skipped:                                    .envrc (first-fit, exists)
skipped:                                    .github/pull_request_template.md (mode never)
```

`alter`:

```
updated:                                .tailor.yml
removed:                                .github/workflows/tailor-automerge.yml
removed:                                .github/workflows/tailor.yml
copied:                                 LICENSE
overwritten:                            SECURITY.md
skipped:                                .envrc (first-fit, exists)
skipped:                                .github/pull_request_template.md (mode never)
```

`alter --recut` overwrites existing `first-fit` swatches, but it uses the same skip format for an existing licence and a `never` swatch:

```
overwritten:                            .envrc
skipped:                                LICENSE (first-fit, exists)
skipped:                                .github/pull_request_template.md (mode never)
```

`would update` - `baste` found built-in defaults to merge, retired workflow entries to remove, or a security prerequisite to normalise. Security normalisation also emits its warning. Multiple config changes produce one `.tailor.yml` result.
`updated` - `alter` or `alter --recut` wrote the changed `.tailor.yml` once. The write combines default merges, retired-entry removals, and security prerequisite normalisation.
`would remove` - a retired workflow file exists and `baste` would remove it. `baste` does not change the file.
`removed` - `alter` or `alter --recut` removed a retired workflow file. Tailor reports the result only after removal succeeds.
`would copy` - destination does not exist and the swatch would be written. Applies regardless of whether the swatch is `always` or `first-fit`.
`copied` - `alter` or `alter --recut` copied the licence or swatch.
`would overwrite` - `always` swatch whose embedded content differs from the on-disk file.
`overwritten` - `alter` or `alter --recut` overwrote the swatch.
`no change` - `always` swatch other than `.tailor.yml` whose resolved embedded content matches the on-disk file. Existing `first-fit` swatches always produce `skipped: <path> (first-fit, exists)`, never `no change`. A token-bearing swatch configured as `always` participates in the normal SHA-256 comparison after token resolution.
`skipped: <path> (first-fit, exists)` - `first-fit` swatch whose destination already exists. Without `--diff`, Tailor does not compare the content. With `--diff`, Tailor keeps this result in the standard report and evaluates eligible ordinary swatches in the appended diff section below.
`skipped: <path> (mode never)` - swatch with `alteration: never`. Tailor skips the swatch in all three commands.

File results put actionable categories first: update, remove, copy, and overwrite. Informational categories follow: `no change`, then `skipped`. First-fit skip results precede never-mode skip results. Entries are sorted lexicographically by path within each category and reason. The planned or completed tense does not change this order.

The category label width is computed dynamically from the longest label in the full output, with a minimum of 37 characters. Access-warning annotations can increase the width.

#### First-fit diff preview

`tailor baste --diff` runs a stateless, read-only two-way comparison between existing on-disk files and the current rendered Tailor templates. It writes no files, stores no state under Git or user directories, and works outside Git repositories.

**Flags and usage errors**:

- `--diff` and `--include-envrc` exist only on `baste`. All other commands reject them.
- `baste` rejects `--path`.
- `--include-envrc` without `--diff` exits with `--include-envrc requires --diff`.
- `--diff` with `--quiet` (with or without `--include-envrc`) exits with `--diff cannot be combined with --quiet`.
- Tailor validates these flag rules before repository discovery and GitHub authentication.

**Eligible and excluded swatches**:

`--diff` evaluates active, policy-passing existing ordinary `first-fit` swatches that produce `skipped: <path> (first-fit, exists)` in `baste`. This set covers the 13 default ordinary `first-fit` swatches (`.envrc`, `cubic.yaml`, `.oxlintrc.json`, `.prettierrc.json`, `.prettierignore`, `ruff.toml`, `pyrightconfig.json`, `.golangci.yml`, `.goreleaser.yaml`, `Dockerfile`, `.github/workflows/build-go.yml`, `.github/FUNDING.yml`, and `.github/ISSUE_TEMPLATE/config.yml`) plus any ordinary swatch that the user reclassified to `first-fit` in `.tailor.yml`.

Active JavaScript and Python policy guards still apply, so swatches skipped by a policy guard are not diffed. The main report keeps every `skipped: <path> (first-fit, exists)` result unchanged so existing guidance (such as `.envrc` reload guidance) still triggers.

`--diff` excludes all other files:

- Protected roots: `flake.nix`, `justfile`, and `.gitignore`
- Owned Dependabot configuration: `.github/dependabot.yml`
- Shell starters: `.shellcheckrc` and `.editorconfig`
- Static Pages starters: `pages/index.html`, `pages/style.css`, `pages/theme.js`, and `pages/icon.svg`
- Wiki starters: `wiki/Home.md`, `wiki/_Sidebar.md`, and `wiki/_Footer.md`
- Licence file: `LICENSE`
- MCP shared starters: `.mcp.json`, `.codex/config.toml`, `opencode.json`, and `.pi/mcp.json`
- Tailor configuration: `.tailor.yml`

**Non-fatal Go preview fallback**:

During `baste --diff`, existing `first-fit` `.goreleaser.yaml` and `.github/workflows/build-go.yml` use non-fatal preview rendering. If Go executable discovery fails, a prerequisite regular file is absent, template rendering fails, or GitHub default-branch metadata is unavailable, Tailor records a fixed-category `diff skipped` entry instead of stopping `baste`. Missing or `always` Go targets (and `--recut`) keep their existing hard errors.

**Output placement and format**:

In both `--format=auto` and `--format=plain`, Tailor prints a blank line followed by the diff section on standard output after the standard report. Entries appear in lexicographic path order, separated by a blank line.

Unified diffs use `--- a/<path>` and `+++ b/<path> (tailor)` headers, 3 context lines, preserved CRLF versus LF line endings, and `\ No newline at end of file` markers where needed. Byte-identical files are omitted. When every evaluated ordinary `first-fit` swatch matches its current template, Tailor prints:

```text
All existing ordinary first-fit swatches match the current Tailor templates.
```

Every emitted line in the diff section passes through `termtext.EscapeControlText`.

**`.envrc` redaction**:

Local `.envrc` files can hold environment overrides or secrets. Without `--include-envrc`, a differing `.envrc` prints no diff lines and instead emits:

```text
diff omitted for .envrc: local direnv file differs from Tailor template (use --include-envrc to print lines)
```

A byte-identical `.envrc` is omitted like any other matching file. Passing `--include-envrc` prints the unified diff for `.envrc`, followed by:

```text
warning: review .envrc before sharing output or running direnv allow
```

**Inspection safety, resource limits, and skip categories**:

Tailor inspects each local file through a rooted filesystem handle (`os.Root`) opened with `O_NOFOLLOW`. It verifies post-open `IsRegular()` before `io.LimitReader`, enforces a `1 MiB` (`1,048,576` bytes) cap on both the local input and the rendered template candidate, and rechecks `os.SameFile`, file size, and modification time after reading.

The diff engine runs in pure Go with bounded memory and output:

- Rejects NUL (`0x00`) bytes and invalid UTF-8 in either input.
- Caps each input at `16,384` lines.
- Interns unique lines to `uint32` identifiers and rejects line-count deltas greater than `1024` before trace allocation.
- Bounds the Myers edit distance at `maxEditDistance = 1024` using a triangular `int32` trace (`d + 1` reachable diagonals per step, at most `525,825` elements, under `4 MiB`).
- Caps sanitised unified diff output at `1 MiB` (`1,048,576` bytes) per file.

When Tailor cannot diff an eligible file, it emits `diff skipped for <path>: <reason>` using one of 11 fixed non-secret categories, without interpolating raw OS, parser, or API error strings:

- `binary content`
- `invalid UTF-8`
- `size limit exceeded`
- `line limit exceeded`
- `diff output limit exceeded`
- `edit distance limit exceeded`
- `file unreadable`
- `file changed during inspection`
- `Go discovery failed`
- `template render failed`
- `GitHub metadata unavailable`

### `revert`

Restores GitHub repository settings captured before the last mutating `alter` run.

`revert` requires a valid Git worktree root with a GitHub repository context and an authenticated GitHub token for that host. It reads only the single private snapshot at `<gitDir>/tailor/api-snapshots/latest.json` and does not read `.tailor.yml`.

```bash
tailor revert --dry-run    # Preview what revert would restore without making any changes
tailor revert              # Restore captured GitHub API settings
```

Behaviour:

- **Storage and identity validation**: validates that `.git` (or linked worktree `gitdir`), `tailor`, `api-snapshots`, and `latest.json` contain no symlinks, enforce private permissions (`0o700` directories, `0o600` regular file), and stay within the `1 MiB` size limit. Rejects unknown JSON fields, trailing tokens, missing fields, or any mismatch against the current worktree root or case-insensitive `host`/`owner`/`name`.
- **Live re-read and dry run**: re-reads live GitHub state before both `--dry-run` and apply. `--dry-run` makes zero mutating HTTP requests. Neither `--dry-run` nor apply modifies or deletes `latest.json`, so a failed or repeated revert remains replayable.
- **Repository settings**: restores captured repository settings through the standard API endpoints, normalising `vulnerability_alerts_enabled` `true -> true` to `no change` instead of reapplying. Disables `automated_security_fixes_enabled` before `vulnerability_alerts_enabled`, and disables `secret_scanning_push_protection` and `secret_scanning_non_provider_patterns` before `secret_scanning`.
- **Immutable releases**: skips owner-enforced enablement (`preserved`) without warning. When disabling `immutable_releases`, emits a warning to `stderr` and report notices stating that disabling `immutable_releases` does not unlock already-published releases.
- **Actions policy, code scanning, and Code Quality**: restores captured Actions core/selected fields (using fail-closed transitions between `all`, `local_only`, and `selected` while preserving uncaptured selected fields), retention days, fork pull request contributor approval, code scanning, and Code Quality. Skips `409` in-progress async setups and `403`/insufficient-scope endpoints without stopping the command.
- **Ruleset**: restores a previously existing `Tailor` ruleset in full via `PUT` (or recreates it if absent). When `alter` created the `Tailor` ruleset (`existed: false`), `revert` disables it by setting `enforcement: "disabled"` via `PUT` instead of deleting it, and never touches any other ruleset.
- **Labels and variables**: restores updated labels and variables to their captured values. Newly created labels and variables are never deleted; `revert` leaves them in place and reports them as `preserved`.
- **Out of scope**: `revert` does not modify local files, `.tailor.yml`, swatches, GitHub Wiki content, GitHub Pages, or deployment environments, and retains only the single `latest.json` snapshot.

### `measure`

Assesses a project's community health files and, when `.tailor.yml` is present, checks configuration alignment against the built-in defaults. Requires no git repository, no network access, and no tailor configuration; it can be run in any directory, including projects that have never used tailor. It is the recommended first step when assessing an unfamiliar project.

```bash
tailor measure
```

The following examples and category ordering describe `--format=plain`. Default concise output groups health and configuration problems under attention.

**Without `.tailor.yml`** (health file check only):

```
missing:        .github/FUNDING.yml
missing:        .github/ISSUE_TEMPLATE/bug_report.yml
missing:        .github/ISSUE_TEMPLATE/feature_request.yml
missing:        .github/dependabot.yml
missing:        .github/pull_request_template.md
missing:        CONTRIBUTING.md
missing:        SUPPORT.md
warning:        LICENSE (contains unresolved placeholders)
warning:        README.md (not managed by tailor)
present:        CODE_OF_CONDUCT.md
present:        SECURITY.md

No .tailor.yml found. Run `tailor fit <path>` to initialise, or create `.tailor.yml` manually to enable configuration alignment checks.
```

**With `.tailor.yml`** (health file check and configuration alignment):

```
missing:        CONTRIBUTING.md
warning:        LICENSE (contains unresolved placeholders)
present:        SECURITY.md
not-configured: .github/dependabot.yml
config-only:    some-custom-swatch.yml
mode-differs:   SECURITY.md          (config: first-fit, default: always)
```

Category definitions:

- `missing` - health file does not exist on disk
- `warning` - health diagnostic that requires attention but is not a missing swatch. Three cases are recognised: `LICENSE` exists but contains known unresolved placeholder tokens (e.g. `[year]`, `[fullname]`, `{project}`), `LICENSE` exists but was not inspected because it exceeds 1 MiB or could not be read (annotated `(not inspected: exceeds 1 MiB)` or `(not inspected: read failed)`), and `README.md` is absent from the project root. A warned path appears once in the output and does not also appear as `present`
- `present` - health file exists on disk
- `not-configured` - default swatch whose destination is not covered by any entry in `.tailor.yml`; the default swatch will not be applied until added
- `config-only` - swatch in `.tailor.yml` whose destination is not covered by any entry in the built-in default set. This arises when a swatch is removed from the built-in defaults in a newer tailor release but the project's `.tailor.yml` still references it. `alter` rejects unrecognised paths, except that it automatically migrates the two fixed retired workflow paths
- `mode-differs` - swatch whose destination appears in both `.tailor.yml` and the default set, but with a different alteration mode; the inline annotation shows both values

Output order: `missing`, `warning`, `present`, `not-configured`, `config-only`, `mode-differs`. Within each category, entries are sorted lexicographically by destination path. The category label is padded to a fixed width of 16 characters (the length of `not-configured:`) for consistent column alignment. For `warning` entries, the detail annotation (e.g. `(contains unresolved placeholders)`) is separated from the path by a single space, following the same annotation style as `mode-differs`. For `mode-differs` entries, the annotation (e.g. `(config: first-fit, default: always)`) is separated from the destination path by a single space; no additional fixed column alignment is applied to the annotation. Health file checks are always performed and reported regardless of whether `.tailor.yml` is present; config-diff categories (`not-configured`, `config-only`, `mode-differs`) are shown only when `.tailor.yml` is present.

`README.md` is a local health diagnostic, not a swatch or config-diff item. It is checked by exact path at the project root only. `README`, `README.rst`, and other variants do not satisfy the check. The `README.md` warning is not emitted when the file exists. Licence placeholder detection recognises only these names inside square or curly braces: `year`, `yyyy`, `fullname`, `name of copyright owner`, `name of copyright holder`, `software name`, `project`, `projecturl`, and `email`. Matching ignores case, allows ASCII whitespace beside the delimiters, and normalises each internal sequence of ASCII whitespace to one space. Arbitrary bracketed text, complete Markdown inline links, and angle-bracket application examples do not cause a warning. The check runs only when `LICENSE` exists on disk; an absent `LICENSE` stays in the `missing` category.

The `present`/`missing`/`warning` check covers health swatches, `LICENSE`, and `README.md`. The config-diff check (`config-only`, `not-configured`, `mode-differs`) compares against the full default swatch set (both health and development swatches), since `.tailor.yml` covers all swatches.

### `docket`

Displays the current GitHub authentication state and repository context. This is the answer to "whose job is this and who's doing it?" - it shows who is authenticated, what repository is in scope, and whether tailor can operate.

`docket` requires no arguments. It does not require authentication - it reports unauthenticated state instead of erroring.

```bash
tailor docket
```

**Authenticated, with repository context:**

```
user:           octocat
repository:     octocat/my-project
auth:           authenticated
```

**Authenticated, without repository context:**

```
user:           octocat
repository:     (none)
auth:           authenticated
```

**Not authenticated:**

```
user:           (none)
repository:     (none)
auth:           not authenticated
```

Behaviour:

- `user` is resolved via `GET /user` if authenticated. It displays `(none)` if not authenticated.
- `repository` displays the `owner/repo` derived from the GitHub remote in the current directory; displays `(none)` if no GitHub remote exists.
- `auth` displays `authenticated` or `not authenticated` based on whether a valid token can be resolved for the host of the detected repository, or for the `go-gh` default host (`GH_HOST`, falling back to `github.com`) when no repository context exists.
- Does not read `.tailor.yml` and does not require it to be present.

## Error Handling

**Unrecognised swatch `path` in `.tailor.yml`**: `alter` and `baste` remove the two retired paths in memory before strict validation. Any other path must match an embedded swatch. The error identifies the unrecognised name and lists all valid paths. `alter` validates all remaining paths before a write or removal. An unknown non-retired path therefore causes no disk changes.

**Invalid alteration mode**: `always`, `first-fit`, and `never` are the only active modes. The historical `triggered` value is valid only on a retired workflow entry. This exception lets `alter` or `baste` remove that entry. Any other use causes a validation error before disk changes.

**Licence fetch failed**: if `GET /licenses/{id}` returns an error during `alter` (e.g. unrecognised licence identifier), tailor exits with the API error.

**Destination path not writable**: tailor exits with an error showing the full path that could not be written.

**Retired workflow path is unsafe**: if a parent component is a symlink, Tailor exits without following the path. If the destination is a directory, Tailor exits without removing content. If the destination is a symlink, Tailor removes only the link. A removal error stops later operations. Tailor reports `removed` only after a successful removal.

**`.tailor.yml` malformed or missing**: if `alter` or `baste` reads a missing or malformed `.tailor.yml`, it exits with a clear message directing the user to run `fit` to create a valid configuration, or edit `.tailor.yml` directly to correct it.

**`.tailor.yml` is not a valid config file**: Tailor rejects `.tailor.yml` if it is not a regular file or exceeds 1 MiB. The command exits before YAML parsing.

**`always` swatch modified locally**: for embedded swatches other than `.tailor.yml`, Tailor treats the file as changed whenever the SHA-256 of the resolved swatch content differs from the on-disk file. `alter` overwrites it unconditionally. Tailor does not preserve local edits to these `always` swatches; use `first-fit` alteration mode if local modifications must be retained after the initial fit. `--recut` overrides `first-fit` protection but still skips `never` swatches. Wiki and static Pages starter files are exceptions: existing destinations remain unchanged. The licence file is never overwritten regardless of flags. `.tailor.yml` uses no content hash: `always` removes retired entries and appends missing defaults. Other existing entries are never modified or overwritten.

**Duplicate path in `.tailor.yml`**: `alter` and `baste` remove retired entries before duplicate validation. If active entries share a path, the command identifies the conflict and exits before disk changes.

**Not authenticated**: if no authentication token can be resolved for the host of the detected repository, or for the `go-gh` default host (`GH_HOST`, falling back to `github.com`) when no repository context exists (neither `GH_TOKEN`/`GITHUB_TOKEN` environment variable, `gh` config file, nor `gh` keyring), `fit`, `alter`, and `baste` exit with: "tailor requires GitHub authentication. Set the GH_TOKEN or GITHUB_TOKEN environment variable, or run `gh auth login`."

**Token rejected**: if a token is present but the effective host rejects the `GET /user` verification request, `fit`, `alter`, and `baste` exit with the API error before any local file change.

**`{{GITHUB_USERNAME}}` resolution failed**: `{{GITHUB_USERNAME}}` is resolved via `GET /user`. If this call fails, `alter` exits with the API error. Unlike repo-context tokens, `{{GITHUB_USERNAME}}` depends on the authenticated user, not the repository, so it cannot be deferred.

**Repo-context tokens unresolved**: `{{ADVISORY_URL}}` and `{{SUPPORT_URL}}` require a GitHub repository context. If the project has no GitHub remote (e.g. a brand-new project not yet pushed), these tokens are left unsubstituted silently. For `always` swatches (e.g. `SECURITY.md`), `alter` will resolve and substitute them on a subsequent run once the repository has a remote. For `first-fit` swatches (e.g. `.github/ISSUE_TEMPLATE/config.yml`), delete the file and re-run `alter`, or use `--recut`.

**Repository settings without repo context**: if `.tailor.yml` contains a `repository` section but the project has no GitHub remote (no repository context found), repository settings are skipped with a warning: "No GitHub repository context found. Repository settings will be applied once a remote is configured." Warning only; does not block swatch or licence processing.

**Repository settings API failure**: if any API call to apply repository settings fails (PATCH, PUT, or DELETE), `alter` exits with the API error. In the main settings stage, failure prevents immutable releases, Actions policy, code scanning, Code Quality, ruleset, labels, variables, Pages, wiki, licence, and swatch operations. Local config migration and retired file cleanup already occurred. Early wiki enablement is separate. Its failure prevents config writes and retired file cleanup too. If licence fetch fails after repository settings and labels have been applied, those changes are not reverted.

**Repository settings with insufficient scope**: When GitHub rejects a repository-setting read or write with an access error, Tailor skips the affected fields rather than exiting. `baste` reports `would skip (insufficient scope: token missing required scope)` and `alter` skips the operation. Other repository settings continue to be applied. Use a token with the required repository permissions. The `code_scanning` and `code_quality` fields follow the same skip rules. Their output uses the section prefix, in the form `code_scanning.state = configured` and `code_quality.state (already not-configured)`. A `409` produces `would skip (setup in progress)`, and a `403` produces `would skip (not available)`. The `ruleset` section follows the same skip rules with the `ruleset.` prefix. A `403` on a ruleset read or write produces `would skip (not available)`. A ruleset read that omits `bypass_actors` produces `would skip (insufficient scope)` for the section. Shorthand bypass-actor lookups (`GET /apps/{app_slug}` and `GET /orgs/{owner}/teams/{team_slug}`) run only after that read succeeds, and lookup failures (`404`, `403`, `5xx`, network error, or non-positive ID) stop the command as hard errors rather than skipping. A `422` on a ruleset write stops the command with the API error, because the cause is the config.

**Actions policy failure**: Access errors from Actions policy reads or writes produce `would skip (insufficient scope)` results for the affected fields or operation, unless a prior write changed the failure state. During the enabled `all` to enabled `selected` restriction, a hard first core failure leaves `all` active. A later selected-policy failure leaves `selected` active and preserves existing SHA pinning. A final SHA write failure leaves the selected restrictions and SHA pinning active. Each hard failure stops the command. After Tailor disables Actions for another transition to `selected`, a selected-policy or final core write failure stops the command and leaves Actions disabled. Other errors stop the command. An invalid `allowed_actions` value or selected-action combination stops validation before any write.

**Unrecognised repository setting**: if `.tailor.yml` contains a field in the `repository` section that is not in the supported settings list, `alter` exits with an error identifying the unrecognised field and listing all valid repository setting field names.

**`fit` repository settings query failed**: if `fit` detects a GitHub remote but the subsequent API call to read repository settings fails (e.g. insufficient permissions, network error), `fit` exits with the API error. The user can re-run `fit` after resolving the issue, or create `.tailor.yml` manually.

## Configuration

### `.tailor.yml`

`.tailor.yml` has fourteen top-level sections: `license`, `repository`, `immutable_releases`, `actions`, `code_scanning`, `code_quality`, `ruleset`, `labels`, `variables`, `pages`, `social`, `languages`, `mcp`, and `swatches`. The `actions` section is a map of repository Actions policy settings. The `code_scanning` section is a map of CodeQL default setup settings, and the `code_quality` section is a map of GitHub Code Quality settings. The `ruleset` section is a map of settings for the branch ruleset named `Tailor`. The `social` section configures opt-in Open Graph and README social assets. The `mcp` section declares supported Model Context Protocol integrations. `path` values use the full path relative to `swatches/`, including the file extension where one exists. Extensionless files (for example, `justfile`) are referenced as-is. The `repository`, `immutable_releases`, `actions`, `code_scanning`, `code_quality`, `ruleset`, `labels`, `variables`, `pages`, `social`, `languages`, and `mcp` sections can be absent in a hand-written config. Default merging adds missing Actions defaults before policy management, but preserves absent capability sections.

Tailor opens `.tailor.yml` relative to the project root. It does not search parent directories. The config must be a regular file no larger than 1 MiB (1,048,576 bytes).

The registry has 37 swatches, with 25 active in fresh language-disabled configurations, and three alteration modes: `always`, `first-fit`, and `never`. Two paths are retired migration entries: `.github/workflows/tailor-automerge.yml` and `.github/workflows/tailor.yml`. `alter` and `baste` remove every matching entry before strict path, duplicate-path, and mode validation. The historical `triggered` mode is accepted only on these removed entries. Retired paths are not active swatches. Tailor never adds them to a generated or refitted config.

Default (with `--license=BlueOak-1.0.0`). The `license` key varies by flag (`MIT`, `Apache-2.0`, `none`, etc.) - the rest of the generated file is identical regardless of licence choice:

```yaml
# Initially fitted by tailor on 2026-03-02
languages:
  go: false
  rust: false
  python: false
  shell: false
  javascript: false

license: BlueOak-1.0.0

repository:
  has_wiki: false
  has_discussions: false
  has_projects: false
  has_issues: true
  pull_request_creation_policy: all
  allow_merge_commit: false
  allow_squash_merge: true
  allow_rebase_merge: true
  squash_merge_commit_title: PR_TITLE
  squash_merge_commit_message: PR_BODY
  delete_branch_on_merge: true
  allow_update_branch: true
  allow_auto_merge: true
  web_commit_signoff_required: false
  private_vulnerability_reporting_enabled: true
  vulnerability_alerts_enabled: true
  automated_security_fixes_enabled: true
  default_workflow_permissions: read
  can_approve_pull_request_reviews: false
  secret_scanning: enabled
  secret_scanning_push_protection: enabled
  secret_scanning_non_provider_patterns: enabled

immutable_releases:
  enabled: false

actions:
  enabled: true
  allowed_actions: all
  sha_pinning_required: false
  fork_pr_contributor_approval:
    approval_policy: first_time_contributors

code_scanning:
  state: configured
  query_suite: default
  threat_model: remote
  # An empty list means GitHub detects the languages. Valid values:
  # actions, c-cpp, csharp, go, java-kotlin, javascript-typescript, python, ruby, swift
  languages: []

code_quality:
  state: not-configured
  # An empty list means GitHub detects the languages. Valid values:
  # csharp, go, java-kotlin, javascript-typescript, python, ruby
  languages: []

ruleset:
  # Tailor manages one ruleset named "Tailor" and owns it entirely.
  # active enforces the rules. disabled keeps the ruleset on GitHub but
  # GitHub ignores it, so a hand-made ruleset can govern instead.
  enforcement: active
  bypass_actors:
    # actor_type: RepositoryRole, Team, User, Integration, DeployKey
    # RepositoryRole actor_id: 2 maintain, 4 write, 5 admin
    # bypass_mode: always, pull_request, exempt
    - actor_id: 5
      actor_type: RepositoryRole
      bypass_mode: always
  conditions:
    ref_name:
      # Branch names or fnmatch patterns in refs/heads/<name> form.
      # include also accepts ~DEFAULT_BRANCH and ~ALL.
      include:
        - ~DEFAULT_BRANCH
      exclude: []
  rules:
    creation: false
    update: false
    deletion: true
    required_linear_history: false
    required_signatures: false
    non_fast_forward: true
    pull_request:
      enabled: true
      parameters:
        required_approving_review_count: 1
        dismiss_stale_reviews_on_push: true
        require_code_owner_review: false
        require_last_push_approval: false
        required_review_thread_resolution: true
        require_extra_approval_for_unattributed_changes: true
        # Any combination of merge, squash, rebase. At least one.
        allowed_merge_methods:
          - squash
          - rebase
    required_status_checks:
      enabled: false
      parameters:
        # Require branches to be up to date before merging.
        strict_required_status_checks_policy: false
        # Do not require status checks on creation.
        do_not_enforce_on_create: false
        # context is the check name as shown on a pull request. For a GitHub
        # Actions job that is the job's name. integration_id is optional and
        # restricts the check to one app; 15368 is GitHub Actions.
        required_status_checks: []
    code_scanning:
      enabled: false
      parameters:
        # tool is the tool name as GitHub shows it, for example CodeQL.
        # alerts_threshold: none, errors, errors_and_warnings, all
        # security_alerts_threshold: none, critical, high_or_higher, medium_or_higher, all
        code_scanning_tools:
          - tool: CodeQL
            alerts_threshold: errors
            security_alerts_threshold: high_or_higher

# Pages is opt-in. Omission or enabled: false leaves Pages unmanaged.
# generator: static (default) creates a starter in an empty path. Hugo and Jekyll need an existing site.
# path: project-relative source directory, default pages.
# branch: omit to use the current repository default branch.
# cname: omit to preserve the domain, use "" to clear it, or set a domain.
pages:
  enabled: false
  generator: static
  path: pages
  links:
    website: https://wimpys.world/
    forum: ""
    x: ""
    bluesky: https://bsky.app/profile/wimpys.world
    mastodon: https://wimpysworld.social/@martin
    linkedin: https://linkedin.com/in/martinwimpress
    slack: ""
    discord: https://discord.com/invite/vUsydfP
    matrix: https://matrix.to/#/@wimpress:matrix.org
    irc: ""
    telegram: ""
    youtube: https://youtube.com/WimpysWorld
    twitch: https://twitch.tv/WimpysWorld
    peertube: ""
    tiktok: ""
    podcast: https://linuxmatters.sh
    instagram: ""
    pixelfed: ""
    steam: https://steamcommunity.com/id/wimpress/
    itchio: https://wimpress.itch.io/
    patreon: ""
    github_sponsors: https://github.com/sponsors/flexiondotorg
    kofi: ""
    email: ""
    feed: ""
  # branch: main
  # cname: www.example.com
  # Static only. Omit links to leave the page unchanged; {} clears its marked links.
  # Use full HTTPS URLs, or a bare address for email. Empty values add no icon.
  # links:
  #   website: https://example.com
  #   email: hello@example.com

# Social assets are opt-in. Omission or enabled: false leaves social assets unmanaged.
social:
  enabled: false
  theme: dark
  og:
    output: pages/og.png
    include_preview: false
  readme:
    header: true
    preferred_links: []
    community: auto
    packages: []
    stats: true
    star_history:
      enabled: true
      min_stars: 25
      min_days: 30
    sponsors: auto
    demo: true
    contributors: true
    footer: true
  live:
    branch: social-assets
    schedule: "0 4 * * *"

labels:
  - name: bug
    color: d20f39
    description: "Something isn't working"

  - name: documentation
    color: 04a5e5
    description: "Documentation improvement"

  - name: duplicate
    color: 8839ef
    description: "Already exists"

  - name: enhancement
    color: 1e66f5
    description: "New feature request"

  - name: good first issue
    color: 40a02b
    description: "Good for newcomers"

  - name: help wanted
    color: "179299"
    description: "Extra attention needed"

  - name: invalid
    color: e64553
    description: "Not valid or relevant"

  - name: question
    color: 7287fd
    description: "Needs more information"

  - name: wontfix
    color: dc8a78
    description: "Will not be worked on"

  - name: dependencies
    color: fe640b
    description: "Dependency update"

  - name: github_actions
    color: ea76cb
    description: "GitHub Actions update"

  - name: hacktoberfest-accepted
    color: df8e1d
    description: "Hacktoberfest contribution"

# Repository Actions variables are non-secret values.
# Tailor creates or updates only declared variables and leaves others unchanged.
# variables:
#   - name: DEPLOY_REGION
#     value: "eu-west-2"
#   - name: RELEASE_SUFFIX
#     value: ""

swatches:
  - path: .github/dependabot.yml
    alteration: first-fit

  - path: .github/FUNDING.yml
    alteration: first-fit

  - path: .github/ISSUE_TEMPLATE/bug_report.yml
    alteration: always

  - path: .github/ISSUE_TEMPLATE/feature_request.yml
    alteration: always

  - path: .github/ISSUE_TEMPLATE/config.yml
    alteration: first-fit

  - path: .github/pull_request_template.md
    alteration: never

  - path: SECURITY.md
    alteration: always

  - path: CODE_OF_CONDUCT.md
    alteration: always

  - path: CONTRIBUTING.md
    alteration: always

  - path: SUPPORT.md
    alteration: always

  - path: justfile
    alteration: first-fit

  - path: .golangci.yml
    alteration: first-fit

  - path: .goreleaser.yaml
    alteration: first-fit

  - path: .github/workflows/build-go.yml
    alteration: first-fit

  - path: .github/workflows/tailor-vendor-hash.yml
    alteration: always

  - path: Dockerfile
    alteration: first-fit

  - path: flake.nix
    alteration: first-fit

  - path: .gitignore
    alteration: first-fit

  - path: .envrc
    alteration: first-fit

  - path: cubic.yaml
    alteration: first-fit

  - path: .github/workflows/tailor-pages.yml
    alteration: always

  - path: pages/index.html
    alteration: first-fit

  - path: pages/style.css
    alteration: first-fit

  - path: pages/theme.js
    alteration: first-fit

  - path: pages/icon.svg
    alteration: first-fit

  - path: wiki/Home.md
    alteration: first-fit

  - path: wiki/_Sidebar.md
    alteration: first-fit

  - path: wiki/_Footer.md
    alteration: first-fit

  - path: .github/workflows/tailor-wiki.yml
    alteration: always

  - path: .tailor.yml
    alteration: always
```

### Header comment

The first line of `.tailor.yml` is a header comment indicating when the config was created or last updated by Tailor.

- `# Initially fitted by tailor on <DATE>` - written by `fit` when the config is first created.
- `# Refitted by tailor on <DATE>` - written by `alter` when it removes retired workflow entries, normalises the security prerequisite, or merges built-in defaults. The date is the current date (YYYY-MM-DD). If the config does not change, the header does not change.

The `config.Write` function accepts a date string and a header verb. The template uses the verb to select between "Initially fitted" and "Refitted".

### Registry

No global registry. Projects are configured by the presence of `.tailor.yml`.

## Swatch Storage

Swatches are embedded in the tailor binary at build time from `swatches/`:

```
swatches/
├── .editorconfig
├── .shellcheckrc
├── .envrc
├── .gitignore
├── .golangci.yml
├── .goreleaser.yaml
├── .mcp.json
├── .oxlintrc.json
├── .prettierrc.json
├── .prettierignore
├── Dockerfile
├── cubic.yaml
├── CODE_OF_CONDUCT.md
├── CONTRIBUTING.md
├── SECURITY.md
├── SUPPORT.md
├── flake.nix
├── justfile
├── opencode.json
├── .codex/
│   └── config.toml
├── .pi/
│   └── mcp.json
├── go/
│   └── dependabot-disabled.yml
├── just/
│   ├── loader.just
│   ├── tailor.just
│   ├── go.just
│   ├── javascript.just
│   ├── shell.just
│   └── pages.just
├── nix/
│   ├── loader.nix
│   ├── go.nix
│   ├── javascript.nix
│   ├── shell.nix
│   ├── pages.nix
│   └── playwright.nix
├── .github/
│   ├── dependabot.yml  # Go modules follow languages.go
│   ├── workflows/
│   │   ├── build-go.yml
│   │   └── tailor-vendor-hash.yml
│   ├── FUNDING.yml
│   ├── ISSUE_TEMPLATE/
│   │   ├── bug_report.yml
│   │   ├── config.yml
│   │   └── feature_request.yml
│   └── pull_request_template.md
├── pages/
│   ├── index.html
│   ├── style.css
│   ├── theme.js
│   ├── icon.svg
│   ├── static.yml
│   ├── hugo.yml
│   └── jekyll.yml
├── quality/
│   ├── lint-javascript.sh
│   ├── lint-shell.sh
│   └── source-preflight.sh
└── .tailor.yml
```

`.github/FUNDING.yml` has `{{GITHUB_USERNAME}}` substituted automatically. `SECURITY.md` has `{{ADVISORY_URL}}` substituted automatically. If no GitHub repository context exists at `alter` time, the token is left unsubstituted and resolved on a subsequent run. `.github/ISSUE_TEMPLATE/config.yml` has `{{SUPPORT_URL}}` substituted automatically. Resolution follows the same mechanism as `{{ADVISORY_URL}}` and constructs `https://github.com/<owner>/<name>/blob/HEAD/SUPPORT.md`. `.github/dependabot.yml` covers `github-actions` and `nix`. Its `gomod` entry follows the Go selection rules above.

Licences are not embedded - they are fetched at `alter` time via the GitHub REST API (`GET /licenses/{id}`) and written verbatim to `LICENSE`.

## Retired Workflows

> [!IMPORTANT]
> After an upgrade, run `tailor baste` to preview cleanup, then run `tailor alter`. Tailor automatically removes both legacy config entries and files.

The retired paths are `.github/workflows/tailor-automerge.yml` and `.github/workflows/tailor.yml`. Cleanup is unconditional. It applies to entries with any active mode and to historical `triggered` entries. Cleanup also removes a retired file when the config has no matching entry. `baste` reports the migration but changes nothing. `alter` and `alter --recut` write the cleaned config once, then remove each retired file that is present.

## Justfile Integration

The generated root requires Just 1.23.0 or later and imports `just/loader.just`. Tailor preserves an existing root under every alteration mode and `--recut`. Add the exact import manually when a preserved root does not contain it.

The loader conditionally imports available fragments. The core owns `build`, `test`, and `lint`, with inline Go bodies only for explicit Go enablement. Setup, release, and Pages remain operational Just commands. Call Tailor directly. `tailor measure` checks local health without authentication and does not run `tailor baste`. Run `tailor baste` separately for an authenticated preview. The root alone owns `default`. See [managed development files](#managed-development-files).

## Implementation Notes

1. **Overwrite detection**: SHA-256 hash comparison between the embedded swatch content (from the tailor binary) and the on-disk target file. SHA-256 comparison applies only to ordinary `always` swatches; `first-fit` swatches are skipped entirely if the destination exists, with no comparison performed (except for the read-only diff preview under `baste --diff` described in Note 10). The on-disk file is overwritten only when this comparison shows a difference. For a token-bearing swatch configured as `always`, Tailor resolves the token before the hash comparison. `.tailor.yml` uses append-only config merging instead of a content hash. `--recut` bypasses the hash comparison for ordinary `always` and `first-fit` swatches, but still skips `never` swatches. Protected development roots, existing wiki pages, and static Pages starter files remain unchanged.
2. **Interpolation (FUNDING.yml, SECURITY.md, and issue template config)**: These three swatches use token substitution. `.github/FUNDING.yml` has `{{GITHUB_USERNAME}}` substituted at `alter` time from `GET /user`. `SECURITY.md` has `{{ADVISORY_URL}}` constructed from the repository context (owner/name). If no GitHub repository context exists, the token is left unsubstituted and resolved on a subsequent run. `.github/ISSUE_TEMPLATE/config.yml` has `{{SUPPORT_URL}}` constructed from the repository context, which produces `https://github.com/<owner>/<name>/blob/HEAD/SUPPORT.md`. If no GitHub repository context exists, the token is left unsubstituted. No per-swatch configuration is required. Licences are fetched via `GET /licenses/{id}` and written verbatim. Licences do not use token substitution.
3. **No versioning**: No swatch versions, always uses swatches from current tailor binary. Upgrading tailor will cause all `always` swatches to be re-evaluated against the new embedded content; files whose swatch content has changed will be overwritten on the next `alter` run.
4. **No global state**: All state is per-project in `.tailor.yml`
5. **No project registry**: Tailor has no awareness of its consumers. Projects pull from tailor, tailor does not track projects.
6. **Authentication via `go-gh`**: All project metadata, user metadata, licence content, and repository settings are resolved via `go-gh` (`github.com/cli/go-gh/v2`), the official Go library for GitHub CLI extensions. Token resolution follows the `go-gh` precedence order: `GH_TOKEN` environment variable, `GITHUB_TOKEN` environment variable, `gh` config file, `gh` keyring (via the `gh` binary). When `GH_TOKEN` or `GITHUB_TOKEN` is set, the `gh` binary is not required. The `gh` binary is needed only for `gh auth login` (establishing credentials) and as a fallback for keyring-based token access when no environment variable is set. Repository context detection reads git remotes via `go-gh`, so `git` must be present when a GitHub remote exists - but any directory with a GitHub remote already has `git` installed. If no token can be resolved, or the effective host rejects the token, `fit`, `alter`, `baste`, and `revert` exit immediately with an error.
7. **CLI parsing**: [Kong](https://github.com/alecthomas/kong) is used as the command line parser.
8. **Repository settings via API**: Repository settings are applied via `PATCH /repos/{owner}/{repo}` with a JSON body constructed from the `repository` section of `.tailor.yml`, plus separate API calls for security features, topics, and Actions workflow permissions. The `secret_scanning`, `secret_scanning_push_protection`, and `secret_scanning_non_provider_patterns` fields travel in the `security_and_analysis` object of the same PATCH body. The top-level `actions` section uses separate endpoints for core permissions, selected actions, artifact and log retention, and fork pull request contributor approval. The top-level `code_scanning` and `code_quality` sections use the code scanning default setup and Code Quality setup endpoints. The top-level `ruleset` section uses the repository rulesets endpoints (list, get, `POST`, and `PUT` on `/repos/{owner}/{repo}/rulesets`), plus `GET /apps/{app_slug}` and `GET /orgs/{owner}/teams/{team_slug}` to resolve `app` and `team` bypass-actor shorthands. Field names map directly to the GitHub REST API without translation, except for the `rules` map with its `enabled` keys and the optional `role`, `app`, and `team` shorthands in `bypass_actors`. Current settings are read via `GET /repos/{owner}/{repo}` and the relevant separate endpoints for `baste` comparison. All API calls use `go-gh`'s pre-authenticated REST client.
9. **Execution order**: after config parsing, `alter` removes retired entries in memory before authentication. It then normalises the security prerequisites (automated security fixes, secret scanning push protection, and secret scanning non-provider patterns) and emits their warnings before validation. Next, it completes Dependabot preflight, required Go discovery, Pages preparation, and the managed-file preflight before token verification with `GET /user`. It completes Pages and local wiki safety checks and renders any required Go builder workflow before wiki enablement. In a Git worktree, before each revertable remote API write (starting with early `has_wiki: true` enablement and continuing through repository settings, immutable releases, Actions policy, code scanning, Code Quality, the ruleset, labels, variables, and Pages `homepage` updates), it captures pre-apply live values and atomically updates `<gitDir>/tailor/api-snapshots/latest.json` for `tailor revert`. For a declared public wiki, it enables `has_wiki` through the API if needed, then checks remote readiness, local adoption and pending imports. An eligible import runs automatically and completes before normal alterations. A confirmed empty wiki is not a blocker. A blocker stops remaining writes. Confirmed enablement and completed import writes remain. After readiness passes, it writes the changed config once and removes present retired workflow files. The same `GET /user` response resolves `{{GITHUB_USERNAME}}`, so verification adds no extra API call. It then applies repository settings, immutable releases, Actions policy, code scanning, Code Quality, the ruleset, labels, variables, Pages, wiki files, and the licence. In the swatch stage, it publishes Dependabot first, then managed development files and ordinary swatches. Pages files follow. `baste` uses `DryRun`. It reports wiki import plans and readiness blockers and continues the full preview, but writes and removes nothing. `alter` uses `Apply`, and `alter --recut` uses `Recut`.
10. **Stateless first-fit diff engine (`baste --diff`)**: `internal/alter/diff.go` implements a self-contained pure-Go Myers unified diff with zero external diff dependencies and no disk writes. Local file reads reuse `readManagedInspectionFromRoot` (`os.Root` with `O_NOFOLLOW`, post-open `IsRegular()` before `io.LimitReader`, `1 MiB` size cap, and post-read `os.SameFile`, size, and modification-time checks). Inputs are capped at `1 MiB` and `16,384` lines, checked for NUL bytes and valid UTF-8, interned to `uint32` line IDs, and pre-checked against `maxEditDistance = 1024` before allocating a triangular `int32` trace of at most `525,825` elements (under `4 MiB`). Sanitised unified diff output is capped at `1 MiB`, and every emitted line passes through `termtext.EscapeControlText`. When `baste --diff` runs, `prepareGoSwatches` and `resolveGoBuilder` enable non-fatal preview fallbacks for existing `first-fit` `.goreleaser.yaml` and `.github/workflows/build-go.yml` targets, mapping failures to the fixed non-secret `diff skipped` categories while keeping hard errors for missing or `always` Go targets.
