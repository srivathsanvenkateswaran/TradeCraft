package server_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tradecraft/internal/server"
)

func TestHubClose(t *testing.T) {
	h := server.NewHub()
	srv := httptest.NewServer(h)
	defer srv.Close()
	client := &http.Client{Timeout: 5 * time.Second}
	open := func() io.ReadCloser {
		t.Helper()
		res, err := client.Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		return res.Body
	}
	before := open()
	h.Close()
	h.Close()
	for name, body := range map[string]io.ReadCloser{"open before": before, "opened after": open()} {
		if _, err := io.ReadAll(body); err != nil {
			t.Errorf("a stream %s Close didn't end: %v", name, err)
		}
		body.Close()
	}
}
