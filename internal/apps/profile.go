package apps

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// The app profile (DIB-2060, epic DIB-2052): an app's app name and app
// icon, beside its alias. deploy-api serves it under
// /deployments/{alias}/profile; the lock rule (dibbla.yaml sets the field,
// no other channel may change it) is the server's and answers 409
// APP_NAME_SET_IN_MANIFEST / APP_ICON_SET_IN_MANIFEST.

// AppProfile mirrors GET /deployments/{alias}/profile.
type AppProfile struct {
	Alias             string     `json:"alias"`
	DisplayName       string     `json:"display_name"`
	DisplayNameSource string     `json:"display_name_source,omitempty"`
	NameLocked        bool       `json:"name_locked"`
	NameUpdatedBy     string     `json:"name_updated_by,omitempty"`
	NameUpdatedAt     *time.Time `json:"name_updated_at,omitempty"`
	IconURL           string     `json:"icon_url,omitempty"`
	IconSource        string     `json:"icon_source,omitempty"`
	IconLocked        bool       `json:"icon_locked"`
	IconUpdatedBy     string     `json:"icon_updated_by,omitempty"`
	IconUpdatedAt     *time.Time `json:"icon_updated_at,omitempty"`
	// Login is the Sign-in appearance (DIB-2084).
	Login LoginAppearance `json:"login"`
}

// The server's codes for a field dibbla.yaml sets.
const (
	CodeAppNameSetInManifest = "APP_NAME_SET_IN_MANIFEST"
	CodeAppIconSetInManifest = "APP_ICON_SET_IN_MANIFEST"
)

// MaxIconBytes is the largest app icon the server accepts (1 MB).
const MaxIconBytes = 1 << 20

func profileURL(apiURL, alias string) string {
	return fmt.Sprintf("%s/api/deploy/deployments/%s/profile", strings.TrimSuffix(apiURL, "/"), alias)
}

func decodeProfile(status int, body []byte, err error) (*AppProfile, error) {
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, statusError(status, body)
	}
	var p AppProfile
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, fmt.Errorf("decode response: %w (body=%s)", err, string(body))
	}
	return &p, nil
}

// GetProfile reads the app's name and icon with their lock state.
func GetProfile(apiURL, apiToken, alias string) (*AppProfile, error) {
	return decodeProfile(doChecksRequest(http.MethodGet, profileURL(apiURL, alias), apiToken, nil))
}

// SetAppName sets the app name; "" removes it.
func SetAppName(apiURL, apiToken, alias, name string) (*AppProfile, error) {
	return decodeProfile(doChecksRequest(http.MethodPut, profileURL(apiURL, alias)+"/name", apiToken,
		map[string]string{"display_name": name}))
}

// RemoveAppIcon removes the app icon; the app is shown with its fallback again.
func RemoveAppIcon(apiURL, apiToken, alias string) (*AppProfile, error) {
	return decodeProfile(doChecksRequest(http.MethodDelete, profileURL(apiURL, alias)+"/icon", apiToken, nil))
}

// SetAppIcon uploads data (already checked by ReadIconFile) as the app icon.
// The body is the picture itself; the server reads its type from the bytes.
func SetAppIcon(apiURL, apiToken, alias string, data []byte) (*AppProfile, error) {
	req, err := http.NewRequest(http.MethodPut, profileURL(apiURL, alias)+"/icon", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	return decodeProfile(resp.StatusCode, raw, nil)
}

// IconFileError is a refusal of an icon file before anything is uploaded.
type IconFileError struct{ Message string }

func (e *IconFileError) Error() string { return e.Message }

// ReadIconFile reads path and refuses, before upload, what the server would
// refuse by type or size: only PNG, JPEG or WebP (read from the bytes, not
// the file name) of at most 1 MB. The server still decides the rest (that
// it really decodes, and is at least 64 × 64 pixels).
func ReadIconFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, &IconFileError{fmt.Sprintf("%s: no such file", path)}
		}
		return nil, &IconFileError{fmt.Sprintf("%s: %v", path, err)}
	}
	if info.IsDir() {
		return nil, &IconFileError{fmt.Sprintf("%s is a directory; give the path to a PNG, JPEG or WebP picture", path)}
	}
	if info.Size() > MaxIconBytes {
		return nil, &IconFileError{fmt.Sprintf("%s is %s; the app icon can be at most 1 MB. Choose a smaller picture.", path, humanBytes(info.Size()))}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &IconFileError{fmt.Sprintf("%s: %v", path, err)}
	}
	if len(data) == 0 {
		return nil, &IconFileError{fmt.Sprintf("%s is empty; choose a picture to upload", path)}
	}
	switch IconType(data) {
	case "png", "jpeg", "webp":
		return data, nil
	case "svg":
		return nil, &IconFileError{fmt.Sprintf("%s is an SVG; the app icon must be a PNG, JPEG or WebP picture (SVG can't be used). Export it as PNG first.", path)}
	default:
		return nil, &IconFileError{fmt.Sprintf("%s is not a PNG, JPEG or WebP picture; save it as one of those and try again", path)}
	}
}

// IconType names a picture by its signature: png, jpeg, webp, svg, or "".
// The first three are the server's own signatures (deploy-api appicon.Sniff).
func IconType(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return "jpeg"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "webp"
	}
	head := data
	if len(head) > 1024 {
		head = head[:1024]
	}
	lower := strings.ToLower(string(head))
	if strings.Contains(lower, "<svg") {
		return "svg"
	}
	return ""
}

func humanBytes(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", (n+1023)/1024)
}
