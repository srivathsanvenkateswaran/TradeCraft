package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pairing: a browser on another machine sees nothing of TradeCraft until it is paired. The host shows a
// code (in the terminal, on http://localhost:<port>/pair, and through tradecraft-cli pairing); typing it on
// the other machine's /pair page gives that browser a cookie. Requests from the host itself never need one.
//
// The cookie is a random token. The server keeps only its SHA-256, in pairing.json in the data folder, so
// pairings survive a restart and the file can't be used as a cookie. The code is kept in memory only: it
// lasts pairCodeLife, pairs one browser, and a restart makes a new one.
//
// With Config.HostPairing (-host-pairing, the Docker image's default) there is a second code, the host code,
// for the host's own browser when it can't reach the server over loopback: behind Docker's bridge it comes
// from the bridge's gateway, as other containers and machines may too, so no address can stand for the
// host. The browser that types the host code is paired as the host, and may do what only the host may. The
// host code is shown only where the host's owner sees it (the server's terminal or log, the host's /pair
// page, `tradecraft-server pairing host-code` on the host), lasts pairCodeLife and pairs one browser. It is
// 16 symbols, about 79 bits, so the pauses after wrong codes, which guard the ordinary code, don't apply to
// it: they would let anyone who reaches the port keep the owner from becoming the host.
const (
	pairCodeLife  = 15 * time.Minute
	pairTries     = 5                // wrong codes from one address (an IPv6 /64) before it is paused
	pairTriesAll  = 20               // wrong codes from all addresses within pairWindow before pairing is paused
	pairWindow    = 10 * time.Minute // what the wrong codes count over
	pairPause     = 10 * time.Minute
	pairCookieAge = 400 * 24 * time.Hour // the longest browsers keep a cookie
	pairIdle      = 90 * 24 * time.Hour  // a browser not seen for this long pairs again
	pairFile      = "pairing.json"
	// pairAlphabet has no 0/O, 1/I/L: a code is read off a screen and typed. 8 of 31 symbols is about
	// 40 bits, against 20 guesses in 10 minutes from everywhere together.
	pairAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
)

// Browser is a paired browser, as the host lists it.
type Browser struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`    // "Chrome on Windows", from its User-Agent when it paired
	Address  string    `json:"address"` // where it was last seen from
	Paired   time.Time `json:"paired"`
	LastSeen time.Time `json:"lastSeen"`
	// Host is a browser paired with the host code. It is the host only while the server runs with
	// -host-pairing; without, it is an ordinary paired browser.
	Host bool `json:"host,omitempty"`
}

type pairedBrowser struct {
	Browser
	Hash  string        `json:"hash"` // hex SHA-256 of the cookie
	saved time.Time     // LastSeen as last written
	gone  chan struct{} // closed when revoked: its requests (an event stream) end
}

type pairFileData struct {
	Browsers []*pairedBrowser `json:"browsers"`
}

// Pairing holds the code, the paired browsers and the wrong attempts.
type Pairing struct {
	mu       sync.Mutex
	dir      string                    // data folder; "" keeps pairings in memory only
	cookie   string                    // the cookie's name, one per data folder: cookies don't tell ports apart
	now      func() time.Time          // the clock; tests move it
	show     func(string, time.Time)   // tells the host of a new code
	code     string                    // "ABCD-EFGH"
	until    time.Time                 // when code expires
	browsers map[string]*pairedBrowser // by Hash
	wrong    map[string][]time.Time    // wrong codes by address, within pairWindow
	paused   map[string]time.Time      // addresses paused until
	all      []time.Time               // every wrong code within pairWindow
	allUntil time.Time                 // pairing paused for everyone until

	hostOn    bool                    // Config.HostPairing
	showHost  func(string, time.Time) // tells the host's owner of a new host code
	hostCode  string                  // "" when none was asked for, or it paired a browser
	hostUntil time.Time
}

func newPairing(dir, dirID string, show func(string, time.Time)) *Pairing {
	p := &Pairing{dir: dir, cookie: "tc_pair_" + dirID[:min(8, len(dirID))], now: time.Now, show: show,
		browsers: map[string]*pairedBrowser{}, wrong: map[string][]time.Time{}, paused: map[string]time.Time{}}
	list, err := readPairFile(dir)
	if err != nil {
		log.Printf("couldn't read %s: %v. No browser on another machine is paired until one pairs again", filepath.Join(dir, pairFile), err)
	}
	for _, b := range list {
		if b.Hash == "" || expired(b, p.now()) {
			continue
		}
		b.saved, b.gone = b.LastSeen, make(chan struct{})
		p.browsers[b.Hash] = b
	}
	return p
}

// Code is the code that pairs the next browser, and when it expires. It makes one, and shows it on the
// host, when there is none or it has expired.
func (p *Pairing) Code() (string, time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fresh()
	return p.code, p.until
}

// codeNow is the current code without making one.
func (p *Pairing) codeNow() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.code
}

// fresh makes a code when there is no valid one. p.mu is held.
func (p *Pairing) fresh() {
	if p.code != "" && p.now().Before(p.until) {
		return
	}
	p.newCode()
}

// newCode replaces the code and shows the new one. p.mu is held.
func (p *Pairing) newCode() {
	p.code = makeCode()
	p.until = p.now().Add(pairCodeLife)
	if p.show != nil {
		p.show(p.code, p.until)
	}
}

// makeCode is a new random code, "ABCD-EFGH". A host code is two of them.
func makeCode() string {
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = pairAlphabet[int(b[i])%len(pairAlphabet)] // 256 % 31 = 8: a slight bias, under a bit in all
	}
	return string(b[:4]) + "-" + string(b[4:])
}

// HostCode is the code that pairs the next browser as the host, and when it expires. It makes one, and
// shows it to the host's owner, when there is none or it has expired. Without -host-pairing it is "".
func (p *Pairing) HostCode() (string, time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.hostOn {
		return "", time.Time{}
	}
	if p.hostCode == "" || !p.now().Before(p.hostUntil) {
		p.newHostCode()
	}
	return p.hostCode, p.hostUntil
}

// hostCodeNow is the host code while it is good, without making one.
func (p *Pairing) hostCodeNow() (string, time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.hostOn || p.hostCode == "" || !p.now().Before(p.hostUntil) {
		return "", time.Time{}
	}
	return p.hostCode, p.hostUntil
}

// newHostCode replaces the host code and shows the new one. p.mu is held.
func (p *Pairing) newHostCode() {
	p.hostCode = makeCode() + "-" + makeCode()
	p.hostUntil = p.now().Add(pairCodeLife)
	if p.showHost != nil {
		p.showHost(p.hostCode, p.hostUntil)
	}
}

// NeedsHostCode reports whether the server runs with -host-pairing and no host browser is paired: none
// typed the host code yet, or every one was revoked or went pairIdle unseen. A host code is shown at start
// then.
func (p *Pairing) NeedsHostCode() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.hostOn {
		return false
	}
	for _, b := range p.browsers {
		if b.Host && !expired(b, p.now()) {
			return false
		}
	}
	return true
}

// Browsers lists the paired browsers, the most recently seen first.
func (p *Pairing) Browsers() []Browser {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Browser, 0, len(p.browsers))
	for _, b := range p.browsers {
		out = append(out, b.Browser)
	}
	slices.SortFunc(out, func(a, b Browser) int { return b.LastSeen.Compare(a.LastSeen) })
	return out
}

// Revoke unpairs the browser with id ("all": every one) and ends its requests. It returns how many it
// unpaired.
func (p *Pairing) Revoke(id string) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for h, b := range p.browsers {
		if id == "all" || b.ID == id {
			close(b.gone)
			delete(p.browsers, h)
			n++
		}
	}
	if n == 0 {
		return 0, nil
	}
	return n, p.save()
}

// Pause is a pause on pairing after wrong codes: of one address (an IPv6 /64), or of everyone ("").
type Pause struct {
	Address string    `json:"address,omitempty"`
	Until   time.Time `json:"until"`
}

// Pauses lists the pauses in force, everyone's first.
func (p *Pairing) Pauses() []Pause {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	var out []Pause
	if now.Before(p.allUntil) {
		out = append(out, Pause{Until: p.allUntil.UTC()})
	}
	var addrs []Pause
	for k, until := range p.paused {
		if now.Before(until) {
			addrs = append(addrs, Pause{Address: k, Until: until.UTC()})
		}
	}
	slices.SortFunc(addrs, func(a, b Pause) int { return strings.Compare(a.Address, b.Address) })
	return append(out, addrs...)
}

// Resume lifts every pause and forgets the wrong codes. Behind a proxy every visitor has one address, and
// one of them could otherwise keep pairing paused for good.
func (p *Pairing) Resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.allUntil, p.all = time.Time{}, nil
	clear(p.paused)
	clear(p.wrong)
	log.Printf("pairing resumed on the host")
}

// RevokeAll unpairs every browser.
func (p *Pairing) RevokeAll() (int, error) { return p.Revoke("all") }

// RevokeFile unpairs browsers in dir's pairing.json while no server runs on it (the CLI holds the data
// folder's lock). id "all" unpairs every one.
func RevokeFile(dir, id string) (int, error) {
	list, err := readPairFile(dir)
	if err != nil {
		return 0, err
	}
	keep := list[:0]
	for _, b := range list {
		if id != "all" && b.ID != id {
			keep = append(keep, b)
		}
	}
	n := len(list) - len(keep)
	if n == 0 {
		return 0, nil
	}
	return n, writePairFile(dir, keep)
}

// ListFile lists the browsers paired in dir's pairing.json.
func ListFile(dir string) ([]Browser, error) {
	list, err := readPairFile(dir)
	out := make([]Browser, len(list))
	for i, b := range list {
		out[i] = b.Browser
	}
	return out, err
}

func readPairFile(dir string) ([]*pairedBrowser, error) {
	if dir == "" {
		return nil, nil
	}
	b, err := os.ReadFile(filepath.Join(dir, pairFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var d pairFileData
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	// A null (an edit by hand) is no browser.
	return slices.DeleteFunc(d.Browsers, func(b *pairedBrowser) bool { return b == nil }), nil
}

func writePairFile(dir string, list []*pairedBrowser) error {
	if dir == "" {
		return nil
	}
	if list == nil {
		list = []*pairedBrowser{}
	}
	b, err := json.MarshalIndent(pairFileData{Browsers: list}, "", "  ")
	if err != nil {
		return err
	}
	file := filepath.Join(dir, pairFile)
	tmp := fmt.Sprintf("%s.%d.tmp", file, os.Getpid())
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// save writes the paired browsers. p.mu is held.
func (p *Pairing) save() error {
	list := make([]*pairedBrowser, 0, len(p.browsers))
	for _, b := range p.browsers {
		b.saved = b.LastSeen
		list = append(list, b)
	}
	slices.SortFunc(list, func(a, b *pairedBrowser) int { return a.Paired.Compare(b.Paired) })
	err := writePairFile(p.dir, list)
	if err != nil {
		log.Printf("couldn't save the paired browsers: %v", err)
	}
	return err
}

// expired reports whether b's pairing is over: its cookie is gone, or it hasn't been seen for pairIdle.
func expired(b *pairedBrowser, now time.Time) bool {
	return now.Sub(b.Paired) > pairCookieAge || now.Sub(b.LastSeen) > pairIdle
}

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

// secureCookie is the cookie's name for a browser that pairs over HTTPS. Browsers keep a __Host- cookie only
// with Secure, and only for the host that set it. It is a name of its own because a browser that has a
// Secure cookie takes none of the same name over plain HTTP.
func (p *Pairing) secureCookie() string { return "__Host-" + p.cookie }

// paired is the browser that one of r's cookies pairs, or nil. It notes that the browser was seen.
func (p *Pairing) paired(r *http.Request) *pairedBrowser {
	for _, name := range []string{p.secureCookie(), p.cookie} {
		if k, err := r.Cookie(name); err == nil && k.Value != "" {
			if b := p.seen(r, hashToken(k.Value)); b != nil {
				return b
			}
		}
	}
	return nil
}

func (p *Pairing) seen(r *http.Request, h string) *pairedBrowser {
	p.mu.Lock()
	defer p.mu.Unlock()
	b := p.browsers[h]
	if b == nil {
		return nil
	}
	if expired(b, p.now()) {
		close(b.gone)
		delete(p.browsers, h)
		p.save()
		return nil
	}
	b.LastSeen = p.now().UTC()
	b.Address = remoteIP(r)
	if b.LastSeen.Sub(b.saved) > time.Hour {
		p.save()
	}
	return b
}

// try checks a typed code from address, and pairs a browser called name when it is right. It returns
// the cookie's value, or the status to answer with and when to try again.
func (p *Pairing) try(typed, address, name string) (token string, status int, retry time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	key := limitKey(address)
	// The host code is long enough (about 79 bits) that guessing it needs no limit, so it is compared before
	// the pauses: wrong codes from others can't keep the host's owner out.
	typed = normalizeCode(typed)
	asHost := p.hostOn && p.hostCode != "" && now.Before(p.hostUntil) &&
		subtle.ConstantTimeCompare([]byte(typed), []byte(normalizeCode(p.hostCode))) == 1
	if until := p.paused[key]; now.Before(until) && !asHost {
		return "", 429, until.Sub(now)
	}
	if now.Before(p.allUntil) && !asHost {
		return "", 429, p.allUntil.Sub(now)
	}
	right := !asHost && p.code != "" && now.Before(p.until) &&
		subtle.ConstantTimeCompare([]byte(typed), []byte(normalizeCode(p.code))) == 1
	if !right && !asHost {
		p.wrongCode(key, now) // the next try is refused when this one was one too many
		return "", 403, 0
	}
	delete(p.wrong, key)
	raw := make([]byte, 32)
	rand.Read(raw)
	token = base64.RawURLEncoding.EncodeToString(raw)
	id := make([]byte, 6)
	rand.Read(id)
	b := &pairedBrowser{Browser: Browser{ID: hex.EncodeToString(id), Name: name, Address: address,
		Paired: now.UTC(), LastSeen: now.UTC(), Host: asHost}, Hash: hashToken(token), gone: make(chan struct{})}
	p.browsers[b.Hash] = b
	// One browser per code; the next is made when it is asked for.
	if asHost {
		p.hostCode = ""
	} else {
		p.code = ""
	}
	p.save()
	if asHost {
		log.Printf("paired a browser at %s (%s) as the host, with the host code", address, name)
	} else {
		log.Printf("paired a browser at %s (%s)", address, name)
	}
	return token, 0, 0
}

// wrongCode counts a wrong code from key, and pauses key, or everyone, when there were too many. p.mu
// is held.
func (p *Pairing) wrongCode(key string, now time.Time) {
	recent := func(ts []time.Time) []time.Time {
		return slices.DeleteFunc(ts, func(t time.Time) bool { return now.Sub(t) >= pairWindow })
	}
	for k, ts := range p.wrong { // forget old ones, so that the map doesn't grow
		if ts = recent(ts); len(ts) == 0 {
			delete(p.wrong, k)
		} else {
			p.wrong[k] = ts
		}
	}
	for k, until := range p.paused {
		if !now.Before(until) {
			delete(p.paused, k)
		}
	}
	p.wrong[key] = append(p.wrong[key], now)
	if len(p.wrong[key]) >= pairTries {
		p.paused[key] = now.Add(pairPause)
		delete(p.wrong, key)
		log.Printf("%d wrong pairing codes from %s: it can try again at %s", pairTries, key, now.Add(pairPause).Format("15:04"))
	}
	p.all = append(recent(p.all), now)
	if len(p.all) >= pairTriesAll {
		p.allUntil = now.Add(pairPause)
		p.all = nil
		log.Printf("%d wrong pairing codes in %v: pairing is paused until %s, and the code is replaced",
			pairTriesAll, pairWindow, p.allUntil.Format("15:04"))
		p.newCode()
	}
}

// normalizeCode lets a code be typed in lower case, with or without its dash and spaces.
func normalizeCode(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if r != '-' && r != ' ' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// limitKey is what wrong codes are counted by: the IPv4 address, or the IPv6 /64, which one machine
// usually has whole.
func limitKey(address string) string {
	ip := net.ParseIP(address)
	if ip == nil {
		return address
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	return ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
}

// remoteIP is the address the connection came from. Proxies' headers are never read.
func remoteIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		h = r.RemoteAddr
	}
	if ip := net.ParseIP(h); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
		return ip.String()
	}
	return h
}

// browserName is "Chrome on Windows" and the like, from a User-Agent.
func browserName(ua string) string {
	name := "A browser"
	for _, b := range []struct{ token, name string }{{"Firefox/", "Firefox"}, {"Edg/", "Edge"}, {"OPR/", "Opera"},
		{"Chrome/", "Chrome"}, {"Safari/", "Safari"}} {
		if strings.Contains(ua, b.token) {
			name = b.name
			break
		}
	}
	for _, o := range []struct{ token, name string }{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"},
		{"Windows", "Windows"}, {"Mac OS X", "macOS"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"}} {
		if strings.Contains(ua, o.token) {
			return name + " on " + o.name
		}
	}
	return name
}

// ---------- telling the host from the rest ----------

// fromHost reports whether r comes from this machine: a loopback connection to a loopback name, over
// HTTP/1.1 or later, with no proxy's headers. A reverse proxy on this machine connects over loopback too.
// The headers it adds are never believed, but they show it is there, and then the request counts as
// from another machine; so does HTTP/1.0, which nginx sends by default and browsers never do. A proxy
// that adds no header, speaks HTTP/1.1 and sends a loopback Host can't be told from the host, nor can a
// bare TCP forwarder (socat, ssh -R): the README says so.
//
// A browser paired with the host code counts as the host as well, while the server runs with -host-pairing
// and until it is revoked (ServeHTTP marks its requests).
func fromHost(r *http.Request) bool {
	if hostBrowser(r) != nil {
		return true
	}
	ip := net.ParseIP(remoteIP(r))
	if ip == nil || !ip.IsLoopback() || !loopbackName(r.Host) || (r.ProtoMajor == 1 && r.ProtoMinor == 0) {
		return false
	}
	for name := range r.Header {
		if proxyHeader(name) {
			return false
		}
	}
	return true
}

// browserKey marks a request with the paired browser that sent it (ServeHTTP, with -host-pairing).
type browserKey struct{}

func withBrowser(ctx context.Context, b *pairedBrowser) context.Context {
	return context.WithValue(ctx, browserKey{}, b)
}

// markedBrowser is the paired browser that ServeHTTP found for r, or nil.
func markedBrowser(r *http.Request) *pairedBrowser {
	b, _ := r.Context().Value(browserKey{}).(*pairedBrowser)
	return b
}

// hostBrowser is r's browser when it was paired with the host code and isn't revoked, or nil. Only
// ServeHTTP marks requests, and only with -host-pairing.
func hostBrowser(r *http.Request) *pairedBrowser {
	b := markedBrowser(r)
	if b == nil || !b.Host {
		return nil
	}
	select {
	case <-b.gone:
		return nil
	default:
		return b
	}
}

// proxyHeaders are what proxies and CDNs add to say whom they forward. Any X-Forwarded-* counts too.
var proxyHeaders = map[string]bool{"Forwarded": true, "Via": true, "X-Real-Ip": true, "X-Client-Ip": true,
	"True-Client-Ip": true, "Cf-Connecting-Ip": true, "Fastly-Client-Ip": true, "X-Cluster-Client-Ip": true,
	"Client-Ip": true, "X-Original-Forwarded-For": true, "X-Envoy-External-Address": true, "X-Proxyuser-Ip": true,
	"X-Azure-Clientip": true, "X-Appengine-User-Ip": true}

func proxyHeader(name string) bool {
	name = http.CanonicalHeaderKey(name)
	return proxyHeaders[name] || strings.HasPrefix(name, "X-Forwarded-")
}

// hostOnly refuses a request that doesn't come from the host, what being what it wanted to do. Custom
// indicators are code that the host's own page imports and runs as the host, keys would cross the network
// as plain text, and a webhook makes the host send requests, so a paired browser writes none of them.
func hostOnly(r *http.Request, what string) error {
	if !fromHost(r) {
		return Errorf(403, "Only the computer TradeCraft runs on can %s", what)
	}
	return nil
}

// loopbackName reports whether a Host header names this machine's loopback.
func loopbackName(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// sameOrigin reports whether a form was posted from this server's own page. Browsers send Origin with
// every POST; one without it, or "null", is refused.
func sameOrigin(r *http.Request) bool {
	u, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.Host == r.Host
}

// overHTTPS reports whether the browser that posted r's form did so over HTTPS, to this server or to a proxy
// in front of it. The browser itself says so, in Origin, which sameOrigin has checked: no proxy's header
// is believed.
func overHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.HasPrefix(r.Header.Get("Origin"), "https://")
}

// ---------- the gate ----------

// gate lets r through, with a context that ends when its browser is revoked, or answers it with the way
// to pairing. stop is to be called when the request is done.
func (s *Server) gate(w http.ResponseWriter, r *http.Request) (_ *http.Request, stop func(), ok bool) {
	if fromHost(r) && hostBrowser(r) == nil {
		return r, func() {}, true
	}
	b := markedBrowser(r) // a host browser's requests, too, end when it is revoked
	if b == nil {
		b = s.pairing.paired(r)
	}
	if b == nil {
		refuse(w, r)
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(r.Context())
	go func() {
		select {
		case <-b.gone:
			cancel()
		case <-ctx.Done():
		}
	}()
	return r.WithContext(ctx), cancel, true
}

// refuse answers a browser that isn't paired: pages go to the pairing page, the API says why.
func refuse(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/api/") && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "/pair?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	sendJSON(w, 401, map[string]string{"error": "This browser isn't paired with this TradeCraft. Open /pair and type the code the host shows."})
}

// safeNext is where to go after pairing: a path on this server, else /.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") ||
		next == "/pair" || strings.HasPrefix(next, "/pair?") || strings.HasPrefix(next, "/pair/") {
		return "/"
	}
	if u, err := url.Parse(next); err != nil || u.Host != "" || u.Scheme != "" {
		return "/"
	}
	return next
}

// ---------- /pair ----------

// servePair answers /pair and the forms on it. host is whether r comes from this machine.
func (s *Server) servePair(w http.ResponseWriter, r *http.Request) {
	p := s.pairing
	local := fromHost(r)
	switch {
	case r.URL.Path == "/pair" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		next := safeNext(r.URL.Query().Get("next"))
		switch {
		case local:
			pairPage(w, 200, s.hostPage())
		case p.paired(r) != nil:
			pairPage(w, 200, pairedPage(next))
		default:
			p.Code() // a code to type; the host shows a new one
			pairPage(w, 200, formPage(next, ""))
		}
	case r.Method != http.MethodPost:
		sendText(w, 404, "Not found")
	case !sameOrigin(r) || !limitForm(w, r):
		sendText(w, 403, "Forbidden: this form is only accepted from TradeCraft's own pairing page, and is short.")
	case r.URL.Path == "/pair":
		next := safeNext(r.PostFormValue("next"))
		if local {
			http.Redirect(w, r, next, http.StatusSeeOther)
			return
		}
		token, status, retry := p.try(r.PostFormValue("code"), remoteIP(r), browserName(r.UserAgent()))
		switch status {
		case 0:
			k := &http.Cookie{Name: p.cookie, Value: token, Path: "/", MaxAge: int(pairCookieAge / time.Second),
				HttpOnly: true, SameSite: http.SameSiteStrictMode}
			if overHTTPS(r) {
				k.Name, k.Secure = p.secureCookie(), true
			}
			http.SetCookie(w, k)
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, next, http.StatusSeeOther)
		case 429:
			mins := int((retry + time.Minute - 1) / time.Minute)
			w.Header().Set("Retry-After", strconv.Itoa(int(retry/time.Second)+1))
			pairPage(w, 429, formPage(next, fmt.Sprintf("Too many wrong codes. Try again in %d minute%s.", mins, plural(mins))))
		default:
			pairPage(w, 403, formPage(next, "That code isn't right, or it has expired. Check the code the host shows now."))
		}
	case r.URL.Path == "/pair/unpair":
		if !local || hostBrowser(r) != nil { // it may have paired over HTTP and over HTTPS
			for b := p.paired(r); b != nil; b = p.paired(r) {
				p.Revoke(b.ID)
			}
		}
		if overHTTPS(r) {
			http.SetCookie(w, &http.Cookie{Name: p.secureCookie(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
		}
		http.SetCookie(w, &http.Cookie{Name: p.cookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/pair", http.StatusSeeOther)
	case r.URL.Path == "/pair/resume":
		if !local {
			sendText(w, 403, "Forbidden: pairing is resumed on the host.")
			return
		}
		p.Resume()
		http.Redirect(w, r, "/pair", http.StatusSeeOther)
	case r.URL.Path == "/pair/revoke":
		if !local {
			sendText(w, 403, "Forbidden: browsers are revoked on the host.")
			return
		}
		if _, err := p.Revoke(r.PostFormValue("id")); err != nil {
			// In memory it is revoked; the file still has it, so a restart would let it in again.
			v := s.hostPage()
			v.Error = fmt.Sprintf("Revoked until TradeCraft stops, but couldn't save it: %v. A restart would let the browser in again: make the data folder writable and revoke it once more, or delete pairing.json while TradeCraft is stopped.", err)
			pairPage(w, 500, v)
			return
		}
		http.Redirect(w, r, "/pair", http.StatusSeeOther)
	case r.URL.Path == "/pair/host-code":
		if !local {
			sendText(w, 403, "Forbidden: a host code is made on the host.")
			return
		}
		if code, _ := p.HostCode(); code == "" {
			sendText(w, 409, hostPairingOff)
			return
		}
		http.Redirect(w, r, "/pair", http.StatusSeeOther)
	default:
		sendText(w, 404, "Not found")
	}
}

const hostPairingOff = "Host pairing is off: start TradeCraft with -host-pairing (TC_HOST_PAIRING=1) for a host code."

// hostPage is the host's /pair page: the code, the host code while one is good, the paired browsers.
func (s *Server) hostPage() pairView {
	p := s.pairing
	code, until := p.Code()
	v := hostPage(code, until, p.Browsers(), p.Pauses(), p.now())
	v.HostPairing = p.hostOn
	if hc, hu := p.hostCodeNow(); hc != "" {
		v.HostCode, v.HostUntil = hc, hu.Local().Format("15:04")
	}
	return v
}

// limitForm reads a form of at most 4 KB. The forms have a code, an id and a path.
func limitForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	return r.ParseForm() == nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// routesPairing is the API that tradecraft-cli pairing uses, on the host only.
func (s *Server) routesPairing() {
	s.api("GET /api/pairing", func(r *http.Request) (any, error) {
		if !fromHost(r) {
			return nil, Errorf(403, "Pairing is managed on the host")
		}
		code, until := s.pairing.Code()
		reply := map[string]any{"code": code, "until": until.UTC(), "browsers": s.pairing.Browsers()}
		for _, pause := range s.pairing.Pauses() {
			if pause.Address == "" {
				reply["pausedUntil"] = pause.Until
			} else {
				reply["pausedAddresses"] = append(asPauses(reply["pausedAddresses"]), pause)
			}
		}
		return reply, nil
	})
	s.api("POST /api/pairing/resume", func(r *http.Request) (any, error) {
		if !fromHost(r) {
			return nil, Errorf(403, "Pairing is managed on the host")
		}
		s.pairing.Resume()
		return map[string]bool{"ok": true}, nil
	})
	// A host code for tradecraft-server pairing host-code: the live one, or a new one.
	s.api("POST /api/pairing/host-code", func(r *http.Request) (any, error) {
		if !fromHost(r) {
			return nil, Errorf(403, "Pairing is managed on the host")
		}
		code, until := s.pairing.HostCode()
		if code == "" {
			return nil, Errorf(409, "%s", hostPairingOff)
		}
		return map[string]any{"code": code, "until": until.UTC()}, nil
	})
	s.api("DELETE /api/pairing/browsers/{id}", func(r *http.Request) (any, error) {
		if !fromHost(r) {
			return nil, Errorf(403, "Pairing is managed on the host")
		}
		n, err := s.pairing.Revoke(r.PathValue("id"))
		if err != nil {
			return nil, Errorf(500, "Revoked, but couldn't save it: %v", err)
		}
		if n == 0 {
			return nil, Errorf(404, "No paired browser has the id %s", r.PathValue("id"))
		}
		return map[string]any{"ok": true, "revoked": n}, nil
	})
}

func asPauses(v any) []Pause {
	p, _ := v.([]Pause)
	return p
}
