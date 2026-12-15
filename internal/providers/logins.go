package providers

// Daily logins (the data design's "A server on another machine"): Upstox and Angel One give a token for a day.
// It is kept in the key store beside the provider's key, with the time it ends, and is no field of the key:
// nobody types it, and its rows show only when it ends.

import (
	"errors"
	"time"
)

// istZone is India's time, where both logins end.
var istZone = time.FixedZone("IST", 5*3600+1800)

// loginNow is the logins' clock; tests move it.
var loginNow = time.Now

// started is when the process did: a token given in the environment, which says nothing of its end, is taken
// for that day's.
var started = time.Now()

// next0330 is the next 03:30 in India after now, when Upstox's tokens end, whenever they were given.
func next0330(now time.Time) time.Time {
	d := now.In(istZone)
	at := time.Date(d.Year(), d.Month(), d.Day(), 3, 30, 0, 0, istZone)
	if !at.After(now) {
		at = at.AddDate(0, 0, 1)
	}
	return at
}

// loginFields are what a login keeps.
var loginFields = []string{"token", "token_expires", "feed_token"}

// DailyLogin is a provider's daily login, for its row.
type DailyLogin struct {
	Kind     string // "browser" or "code"
	Redirect string // the address to register with the provider, for a browser login
}

// LoginOf is p's daily login; ok is false for a provider without one.
func LoginOf(p Provider) (l DailyLogin, ok bool) {
	if s, is := p.(*source); is && s.login != nil {
		return s.login.DailyLogin, true
	}
	return DailyLogin{}, false
}

// LoginFields are the fields that a login of provider keeps beside its key: a new key ends them.
func LoginFields(p Provider) []string {
	if _, ok := LoginOf(p); ok {
		return loginFields
	}
	return nil
}

// loginExpires is when provider's last login ends, zero when there was none.
func loginExpires(provider string) time.Time {
	_, from, ok := KeyValue(provider, "token")
	if !ok {
		return time.Time{}
	}
	if from == "env" {
		return next0330(started)
	}
	t, err := time.Parse(time.RFC3339, keyOf(provider, "token_expires"))
	if err != nil {
		return time.Time{}
	}
	return t
}

// loggedIn is whether provider's login still holds.
func loggedIn(provider string) bool { return loginNow().Before(loginExpires(provider)) }

// keyWriter is a KeySource that a login's token can be kept in.
type keyWriter interface {
	Set(provider string, fields map[string]string) error
}

// keepLogin stores a login's token, and the one its live prices' socket takes when that is another. The caller holds the data folder's lock.
func keepLogin(provider, token, feedToken string, until time.Time) error {
	var w keyWriter
	if k := keySource.Load(); k != nil {
		w, _ = (*k).(keyWriter)
	}
	if w == nil {
		return errors.New("there is no key store to keep the login in")
	}
	if err := w.Set(provider, map[string]string{"token": token, "token_expires": until.UTC().Format(time.RFC3339), "feed_token": feedToken}); err != nil {
		return err
	}
	KeyChanged(provider)
	return nil
}

// loginProviders are the providers with a daily login.
func loginProviders() []Provider {
	var out []Provider
	for _, p := range All() {
		if _, ok := LoginOf(p); ok {
			out = append(out, p)
		}
	}
	return out
}
