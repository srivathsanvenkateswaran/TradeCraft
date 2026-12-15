package autostart

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// This file is what the entries are made of and read back from. It has no system in it, so every system's
// format is tested on every system.

// plist is the LaunchAgent's file: the label, the executable alone as the program's arguments, run at login,
// as an interactive process (it has a window).
func plist(exe string) []byte {
	var esc bytes.Buffer
	xml.EscapeText(&esc, []byte(exe))
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + ID + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + esc.String() + `</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>ProcessType</key>
	<string>Interactive</string>
</dict>
</plist>
`)
}

// plistProgram is the label and the first of the program's arguments of a LaunchAgent's file.
func plistProgram(b []byte) (label, exe string, err error) {
	dec := xml.NewDecoder(bytes.NewReader(b))
	var key string
	inArgs, haveExe := false, false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return label, exe, nil
		}
		if err != nil {
			return "", "", err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "key":
			if err := dec.DecodeElement(&key, &se); err != nil {
				return "", "", err
			}
			inArgs = false
		case "array":
			inArgs = key == "ProgramArguments"
		case "string":
			var s string
			if err := dec.DecodeElement(&s, &se); err != nil {
				return "", "", err
			}
			switch {
			case key == "Label" && label == "":
				label = s
			case inArgs && !haveExe:
				exe, haveExe = s, true
			}
		}
	}
}

// desktopEntry is the autostart file of the freedesktop.org specification: a launcher that the session
// starts at login, with Exec quoted for it. Its icon is the one the packages install under the bundle id;
// where none is installed (the tarball, the AppImage) a session shows its generic one.
func desktopEntry(exe string) []byte {
	return []byte("[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=" + Name + "\n" +
		"Exec=" + quoteExec(exe) + "\n" +
		"Icon=" + ID + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n")
}

// quoteExec is exe as one quoted argument of an Exec line, as the Desktop Entry specification has it. Two
// passes of escaping apply when a file is read: first the string escapes of any value (\\ is one backslash), and
// then, inside the quotes of an Exec argument, a backslash before ", `, $ or \ takes that character
// literally. So what the second pass reads as \" is written \\" in the file, and a literal backslash, which
// the second pass wants as \\, is written as four. A % is doubled, which Exec reads as a field code otherwise.
func quoteExec(exe string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range exe {
		switch r {
		case '"', '`', '$':
			b.WriteString(`\\`)
			b.WriteRune(r)
		case '\\':
			b.WriteString(`\\\\`)
		case '%':
			b.WriteString("%%")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// desktopExec is the first argument of the Exec line of an autostart file, and whether the file has one.
func desktopExec(b []byte) (string, bool) {
	for _, line := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "Exec="); ok {
			return unquoteExec(v)
		}
	}
	return "", false
}

// unstring is the first pass of reading a value: \s, \n, \t, \r and \\ are a space, a newline, a tab, a
// carriage return and a backslash. Another backslash stays.
func unstring(v string) string {
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' && i+1 < len(v) {
			if r, ok := map[byte]string{'s': " ", 'n': "\n", 't': "\t", 'r': "\r", '\\': "\\"}[v[i+1]]; ok {
				b.WriteString(r)
				i++
				continue
			}
		}
		b.WriteByte(v[i])
	}
	return b.String()
}

// unquoteExec is the first argument of an Exec value, as quoteExec wrote it, or a bare word.
func unquoteExec(v string) (string, bool) {
	v = unstring(v)
	var b strings.Builder
	if !strings.HasPrefix(v, `"`) {
		first, _, _ := strings.Cut(v, " ")
		return strings.ReplaceAll(first, "%%", "%"), first != ""
	}
	rs := []rune(v[1:])
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; {
		case r == '"':
			return b.String(), true
		case r == '\\' && i+1 < len(rs) && strings.ContainsRune("\"`$\\", rs[i+1]):
			b.WriteRune(rs[i+1])
			i++
		case r == '%' && i+1 < len(rs) && rs[i+1] == '%':
			b.WriteByte('%')
			i++
		default:
			b.WriteRune(r)
		}
	}
	return "", false // no closing quote
}

// runValue is the Run key's value: the path in quotes, as Windows reads a command line with spaces in it.
func runValue(exe string) string { return `"` + exe + `"` }

// runExe is the executable that a Run value names: the first word, or the first quoted string.
func runExe(v string) string {
	v = strings.TrimSpace(v)
	if rest, ok := strings.CutPrefix(v, `"`); ok {
		first, _, _ := strings.Cut(rest, `"`)
		return first
	}
	return v // an unquoted value is one path as far as this app is concerned: we never write one
}
