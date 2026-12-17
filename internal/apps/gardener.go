package apps

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dibbla-agents/dibbla-cli/internal/apiclient"
)

// GardenerAnswer is published only after a complete, successful SSE turn.
type GardenerAnswer struct {
	GardenerScope
	Details    json.RawMessage `json:"details,omitempty"`
	Text       string          `json:"text"`
	StopReason string          `json:"stop_reason"`
	// Limit is set when Gardener stopped at the limit for one answer; the
	// text says so.
	Limit bool `json:"limit,omitempty"`
}

// ConversationIDRe is the shape of Gardener's conversation id.
var ConversationIDRe = regexp.MustCompile(`^gcv_[A-Za-z0-9_-]{1,76}$`)

// ErrConversationNotFound: the conversation id is not one Gardener knows
// for this person, organization and the CLI (or it has expired).
var ErrConversationNotFound = errors.New("This conversation with Gardener is no longer available. Ask again without --conversation to start a new one.")

// GardenerScope identifies the apps in the first event.
type GardenerScope struct {
	ConversationID string   `json:"conversation_id"`
	Channel        string   `json:"channel"`
	App            string   `json:"app,omitempty"`
	Apps           []string `json:"apps"`
}

// AskGardener asks one question. conversationID continues an earlier
// conversation of the CLI ("" starts a new one).
func AskGardener(ctx context.Context, base, token, alias, question, conversationID string) (*GardenerAnswer, error) {
	body := map[string]string{"channel": "cli", "message": question}
	if alias != "" {
		body["app"] = alias
	}
	if conversationID != "" {
		body["conversation_id"] = conversationID
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/api/deploy/gardener/conversation", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	client := http.Client{Timeout: 4 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		msg := "Gardener could not answer this question."
		var failure struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 16<<10)).Decode(&failure)
		switch res.StatusCode {
		case 404:
			msg = "Gardener is unavailable for this selection. Check your organization and app access."
			if failure.Error.Code == "GARDENER_CONVERSATION_NOT_FOUND" {
				msg = ErrConversationNotFound.Error()
			}
		case 429:
			msg = "Too many questions for Gardener."
			if seconds, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && seconds > 0 {
				msg += fmt.Sprintf(" Try again in %d seconds.", seconds)
			}
		default:
			switch failure.Error.Code {
			case "MACHINE_PROVIDER_CREDENTIAL_UNAVAILABLE":
				msg = "Gardener is temporarily unavailable. Dibbla’s model key is unavailable."
			case "GARDENER_STREAM_FAILED":
				msg = errIncompleteAnswer.Error()
			}
		}
		return nil, &apiclient.APIError{StatusCode: res.StatusCode, Message: msg, Headers: res.Header}
	}
	if media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type")); media != "text/event-stream" {
		return nil, errIncompleteAnswer
	}
	answer, err := readGardenerAnswer(res.Body, alias)
	if err == nil && conversationID != "" && answer.ConversationID != conversationID {
		return nil, errIncompleteAnswer
	}
	return answer, err
}

var errIncompleteAnswer = errors.New("Gardener’s answer was interrupted or incomplete")

// Read the API's one JSON data line per event. EOF, an error event or
// malformed input must never turn a partial answer into successful output.
func readGardenerAnswer(r io.Reader, alias string) (*GardenerAnswer, error) {
	limited := &io.LimitedReader{R: r, N: 4 << 20}
	scanner := bufio.NewScanner(limited)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	var answer GardenerAnswer
	var text strings.Builder
	var event, data string
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, ":") {
			continue
		}
		if line != "" {
			switch {
			case strings.HasPrefix(line, "event:") && event == "":
				event = strings.TrimSpace(line[6:])
			case strings.HasPrefix(line, "data:") && data == "":
				data = strings.TrimSpace(line[5:])
			default:
				return nil, errIncompleteAnswer
			}
			continue
		}
		if event == "" && data == "" {
			continue
		}
		if answer.StopReason != "" || !json.Valid([]byte(data)) || (answer.ConversationID == "" && event != "conversation") {
			return nil, errIncompleteAnswer
		}
		switch event {
		case "conversation":
			if answer.ConversationID != "" || json.Unmarshal([]byte(data), &answer.GardenerScope) != nil {
				return nil, errIncompleteAnswer
			}
			if answer.ConversationID == "" || answer.Channel != "cli" || answer.App != alias || len(answer.Apps) == 0 {
				return nil, errIncompleteAnswer
			}
			if alias != "" && (len(answer.Apps) != 1 || answer.Apps[0] != alias) {
				return nil, errIncompleteAnswer
			}
		case "details":
			if text.Len() > 0 || answer.Details != nil || !strings.HasPrefix(data, "{") {
				return nil, errIncompleteAnswer
			}
			answer.Details = json.RawMessage(data)
		case "delta":
			var chunk struct {
				Text string `json:"text"`
			}
			if json.Unmarshal([]byte(data), &chunk) != nil || chunk.Text == "" {
				return nil, errIncompleteAnswer
			}
			text.WriteString(chunk.Text)
		case "done":
			var done struct {
				Stop  string `json:"stop_reason"`
				Limit bool   `json:"limit"`
			}
			if json.Unmarshal([]byte(data), &done) != nil || (done.Stop != "stop" && done.Stop != "end_turn") {
				return nil, errIncompleteAnswer
			}
			answer.StopReason, answer.Limit = done.Stop, done.Limit
		default:
			return nil, errIncompleteAnswer
		}
		event, data = "", ""
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if limited.N == 0 || event != "" || data != "" || answer.StopReason == "" || strings.TrimSpace(text.String()) == "" {
		return nil, errIncompleteAnswer
	}
	answer.Text = text.String()
	return &answer, nil
}
