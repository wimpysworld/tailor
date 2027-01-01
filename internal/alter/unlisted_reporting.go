package alter

import (
	"strings"

	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/output"
	"github.com/wimpysworld/tailor/internal/swatch"
)

// appendUnlistedReporting names the default files that Tailor keeps current but
// that the configuration does not list. Default merging does not add them when
// the .tailor.yml entry uses first-fit, so nothing else reports them.
func appendUnlistedReporting(report *Report, cfg *config.Config) {
	listed := make(map[string]bool, len(cfg.Swatches))
	for _, entry := range cfg.Swatches {
		listed[entry.Path] = true
	}
	var unlisted []string
	for _, s := range cfg.ActiveDefaultSwatches() {
		switch s.Path {
		case config.ConfigSwatchPath, swatch.PagesDestination, swatch.WikiDestination:
			// Pages and wiki settings control their workflows without an entry.
			continue
		}
		if s.DefaultAlteration == swatch.Always && !listed[s.Path] {
			unlisted = append(unlisted, "`"+s.Path+"`")
		}
	}
	if len(unlisted) == 0 {
		return
	}
	appendGuidance(report, "Optional: `.tailor.yml` does not list these Tailor files: "+strings.Join(unlisted, ", ")+
		". Add each file under `swatches` with `always` to use it, or with `never` to hide this message.\n", output.GuidanceOptional)
}
