package alter

import (
	"errors"
	"fmt"
	"os"

	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/gh"
	"github.com/wimpysworld/tailor/internal/goproject"
	"github.com/wimpysworld/tailor/internal/swatch"
)

const goBuilderPath = ".github/workflows/build-go.yml"

type goPrepared struct {
	contents    map[string][]byte
	diffSkipped map[string]string
	previewOnly map[string]bool
}

// prepareGoSwatches validates dependencies and renders planned Go files without writes or network access.
// Existing first-fit files skip discovery unless Recut requests replacement or previewExisting enables read-only diff previews.
func prepareGoSwatches(cfg *config.Config, dir string, mode ApplyMode, branch string, previewExisting bool) (goPrepared, error) {
	result := goPrepared{
		contents: make(map[string][]byte),
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return goPrepared{}, fmt.Errorf("opening project root %q: %w", dir, err)
	}
	defer root.Close()
	planned := make(map[string]bool)
	preview := make(map[string]bool)
	for _, entry := range cfg.Swatches {
		if !cfg.SwatchActive(entry.Path) || entry.Alteration == swatch.Never {
			continue
		}
		switch entry.Path {
		case ".golangci.yml", ".goreleaser.yaml", goBuilderPath, "Dockerfile":
		default:
			continue
		}
		if err := checkParents(root, entry.Path, "swatch parent"); err != nil {
			return goPrepared{}, err
		}
		exists, err := prepareSwatchDestination(root, entry.Path, false)
		if err != nil {
			return goPrepared{}, fmt.Errorf("checking swatch %q: %w", entry.Path, err)
		}
		if !exists || entry.Alteration == swatch.Always || mode == Recut {
			planned[entry.Path] = true
		} else if previewExisting && exists && entry.Alteration == swatch.FirstFit {
			preview[entry.Path] = true
		}
	}
	recordSkip := func(path, reason string) {
		if result.diffSkipped == nil {
			result.diffSkipped = make(map[string]string)
		}
		result.diffSkipped[path] = reason
		delete(preview, path)
	}
	if planned[goBuilderPath] {
		for _, path := range []string{".golangci.yml", ".goreleaser.yaml"} {
			if planned[path] {
				continue
			}
			info, err := root.Lstat(path)
			if err != nil || !info.Mode().IsRegular() {
				return goPrepared{}, fmt.Errorf("go builder requires %s: provide a regular file or enable its swatch", path)
			}
		}
	} else if preview[goBuilderPath] {
		for _, path := range []string{".golangci.yml", ".goreleaser.yaml"} {
			if planned[path] || preview[path] {
				continue
			}
			info, err := root.Lstat(path)
			if err != nil || !info.Mode().IsRegular() {
				recordSkip(goBuilderPath, diffSkipTemplateRender)
				break
			}
		}
	}
	options := swatch.Options{GoDeclared: cfg.GoDeclared(), GoEnabled: cfg.GoEnabled(), GoCGO: cfg.EffectiveGoCGO(), DefaultBranch: branch}
	if planned[".goreleaser.yaml"] {
		options.License = cfg.License
		if cfg.Repository != nil && cfg.Repository.Description != nil {
			options.Description = *cfg.Repository.Description
		}
		options.Builds, err = goproject.Discover(dir)
		if err != nil {
			return goPrepared{}, fmt.Errorf("preparing GoReleaser: %w", err)
		}
		if !planned["Dockerfile"] {
			info, err := root.Lstat("Dockerfile")
			if err != nil || !info.Mode().IsRegular() {
				return goPrepared{}, fmt.Errorf("goreleaser requires Dockerfile: provide a regular file or enable its swatch")
			}
		}
	} else if preview[".goreleaser.yaml"] {
		options.License = cfg.License
		if cfg.Repository != nil && cfg.Repository.Description != nil {
			options.Description = *cfg.Repository.Description
		}
		builds, discoverErr := goproject.Discover(dir)
		if discoverErr != nil || len(builds) == 0 {
			recordSkip(".goreleaser.yaml", diffSkipGoDiscovery)
		} else {
			options.Builds = builds
			if !planned["Dockerfile"] && !preview["Dockerfile"] {
				info, statErr := root.Lstat("Dockerfile")
				if statErr != nil || !info.Mode().IsRegular() {
					recordSkip(".goreleaser.yaml", diffSkipTemplateRender)
				}
			}
		}
	}
	for path, needed := range planned {
		if !needed {
			continue
		}
		content, err := swatch.Render(path, options)
		if err != nil {
			return goPrepared{}, fmt.Errorf("rendering swatch %q: %w", path, err)
		}
		result.contents[path] = content
	}
	for path, needed := range preview {
		if !needed {
			continue
		}
		content, err := swatch.Render(path, options)
		if err != nil {
			recordSkip(path, diffSkipTemplateRender)
			continue
		}
		result.contents[path] = content
	}
	if len(preview) > 0 {
		result.previewOnly = preview
	}
	return result, nil
}

// resolveGoBuilder renders the planned builder with GitHub's current default branch, reusing Pages metadata when available.
func resolveGoBuilder(prepared *goPrepared, cfg *config.Config, target RepoTarget, pages *pagesRun, previewExisting bool) error {
	if _, needed := prepared.contents[goBuilderPath]; !needed || !target.HasRepo {
		return nil
	}
	isPreviewOnly := previewExisting && prepared.previewOnly[goBuilderPath]
	markSkip := func(reason string) error {
		delete(prepared.contents, goBuilderPath)
		if prepared.diffSkipped == nil {
			prepared.diffSkipped = make(map[string]string)
		}
		prepared.diffSkipped[goBuilderPath] = reason
		return nil
	}
	var repository *gh.PagesRepositoryState
	if pages != nil {
		repository = pages.repository
		if repository == nil && len(pages.skipped) != 0 {
			if isPreviewOnly {
				return markSkip(diffSkipGitHubMetadata)
			}
			return nil
		}
	} else {
		var err error
		repository, err = gh.ReadPagesRepository(target.Client, target.Owner, target.Name)
		_, scope := errors.AsType[*gh.ErrInsufficientScope](err)
		_, skipped := errors.AsType[*gh.ErrSetupSkipped](err)
		if err != nil && !scope && !skipped {
			if isPreviewOnly {
				return markSkip(diffSkipGitHubMetadata)
			}
			return fmt.Errorf("reading Go builder default branch: %w", err)
		}
		if repository == nil && err != nil {
			if isPreviewOnly {
				return markSkip(diffSkipGitHubMetadata)
			}
			return nil
		}
	}
	if repository == nil || repository.DefaultBranch == "" {
		if isPreviewOnly {
			return markSkip(diffSkipGitHubMetadata)
		}
		return fmt.Errorf("go builder repository response is missing default_branch")
	}
	branch := repository.DefaultBranch
	content, err := swatch.Render(goBuilderPath, swatch.Options{GoDeclared: cfg.GoDeclared(), GoEnabled: cfg.GoEnabled(), GoCGO: cfg.EffectiveGoCGO(), DefaultBranch: branch})
	if err != nil {
		if isPreviewOnly {
			return markSkip(diffSkipTemplateRender)
		}
		return fmt.Errorf("rendering Go builder: %w", err)
	}
	prepared.contents[goBuilderPath] = content
	return nil
}
