package deploy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckArchiveSize(t *testing.T) {
	dir := t.TempDir()
	for name, size := range map[string]int{"Dockerfile": 20, "model.bin": 3 << 20} {
		if err := os.WriteFile(filepath.Join(dir, name), make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := createArchive(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkArchiveSize(archive, len(archive)); err != nil {
		t.Fatalf("a project at the limit was refused: %v", err)
	}
	err = checkArchiveSize(archive, len(archive)-1)
	if err == nil {
		t.Fatal("a project over the limit was accepted")
	}
	for _, want := range []string{`"model.bin" (3.0 MB unpacked)`, "Leave out what the app does not need", "storage bucket"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q is missing from: %v", want, err)
		}
	}
}
