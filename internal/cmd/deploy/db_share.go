package deploy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/dibbla-agents/dibbla-cli/internal/config"
	"github.com/dibbla-agents/dibbla-cli/internal/db"
	"github.com/dibbla-agents/dibbla-cli/internal/platform"
	"github.com/spf13/cobra"
)

// `dibbla db share` (DIB-3241): show, change or stop the Shared database —
// a database shared read-only with the organization: Tables, Users and
// Instructions. The same capability as platform_database_provision
// action=share|unshare in Claude (contract row platform.databases.share).

var dbShareCmd = &cobra.Command{
	Use:   "share <name>",
	Short: "Show or change a Shared database (read-only for the organization)",
	Long: `Shares a database read-only with your organization, the same as sharing it
from Claude: Tables (which tables can be read), Users (who may read them) and
Instructions (what the data is).

Without flags, shows the share. With --tables, --users, --instructions or
--table-description, shares the database or changes its share; what you leave
out stays as it is. --off stops sharing.

Each table is listed with its columns and their types (never rows). A table
created since the share last changed is marked new: add it with --tables, or
keep the share as it is with --keep so it is not offered again.

Users:
  org             Everyone in the organization (the default for a new share)
  team:<name>     a team      } Teams and people: only the teams and people
  user:<email>    a person    } you list
Repeat --users or separate values with commas. The organization's owners and
admins can always read a Shared database.

Rules:
  - Read-only: nobody can change the data through the share.
  - Nothing is shared automatically: a table created later is not shared
    until you add it with --tables. It is shown as new until you add it or
    keep the share as it is with --keep.
  - Instructions and each table description are at most 1000 characters.
  - Only the organization's developers, admins and owners can change a share.
  - --off keeps the tables, their data and the instructions.

Examples:
  dibbla db share shop
  dibbla db share shop --tables orders,customers --instructions "Orders of the web shop, one row per order."
  dibbla db share shop --users team:Sales --users user:ana@example.com
  dibbla db share shop --users org
  dibbla db share shop --table-description "orders=One row per order"
  dibbla db share shop --keep
  dibbla db share shop --off --yes`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		opts := shareOptions{
			Tables:            dbShareTables,
			TablesSet:         cmd.Flags().Changed("tables"),
			Users:             dbShareUsers,
			Instructions:      dbShareInstructions,
			InstructionsSet:   cmd.Flags().Changed("instructions"),
			TableDescriptions: dbShareTableDescriptions,
			Off:               dbShareOff,
			Keep:              dbShareKeep,
			Yes:               dbShareYes,
			JSON:              dbShareJSON,
		}
		cfg := config.Load()
		requireToken(cfg)
		os.Exit(runDbShareCore(os.Stdout, os.Stderr, cfg.APIURL, cfg.APIToken, args[0], opts, askConfirm))
	},
}

var (
	dbShareTables            []string
	dbShareUsers             []string
	dbShareInstructions      string
	dbShareTableDescriptions []string
	dbShareOff               bool
	dbShareKeep              bool
	dbShareYes               bool
	dbShareJSON              bool
)

func init() {
	dbCmd.AddCommand(dbShareCmd)
	f := dbShareCmd.Flags()
	f.StringSliceVar(&dbShareTables, "tables", nil, "Tables to share, comma-separated (replaces the shared tables)")
	f.StringSliceVar(&dbShareUsers, "users", nil, "Who may read: org, team:<name> or user:<email> (repeatable or comma-separated)")
	f.StringVar(&dbShareInstructions, "instructions", "", "What the data is, for the people and assistants who read it (max 1000 characters)")
	f.StringArrayVar(&dbShareTableDescriptions, "table-description", nil, "Describe a shared table: table=text (repeatable)")
	f.BoolVar(&dbShareOff, "off", false, "Stop sharing the database")
	f.BoolVar(&dbShareKeep, "keep", false, "Keep the share as it is: new tables stay unshared and are not offered again")
	f.BoolVarP(&dbShareYes, "yes", "y", false, "Skip confirmation prompt (with --off)")
	f.BoolVar(&dbShareJSON, "json", false, "Print the server's document instead of text")
}

// shareOptions is the parsed command line, kept apart from cobra so the core
// is testable.
type shareOptions struct {
	Tables            []string
	TablesSet         bool
	Users             []string
	Instructions      string
	InstructionsSet   bool
	TableDescriptions []string
	Off               bool
	Keep              bool
	Yes               bool
	JSON              bool
}

func (o shareOptions) changes() bool {
	return o.TablesSet || len(o.Users) > 0 || o.InstructionsSet || len(o.TableDescriptions) > 0
}

// errShareUsage is a mistake on the command line: nothing was sent.
type errShareUsage struct{ msg string }

func (e *errShareUsage) Error() string { return e.msg }

func usageErr(format string, a ...any) error { return &errShareUsage{fmt.Sprintf(format, a...)} }

// parseShareUsers turns --users values into Users. "org" is everyone in the
// organization; team:<name> and user:<email> make it teams and people.
func parseShareUsers(values []string) (*db.ShareUsers, error) {
	if len(values) == 0 {
		return nil, nil
	}
	var everyone bool
	out := &db.ShareUsers{}
	for _, raw := range values {
		v := strings.TrimSpace(raw)
		switch {
		case v == "":
			continue
		case strings.EqualFold(v, "org"):
			everyone = true
		case strings.HasPrefix(strings.ToLower(v), "team:"):
			name := strings.TrimSpace(v[len("team:"):])
			if name == "" {
				return nil, usageErr("--users team: needs a team name, e.g. team:Sales")
			}
			out.Teams = append(out.Teams, name)
		case strings.HasPrefix(strings.ToLower(v), "user:"):
			email := strings.TrimSpace(v[len("user:"):])
			if email == "" || !strings.Contains(email, "@") {
				return nil, usageErr("--users user: needs an email address, e.g. user:ana@example.com")
			}
			out.People = append(out.People, email)
		default:
			return nil, usageErr("--users %q is not org, team:<name> or user:<email>", v)
		}
	}
	switch {
	case everyone && (len(out.Teams) > 0 || len(out.People) > 0):
		return nil, usageErr("--users org is everyone in the organization; it cannot be combined with team: or user:")
	case everyone:
		out.Choice = db.ShareUsersEveryone
	case len(out.Teams) > 0 || len(out.People) > 0:
		out.Choice = db.ShareUsersTeamsAndPeople
	default:
		return nil, usageErr("--users needs org, team:<name> or user:<email>")
	}
	return out, nil
}

// parseTableDescriptions turns table=text values into a map.
func parseTableDescriptions(values []string) (map[string]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	out := map[string]string{}
	for _, v := range values {
		table, text, ok := strings.Cut(v, "=")
		table = strings.TrimSpace(table)
		if !ok || table == "" {
			return nil, usageErr("--table-description %q must be table=text", v)
		}
		if n := utf8.RuneCountInString(text); n > db.ShareTextMax {
			return nil, usageErr("the description of %s is %d characters; the limit is %d", table, n, db.ShareTextMax)
		}
		out[table] = text
	}
	return out, nil
}

// buildShareRequest is the PUT body for the flags. current is the share as
// it is now; it is only read when --tables is left out, so the shared tables
// stay as they are.
func buildShareRequest(o shareOptions, current func() (*db.Share, error)) (db.ShareRequest, error) {
	var req db.ShareRequest
	if o.InstructionsSet {
		if n := utf8.RuneCountInString(o.Instructions); n > db.ShareTextMax {
			return req, usageErr("the instructions are %d characters; the limit is %d", n, db.ShareTextMax)
		}
		text := o.Instructions
		req.Instructions = &text
	}
	users, err := parseShareUsers(o.Users)
	if err != nil {
		return req, err
	}
	req.Users = users
	if req.TableDescriptions, err = parseTableDescriptions(o.TableDescriptions); err != nil {
		return req, err
	}

	if o.TablesSet {
		for _, t := range o.Tables {
			if t = strings.TrimSpace(t); t != "" {
				req.Tables = append(req.Tables, t)
			}
		}
		if len(req.Tables) == 0 {
			return req, usageErr("--tables needs at least one table; to stop sharing use --off")
		}
		return req, nil
	}
	share, err := current()
	if err != nil {
		return req, err
	}
	req.Tables = share.SharedTables()
	if len(req.Tables) == 0 {
		return req, usageErr("database %s is not shared yet: pick the tables to share with --tables", share.Database)
	}
	return req, nil
}

// runDbShareCore is `dibbla db share`. Returns the exit code.
func runDbShareCore(stdout, stderr io.Writer, apiURL, token, name string, o shareOptions, confirm func(string) (bool, error)) int {
	if o.Off && o.changes() {
		fmt.Fprintf(stderr, "%s --off stops sharing; it cannot be combined with --tables, --users, --instructions or --table-description.\n", platform.Icon("❌", "[X]"))
		return 5
	}

	if o.Keep && (o.Off || o.changes()) {
		fmt.Fprintf(stderr, "%s --keep keeps the share as it is; it cannot be combined with --off, --tables, --users, --instructions or --table-description (any change also stops offering the new tables).\n", platform.Icon("❌", "[X]"))
		return 5
	}

	switch {
	case o.Keep:
		// The empty change: every save of the share records the tables that
		// exist now as seen, so the new ones are not offered again.
		share, raw, err := db.PutShare(apiURL, token, name, db.ShareRequest{})
		if err != nil {
			return reportShareError(stderr, "keep the share of", name, err)
		}
		if o.JSON {
			return writeShareJSON(stdout, raw)
		}
		fmt.Fprintf(stdout, "%s Share kept as it is. The new tables stay unshared and are not offered again; add one any time with --tables.\n\n", platform.Icon("✅", "[OK]"))
		printShare(stdout, share)
		return 0

	case o.Off:
		if !o.Yes {
			ok, err := confirm(fmt.Sprintf("Stop sharing database '%s'? Its Users can no longer read it; the tables, their data and the instructions stay.", name))
			if err != nil {
				return refuseUnconfirmable(stderr, fmt.Sprintf("stopping the share of database '%s'", name))
			}
			if !ok {
				fmt.Fprintln(stdout, "Cancelled. The database is still shared.")
				return 0
			}
		}
		share, raw, err := db.DeleteShare(apiURL, token, name)
		if err != nil {
			return reportShareError(stderr, "stop sharing", name, err)
		}
		if o.JSON {
			return writeShareJSON(stdout, raw)
		}
		fmt.Fprintf(stdout, "%s Database %s is no longer shared. Its tables, their data and the instructions stay.\n", platform.Icon("✅", "[OK]"), share.Database)
		return 0

	case o.changes():
		req, err := buildShareRequest(o, func() (*db.Share, error) {
			s, _, err := db.GetShare(apiURL, token, name)
			return s, err
		})
		if err != nil {
			return reportShareError(stderr, "share", name, err)
		}
		share, raw, err := db.PutShare(apiURL, token, name, req)
		if err != nil {
			return reportShareError(stderr, "share", name, err)
		}
		if o.JSON {
			return writeShareJSON(stdout, raw)
		}
		fmt.Fprintf(stdout, "%s Shared database saved.\n\n", platform.Icon("✅", "[OK]"))
		printShare(stdout, share)
		return 0

	default:
		share, raw, err := db.GetShare(apiURL, token, name)
		if err != nil {
			return reportShareError(stderr, "read the share of", name, err)
		}
		if o.JSON {
			return writeShareJSON(stdout, raw)
		}
		printShare(stdout, share)
		return 0
	}
}

func writeShareJSON(stdout io.Writer, raw []byte) int {
	var buf bytes.Buffer
	if json.Indent(&buf, raw, "", "  ") != nil {
		stdout.Write(raw)
		return 0
	}
	buf.WriteByte('\n')
	stdout.Write(buf.Bytes())
	return 0
}

func reportShareError(stderr io.Writer, verb, name string, err error) int {
	var usage *errShareUsage
	if errors.As(err, &usage) {
		fmt.Fprintf(stderr, "%s %s\n", platform.Icon("❌", "[X]"), usage.msg)
		return 5
	}
	var se *db.ShareError
	if errors.As(err, &se) {
		fmt.Fprintf(stderr, "%s Could not %s database '%s': %s\n", platform.Icon("❌", "[X]"), verb, name, se.Error())
		if se.Code == "DATABASE_NOT_FOUND" || (se.Status == 404 && se.Code == "") {
			fmt.Fprintln(stderr, "  List your databases with: dibbla db list")
		}
		return se.ExitCode()
	}
	fmt.Fprintf(stderr, "%s Could not %s database '%s': %v\n", platform.Icon("❌", "[X]"), verb, name, err)
	return 1
}

// usersLabel is the Users choice in the console's words.
func usersLabel(choice string) string {
	switch choice {
	case db.ShareUsersEveryone:
		return "Everyone in the organization"
	case db.ShareUsersTeamsAndPeople:
		return "Teams and people"
	}
	return choice
}

// newTables is the tables created since the share last changed that are not
// shared: new_tables, or the tables marked new when the list is absent.
func newTables(s *db.Share) []string {
	if len(s.NewTables) > 0 {
		return s.NewTables
	}
	var out []string
	for _, t := range s.Tables {
		if t.New && !t.Shared {
			out = append(out, t.Name)
		}
	}
	return out
}

// printNewTables is the line at the top that offers the new tables: add them
// (the whole list, since --tables replaces it) or keep the share as it is.
func printNewTables(w io.Writer, s *db.Share) {
	fresh := newTables(s)
	if len(fresh) == 0 {
		return
	}
	noun := "tables"
	if len(fresh) == 1 {
		noun = "table"
	}
	fmt.Fprintf(w, "%d new %s, not shared: %s\n", len(fresh), noun, strings.Join(fresh, ", "))
	all := append(s.SharedTables(), fresh...)
	fmt.Fprintf(w, "  Add them:                    dibbla db share %s --tables %s\n", s.Database, strings.Join(all, ","))
	fmt.Fprintf(w, "  Or keep the share as it is:  dibbla db share %s --keep\n\n", s.Database)
}

// printTable is one table: its name, description, a new mark, and its
// columns on one line underneath.
func printTable(w io.Writer, prefix string, t db.ShareTable) {
	line := "  " + prefix + t.Name
	if t.Description != "" {
		line += " — " + t.Description
	}
	if t.New && !t.Shared {
		line += "  (new — not shared)"
	}
	fmt.Fprintln(w, line)
	if len(t.Columns) == 0 {
		return
	}
	cols := make([]string, 0, len(t.Columns))
	for _, c := range t.Columns {
		col := c.Name + " " + c.Type
		if c.Description != "" {
			col += fmt.Sprintf(" %q", c.Description)
		}
		cols = append(cols, col)
	}
	indent := strings.Repeat(" ", 2+len(prefix))
	fmt.Fprintf(w, "%s%s\n", indent, strings.Join(cols, " · "))
}

// printShare shows a share in the order the console does: whether it is
// shared, Users, Tables, Instructions — after the new tables, if any.
func printShare(w io.Writer, s *db.Share) {
	if !s.Shared {
		fmt.Fprintf(w, "Database %s is not shared: only its app and the organization's developers can see it.\n", s.Database)
		if len(s.Tables) > 0 {
			fmt.Fprintln(w)
			fmt.Fprintln(w, "Tables:")
			for _, t := range s.Tables {
				printTable(w, "", t)
			}
		}
		if s.Instructions != "" {
			fmt.Fprintln(w)
			fmt.Fprintln(w, "Instructions:")
			fmt.Fprintf(w, "  %s\n", s.Instructions)
		}
		fmt.Fprintln(w)
		fmt.Fprintf(w, "Share it read-only with: dibbla db share %s --tables <table,...> [--users org|team:<name>|user:<email>] [--instructions \"...\"]\n", s.Database)
		return
	}

	fmt.Fprintf(w, "Database %s is a Shared database (read-only).\n\n", s.Database)
	printNewTables(w, s)

	fmt.Fprintln(w, "Users:")
	if s.Users == nil {
		fmt.Fprintln(w, "  The organization's owners and admins")
	} else {
		fmt.Fprintf(w, "  %s\n", usersLabel(s.Users.Choice))
		if s.Users.Choice == db.ShareUsersTeamsAndPeople {
			for _, t := range s.Users.Teams {
				fmt.Fprintf(w, "    team %s\n", t.Name)
			}
			for _, p := range s.Users.People {
				if p.Name != "" {
					fmt.Fprintf(w, "    %s <%s>\n", p.Name, p.Email)
				} else {
					fmt.Fprintf(w, "    %s\n", p.Email)
				}
			}
			if len(s.Users.Teams) == 0 && len(s.Users.People) == 0 {
				fmt.Fprintln(w, "    (no teams or people chosen yet)")
			}
			fmt.Fprintln(w, "    and the organization's owners and admins, always")
		}
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Tables:")
	for _, t := range s.Tables {
		mark := "[ ]"
		if t.Shared {
			mark = "[x]"
		}
		printTable(w, mark+" ", t)
	}
	fmt.Fprintln(w, "  A table created later is not shared until you add it with --tables; it is shown as new until you add it or keep the share as it is with --keep.")

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Instructions:")
	if s.Instructions != "" {
		fmt.Fprintf(w, "  %s\n", s.Instructions)
	} else {
		fmt.Fprintln(w, "  (none yet — tell readers what the data is with --instructions)")
	}
}
