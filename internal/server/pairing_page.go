package server

import (
	"bytes"
	"html/template"
	"net/http"
	"strconv"
	"time"
)

// pairPolicy is the pairing pages' Content-Security-Policy: no script at all, the page's own style, forms
// to this server only, and no other website's frame around it.
const pairPolicy = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

type pairView struct {
	Title, Next, Error string
	Host               bool // the host's page
	Paired             bool // a paired browser's page
	Code, Until        string
	Browsers           []pairRow
	PausedAll          string   // pairing is paused for everyone until then
	PausedAddresses    []string // "10.0.0.5 until 14:05"
	HostPairing        bool     // -host-pairing: the host's page offers a host code
	HostCode           string   // the host code while it is good
	HostUntil          string
}

type pairRow struct {
	ID, Name, Address, Paired, LastSeen string
	Host                                bool // paired with the host code
}

func formPage(next, errMsg string) pairView {
	return pairView{Title: "Pair this browser", Next: next, Error: errMsg}
}

func pairedPage(next string) pairView {
	return pairView{Title: "This browser is paired", Next: next, Paired: true}
}

func hostPage(code string, until time.Time, list []Browser, pauses []Pause, now time.Time) pairView {
	v := pairView{Title: "Pair a browser", Host: true, Code: code, Until: until.Local().Format("15:04")}
	for _, p := range pauses {
		if p.Address == "" {
			v.PausedAll = p.Until.Local().Format("15:04")
		} else {
			v.PausedAddresses = append(v.PausedAddresses, p.Address+" until "+p.Until.Local().Format("15:04"))
		}
	}
	for _, b := range list {
		v.Browsers = append(v.Browsers, pairRow{ID: b.ID, Name: b.Name, Address: b.Address, Host: b.Host,
			Paired: b.Paired.Local().Format("Jan 2, 2006"), LastSeen: ago(now.Sub(b.LastSeen))})
	}
	return v
}

// ago is "just now", "5 minutes ago", "3 days ago".
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural2(int(d/time.Minute), "minute") + " ago"
	case d < 48*time.Hour:
		return plural2(int(d/time.Hour), "hour") + " ago"
	}
	return plural2(int(d/(24*time.Hour)), "day") + " ago"
}

func plural2(n int, unit string) string { return strconv.Itoa(n) + " " + unit + plural(n) }

func pairPage(w http.ResponseWriter, status int, v pairView) {
	var buf bytes.Buffer
	if err := pairTmpl.Execute(&buf, v); err != nil {
		sendText(w, 500, err.Error())
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", pairPolicy)
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	// same-origin, not no-referrer: under no-referrer a browser sends "Origin: null" with the forms' posts,
	// which sameOrigin refuses. Other sites still get no referrer.
	h.Set("Referrer-Policy", "same-origin")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

// The look is TradingView's sign-in dialog: one card on the chart's background, the blue button.
var pairTmpl = template.Must(template.New("pair").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="same-origin">
<title>{{.Title}} · TradeCraft</title>
<link rel="icon" href="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E%3Crect width='32' height='32' rx='7' fill='%232962ff'/%3E%3Cg fill='white'%3E%3Crect x='6' y='6' width='20' height='4.5' rx='1.5'/%3E%3Crect x='15' y='9' width='2' height='18' rx='1'/%3E%3Crect x='12' y='14' width='8' height='8' rx='1.5'/%3E%3C/g%3E%3C/svg%3E">
<style>
:root{--bg:#131722;--card:#1e222d;--line:#2a2e39;--text:#d1d4dc;--muted:#787b86;--accent:#2962ff;--accent-hover:#1e53e5;--down:#f23645;--input:#131722;color-scheme:dark}
@media (prefers-color-scheme:light){:root{--bg:#f0f3fa;--card:#fff;--line:#e0e3eb;--text:#131722;--muted:#6a6d78;--down:#f23645;--input:#fff;color-scheme:light}}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:24px 16px;background:var(--bg);color:var(--text);
font:14px/1.5 -apple-system,BlinkMacSystemFont,"Trebuchet MS",Roboto,Ubuntu,sans-serif}
.card{width:100%;max-width:{{if .Host}}560px{{else}}400px{{end}};background:var(--card);border:1px solid var(--line);border-radius:8px;padding:32px;box-shadow:0 2px 12px rgba(0,0,0,.2)}
.brand{display:flex;align-items:center;gap:10px;font-size:18px;font-weight:600;margin-bottom:24px}
h1{font-size:20px;font-weight:600;margin:0 0 8px}
p{margin:0 0 16px;color:var(--muted)}
label{display:block;font-size:13px;margin-bottom:6px}
input[type=text]{width:100%;height:44px;padding:0 12px;border:1px solid var(--line);border-radius:6px;background:var(--input);color:var(--text);
font:600 20px/1 ui-monospace,Menlo,Consolas,monospace;letter-spacing:.15em;text-transform:uppercase;text-align:center}
input[type=text]:focus{outline:none;border-color:var(--accent)}
button,.button{display:inline-flex;align-items:center;justify-content:center;height:40px;padding:0 20px;border:0;border-radius:6px;background:var(--accent);color:#fff;
font:600 14px/1 inherit;font-family:inherit;text-decoration:none;cursor:pointer}
button:hover,.button:hover{background:var(--accent-hover)}
.wide{width:100%;margin-top:16px}
.quiet{background:transparent;color:var(--text);border:1px solid var(--line)}
.quiet:hover{background:var(--line)}
.small{height:28px;padding:0 12px;font-size:13px}
.error{color:var(--down);margin:12px 0 0}
.code{font:600 32px/1.2 ui-monospace,Menlo,Consolas,monospace;letter-spacing:.12em;padding:16px;text-align:center;border:1px dashed var(--line);border-radius:6px;margin:0 0 8px;color:var(--text)}
table{width:100%;border-collapse:collapse;margin:8px 0 16px;font-size:13px}
th{text-align:left;font-weight:500;color:var(--muted);padding:6px 8px 6px 0;border-bottom:1px solid var(--line)}
td{padding:8px 8px 8px 0;border-bottom:1px solid var(--line);vertical-align:middle}
td form{margin:0;text-align:right}
h2{font-size:15px;font-weight:600;margin:24px 0 4px}
.paused{margin:0 0 16px}.paused .error{margin:0 0 8px}
.row{display:flex;gap:8px;flex-wrap:wrap;margin-top:16px}
.tag{display:inline-block;margin-left:6px;padding:0 6px;border-radius:4px;background:var(--accent);color:#fff;font-size:11px;font-weight:600;line-height:18px}
@media (max-width:480px){.card{padding:24px 16px}th:nth-child(3),td:nth-child(3){display:none}}
</style>
</head>
<body>
<main class="card">
<div class="brand"><svg viewBox="0 0 32 32" width="28" height="28" aria-hidden="true"><rect width="32" height="32" rx="7" fill="#2962ff"/><g fill="#fff"><rect x="6" y="6" width="20" height="4.5" rx="1.5"/><rect x="15" y="9" width="2" height="18" rx="1"/><rect x="12" y="14" width="8" height="8" rx="1.5"/></g></svg>TradeCraft</div>
{{if .Host}}
<h1>Pair a browser on another machine</h1>
{{if .Error}}<p class="error" role="alert">{{.Error}}</p>{{end}}
<p>Open TradeCraft's address in the other machine's browser and type this code. It pairs one browser and is valid until {{.Until}}.</p>
<div class="code">{{.Code}}</div>
{{if or .PausedAll .PausedAddresses}}<div class="paused">
{{if .PausedAll}}<p class="error">Pairing is paused for everyone until {{.PausedAll}}: there were too many wrong codes.</p>{{end}}
{{if .PausedAddresses}}<p class="error">Paused after wrong codes:{{range .PausedAddresses}} {{.}};{{end}}</p>{{end}}
<form method="post" action="/pair/resume"><button class="quiet" type="submit">Resume pairing</button></form></div>{{end}}
<p>The code crosses the network as plain text unless TradeCraft is behind HTTPS, so pair on a network you trust.</p>
{{if .HostPairing}}<h2>This computer's own browser</h2>
{{if .HostCode}}<p>When a browser on this computer can't open TradeCraft as localhost (in Docker, say), type this host code on its pairing page instead. It pairs that browser as this computer's own: it may enter keys, change custom indicators and pair others. It pairs one browser and is valid until {{.HostUntil}}.</p>
<div class="code">{{.HostCode}}</div>
{{else}}<p>When a browser on this computer can't open TradeCraft as localhost (in Docker, say), it pairs with a host code, which makes it this computer's own: it may enter keys, change custom indicators and pair others.</p>
<form method="post" action="/pair/host-code"><button class="quiet" type="submit">Make a host code</button></form>{{end}}{{end}}
<h2>Paired browsers</h2>
{{if .Browsers}}
<table>
<tr><th>Browser</th><th>Address</th><th>Paired</th><th>Last seen</th><th></th></tr>
{{range .Browsers}}<tr><td>{{.Name}}{{if .Host}}<span class="tag">Host</span>{{end}}<br><small>{{.ID}}</small></td><td>{{.Address}}</td><td>{{.Paired}}</td><td>{{.LastSeen}}</td>
<td><form method="post" action="/pair/revoke"><input type="hidden" name="id" value="{{.ID}}"><button class="small quiet" type="submit">Revoke</button></form></td></tr>
{{end}}
</table>
<form method="post" action="/pair/revoke"><input type="hidden" name="id" value="all"><button class="quiet" type="submit">Revoke all</button></form>
{{else}}
<p>No browser is paired.</p>
{{end}}
<div class="row"><a class="button quiet" href="/">Back to TradeCraft</a></div>
{{else if .Paired}}
<h1>This browser is paired</h1>
<p>It can use TradeCraft on this machine until it is unpaired here or revoked on the host.</p>
<div class="row"><a class="button" href="{{.Next}}">Open TradeCraft</a>
<form method="post" action="/pair/unpair"><button class="quiet" type="submit">Unpair this browser</button></form></div>
{{else}}
<h1>Pair this browser</h1>
<p>This TradeCraft runs on another machine. Type the pairing code it shows: in the terminal where it was started, or at <b>http://localhost:&lt;port&gt;/pair</b> on that machine.</p>
<form method="post" action="/pair">
<input type="hidden" name="next" value="{{.Next}}">
<label for="code">Pairing code</label>
<input type="text" id="code" name="code" autocomplete="one-time-code" autocapitalize="characters" spellcheck="false" maxlength="16" placeholder="XXXX-XXXX" required autofocus>
{{if .Error}}<p class="error" role="alert">{{.Error}}</p>{{end}}
<button class="wide" type="submit">Pair</button>
</form>
{{end}}
</main>
</body>
</html>
`))
