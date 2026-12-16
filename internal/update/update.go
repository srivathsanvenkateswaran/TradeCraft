// Package update tells the desktop app when a newer release of TradeCraft is out. It asks GitHub's
// latest-release API at most once a day, across restarts, and announces each newer version once. It never
// updates anything itself (stage 5 overview, decision 5).
//
// The request is the only thing sent: GET /repos/<repo>/releases/latest with a User-Agent of
// TradeCraft/<version> and GitHub's Accept, no id, no count, no cookie. A failure of any kind, a rate limit
// among them, is only an error for the log, and the next try is a day later.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/httpx"
)

// Site is the landing page, which the notice's Download button opens.
const Site = "https://srivathsanvenkateswaran.github.io/TradeCraft/"

// Repo is TradeCraft's repository on GitHub.
const Repo = "srivathsanvenkateswaran/TradeCraft"

// NoCheckEnv turns the check off when it is "1", for packagers whose package manager updates the app.
const NoCheckEnv = "TC_NO_UPDATE_CHECK"

// Release is a published release: its version as Check read it, without the tag's "v" or a "+" build part, and
// its page.
type Release struct {
	Version, URL string
}

// Memo is what the checker keeps between runs (desktop.json's desktop.updates): when it last asked, the
// last version it announced, and the main menu's switch.
type Memo struct {
	Checked   time.Time `json:"checked,omitzero"`
	Announced string    `json:"announced,omitempty"`
	Off       bool      `json:"off,omitempty"`
}

// Memory keeps the Memo. Its methods may be called on any goroutine.
type Memory interface {
	Load() Memo
	Save(Memo)
}

// Options is what a Checker asks and where.
type Options struct {
	Repo    string       // "owner/name"
	Current string       // this binary's version (version.Version)
	Client  *http.Client // httpx.Client, which has the proxy, when nil
	API     string       // https://api.github.com when ""
	Every   time.Duration
	Now     func() time.Time
	State   Memory              // nil keeps nothing: every Check asks
	Getenv  func(string) string // os.Getenv when nil
}

// Checker asks for the latest release. Check may be called on any goroutine; calls don't overlap.
type Checker struct {
	opt  Options
	mu   sync.Mutex // one Check at a time
	memo sync.Mutex // one change of the memory at a time: Check's and Announce's
}

// New makes a Checker, filling in what opt leaves out.
func New(opt Options) *Checker {
	if opt.Client == nil {
		opt.Client = httpx.Client
	}
	if opt.API == "" {
		opt.API = "https://api.github.com"
	}
	if opt.Every <= 0 {
		opt.Every = 24 * time.Hour
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.Getenv == nil {
		opt.Getenv = os.Getenv
	}
	if opt.State == nil {
		opt.State = &noMemory{}
	}
	return &Checker{opt: opt}
}

type noMemory struct{}

func (*noMemory) Load() Memo { return Memo{} }
func (*noMemory) Save(Memo)  {}

func (c *Checker) url() string {
	return strings.TrimRight(c.opt.API, "/") + "/repos/" + c.opt.Repo + "/releases/latest"
}

// Off is whether the check is off: for a dev build, by TC_NO_UPDATE_CHECK=1, or by the switch.
func (c *Checker) Off() bool {
	if c.opt.Getenv(NoCheckEnv) == "1" {
		return true
	}
	if v, ok := parse(c.opt.Current); !ok || v.dev {
		return true
	}
	return c.opt.State.Load().Off
}

// Check asks for the latest release unless it was asked within Every, and reports it with true when it is a
// stable version newer than Current that hasn't been announced. Whatever the answer, the time is noted, so a
// failure waits as long as a success. The error is for the log only.
//
// It isn't noted as announced: the caller calls Announce once the notice is shown, so a notice that no window
// showed is given again at the next day's check.
func (c *Checker) Check(ctx context.Context) (Release, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Off() {
		return Release{}, false, nil
	}
	now := c.opt.Now()
	c.memo.Lock()
	memo := c.opt.State.Load()
	if !memo.Checked.IsZero() && now.Sub(memo.Checked) < c.opt.Every && !now.Before(memo.Checked) {
		c.memo.Unlock()
		return Release{}, false, nil
	}
	memo.Checked = now
	c.opt.State.Save(memo)
	c.memo.Unlock()
	rel, err := c.ask(ctx)
	if err != nil {
		return Release{}, false, err
	}
	latest, ok := parse(rel.Version)
	cur, _ := parse(c.opt.Current)
	if !ok || latest.pre != "" || !cur.less(latest) {
		return Release{}, false, nil
	}
	rel.Version = latest.String()
	if rel.Version == c.opt.State.Load().Announced {
		return Release{}, false, nil
	}
	return rel, true, nil
}

// Announce notes version as announced: Check doesn't report it again. From any goroutine; it doesn't wait for a
// Check that is asking.
func (c *Checker) Announce(version string) {
	c.memo.Lock()
	defer c.memo.Unlock()
	memo := c.opt.State.Load()
	if memo.Announced == version {
		return
	}
	memo.Announced = version
	c.opt.State.Save(memo)
}

// ask is the request itself.
func (c *Checker) ask(ctx context.Context) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url(), nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("User-Agent", "TradeCraft/"+c.opt.Current)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.opt.Client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		if resp.Header.Get("x-ratelimit-remaining") == "0" {
			return Release{}, fmt.Errorf("GitHub's rate limit (%d)", resp.StatusCode)
		}
		return Release{}, fmt.Errorf("GitHub answered %d", resp.StatusCode)
	}
	var body struct {
		Tag        string `json:"tag_name"`
		URL        string `json:"html_url"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return Release{}, fmt.Errorf("GitHub's answer: %w", err)
	}
	if body.Draft || body.Prerelease {
		return Release{}, nil
	}
	return Release{Version: strings.TrimPrefix(body.Tag, "v"), URL: body.URL}, nil
}

// semver is a version as major.minor.patch with its pre-release part, and whether it is a dev build.
type semver struct {
	n   [3]int
	pre string
	dev bool
}

// parse reads "0.1.0", "v0.1.0", "0.1.0-rc.2"; a build part after "+" is dropped.
func parse(s string) (semver, bool) {
	var v semver
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	s, _, _ = strings.Cut(s, "+")
	core, pre, _ := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.n[i] = n
	}
	v.pre, v.dev = pre, pre == "dev"
	return v, true
}

// String is v as "1.2.3" or "1.2.3-rc.1": without a "v" or a build part.
func (v semver) String() string {
	s := strconv.Itoa(v.n[0]) + "." + strconv.Itoa(v.n[1]) + "." + strconv.Itoa(v.n[2])
	if v.pre != "" {
		s += "-" + v.pre
	}
	return s
}

// less is whether v comes before w. A version with a pre-release part comes before the same version
// without one; two pre-release parts are compared by their dot-separated identifiers, numbers as numbers.
func (v semver) less(w semver) bool {
	for i := range v.n {
		if v.n[i] != w.n[i] {
			return v.n[i] < w.n[i]
		}
	}
	switch {
	case v.pre == w.pre:
		return false
	case v.pre == "":
		return false
	case w.pre == "":
		return true
	}
	a, b := strings.Split(v.pre, "."), strings.Split(w.pre, ".")
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] == b[i] {
			continue
		}
		x, errx := strconv.Atoi(a[i])
		y, erry := strconv.Atoi(b[i])
		switch {
		case errx == nil && erry == nil:
			return x < y
		case errx == nil:
			return true
		case erry == nil:
			return false
		}
		return a[i] < b[i]
	}
	return len(a) < len(b)
}
