// Package accountpaused recognises the platform's 403 ACCOUNT_PAUSED: Dibbla
// has paused the organization's account under the fair use policy, and every
// API call is refused until the pause is lifted.
//
// The server's own sentence says what happened and links to the page where an
// owner reads why and appeals, so it is what every command prints. Commands
// that otherwise turn a 403 into advice about roles or a new login ask this
// package first: none of that advice helps here.
package accountpaused

import (
	"encoding/json"
	"strings"
)

// Code is the platform's error code for a paused account.
const Code = "ACCOUNT_PAUSED"

// unchanged is what a person who reads this first wonders about.
const unchanged = "Nothing has been deleted, and logging in again does not help."

// Message is the server's sentence with what the refusal does not mean.
func Message(server string) string {
	server = strings.TrimSpace(server)
	if server == "" {
		server = "Dibbla has paused this organization's account. Sign in to Dibbla on the web to see why and to appeal."
	}
	if strings.Contains(server, unchanged) {
		return server
	}
	return server + "\n" + unchanged
}

// Explain reports the sentence when body is an ACCOUNT_PAUSED refusal. The
// services nest the code under "error"; some answer it at the top level.
func Explain(body []byte) (string, bool) {
	var env struct {
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Error   json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &env) != nil {
		return "", false
	}
	var nested struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(env.Error, &nested) == nil && nested.Code == Code {
		return Message(nested.Message), true
	}
	if env.Code == Code {
		return Message(env.Message), true
	}
	return "", false
}
