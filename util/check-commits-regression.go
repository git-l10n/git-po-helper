package util

import (
	"errors"
	"fmt"
	"sort"

	"github.com/git-l10n/git-po-helper/flag"
	log "github.com/sirupsen/logrus"
)

type regressionTask struct {
	mergeBase, head, path, oldOID string
	edits                         int
	baselineErr                   error
	digest                        [32]byte
	delta                         *translationDelta
}

func (s *checkSession) regressionsEnabled() bool {
	if s.git != nil {
		return s.git.GetEffectiveAction() != DefaultPotActionNo
	}
	return s.policy == localGitProject && flag.GitHubActionEvent() == "" &&
		s.project("Git", "").GetEffectiveAction() != DefaultPotActionNo
}

func (p *prCoverage) planRegressions() map[string]*regressionTask {
	if !p.finalPathsKnown || p.edits == nil {
		return nil
	}
	tasks := make(map[string]*regressionTask)
	for _, c := range p.final {
		if !catalogPath(c.path) || c.newMode != "100644" || c.modeOnly() {
			continue
		}
		task := &regressionTask{mergeBase: p.mergeBase, head: p.head, path: c.path, edits: p.edits[c.path]}
		if c.status != 'A' {
			if c.oldMode != "100644" {
				continue
			}
			task.oldOID = c.oldOID
		}
		tasks[c.path] = task
	}
	return tasks
}

func (p *prCoverage) reportEdits() {
	var names []string
	for name := range p.edits {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if p.session.regressions[name] != nil && !log.IsLevelEnabled(log.DebugLevel) {
			continue
		}
		log.Infof("Translation history %q: %d edit(s)", name, p.edits[name])
	}
}

func baselineCatalog(path, revision, oid string) (*translationCatalog, error) {
	data, err := readCatalogBlob(path, revision, oid)
	if err != nil {
		return nil, err
	}
	po, _, err := extractGitCatalog(data, CheckPassed)
	if err != nil {
		return nil, err
	}
	idx, err := indexMessages(po.Entries)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errPoContent, err)
	}
	entries, err := extractPoForChecks(path, revision, data)
	if err != nil {
		return nil, err
	}
	catalog, err := newTranslationCatalog(idx, entries.Original)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errPoContent, err)
	}
	return catalog, nil
}

func (task *regressionTask) compare(snap *templateSnapshot, idx messageIndex, entries []decodedPoEntry) CheckResult {
	return task.compareWithSession(snap, idx, entries, nil)
}

func (task *regressionTask) compareWithSession(snap *templateSnapshot, idx messageIndex, entries []decodedPoEntry, session *checkSession) CheckResult {
	task.digest = snap.digest
	head, err := newTranslationCatalog(idx, entries)
	if err != nil {
		log.Errorf("Cannot compare %q: %v", task.path, err)
		return CheckFailed
	}
	var base *translationCatalog
	result := CheckPassed
	if task.oldOID != "" {
		err = task.baselineErr
		if err == nil {
			base, err = baselineCatalog(task.path, task.mergeBase, task.oldOID)
		}
		if err != nil && !errors.Is(err, errPoContent) {
			executionLog().Errorf("Cannot read translation baseline %q at %s: %v", task.path, task.mergeBase, err)
			result = CheckError
		}
	}
	d := compareTranslations(snap.messages, base, head)
	if session != nil {
		result = result.Merge(session.finishUnicode(catalogRevision{task.head, task.path}, snap, base, head))
	}
	if err != nil {
		d.unavailable = "baseline: " + err.Error()
	}
	task.delta = &d
	if d.review != "" || d.lost != 0 {
		result = result.Merge(CheckFailed)
	}
	return result
}
