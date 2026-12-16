package webclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"

	"tradecraft/internal/desktop/shell"
)

// What the indicator editor asks of the server in a page: the custom indicators' files over today's routes.
// A save and a delete are the host's alone (the server answers a paired browser's with its own sentence).

// Custom is the custom indicators of the server the page came from.
func (c *Client) Custom() shell.Custom { return clientCustom{c} }

type clientCustom struct{ c *Client }

// List is GET /api/custom: the files' names, in their order.
func (cu clientCustom) List(ctx context.Context) ([]string, error) {
	var list []struct {
		File string `json:"file"`
	}
	if err := cu.c.get(ctx, "/api/custom", nil, &list); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(list))
	for _, e := range list {
		names = append(names, e.File)
	}
	slices.Sort(names)
	return names, nil
}

// Read is GET /custom/<file>, the file's text as the server serves it to today's browser version.
func (cu clientCustom) Read(ctx context.Context, name string) (string, error) {
	status, body, err := cu.c.Fetch.Do(ctx, Request{Method: "GET", Path: "/custom/" + url.PathEscape(name)})
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", err
	}
	if status < 200 || status > 299 {
		return "", errors.New("Couldn't read " + name + ": " + errorText(status, body))
	}
	return string(body), nil
}

// Save is POST /api/custom with { name, code }: the server names the file by the name's slug, and its error
// for a file that doesn't load is the message with the line.
func (cu clientCustom) Save(ctx context.Context, name, code string) error {
	body, err := json.Marshal(map[string]string{"name": name, "code": code})
	if err != nil {
		return err
	}
	var raw json.RawMessage
	return cu.c.post(ctx, "/api/custom", body, &raw)
}

// Delete is DELETE /api/custom/<file>.
func (cu clientCustom) Delete(ctx context.Context, name string) error {
	var raw json.RawMessage
	return cu.c.do(ctx, Request{Method: "DELETE", Path: "/api/custom/" + url.PathEscape(name)}, &raw)
}

// Changed is nothing in a page: the server's "indicators" event tells the shell (IndicatorsChanged) of
// every save, delete and change on disk, and the editor looks at its file again then.
func (clientCustom) Changed(func(name string)) (stop func()) { return func() {} }
