# Commands

Run Tailor from your project directory. Use `baste` to preview changes before `alter`.

## Output controls

Tailor selects the terminal layout when standard output is a terminal and `TERM` is not `dumb`. The layout has a command header, context, and a mode badge. Pipes, redirected output, and `TERM=dumb` use border-free concise reports. Both layouts put attention before changes and distinguish preserved, excluded, and unchanged totals.

| Flag | Behaviour |
|---|---|
| `--format=auto` | Default terminal layout, or border-free concise output for pipes and `TERM=dumb` |
| `--format=plain` | Legacy result rows, with state-aware guidance |
| `--verbose` | Expand every result, with the same delayed terminal spinner |
| `--quiet` | Keep totals, attention, notices, and essential edits or verification steps |
| `--color=auto\|always\|never` | Control colour on capable terminals |
| `--no-progress` | Disable live progress without changing the final report |

`--quiet` takes precedence over `--verbose` and uses border-free concise output even with `--format=plain`. It omits optional and informational guidance, and routine final advice without attention. Required edits and verification steps remain visible. Redirected output and `TERM=dumb` contain no colour or cursor controls, even with `--color=always`. `NO_COLOR` disables automatic colour but retains the terminal layout. `--color=never` also retains the layout. Plain format never uses colour or progress. Verbose mode emits no diagnostic stage records, including in pipes and with `--no-progress`.

The terminal layout uses single-depth panels for attention, proposed or confirmed changes, reapply requests, and the next action. Reapply requests have a separate count outside the alteration count. Default rows use readable names under domain headings. With `--verbose`, totals appear near the header, and domains with changes come first. Each domain groups proposed, applied, created, reapply, matching, preserved, and excluded results in that order. Shared preservation and exclusion reasons appear once before their paths. Qualified ruleset subsections retain exact leaf identifiers. `docket` retains identity details. Matching values have no unchanged-value arrow.

Terminal colours use your palette, with distinct roles for identity, changes, attention, and reapply requests. Matching-only frames use a green accent. All frames use non-grey semantic colours when colour is enabled. Supporting values use normal-weight text in your terminal's foreground, without faint intensity. Suggested commands, explicit backtick spans, and indented guidance snippets receive code highlighting. Backtick delimiters stay visible without colour. Without a UTF-8 locale, frames and arrows use ASCII characters. Widths below 60 columns use no frames. Long result rows use labelled, unboxed details without removing their domain frame. Lists wrap between complete items. Commands, exact keys, paths, and source snippets remain complete.

Default reports hide preserved and excluded details. Border-free concise output also shows reason counts beside their totals. Use `--verbose` to inspect each result. Multiline optional guidance shows a short notice and a verbose hint by default. Use `tailor baste --verbose` for the full adoption steps and safeguards. Explicit `--format=plain` retains the full guidance. Preservation is not a blocker. For example, an unowned Dependabot file is preserved, while inactive Dependabot management is excluded.

Required guidance replaces generic final advice. In the terminal layout, required edits or final advice appear under `Next`. Optional and informational guidance follow `Next` under `Additional guidance` and do not replace the next action. Numbered steps retain their original numbering. For preserved roots and clients, Tailor suppresses instructions for detected setup. See [inspection limits and safety](Configuration#guidance-for-preserved-files). A detected entry is syntax evidence, not runtime acceptance.

When `.tailor.yml` does not list a file that Tailor keeps current by default, `baste` and `alter` name it. This happens after an upgrade adds a file and the `.tailor.yml` entry uses `first-fit`. Add the file under `swatches` with `always` to use it, or with `never` to hide the message.

Use `tailor --format=plain baste` when you need the legacy rows shown below. Guidance still reflects the inspected state.

## FFmpeg-statigo setup

`just setup` is the only setup recipe. It runs inline shell bodies for explicitly enabled components in lexical order, each in a separate Bash subshell. A failed component stops setup. With no component enabled, setup succeeds with guidance. Setup never invokes project quality scripts.

Run setup only after review. It sets local `git config pull.ff only` and `git config submodule.recurse true`. It can initialise recursive submodules, fetch and check out the latest stable release, remove old `third_party/ffmpeg-statigo/lib/*/libffmpeg.a` archives, stage the submodule change, and download libraries. It requires network access. It rejects the ffmpeg-statigo source root. Tailor commands, shell entry, build, test, and lint never invoke setup automatically.

The effective CGO policy generates one shared export in `just/tailor.just`. Explicit false sets `CGO_ENABLED=0`, and explicit true or enabled ffmpeg-statigo sets `CGO_ENABLED=1`. All managed, imported, and root recipes and project scripts inherit this value instead of the caller value, even outside the development shell. Disabled Go or an unspecified policy generates no export and preserves the caller environment. After a policy change, regenerate managed files. Reload the development shell for direct shell commands, which use the Go hook. Just reads the export on each invocation without a shell reload.

The optional development CGO policy does not change the default `CGO_ENABLED=0` release pipeline. Configure FFmpeg release builds separately.

For a preserved flake, adopt both the package loader and the [hook companion](Configuration#nix-shell-hooks) manually. Keep your existing hook last for overrides. Use `TAILOR_NIXOS_DRIVERS=0` to disable host-driver discovery only. Linux component runtime paths and CGO policy remain active.

## Repository selection

Tailor selects a GitHub fetch remote in this order: `origin`, `github`, `upstream`, then another remote. A default set through `gh repo set-default` overrides this order.

This selection applies to `fit`, `alter`, `baste`, `revert`, and `docket`. `fit` checks its target directory. The other commands check the current directory.

In a fork clone, `origin` usually selects your fork. Check the repository with `tailor docket` before `tailor baste` and `tailor alter`.

## `fit <path>`

Creates a project directory and writes `.tailor.yml` with the full default swatch set. It does not copy files or apply settings. `fit .` also works in an existing directory.

The default licence is BlueOak-1.0.0.

```bash
tailor fit ./my-project
tailor fit ./my-project --license=Apache-2.0
tailor fit ./my-project --license=none
tailor fit ./my-project --description="Short description"
tailor fit . --import
```

Without `--import`, `fit` keeps its default behaviour and uses the embedded `swatches/.tailor.yml` defaults for all managed settings, including for existing projects. It copies only repository `description` and `homepage` from GitHub, exactly, including empty strings. An explicit `--description` takes precedence. Without a GitHub remote, the description defaults to the project directory name and the homepage stays omitted. Review `.tailor.yml` and run `tailor baste` before `tailor alter`. The defaults can disable an existing wiki, Code Quality and immutable releases, and replace the `Tailor` ruleset. Topics stay unmanaged because the embedded defaults omit them.

With `--import`, `fit` populates `.tailor.yml` from live GitHub settings instead of embedded defaults. `--import` requires an existing directory with a detected GitHub remote, valid GitHub authentication, and no existing `.tailor.yml`. It does not create directories. It imports live state for repository settings (including topics, workflow permissions, security features, and secret scanning), immutable releases, Actions policy (including selected actions, artifact and log retention, and fork pull request contributor approval), code scanning default setup, Code Quality setup, the `Tailor` branch ruleset, labels, and repository Actions variables. `--description` still takes precedence over the live GitHub description, and `code_scanning` and `code_quality` write `languages: []` only when the setup imports successfully. `license`, `swatches`, `languages`, `mcp`, `pages`, and `social` keep the embedded defaults (with `--license` overriding `license`). Non-`Tailor` rulesets, classic branch protection, secrets, Pages, Wiki, local languages, and MCP settings are not imported.

Any section, field, or item that is absent on GitHub, blocked by insufficient token scope, unavailable, or invalid under Tailor's rules (such as an `evaluate` ruleset, retention outside 1 to 90 days, or a label with an empty description) is omitted instead of falling back to embedded defaults. Tailor prints one `warning:` line to standard error for each skipped section or item. Rate limits, network errors, and HTTP `5xx` responses stop `fit --import` without writing `.tailor.yml`.

A generated `.tailor.yml` sets its own swatch entry to `alteration: always`. On the next `tailor baste` or `tailor alter`, [default merging](Configuration#default-merging) restores omitted sections and fields that have built-in defaults (`repository` fields other than `description`, `homepage`, and `topics`, `actions` core and fork approval settings, `code_scanning`, `code_quality`, `ruleset`, and an absent or empty `labels` section) and manages them in the same run. `immutable_releases`, `actions.artifact_and_log_retention`, `variables`, and repository metadata stay unmanaged when omitted. To keep sections omitted by `--import` unmanaged, review `.tailor.yml` before `tailor alter` and set the `.tailor.yml` swatch entry to `alteration: first-fit` (skips default merging unless `--recut` is passed) or `alteration: never` (skips default merging permanently, even with `--recut`), or declare the values explicitly.

`fit` exits with an error if `.tailor.yml` already exists. Existing configs retain their declared values, including values copied from GitHub by an earlier `fit`. [Default merging](Configuration#default-merging) stays append-only, including with `--recut`.

## `alter`

Reads `.tailor.yml` in the current directory. It applies repository settings, immutable releases, Actions policy, code scanning, Code Quality, the ruleset, labels, variables, Pages, wiki files, and the licence. The swatch stage then publishes Dependabot, managed development files, and ordinary swatches. Pages files follow.

Before normal alterations, Tailor enables a declared public wiki and imports its existing content automatically. Enablement remains if a later check fails. A wiki without pages does not block normal alterations. See [GitHub wiki](GitHub-wiki) for setup and recovery.

```bash
tailor alter               # Apply changes
tailor alter --recut       # Overwrite eligible always and first-fit swatches
```

For a readable unadopted wiki, `alter` imports the complete pinned wiki automatically, including replacements with private backups. Review the plan first with `tailor baste --verbose` if you want to. `--adopt-wiki` is no longer required. `alter` accepts it for compatibility, and it has no effect. `--local-only` rejects `--adopt-wiki`.

Ready, adopted wiki content remains untouched, including dirty edits. The CLI never stages, commits or pushes wiki changes. Commit and push reviewed source changes through the normal project workflow to trigger publication.

`--recut` overrides `first-fit` for ordinary swatches, but it still skips `never`. Existing `justfile`, `flake.nix`, and `.gitignore` roots, wiki starter pages, [static Pages starter files](GitHub-Pages#static-pages-starter), and regular `LICENSE` files are exempt. Ordinary `.gitignore` processing preserves an existing regular file or final symlink byte-for-byte under every mode. It does not read or hash the file, or follow the symlink.

For an active mode other than `never`, Tailor creates a missing `.gitignore` atomically without clobbering a destination that appears during the write. It rejects a directory or special file before repository checks, authentication, or writes. `never` skips that inspection and write. Enabled Hugo or Jekyll Pages is a later additive exception that can replace a final symlink and append its output rule. Review the rule order when an existing matching rule precedes a later negation. For `.tailor.yml`, see [default merging](Configuration#default-merging).

Dependabot uses [whole-file ownership](https://github.com/wimpysworld/tailor/blob/main/docs/design/dependabot-ownership.md). The exact first-line marker is `# Managed by Tailor: .github/dependabot.yml`. Adoption is optional. Keep a custom file unmarked to preserve it. Before adoption, back up the file and review both supported templates and every custom field that replacement will discard. Set `languages.go` explicitly to `true` or `false`. Resolve any `.github/dependabot.yaml` entry. Add the exact marker only after review, then run `tailor baste`. Run `tailor alter` only after approval.

`first-fit` and `always` reconcile owned content, with or without `--recut`. They preserve an unmarked regular file byte-for-byte. An omitted entry or `never` skips both `.yml` and `.yaml` names without inspection.

Active Dependabot preflight runs before repository context, authentication, wiki enablement, or other writes. It rejects alternate `.yaml` entries, unsafe paths, unreadable input, and input or output above 1 MiB. Publication waits until the swatch stage after the licence stage.

Before publication, Tailor rechecks both names, the parent identity, the destination identity and type, the marker, and exact bytes. Creation never replaces a destination that appears after preflight. Replacement uses file sync, close, atomic rename, and directory sync.

When Pages or wiki creates a missing `.github` parent in the same run, Dependabot accepts only the captured private directory identity. Linux and macOS support protected no-replace parent publication. On other platforms, a missing parent returns `errors.ErrUnsupported`; runtime acceptance is not claimed there.

The final check-to-rename race remains, and the complete `alter` run is not a transaction. If publication succeeds before a later sync, cleanup, close, or stage error, Tailor reports the confirmed change and returns the error.

The following workflow is for a future release. Tailor will first build one rooted `.gitignore` snapshot and plan before local or remote mutation. One writer will handle ordinary, Go, and Pages rules. `baste` will show marker snippets for an unadopted existing root, without changing it.

Before publication, Tailor will recheck the file identity, type, and bytes. If they changed, Tailor will report a conflict instead of making a new plan. Run `tailor baste` again, review the new plan, then retry `tailor alter`.

Publication will use an exclusive sibling temporary file, file sync, close, rename, and directory sync. Missing-root publication will not replace a destination that appears. These checks are not an atomic filesystem compare-and-swap because another writer can change the destination between the final check and rename. If that race occurs, recover the project-owned file from Git or backup before retrying with one writer.

Future `.gitignore` atomicity will cover one file only. It will not cover remote operations or the complete `alter` run. Final symlinks, linked parents, directories, special files, unreadable files, and files above 1 MiB will stop future reconciliation. See the [future contract](https://github.com/wimpysworld/tailor/blob/main/docs/design/ignore-sections.md).

If a later step fails, completed local and repository changes remain. Tailor does not roll them back automatically. In a Git worktree, `alter` captures pre-apply live GitHub API values atomically to private Git metadata at `<gitDir>/tailor/api-snapshots/latest.json` before each mutating remote stage, including early `has_wiki` enablement. No-op runs, `baste`, and `alter --local-only` leave any existing snapshot untouched. Use `tailor revert --dry-run` and `tailor revert` to inspect or undo captured GitHub API changes, or fix the reported error and run `tailor baste` before retrying `tailor alter`.

`alter` and `alter --recut` report a completed label after each successful change. Labels include `set`, `created`, `updated`, `removed`, `copied`, and `overwritten`. Wiki imports use `import` and `replace with backup`.

A default merge, retired-entry cleanup, or security prerequisite normalisation in `.tailor.yml` reports `updated`. Security normalisation also shows a warning. A retired workflow file cleanup reports `removed`.

## `baste`

`baste` previews the changes that `alter` will make. It makes no persistent changes and never prompts. Wiki inspection uses isolated temporary Git storage. For a readable unadopted wiki, it previews additions and replacements with backups. For a wiki without pages, it reports the browser step for the first page. A disabled wiki produces guidance until `alter` enables it. Readiness blockers alone do not fail the full preview.

For Dependabot, `baste` distinguishes creation, complete-file replacement, unchanged owned content, preserved unmarked content, skipped management, and conflicts. It creates no file, directory, temporary file, or ownership record.

```bash
tailor baste
tailor baste --diff
tailor baste --diff --include-envrc
```

`baste` uses planned labels. The write commands use the corresponding completed labels:

| `baste` | `alter` and `alter --recut` |
|---------|-----------------------------|
| `would set` | `set` |
| `would create` | `created` |
| `would update` | `updated` |
| `would remove` | `removed` |
| `would copy` | `copied` |
| `would overwrite` | `overwritten` |
| `would import` | `import` |
| `would replace with backup` | `replace with backup` |

In legacy plain output, `skipped` and `no change` use the same labels in all three commands. A skipped file shows its reason after the path.

A default merge, retired-entry cleanup, or security prerequisite normalisation in `.tailor.yml` reports `would update` in `baste`. Security normalisation also shows a warning. After a successful write, `alter` reports `updated`.

Each present retired workflow file reports `would remove` in `baste` and `removed` after deletion.

Legacy rows from `tailor --format=plain baste`:

```
would set:                           repository.has_wiki = false
would update:                        .tailor.yml
would remove:                        .github/workflows/tailor-automerge.yml
would remove:                        .github/workflows/tailor.yml
would copy:                          LICENSE
would overwrite:                     SECURITY.md
no change:                           CODE_OF_CONDUCT.md
skipped:                             .envrc (first-fit, exists)
skipped:                             .github/pull_request_template.md (mode never)
```

### Previewing first-fit drift

Use `tailor baste --diff` to review how existing ordinary `first-fit` swatches differ from the current Tailor templates without writing files. In both default and `--format=plain` output, Tailor prints a blank line followed by the lexicographically ordered unified diff section after the standard report.

`--diff` evaluates active, policy-passing existing ordinary `first-fit` swatches (the 13 default ordinary `first-fit` swatches plus any ordinary swatch reclassified to `first-fit` in `.tailor.yml`). It skips protected roots (`flake.nix`, `justfile`, `.gitignore`), `.github/dependabot.yml`, Shell starters (`.shellcheckrc`, `.editorconfig`), Pages starters, Wiki starters, `LICENSE`, MCP shared starters, and `.tailor.yml`. Byte-identical files are omitted. When every evaluated swatch matches its current template, Tailor prints `All existing ordinary first-fit swatches match the current Tailor templates.`.

Flag restrictions:

- `--diff` and `--include-envrc` are valid only on `baste`.
- `--include-envrc` requires `--diff`.
- `--diff` cannot be combined with `--quiet`.
- `baste` does not accept `--path`.

Because `.envrc` can contain local environment variables or secrets, Tailor omits its diff lines by default and prints `diff omitted for .envrc: local direnv file differs from Tailor template (use --include-envrc to print lines)`. Pass `--include-envrc` only when you want to inspect `.envrc` lines, and review `.envrc` before sharing output or running `direnv allow`.

When you want to adopt upstream template changes into customised `first-fit` files:

- For small or targeted changes, apply the edits manually from the `tailor baste --diff` output.
- For large updates across several `first-fit` files, start from a clean Git working tree, run `tailor alter --recut`, and use `git checkout -p` to restore your local customisations from `HEAD` while keeping the upstream changes.

## `revert`

Restores GitHub repository settings captured before the last mutating `alter` run.

```bash
tailor revert --dry-run    # Preview what revert would restore without making any changes
tailor revert              # Restore captured GitHub API settings
```

`revert` requires a valid Git worktree root, a GitHub repository remote, and GitHub authentication for that host. It loads only the single private snapshot at `<gitDir>/tailor/api-snapshots/latest.json` (`0o700` private directories, `0o600` file, `1 MiB` limit, outside the tracked working tree) and verifies that the snapshot matches the current worktree root and repository (`host`, `owner`, `name`).

Before both `--dry-run` and apply, `revert` re-reads live GitHub state. `--dry-run` makes zero mutating HTTP requests. Neither `--dry-run` nor apply modifies or deletes `latest.json`, so you can re-run `revert` if a transient failure interrupts an earlier attempt.

Safe restoration rules and limits:

- **Security prerequisites**: disables `automated_security_fixes_enabled` before `vulnerability_alerts_enabled`, and disables `secret_scanning_push_protection` and `secret_scanning_non_provider_patterns` before `secret_scanning`.
- **Immutable releases**: skips disabling `immutable_releases` when enforced by the repository owner, without emitting a warning. Default output classifies it as preserved with the reason `enforced by owner`, and `--format=plain` reports `would skip (enforced by owner)`. Otherwise, when disabling `immutable_releases`, `revert` warns that disabling the setting does not unlock already-published releases.
- **Transient and policy skips**: skips `409` in-progress async code scanning or Code Quality setups and `403` or insufficient-scope endpoints without crashing.
- **Rulesets**: restores an existing `Tailor` ruleset in full. If `alter` created the `Tailor` ruleset, `revert` sets `enforcement: disabled` instead of deleting it, and never modifies other rulesets.
- **Created labels and variables**: restores updated labels and variables, and leaves newly created labels and variables in place as `preserved` without deleting them.
- **Not reverted**: `revert` does not change local files, `.tailor.yml`, swatches, GitHub Wiki content, GitHub Pages, or deployment environments, and stores only the single `latest.json` snapshot.

## `docket`

Displays the current GitHub authentication state and repository context.

When authenticated, `docket` verifies the token with `GET /user`. Pages adds no requests to this command.

```bash
tailor docket
```

## `measure`

Checks community health files and configuration alignment. No network access, no authentication, no `.tailor.yml` required.

The Pages workflow is not a community health file. Its registered path remains part of the configuration comparison, even when Pages is disabled.

```bash
tailor measure
```

Legacy rows from `tailor --format=plain measure`:

```
       missing: .github/FUNDING.yml
       warning: LICENSE (contains unresolved placeholders)
       warning: README.md (not managed by tailor)
       present: CODE_OF_CONDUCT.md
not-configured: .github/dependabot.yml
  mode-differs: SECURITY.md (config: first-fit, default: always)
```

| Status | Meaning |
|--------|--------|
| `missing` | Health file does not exist on disk |
| `warning` | Missing `README.md`, known unresolved licence placeholders, or an uninspected licence |
| `present` | Health file exists on disk |
| `not-configured` | Default swatch not in `.tailor.yml` |
| `config-only` | Swatch in `.tailor.yml` not in the built-in default set |
| `mode-differs` | Alteration mode differs from the default |

The `not-configured`, `config-only`, and `mode-differs` statuses appear only when `.tailor.yml` is present.

## Local health diagnostics

`measure` checks which community health files are present, missing, or need attention. It warns when `README.md` is absent or when `LICENSE` contains a known unresolved placeholder. The licence check recognises `year`, `yyyy`, `fullname`, `name of copyright owner`, `name of copyright holder`, `software name`, `project`, `projecturl`, and `email` inside square or curly braces. Matching ignores case, allows ASCII whitespace beside the delimiters, and treats each internal sequence of ASCII whitespace as one space.

Other bracketed licence text and complete Markdown inline links do not cause a warning.

| Licence warning | Action |
|---|---|
| `(contains unresolved placeholders)` | Fill in the licence placeholders manually. |
| `(not inspected: exceeds 1 MiB)` | Inspect the licence manually. Tailor does not scan files above this limit. |
| `(not inspected: read failed)` | Check that `LICENSE` is a readable regular file, fix read access, then rerun `tailor measure`. |

## Justfile recipes

The generated files require Just 1.23.0 or later. The protected root imports managed fragments and owns the sole `default` recipe.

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

Operational commands remain separate:

| Command | Behaviour |
|---|---|
| `just` | List recipes |
| `just setup` | Run explicitly enabled component setup |
| `just release x.y.z` | Validate the clean tree and create a local version tag |
| `just pages` | Preview enabled Pages at `http://127.0.0.1:18473` |

Call `tailor alter`, `tailor baste`, and `tailor measure` directly. From Tailor's source checkout, use `go run ./cmd/tailor alter`, `go run ./cmd/tailor baste`, or `go run ./cmd/tailor measure`.

Tailor's project fragment retains `snapshot`. Snapshot runs `goreleaser release --snapshot --clean --skip=sign`. Tailor's project build script adds `go build -ldflags "-s -w" -o tailor ./cmd/tailor` after the managed build. No quality aliases remain.

### Adopt the Android shell

Enable the [Android declaration](Configuration#ebitengine), then preview and apply within the approved scope. The managed Android shell supports only `x86_64-linux`. New roots expose the optional `android` shell only on that system. Preserved roots require manual adoption with the same `x86_64-linux` guard and overridden `pkgs` as both loaders.

For an existing `android` output, compare SDK versions and overrides before replacing its body with the managed shell import. Keep required custom hooks last. Remove duplicate SDK, adb, Java, and shared hook declarations. Do not add another `android` attribute.

In project recipes, replace the temporary mobile runner build and call with `tailor-ebitenmobile bind`. Retain every bind argument, package path, and output path. Keep Gradle packaging project-owned and pass `-Pandroid.aapt2FromMavenOverride="$ANDROID_BUILD_TOOLS/aapt2"`.

On `x86_64-linux`, after separate SDK approval and any required root adoption, enter `nix develop .#android`. This command is not available for the managed shell on macOS or `aarch64-linux`. Verify binding and unsigned Gradle packaging separately. Tool availability does not prove that an Android application builds.

### Activate Blender MCP

Set `mcp.blender: true`, then run `tailor baste` and `tailor alter` within the approved scope. Review the package fragment, `nix/lib/blender.nix`, owned patch, and four client starters. Existing clients need manual adoption of only the missing `blender-agent-bridge` entry. Preserve disabled entries.

If needed, add `++ import ./nix/loader.nix { inherit pkgs; }` to the preserved flake package list. Adopt the [extension package output](Configuration#blender-agent-bridge) manually in a preserved flake. New roots expose that output automatically. Use the same overridden `pkgs` for the output and both loaders. Review and stage new Nix files and the owned patch with normal approval. Build the matching patched extension with `nix build .#blender-agent-bridge-extension`. Enter the project development shell and start a fresh client from it. Tailor adds no Blender Just recipe or setup command.

After separate approval, install and enable the built extension ZIP, then press **Start** in **Agent Bridge**. For local GLB import into an unsaved blank scene, explicitly configure its import root. Otherwise save the scene and keep the configured root blank. Tailor does not perform these actions. Follow the [Blender security guidance](Configuration#blender-agent-bridge), including private token handling and explicit script trust. Check fresh-client discovery and loopback access without changing global trust or sandbox settings. Configuration parsing alone is not runtime acceptance.

### Activate Playwright MCP

After you set `mcp.playwright: true`, preview and apply the five managed files:

```bash
tailor baste
tailor alter
git status --short
```

Review each new Nix and client file, then stage the approved paths with `git add`. Nix flakes ignore untracked files. Tailor does not stage files.

When the package loader is missing from a preserved `flake.nix`, add the [Nix loader expression](Configuration#managed-development-files) to its package list. Do the same for the Just loader only when you need other managed recipes. Playwright has no Just fragment or recipe.

Enter the project shell with `nix develop`, or reload direnv after `direnv allow`. Start a new client instance from that environment, or use the client's configuration reload command. Then approve Playwright MCP tool calls through the client's normal approval prompt.

The configured MCP server starts its own headless, isolated browser. Do not start a manual stdio server or CDP endpoint. Start `just pages` only when you also want the separate Pages preview server.

A [validated future contract](https://github.com/wimpysworld/tailor/blob/main/docs/design/mcp-adoption.md) defines the proposed `--adopt-mcp` and `--release-mcp` flags. Tailor does not implement these flags and does not infer consent. Future adoption will use a local ownership ledger bound to the project. Entry edits will preserve non-target client bytes, and release will preserve all client file bytes. Release is blocked while a transaction is pending. Reviewed recovery comes first. Client-version acceptance and adoption implementation remain separate follow-on work.

`tailor measure` checks local health without authentication. It does not include the authenticated `tailor baste` preview that the removed `just measure` wrapper ran first. Run `tailor baste` separately when you need that preview.

Tailor preserves an existing root and gives state-aware setup guidance, including for `never`, `--recut`, or an omitted swatch entry. Before you add the exact Just loader import from [managed development files](Configuration#managed-development-files), remove or rename each user recipe that duplicates a managed recipe, including `build` and `test`. Keep custom checks under distinct wrapper names. Tailor does not rewrite user recipes or change production recipe names.

A partial `tailor alter` can leave the imported Just files temporarily invalid. Fix the reported error, then retry `tailor alter` before you run a recipe. The generated dispatch is consistent, but installed tool versions and configuration can produce different diagnostics. The lint aggregation does not change CI policy. Generic Go now supplies Staticcheck with the floor described in [Ebitengine tooling](Configuration#ebitengine).

## Retired workflow cleanup

Run `tailor baste` to preview the upgrade.

Run `tailor alter` to apply it. Tailor cleans up both retired workflows automatically:

- `.github/workflows/tailor-automerge.yml`
- `.github/workflows/tailor.yml`

`baste` changes no files. It reports `would update` when `.tailor.yml` contains retired entries and `would remove` for each retired workflow file on disk.

`alter` and `alter --recut` write `.tailor.yml` once as `updated` when the config contains retired entries. They then delete each present workflow file as `removed`.

Tailor accepts the historical `triggered` mode only for retired entries during this migration. Any other unrecognised swatch path stops validation before Tailor changes any files.
