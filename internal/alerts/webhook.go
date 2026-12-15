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

	"tradecraft/internal/backtest"
	"tradecraft/internal/httpx"
)

// WebhookBody is what an alert's webhook receives, shaped for where it goes: Discord takes
// { content }, Slack and Telegram { text }, anything else gets { text, content, alert, event }.
func WebhookBody(rawURL, text string, alert, event any) (*backtest.Object, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, errors.New("Invalid URL")
	}
	host := strings.ToLower(u.Host)
	switch {
	case strings.Contains(host, "discord"):
		return backtest.NewObject("content", text), nil
	case strings.Contains(host, "slack.com"):
		return backtest.NewObject("text", text), nil
	case strings.Contains(host, "telegram.org"):
		return backtest.NewObject("text", text), nil
	}
	return backtest.NewObject("text", text, "content", text, "alert", alert, "event", event), nil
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
