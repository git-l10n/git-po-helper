package util

import (
	"fmt"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"

	log "github.com/sirupsen/logrus"
)

type translationKey struct{ file, author string }

const secondsPerDay = 24 * 60 * 60

func parseCommitWindow(value string) (int64, error) {
	var unit int64
	switch {
	case strings.HasSuffix(value, "d"):
		unit = secondsPerDay
	case strings.HasSuffix(value, "m"):
		unit = 30 * secondsPerDay
	}
	if unit != 0 {
		n, err := strconv.ParseUint(value[:len(value)-1], 10, 63)
		if err == nil && n > 0 && n <= uint64(math.MaxInt64/unit) {
			return int64(n) * unit, nil
		}
	}
	return 0, fmt.Errorf("invalid --commit-window %q: expected a positive number of days or months (e.g. 30d or 2m)", value)
}

type translationCommit struct {
	oid   string
	at    int64
	order int
}

type translationGroups map[translationKey]map[string]translationCommit

func (groups translationGroups) add(file, author, commit string, at int64) {
	if author == "" || path.Dir(file) != PoDir || path.Ext(file) != ".po" {
		return
	}
	key := translationKey{file, author}
	if groups[key] == nil {
		groups[key] = make(map[string]translationCommit)
	}
	if _, seen := groups[key][commit]; !seen {
		groups[key][commit] = translationCommit{commit, at, len(groups[key])}
	}
}

func (groups translationGroups) repeated() []translationKey {
	var keys []translationKey
	for key, ids := range groups {
		if len(ids) >= 2 {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].file != keys[j].file {
			return keys[i].file < keys[j].file
		}
		return keys[i].author < keys[j].author
	})
	return keys
}

type translationWindow struct {
	commits []translationCommit
	peak    int
}

func translationWindows(group map[string]translationCommit, window int64) []translationWindow {
	commits := make([]translationCommit, 0, len(group))
	for _, c := range group {
		commits = append(commits, c)
	}
	sort.Slice(commits, func(i, j int) bool { return commits[i].at < commits[j].at })

	// Each adjacent pair less than a window apart belongs to the same
	// report. Only the peak in a single half-open window sets its level.
	var reports []translationWindow
	start, left, peak := 0, 0, 0
	for right, c := range commits {
		for c.at-commits[left].at >= window {
			left++
		}
		if count := right - left + 1; count > peak {
			peak = count
		}
		if right+1 < len(commits) && commits[right+1].at-c.at < window {
			continue
		}
		if peak >= 2 {
			run := commits[start : right+1]
			sort.Slice(run, func(i, j int) bool { return run[i].order < run[j].order })
			reports = append(reports, translationWindow{run, peak})
		}
		start, left, peak = right+1, right+1, 0
	}
	return reports
}

func (groups translationGroups) report(window int64, r *rangeReport) int {
	var warnings, failures []string
	for _, key := range groups.repeated() {
		for _, w := range translationWindows(groups[key], window) {
			var hashes []string
			for _, c := range w.commits {
				hashes = append(hashes, AbbrevCommit(c.oid))
			}
			finding := fmt.Sprintf("%s: %d commits by %s\nPeak: %d commits in %dd\nCommits: %s",
				key.file, len(hashes), key.author, w.peak, window/secondsPerDay, strings.Join(hashes, " "))
			if w.peak >= 3 {
				if r != nil {
					r.failures = append(r.failures, fmt.Sprintf("%s: %d translation commits in %dd by %s", key.file, w.peak, window/secondsPerDay, key.author))
				}
				failures = append(failures, finding)
			} else {
				warnings = append(warnings, finding)
			}
		}
	}
	// Print the shared advice once, at the highest severity present.
	const title = "Multiple translation commits"
	advice := translationAdvice
	if r != nil && !log.IsLevelEnabled(log.DebugLevel) {
		advice = []string{"Fix: Squash trivial commits by the same author. Keep other authors separate.", translationAdvice[len(translationAdvice)-1]}
	}
	if len(failures) == 0 {
		reportFindings(title, log.WarnLevel, warnings, advice...)
	} else {
		reportFindings(title, log.WarnLevel, warnings)
		reportFindings(title, log.ErrorLevel, failures, advice...)
	}
	return len(failures)
}

var translationAdvice = []string{
	"Reason:",
	"  - Atomic code commits help explain individual changes,",
	"    simplify review and support git bisect.",
	"  - Translation updates rarely need this level of granularity.",
	"    Later commits often correct mistakes in earlier ones.",
	"  - Keeping these intermediate changes adds unnecessary",
	"    history and redundant objects to the repository.",
	"  - Git's localization guidelines in po/README.md explicitly",
	"    recommend squashing trivial l10n commits to keep the",
	"    history clear.",
	"Fix: Squash trivial commits by the same author to keep the history clear.",
	"  1. Run git rebase -i <base> on your branch. Use the parent of the",
	"     earliest related commit as <base>.",
	"  2. Keep the first commit and mark later related changes as squash or fixup.",
	"  3. Summarize the changes in the combined commit message.",
	"Note: Keep other authors' commits separate. Check which commit precedes",
	"      each squash or fixup before saving the rebase plan.",
	"See: https://github.com/git/git/blob/master/po/README.md",
}
