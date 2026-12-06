package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alecthomas/kong"
	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/wimpysworld/tailor/internal/alter"
	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/docket"
	"github.com/wimpysworld/tailor/internal/gh"
	"github.com/wimpysworld/tailor/internal/measure"
	"github.com/wimpysworld/tailor/internal/model"
	"github.com/wimpysworld/tailor/internal/output"
	"github.com/wimpysworld/tailor/internal/swatch"
)

// version is set at release time by GoReleaser via -X main.version.
var version = "dev"

// CLI is the root command structure parsed by Kong.
type CLI struct {
	Version    kong.VersionFlag `help:"Show version."`
	Format     output.Format    `help:"Output format: auto for concise reports, plain for legacy rows." default:"auto" enum:"auto,plain"`
	Color      output.Color     `help:"Colour policy for capable terminals. Redirected output has no colour." default:"auto" enum:"auto,always,never"`
	Verbose    bool             `help:"Show every result and its details."`
	Quiet      bool             `help:"Print totals and essential attention or verification steps."`
	NoProgress bool             `help:"Disable live progress."`
	Fit        FitCmd           `cmd:"" help:"Create a new project with default configuration."`
	Alter      AlterCmd         `cmd:"" help:"Apply swatch templates to the current project."`
	Baste      BasteCmd         `cmd:"" help:"Preview what alter would do without making any changes."`
	Revert     RevertCmd        `cmd:"" help:"Restore GitHub repository settings captured before the last mutating alter."`
	Measure    MeasureCmd       `cmd:"" help:"Assess project health files and configuration alignment."`
	Docket     DocketCmd        `cmd:"" help:"Display GitHub authentication state and repository context."`
	Social     SocialCmd        `cmd:"" help:"Generate themed social SVG assets and update README markers."`
}

// FitCmd writes a default .tailor.yml in a new or existing project directory.
type FitCmd struct {
	Path        string  `arg:"" help:"Project directory to create."`
	License     string  `help:"Licence identifier." default:"BlueOak-1.0.0"`
	Description *string `help:"Repository description."`
	Import      bool    `help:"Import live GitHub repository settings into .tailor.yml."`

	stdout io.Writer
	stderr io.Writer
	output *output.Policy
}

// Run executes the fit command.
func (f *FitCmd) Run() (runErr error) {
	policy := f.output
	if policy == nil {
		policy = output.New(f.stdout, f.stderr, output.Auto)
	}
	progress := policy.StartProgress()
	defer progress.Stop()
	stageID, stageLabel := "repository", "Finding repository"
	observe := func(event output.StageEvent) {
		stageID, stageLabel = event.ID, event.Label
		progress.Observe(event)
	}
	defer func() {
		if runErr != nil {
			progress.Observe(output.StageEvent{ID: stageID, Label: stageLabel, Phase: "error", Err: runErr})
		}
	}()
	f.stderr = progress.WarningWriter(policy.Stderr())
	observe(output.StageEvent{ID: stageID, Label: stageLabel, Phase: "start"})
	// Resolve repository context first to verify a token for the metadata host.
	// A path that does not exist has no repository context.
	var repo gh.Repo
	var ok bool
	if f.Import {
		var err error
		repo, ok, err = gh.RepoContextAt(f.Path)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("--import requires a GitHub repository remote in %s", f.Path)
		}
	} else if info, statErr := os.Stat(f.Path); statErr == nil && info.IsDir() {
		var err error
		repo, ok, err = gh.RepoContextAt(f.Path)
		if err != nil {
			return err
		}
	}

	observe(output.StageEvent{ID: "repository", Label: "Repository found", Phase: "complete"})
	// Verify the token against the API before creating the project
	// directory, so an invalid token cannot leave a partial fit behind.
	observe(output.StageEvent{ID: "auth", Label: "Verifying GitHub authentication", Phase: "start"})
	client, _, err := gh.VerifyAuth(repo.Host)
	if err != nil {
		return err
	}
	observe(output.StageEvent{ID: "auth", Label: "GitHub authentication verified", Phase: "complete"})

	if !f.Import {
		if err := os.MkdirAll(f.Path, 0o755); err != nil {
			return err
		}
	}

	hasConfig, err := config.Exists(f.Path)
	if err != nil {
		return err
	}
	if hasConfig {
		return fmt.Errorf(".tailor.yml already exists at %s; edit it directly to change swatch configuration", f.Path)
	}

	cfg, err := config.DefaultConfig(f.License)
	if err != nil {
		return err
	}

	switch {
	case f.Import:
		observe(output.StageEvent{ID: "import", Label: "Importing GitHub settings", Phase: "start"})
		live, readWarnings, err := readLiveState(client, repo.Owner, repo.Name)
		if err != nil {
			return err
		}
		applyWarnings := config.ApplyLiveState(cfg, live, f.Description)
		observe(output.StageEvent{ID: "import", Label: "GitHub settings imported", Phase: "complete"})
		for _, warning := range append(readWarnings, applyWarnings...) {
			fmt.Fprintf(f.stderr, "warning: %s\n", warning)
		}
	case ok:
		live, err := gh.ReadRepoMetadata(client, repo.Owner, repo.Name)
		if err != nil {
			return err
		}
		config.MergeRepoMetadata(cfg, live, f.Description)
	default:
		if f.Description != nil {
			if cfg.Repository == nil {
				cfg.Repository = &model.RepositorySettings{}
			}
			cfg.Repository.Description = f.Description
		}
		config.ApplyRepoDefaults(cfg, projectName(f.Path), "")
	}

	today := time.Now().Format("2006-01-02")
	observe(output.StageEvent{ID: "write", Label: "Creating configuration", Phase: "start"})
	if err := config.Write(f.Path, cfg, today, "Initially fitted"); err != nil {
		return err
	}

	observe(output.StageEvent{ID: "write", Label: "Configuration created", Phase: "complete"})
	progress.Stop()
	doc := output.Document{Command: "fit", Context: f.Path, Items: []output.Item{{Domain: "Configuration", Outcome: output.Created, Action: "create", Name: ".tailor.yml", Provenance: filepath.Join(f.Path, ".tailor.yml")}}, Guidance: []output.Guidance{{Order: 1, Text: "Review `.tailor.yml` in the project directory, then run `tailor baste`. Apply with `tailor alter` only after approval."}}}
	policy.Print(doc, fmt.Sprintf("Fitted %s with .tailor.yml\n", f.Path))
	return nil
}

// projectName derives the fallback description from the target directory name.
func projectName(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Base(abs)
	}
	return filepath.Base(path)
}

func readLiveState(client *api.RESTClient, owner, name string) (config.LiveState, []string, error) {
	var live config.LiveState
	var warnings []string

	repoSettings, repoWarnings, err := gh.ReadRepoSettings(client, owner, name)
	if err != nil {
		return config.LiveState{}, nil, err
	}
	live.Repository = repoSettings
	for _, w := range repoWarnings {
		warnings = append(warnings, w.Error())
	}

	if immutable, err := gh.ReadImmutableReleases(client, owner, name); err != nil {
		if err := collectImportError(err, &warnings); err != nil {
			return config.LiveState{}, nil, err
		}
	} else if immutable != nil && immutable.Enabled != nil {
		live.ImmutableReleases = &model.ImmutableReleasesSettings{Enabled: immutable.Enabled}
	}

	actions, actionsWarnings, err := gh.ReadActionsPolicy(client, owner, name, true)
	if err != nil {
		return config.LiveState{}, nil, err
	}
	for _, w := range actionsWarnings {
		warnings = append(warnings, w.Error())
		var scopeErr *gh.ErrInsufficientScope
		if errors.As(w, &scopeErr) && scopeErr.Operation.Kind == gh.OpFetchSelectedActionsPermissions {
			actions.AllowedActions = nil
			actions.GitHubOwnedAllowed = nil
			actions.VerifiedAllowed = nil
			actions.PatternsAllowed = nil
		}
	}

	retention, retentionWarnings, err := gh.ReadActionsRetention(client, owner, name)
	if err != nil {
		return config.LiveState{}, nil, err
	}
	for _, w := range retentionWarnings {
		warnings = append(warnings, w.Error())
	}
	if retention != nil {
		actions.ArtifactAndLogRetention = &model.ArtifactAndLogRetentionSettings{Days: retention.Days}
	}

	approval, approvalWarnings, err := gh.ReadForkPRContributorApproval(client, owner, name)
	if err != nil {
		return config.LiveState{}, nil, err
	}
	for _, w := range approvalWarnings {
		warnings = append(warnings, w.Error())
	}
	if approval != nil {
		actions.ForkPRContributorApproval = &model.ForkPRContributorApprovalSettings{ApprovalPolicy: approval.ApprovalPolicy}
	}
	live.Actions = actions

	if codeScanning, err := gh.ReadCodeScanningSetup(client, owner, name); err != nil {
		if err := collectImportError(err, &warnings); err != nil {
			return config.LiveState{}, nil, err
		}
	} else {
		live.CodeScanning = codeScanning
	}

	if codeQuality, err := gh.ReadCodeQualitySetup(client, owner, name); err != nil {
		if err := collectImportError(err, &warnings); err != nil {
			return config.LiveState{}, nil, err
		}
	} else {
		live.CodeQuality = codeQuality
	}

	if ruleset, _, err := gh.ReadTailorRuleset(client, owner, name); err != nil {
		if err := collectImportError(err, &warnings); err != nil {
			return config.LiveState{}, nil, err
		}
	} else if ruleset == nil {
		warnings = append(warnings, "ruleset: no Tailor ruleset found, omitted")
	} else {
		live.Ruleset = ruleset
	}

	if labels, err := gh.ReadLabels(client, owner, name); err != nil {
		if err := collectImportError(err, &warnings); err != nil {
			return config.LiveState{}, nil, err
		}
	} else {
		live.Labels = labels
	}

	if variables, err := gh.ReadVariables(client, owner, name); err != nil {
		if err := collectImportError(err, &warnings); err != nil {
			return config.LiveState{}, nil, err
		}
	} else {
		live.Variables = variables
	}

	return live, warnings, nil
}

func collectImportError(err error, warnings *[]string) error {
	var scopeErr *gh.ErrInsufficientScope
	var setupErr *gh.ErrSetupSkipped
	if errors.As(err, &scopeErr) || errors.As(err, &setupErr) {
		*warnings = append(*warnings, err.Error())
		return nil
	}
	return err
}

// AlterCmd applies configured swatches and GitHub settings to the current project.
type AlterCmd struct {
	Recut     bool     `help:"Overwrite existing first-fit swatches and merge missing .tailor.yml defaults (never swatches and the licence stay untouched)." name:"recut"`
	AdoptWiki bool     `help:"No longer required: alter imports an existing wiki automatically. Accepted for compatibility and has no effect."`
	LocalOnly bool     `help:"Refresh only explicitly selected existing owned files without authentication or network access."`
	Path      []string `help:"Existing owned destination to refresh (repeatable; requires --local-only)."`
	Directory string   `help:"Project directory (requires --local-only)."`
	stdout    io.Writer
	stderr    io.Writer
	output    *output.Policy
}

// Run executes the alter command.
func (a *AlterCmd) Run() error {
	if a.LocalOnly {
		if a.AdoptWiki {
			return fmt.Errorf("--adopt-wiki cannot be used with --local-only")
		}
		if a.Recut {
			return fmt.Errorf("local-only alteration does not support --recut")
		}
		return a.runLocal()
	}
	if len(a.Path) != 0 || a.Directory != "" {
		return fmt.Errorf("--path and --directory require --local-only")
	}
	mode := alter.Apply
	if a.Recut {
		mode = alter.Recut
	}
	policy := a.output
	if policy == nil {
		policy = output.New(a.stdout, a.stderr, output.Auto)
	}
	return runAlterWithOptions(mode, policy, a.stdout, a.stderr, alter.Options{AdoptWiki: a.AdoptWiki})
}

// BasteCmd previews what alter would do without making any changes.
type BasteCmd struct {
	Diff         bool `help:"Preview unified diffs for differing ordinary first-fit swatches."`
	IncludeEnvrc bool `name:"include-envrc" help:"Include .envrc lines in baste --diff output."`

	quiet  bool
	stdout io.Writer
	stderr io.Writer
	output *output.Policy
}

// Run executes the baste command.
func (b *BasteCmd) Run() error {
	if b.IncludeEnvrc && !b.Diff {
		return fmt.Errorf("--include-envrc requires --diff")
	}
	if b.Diff && b.quiet {
		return fmt.Errorf("--diff cannot be combined with --quiet")
	}
	return runAlterWithOptions(alter.DryRun, b.output, b.stdout, b.stderr, alter.Options{
		Diff:         b.Diff,
		IncludeEnvrc: b.IncludeEnvrc,
	})
}

// RevertCmd restores GitHub repository settings captured before the last mutating alter.
type RevertCmd struct {
	DryRun bool `help:"Preview what revert would restore without making any changes."`

	stdout io.Writer
	stderr io.Writer
	output *output.Policy
}

// Help returns extended CLI help for tailor revert.
func (RevertCmd) Help() string {
	return `Reads the single private snapshot in Git metadata at <gitDir>/tailor/api-snapshots/latest.json. Tailor retains only the last mutating alter, and revert keeps the snapshot intact so you can run it again.

Restoration is best-effort. Revert skips unavailable, insufficient-scope, owner-enforced, or in-progress endpoints, preserves newly created labels and variables, and disables a newly created Tailor ruleset instead of deleting it. Disabling immutable releases does not unlock already-published releases. Revert does not change local files, .tailor.yml, GitHub Wiki content, or GitHub Pages deployment state and content, though it still restores a captured repository homepage.`
}

// Run executes the revert command.
func (r *RevertCmd) Run() (runErr error) {
	policy := r.output
	if policy == nil {
		policy = output.New(r.stdout, r.stderr, output.Auto)
	}
	stderr := policy.Stderr()
	progress := policy.StartProgress()
	defer progress.Stop()
	stageID, stageLabel, stagePhase := "preflight", "Preparing command", "start"
	observe := func(event output.StageEvent) {
		stageID, stageLabel, stagePhase = event.ID, event.Label, event.Phase
		progress.Observe(event)
	}
	defer func() {
		if runErr != nil && stagePhase != "error" {
			progress.Observe(output.StageEvent{ID: stageID, Label: stageLabel, Phase: "error", Err: runErr})
		}
	}()
	observe(output.StageEvent{ID: stageID, Label: stageLabel, Phase: "start"})

	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}

	repo, _, err := gh.RepoContextAt(dir)
	if err != nil {
		return err
	}
	if err := gh.CheckAuth(repo.Host); err != nil {
		return err
	}

	mode := alter.Apply
	if r.DryRun {
		mode = alter.DryRun
	}
	observe(output.StageEvent{ID: "preflight", Label: "Command prepared", Phase: "complete"})
	stderr = progress.WarningWriter(stderr)
	report, err := alter.Revert(dir, mode, nil, stderr, alter.Options{Observer: observe})
	progress.Stop()
	if err == nil || len(report.Document.Items) > 0 || len(report.Document.Notices) > 0 {
		policy.Print(report.Document, report.Plain)
	}
	return err
}

// runAlter uses plain output for callers without a command output policy.
func runAlter(mode alter.ApplyMode, stdout, stderr io.Writer) error {
	return runAlterWithPolicy(mode, output.New(stdout, stderr, output.Plain), stdout, stderr)
}

func runAlterWithPolicy(mode alter.ApplyMode, policy *output.Policy, stdout, stderr io.Writer) error {
	return runAlterWithOptions(mode, policy, stdout, stderr, alter.Options{})
}

func runAlterWithOptions(mode alter.ApplyMode, policy *output.Policy, stdout, stderr io.Writer, options alter.Options) (runErr error) {
	if policy == nil {
		policy = output.New(stdout, stderr, output.Auto)
	}
	stderr = policy.Stderr()
	progress := policy.StartProgress()
	defer progress.Stop()
	stageID, stageLabel, stagePhase := "preflight", "Preparing command", "start"
	observe := func(event output.StageEvent) {
		stageID, stageLabel, stagePhase = event.ID, event.Label, event.Phase
		progress.Observe(event)
	}
	defer func() {
		if runErr != nil && stagePhase != "error" {
			progress.Observe(output.StageEvent{ID: stageID, Label: stageLabel, Phase: "error", Err: runErr})
		}
	}()
	observe(output.StageEvent{ID: stageID, Label: stageLabel, Phase: "start"})

	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}

	// Check auth for the host of the detected repository so writes cannot
	// go through a token for a different authenticated host.
	repo, _, err := gh.RepoContextAt(dir)
	if err != nil {
		return err
	}
	if err := gh.CheckAuth(repo.Host); err != nil {
		return err
	}

	cfg, err := config.Load(dir)
	if err != nil {
		return fmt.Errorf(".tailor.yml is missing or malformed: %w. Run 'tailor fit <path>' to create a valid configuration, or edit .tailor.yml directly to correct it", err)
	}

	observe(output.StageEvent{ID: "preflight", Label: "Command prepared", Phase: "complete"})
	stderr = progress.WarningWriter(stderr)
	options.Observer = observe
	report, err := alter.Execute(cfg, dir, mode, nil, stderr, options)
	progress.Stop()
	policy.Print(report.Document, report.Plain)
	if report.Diff != "" {
		out := policy.Stdout()
		fmt.Fprint(out, "\n"+report.Diff)
		if !strings.HasSuffix(report.Diff, "\n") {
			fmt.Fprintln(out)
		}
	}
	return err
}

// MeasureCmd checks community health files and, when a config is present,
// compares it against the built-in default swatch set.
type MeasureCmd struct {
	stdout io.Writer
	stderr io.Writer
	output *output.Policy
}

// Run executes the measure command.
func (m *MeasureCmd) Run() (runErr error) {
	policy := m.output
	if policy == nil {
		policy = output.New(m.stdout, m.stderr, output.Auto)
	}
	progress := policy.StartProgress()
	defer progress.Stop()
	defer func() {
		if runErr != nil {
			progress.Observe(output.StageEvent{ID: "measure", Label: "Measuring local files", Phase: "error", Err: runErr})
		}
	}()
	progress.Observe(output.StageEvent{ID: "measure", Label: "Measuring local files", Phase: "start"})
	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}

	health := measure.CheckHealth(dir)

	hasConfig, err := config.Exists(dir)
	if err != nil {
		return err
	}
	var diff []measure.DiffResult
	if hasConfig {
		cfg, err := config.Load(dir)
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}
		diff = measure.CheckConfigDiff(cfg, swatch.All())
		for _, starter := range []struct {
			enabled bool
			names   []string
			inspect func(string, string) (alter.ShellPolicy, error)
		}{
			{cfg.ShellEnabled(), []string{".shellcheckrc", ".editorconfig"}, alter.InspectShellPolicy},
			{cfg.JavaScriptEnabled(), []string{".oxlintrc.json", ".prettierrc.json", ".prettierignore"}, func(dir, name string) (alter.ShellPolicy, error) {
				policy, err := alter.InspectJavaScriptPolicy(dir, name)
				return alter.ShellPolicy(policy), err
			}},
		} {
			if !starter.enabled {
				continue
			}
			for _, name := range starter.names {
				skipped := false
				for _, entry := range cfg.Swatches {
					if entry.Path == name && entry.Alteration == swatch.Never {
						skipped = true
					}
				}
				if skipped {
					continue
				}
				policy, err := starter.inspect(dir, name)
				if err != nil {
					policy.AdoptionRequired = true
					policy.Reason = err.Error()
				}
				status := measure.Missing
				if policy.Present || policy.Reason != "" {
					status = measure.Present
					filtered := diff[:0]
					for _, finding := range diff {
						if finding.Path != name || finding.Category != measure.NotConfigured {
							filtered = append(filtered, finding)
						}
					}
					diff = filtered
				}
				if policy.AdoptionRequired {
					status = measure.Warning
				}
				health = append(health, measure.HealthResult{Path: name, Status: status, Detail: policy.Reason})
			}
		}
		if cfg.PythonEnabled() {
			for _, name := range []string{"ruff.toml", "pyrightconfig.json"} {
				skipped := false
				for _, entry := range cfg.Swatches {
					if entry.Path == name && entry.Alteration == swatch.Never {
						skipped = true
					}
				}
				if skipped {
					continue
				}
				pythonPolicy, err := alter.InspectPythonPolicy(dir, name)
				if err != nil {
					health = append(health, measure.HealthResult{Path: name, Status: measure.Warning, Detail: err.Error()})
					continue
				}
				if pythonPolicy.Reason != "" {
					filtered := diff[:0]
					for _, finding := range diff {
						if finding.Path != name || finding.Category != measure.NotConfigured {
							filtered = append(filtered, finding)
						}
					}
					diff = filtered
				}
				status := measure.Present
				if pythonPolicy.AdoptionRequired {
					status = measure.Warning
				}
				info, err := os.Lstat(filepath.Join(dir, name))
				switch {
				case os.IsNotExist(err):
					if pythonPolicy.Reason == "" {
						status = measure.Missing
					}
				case err != nil:
					status = measure.Warning
					pythonPolicy.Reason = fmt.Sprintf("cannot inspect Python policy %q: %v; check file permissions", name, err)
				case !info.Mode().IsRegular():
					status = measure.Warning
					pythonPolicy.Reason = fmt.Sprintf("unsafe Python policy %q; replace it with a regular file, not a directory or symlink", name)
				}
				health = append(health, measure.HealthResult{Path: name, Status: status, Detail: pythonPolicy.Reason})
			}
		}
		if cfg.SocialEnabled() || cfg.PagesEnabled() {
			if root, rootErr := os.OpenRoot(dir); rootErr == nil {
				health = append(health, measure.CheckSocialOG(root, cfg.EffectiveSocialOGOutput())...)
				_ = root.Close()
			}
		}
	}

	health = measure.SortHealthResults(health)
	progress.Observe(output.StageEvent{ID: "measure", Label: "Local files measured", Phase: "complete"})
	progress.Stop()
	doc := measureDocument(filepath.Base(dir), health, diff, hasConfig)
	policy.Print(doc, measure.FormatOutput(health, diff, hasConfig))
	return nil
}

func measureDocument(context string, health []measure.HealthResult, diff []measure.DiffResult, hasConfig bool) output.Document {
	doc := output.Document{Command: "measure", Context: context}
	for _, result := range health {
		outcome := output.Unchanged
		if result.Status != measure.Present {
			outcome = output.Attention
		}
		doc.Items = append(doc.Items, output.Item{Domain: "Files", Category: "Community health", Outcome: outcome, Action: string(result.Status), Name: result.Path, Reason: result.Detail, Provenance: result.Path})
	}
	for _, result := range diff {
		doc.Items = append(doc.Items, output.Item{Domain: "Configuration", Category: "Swatches", Outcome: output.Attention, Action: string(result.Category), Name: result.Path, Reason: result.Detail, Provenance: result.Path})
	}
	if !hasConfig {
		doc.Notices = append(doc.Notices, output.Notice{Level: "notice", Text: "No .tailor.yml found."})
		doc.Guidance = append(doc.Guidance, output.Guidance{Order: 1, Text: "Run `tailor fit <path>` to initialise."})
	}
	doc.Summary = output.Count(doc.Items)
	return doc
}

// DocketCmd displays GitHub authentication state and repository context.
type DocketCmd struct {
	client *api.RESTClient
	stdout io.Writer
	stderr io.Writer
	output *output.Policy
}

// Run executes the docket command.
func (d *DocketCmd) Run() (runErr error) {
	policy := d.output
	if policy == nil {
		policy = output.New(d.stdout, d.stderr, output.Auto)
	}
	progress := policy.StartProgress()
	defer progress.Stop()
	defer func() {
		if runErr != nil {
			progress.Observe(output.StageEvent{ID: "identity", Label: "Verifying GitHub identity", Phase: "error", Err: runErr})
		}
	}()
	progress.Observe(output.StageEvent{ID: "identity", Label: "Verifying GitHub identity", Phase: "start"})
	result, err := docket.Run(d.client)
	if err != nil {
		return err
	}
	progress.Observe(output.StageEvent{ID: "identity", Label: "GitHub identity checked", Phase: "complete"})
	progress.Stop()
	context := result.Repository
	if context == "(none)" {
		context = ""
	}
	doc := output.Document{Command: "docket", Context: context, Items: []output.Item{
		{Domain: "Identity", Outcome: output.Unchanged, Name: "User", After: result.User},
		{Domain: "Identity", Outcome: output.Unchanged, Name: "Repository", After: result.Repository},
		{Domain: "Identity", Outcome: output.Unchanged, Name: "Authentication", After: result.Auth},
	}}
	policy.Print(doc, docket.FormatOutput(result))
	return nil
}

// exitStatus carries an exit code through a panic raised by Kong's Exit
// function, so run can unwind mid-parse (help, version, usage errors) and
// return the code instead of terminating the process.
type exitStatus int

// run parses args with Kong, executes the selected command, and returns the
// process exit code. Help, usage, and error output go to the given writers.
func run(args []string, stdout, stderr io.Writer) (code int) {
	defer func() {
		if r := recover(); r != nil {
			status, ok := r.(exitStatus)
			if !ok {
				panic(r)
			}
			code = int(status)
		}
	}()

	var cli CLI
	parser, err := kong.New(&cli,
		kong.Name("tailor"),
		kong.Description("Bespoke project templates for GitHub repositories."),
		kong.UsageOnError(),
		kong.Vars{"version": version},
		kong.Writers(stdout, stderr),
		kong.Exit(func(c int) { panic(exitStatus(c)) }),
	)
	if err != nil {
		// A construction error is a programming error in the CLI grammar,
		// matching kong.Parse behaviour.
		panic(err)
	}

	ctx, err := parser.Parse(args)
	parser.FatalIfErrorf(err)

	policy := output.New(stdout, stderr, cli.Format, output.WithColor(cli.Color), output.WithVerbose(cli.Verbose), output.WithQuiet(cli.Quiet), output.WithNoProgress(cli.NoProgress))
	cli.Fit.stdout = stdout
	cli.Fit.stderr = stderr
	cli.Fit.output = policy
	cli.Alter.stdout = stdout
	cli.Alter.stderr = stderr
	cli.Alter.output = policy
	cli.Baste.quiet = cli.Quiet
	cli.Baste.stdout = stdout
	cli.Baste.stderr = stderr
	cli.Baste.output = policy
	cli.Revert.stdout = stdout
	cli.Revert.stderr = stderr
	cli.Revert.output = policy
	cli.Measure.stdout = stdout
	cli.Measure.stderr = stderr
	cli.Measure.output = policy
	cli.Docket.stdout = stdout
	cli.Docket.stderr = stderr
	cli.Docket.output = policy
	cli.Social.stdout = stdout
	cli.Social.stderr = stderr
	cli.Social.output = policy

	err = ctx.Run()
	ctx.FatalIfErrorf(err)
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
