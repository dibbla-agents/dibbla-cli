package db

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/dibbla-agents/dibbla-cli/internal/apiclient"
)

// A Shared database (DIB-3238, CLI DIB-3241): a database a developer shares
// read-only with the organization — Tables, Users and Instructions. The
// server holds every rule (who may share, which tables exist, who the Users
// are); this file only speaks GET/PUT/DELETE /databases/{name}/share.

// Users choices, as the API names them.
const (
	ShareUsersEveryone       = "everyone_in_the_organization"
	ShareUsersTeamsAndPeople = "teams_and_people"
)

// ShareTextMax is the server's limit on the instructions and on each table
// description, in characters.
const ShareTextMax = 1000

// ShareTable is one table of the database and whether it is shared. New is
// a table created since the share last changed that is not shared; Columns
// are its columns (never rows).
type ShareTable struct {
	Name        string        `json:"name"`
	Shared      bool          `json:"shared"`
	New         bool          `json:"new,omitempty"`
	Description string        `json:"description,omitempty"`
	Columns     []ShareColumn `json:"columns,omitempty"`
}

// ShareColumn is one column of a table: its name, type and description.
type ShareColumn struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
}

// SharePerson is one person on a teams_and_people list.
type SharePerson struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email"`
}

// ShareTeam is one team on a teams_and_people list.
type ShareTeam struct {
	Name string `json:"name"`
}

// ShareUsersView is who may read a shared database.
type ShareUsersView struct {
	Choice string        `json:"choice"`
	People []SharePerson `json:"people"`
	Teams  []ShareTeam   `json:"teams"`
}

// Share is the server's answer to GET, PUT and DELETE alike.
type Share struct {
	Database     string          `json:"database"`
	Shared       bool            `json:"shared"`
	Tables       []ShareTable    `json:"tables"`
	Instructions string          `json:"instructions,omitempty"`
	Users        *ShareUsersView `json:"users,omitempty"`
	// NewTables names the tables created since the share last changed that
	// are not shared. Any change of the share — or keeping it as it is —
	// records them as seen; they are not offered again.
	NewTables []string `json:"new_tables,omitempty"`
}

// SharedTables is the names of the tables that are shared, in server order.
func (s *Share) SharedTables() []string {
	var out []string
	for _, t := range s.Tables {
		if t.Shared {
			out = append(out, t.Name)
		}
	}
	return out
}

// ShareUsers is Users in a change.
type ShareUsers struct {
	Choice string   `json:"choice"`
	People []string `json:"people,omitempty"`
	Teams  []string `json:"teams,omitempty"`
}

// ShareRequest is the PUT body. The server refuses unknown fields; what is
// left out (nil) stays as it is. The empty request {} keeps the share as it
// is and records the new tables as seen.
type ShareRequest struct {
	Tables            []string          `json:"tables,omitempty"`
	Instructions      *string           `json:"instructions,omitempty"`
	TableDescriptions map[string]string `json:"table_descriptions,omitempty"`
	Users             *ShareUsers       `json:"users,omitempty"`
}

// ShareError is a refusal from the share routes: the HTTP status, the
// server's code and its message, which is written for the person.
type ShareError struct {
	Status  int
	Code    string
	Message string
}

func (e *ShareError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Code != "" {
		return fmt.Sprintf("%s (HTTP %d)", e.Code, e.Status)
	}
	return fmt.Sprintf("request failed with HTTP %d", e.Status)
}

// ExitCode maps the refusal onto the CLI's exit ladder: 400 is validation (5).
func (e *ShareError) ExitCode() int {
	if e.Status == http.StatusBadRequest {
		return 5
	}
	return apiclient.ExitCodeForStatus(e.Status)
}

// GetShare reads a database's share.
func GetShare(apiURL, apiToken, name string) (*Share, []byte, error) {
	return shareCall(apiURL, apiToken, http.MethodGet, name, nil)
}

// PutShare shares a database or changes its share.
func PutShare(apiURL, apiToken, name string, req ShareRequest) (*Share, []byte, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to encode request: %w", err)
	}
	return shareCall(apiURL, apiToken, http.MethodPut, name, payload)
}

// DeleteShare stops sharing a database. Its tables, data and instructions stay.
func DeleteShare(apiURL, apiToken, name string) (*Share, []byte, error) {
	return shareCall(apiURL, apiToken, http.MethodDelete, name, nil)
}

// shareCall returns the parsed answer and its raw bytes (for --json).
func shareCall(apiURL, apiToken, method, name string, payload []byte) (*Share, []byte, error) {
	client := &http.Client{Timeout: requestTimeout}
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, makeAPIURL(apiURL, "/api/deploy/databases/"+url.PathEscape(name)+"/share"), body)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiToken)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to make API request: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		se := &ShareError{Status: resp.StatusCode}
		var errResp ErrorResponse
		if json.Unmarshal(raw, &errResp) == nil {
			se.Code, se.Message = errResp.Error.Code, errResp.Error.Message
		}
		return nil, raw, se
	}

	var out Share
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, raw, fmt.Errorf("failed to parse response: %w", err)
	}
	return &out, raw, nil
}
