package alter

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/swatch"
)

// SwatchCategory classifies the outcome of processing a single swatch entry.
type SwatchCategory string

const (
	// WouldUpdateConfig marks a config rewrite, not replacement with the embedded swatch.
	WouldUpdateConfig SwatchCategory = "would update"
	// WouldCopy marks creation of an absent destination.
	WouldCopy SwatchCategory = "would copy"
	// WouldOverwrite marks replacement of existing file content.
	WouldOverwrite SwatchCategory = "would overwrite"
	// WouldRemove marks removal of a managed or retired workflow.
	WouldRemove SwatchCategory = "would remove"
	// NoChange marks content that already matches.
	NoChange SwatchCategory = "no change"
	// Skipped marks a file that Tailor preserves under its alteration rules.
	Skipped SwatchCategory = "skipped"
	// ManagedConflict marks a managed destination that needs manual resolution.
	ManagedConflict SwatchCategory = "conflict"
)

// SwatchReason explains why a swatch was skipped.
type SwatchReason string

const (
	// SkipFirstFitExists preserves an existing first-fit destination.
	SkipFirstFitExists SwatchReason = "first-fit, exists"
	// SkipModeNever preserves a destination excluded from alterations.
	SkipModeNever SwatchReason = "mode never"
	// SkipManagedRootExists preserves a root that needs manual loader adoption.
	SkipManagedRootExists SwatchReason = "existing root preserved"
	// SkipManagedSharedExists preserves shared settings that Tailor does not own.
	SkipManagedSharedExists SwatchReason = "existing shared settings preserved"
	// ManagedNotOwned identifies an unmarked managed destination.
	ManagedNotOwned SwatchReason = "not owned by Tailor"
)

// SwatchResult records the path and categorised outcome for one swatch entry.
type SwatchResult struct {
	Path     string
	Category SwatchCategory
	Reason   SwatchReason
}

const (
	configPath         = config.ConfigSwatchPath
	ignoreRootPath     = ".gitignore"
	envrcPath          = ".envrc"
	envrcOmitMessage   = "local direnv file differs from Tailor template (use --include-envrc to print lines)"
	envrcReviewWarning = "warning: review .envrc before sharing output or running direnv allow"
)

// processSwatches previews or writes active ordinary swatches after token substitution.
// Config, managed, Pages and wiki files use separate processors.
func processSwatches(cfg *config.Config, dir string, mode ApplyMode, tokens *TokenContext, excluded map[string]struct{}) ([]SwatchResult, error) {
	results, _, err := processSwatchesWithDiff(cfg, dir, mode, tokens, excluded, Options{})
	return results, err
}

func processSwatchesWithDiff(cfg *config.Config, dir string, mode ApplyMode, tokens *TokenContext, excluded map[string]struct{}, options Options) ([]SwatchResult, []diffEntry, error) {
	if tokens == nil {
		tokens = &TokenContext{}
	}
	collectDiff := mode == DryRun && options.Diff
	contents := tokens.rendered
	diffSkipped := tokens.diffSkipped
	if contents == nil {
		prepared, err := prepareGoSwatches(cfg, dir, mode, tokens.DefaultBranch, collectDiff)
		if err != nil {
			return nil, nil, err
		}
		contents = prepared.contents
		diffSkipped = prepared.diffSkipped
	}
	javaScriptPolicies := make(map[string]JavaScriptPolicy)
	for _, entry := range cfg.Swatches {
		if cfg.SwatchActive(entry.Path) && entry.Alteration != swatch.Never {
			policy, err := InspectJavaScriptPolicy(dir, entry.Path)
			if err != nil {
				return nil, nil, err
			}
			javaScriptPolicies[entry.Path] = policy
		}
	}
	results := make([]SwatchResult, 0, len(cfg.Swatches))
	var diffs []diffEntry
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("opening project root %q: %w", dir, err)
	}
	defer root.Close()

	for _, entry := range cfg.Swatches {
		if !cfg.SwatchActive(entry.Path) {
			continue
		}
		if _, skip := excluded[entry.Path]; skip {
			continue
		}
		if entry.Path == dependabotPath {
			continue
		}
		if entry.Path == configPath || entry.Path == swatch.PagesDestination || swatch.IsWiki(entry.Path) || swatch.IsPagesStarter(entry.Path) {
			continue
		}

		if policy := javaScriptPolicies[entry.Path]; policy.Reason != "" {
			results = append(results, SwatchResult{Path: entry.Path, Category: Skipped, Reason: SwatchReason(policy.Reason)})
			continue
		}

		if entry.Alteration != swatch.Never {
			reason, err := PythonPolicyReason(dir, entry.Path)
			if err != nil {
				return nil, nil, err
			}
			if reason != "" {
				results = append(results, SwatchResult{Path: entry.Path, Category: Skipped, Reason: SwatchReason(reason)})
				continue
			}
		}

		content, rendered := contents[entry.Path]
		if !rendered {
			content, err = swatch.Content(entry.Path)
			if err != nil {
				return nil, nil, fmt.Errorf("reading swatch %q: %w", entry.Path, err)
			}
		}

		content = tokens.Substitute(content, entry.Path)

		result, err := processSwatch(root, entry, content, mode)
		if err != nil {
			return nil, nil, err
		}
		results = append(results, result)

		if collectDiff && result.Category == Skipped && result.Reason == SkipFirstFitExists {
			if diff, ok := collectFirstFitDiff(root, entry.Path, content, diffSkipped, options.IncludeEnvrc); ok {
				diffs = append(diffs, diff)
			}
		}
	}

	return results, diffs, nil
}

func collectFirstFitDiff(root *os.Root, filePath string, templateBytes []byte, diffSkipped map[string]string, includeEnvrc bool) (diffEntry, bool) {
	if reason, skipped := diffSkipped[filePath]; skipped {
		return diffEntry{path: filePath, text: formatDiffSkippedLine(filePath, reason)}, true
	}
	if filePath == envrcPath && !includeEnvrc {
		localBytes, cause := readManagedInspectionFromRoot(root, filePath)
		if cause != "" {
			return diffEntry{path: filePath, text: formatDiffSkippedLine(filePath, mapManagedInspectionSkipReason(cause))}, true
		}
		if bytes.Equal(localBytes, templateBytes) {
			return diffEntry{}, false
		}
		return diffEntry{path: filePath, text: formatDiffOmittedLine(filePath, envrcOmitMessage)}, true
	}
	diffText, skipReason := diffFileFromRoot(root, filePath, templateBytes)
	if skipReason != "" {
		return diffEntry{path: filePath, text: formatDiffSkippedLine(filePath, skipReason)}, true
	}
	if diffText == "" {
		return diffEntry{}, false
	}
	if filePath == envrcPath {
		diffText += sanitizeDiffLine(envrcReviewWarning) + "\n"
	}
	return diffEntry{path: filePath, text: diffText}, true
}

// processSwatch previews or writes a swatch whose content the caller has already rendered.
func processSwatch(root *os.Root, entry config.SwatchEntry, content []byte, mode ApplyMode, testHooks ...managedApplyHooks) (SwatchResult, error) {
	// Never mode skips unconditionally, regardless of apply mode or file existence.
	if entry.Alteration == swatch.Never {
		return SwatchResult{Path: entry.Path, Category: Skipped, Reason: SkipModeNever}, nil
	}

	if entry.Path == ".shellcheckrc" || entry.Path == ".editorconfig" {
		return processShellStarter(root, entry, content, mode)
	}

	if entry.Path == ignoreRootPath {
		var hooks managedApplyHooks
		if len(testHooks) != 0 {
			hooks = testHooks[0]
		}
		return processIgnoreRoot(root, entry, content, mode, hooks)
	}

	if err := checkParents(root, entry.Path, "swatch parent"); err != nil {
		return SwatchResult{}, err
	}

	exists, err := prepareSwatchDestination(root, entry.Path, mode.ShouldWrite())
	if err != nil {
		return SwatchResult{}, fmt.Errorf("checking swatch %q: %w", entry.Path, err)
	}

	if mode == Recut {
		category := WouldOverwrite
		if !exists {
			category = WouldCopy
		}
		return writeSwatch(root, entry, content, category, true)
	}

	switch entry.Alteration {
	case swatch.FirstFit:
		if exists {
			return SwatchResult{Path: entry.Path, Category: Skipped, Reason: SkipFirstFitExists}, nil
		}
	case swatch.Always:
		if exists {
			return processAlways(root, entry, content, mode)
		}
	default:
		return SwatchResult{}, fmt.Errorf("unknown alteration mode %q for swatch %q", entry.Alteration, entry.Path)
	}

	return writeSwatch(root, entry, content, WouldCopy, mode.ShouldWrite())
}

func processIgnoreRoot(root *os.Root, entry config.SwatchEntry, content []byte, mode ApplyMode, hooks managedApplyHooks) (SwatchResult, error) {
	exists, err := checkIgnoreRoot(root)
	if err != nil {
		return SwatchResult{}, fmt.Errorf("checking swatch %q: %w", entry.Path, err)
	}
	if exists {
		return SwatchResult{Path: entry.Path, Category: NoChange, Reason: SkipManagedRootExists}, nil
	}

	switch entry.Alteration {
	case swatch.FirstFit, swatch.Always:
	default:
		return SwatchResult{}, fmt.Errorf("unknown alteration mode %q for swatch %q", entry.Alteration, entry.Path)
	}
	if !mode.ShouldWrite() {
		return SwatchResult{Path: entry.Path, Category: WouldCopy}, nil
	}

	changed, err := writeManagedFile(root, entry.Path, content, true, hooks)
	if err != nil {
		return SwatchResult{}, err
	}
	if changed {
		return SwatchResult{Path: entry.Path, Category: WouldCopy}, nil
	}

	exists, err = checkIgnoreRoot(root)
	if err != nil {
		return SwatchResult{}, fmt.Errorf("checking swatch %q after protected create: %w", entry.Path, err)
	}
	if !exists {
		return SwatchResult{}, fmt.Errorf("swatch destination %q disappeared during protected create", entry.Path)
	}
	return SwatchResult{Path: entry.Path, Category: NoChange, Reason: SkipManagedRootExists}, nil
}

// writeSwatch writes content to the entry path when write is true and
// returns the result with the given category.
func writeSwatch(root *os.Root, entry config.SwatchEntry, content []byte, category SwatchCategory, write bool) (SwatchResult, error) {
	return writeSwatchWithParentObserver(root, entry, content, category, write, nil)
}

func writeSwatchWithParentObserver(root *os.Root, entry config.SwatchEntry, content []byte, category SwatchCategory, write bool, observer *parentCreationObserver) (SwatchResult, error) {
	if write {
		if err := writeFileWithParentObserver(root, entry.Path, content, observer); err != nil {
			return SwatchResult{}, err
		}
	}
	return SwatchResult{Path: entry.Path, Category: category}, nil
}

func preflightIgnoreRoot(cfg *config.Config, dir string) error {
	configured := false
	for _, entry := range cfg.Swatches {
		if entry.Path == ignoreRootPath && cfg.SwatchActive(entry.Path) && entry.Alteration != swatch.Never {
			configured = true
			break
		}
	}
	if !configured {
		return nil
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("opening project root %q: %w", dir, err)
	}
	defer root.Close()
	if _, err := checkIgnoreRoot(root); err != nil {
		return fmt.Errorf("checking protected ignore root: %w", err)
	}
	return nil
}

func checkIgnoreRoot(root *os.Root) (bool, error) {
	if err := checkParents(root, ignoreRootPath, "swatch parent"); err != nil {
		return false, err
	}
	info, err := root.Lstat(ignoreRootPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("checking swatch destination %q: %w", ignoreRootPath, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || info.Mode().IsRegular() {
		return true, nil
	}
	if info.IsDir() {
		return false, fmt.Errorf("swatch destination %q is a directory", ignoreRootPath)
	}
	return false, fmt.Errorf("swatch destination %q is not a regular file or symlink", ignoreRootPath)
}

// checkParents walks each parent directory of the root-relative path and
// rejects a symlink or a non-directory. A missing parent is not an error.
// subject prefixes each error message, for example "swatch parent".
func checkParents(root *os.Root, path, subject string) error {
	parent := filepath.Dir(path)
	if parent == "." {
		return nil
	}

	current := ""
	for component := range strings.SplitSeq(parent, string(filepath.Separator)) {
		current = filepath.Join(current, component)
		info, err := root.Lstat(current)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("checking %s %q: %w", subject, current, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s %q is a symlink", subject, current)
		}
		if !info.IsDir() {
			return fmt.Errorf("%s %q is not a directory", subject, current)
		}
	}
	return nil
}

// prepareSwatchDestination counts only regular files as existing destinations.
// A write removes a destination symlink without following it.
func prepareSwatchDestination(root *os.Root, path string, shouldWrite bool) (bool, error) {
	info, err := root.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if info.IsDir() {
		return false, fmt.Errorf("swatch destination %q is a directory", path)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if shouldWrite {
			if err := root.Remove(path); err != nil {
				return false, fmt.Errorf("removing destination symlink: %w", err)
			}
		}
		return false, nil
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("swatch destination %q is not a regular file", path)
	}
	return true, nil
}

func processAlways(root *os.Root, entry config.SwatchEntry, content []byte, mode ApplyMode) (SwatchResult, error) {
	onDisk, err := contentHashFile(root, entry.Path)
	if err != nil {
		return SwatchResult{}, fmt.Errorf("hashing on-disk file %q: %w", entry.Path, err)
	}

	if sha256.Sum256(content) == onDisk {
		return SwatchResult{Path: entry.Path, Category: NoChange}, nil
	}

	return writeSwatch(root, entry, content, WouldOverwrite, mode.ShouldWrite())
}

// writeFile creates parent directories and writes data to a root-relative path.
func writeFile(root *os.Root, path string, data []byte) error {
	return writeFileWithParentObserver(root, path, data, nil)
}

func writeFileWithParentObserver(root *os.Root, path string, data []byte, observer *parentCreationObserver) error {
	if err := rootedMkdirAll(root, filepath.Dir(path), 0o755, observer); err != nil {
		return fmt.Errorf("creating directories for %q: %w", path, err)
	}
	if err := root.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing file %q: %w", path, err)
	}
	return nil
}

// contentHashFile returns the SHA-256 digest of the root-relative file at path.
func contentHashFile(root *os.Root, path string) ([sha256.Size]byte, error) {
	data, err := root.ReadFile(path)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(data), nil
}
