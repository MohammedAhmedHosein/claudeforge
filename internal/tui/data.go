// Package tui is ClaudeForge's interactive terminal dashboard: an overview with charts, recent
// sessions that can be resumed, guard decisions, quality gates and a live skill search. The CLI
// fills Data from the local database; the dashboard only reads it and asks the CLI to run
// commands (resume, gate run, catalog update, doctor) outside the dashboard.
package tui

import (
	"os/exec"
	"time"
)

// Check is one health line.
type Check struct{ Name, Status, Detail string } // Status: ok, warn, fail

// Count is a name and a number.
type Count struct {
	Name string
	N    int
}

// Day is one day of activity.
type Day struct {
	Date                       time.Time
	Sessions, Actions, Blocked int
}

// Totals cover the report period.
type Totals struct {
	Sessions, Prompts, Actions, Denied, Asked, Failed int
	In, Out, CacheRead, CacheWrite                    int
	SavedBefore, SavedAfter, Shortened                int
}

// Session is one Claude Code session.
type Session struct {
	ID                                string
	Started                           time.Time
	Project, Cwd, Model               string
	Prompts, Actions, Blocked, Tokens int
	Open                              bool
}

// Event is one tool call: a guard decision or an ordinary action.
type Event struct {
	At                                            time.Time
	Outcome, Tool, Target, Reason, Agent, Session string
}

// Verdict is one release gate's result.
type Verdict struct{ Label, Status, Why string }

// Gate is a project's last quality-gate run.
type Gate struct {
	Project  string
	At       time.Time
	Ready    int // 0 ready, 1 failed, 2 not verified
	Verdicts []Verdict
}

// Skill is a search hit.
type Skill struct{ ID, Description, Kind string } // Kind: native or library

// Data is everything the dashboard shows.
type Data struct {
	Version                         string
	Days                            int // report period
	Health                          []Check
	Guard                           bool   // the integration is installed
	Catalog                         string // active catalog tag, "" when off
	History                         string // history mode
	Totals                          Totals
	Daily                           []Day
	Tools, Projects, Agents, Skills []Count
	Sessions                        []Session
	Events                          []Event // guard decisions, newest first
	Gates                           []Gate

	Search   func(query string) []Skill
	Preview  func(skill Skill) string
	Timeline func(session string) []Event

	// Commands run outside the dashboard (the terminal is handed over, then the dashboard returns).
	Resume        func(s Session) *exec.Cmd
	RunGate       func(project string) *exec.Cmd
	UpdateCatalog func() *exec.Cmd
	Doctor        func() *exec.Cmd
}
