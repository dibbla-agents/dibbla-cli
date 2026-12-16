package deploy

import (
	"fmt"
	"io"
	"time"

	"github.com/dibbla-agents/dibbla-cli/internal/apps"
)

// Restarts on `dibbla apps get` (DIB-3312): per service, how many restarts
// in the last 24 hours and 7 days and how the last one ended; after an
// out-of-memory kill, the limit, the highest use seen and the command that
// raises the limit.

func restartsLine(st *apps.RestartStats) string {
	if st == nil {
		return ""
	}
	if st.Last7d == 0 {
		return "restarts: none in the last 7 days"
	}
	s := fmt.Sprintf("restarts: %d in 24 h, %d in 7 days", st.Last24h, st.Last7d)
	if st.Last != nil {
		s += fmt.Sprintf("; last %s, %s", st.Last.At.Local().Format("2 Jan 15:04"), restartEnd(st.Last))
	}
	return s
}

func restartEnd(r *apps.RestartView) string {
	switch {
	case r.OOMKilled:
		return "out of memory (OOMKilled)"
	case r.Reason != "" && r.Reason != "Error":
		return fmt.Sprintf("exit code %d (%s)", r.ExitCode, r.Reason)
	default:
		return fmt.Sprintf("exit code %d", r.ExitCode)
	}
}

// printOutOfMemory prints, for each service OOM-killed in the last 7 days,
// the numbers and the command that raises its memory limit.
func printOutOfMemory(w io.Writer, alias string, dep *apps.Deployment) {
	type oom struct {
		service string
		st      *apps.RestartStats
	}
	var list []oom
	if len(dep.Services) == 0 {
		if dep.Restarts != nil && dep.Restarts.LastOOM != nil {
			list = append(list, oom{"", dep.Restarts})
		}
	}
	for _, s := range dep.Services {
		if s.Restarts != nil && s.Restarts.LastOOM != nil {
			svc := ""
			if len(dep.Services) > 1 {
				svc = s.Name
			}
			list = append(list, oom{svc, s.Restarts})
		}
	}
	for _, o := range list {
		limit := o.st.MemoryLimitBytes
		if limit == 0 {
			limit = o.st.LastOOM.MemoryLimitBytes
		}
		who := "The app was"
		flag := ""
		if o.service != "" {
			who = "Service " + o.service + " was"
			flag = " --service " + o.service
		}
		fmt.Fprintln(w)
		fmt.Fprintf(w, "   Out of memory: %s killed for exceeding its memory limit at %s and restarted.\n",
			who, o.st.LastOOM.At.Local().Format(time.RFC3339))
		if limit > 0 {
			fmt.Fprintf(w, "   Memory limit %s", memString(limit))
			if o.st.MemoryPeak24hBytes > 0 {
				fmt.Fprintf(w, ", highest use in the last 24 h %s", memString(o.st.MemoryPeak24hBytes))
			}
			fmt.Fprintln(w, ".")
		}
		next := "512Mi"
		if limit > 0 {
			next = memString(suggestLimit(limit))
		}
		fmt.Fprintf(w, "   Raise it: dibbla apps update %s%s --memory-limit %s\n", alias, flag, next)
	}
}

func suggestLimit(limit int64) int64 {
	const step = 64 << 20
	return (limit*2 + step - 1) / step * step
}

func memString(b int64) string {
	const mi, gi = 1 << 20, 1 << 30
	switch {
	case b >= gi && b%gi == 0:
		return fmt.Sprintf("%dGi", b/gi)
	case b%mi == 0:
		return fmt.Sprintf("%dMi", b/mi)
	default:
		return fmt.Sprintf("%dMi", (b+mi/2)/mi)
	}
}
