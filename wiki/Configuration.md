# Configuration

Use `.tailor.yml` to choose the files and GitHub settings that Tailor manages.

[Swatches](#swatches) · [Managed development files](#managed-development-files) · [Go support](#go-support) · [Shell and JavaScript](#shell-and-javascript-support) · [MCP support](#mcp-support) · [Social assets](#social-assets) · [Licences](#licences) · [Default set](#default-swatch-set) · [Modes](#alteration-modes) · [Default merging](#default-merging) · [Config example](#config-file)

## Swatches

Swatches are complete template files embedded in the tailor binary. Tailor copies most swatches unchanged. Tailor replaces tokens in three files at `alter` time:

| File | Token | Resolved from |
|------|-------|---------------|
| `.github/FUNDING.yml` | `{{GITHUB_USERNAME}}` | Authenticated user from `GET /user` |
| `SECURITY.md` | `{{ADVISORY_URL}}` | GitHub repository context |
| `.github/ISSUE_TEMPLATE/config.yml` | `{{SUPPORT_URL}}` | GitHub repository context |

Without repository context, Tailor leaves `{{ADVISORY_URL}}` and `{{SUPPORT_URL}}` unchanged. After you add a GitHub remote, check the selected repository with `tailor docket`.

With default modes, the next `tailor alter` repairs `SECURITY.md`, but preserves the existing first-fit `.github/ISSUE_TEMPLATE/config.yml`. Replace its support token manually with `https://github.com/<owner>/<repo>/blob/HEAD/SUPPORT.md`.

Alternatively, run `tailor baste --diff` to review drift across existing ordinary `first-fit` swatches, then either edit the file manually or run `tailor alter --recut` to regenerate the issue configuration. `--recut` overwrites all eligible `first-fit` swatches, not just that file.

## Managed development files

Tailor manages Just and Nix loaders separately from ordinary swatches. The registry contains 37 ordinary entries. Fresh configurations with all languages disabled contain 25 active swatches. The `justfile` and `flake.nix` entries only control creation when those roots are missing.

Tailor preserves an existing `justfile` or `flake.nix` for every mode and when its swatch entry is omitted. Tailor reports that root as preserved and inspects supported syntax for missing setup or required manual verification. A missing root with mode `never` or an omitted entry stays missing and produces no root guidance. Connect an existing root only when the exact loader line is absent:

```just
import 'just/loader.just'
```

When the package loader is absent, add this expression to the existing Nix package list:

```nix
++ import ./nix/loader.nix { inherit pkgs; }
```

The Nix loader adds package lists only. It can use packages from the existing `pkgs` set, but it does not add flake inputs or change outputs. The one exception is the pinned ntrecord release binary, which `nix/ntrecord.nix` fetches with a fixed hash. Review and add new Nix files and owned patches to Git, because Nix flakes exclude untracked files. Tailor does not inspect or stage the Git index.

New `flake.nix` roots do not include Tailor. Install Tailor once, for example with Home Manager, instead of in each project's development shell. A bad Tailor release then cannot break the shell of every project. To remove Tailor from an existing root, delete the `tailor.url` input, the `tailor` output argument, and the line that adds the `tailor` package. Then run `nix flake lock` and `nix-direnv-reload`.

Tailor always reconciles `just/loader.just`, `nix/loader.nix`, `just/tailor.just`, and the `nix/ntrecord.nix` [terminal recording](#terminal-recordings) fragment. The fixed loader does not read `.tailor.yml` when Just runs. The generated `build`, `test`, and `lint` dependencies come from the last successful Tailor reconciliation. Go, Python, Rust, Shell, JavaScript, Pages, Social, Blender, and Playwright use their capability declarations:

| Declaration | Managed fragment action |
| --- | --- |
| `true` | Create the fragment or replace its owned content. |
| `false` | Remove only an owned fragment. |
| Absent | Do not inspect or change the fragment. |

Owned files start with `# Managed by Tailor: <registered path>`. Tailor stops on an unmarked file at a managed destination. A disabled fragment with a missing destination causes no change.

The generated root requires Just 1.23.0 or later and owns the sole `default` recipe. The core provides exactly three quality commands: `build`, `test`, and `lint`. It also keeps the operational `setup` and `release` commands. Call `tailor alter`, `tailor baste`, and `tailor measure` directly, without Just wrappers. Pages owns `pages`. Social owns `og`. `just/go.just` is an empty compatibility import with no recipes.

Typed registry metadata selects embedded shell bodies for explicitly enabled capabilities. The renderer places those bodies directly in the core in lexical capability order. Preflight checks each selected body in the core. False and absent Go declarations exclude Go bodies. Go, Python, Rust, Shell, and unified JavaScript/TypeScript are the supported quality ecosystems. Empty build and test commands print guidance, then run an optional project script. Workflow lint runs once when a YAML workflow exists, otherwise it prints a skip message. Missing tools and command failures remain errors.

A `never` mode for `justfile` or `.golangci.yml` does not disable Go bodies selected by `languages.go: true`. Remove old quality recipes and aliases from preserved roots and project fragments before loader adoption. Move project-specific quality work into the optional scripts below. Retained marked Go fragments with legacy quality recipes require explicit Go enablement for migration, or manual removal of those recipes. Do not rename legacy helpers into another quality API. Release remains independent of language declarations and keeps its existing local tag flow.

If you manually delete a managed Just fragment, Just can fail while it parses every recipe. Run `tailor baste` directly. Review the full plan. After approval, run `tailor alter`. The alteration can change other declared files and repository settings.

Keep the capability declaration explicitly true so that Tailor recreates the fragment. If the declaration is absent, enable it or restore the deleted fragment from Git. An older retained `just/go.just` can still define `build` or `test`, which conflicts with the new core aggregate. Tailor stops before writes. Set `languages.go: true` to migrate the fragment, or remove or rename its legacy `build` or `test` recipe. Do not edit generated dependencies manually. Do not use `--recut` for this recovery.

### Nix shell cache

New `.envrc` starters watch `nix`, `nix/hooks`, `nix/lib`, `nix/shells`, and their `.nix` files before `use flake`. File watches detect edits. Directory watches detect added or removed fragments, including hook fragments. Missing directories are watched too, so their creation triggers a reload. Watches stay within these four directories, not the whole repository.

Existing `.envrc` files use `first-fit`, so normal alterations preserve them. Manually add this block before your existing `use flake` line:

```bash
watch_file nix nix/hooks nix/lib nix/shells
for file in nix/*.nix nix/hooks/*.nix nix/lib/*.nix nix/shells/*.nix; do
  if [ -e "$file" ]; then
    watch_file "$file"
  fi
done
```

Keep `nix_direnv_manual_reload` if you want manual rebuilds. Review the `.envrc` change, then run `direnv allow` when direnv requests approval. Run `nix-direnv-reload` to rebuild the cache, then return to the shell prompt. Manual mode can retain the old environment until that rebuild. A reload alone cannot repair missing watches in nix-direnv 3.1.2. Tailor does not grant approval or rebuild the cache automatically.

Custom imports outside these directories need their own watches before `use flake`. Review and add new Nix files to Git separately, because watches do not change flake source inclusion.

### Guidance for preserved files

`baste` and `alter` inspect preserved roots and enabled MCP client destinations without changing them. Detected setup suppresses redundant instructions. Confirmed missing setup produces a manual edit. Unknown setup produces a verification step.

Inspection reads regular files of at most 1 MiB. Final or parent symlinks, unsafe paths, unreadable files, non-regular files, and concurrent changes produce unknown state. On non-Unix platforms, no-follow inspection is unavailable, so manual verification remains necessary.

Client inspection reads JSON or TOML server names, not runtime compatibility. Invalid syntax, duplicate JSON keys, and unsupported server collections require manual verification. Disabled entries remain untouched and receive no replacement suggestion.

Just inspection recognises literal top-level loader imports. Nix inspection recognises limited literal forms for the package loader, core hook, enabled Android output, and enabled Blender extension output. Indirect or unsupported composition requires manual verification. Tailor does not evaluate Nix or prove that a client, extension, or development shell works.

Use the same overridden `pkgs` for both loaders and keep custom hooks last. Retain normal shell, direnv, SDK, extension, and client approvals. Run `tailor baste` after manual edits. Check runtime behaviour through a fresh client from the development shell.

### Nix shell hooks

`nix/loader.nix` still returns a package list. The separate `nix/hooks.nix` returns a shell string from registered hooks only. Missing optional fragments are safe during partial upgrades. Tailor always owns `nix/hooks.nix` and `nix/hooks/core.nix`. Go selects `nix/hooks/go.nix`. The FFmpeg component selects `nix/hooks/go-ffmpeg-statigo.nix`.

New flake starters import both loaders. For a preserved root, manually compose the hook without replacing custom content:

```nix
shellHook = (import ./nix/hooks.nix { inherit pkgs; }) + "\n" + existingHook;
```

Replace `existingHook` with your existing hook expression, or omit the concatenation when no hook exists. Pass the same `pkgs` set, including any Go override, to both loaders. Tailor never rewrites existing target roots.

The helper functions run first, component hooks run next, and the core host hook runs last. On NixOS, `LD_LIBRARY_PATH` puts `/run/opengl-driver/lib` first, component libraries next, and existing entries last. The path helper removes duplicate and empty entries and tolerates repeated shell entry and unset variables.

Component runtime libraries enter `LD_LIBRARY_PATH` on all Linux hosts. Only host-driver discovery requires runtime `/etc/os-release` to contain `ID=nixos`. Tailor parses this file without sourcing it. Set `TAILOR_NIXOS_DRIVERS=0` to disable host-driver discovery, not component runtime paths or CGO policy. Darwin receives neither Linux packages nor graphics hooks.

The FFmpeg component adds `vulkan-loader`, `intel-media-driver`, and `vpl-gpu-rt` on Linux. Its library order is oneVPL, Intel media, then Vulkan. On NixOS, it defaults `ONEVPL_SEARCH_PATH` to the oneVPL library directory and `LIBVA_DRIVERS_PATH` to system DRI or Intel DRI fallback. The core hook defaults `VK_DRIVER_FILES` to sorted, readable host ICD manifests, including files under linked driver directories. This core default also applies to Ebitengine without ffmpeg-statigo. These defaults apply only to unset variables. Explicit empty values and user choices remain unchanged. Tailor neither detects GPU vendors nor forces `LIBVA_DRIVER_NAME`.

### Terminal recordings

Every managed development shell includes `nix/ntrecord.nix`. This fragment has no configuration key. It supplies these tools:

| Tool | Use |
| --- | --- |
| `ntrecord` | Records VHS-style tapes to GIF, MP4, WebM, text, or PNG frames. |
| `ffmpeg` (`ffmpeg-headless`) | Converts recordings, for example to animated WebP. |
| `gifsicle` | Optimises GIFs. |
| `oxipng` | Optimises PNG frames and screenshots. |

ntrecord is a pinned release binary for `x86_64-linux`, `aarch64-linux`, `x86_64-darwin`, and `aarch64-darwin`. On other systems the shell omits ntrecord and keeps the other tools.

A wrapper gives ntrecord its fonts. Use `Set FontFamily "Fira Code"` in tapes. Nerd Font symbols, such as Powerline separators and file icons, fall back to Symbols Nerd Font, then DejaVu. The wrapper sets `XDG_DATA_HOME` for the ntrecord process only, not for the shell. Set `NTRECORD_FONT_PATH` to replace the fallback font directories.

Tailor ships no recording recipes. Add your own recipe or script. Run ntrecord without direnv variables, so the recorded shell does not reload the environment, then convert the result:

```bash
env -u DIRENV_DIR -u DIRENV_FILE -u DIRENV_DIFF -u DIRENV_WATCHES \
  -u PROMPT_COMMAND -u BASH_ENV \
  ntrecord demo.tape
ffmpeg -y -v error -i .demo.mp4 -c:v libwebp_anim -lossless 1 -loop 0 pages/demo.webp
```

If a preserved `flake.nix` already builds its own ntrecord derivation and font wrapper, remove both. Keep the `nix/loader.nix` import, which now supplies ntrecord.

## Python support

Set `languages.python: true` for one root uv package. False removes only owned `just/python.just` and `nix/python.nix` fragments. Omission preserves them. Python files do not activate support.

Provide regular, non-symlink `pyproject.toml` and `uv.lock` files, a named package, a build backend, and `project.requires-python`. Tailor rejects workspaces, workspace membership, and local, URL, or VCS dependencies. It never creates a manifest, lock, or environment during alteration.

The Nix fragment supplies Python with `packaging` and `pip-audit`, plus uv, Ruff, and BasedPyright. Its `tailor-python` wrapper selects that interpreter even when an unrelated environment puts its `python3` first on `PATH`. The audit package uses the same overridden Python. These packages use the existing `pkgs`. It adds no application libraries, pytest, flake inputs, or lock changes. Declare pytest in the project's default development dependency group.

Python requirements use PEP 440 through `packaging`. A requirement must contain an explicit `>=`, `~=`, or `==` floor without a wildcard. `.python-version`, when present, must contain one `3.MINOR` or `3.MINOR.PATCH` value. Both the selected Nix Python and the project interpreter must satisfy these constraints. A newer compatible interpreter does not test the minimum supported version.

Run `just setup` explicitly to create or synchronise `.venv`. Setup validates metadata, runs `uv lock --check`, then `uv sync --locked --python "$selected_nix_python" --no-python-downloads`. Python recipes set `UV_PYTHON_DOWNLOADS=never`. A conflicting `UV_PROJECT_ENVIRONMENT` fails. An unrelated active environment is not selected.

Quality commands require `.venv/pyvenv.cfg` and executable `.venv/bin/python`. The interpreter can be a normal symlink. Environment directory symlinks and unsafe project parents fail. Quality preflight runs `uv lock --check` and `uv sync --check --locked --python "$project_python" --no-python-downloads`. It never synchronises implicitly.

| Command | Python work after preflight |
| --- | --- |
| `just build` | `uv build --python "$project_python" --no-python-downloads` |
| `just test` | `"$project_python" -m pytest` |
| `just lint check` | Ruff format check, Ruff check without fixes, BasedPyright with `--baselinemode=lock`, then audit |
| `just lint correct` | `ruff check --fix --no-unsafe-fixes .`, then `ruff format .`, then all checks and audit |

Build isolation can download build dependencies and execute the backend. The project lock does not pin isolated build dependencies. Builds can create source-tree metadata and distributions. Lint preserves source, locks, and type baselines. Tools can write caches.

Audit exports default groups to a temporary requirements file with `uv export --locked --format requirements-txt --no-emit-project --no-hashes`. The selected Nix Python runs `-m pip_audit --requirement FILE --no-deps --disable-pip --strict`. Project and audit Python must have identical packaging marker environments, including patch versions, implementation, and platform fields. The check uses the managed `packaging` module without installing it in `.venv`. A mismatch stops lint before quality commands or sync. Rebuild `.venv` with explicit setup before retrying. Audit covers the active platform, not every extra or cross-platform lock branch. Export, collection, network, and vulnerability failures stop lint. The temporary file is removed on exit.

`ruff.toml` and `pyrightconfig.json` are Python-only first-fit starters. The type starter selects `standard` with `failOnWarnings: false`. Tailor detects alternative root, ancestor, and nested policies with a TOML parser. It preserves those policies, including under `always` and recut. Existing Black or mypy policy produces adoption guidance instead of a conflicting starter. Adopt explicit Ruff and BasedPyright policies before lint. Tailor does not translate mypy plugins or run implicit BasedPyright recommended defaults. `measure` reports equivalent policies as present and adoption conflicts as warnings. A preserved policy is not proof that root lint can use it. Ruff discovers nested policies for files in those directories. BasedPyright requires an explicit policy at the project root or an ancestor. If only nested type policies exist, manually adopt a root policy before lint. Tailor preserves the nested policies and rejects implicit root defaults.

## Shell and JavaScript support

Enable either capability independently:

```yaml
languages:
  shell: true
  javascript: true
```

`typescript` is an alternative spelling for `javascript`. Use one key, never both, even when their values match. Both spellings enable the same JavaScript and TypeScript checks. Tailor preserves your spelling on configuration writes. New configurations declare `shell: false` and `javascript: false`. Existing absent keys stay absent.

The tools follow the Go pattern. The Nix package loader supplies fixed tools from your existing `pkgs`, and the shared Just core runs them. No `package.json`, npm dependencies, npm scripts, ESLint setup, or TypeScript parser package is required.

| Capability | Managed fragments | Nix packages |
| --- | --- | --- |
| Shell | `just/shell.just`, `nix/shell.nix` | `shellcheck`, `shfmt` |
| JavaScript or TypeScript | `just/javascript.just`, `nix/javascript.nix` | `nodejs`, `oxlint`, `prettier` |

True creates or updates owned fragments. False removes only owned fragments. Omission leaves fragments uninspected. The Just fragments contain no recipes. Existing roots and project configuration remain protected. Review the full `tailor baste` plan before an approved `tailor alter`. Add missing loader imports manually and reload your development shell after review.

| Command | Source checks |
| --- | --- |
| `just lint` or `just lint check` | Oxlint and Prettier check, then ShellCheck and shfmt diff, for enabled capabilities |
| `just lint correct` | Prettier write, then Oxlint and Prettier check. shfmt write, then ShellCheck and shfmt diff. Each check runs once. |
| `just build`, `just test`, `just setup` | No automatic Shell or JavaScript work and no requirement for these lint tools |

Workflow lint runs once before ecosystem bodies. Enabled bodies run in lexical order, with the project lint hook last. Missing tools and command failures stop the command. No installer fallback runs. Correction uses formatters only, not Oxlint fixes, import sorting, or ShellCheck patches. JavaScript checks are untyped. Tailor does not run the TypeScript compiler or select a package manager. Builds, tests, embedded shell, and additional checks belong in the existing project hooks.

### Shell starter policy

`languages.shell: true` adds `.shellcheckrc` and `.editorconfig` with `first-fit` defaults. False or omission preserves existing files. `never` skips inspection and creation. Existing root files remain byte-for-byte unchanged in every mode, including `always` and `--recut`. Tailor never merges or appends to these shared files.

The `.shellcheckrc` starter is deliberately comments-only:

```ini
# Keep the default checks and infer the dialect from each script.
# Supply sourced files explicitly, or use -x in a project-specific hook.

# Add only after checking that runtime source paths are script-relative:
# source-path=SCRIPTDIR

# Enable only after reviewing intentional conditional function calls:
# enable=check-set-e-suppressed
```

Keep the default checks and dialect inference. Review the commented options per project before enabling them. The starter sets no `external-sources` directive, forced Bash dialect, or blanket disable.

Even a comments-only root rc shadows inherited policy. Tailor therefore preserves the first native ShellCheck 0.11 candidate instead of creating a competing root file. Lookup checks `.shellcheckrc`, then plain `shellcheckrc`, in the project directory and each ancestor, nearest first. If none exists, it checks `$HOME/.shellcheckrc`, then `$XDG_CONFIG_HOME/shellcheckrc`. An absent or relative XDG directory uses `$HOME/.config/shellcheckrc`. Nested rc files remain unchanged and are not searched.

The `.editorconfig` starter contains only:

```ini
[*.{sh,bash}]
indent_style = space
indent_size = 4
switch_case_indent = true
simplify = false
minify = false
```

Four spaces are a personal formatting choice. `switch_case_indent` is the supported shfmt key, not the newer master key `case_indent`. There is no `root = true`, global `[*]` section, `.shfmtrc`, forced dialect, or command-line style override. Other-language settings continue to inherit from safe ancestor files.

For an existing shared EditorConfig, review and adopt the Shell section manually. Tailor warns unless the file exactly matches the starter. It does not parse globs, section order, or `unset` to claim equivalent coverage. Add exact sections for extensionless scripts manually. Discovery can select these scripts without applying the extension-only formatting section.

Inspection uses fixed paths and reads at most 1 MiB per file without executing configuration. Unsafe, linked, non-regular, inaccessible, oversized, or unsupported inputs require manual adoption, not replacement. Unknown home paths, non-empty `SHELLCHECK_OPTS`, and Windows fallback lookup require manual verification before rc creation. `baste` writes nothing. `measure` reports inherited rc policy as present and unverified policy as warnings, not missing files. Presence does not prove runtime compatibility.

### JavaScript starter policy

Either JavaScript spelling activates three ordinary `first-fit` swatches. False or omission preserves existing files without creating or retiring starters.

`.oxlintrc.json` enables native correctness checks only:

```json
{
  "plugins": ["typescript", "unicorn", "oxc"],
  "categories": {
    "correctness": "error"
  }
}
```

`.prettierrc.json` records syntax defaults and lets Prettier select the parser:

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

The starter omits `printWidth`, `tabWidth`, `useTabs`, and `endOfLine`. Existing EditorConfig width, indentation, and line endings continue to apply. Otherwise, Prettier uses its defaults. JavaScript support does not inspect or rewrite EditorConfig. Shell support has the separate preservation rules above.

`.prettierignore` contains these lines with a final newline:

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

Normal alterations preserve existing canonical files. Explicit `always` and `--recut` can replace them when no alternate, conflicting, or unsafe policy blocks replacement. A root `.prettierrc.json` does not block a missing `.prettierignore`, including on later alterations.

Tailor checks fixed filenames at the project root and ancestors, not descendants. Alternative or inherited Prettier configurations and package `prettier` metadata prevent competing configuration and ignore starters. Ancestor `.oxlintrc.json` policies prevent a competing Oxlint starter. `.oxlintrc.jsonc`, `oxlint.config.ts`, and `oxlint.config.mts` require manual verification, not claims about runtime acceptance.

Existing ESLint legacy or flat configuration, package `eslintConfig`, and Biome JSON or JSONC policy prevent all three starters. Tailor preserves that stack and warns that manual adoption is required. It does not translate policy or select another backend. Native Oxlint and Prettier lint bodies stay enabled. Review policy before running lint. An editor ESLint language server is separate from Tailor's Oxlint command-line checks.

Unreadable, oversized, malformed, ambiguous, symlinked, and non-regular inspection inputs produce warnings, never absence claims. Package metadata reads have a 1 MiB limit. `baste` writes nothing. `measure` reports equivalent policy as present and adoption cases as warnings, without misleading `not-configured` findings. Presence proves no runtime compatibility.

Extend native configuration with project-specific browser, Node.js, or framework scopes. Tailor adds no universal globals, framework rules, typed checks, compiler checks, or npm dependencies. Builds and tests remain in project hooks. Existing editor configuration and Nix package policy remain project-owned.

See [Oxlint configuration](https://oxc.rs/docs/guide/usage/linter/config), [Oxlint plugins](https://oxc.rs/docs/guide/usage/linter/plugins), and Prettier [options](https://prettier.io/docs/options), [configuration](https://prettier.io/docs/configuration), and [ignores](https://prettier.io/docs/ignore).

### Source selection and project policy

Discovery requires Git and includes tracked and untracked files. Git ignores also exclude tracked files. NUL-delimited paths preserve spaces, newlines, glob characters, and leading hyphens.

JavaScript selects `.js`, `.jsx`, `.mjs`, `.cjs`, `.ts`, `.tsx`, `.mts`, and `.cts`. Shell selects `.sh`, `.bash`, and extensionless files with sh/bash shebangs, including non-executable scripts. Fish, PowerShell, data files, and ordinary Makefiles are outside this scope. Put extensionless fragments without shebangs and shell embedded in YAML in `just/project/lint.sh`. An empty selection prints a skip message, not a whole-repository quality claim.

Authored sources in hidden directories and in `config` or `configs` directories remain eligible. Both capabilities exclude these directories: `.git`, `.cache`, `.next`, `.nuxt`, `.svelte-kit`, `.output`, `node_modules`, `vendor`, `third_party`, `third-party`, `generated`, `dist`, `build`, `coverage`, `target`, `result`, `credentials`, and `secrets`. They also exclude environment files, tool configuration filenames such as `.prettierrc.*`, `.eslintrc.*`, `.babelrc.*`, and `*.config.*`, generated and minified filenames, and TypeScript declarations. Generated markers (`@generated`, `Code generated`, or `DO NOT EDIT`) exclude files only within leading header comments in the first 50 lines. Strings and later body comments do not exclude files. Add other generated, vendor, and sensitive paths to your Git ignore policy.

Git submodules and untracked nested repository directories are skipped without recursion. A tracked regular source file replaced by a directory still fails validation. Source symlinks, non-regular files, and symlinked parents within the project fail before formatting. Symlinked workspace ancestors outside the project are permitted. Deleted tracked files are skipped.

Native ignore policies remain active, including Oxlint `ignorePatterns` and `.eslintignore`, Prettier `.prettierignore`, and shfmt EditorConfig ignores. Oxlint warnings fail lint. If native ignores exclude every selected JavaScript file, Oxlint does not treat the empty selection as an error.

Existing `.shellcheckrc`, Prettier configuration, and EditorConfig files remain project-owned. shfmt uses `--apply-ignore` with `-d` or `-w`, without style overrides or Tailor-enabled simplification and minification. Review any semantic formatting options that your EditorConfig explicitly enables. Prettier configurations that need local plugins remain your responsibility. Tailor never evaluates configuration code. It parses only top-level package metadata to detect existing policy keys.

## Rust support

Set `languages.rust: true` for one root Cargo package or host-compatible workspace. False removes owned Rust fragments. Omission leaves them untouched. Cargo files do not activate Rust.

Rust requires regular root `Cargo.toml` and `Cargo.lock` files. Symlinks, unsafe parents, and missing tools fail before quality commands. The Nix fragment supplies `rustc`, `cargo`, `rustfmt`, `clippy`, and `cargo-audit` from your existing `pkgs`. Pass a coherent overridden package set when you use a custom toolchain. Tailor changes no flake inputs, locks, or toolchain files.

| Command | Rust commands |
| --- | --- |
| `just build` | `cargo build --workspace --locked` |
| `just test` | `cargo test --workspace --locked` |
| `just lint check` | `cargo fmt --all -- --check`, then `cargo clippy --workspace --all-targets --locked -- -D warnings`, then `cargo audit --file Cargo.lock` |
| `just lint correct` | `cargo fmt --all`, then all check commands |

Commands cover every workspace member with default features. Tests retain documentation tests. Libraries and multiple binaries need no selection. Cargo keeps its normal outputs. Add `target/` to your ignore file manually if required.

Locked commands can download dependencies and write build caches. Audit can fetch its advisory database. Correction formats source only. It does not update dependencies, generate locks, or apply Clippy fixes. Cargo build scripts are not sandboxed.

Workflow lint runs once, then enabled ecosystems run in lexical order, then project hooks run. Rust adds no setup, releases, or Dependabot changes. Existing `justfile` and `flake.nix` roots remain protected, including under `always` and `--recut`. Add missing loader imports manually. Ordinary first-fit files keep their existing alteration rules.

## Go support

Set `languages.go: true` or `languages.go: {enabled: true}` to add Go development and release files. The mapping form requires Boolean `enabled`:

```yaml
languages:
  go:
    enabled: true
    cgo: true
    ffmpeg-statigo: true
```

The optional keys are `cgo`, `ffmpeg-statigo`, and `ebitengine`. The `cgo` and `ffmpeg-statigo` values must be Booleans. The `ebitengine` value accepts a Boolean or the mapping described in [Ebitengine](#ebitengine). Unknown keys, null values, and a mapping without `enabled` are invalid. The ffmpeg-statigo component requires enabled Go and rejects explicit `cgo: false`. With the component enabled, omitted `cgo` resolves to true without changing authored YAML. Otherwise omitted `cgo` leaves the caller environment unchanged. The always-managed `just/tailor.just` exports the effective `CGO_ENABLED` value once: `"0"` for false or `"1"` for true. This export overrides the caller environment for all managed, imported, and root recipes and project scripts, including setup and source commands. No per-ecosystem export is needed. Disabled Go or absent policy emits no export. The Go shell hook applies the same policy to direct shell commands, independently of the graphics guard and opt-out. The rendered builder workflow also receives the policy. Regenerate managed files after a policy change. Reload the development shell for direct shell commands. Just needs no shell reload.

Component true creates owned Just, Nix package, and Nix hook fragments. The Just fragment is an empty compatibility import. The core `setup` recipe contains the enabled component body. Component false removes only owned fragments. An absent component preserves them, unless Go is explicitly false. Go false removes owned Go and component fragments. Go absent preserves all of them. Default merging preserves the authored Boolean or mapping form and does not insert optional keys.

The component is for consumer repositories with `third_party/ffmpeg-statigo`, not the ffmpeg-statigo source root. It never runs setup automatically. See [explicit setup effects](Commands#ffmpeg-statigo-setup). Release generation and source discovery still use `CGO_ENABLED=0`. This component does not provide cross-platform FFmpeg releases.

Minimal Boolean form:

```yaml
languages:
  go: true
```

Go is opt-in. New configs use `false`. Existing configs without this setting remain unchanged, including during default merging. Tailor accepts `go`, `python`, `rust`, `shell`, and `javascript` (or its mutually exclusive `typescript` alias) language keys. All except Go accept only Boolean values. Go also accepts the mapping above. Null values and unknown language keys are errors. CodeQL language settings do not enable these swatches.

| Swatch | Purpose | Default mode |
|---|---|---|
| `.golangci.yml` | Go lint configuration | `first-fit` |
| `.goreleaser.yaml` | Executable builds, archives, native packages, container images, and GitHub Releases | `first-fit` |
| `.github/workflows/build-go.yml` | Tests, lint checks, a Nix package build when `flake.nix` and `nix/package.nix` exist, a check that the development shell builds when `flake.nix` exists, pull request snapshots, and releases from version tags | `first-fit` |
| `.github/workflows/tailor-vendor-hash.yml` | Fixes `vendorHash` in `nix/package.nix` on Dependabot Go pull requests | `always` |
| `Dockerfile` | Non-root container image for each executable | `first-fit` |

The release configuration disables CGO and produces these outputs by default:

| Output | Platforms | Contents or destination |
|---|---|---|
| Archives | Linux and macOS, amd64 and arm64 | All discovered executables, attached to GitHub Releases with checksums |
| Native packages | Linux, amd64 and arm64 | `deb`, `rpm`, `apk`, and `archlinux` packages with all discovered executables, attached to GitHub Releases |
| Container images | Linux, amd64 and arm64 | One image per executable, published to GHCR |

Pull requests and default-branch pushes produce downloadable archives, native packages, and checksums without publication. Snapshot jobs also build container images locally, but do not upload or push those images. Tags that match `v*.*.*` publish releases and versioned container images. Only stable releases update the container `latest` tag.

The release job uses the existing GitHub token with `packages: write`. No extra secret, Nix environment, GoReleaser Pro licence, or signing setup is required.

Native packages use `GITHUB_REPOSITORY_OWNER` as their default maintainer. Before publication, replace `nfpms[].maintainer` in `.goreleaser.yaml` with your project's maintainer name and email address.

Native packages take their description from `repository.description` and their licence from `license` in `.tailor.yml`. Tailor writes both when it creates `.goreleaser.yaml`. When either value is empty, or `license` is `none`, Tailor omits that field. Some package repositories reject a package without a description or licence.

A single executable uses `ghcr.io/<owner>/<repo>`, in lowercase. Tailor replaces each `_` and `.` in the repository name with a hyphen. Tailor adds `image` before a leading hyphen and after a trailing hyphen. For example, `Owner/my_app` becomes `ghcr.io/owner/my-app`, and `Owner/.app` becomes `ghcr.io/owner/image-app`.

Multiple executables append a hyphen and a normalised binary name. Tailor lowercases binary names, converts non-alphanumeric runs to hyphens, and trims leading and trailing hyphens. Numeric suffixes resolve collisions.

The Dockerfile uses the same digest-pinned Chainguard static base as Tailor's root Dockerfile. It runs as a non-root user. The `BINARY` build argument selects the executable, which the image installs at a fixed entrypoint.

The digest fixes the base image for reproducible builds. Tailor maintainers review newer upstream digests and update the root Dockerfile and swatch together when they accept a refresh. The generated Dependabot configuration does not update Docker images. For an existing project, review a newer upstream digest and update the `FROM` line manually. Normal `first-fit` alterations preserve your Dockerfile, even after a Tailor upgrade.

Use GoReleaser v2.18.0 or later for local snapshots. Local snapshots require Docker with a running daemon and Docker Buildx. Replace `owner/repo` and `owner` with your repository's values. Run this command from the project root:

```bash
GITHUB_REPOSITORY=owner/repo GITHUB_REPOSITORY_OWNER=owner goreleaser release --snapshot --clean
```

`--clean` removes the previous `dist` directory before the build. GitHub Actions supplies both environment variables automatically.

Tailor discovers executable packages from local source files in the root Go module when it needs a new release configuration. It supports one or several executables. Discovery skips symlinks, vendor directories, testdata, nested modules, and test files. It also skips files and directories with a dot or underscore prefix. It never runs project code or `go list`.

If Tailor finds no supported executable, or finds unsupported build constraints, the required release configuration fails preflight before writes. An existing first-fit `.goreleaser.yaml` or a `never` entry needs no discovery. For a library-only project, set `.goreleaser.yaml`, `.github/workflows/build-go.yml`, and `Dockerfile` to `never`. Keep `.golangci.yml` if needed.

Before Tailor creates or replaces the release configuration, `Dockerfile` must be a regular file, or Tailor must plan to create it. Tailor preserves an existing first-fit Dockerfile during normal alterations. A custom Dockerfile must accept the generated release configuration's `BINARY` argument and platform-specific binary layout.

Before Tailor creates or replaces the builder workflow, it checks the lint and release configurations. Both must already be regular files, or Tailor must plan to create them. Tailor does not check the contents of customised configurations.

When Go is true, Tailor places Go bodies in `just/tailor.just` and updates the empty `just/go.just` compatibility import. The managed build validates all packages before publication to `bin/`. Library-only modules succeed without `bin/`. Duplicate names, symlinked `bin`, and non-regular outputs fail. Existing regular executables can be replaced. The managed body writes no root binary, but a project script can add one. The Nix fragment retains the existing Go development tools.

### Ebitengine

Set `ebitengine: true` inside the enabled Go mapping for desktop and web support. To add Android, use this declaration:

```yaml
languages:
  go:
    enabled: true
    ebitengine:
      enabled: true
      android:
        enabled: true
```

Desktop and web support are always included. Android is off unless its mapping contains `enabled: true`. Enabling Android accepts the Android SDK licence terms. Acceptance applies only to the dedicated shell's private SDK package set, not global Nix settings. Android uses platform 35, build-tools 35.0.0, and NDK 28.2.13676358. Keep different versions in a project-owned shell. There are no profile, licence, or version switches. Unknown keys, nulls, incorrect types, and enabled children under disabled parents fail before writes. Default merging preserves authored declarations.

Omission preserves owned files. Component false or Go false removes them. A declared true component selects desktop and web support, so changing a mapping to Boolean true removes an earlier Android shell. Four private Nix files supply packages, runtime libraries, a hook, and the optional Android shell. No recipe or setup action is added.

Tools include Bash, GNU tools, Git, curl, gzip, zip, unzip, the mobile runner, Brotli, and miniserve. Generic Go supplies Staticcheck with a `2026.2.2` floor, built with the caller's Go. Versions at or above the floor preserve caller sources and overrides, including forks. Older versions use a pinned upstream fallback. Linux also receives nine ALSA, OpenGL, and X11 libraries, graphics diagnostics, and Avahi. Use the selected Go's matching `wasm_exec.js`. Common tools always include FFmpeg (`ffmpeg-headless`), ImageMagick, Vorbis tools, Git LFS, standalone `android-tools`, Node.js, Wrangler, Butler, OpenSSH, rsync, and OpenSSL. No extra switches are needed. Python, NumPy, Pillow, Matplotlib, Blender, and Pyright are not included. Android SDK, NDK, JDK, and Gradle require the enabled Android shell. Engine pins and forks, asset content and processing, game recipes, signing, and deployment remain project-owned. Enable Blender bridge support separately with `mcp.blender`. Tailor supplies reusable tooling rather than retaining project copies by default.

Existing effective CGO policy does not change. Linux runtime hooks prepend component libraries on every Linux host. The NixOS guard and `TAILOR_NIXOS_DRIVERS=0` affect host-driver discovery only. Host drivers remain first when enabled. Host display/audio services, graphics drivers, and device permissions remain external prerequisites.

The Android shell requires x86_64-linux, JDK21, and Gradle8 >=8.13. It includes desktop dependencies for release tests, but no emulator, images, sources, or CMake. SDK platform-tools and build-tools take PATH priority, followed by `jdk.home/bin`. `JAVA_HOME` uses `jdk.home`. The shell excludes standalone `android-tools` and runs shared hooks once. The default shell does not evaluate or download the SDK, even when Android is enabled. Missing attributes or versions require a compatible project override.

New flake roots expose the optional Android shell. For an existing root, extend the per-system `devShells` attribute set manually:

```nix
// pkgs.lib.optionalAttrs
  (system == "x86_64-linux" && builtins.pathExists ./nix/shells/go-ebitengine-android.nix)
  {
    android = import ./nix/shells/go-ebitengine-android.nix { inherit pkgs; };
  }
```

Pass the same overridden `pkgs` to both loaders and the Android shell. For an existing `android` output, compare SDK versions and overrides before migration. Replace its shell body with the managed import, rather than adding another `android` attribute. Preserve required custom hooks last:

```nix
(import ./nix/shells/go-ebitengine-android.nix { inherit pkgs; }).overrideAttrs (old: {
  shellHook = old.shellHook + "\n" + projectHook;
})
```

Replace `projectHook` with the project's hook expression. Remove duplicate SDK, adb, Java, and shared hook declarations. Adopt the directory watches above. Tailor never grants direnv trust.

Invoke `tailor-ebitenmobile` only when you want a mobile build. It resolves the project's actual Ebitengine module, including local replacements. It builds the host tool in private temporary storage with read-only module flags, then forwards the original arguments and project flags. Binding forces CGO=1 even when Just exports CGO=0. Temporary files are removed after success, failure, or signals. The runner never installs `@latest` or changes your module declarations.

For iOS, `tailor-ebitenmobile bind -target ios ...` requires macOS and a separately installed, selected, licensed Xcode. Tailor supplies no iOS application. No actual iOS acceptance test is claimed. Real desktop cross-builds, browser, graphics, audio, controllers, signing, Android devices, and macOS/Windows execution require separate platform checks.

Alteration and shell activation do not run installers, SDK managers, signing, device commands, or cloud operations. Explicit Go and Gradle builds can fetch project dependencies.

### Shared Go policy

With Go enabled, a missing `.golangci.yml` receives the shared default as an ordinary first-fit swatch. Customise `.golangci.yml` directly. Normal alterations preserve an existing first-fit file. `always` and `--recut` replace eligible files with the shared default. `never` preserves the file. No ownership marker or `.tailor.yml` lint section is required.

All shared lint and format commands select `.golangci.yml` explicitly. Tailor does not migrate an alternate `.golangci.yaml` automatically. Back up any custom policy, then review and move it to `.golangci.yml` manually before using the commands.

The initial default uses Nyala's reviewed policy. It retains `G306` and three scoped gosec exclusions with their reason comments. It also retains the reviewed linter and formatter path exclusions. These security exceptions are shared default policy, not generated per-project decisions. Review their scope for your project.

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

Every generated Dependabot file contains GitHub Actions and Nix entries. Go true adds `gomod`; Go false omits it. The `gomod` entry groups all modules into one weekly pull request, so open Go pull requests do not conflict on the `vendorHash` line. For a missing file, an absent Go setting selects the Go-enabled variant for legacy compatibility.

Dependabot uses [whole-file ownership](https://github.com/wimpysworld/tailor/blob/main/docs/design/dependabot-ownership.md). The exact first line is:

```text
# Managed by Tailor: .github/dependabot.yml
```

The marker must end with LF or CRLF. It gives Tailor consent to replace the complete file. Back up a custom file before adding the marker because reconciliation removes custom schedules, groups, registries, comments, commit-message settings, and other custom fields. Keep the file unmarked if any custom field must remain.

Both `first-fit` and `always` reconcile an owned file, including with `--recut`. All active modes preserve an unmarked regular file byte-for-byte. A Dependabot entry that is absent from the effective config, or set to `never`, skips `.github/dependabot.yml` and `.github/dependabot.yaml` without inspection. Default merging can restore an omitted Dependabot entry as `first-fit` when the `.tailor.yml` entry uses `always`, or uses `first-fit` with `--recut`. Set the Dependabot entry to `never` for a durable opt-out.

For an owned file, explicit true or false selects the complete current variant. With an absent Go setting, Tailor retains a state from its finite set of current and historical canonical bodies. An unknown or customised owned body needs an explicit Boolean or marker removal. Tailor recognises LF and whole-body CRLF canonical content, but always writes LF output.

Active management reports a conflict for `.github/dependabot.yaml`, unsafe parents or destination types, unreadable input, and input or output above 1 MiB. `tailor baste` previews these results without creating files or directories.

Existing first-fit ordinary swatches stay unchanged after you enable Go. `tailor alter --recut` replaces all eligible first-fit ordinary swatches, not only Go files. `never` always preserves an ordinary swatch.

Set Go to false to remove only the owned managed fragments and stop ordinary Go swatch processing. Remove the setting to leave managed fragments untouched. In both cases, Tailor preserves existing ordinary Go swatches, even with `--recut`. Existing builder workflows still run on GitHub.

### Dependabot vendorHash fixes

A Go module update changes the vendor hash, so the Nix build in `build-go.yml` fails on every Dependabot Go pull request. `.github/workflows/tailor-vendor-hash.yml` fixes this. It does nothing in a project without `flake.nix`, a regular `nix/package.nix`, and exactly one literal `vendorHash = "sha256-...";` line.

The workflow runs on `pull_request`, never `pull_request_target`. It acts only on pull requests that `dependabot[bot]` opens from a `dependabot/go_modules/` branch in the same repository. A read-only job builds `.#default.goModules` with a fake hash and reads the true hash from the Nix error. A second job with `contents: write` replaces the exact old hash and pushes one commit to the Dependabot branch, without force. The commit message contains `[dependabot skip]`, so Dependabot can still rebase the pull request. The workflow uses only the built-in `GITHUB_TOKEN` and needs no secrets or GitHub App.

GitHub holds the workflow runs for a commit pushed with `GITHUB_TOKEN`. Before you merge, open the pull request and select "Approve workflows to run". Then wait for the checks to pass. Merge automation, such as `gh-bot-merge`, must not merge a Dependabot pull request before the approved runs pass. If you approve the pull request before the fix commit arrives, `dismiss_stale_reviews_on_push` dismisses that review, so approve after the fix.

Do not add the workflow's jobs to the ruleset's required status checks, because both jobs skip on most pull requests. The workflow skips a branch that a person pushed to. Use `just lint correct` there. To opt out, set the entry to `never`.

## MCP support

Enable a headless, isolated Playwright MCP browser:

```yaml
mcp:
  playwright: true
```

Playwright is independent of Pages. You can enable Playwright when `pages` is absent or `pages.enabled` is false. The MCP server launches and owns its browser. The optional `just pages` command only starts a separate Pages preview server.

A true declaration adds `nix/playwright.nix`, which supplies `playwright-mcp` with Chromium from the existing Nix packages. Tailor renders one file per client from its fixed server registry, and creates each file only when it is missing:

| Client | Starter file | Playwright entry |
|---|---|---|
| Claude | `.mcp.json` | `mcpServers.playwright` |
| Codex | `.codex/config.toml` | `mcp_servers.playwright` |
| OpenCode | `opencode.json` | `mcp.playwright` |
| Pi | `.pi/mcp.json` | `mcpServers.playwright` |

Each server has definitions for Claude, Codex, OpenCode, and Pi. Tailor combines selected definitions in lexical server order. The four embedded starters remain byte-parity references and manual-copy sources, not runtime composition sources. The current OpenCode starter format remains unchanged.

Tailor preserves existing client files and final symlinks. Read-only syntax inspection suggests only absent enabled server names, with provider-specific snippets. Existing names count as present, including disabled entries. Tailor does not merge, replace, enable, or validate existing entries at runtime. Unknown syntax produces verification guidance without a snippet. Review each suggested entry before manual adoption.

All starters run `playwright-mcp` with `--headless --isolated`. They do not use a manual stdio process, CDP endpoint, dynamic port, runtime download, or Playwright Just fragment. Your client applies its normal MCP tool approval controls.

The Pi starter alone passes a non-empty `HTTPS_PROXY` value to `--proxy-server`. An empty or unset value disables this mapping. Do not put proxy credentials in command output or documentation. Tailor does not claim that the Claude, Codex, or OpenCode starters use this proxy setting.

Set `mcp.playwright: false` to remove only an owned `nix/playwright.nix`. Package removal uses the existing Nix fragment lifecycle. Tailor preserves all client files and warns that their server entries can refer to a missing `playwright-mcp` executable. Remove or disable those entries manually. An absent setting does not inspect or change any of the five paths. Tailor does not support shared-file adoption.

A [validated future contract](https://github.com/wimpysworld/tailor/blob/main/docs/design/mcp-adoption.md) defines explicit entry adoption. The proposed adoption and release flags are not implemented, so current create-missing-only behaviour remains unchanged.

Tailor accepts `blender` and `playwright`, each with a Boolean value. Null sections, null values, duplicate or unknown keys, strings, numbers, lists, and nested values are errors. An empty `mcp: {}` mapping keeps the section but leaves both integrations undeclared.

New configs set `languages.go`, `languages.python`, `languages.rust`, `languages.shell`, `languages.javascript`, `pages.enabled`, `social.enabled`, `mcp.blender`, and `mcp.playwright` to false. Existing configs preserve an absent MCP section, an empty mapping, and explicit true or false values across default merging and later writes. Follow the [activation steps](Commands#activate-playwright-mcp) after you change the setting.

### Blender Agent Bridge

Set `mcp.blender: true` to add the package fragment, shared helper, owned patch, and missing shared client starters. Both integrations can be enabled together. Each client uses `blender-agent-bridge` with `blender-bridge --bridge-url http://127.0.0.1:8765`.

The latest stable upstream pin remains `0.5.6`, with its unchanged revision and archive hash. `nix/lib/blender.nix` applies `nix/patches/blender-agent-bridge-local-glb.patch` to one source for the bridge and extension ZIP. The patch adds `import_local_glb` and `capture_matched_views`. Tailor does not install Blender or the extension. Set `mcp.blender: false` to remove the owned fragment, helper, and patch. Retained client entries can then lack `blender-bridge`. An absent setting leaves all three destinations untouched. Existing clients, disabled entries, protected roots, and their final symlinks remain unchanged, including under `--recut` and `always`.

Pi uses native `type: "stdio"` and `enabled: true` for Blender. This form was checked with Pi 1.1.0 and the installed adapter's Pi 0.99+ translation. Older adapter versions need separate compatibility review. Tailor does not change existing Playwright fields or migrate client files.

New flake roots expose `packages.<system>.blender-agent-bridge-extension` automatically when the helper exists. For a preserved root, manually extend its per-system `packages` attribute set:

```nix
// pkgs.lib.optionalAttrs (builtins.pathExists ./nix/lib/blender.nix) {
  blender-agent-bridge-extension = (import ./nix/lib/blender.nix { inherit pkgs; }).extension;
}
```

Preserve existing outputs and pass the same overridden `pkgs` as both loaders. Review and add the helper and patch to Git. Build with `nix build .#blender-agent-bridge-extension`. Install the resulting ZIP separately in Blender 4.2 or later after approval. Start the loopback listener yourself. For `import_local_glb`, save the scene or explicitly set an import root for an unsaved blank scene. Keep the root blank otherwise. Imports require contained, static GLB files with embedded resources. Keep `BLENDER_BRIDGE_TOKEN` in a private client secret mechanism, never tracked files or command arguments. Without a token, reachable local processes can call the listener. Keep **Trust Agent Scripts** off unless explicitly approved. It grants filesystem, network, subprocess, and Python access. Use one active connection, and retain normal client approvals and sandbox restrictions.

Follow the [Blender activation steps](Commands#activate-blender-mcp). Fresh-client discovery, secret forwarding, loopback access, proxy inheritance, and extension compatibility require separate runtime acceptance.

## Social assets

Social assets are opt-in and follow Tailor's three-state capability lifecycle (`true`, `false`, or omitted):

```yaml
social:
  enabled: true
  theme: dark
  accent: "#1e66f5"
  background: "#1e1e2e"
  platforms: "Linux · macOS · Windows"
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

| `social.enabled` | Behaviour |
|---|---|
| `true` | Creates or replaces owned `nix/og.nix`, `just/og.just`, and `.github/workflows/tailor-social.yml`, and enables static SVG generation and README marker updates. |
| `false` | Removes only owned `nix/og.nix`, `just/og.just`, and `.github/workflows/tailor-social.yml`. Preserves `pages/og.png`, `pages/social/*.svg`, and `README.md`. |
| Omitted | Leaves all social files untouched. This applies when `social` is absent, empty (`social: {}`), or has no `enabled` key. |

Default merging never adds an absent `social` section and never sets an omitted `social.enabled` key. New configs include `social.enabled: false`.

### Inherited fields

Tailor inherits project identity instead of duplicating it in `.tailor.yml`:

- **Title**: inherited from the repository name.
- **Tagline**: inherited from `repository.description` with trailing emoji stripped.
- **Icon**: auto-detected from `pages/icon.svg`, or `pages/icon.png` as fallback (inside `pages.path`, default `pages`).
- **Footer URL**: resolved from `pages.cname`, then `repository.homepage`, then the GitHub repository URL.

Unknown keys under `social` (such as `title`, `tagline`, or `icon`) fail validation.

### Optional keys

| Key | Type and allowed values | Default |
|---|---|---|
| `social.theme` | `"dark"` or `"light"` | `"dark"` |
| `social.accent` | 6-digit hex colour with `#` prefix (for example, `"#1e66f5"`) | Empty (theme default) |
| `social.background` | 6-digit hex colour with `#` prefix (for example, `"#1e1e2e"`) | Empty (theme default) |
| `social.platforms` | String up to 120 characters, no control characters | Empty |
| `social.og.output` | Safe project-relative `.png` path | `"pages/og.png"` |
| `social.og.include_preview` | Boolean. When `true`, uses `social.og.image`, or `pages/demo-still.png`, or `social.og.terminal`. | `false` |
| `social.og.image` | Safe project-relative `.png`, `.webp`, `.jpg`, `.jpeg`, or `.avif` path | Empty |
| `social.og.terminal` | List of up to 8 strings, at most 80 characters each, no control characters | `[]` |
| `social.readme.header` | Boolean (`hero-dark.svg`, `hero-light.svg`) | `true` |
| `social.readme.preferred_links` | Up to 4 unique keys from `pages.links` (`link-<key>-dark.svg`, `link-<key>-light.svg`) | `[]` |
| `social.readme.community` | `"auto"`, `"none"`, `"discord"`, `"telegram"`, `"matrix"`, `"slack"`, `"irc"`, `"forum"`, or `"discussions"` | `"auto"` |
| `social.readme.packages` | Unique Haberdasher hosts from `apt`, `rpm`, `pkg`, `apk`, `flatpak`, `brew`, `scoop`, `nix` | `[]` |
| `social.readme.stats` | Boolean. Live 4-column project health strip (`Commits`, `Issues`, `Pull Requests`, `Established`) linking to `/pulse` (`stats-dark.svg`, `stats-light.svg`). | `true` |
| `social.readme.star_history.enabled` | Boolean. Live animated star history chart (`stars-dark.svg`, `stars-light.svg`) with a racing yellow star, apex burst, and rope-collapse animation, or a drifting-stars CTA card below `min_stars` or `min_days`. | `true` |
| `social.readme.star_history.min_stars` | Integer `>= 0` | `25` |
| `social.readme.star_history.min_days` | Integer `>= 0` | `30` |
| `social.readme.sponsors` | `"auto"`, `"true"`, or `"false"` (YAML Booleans `true` and `false` are also accepted) | `"auto"` |
| `social.readme.demo` | Boolean. Framed window-chrome demo SVG (`demo-dark.svg`, `demo-light.svg`) when `demo.webp` or `demo-still.png` is `<= 512 KiB`, or a plain `<img>` fallback if larger. | `true` |
| `social.readme.contributors` | Boolean. Live floating-balloon human-only contributors banner with inline avatars linking to `/graphs/contributors` (`contributors-dark.svg`, `contributors-light.svg`). | `true` |
| `social.readme.footer` | Boolean. Slim "Fitted by Tailor" footer banner (`footer-dark.svg`, `footer-light.svg`) linking to `https://tailor.wimpys.world`, always placed last at the bottom of `README.md`. | `true` |
| `social.live.branch` | Valid Git branch name for the orphan README SVG branch | `"social-assets"` |
| `social.live.schedule` | 5-field cron expression for `.github/workflows/tailor-social.yml` | `"0 4 * * *"` |

`social.readme.preferred_links` selects keys from `pages.links`. The 25 supported `pages.links` keys are `website`, `x`, `bluesky`, `mastodon`, `discord`, `matrix`, `irc`, `telegram`, `slack`, `linkedin`, `youtube`, `twitch`, `podcast`, `instagram`, `pixelfed`, `tiktok`, `peertube`, `steam`, `itchio`, `patreon`, `github_sponsors`, `kofi`, `forum`, `email`, and `feed`. `irc` sits immediately after `matrix`, takes a full HTTPS URL without credentials, renders with a generic terminal icon, and works with both `pages.links` and `social.readme.community: irc`. `telegram` sits immediately after `irc`, takes a full HTTPS URL without credentials, renders with the Telegram brand icon, and works with both `pages.links` and `social.readme.community: telegram`. See [Static Pages links](GitHub-Pages#static-pages-links) for full `pages.links` rules.

### Storage model

Social assets keep generated PNG artwork on `main` and all README SVGs on an orphan branch:

- **Open Graph image on the default branch (`main`)**: `pages/og.png` (default `social.og.output`), generated locally with `just og`. Oversized demo images (`> 512 KiB`) also stay on `main` and render as a relative plain `<img>` fallback (`pages/demo.webp` or `pages/demo-still.png`).
- **All README SVGs on the orphan branch (`social-assets` by default)**: all 10 SVG sets (`hero`, `link-*`, `community`, `stats`, `pkg-*`, `sponsors`, `demo`, `stars`, `contributors`, and `footer`). `.github/workflows/tailor-social.yml` runs `tailor social --static --live --output-dir ...` on `social.live.schedule`, `workflow_dispatch`, and pushes to `main` touching `.tailor.yml`, `pages/style.css`, `pages/icon.*`, `pages/demo.*`, or `.github/workflows/tailor-social.yml`, and pushes only to the orphan branch without touching protected `main`.
- **README links**: when a GitHub remote is configured, `tailor social --static --update-readme` links all 10 SVG sets to `https://raw.githubusercontent.com/<owner>/<repo>/<branch>/...` (default `social-assets`, or `--assets-sha` when passed). Relative `pages/social/*.svg` paths are used only for local repositories without a GitHub remote.
- **Star CTA fallback**: when a repository is below `star_history.min_stars` or `star_history.min_days`, `stars-dark.svg` and `stars-light.svg` render a themed "Star this repository" CTA card with drifting stars. Once the repository meets both thresholds, they switch to the animated star history chart with a racing yellow star, apex burst, and rope-collapse animation.
- **Human-only contributors banner**: `contributors-dark.svg` and `contributors-light.svg` embed inline avatars for human contributors only (bots excluded) in a floating-balloon banner with a thank-you message, linking to `/graphs/contributors`.

### Running `tailor social` and `just og`

Use `tailor social` to render dark and light SVG pairs in pure Go (with no browser dependency) and update declared README marker blocks:

```bash
tailor social --static --update-readme
tailor social --static --live --output-dir /tmp/social-assets
tailor social --dry-run
```

| Flag | Purpose |
|---|---|
| `--static` | Generate static social SVGs (default when `--live` is not set). |
| `--live` | Generate live social SVGs from GitHub and community APIs. Requires GitHub authentication and a GitHub git remote. |
| `--output-dir <dir>` | Override the SVG output directory (defaults to `<pages.path>/social`). |
| `--update-readme` | Update existing `<!-- tailor:social-*:start/end -->` marker blocks in `README.md`. |
| `--assets-sha <sha>` | Optional commit SHA (7 to 64 hex characters) to override branch-based `raw.githubusercontent.com/<owner>/<repo>/<branch>/...` URLs in `README.md`. |
| `--dry-run` | Preview planned files without writing. |

When `social.enabled: true`, `tailor alter` writes `just/og.just` and `nix/og.nix` (supported on `x86_64-linux`, `aarch64-linux`, and `aarch64-darwin`). Enter the Nix dev shell and run `just og` to render the local `1280 x 640` Open Graph PNG (with a `1120 x 520` safe zone, under `1 MB`).

`tailor-og` refuses to overwrite an existing output file so hand-crafted artwork stays safe. Pass `--force` to replace an existing file:

```bash
just og
just og --force
```

`pages/og.png` is generated project artwork and is excluded from the swatch registry.

### README marker blocks

Put standalone marker pairs on separate lines in `README.md` for each section that Tailor updates:

```markdown
<!-- tailor:social-header:start -->
<!-- tailor:social-header:end -->
```

Supported marker names are `header`, `links`, `community`, `stats`, `packages`, `sponsors`, `demo`, `stars`, `contributors`, and `footer`. Use `<!-- tailor:social-demo:start -->` and `<!-- tailor:social-demo:end -->` for the framed demo showcase in Quick start. Always place `<!-- tailor:social-footer:start -->` and `<!-- tailor:social-footer:end -->` as the very last block at the bottom of `README.md`, below `contributors`, linking to `https://tailor.wimpys.world`. Tailor replaces only the content between existing marker pairs, skips absent markers, and preserves all surrounding prose. Partial, duplicated, reversed, inline, or overlapping markers stop the update before writes.

### Existing `pages/index.html` sites

Tailor's static `pages/index.html` starter includes Open Graph and Twitter Card meta tags that reference `og.png`. Because `pages/index.html` uses `first-fit`, Tailor preserves existing sites. To adopt `og.png` on an existing site, add these tags inside `<head>` with your project values and published URL:

```html
<meta property="og:title" content="Project Name">
<meta property="og:description" content="Short project description">
<meta property="og:type" content="website">
<meta property="og:url" content="https://example.com/">
<meta property="og:image" content="https://example.com/og.png">
<meta property="og:image:width" content="1280">
<meta property="og:image:height" content="640">
<meta property="og:image:alt" content="Project Name - Short project description">
<meta name="twitter:card" content="summary_large_image">
```

### Open Graph measurement

`tailor measure` runs a read-only check on an existing Open Graph image at `social.og.output` (default `pages/og.png`). It verifies that the file is a regular, non-symlink PNG with dimensions `1280 x 640` or `1200 x 630` and a file size under `1 MB` (1,048,576 bytes).

A missing file produces no warning. Unsafe paths, symlinked files or parents, invalid PNG files, wrong dimensions, or files of `1 MB` or larger emit warnings.

## Licences

Licences are not swatches. Choose an identifier supported by the [GitHub licences API](https://docs.github.com/en/rest/licenses/licenses#get-a-license), or `none` to skip licence creation.

`fit` records the identifier without checking it. `baste` does not fetch the licence body, so a successful preview does not confirm licence availability.

When `LICENSE` is absent, `alter` fetches `GET /licenses/{id}` and writes the returned text verbatim. Fill in copyright names, years, and other placeholders manually. Tailor does not substitute licence tokens.

An existing regular `LICENSE` remains unchanged, even after you change `license:` or use `--recut`. Edit or replace that file yourself when you change licences.

If the licence fetch fails, check the identifier and API access. Earlier changes remain. Correct `.tailor.yml`, then rerun `tailor baste` and `tailor alter`.

## Default swatch set

Tailor embeds 37 ordinary default swatches. Fresh configurations with all languages disabled contain 25 active swatches. Managed loaders and fragments are a separate class and do not increase this count:

| Swatch | Mode |
|--------|------|
| `.github/ISSUE_TEMPLATE/bug_report.yml` | `always` |
| `.github/ISSUE_TEMPLATE/feature_request.yml` | `always` |
| `.github/pull_request_template.md` | `never` |
| `SECURITY.md` | `always` |
| `CODE_OF_CONDUCT.md` | `always` |
| `CONTRIBUTING.md` | `always` |
| `SUPPORT.md` | `always` |
| `.github/dependabot.yml` | `first-fit` |
| `.github/FUNDING.yml` | `first-fit` |
| `.github/ISSUE_TEMPLATE/config.yml` | `first-fit` |
| `justfile` | `first-fit` |
| `.shellcheckrc` | `first-fit` (only when `languages.shell: true`) |
| `.editorconfig` | `first-fit` (only when `languages.shell: true`) |
| `.oxlintrc.json` | `first-fit` (JavaScript enabled through either spelling) |
| `.prettierrc.json` | `first-fit` (JavaScript enabled through either spelling) |
| `.prettierignore` | `first-fit` (JavaScript enabled through either spelling) |
| `ruff.toml` | `first-fit` (only when `languages.python: true`) |
| `pyrightconfig.json` | `first-fit` (only when `languages.python: true`) |
| `.golangci.yml` | `first-fit` (only when `languages.go: true`) |
| `.goreleaser.yaml` | `first-fit` (only when `languages.go: true`) |
| `.github/workflows/build-go.yml` | `first-fit` (only when `languages.go: true`) |
| `.github/workflows/tailor-vendor-hash.yml` | `always` (only when `languages.go: true`) |
| `Dockerfile` | `first-fit` (only when `languages.go: true`) |
| `flake.nix` | `first-fit` |
| `.gitignore` | `first-fit` |
| `.envrc` | `first-fit` |
| `cubic.yaml` | `first-fit` |
| `.tailor.yml` | `always` |
| `.github/workflows/tailor-pages.yml` | `always` (only when Pages is enabled) |
| `pages/index.html` | `first-fit` (static starter only) |
| `pages/style.css` | `first-fit` (static starter only) |
| `pages/theme.js` | `first-fit` (static starter only) |
| `pages/icon.svg` | `first-fit` (static starter only) |
| `wiki/Home.md` | `first-fit` (only when `repository.has_wiki: true`) |
| `wiki/_Sidebar.md` | `first-fit` (only when `repository.has_wiki: true`) |
| `wiki/_Footer.md` | `first-fit` (only when `repository.has_wiki: true`) |
| `.github/workflows/tailor-wiki.yml` | `always` (only when `repository.has_wiki: true`) |

## Alteration modes

- **`always`** - Overwrites ordinary swatches when their embedded content differs from the file on disk. Local edits are not preserved.
- **`first-fit`** - Copies a missing file and preserves an existing file, unless `--recut` applies. Use this for files that you customise.
- **`never`** - Skips the file entirely. Use this to keep a swatch visible in the config without managing its destination.

Run `tailor baste --diff` to check whether existing ordinary `first-fit` swatches have drifted from newer Tailor templates. Review the unified diffs, then apply small updates by hand. For larger updates, run `tailor alter --recut` on a clean Git working tree and use `git checkout -p` to restore your local customisations from `HEAD`. See [previewing first-fit drift](Commands#previewing-first-fit-drift) for exclusions and `.envrc` redaction.

Shell policy starters are exceptions: Tailor preserves existing `.shellcheckrc` and `.editorconfig` files in every mode, including `--recut`.

`.gitignore` is an exception during ordinary swatch processing. Tailor preserves an existing regular file or final symlink byte-for-byte under `always`, `first-fit`, and `--recut`. It does not read or hash the file, or follow the symlink. If the configured root is missing, `always` and `first-fit` create it atomically without replacing a destination that appears during the write. A directory or special file stops the command before repository checks, authentication, or writes. `never` skips inspection and writing.

Enabled Hugo or Jekyll Pages uses a later additive exception. Tailor can replace a final `.gitignore` symlink without following its target, then appends the generated output rule. Existing regular-file text stays unchanged. If the same rule already exists before a later negation, Tailor does not move it, so review the pattern order manually.

### Future manual adoption

This section describes a future contract, not current Tailor behaviour. Future versions will update only adopted `base`, `go`, and `pages` sections. Existing unmarked roots will remain byte-for-byte unchanged and receive snippets for manual adoption.

Add exact marker pairs where Tailor can own rules:

```gitignore
# tailor:ignore:base:start
# Tailor base rules will go here.
# tailor:ignore:base:end

# Project-owned rules remain editable here.
!important.log
logs/
!logs/
!logs/keep.log
```

A later project rule can override an earlier managed rule. To re-include `logs/keep.log`, re-include its excluded `logs/` ancestor first. Tailor will preserve duplicate and historical project rules, so an old rule can keep a path ignored.

| Declaration | Adopted section action |
| --- | --- |
| `languages.go: true` | Replace the `go` body with only `*.test`. |
| `languages.go: false` | Empty the `go` body but keep its markers. |
| `languages.go` absent | Preserve the `go` body. |
| Enabled Hugo or Jekyll | Replace an adopted `pages` body. |
| Pages false, absent, static, unavailable, or skipped | Preserve the `pages` body. |

The `.gitignore` mode `never` will skip all inspection and writes. Active modes and `--recut` will not grant ownership. An omitted swatch entry will prevent missing-root creation but will not revoke existing marker consent. Default merging can restore an omitted entry, so use `never` for a durable opt-out.

Tailor will create sections in `base`, `go`, `pages` order only for a permitted missing root. It will not insert a missing section into an existing root. See the [approved design and recovery guide](https://github.com/wimpysworld/tailor/blob/main/docs/design/ignore-sections.md).

Config merging differs from ordinary file replacement. Protected `justfile`, `flake.nix`, and `.gitignore` roots, existing wiki pages, and static Pages starter files also have [recut exceptions](Commands#alter).

The [Pages workflow](GitHub-Pages#workflow) and [wiki workflow](GitHub-wiki#workflow) have their own compatibility and mode checks.

`repository.has_wiki: true` enables wiki management for public repositories. `tailor alter` enables a disabled wiki and imports a readable unadopted wiki automatically. Imports can replace same-path wiki files with private backups, independently of starter generation. A wiki without pages does not block other changes. See [wiki import and recovery](GitHub-wiki#import-the-existing-wiki).

## Default merging

Tailor merges missing defaults into `.tailor.yml` when its swatch entry uses `always`, or `first-fit` with `--recut`. `baste` previews the normal merge without writes.

The merge appends missing swatch entries and fills missing supported settings. It preserves existing swatch modes and explicit settings, including `false`, empty strings, and empty lists. Labels have a separate empty-list rule below.

| Config content | Merge behaviour |
|---|---|
| `repository` | Adds missing defaults except project-specific `description`, `homepage`, and `topics`. |
| `actions` | Adds missing defaults, subject to the [selected-actions policy](GitHub-Actions#policy-changes). |
| `code_scanning` | Restores an absent section with `state: configured` and fills missing fields. |
| `code_quality` | Restores an absent section with `state: not-configured` and fills missing fields. |
| `ruleset` | Restores an absent default section with `enforcement: active` and fills missing fields at each level. Explicit lists remain whole. |
| `labels` | Restores default labels when absent or empty. A non-empty list remains unchanged. |
| `pages` | Preserves an absent section and an absent `enabled` key. In an existing mapping, adds missing `generator` and `path`, but not `enabled` or personal `links`. |
| `social` | Preserves an absent section and an absent `enabled` key. In an existing mapping, fills missing defaults without setting `enabled`. |
| `languages` | Preserves absent and explicit settings. Does not add a missing section or `go` key. |
| `mcp` | Preserves an absent section, an empty mapping, and an absent or explicit `playwright` value. |
| `license`, `immutable_releases`, `variables` | Does not add defaults. |

Omitting a section can stop management only when its merge rule preserves absence. Set `.tailor.yml` to `never`, or omit its swatch entry, to disable all default merging. The merge never restores its own `.tailor.yml` entry.

[Retired-entry cleanup](Commands#retired-workflow-cleanup) and [security prerequisite normalisation](Repository-settings#repository-fields) still apply when default merging is disabled. Security normalisation can change explicit values and reports a warning.

## Config file

All state lives in `.tailor.yml`. Its fourteen sections are `license`, `repository`, `immutable_releases`, `actions`, `code_scanning`, `code_quality`, `ruleset`, `labels`, `variables`, `pages`, `social`, `languages`, `mcp`, and `swatches`.

Tailor opens `.tailor.yml` relative to the project root. The config must be a regular file no larger than 1 MiB.

This abbreviated example uses custom topics and two swatches, and omits the default labels.

```yaml
# Initially fitted by tailor on 2026-03-04
license: BlueOak-1.0.0

languages:
  go: false
  rust: false
  python: false
  shell: false
  javascript: false

mcp:
  playwright: false

repository:
  topics:
    - automation
    - developer-tools
    - golang
  has_wiki: false
  has_discussions: false
  allow_squash_merge: true
  delete_branch_on_merge: true
  allow_auto_merge: true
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

# Repository Actions variables are non-secret values.
# Tailor creates or updates only declared variables and leaves others unchanged.
# variables:
#   - name: DEPLOY_REGION
#     value: "eu-west-2"
#   - name: RELEASE_SUFFIX
#     value: ""

swatches:
  - path: SECURITY.md
    alteration: always

  - path: justfile
    alteration: first-fit
```

Each swatch entry has two fields:

| Field | Description |
|-------|-------------|
| `path` | Registered path from the default swatch set, relative to the project root. Not a custom destination mapping. |
| `alteration` | `always`, `first-fit`, or `never` |

Set `alteration: never` to stop tailor managing a file. The entry stays visible in `.tailor.yml` and prevents `alter --recut` from re-adding it.

Every swatch path must be unique, including entries with mode `never`. Tailor rejects unknown paths and duplicate entries before writes, after it removes retired entries.

## Configuration and destination errors

For malformed YAML or unsupported fields, correct the reported entry in `.tailor.yml`. Keep one entry per registered swatch path, then rerun `tailor baste`.

For ordinary swatches that Tailor manages, parent paths must be real directories, not symlinks. Destinations cannot be directories or other non-regular files. Tailor replaces a destination symlink without following it, even in `first-fit` mode. The protected ordinary `.gitignore` root is the exception described above.

If a destination is unsafe, move valuable content aside before you correct the path. Use `never` for a file that Tailor must leave alone. Pages and wiki files have additional checks in their setting references below.

## Setting references

| Section | Reference |
|---|---|
| `repository`, `immutable_releases`, `labels` | [Repository settings](Repository-settings) |
| `actions`, `variables` | [GitHub Actions](GitHub-Actions) |
| `code_scanning`, `code_quality` | [Code scanning and quality](Code-scanning-and-quality) |
| `ruleset` | [Ruleset](Ruleset) (also documents shorthand `role`, `app`, and `team` entries in [Bypass actors](Ruleset#bypass-actors)) |
| `pages` | [GitHub Pages](GitHub-Pages) |
| `social` | [Social assets](#social-assets) |
| `languages` | [Go support](#go-support) |
| `mcp` | [MCP support](#mcp-support) |
| Wiki files and `repository.has_wiki` | [GitHub wiki](GitHub-wiki) |

See [Commands](Commands) for licence flags, file checks, and the shipped [justfile recipes](Commands#justfile-recipes).
