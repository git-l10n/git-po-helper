package util

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"

	log "github.com/sirupsen/logrus"
)

type commitRecord struct {
	parents []string
	result  CheckResult
}

type prCoverage struct {
	edits                 map[string]int
	session               *checkSession
	base, mergeBase, head string
	total                 int
	history               map[string]*commitRecord
	final                 []treeChange
	finalPathsKnown       bool
	incomplete            []string
	policy                treePolicy
}

func (p *prCoverage) report(result CheckResult) {
	var totalBytes, largest int64
	for _, size := range p.policy.sizes {
		totalBytes += size
		if size > largest {
			largest = size
		}
	}
	log.Debugf("range blobs: %d unique, %d bytes, largest %d bytes", len(p.policy.sizes), totalBytes, largest)
	checked := 0
	for _, record := range p.history {
		if record.result != CheckError {
			checked++
		}
	}
	paths := "final paths: unknown"
	if p.finalPathsKnown {
		paths = fmt.Sprintf("%d final paths", len(p.final))
	}
	if p.session != nil && p.session.report != nil {
		if p.base != p.mergeBase {
			log.Infof("Comparison revisions: merge base %s, head %s", p.mergeBase, p.head)
		}
		if p.finalPathsKnown {
			paths = reportCount(len(p.final), "final path")
		}
		p.session.report.finish(p, checked, paths, result)
		return
	}
	log.Infof("Range coverage: base %s, merge base %s, head %s; %d of %d commits checked, %s",
		p.base, p.mergeBase, p.head, checked, p.total, paths)
	for _, reason := range p.incomplete {
		executionLog().Errorf("Incomplete range coverage: %s", reason)
	}
}

const fullOIDPattern = "([[:xdigit:]]{40}|[[:xdigit:]]{64})"

var fullObjectID = regexp.MustCompile("^" + fullOIDPattern + "$")
var zeroOID = regexp.MustCompile("^0{40,}$")

// Peel the resolved object ID. Appending ^{commit} to a :/ search would
// change the regular expression Git uses to find the commit.
func resolveRangeCommit(oid string) (string, error) {
	out, err := exec.Command("git", "rev-parse", "--verify", oid+"^{commit}").Output()
	commit := strings.TrimSpace(string(out))
	if err != nil || !fullObjectID.MatchString(commit) {
		return "", fmt.Errorf("missing or invalid range commit %s", oid)
	}
	return commit, nil
}

// Git expands A..B to B followed by ^A. Let Git resolve the entire
// argument so dots in a search pattern and omitted endpoints keep their
// rev-list meaning.
func resolveTwoDotRange(rev string) (*prCoverage, error) {
	left, right, ok := strings.Cut(rev, "..")
	if !ok || rev == ".." || strings.HasPrefix(rev, "-") || strings.HasPrefix(right, ".") || zeroOID.MatchString(left) {
		return nil, nil
	}
	// A single search with a parent suffix (e.g. HEAD^{/a..b}^!) can
	// also expand to one positive and one negative revision.
	if strings.LastIndex(left, "^{/") > strings.LastIndex(left, "}") {
		return nil, nil
	}
	out, err := exec.Command("git", "rev-parse", "--revs-only", "--end-of-options", rev, "--").Output()
	if err != nil {
		// Keep the diagnostic specific to the missing endpoint.
		if left != "" && exec.Command("git", "rev-parse", "--verify", "--end-of-options", left).Run() != nil {
			return nil, fmt.Errorf("missing or invalid range commit %s", left)
		}
		return nil, fmt.Errorf("missing or invalid range commit %s", right)
	}
	revs := strings.Fields(string(out))
	if len(revs) != 2 || !strings.HasPrefix(revs[1], "^") {
		return nil, nil
	}
	if !fullObjectID.MatchString(revs[0]) || !fullObjectID.MatchString(revs[1][1:]) {
		return nil, fmt.Errorf("invalid range expansion for %s", rev)
	}
	base, err := resolveRangeCommit(revs[1][1:])
	if err != nil {
		return nil, err
	}
	head, err := resolveRangeCommit(revs[0])
	if err != nil {
		return nil, err
	}
	return &prCoverage{base: base, head: head}, nil
}

// A single two-dot range has an unambiguous base and head. An all-zero
// base, such as a new-branch push, keeps the original traversal so the
// check does not walk unrelated history.
func resolvePR(revisions, paths []string) (*prCoverage, error) {
	if len(paths) != 0 || len(revisions) != 1 {
		return nil, nil
	}
	p, err := resolveTwoDotRange(revisions[0])
	if err != nil || p == nil {
		return nil, err
	}
	// A shallow boundary can conceal another best ancestor or a side branch.
	shallow, err := exec.Command("git", "rev-parse", "--is-shallow-repository").Output()
	if err != nil {
		return nil, fmt.Errorf("cannot determine whether the repository is shallow: %w", err)
	}
	if string(shallow) != "false\n" {
		return nil, fmt.Errorf("cannot verify range ancestry in a shallow clone; fetch complete history with git fetch --unshallow")
	}
	out, err := exec.Command("git", "merge-base", "--all", p.base, p.head).Output()
	bases := strings.Fields(string(out))
	if err != nil || len(bases) != 1 {
		return nil, fmt.Errorf("expected a unique merge base; fetch complete history or rebase the branch")
	}
	p.mergeBase = bases[0]
	return p, nil
}

type treeChange struct {
	path             string
	status           byte
	oldMode, newMode string
	oldOID, newOID   string
}

var rawChange = regexp.MustCompile("^:([0-7]{6}) ([0-7]{6}) ([0-9a-f]+) ([0-9a-f]+) ([ADMT])$")

func parseTreeChanges(data []byte) ([]treeChange, error) {
	fields := strings.Split(string(data), "\x00")
	if len(fields)%2 != 1 || fields[len(fields)-1] != "" {
		return nil, fmt.Errorf("truncated raw tree diff")
	}
	var changes []treeChange
	for i := 0; i+1 < len(fields); i += 2 {
		m := rawChange.FindStringSubmatch(fields[i])
		if m == nil || len(m[3]) != len(m[4]) || !fullObjectID.MatchString(m[3]) || fields[i+1] == "" {
			return nil, fmt.Errorf("invalid raw tree diff record %q", fields[i])
		}
		c := treeChange{path: fields[i+1], status: m[5][0], oldMode: m[1], newMode: m[2], oldOID: m[3], newOID: m[4]}
		if (c.oldMode == "000000") != (c.status == 'A') || (c.newMode == "000000") != (c.status == 'D') ||
			(strings.Trim(c.oldOID, "0") == "") != (c.status == 'A') || (strings.Trim(c.newOID, "0") == "") != (c.status == 'D') {
			return nil, fmt.Errorf("inconsistent raw tree diff record %q", fields[i])
		}
		changes = append(changes, c)
	}
	return changes, nil
}

func diffTrees(parent, commit string) ([]treeChange, error) {
	args := []string{"diff-tree", "-r", "--raw", "-z", "--no-renames", "--no-abbrev", "--no-commit-id", "--ignore-submodules=none"}
	if parent == "" {
		args = append(args, "--root")
	} else {
		args = append(args, parent)
	}
	out, err := exec.Command("git", append(args, commit, "--")...).Output()
	if err != nil {
		if parent != "" && missingShallowParent(commit, parent) {
			return nil, fmt.Errorf("cannot check changes because this shallow clone lacks parent %s; fetch more history or run git fetch --unshallow", parent)
		}
		return nil, fmt.Errorf("git diff-tree failed for %s: %w", commit, err)
	}
	return parseTreeChanges(out)
}

// Diagnose only the failed comparison at a recorded shallow boundary.
// A missing object elsewhere can indicate a damaged repository.
func missingShallowParent(commit, parent string) bool {
	path, err := exec.Command("git", "rev-parse", "--git-path", "shallow").Output()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(strings.TrimSuffix(string(path), "\n"))
	if err != nil {
		return false
	}
	for _, oid := range strings.Fields(string(data)) {
		if oid == commit {
			return exec.Command("git", "cat-file", "-e", parent).Run() != nil
		}
	}
	return false
}

// A path differs from every parent iff it occurs in every raw diff. Git
// compares the mode and object ID, including absence on either side.
// A surviving TEAMS file is special: check it once if it differs from
// any parent. New team membership is still relative to the first parent.
func (s *checkSession) getCommitChanges(commit string, parents []string, tipPO map[string]bool) ([]treeChange, error) {
	if len(parents) == 0 {
		return diffTrees("", commit)
	}
	for _, parent := range parents {
		if !fullObjectID.MatchString(parent) {
			return nil, fmt.Errorf("invalid parent object ID %q", parent)
		}
	}
	changes, err := diffTrees(parents[0], commit)
	if err != nil {
		return nil, err
	}
	if tipPO != nil && len(parents) > 1 && s.policy != genericProject {
		s.potPaths = []string{}
		for _, change := range changes {
			if s.standalonePot(change) {
				s.potPaths = append(s.potPaths, change.path)
			} else if catalogPath(change.path) && change.newMode == "100644" && !change.modeOnly() {
				// Preserve inherited catalogs for the final check only.
				tipPO[change.path] = false
				s.recordCatalogChange(change)
			}
		}
	}
	for _, parent := range parents[1:] {
		diff, err := diffTrees(parent, commit)
		if err != nil {
			return nil, err
		}
		changed := make(map[string]treeChange, len(diff))
		var teams treeChange
		for _, change := range diff {
			changed[change.path] = change
			if change.path == "po/TEAMS" && change.status != 'D' {
				teams = change
			}
		}
		common := changes[:0]
		for _, change := range changes {
			other, ok := changed[change.path]
			if ok || (change.path == "po/TEAMS" && change.status != 'D') {
				// Preserve a type or mode transition relative to any parent.
				if ok && (other.status == 'T' || other.status == 'M' && other.oldMode != other.newMode) {
					// Keep first-parent content evidence for the tip check.
					if _, content := tipPO[change.path]; !content || !other.modeOnly() {
						change = other
					}
				}
				common = append(common, change)
				if change.path == "po/TEAMS" {
					teams = treeChange{}
				}
			}
		}
		if teams.path != "" {
			common = append(common, teams)
		}
		changes = common
	}
	return changes, nil
}

func (p *prCoverage) checkFinal(poDeleted map[string]bool) CheckResult {
	if p.session.report != nil && !log.IsLevelEnabled(log.DebugLevel) {
		log.Infof("Range final changes: %s..%s", AbbrevCommit(p.mergeBase), AbbrevCommit(p.head))
	} else {
		log.Infof("Range final changes: %s..%s", p.mergeBase, p.head)
	}
	var err error
	p.final, err = diffTrees(p.mergeBase, p.head)
	if err != nil {
		p.incomplete = append(p.incomplete, err.Error())
		return CheckError
	}
	p.finalPathsKnown = true
	_, result := p.checkTree("final", p.head, []string{p.mergeBase}, p.final, poDeleted)
	if result != CheckError && p.session.policy != genericProject {
		if err := p.reviewTeams(); err != nil {
			executionLog().Errorf("cannot compare po/TEAMS: %v", err)
			result = CheckError
		}
	}
	if result == CheckError {
		p.incomplete = append(p.incomplete, "final file check failed")
	}
	return result
}
