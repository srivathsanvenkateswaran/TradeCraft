package server

import (
	"io/fs"
	"path"
	"strings"
	"testing"

	"tradecraft/web"
)

// Content blockers match request paths against tracker lists (EasyPrivacy has a generic
// "/quant.js" rule for Quantcast). A UI file whose name matches one is blocked, and one
// blocked import stops the whole app, so keep these names out of web/.
var blockedNames = []string{
	"quant.js", "quantcast.js", "analytics.js", "ga.js", "gtag.js", "gtm.js", "track.js",
	"tracking.js", "tracker.js", "pixel.js", "beacon.js", "ads.js", "advert.js", "adsense.js",
	"stats.js", "metrics.js", "telemetry.js", "fingerprint.js", "clicky.js", "piwik.js",
	"matomo.js", "hotjar.js", "mixpanel.js", "segment.js", "amplitude.js", "heap.js",
}

func TestUIFileNamesAvoidTrackerRules(t *testing.T) {
	err := fs.WalkDir(web.Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name := strings.ToLower(path.Base(p))
		for _, b := range blockedNames {
			if name == b {
				t.Errorf("web/%s shares its name with a tracker script; content blockers will block it", p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
