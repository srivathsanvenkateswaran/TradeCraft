package kit

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/theme"
)

// The list of golden images is here and not with the rest of the golden test, so that every run of the
// tests checks that they are the ones in testdata (golden_test.go has the golden build tag).

const goldenDir = "testdata/golden"

// goldenCase is one golden image: a page of the gallery in a theme, with Scale device pixels per dp.
type goldenCase struct {
	Name   string // the file name without its extension
	Page   string // the gallery's
	Tokens theme.Tokens
	Scale  int
}

// goldenPages is the gallery's pages that have golden images, which is all of them.
var goldenPages = []string{"buttons", "fields", "menu", "flyout", "dialog", "list", "tips", "icons", "calendar", "styles", "tree"}

// committedCases is the golden images in testdata/golden: every page in both themes at 1× and 2×.
func committedCases() []goldenCase {
	var cases []goldenCase
	for _, page := range goldenPages {
		for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
			for _, scale := range []int{1, 2} {
				cases = append(cases, goldenCase{
					Name: fmt.Sprintf("kit-%s-%s-%dx", page, tokens.Name, scale), Page: page, Tokens: tokens, Scale: scale,
				})
			}
		}
	}
	return cases
}

// Every page of the gallery has golden images: a new page gets them, or it is never looked at.
func TestEveryGalleryPageHasGoldenImages(t *testing.T) {
	if got := Gallery(NewTheme(theme.Dark, shaper)).Pages(); !slices.Equal(got, goldenPages) {
		t.Errorf("the gallery's pages are %v, those with golden images %v", got, goldenPages)
	}
}

// Show shows the page that is asked for and says so, and says no for a page that doesn't exist.
func TestGalleryShowsAPage(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	th.Host = &Host{}
	g := Gallery(th)
	if g.Show("no such page") {
		t.Error("the gallery showed a page that it doesn't have")
	}
	for i, name := range g.Pages() {
		if !g.Show(name) || g.shown != i {
			t.Errorf("after Show(%q) the gallery shows page %d", name, g.shown)
		}
	}
}

// Each case has its golden image, and there are no others: one that is left over would look as if it was
// still compared with something.
func TestGoldenFilesAreTheCommittedCases(t *testing.T) {
	var want []string
	for _, gc := range committedCases() {
		if want = append(want, gc.Name+".png"); slices.Index(want, gc.Name+".png") != len(want)-1 {
			t.Errorf("two cases are called %s", gc.Name)
		}
	}
	entries, err := os.ReadDir(goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") { // Finder leaves a .DS_Store
			continue
		}
		if got = append(got, e.Name()); !slices.Contains(want, e.Name()) {
			t.Errorf("%s/%s is of no case", goldenDir, e.Name())
		}
	}
	for _, name := range want {
		if !slices.Contains(got, name) {
			t.Errorf("there is no %s/%s", goldenDir, name)
		}
	}
}
