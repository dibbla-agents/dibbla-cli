package render

import (
	"strings"
	"testing"
)

func TestUploadStopNamesPossibleMalware(t *testing.T) {
	const ref = "dep_abc123def456"
	for proposal, want := range map[bool]string{
		false: "Upload scan detected possible malware and stopped the Deploy before the build.",
		true:  "Upload scan detected possible malware and stopped the Deployment proposal.",
	} {
		got := UploadStop("UPLOAD_SCAN_BLOCKED", ref, proposal).Message
		if !strings.HasPrefix(got, want) || !strings.HasSuffix(got, "Reference: "+ref) {
			t.Errorf("proposal=%v: %q", proposal, got)
		}
		if got := UploadStop("UPLOAD_SCAN_INCOMPLETE", ref, proposal).Message; strings.Contains(got, "malware") {
			t.Errorf("an incomplete scan must not suggest malware: %q", got)
		}
	}
}
