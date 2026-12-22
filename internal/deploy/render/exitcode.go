package render

// Exit codes for `dibbla deploy`. 2 is a build failure the customer can act
// on; ExitPlatformUnavailable says the platform's own registry or build
// service was down (REGISTRY_UNAVAILABLE / BUILD_SERVICE_UNAVAILABLE, both
// 503 from deploy-api, DIB-810). A CI gate must be able to tell "fix your
// Dockerfile" from "retry later" without parsing text, so the two never
// share a code — even though a registry outage also surfaces as a failed
// `export-image` step.
const (
	ExitBuildFailed         = 2
	ExitPlatformUnavailable = 20
	// ExitConnectionLost: the stream ended before the deploy did, so its
	// outcome is unknown (DIB-1616) — neither a success nor a failure.
	ExitConnectionLost = 21
	// ExitCopyNotLatest: nothing was deployed because the copy is behind the
	// app's latest version, or nobody could say that it is not (DIB-3497).
	// The way forward is to get the latest version, never to retry.
	ExitCopyNotLatest = 22
)

// CodeConnectionLost is the error code the CLI gives a deploy whose stream
// ended before it did; the server has no such code.
const CodeConnectionLost = "CONNECTION_LOST"

// The refusals that protect a newer version. Outdated is the server's own
// code; the CLI uses it too when it sees that a linked folder is behind. The
// other two never leave the CLI.
const (
	CodeStartingVersionOutdated = "STARTING_VERSION_OUTDATED"
	CodeStartingVersionUnknown  = "STARTING_VERSION_UNKNOWN"
	CodeOverwriteNotConfirmed   = "FORCE_OVERWRITE_NOT_CONFIRMED"
)

// IsCopyNotLatest reports whether the deploy was stopped to protect a newer
// version of the app.
func IsCopyNotLatest(e *DeployError) bool {
	if e == nil || e.APIError == nil {
		return false
	}
	switch e.APIError.Code {
	case CodeStartingVersionOutdated, CodeStartingVersionUnknown, CodeOverwriteNotConfirmed:
		return true
	}
	return false
}

// IsPlatformUnavailable reports whether the failure is the platform's own
// infrastructure rather than anything in the deployed source.
func IsPlatformUnavailable(e *DeployError) bool {
	if e == nil || e.APIError == nil {
		return false
	}
	switch e.APIError.Code {
	case "REGISTRY_UNAVAILABLE", "BUILD_SERVICE_UNAVAILABLE":
		return true
	}
	return false
}

// exitCodeFor is the one place the ladder is decided; every renderer and the
// structured stderr event go through it so exit_code never disagrees with
// the process exit status.
func exitCodeFor(e *DeployError) int {
	switch {
	case e == nil:
		return 0
	case IsPlatformUnavailable(e):
		return ExitPlatformUnavailable
	case e.APIError != nil && e.APIError.Code == CodeConnectionLost:
		return ExitConnectionLost
	case IsCopyNotLatest(e):
		return ExitCopyNotLatest
	case e.FailedStep != "":
		return ExitBuildFailed
	}
	return 1
}
