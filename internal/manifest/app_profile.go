package manifest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// The app's name and icon in dibbla.yaml: top-level name: and icon:. A
// deploy sets them once it has rolled out and locks them in every other
// channel until the key is removed. These are the rules the platform applies
// that need no server; it also checks the picture's size in pixels, which
// this local check leaves to it.

const (
	maxAppNameLength = 80
	maxIconBytes     = 1 << 20
)

// AppProfile is what the manifest says about the app's name and icon.
type AppProfile struct {
	Name    string
	NameSet bool
	Icon    string // cleaned, relative to dibbla.yaml
	IconSet bool
}

func topLevel(data []byte, key string) *yaml.Node {
	var root yaml.Node
	if yaml.Unmarshal(data, &root) != nil || root.Kind != yaml.DocumentNode || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil
	}
	doc := root.Content[0]
	for i := 0; i+1 < len(doc.Content); i += 2 {
		if doc.Content[i].Value == key {
			return doc.Content[i+1]
		}
	}
	return nil
}

func readAppProfile(data []byte) (AppProfile, error) {
	var p AppProfile
	if n := topLevel(data, "name"); n != nil {
		p.NameSet = true
		if n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
			return p, &Error{Code: ErrCodeManifestInvalid, Path: "name", Detail: "name: must be text, e.g. name: Customer portal"}
		}
		name := strings.TrimSpace(n.Value)
		switch {
		case name == "":
			return p, &Error{Code: ErrCodeManifestInvalid, Path: "name", Detail: "name: is empty. Give the app a name, or remove name: to set the name in Dibbla instead."}
		case !utf8.ValidString(name):
			return p, &Error{Code: ErrCodeManifestInvalid, Path: "name", Detail: "name: The app name must be valid text."}
		case utf8.RuneCountInString(name) > maxAppNameLength:
			return p, &Error{Code: ErrCodeManifestInvalid, Path: "name", Detail: fmt.Sprintf("name: The app name can be at most %d characters (it is %d).", maxAppNameLength, utf8.RuneCountInString(name))}
		}
		for _, r := range name {
			if unicode.IsControl(r) || (r >= '‪' && r <= '‮') || (r >= '⁦' && r <= '⁩') || r == ' ' || r == ' ' {
				return p, &Error{Code: ErrCodeManifestInvalid, Path: "name", Detail: "name: The app name cannot contain line breaks, tabs or other control characters."}
			}
		}
		p.Name = name
	}
	if n := topLevel(data, "icon"); n != nil {
		p.IconSet = true
		if n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
			return p, &Error{Code: ErrCodeManifestInvalid, Path: "icon", Detail: "icon: must be a path, e.g. icon: ./assets/icon.png"}
		}
		icon, err := cleanIconPath(n.Value)
		if err != nil {
			return p, &Error{Code: ErrCodeManifestInvalid, Path: "icon", Detail: err.Error()}
		}
		p.Icon = icon
	}
	return p, nil
}

func cleanIconPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", errors.New("icon: is empty. Give the path to a PNG, JPEG or WebP picture in the source, e.g. ./assets/icon.png, or remove icon: to set the icon in Dibbla instead.")
	}
	if strings.Contains(p, "://") || strings.HasPrefix(p, "data:") {
		return "", fmt.Errorf("icon: %s is not a path. Put the picture in the source and give its path, e.g. ./assets/icon.png.", p)
	}
	if strings.Contains(p, `\`) {
		return "", fmt.Errorf("icon: %s must use forward slashes, e.g. ./assets/icon.png.", p)
	}
	cleaned := pathpkg.Clean(p)
	if pathpkg.IsAbs(p) || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("icon: %s is outside the source. The picture must be in the folder you deploy, at a path relative to dibbla.yaml.", p)
	}
	switch ext := strings.ToLower(pathpkg.Ext(cleaned)); {
	case ext == ".svg" || ext == ".svgz":
		return "", fmt.Errorf("icon: %s is an SVG, which can't be used as an app icon (it can carry script). Use a PNG, JPEG or WebP picture.", p)
	case ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".webp":
		return "", fmt.Errorf("icon: %s is not a PNG, JPEG or WebP picture. Use one of those file types.", p)
	}
	return cleaned, nil
}

// CheckIcon reads the picture icon: names, relative to root (the folder
// dibbla.yaml is in): it must be there, inside the folder, at most 1 MB and
// a PNG, JPEG or WebP by its bytes. No icon: is no check.
func CheckIcon(m *Manifest, root string) error {
	if m == nil || !m.AppProfile.IconSet || m.AppProfile.Icon == "" {
		return nil
	}
	shown := "./" + m.AppProfile.Icon
	fail := func(format string, args ...any) error {
		return &Error{Code: ErrCodeManifestInvalid, Path: "icon", Detail: fmt.Sprintf(format, args...)}
	}
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fail("icon: %s could not be read.", shown)
	}
	real, err := filepath.EvalSymlinks(filepath.Join(rootReal, filepath.FromSlash(m.AppProfile.Icon)))
	if errors.Is(err, os.ErrNotExist) {
		return fail("icon: %s is not in the source. Add the picture at that path, or fix the path in dibbla.yaml.", shown)
	}
	if err != nil {
		return fail("icon: %s could not be read.", shown)
	}
	if rel, err := filepath.Rel(rootReal, real); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fail("icon: %s is outside the source (it links to a file outside the folder you deploy).", shown)
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		return fail("icon: %s is not a file.", shown)
	}
	if info.Size() > maxIconBytes {
		return fail("icon: %s is larger than 1 MB. Use a smaller picture.", shown)
	}
	f, err := os.Open(real)
	if err != nil {
		return fail("icon: %s could not be read.", shown)
	}
	defer f.Close()
	head := make([]byte, 12)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	png := bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n"))
	jpeg := bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF})
	webp := len(head) >= 12 && string(head[0:4]) == "RIFF" && string(head[8:12]) == "WEBP"
	if !png && !jpeg && !webp {
		return fail("icon: %s: Use a PNG, JPEG or WebP picture. Other file types, such as SVG, can’t be used.", shown)
	}
	return nil
}
