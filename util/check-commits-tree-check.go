package util

import (
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"github.com/git-l10n/git-po-helper/flag"
	log "github.com/sirupsen/logrus"
)

// Run policy on every comparison. Only content checks for the same snapshot
// can be reused between the head commit and the final merge-base comparison.
func (p *prCoverage) checkTree(stage, commit string, parents []string, changes []treeChange, touched map[string]bool) ([]string, CheckResult) {
	policy := &p.policy
	if len(changes) == 0 {
		return nil, CheckPassed
	}
	failed := func(err error) ([]string, CheckResult) {
		executionLog().Errorf("tree %s %s: %v", stage, commit, err)
		return nil, CheckError
	}
	s, err := policy.snapshot(commit)
	if err != nil {
		return failed(err)
	}
	result := CheckPassed
	finding := func(c treeChange, rule, reason string) {
		const format = "%s %s %s %q (%s -> %s): %s"
		if rule == treeReview {
			if r := p.session.report; r != nil {
				r.review(c.path, stage, commit, reason)
				if !log.IsLevelEnabled(log.DebugLevel) {
					return
				}
			}
			log.Warnf(format, rule, stage, commit, c.path, c.oldMode, c.newMode, reason)
			return
		}
		log.Errorf(format, rule, stage, commit, c.path, c.oldMode, c.newMode, reason)
		result = result.Merge(CheckFailed)
		s.checksFor(c.path).blocked = true
	}
	var catalogs []string
	candidates := map[string]treeChange{}
	attrChanged := false
	checkFilters := !flag.NoCheckFilter()
	attrsUnsafe := checkFilters && s.attributesUnsafe()
	removed := map[string][]string{}
	added := map[string][]string{}
	for _, c := range changes {
		if c.status == 'D' {
			removed[c.oldOID] = append(removed[c.oldOID], c.path)
		}
		if c.status == 'A' {
			added[c.newOID] = append(added[c.newOID], c.path)
		}
	}
	for _, c := range changes {
		rule, reason := treeRule(c)
		// Recursive diffs show a file-to-directory change as a deletion
		// followed by additions below the old name.
		if c.status == 'D' && catalogPath(c.path) && s.entries[c.path].newMode == "040000" {
			c.newMode = "040000"
			rule, reason = treeMode, "directory replaces catalog"
		}
		if c.status != 'D' {
			if err := s.loadParents(c.path); err != nil {
				return failed(err)
			}
		}
		if c.status != 'D' && s.collision(c.path) {
			rule, reason = treeDenied, "case collision in result tree"
		}
		if c.status == 'A' && len(removed[c.newOID]) == 1 && len(added[c.newOID]) == 1 {
			log.Infof("tree.move %s %s %q -> %q", stage, commit, removed[c.newOID][0], c.path)
		}
		if rule != "" {
			finding(c, rule, reason)
		}
		if c.path == attributesPath || c.path == ".gitattributes" {
			attrChanged = true
		}
		if rule != "" && rule != treeReview {
			continue
		}
		if catalogPath(c.path) {
			catalogs = append(catalogs, c.path)
			touched[c.path] = true
		}
		if c.status != 'D' && (c.path == "po/TEAMS" || strings.HasSuffix(c.path, ".po") || p.session.standalonePot(c)) {
			candidates[c.path] = c
		}
	}
	if checkFilters && !attrsUnsafe {
		if err := policy.collectFilters(stage, commit, parents, s, candidates, attrChanged, finding); err != nil {
			return failed(err)
		}
	}
	var names, ids []string
	for name := range candidates {
		names = append(names, name)
	}
	sort.Strings(names)
	var ready []treeChange
	for _, name := range names {
		c := candidates[name]
		checks := s.checksFor(name)
		if checks.blocked || checks.content || (c.status == 0 && checks.locations) {
			continue
		}
		// A filter violation does not make a validated blob unsafe to read.
		if checkFilters && catalogPath(name) && (c.status != 0 || flag.ReportFileLocations() == flag.ReportIssueError) {
			result = result.Merge(s.checkFilter(stage, commit, name))
		}
		ready = append(ready, c)
		ids = append(ids, c.newOID)
	}
	files := commitFileDiagnostics{session: p.session}
	if err := p.prepareContent(commit, ready, ids, &files, finding); err != nil {
		return failed(err)
	}
	for _, c := range ready {
		checks := s.checksFor(c.path)
		if checks.blocked {
			continue
		}
		var check CheckResult
		if p.session.standalonePot(c) {
			check = policy.checkPot(commit, c)
		} else if c.status == 0 {
			// Attribute-only changes need no translation, header or typo checks.
			check = checkLocationBlob(commit, c, s.filters[c.path])
			checks.locations = true
		} else {
			check = files.checkBlob(commit, c, c.newOID, s.filters)
			checks.content = true
		}
		result = result.Merge(check)
	}
	reportDiagnostics("Team configuration", log.ErrorLevel, reportFiltered, "", files.teams)
	outputFor(CheckError).reportResultMessages("File access", log.ErrorLevel, "", files.access, true)
	return catalogs, result
}

type treeFinding func(treeChange, string, string)

// A change to .gitattributes can affect files absent from the raw diff.
func (p *treePolicy) collectFilters(stage, commit string, parents []string, s *treeSnapshot, candidates map[string]treeChange, attrChanged bool, finding treeFinding) error {
	var paths []string
	for path := range s.entries {
		if catalogPath(path) && (attrChanged || candidates[path].path != "") {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	if err := p.attributes(s, commit, paths); err != nil {
		return err
	}
	if attrChanged {
		for _, parent := range parents {
			old, err := p.snapshot(parent)
			if err != nil {
				return err
			}
			parentUnsafe := old.attributesUnsafe()
			if !parentUnsafe {
				if err := p.attributes(old, parent, paths); err != nil {
					return err
				}
			}
			for _, path := range paths {
				if !parentUnsafe && old.filters[path] == s.filters[path] {
					continue
				}
				if !parentUnsafe {
					log.Infof("tree.filter %s %s %q (parent %s): %q -> %q", stage, commit, path, parent, old.filters[path], s.filters[path])
				}
				if _, ok := candidates[path]; ok {
					continue
				}
				c := s.entries[path]
				c.oldMode = old.entries[path].newMode
				if c.newMode != "100644" || s.collision(path) {
					finding(c, treeMode, "invalid catalog affected by attribute change")
					continue
				}
				candidates[path] = c
			}
		}
	}

	return nil
}

func (p *prCoverage) prepareContent(commit string, ready []treeChange, ids []string, files *commitFileDiagnostics, finding treeFinding) error {
	policy := &p.policy
	var registry string
	for _, c := range ready {
		if c.path != "po/TEAMS" {
			continue
		}
		files.previousTeams = map[string]bool{}
		// Even in the final comparison, new teams are relative to the
		// first parent of the checked commit, not the PR merge base.
		record := p.history[commit]
		if record == nil || len(record.parents) == 0 {
			continue
		}
		parent, err := policy.snapshot(record.parents[0])
		if err != nil {
			return err
		}
		if previous, ok := parent.entries[c.path]; ok {
			if previous.newMode != "100644" || parent.collision(c.path) {
				finding(c, treeMode, "invalid previous team registry")
				continue
			}
			registry = previous.newOID
			ids = append(ids, registry)
		}
	}
	if err := policy.prepare(ids); err != nil {
		return err
	}
	if registry != "" {
		data, err := exec.Command("git", "cat-file", "blob", registry).Output()
		if err != nil {
			return fmt.Errorf("cannot read previous team registry: %w", err)
		}
		files.previousTeams = teamLanguageSet(data)
	}

	return nil
}

func checkLocationBlob(commit string, c treeChange, filter string) CheckResult {
	data, err := exec.Command("git", "cat-file", "blob", c.newOID).Output()
	if err != nil {
		executionLog().Errorf("cannot read %s %q: %v", commit, c.path, err)
		return CheckError
	}
	po, err := ParsePoEntries(data)
	if err != nil {
		log.Errorf("invalid PO at %s %q: %v", commit, c.path, err)
		return CheckFailed
	}
	fr := &FileRevision{Revision: commit, File: c.path, filter: &filter}
	msgs, result := checkPoFilterFormat(fr, po)
	return reportPoFilter(fr, fmt.Sprintf("[%s@%s]", c.path, AbbrevCommit(commit)), msgs, result)
}
