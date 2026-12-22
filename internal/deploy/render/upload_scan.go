package render

import "regexp"

var uploadReference = regexp.MustCompile(`^dep_[a-zA-Z0-9_-]{1,64}$`)

// UploadStop returns only customer-facing fields. Build logs, retry commands
// and untrusted diagnostics do not belong to a stopped upload.
func UploadStop(code, attemptID string, proposal bool) *APIError {
	var message string
	switch code {
	case "UPLOAD_SCAN_BLOCKED":
		message = "Upload scan detected possible malware and stopped the Deploy before the build."
		if proposal {
			message = "Upload scan detected possible malware and stopped the Deployment proposal."
		}
		message += " Check the source files or ask Dibbla support to review this attempt."
	case "UPLOAD_SCAN_INCOMPLETE":
		message = "Upload scan could not finish. No build started. Try the Deploy again."
		if proposal {
			message = "Upload scan could not finish. Submit a new Deployment proposal or try Undo again from the original update."
		}
	default:
		return nil
	}
	if !uploadReference.MatchString(attemptID) {
		attemptID = ""
	}
	if attemptID != "" {
		message += " Reference: " + attemptID
	}
	return &APIError{Code: code, AttemptID: attemptID, Message: message}
}
