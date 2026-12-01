package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const profileServices = "services:\n  web:\n    build: .\n    port: 3000\n    public: true\n"

func TestAppProfileAccepted(t *testing.T) {
	m, err := ParseAndValidateBytes([]byte("version: 1\nname: ' Kundportal '\nicon: ./assets/icon.png\n" + profileServices))
	if err != nil {
		t.Fatal(err)
	}
	want := AppProfile{Name: "Kundportal", NameSet: true, Icon: "assets/icon.png", IconSet: true}
	if m.AppProfile != want {
		t.Fatalf("profile = %+v, want %+v", m.AppProfile, want)
	}
}

func TestAppProfileRefusals(t *testing.T) {
	for top, want := range map[string]string{
		"name: ''\n": "The name is empty",
		"name: " + strings.Repeat("x", 81) + "\n": "at most 80",
		"name: [a]\n":                        "must be text",
		"icon: ./logo.svg\n":                 "SVG",
		"icon: ./logo.gif\n":                 "not a PNG, JPEG or WebP",
		"icon: ../icon.png\n":                "outside the source",
		"icon: /icon.png\n":                  "outside the source",
		"icon: https://x.example/icon.png\n": "not a path",
	} {
		_, err := ParseAndValidateBytes([]byte("version: 1\n" + top + profileServices))
		e, ok := err.(*Error)
		if !ok || !strings.Contains(e.Detail, want) || (e.Path != "name" && e.Path != "icon") {
			t.Errorf("%q: %v, want an error containing %q", top, err, want)
		}
	}
}

func TestCheckIcon(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("assets/icon.png", []byte("\x89PNG\r\n\x1a\n0000"))
	write("fake.png", []byte("<svg/>"))
	write("big.png", append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, maxIconBytes)...))
	for icon, want := range map[string]string{
		"./assets/icon.png": "",
		"./missing.png":     "is not in the source",
		"./fake.png":        "PNG, JPEG or WebP",
		"./big.png":         "larger than 1 MB",
	} {
		write("dibbla.yaml", []byte("version: 1\nicon: "+icon+"\n"+profileServices))
		_, err := ParseAndValidate(filepath.Join(dir, "dibbla.yaml"))
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", icon, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", icon, err, want)
		}
	}
}
