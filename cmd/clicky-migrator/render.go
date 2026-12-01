package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/inspect"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/migrate"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
)

// repairStatus is a one-line verdict for a plan.
func repairStatus(p *migrate.Plan) string {
	switch {
	case p == nil:
		return "-"
	case !p.Allowed():
		return "blocked"
	case p.NeedsChange() && p.FromDemoFile:
		return fmt.Sprintf("import (%d)", len(p.AddedArtifacts))
	case p.NeedsChange():
		return fmt.Sprintf("needed (%d)", len(p.AddedArtifacts))
	}
	return "no"
}

// printPlan describes what a migration does. ref names the reference in use.
func printPlan(w io.Writer, p *migrate.Plan, ref *reference.Reference) {
	fmt.Fprintf(w, "Migration check (reference: %s):\n", ref.Name)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	origin := "full game"
	switch {
	case p.FromDemoFile:
		origin = "untouched demo save"
	case p.StartedInDemo:
		origin = "started in the demo, continued in the full game"
	}
	fmt.Fprintf(tw, "  Save origin:\t%s\n", origin)
	switch {
	case !p.Allowed():
		fmt.Fprintf(tw, "  Status:\tBLOCKED: the save is not understood well enough to change it (see notes)\n")
	case p.NeedsChange() && len(p.AddedArtifacts) > 0:
		fmt.Fprintf(tw, "  Status:\trepair needed: %d full-game artifacts can never be found\n", p.MissingBefore)
		fmt.Fprintf(tw, "  Artifact pool:\t%d -> %d entries (owned artifacts unchanged: %d)\n", p.PoolBefore, p.PoolAfter, p.Owned)
	case p.NeedsChange():
		fmt.Fprintf(tw, "  Status:\tonly optional changes\n")
	default:
		fmt.Fprintf(tw, "  Status:\tno repair needed: every artifact is owned or can still be found\n")
	}
	if n := len(p.AchievementsAdd); n > 0 {
		fmt.Fprintf(tw, "  Achievements:\t%d -> %d entries (optional, no in-game effect)\n", p.AchievementsIn, p.AchievementsIn+n)
	}
	tw.Flush()
	if len(p.AddedArtifacts) > 0 {
		var parts []string
		for _, a := range p.AddedArtifacts {
			parts = append(parts, fmt.Sprintf("%s x%d", strings.TrimSuffix(a.ID, "_artifact"), a.Copies))
		}
		fmt.Fprintf(w, "  Added to the pool: %s\n", strings.Join(parts, ", "))
	}
	printIssues(w, p.Issues, "")
}

// thousands formats n with comma separators.
func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		return "-" + s
	}
	return s
}

func hours(secs float64) string { return fmt.Sprintf("%.2f h", secs/3600) }

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func printFile(w io.Writer, r *inspect.FileReport, fields bool) {
	st := r.Stats
	c := st.AchievementCounts()
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "File:\t%s\n", r.Path)
	fmt.Fprintf(tw, "Size:\t%s bytes\n", thousands(int64(r.Size)))
	fmt.Fprintf(tw, "SHA-256:\t%s\n", r.SHA256)
	fmt.Fprintf(tw, "Layout:\t%s (%d fields)\n", r.Layout, len(r.Fields))
	fmt.Fprintf(tw, "Modifiable:\t%s\n", yesNo(r.Modifiable))
	fmt.Fprintf(tw, "Playtime:\t%s\n", hours(st.TimePlayedSecs))
	fmt.Fprintf(tw, "Islands played:\t%d\n", st.IslandsPlayed)
	fmt.Fprintf(tw, "Reputation:\t%s\n", thousands(int64(st.TotalReputation)))
	fmt.Fprintf(tw, "Fossils:\t%d\n", st.Fossils)
	fmt.Fprintf(tw, "Artifacts:\t%d owned, %d artifact slots\n", len(st.UnlockedArtifacts), st.Slots)
	fmt.Fprintf(tw, "Artifact pool:\t%d entries, %d distinct\n", len(st.ArtifactPool), st.DistinctPoolIDs())
	fmt.Fprintf(tw, "Skills:\t%d unlocked\n", st.UnlockedSkills)
	fmt.Fprintf(tw, "Achievements:\t%d listed: %d finished, %d in progress, %d failed, %d not started (max active %d)\n",
		len(st.Achievements), c[save.Finished], c[save.InProgress], c[save.Failed], c[save.NotStarted], st.MaxCurrentAchievements)
	fmt.Fprintf(tw, "Island history:\t%d entries\n", st.StatsHistoryEntries)
	fmt.Fprintf(tw, "Active island:\t%s\n", yesNo(st.IslandActive))
	if st.BackupIndex != nil {
		fmt.Fprintf(tw, "Backup index:\t%d\n", *st.BackupIndex)
	}
	tw.Flush()
	fmt.Fprintln(w)
	if ref, err := reference.Embedded(); err == nil && r.Migration != nil {
		printPlan(w, r.Migration, ref)
	} else {
		printIssues(w, r.Issues, "")
	}
	if fields {
		fmt.Fprintln(w, "\nFields:")
		tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, f := range r.Fields {
			count := ""
			if f.Count > 0 || strings.HasPrefix(f.Type, "Array") || strings.HasPrefix(f.Type, "Dictionary") {
				count = strconv.Itoa(f.Count)
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%s bytes\n", f.Name, f.Type, count, thousands(int64(f.Bytes)))
		}
		tw.Flush()
	}
}

func printIssues(w io.Writer, issues []save.Issue, indent string) {
	if len(issues) == 0 {
		return
	}
	fmt.Fprintf(w, "%sNotes:\n", indent)
	for _, i := range issues {
		field := ""
		if i.Field != "" {
			field = i.Field + ": "
		}
		fmt.Fprintf(w, "%s  [%s] %s%s\n", indent, i.Severity, field, i.Message)
	}
}

func printScan(w io.Writer, r *inspect.ScanReport) {
	fmt.Fprintf(w, "Save folder: %s\n", r.Root)
	if len(r.Accounts) == 0 {
		fmt.Fprintln(w, "No Clicky Islands saves found.")
	}
	for _, a := range r.Accounts {
		fmt.Fprintf(w, "\nAccount %s (most progressed first):\n", a.Account)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "  KIND\tPLAYTIME\tISLANDS\tOWNED\tPOOL\tREPAIR\tFILE")
		for _, f := range a.Files {
			rel, err := filepath.Rel(r.Root, f.Path)
			if err != nil {
				rel = f.Path
			}
			kind := f.Kind.String()
			if f.Kind.String() == "backup" {
				kind = fmt.Sprintf("backup %d", f.Slot)
			}
			if f.Report == nil {
				fmt.Fprintf(tw, "  %s\t-\t-\t-\t-\t-\t%s (%s)\n", kind, rel, f.Error)
				continue
			}
			st := f.Report.Stats
			fmt.Fprintf(tw, "  %s\t%s\t%d\t%d\t%d\t%s\t%s\n", kind, hours(st.TimePlayedSecs), st.IslandsPlayed,
				len(st.UnlockedArtifacts), len(st.ArtifactPool), repairStatus(f.Report.Migration), rel)
		}
		tw.Flush()
		for _, warn := range a.Warnings {
			fmt.Fprintf(w, "  WARNING: %s\n", warn)
		}
	}
	if len(r.Unrecognized) > 0 {
		fmt.Fprintln(w, "\nUnrecognized files (ignored):")
		for _, e := range r.Unrecognized {
			fmt.Fprintf(w, "  %s\n", e.Path)
		}
	}
}
