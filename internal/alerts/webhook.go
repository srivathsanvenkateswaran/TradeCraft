package alerts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf16"

	"tradecraft/internal/backtest"
	"tradecraft/internal/httpx"
)

// WebhookBody is what an alert's webhook receives, shaped for where it goes: Discord takes
// { content }, Slack and Telegram { text }, anything else gets { text, content, alert, event }. A message is
// text: in Discord it mentions nobody, and in Slack it has no links or mentions of its own.
func WebhookBody(rawURL, text string, alert, event any) (*backtest.Object, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, errors.New("Invalid URL")
	}
	host := strings.ToLower(u.Host)
	switch {
	case strings.Contains(host, "discord"):
		return backtest.NewObject("content", cut(text, maxDiscord), "allowed_mentions", backtest.NewObject("parse", []any{})), nil
	case strings.Contains(host, "slack.com"), strings.Contains(host, "slack-gov.com"):
		return backtest.NewObject("text", slackText.Replace(text)), nil
	case strings.Contains(host, "telegram.org"):
		return backtest.NewObject("text", text), nil
	}
	return backtest.NewObject("text", text, "content", text, "alert", alert, "event", event), nil
}

// maxDiscord is how long a Discord message can be. Discord counts as JavaScript does, so a character outside the
// Basic Multilingual Plane, as most emoji are, counts twice.
const maxDiscord = 2000

// cut is text in up to most UTF-16 code units, ending in "…" when it is shortened, cut where a character ends.
func cut(text string, most int) string {
	units := func(s string) (n int) {
		for _, r := range s {
			n += utf16.RuneLen(r)
		}
		return n
	}
	if units(text) <= most {
		return text
	}
	n := 0
	for i, r := range text {
		if n += utf16.RuneLen(r); n > most-1 { // "…" takes one
			return text[:i] + "…"
		}
	}
	return text
}

// slackText escapes what Slack reads as markup.
var slackText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// One address gets up to hookBurst messages at once, and after that one every hookEvery: whatever alerts there
// are and however they are edited, the server there isn't flooded. The burst has room for an alert on a long
// watchlist, whose symbols can all fire on one bar. The alerts that a paired browser made or edited last have a
// pace of their own for each address, so that they can't hold back the owner's.
const (
	hookBurst = 150
	hookEvery = 2 * time.Second
)

// pace is how much of its burst an address has left.
type pace struct {
	left float64
	at   time.Time // when left was right
	said bool      // the logs explained why messages are held back
}

// hold takes one message to hook out of its pace, the paired browsers' one when paired, and returns "", or
// returns what the alert log says of a message that isn't sent. The explanation is there once, until the
// address has its whole burst again, and the server's log has it then too. Call with m.mu held.
func (m *Manager) hold(hook string, paired bool) string {
	now := m.now()
	for k, p := range m.paces {
		p.left += max(0, float64(now.Sub(p.at))/float64(hookEvery)) // the clock may have been set back
		p.at = now
		if p.left >= hookBurst {
			delete(m.paces, k)
		}
	}
	key, whose := "host "+hook, "alerts"
	if paired {
		key, whose = "paired "+hook, "alerts that a paired browser made or edited"
	}
	p := m.paces[key]
	if p == nil {
		p = &pace{left: hookBurst, at: now}
		m.paces[key] = p
	}
	if p.left >= 1 {
		p.left--
		return ""
	}
	if p.said {
		return "held back"
	}
	p.said = true
	// Without the path and the rest, which are often a secret.
	where := "a webhook"
	if u, err := url.Parse(hook); err == nil && u.Host != "" {
		where = "a webhook on " + u.Scheme + "://" + u.Host
	}
	log.Printf("%s got %d messages from %s in a short time, so now it gets one every %v from them. The messages over that are held back and not sent; the alert log marks them", where, hookBurst, whose, hookEvery)
	return fmt.Sprintf("held back: this webhook got %d messages in a short time, so now it gets one every %v. Alerts marked held back weren't sent", hookBurst, hookEvery)
}

// Send sends a webhook's request with client, and follows no redirect: the address that was set is the one
// that gets the message. The answer is the redirect then.
func Send(client *http.Client, req *http.Request) (*http.Response, error) {
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c.Do(req)
}

// sendWebhook posts an alert to its webhook. The errors read like the Node app's fetch errors,
// since they end up in the log ("failed: ...").
func (m *Manager) sendWebhook(rawURL, text string, payload *backtest.Object) error {
	body, err := WebhookBody(rawURL, text, backtest.Prop(payload, "alert"), backtest.Prop(payload, "event"))
	if err != nil {
		return err
	}
	b, err := backtest.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(b))
	if err != nil {
		return errors.New("Invalid URL")
	}
	req.Header.Set("Content-Type", "application/json")
	client := m.Client
	if client == nil {
		client = &http.Client{Transport: httpx.Client.Transport}
	}
	res, err := Send(client, req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			return errors.New("The operation was aborted due to timeout")
		}
		return errors.New("fetch failed")
	}
	res.Body.Close()
	if to, err := res.Location(); err == nil && res.StatusCode >= 300 && res.StatusCode < 400 {
		// In this log and not in the alert's, which paired browsers read, and without the path and the
		// rest, which are often a secret.
		log.Printf("an alert's webhook answered HTTP %d: it has moved to another address on %s://%s. Redirects aren't followed, so give the alert the new address. Test in the Create alert dialog shows it", res.StatusCode, to.Scheme, to.Host)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("Webhook returned HTTP %d", res.StatusCode)
	}
	return nil
}
