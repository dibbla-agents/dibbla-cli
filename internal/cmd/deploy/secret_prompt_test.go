package deploy

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

// chunks is a terminal: each Read returns the next chunk, as a terminal hands
// over what has arrived — a keypress, or a whole paste at once.
type chunks []string

func (c *chunks) Read(p []byte) (int, error) {
	if len(*c) == 0 {
		return 0, io.EOF
	}
	n := copy(p, (*c)[0])
	(*c)[0] = (*c)[0][n:]
	if (*c)[0] == "" {
		*c = (*c)[1:]
	}
	return n, nil
}

func askHidden(t *testing.T, multiline bool, in ...string) (string, string, error) {
	t.Helper()
	c := chunks(in)
	var w bytes.Buffer
	v, err := readHiddenValue(&c, &w, "TLS_KEY", multiline)
	return v, w.String(), err
}

const pem = "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASC\n-----END PRIVATE KEY-----"

func TestHiddenValue_OneEnterSaves(t *testing.T) {
	v, out, err := askHidden(t, false, setValue, "\r", "echo should-not-be-read\r")
	if err != nil || v != setValue {
		t.Fatalf("value %q, err %v", v, err)
	}
	if strings.Contains(out, setValue) || strings.Contains(out, "should-not") {
		t.Errorf("the value reached the terminal:\n%q", out)
	}
	for _, w := range []string{"Value for TLS_KEY (hidden): paste it and press Enter.", "--multiline", "< key.pem", "29 characters received"} {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%q", w, out)
		}
	}
}

// The count grows as input arrives, so a paste is visibly taken.
func TestHiddenValue_CountsAsItArrives(t *testing.T) {
	_, out, _ := askHidden(t, false, "abc", "de", "\x7f", "\r")
	for _, w := range []string{"3 characters received", "5 characters received", "4 characters received"} {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%q", w, out)
		}
	}
}

func TestHiddenValue_EmptyEnterAsksAgain(t *testing.T) {
	v, out, err := askHidden(t, false, "\r", "  \r", "key", "\r")
	if err != nil || v != "key" {
		t.Fatalf("value %q, err %v", v, err)
	}
	if !strings.Contains(out, "Nothing received yet: paste the value and press Enter (Ctrl-C to cancel).") {
		t.Errorf("no notice:\n%q", out)
	}
}

func TestHiddenValue_CtrlCAndEmptyEOFCancel(t *testing.T) {
	for _, in := range [][]string{{"abc", "\x03"}, {"\x04"}, {}} {
		v, out, err := askHidden(t, false, in...)
		if !errors.Is(err, errSecretPromptCancelled) || v != "" {
			t.Errorf("%q: value %q, err %v", in, v, err)
		}
		if !strings.Contains(out, "Cancelled — nothing was saved.") {
			t.Errorf("%q: %q", in, out)
		}
	}
}

// A paste on several lines is kept whole in one-line mode too, so none of its
// lines is left in the terminal for the shell to run: bracketed …
func TestHiddenValue_BracketedPasteKeepsItsLines(t *testing.T) {
	v, out, err := askHidden(t, false, "\x1b[200~"+strings.ReplaceAll(pem, "\n", "\r\n")+"\r\n\x1b[201~", "\r")
	if err != nil || v != pem {
		t.Fatalf("value %q, err %v", v, err)
	}
	if strings.Contains(out, "MIIEvQ") {
		t.Error("the key reached the terminal")
	}
	if !strings.HasPrefix(out[strings.Index(out, "\x1b[?2004h"):], "\x1b[?2004h") || !strings.HasSuffix(out, "\x1b[?2004l") {
		t.Errorf("bracketed paste not switched on and off:\n%q", out)
	}
}

// … or not: Enter followed by more input in the same read is a pasted newline.
func TestHiddenValue_UnbracketedPasteKeepsItsLines(t *testing.T) {
	v, _, err := askHidden(t, false, strings.ReplaceAll(pem, "\n", "\r"), "\r")
	if err != nil || v != pem {
		t.Fatalf("value %q, err %v", v, err)
	}
}

func TestHiddenValue_MultilineEndsAtAnEmptyLine(t *testing.T) {
	lines := strings.Split(pem, "\n")
	v, out, err := askHidden(t, true, lines[0], "\r", lines[1], "\r", lines[2], "\r", "\r", "echo should-not-be-read\r")
	if err != nil || v != pem {
		t.Fatalf("value %q, err %v", v, err)
	}
	for _, w := range []string{"(hidden, several lines): paste it, then press Enter on an empty line.", "3 lines received"} {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%q", w, out)
		}
	}
	// A paste ending in a newline needs one more Enter.
	v, _, err = askHidden(t, true, strings.ReplaceAll(pem, "\n", "\r")+"\r", "\r")
	if err != nil || v != pem {
		t.Fatalf("pasted: value %q, err %v", v, err)
	}
}

func TestHiddenValue_IgnoresArrowKeys(t *testing.T) {
	v, _, err := askHidden(t, false, "ab", "\x1b[D", "\x1bOA", "c\r")
	if err != nil || v != "abc" {
		t.Fatalf("value %q, err %v", v, err)
	}
}

func TestHiddenValue_CountsCharactersNotBytes(t *testing.T) {
	v, out, _ := askHidden(t, false, "åäö", "\r")
	if v != "åäö" || !strings.Contains(out, "3 characters received") {
		t.Errorf("value %q:\n%q", v, out)
	}
}
