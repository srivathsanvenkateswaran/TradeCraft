package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// The landing page's generator (build/site) is tested against a release written in the shape gh prints.
// Its files are the ones a full release holds by this package's names, so the page's tests can't pass on
// names no release will have.
func TestTheSitesRecordedReleaseHasAReleasesNames(t *testing.T) {
	for file, families := range map[string][]string{
		"../site/testdata/release.json":          AllFamilies,
		"../site/testdata/release-mac-only.json": {FamilyMacOS, FamilyServer, FamilyCLI},
	} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var rel struct {
			TagName string `json:"tagName"`
			Assets  []struct {
				Name string `json:"name"`
			} `json:"assets"`
		}
		if err := json.Unmarshal(raw, &rel); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		var got []string
		for _, a := range rel.Assets {
			got = append(got, a.Name)
		}
		var want []string
		for _, a := range Expected(rel.TagName[1:], families) {
			want = append(want, a.Name())
		}
		want = append(want, SumsFile, InfoFile)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s holds\n%v\na release of %s holds\n%v", file, got, rel.TagName, want)
		}
	}
}
