package alter

import (
	"strings"
	"testing"

	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/swatch"
)

func TestUnlistedReportingNamesOnlyMissingAlwaysFiles(t *testing.T) {
	const vendorHash = ".github/workflows/tailor-vendor-hash.yml"
	enabled := true
	cfg := &config.Config{Languages: &config.LanguageSettings{Go: &enabled}}
	for _, s := range cfg.ActiveDefaultSwatches() {
		if s.DefaultAlteration == swatch.Always && s.Path != vendorHash && s.Path != swatch.PagesDestination && s.Path != swatch.WikiDestination {
			cfg.Swatches = append(cfg.Swatches, config.SwatchEntry{Path: s.Path, Alteration: swatch.Always})
		}
	}

	var report Report
	appendUnlistedReporting(&report, cfg)
	if !strings.Contains(report.Plain, "these Tailor files: `"+vendorHash+"`. Add") {
		t.Fatalf("report = %q", report.Plain)
	}

	cfg.Swatches = append(cfg.Swatches, config.SwatchEntry{Path: vendorHash, Alteration: swatch.Never})
	report = Report{}
	appendUnlistedReporting(&report, cfg)
	if report.Plain != "" {
		t.Fatalf("never does not hide the message: %q", report.Plain)
	}
}
