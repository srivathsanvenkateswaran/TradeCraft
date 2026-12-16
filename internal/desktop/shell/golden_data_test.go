//go:build golden

package shell

import (
	"testing"
	"time"

	"tradecraft/internal/market"
)

// dataScene is a scene on the Data section of a shell whose sources are src, which change may alter first.
func dataScene(change func(src *fakeSources), pose func(t *testing.T, ts *testShell, src *fakeSources)) goldenScene {
	src := someSources()
	if change != nil {
		change(src)
	}
	return goldenScene{
		config: func(cfg *Config) {
			cfg.Sources = src
			cfg.OpenURL = func(string) {}
		},
		pose: func(t *testing.T, ts *testShell, s float32) {
			ts.openSettingsOn(dataSection)
			ts.settleData(t)
			if pose != nil {
				pose(t, ts, src)
			}
			ts.w.Move(1, 1)
			ts.w.Frame()
		},
	}
}

func init() {
	goldenPoses["data-settings"] = dataScene(nil, nil)
	goldenPoses["data-settings-typed"] = dataScene(nil, func(t *testing.T, ts *testShell, _ *fakeSources) {
		r := ts.showRow(t, "finnhub")
		typeAt(t, ts, r, "API key", "fk-secret-123456")
	})
	goldenPoses["data-settings-login"] = dataScene(func(src *fakeSources) {
		src.login = func(string, string) (string, market.SourceRow, error) {
			return "https://upstox.example/login", market.SourceRow{}, nil
		}
	}, func(t *testing.T, ts *testShell, _ *fakeSources) {
		r := ts.showRow(t, "upstox")
		pressIn(t, ts, r, "Log in again")
		ts.settleData(t)
		ts.showRow(t, "upstox")
	})
	goldenPoses["data-settings-network"] = dataScene(func(src *fakeSources) {
		src.code, src.expires = "ABCD-EFGH", testStart.Add(10*time.Minute)
		src.browsers = []market.PairedBrowser{
			{ID: "b1", Name: "Chrome on Windows", LastSeen: testStart.Add(-5 * time.Minute)},
			{ID: "b2", Name: "Safari on iPhone"},
		}
	}, func(t *testing.T, ts *testShell, _ *fakeSources) {
		ts.openDataSettings(storeFocus)
		ts.w.Frame()
		ts.w.Frame()
	})
	goldenPoses["data-settings-paired"] = dataScene(func(src *fakeSources) { src.host, src.noPair = false, true }, nil)
}
