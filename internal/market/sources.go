package market

import "time"

// The rows of GET /api/sources: every provider that takes a key, as Settings › Data shows it.

// SourceRow is one provider that takes a key.
type SourceRow struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Group        string        `json:"group"` // "us-stock", "in-stock", "forex", "crypto" or "economics"
	Adds         string        `json:"adds"`
	SignUp       string        `json:"signUp,omitempty"`
	Fields       []SourceField `json:"fields"`
	State        string        `json:"state"`
	Message      string        `json:"message,omitempty"`
	Until        *time.Time    `json:"until,omitempty"`
	Usage        SourceUsage   `json:"usage"`
	PerKey       bool          `json:"perKey,omitempty"` // another install on the same key shares the limits
	PersonalOnly bool          `json:"personalOnly,omitempty"`
	Attribution  string        `json:"attribution,omitempty"`
	Login        *SourceLogin  `json:"login,omitempty"`
}

// SourceField is one field of a key. Masked is the value as it may be shown, "" when it isn't set: the first
// two and last four characters of a key, a setting as it is.
type SourceField struct {
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	Secret  bool     `json:"secret"`
	Options []string `json:"options,omitempty"`
	Masked  string   `json:"masked"`
	From    string   `json:"from,omitempty"` // "env", "store", "file" (secrets.json) or "feeds.json"
	Env     string   `json:"env"`            // the variable that sets it
}

// SourceUsage is what was asked of a source today and this month, and its limits.
type SourceUsage struct {
	Today  int           `json:"today"`
	Month  int           `json:"month"`
	Limits []SourceLimit `json:"limits"`
}

// SourceLimit is one limit as the provider has it: n of what per seconds.
type SourceLimit struct {
	N    int    `json:"n"`
	Per  int64  `json:"per"`
	What string `json:"what"` // "requests", "bytes" or "symbols"
}

// SourceLogin is a provider's daily login.
type SourceLogin struct {
	Kind     string     `json:"kind"` // "browser": log in on the provider's page; "code": type today's code
	Redirect string     `json:"redirect,omitempty"`
	Expires  *time.Time `json:"expires,omitempty"`
}

// PairedBrowser is a browser on another machine that the host has paired, as Settings › Data lists them.
type PairedBrowser struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	LastSeen time.Time `json:"lastSeen,omitzero"`
}
