package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
)

// ttyInput is a terminal that questions are answered on.
type ttyInput struct{ f *os.File }

// terminal is in as a terminal, nil when it is a pipe, a file or a test's reader.
func terminal(in io.Reader) *ttyInput {
	f, ok := in.(*os.File)
	if !ok || !isTerminal(f.Fd()) {
		return nil
	}
	return &ttyInput{f}
}

// ask prints prompt on out and reads one line. With hidden, what is typed isn't shown. The terminal is as it
// was when ask returns, also after Ctrl+C, which ends ctx.
func (t *ttyInput) ask(ctx context.Context, out io.Writer, prompt string, hidden bool) (string, error) {
	fmt.Fprint(out, prompt)
	if hidden {
		restore, err := echoOff(t.f.Fd())
		if err != nil {
			return "", fmt.Errorf("this terminal can't hide what is typed, so nothing was read: %w", err)
		}
		defer func() { restore(); fmt.Fprintln(out) }()
	}
	type answer struct {
		line string
		err  error
	}
	ch := make(chan answer, 1)
	go func() {
		line, err := readLine(t.f)
		ch <- answer{line, err}
	}()
	select {
	case a := <-ch:
		return a.line, a.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// readLine reads up to the end of a line, byte by byte: what is after it is the next question's.
func readLine(r io.Reader) (string, error) {
	var b strings.Builder
	one := make([]byte, 1)
	for b.Len() < 8<<10 {
		n, err := r.Read(one)
		if n == 1 {
			if one[0] == '\n' || one[0] == '\r' {
				return b.String(), nil
			}
			b.WriteByte(one[0])
		}
		if err == io.EOF {
			return b.String(), nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("that line is too long for a key")
}
