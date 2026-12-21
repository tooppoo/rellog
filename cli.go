package rellog

import (
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

//go:embed schema/record.schema.json
var recordSchema string

//go:embed schema/release.schema.json
var releaseSchema string

var version = "0.0.1"

type diagnostic struct {
	Code        string   `json:"code"`
	Category    string   `json:"category"`
	Message     string   `json:"message"`
	Recoverable bool     `json:"recoverable"`
	Recovery    string   `json:"recovery"`
	Causes      []string `json:"causes"`
	Path        string   `json:"path,omitempty"`
	Field       string   `json:"field,omitempty"`
}

func invalid(path, field string) *diagnostic {
	return &diagnostic{"INVALID_RECORD", "input", "Invalid change record.", true, "Check the indicated field against the v1 schema.", nil, path, field}
}
func ioFailure(path string) *diagnostic {
	return &diagnostic{"STORAGE_ERROR", "filesystem", "Cannot access file or directory.", true, "Check the path, file type and permissions.", nil, path, ""}
}
func conflict(path, code, recovery string) *diagnostic {
	return &diagnostic{code, "conflict", "Record write conflict.", true, recovery, nil, path, "revision"}
}
func usage() *diagnostic {
	return &diagnostic{"INVALID_ARGUMENT", "usage", "Invalid arguments.", true, "Run rellog record --help and check arguments and options.", nil, "", ""}
}

type change struct {
	Action string `json:"action"`
	Path   string `json:"path"`
	State  string `json:"state"`
}
type recordResult struct {
	ID       recordID `json:"id"`
	Revision uint64   `json:"revision"`
}
type validationResult struct {
	Validated int `json:"validated"`
}

type report struct {
	SchemaVersion string      `json:"schemaVersion"`
	Command       string      `json:"command"`
	Status        string      `json:"status"`
	ExitCode      int         `json:"exitCode"`
	DryRun        bool        `json:"dryRun"`
	Result        any         `json:"result,omitempty"`
	FileChanges   []change    `json:"fileChanges"`
	Warnings      []string    `json:"warnings"`
	Logs          []string    `json:"logs"`
	Error         *diagnostic `json:"error,omitempty"`
}

func (p *report) run(op string, args []string, source string) *diagnostic {
	if op == "create" || op == "update" || (op == "validate" && len(args) > 0) {
		if len(args) != 1 {
			return usage()
		}
		r, problem := readRecord(args[0])
		if problem != nil {
			return problem
		}
		if op != "validate" {
			action, e := save(r, op == "create", p.DryRun)
			if e != nil {
				return e
			}
			if action != "" {
				state := "completed"
				if p.DryRun {
					state = "planned"
				}
				p.FileChanges = []change{{action, recordPath(r.ID), state}}
			}
		}
		p.Result = recordResult{r.ID, r.Revision}
		return nil
	}
	var release releaseID
	if op == "export" {
		if len(args) != 1 || !validRelease(releaseID(args[0])) {
			return usage()
		}
		release = releaseID(args[0])
	} else if len(args) != 0 {
		return usage()
	}
	records, e := loadRecords()
	if e != nil {
		return e
	}
	s := selectRecords(records, release, source)
	if op == "validate" {
		if e := s.validateRelations(); e != nil {
			return e
		}
		p.Result = validationResult{len(records)}
	} else {
		p.Result = s
	}
	return nil
}

func (p *report) release(id releaseID, notes string, amend, keep bool) *diagnostic {
	var data []byte
	if notes != "" {
		var e *diagnostic
		data, e = readInput(notes)
		if e != nil {
			return e
		}
	}
	if e := checkDirectory(); e != nil {
		return e
	}
	if !p.DryRun {
		if _, err := os.Lstat(".rellog"); os.IsNotExist(err) {
			return releaseConflict("UNRECORDED", directory, "Assign records to the requested release before preparing it.")
		}
		unlock, e := lockStore()
		if e != nil {
			return e
		}
		defer unlock()
	}
	records, e := loadRecords()
	if e != nil {
		return e
	}
	artifacts, e := readRelease(id)
	if e != nil {
		return e
	}
	prior := manifest{Retention: consumeRecords}
	if keep {
		prior.Retention = keepRecords
	}
	if amend {
		prior, e = artifacts.validate(id)
		if e != nil {
			return e
		}
		if keep && prior.policy() != keepRecords {
			return releaseConflict("RETENTION_CONFLICT", artifacts.meta.path, "Amend inherits the retention policy of the prepared release.")
		}
	} else if artifacts.note.before != nil || artifacts.meta.before != nil || artifacts.positions.start >= 0 {
		return releaseConflict("RELEASE_EXISTS", artifacts.note.path, "Use amend for an existing managed release or choose a new ID.")
	}
	result, e := releaseSelection(selectRecords(records, id, ""), prior)
	if e != nil {
		return e
	}
	result, e = result.withNote(data, notes)
	if e != nil {
		return e
	}
	deletions, e := result.planConsumption(records)
	if e != nil {
		return e
	}
	files, e := result.plan(artifacts, amend)
	if e != nil {
		return e
	}
	files = append(files, deletions...)
	if e := p.apply(files, replaceFileWithMode); e != nil {
		return e
	}
	p.Result = result
	return nil
}

func (p *report) render(format string) int {
	out := os.Stdout
	p.Status = "success"
	if e := p.Error; e != nil {
		out = os.Stderr
		p.Status = "error"
		p.ExitCode = map[string]int{"usage": 7, "input": 3, "filesystem": 2, "conflict": 5}[e.Category]
	}
	if format == "json" {
		b, _ := json.Marshal(p, json.Deterministic(true))
		_, _ = fmt.Fprintln(out, string(b))
	} else {
		if e := p.Error; e != nil {
			_, _ = fmt.Fprintln(out, e.Code, e.Path, e.Field, e.Message, e.Recovery)
		}
		for _, c := range p.FileChanges {
			_, _ = fmt.Fprintln(out, c.State, c.Action, c.Path)
		}
		switch s := p.Result.(type) {
		case readyResult:
			_, _ = fmt.Fprintln(out, "Ready", s.Release)
			printEvidence(out, s.WithoutEvidence, s.UnverifiedEvidence)
		case releaseResult:
			if p.DryRun {
				_, _ = fmt.Fprint(out, s.Note)
			}
			printEvidence(out, s.WithoutEvidence, s.UnverifiedEvidence)
			if len(p.FileChanges) == 0 {
				_, _ = fmt.Fprintln(out, "No changes")
			}
		case selection:
			_, _ = fmt.Fprintln(out, strings.TrimSpace(s.State+" "+string(s.Release)))
			for _, r := range s.Records {
				if s.Release == "" {
					_, _ = fmt.Fprintln(out, r.ID, r.Revision, r.Outcome)
				} else {
					_, _ = fmt.Fprintln(out, r.ID, r.Revision, r.Releases[s.Release], r.Outcome)
				}
			}
			for _, id := range s.Conflicts {
				_, _ = fmt.Fprintln(out, "conflict", id)
			}
			for _, id := range s.Unresolved {
				_, _ = fmt.Fprintln(out, "unresolved", id)
			}
		case validationResult:
			_, _ = fmt.Fprintln(out, "validated", s.Validated)
		case recordResult:
			_, _ = fmt.Fprintln(out, s.ID, "revision", s.Revision)
		}
	}
	return p.ExitCode
}

func printEvidence(out *os.File, missing, unverified []recordID) {
	if len(missing) > 0 {
		_, _ = fmt.Fprintln(out, "No evidence references:", missing)
	}
	if len(unverified) > 0 {
		_, _ = fmt.Fprintln(out, "Unverified evidence references:", unverified)
	}
}

func execute(args []string) int {
	var format string
	var sources []string
	p := report{SchemaVersion: "1", Command: "record"}
	root := &cobra.Command{Use: "rellog", Short: "Manage release change records", Version: version, SilenceUsage: true, SilenceErrors: true}
	root.SetArgs(args)
	root.CompletionOptions.DisableDefaultCmd = true
	group := &cobra.Command{Use: "record", Short: "Capture intent, outcomes and references in .rellog/records", RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		p.Error = usage()
		return nil
	}}
	root.AddCommand(group)
	group.Example = `  echo '{"schemaVersion":1,"id":"preview","revision":1,"intent":"Review offline","outcome":"Preview works offline"}' | rellog record create - --dry-run`
	root.Example = group.Example
	showHelp := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		showHelp(cmd, args)
		if cmd == group {
			_, _ = fmt.Fprint(cmd.OutOrStdout(), "\nRecord JSON Schema\n", recordSchema)
		} else if cmd.Name() == "prepare" || cmd.Name() == "amend" || cmd.Name() == "ready" {
			_, _ = fmt.Fprint(cmd.OutOrStdout(), "\nRelease manifest JSON Schema\n", releaseSchema)
		} else {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "\nRun 'rellog record --help' for the JSON Schema and a dry-run example.")
		}
	})
	root.PersistentFlags().StringVar(&format, "format", "text", "Output format (text or json)")
	for _, spec := range []struct{ use, help string }{
		{"create FILE", "Store a JSON record at revision 1. Use - for stdin. Identical retries are safe."},
		{"update FILE", "Replace a record by ID with the next revision. Use - for stdin. Identical retries are safe."},
		{"validate [FILE]", "Validate all records and relation targets, or one JSON document (- for stdin) without resolving targets."},
		{"list", "List stored records in ID order, optionally filtered by source."},
		{"export RELEASE-ID", "Select all explicit decisions for this release, including pending and excluded records."},
	} {
		cmd := &cobra.Command{Use: spec.use, Short: spec.help, Run: func(cmd *cobra.Command, args []string) {
			p.Command = "record." + cmd.Name()
			if format != "text" && format != "json" {
				p.Error = usage()
				return
			}
			var source string
			if len(sources) > 0 {
				if len(sources) != 1 || strings.TrimSpace(sources[0]) == "" {
					p.Error = usage()
					p.Error.Field = "--source"
					p.Error.Recovery = "Supply one nonblank source reference, for example --source pr:61."
					return
				}
				source = sources[0]
			}
			p.Error = p.run(cmd.Name(), args, source)
		}}
		if cmd.Name() == "list" {
			cmd.Flags().StringArrayVar(&sources, "source", nil, "Match one exact source `REF` (e.g. issue:50, pr:61, commit:abc)")
		}
		if cmd.Name() == "create" || cmd.Name() == "update" {
			cmd.Flags().BoolVar(&p.DryRun, "dry-run", false, "Report planned changes without writing")
		}
		group.AddCommand(cmd)
	}
	for _, name := range []string{"prepare", "amend"} {
		var notes string
		var run, dry, keep bool
		summary := "Preview a new release without overwriting existing notes."
		if name == "amend" {
			summary = "Preview a replacement for an existing managed release."
		}
		cmd := &cobra.Command{Use: name + " RELEASE-ID", Short: summary,
			Long:    summary + " Supply the full Markdown body. The release heading and body markers are generated. Omit notes for an entirely excluded release. --run writes the note, CHANGELOG.md and manifest. Preparation consumes eligible records by default. Amendment inherits the release's retention policy.",
			Example: "  rellog " + name + " cli/v2 --notes notes.md",
			Run: func(cmd *cobra.Command, args []string) {
				p.Command = name
				p.DryRun = !run
				if len(args) != 1 || !validReleasePath(releaseID(args[0])) || run && dry || format != "text" && format != "json" || cmd.Flags().Changed("notes") && notes == "" {
					p.Error = usage()
					return
				}
				p.Error = p.release(releaseID(args[0]), notes, name == "amend", keep)
			}}
		cmd.Flags().StringVar(&notes, "notes", "", "Markdown body file or - for stdin")
		cmd.Flags().BoolVar(&run, "run", false, "Apply the previewed file changes")
		cmd.Flags().BoolVar(&keep, "keep-records", false, "Retain records when preparing; assert the retained policy when amending")
		cmd.Flags().BoolVar(&dry, "dry-run", false, "Preview without writing (default)")
		root.AddCommand(cmd)
	}
	root.AddCommand(&cobra.Command{
		Use:     "ready RELEASE-ID",
		Short:   "Check the release record and prepared artifacts without writing files.",
		Long:    "Check the current release scope, manifest, note and CHANGELOG. Evidence references remain advisory and unverified.",
		Example: "  rellog ready cli/v2 --format json",
		Run: func(cmd *cobra.Command, args []string) {
			p.Command = "ready"
			if len(args) != 1 || !validReleasePath(releaseID(args[0])) || format != "text" && format != "json" {
				p.Error = usage()
				return
			}
			p.Error = p.ready(releaseID(args[0]))
		}})
	cmd, err := root.ExecuteC()
	if err != nil {
		p.Error = usage()
		if cmd != nil && (cmd.Name() == "prepare" || cmd.Name() == "amend" || cmd.Name() == "ready") {
			p.Command = cmd.Name()
			p.DryRun = cmd.Name() != "ready"
		} else if cmd != nil && cmd.Parent() == group {
			p.Command = "record." + cmd.Name()
		}
		for i, arg := range args {
			if arg == "--format=json" || (arg == "--format" && i+1 < len(args) && args[i+1] == "json") {
				format = "json"
			}
		}
	}
	if p.Error != nil && p.Error.Category == "usage" && (p.Command == "prepare" || p.Command == "amend" || p.Command == "ready") {
		p.Error.Recovery = "Run rellog " + p.Command + " --help and check the release ID and flags."
	}
	if p.Error == nil && p.Result == nil {
		return 0
	}
	return p.render(format)
}

func Main() { os.Exit(execute(os.Args[1:])) }
