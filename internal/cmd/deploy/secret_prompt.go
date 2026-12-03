package deploy

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// errSecretPromptCancelled is returned when the person cancels the prompt
// (Ctrl-C, or Ctrl-D before anything was entered).
var errSecretPromptCancelled = errors.New("cancelled")

// readHiddenValue reads a secret's value from a terminal that the caller has
// put in raw mode, so nothing the person types or pastes is echoed. What it
// shows instead is a count of the characters received, redrawn as they arrive:
// a paste is visibly taken, and no part of the value is ever written (DIB-2029).
//
// One line by default: a single Enter ends the value. With multiline, the value
// ends at an empty line (as `secrets set` always did before DIB-2029). Either
// way the whole of a paste is kept — newlines included — so a pasted PEM key
// never leaves its later lines in the terminal for the shell to run as
// commands: inside a bracketed paste the terminal marks it, and without that an
// Enter followed by more input in the same read is a pasted newline, not a key.
//
// Enter with nothing received asks again. It returns errSecretPromptCancelled
// on Ctrl-C, or on Ctrl-D / end of input with nothing received.
func readHiddenValue(r io.Reader, w io.Writer, name string, multiline bool) (string, error) {
	// Raw mode turns off output processing: a line break is "\r\n".
	if multiline {
		fmt.Fprintf(w, "Value for %s (hidden, several lines): paste it, then press Enter on an empty line.\r\n", name)
	} else {
		fmt.Fprintf(w, "Value for %s (hidden): paste it and press Enter.\r\n", name)
		fmt.Fprintf(w, "  A value on several lines: add --multiline, or read it from a file (< key.pem).\r\n")
	}
	// Bracketed paste: the terminal wraps a paste in ESC[200~ … ESC[201~.
	// A terminal that does not know the mode ignores it.
	fmt.Fprint(w, "\x1b[?2004h")
	defer fmt.Fprint(w, "\x1b[?2004l")

	var (
		value   []byte
		inPaste bool
		notice  string // shown in place of the count until the next input
	)
	status := func() {
		// Counted as it will be saved: a line break that only ends the last
		// line is not part of the value.
		shown := bytes.TrimRight(value, "\n")
		lines := bytes.Count(shown, []byte("\n")) + 1
		var s string
		switch {
		case notice != "":
			s = notice
		case multiline && lines > 1:
			s = fmt.Sprintf("%s received, %s", plural(lines, "line"), plural(utf8.RuneCount(shown), "character"))
		default:
			s = plural(utf8.RuneCount(shown), "character") + " received"
		}
		fmt.Fprintf(w, "\r\x1b[K  %s", s)
	}
	finish := func() (string, error) {
		notice = ""
		status()
		fmt.Fprint(w, "\r\n")
		return strings.TrimSpace(string(value)), nil
	}
	cancel := func() (string, error) {
		fmt.Fprint(w, "\r\x1b[K  Cancelled — nothing was saved.\r\n")
		return "", errSecretPromptCancelled
	}
	nothingYet := func() {
		notice = "Nothing received yet: paste the value and press Enter (Ctrl-C to cancel)."
	}

	status()
	buf := make([]byte, 4096)
	var esc []byte // an escape sequence being read, from its ESC
	for {
		n, err := r.Read(buf)
		chunk := buf[:n]
		if n > 0 {
			notice = ""
		}
		for i := 0; i < len(chunk); i++ {
			b := chunk[i]
			if esc != nil {
				esc = append(esc, b)
				switch {
				case len(esc) == 2 && b != '[' && b != 'O':
					esc = nil // Alt+key: ignored
				case len(esc) == 3 && esc[1] == 'O':
					esc = nil // SS3 (F1–F4, some arrow keys): ignored
				case len(esc) > 2 && esc[1] == '[' && b >= 0x40 && b <= 0x7e:
					switch string(esc[2:]) {
					case "200~":
						inPaste = true
					case "201~":
						inPaste = false
					}
					esc = nil // other CSI sequences (arrow keys …): ignored
				}
				continue
			}
			if b == 0x1b {
				esc = []byte{b}
				continue
			}
			if inPaste {
				switch b {
				case '\r':
					if i+1 < len(chunk) && chunk[i+1] == '\n' {
						i++
					}
					value = append(value, '\n')
				default:
					value = append(value, b)
				}
				continue
			}
			switch b {
			case 0x03: // Ctrl-C
				return cancel()
			case 0x04: // Ctrl-D
				if len(bytes.TrimSpace(value)) == 0 {
					return cancel()
				}
				return finish()
			case 0x7f, 0x08: // Backspace
				if _, size := utf8.DecodeLastRune(value); size > 0 {
					value = value[:len(value)-size]
				}
			case 0x15: // Ctrl-U
				value = value[:0]
			case '\r', '\n':
				if b == '\r' && i+1 < len(chunk) && chunk[i+1] == '\n' {
					i++
				}
				if i+1 < len(chunk) {
					// More input in the same read: a paste the terminal did
					// not bracket. Its line break is part of the value.
					value = append(value, '\n')
					continue
				}
				if len(bytes.TrimSpace(value)) == 0 {
					value = value[:0]
					nothingYet()
					continue
				}
				if !multiline || bytes.HasSuffix(value, []byte("\n")) {
					return finish()
				}
				value = append(value, '\n')
			default:
				if b < 0x20 && b != '\t' {
					continue // other control keys
				}
				value = append(value, b)
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				fmt.Fprint(w, "\r\n")
				return "", err
			}
			if len(bytes.TrimSpace(value)) == 0 {
				return cancel()
			}
			return finish()
		}
		status()
	}
}
