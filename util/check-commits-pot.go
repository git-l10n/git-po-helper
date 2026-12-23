package util

import (
	"bytes"
	"fmt"
	"os/exec"
	"path"
	"sort"
	"strings"
	"sync"

	log "github.com/sirupsen/logrus"
)

func (s *checkSession) standalonePot(c treeChange) bool {
	return s != nil && s.policy != genericProject && c.status != 'D' && !c.modeOnly() &&
		c.newMode == "100644" && path.Dir(c.path) == "po" && strings.HasSuffix(c.path, ".pot")
}

func (p *treePolicy) checkPot(commit string, c treeChange) CheckResult {
	prompt := fmt.Sprintf("[%s@%s]", c.path, AbbrevCommit(commit))
	fail := func(err error) CheckResult {
		log.Errorf("%s %s", diagnosticLine(prompt), diagnosticLine(err.Error()))
		return CheckError
	}
	s, err := p.snapshot(commit)
	if err != nil {
		return fail(err)
	}
	s.checksFor(c.path).content = true
	if s.collision(c.path) || s.entries[c.path].newOID != c.newOID {
		return fail(fmt.Errorf("ambiguous template path"))
	}
	if err := p.prepare([]string{c.newOID}); err != nil {
		return fail(err)
	}
	data, err := exec.Command("git", "cat-file", "blob", c.newOID).Output()
	if err != nil {
		return fail(err)
	}
	configs, err := p.configVariables(s)
	return assessGitPot(c.path, commit, data, configs, err).report(prompt)
}

func (p *treePolicy) configVariables(s *treeSnapshot) ([]string, error) {
	const dir = "Documentation/config"
	if err := s.loadParents(dir); err != nil {
		return nil, err
	}
	tree := s.entries[dir]
	if tree.newMode != "040000" || s.collision(dir) {
		return nil, fmt.Errorf("missing or ambiguous %s tree", dir)
	}
	if p.configDocs == nil {
		p.configDocs = make(map[string]func() ([]string, error))
	}
	if p.configDocs[tree.newOID] == nil {
		p.configDocs[tree.newOID] = sync.OnceValues(func() ([]string, error) {
			return p.readConfigDocs(s, dir)
		})
	}
	return p.configDocs[tree.newOID]()
}

func (p *treePolicy) readConfigDocs(s *treeSnapshot, dir string) ([]string, error) {
	if err := s.loadParents(dir + "/"); err != nil {
		return nil, err
	}
	var names, ids, configs []string
	for name, entry := range s.entries {
		if path.Dir(name) == dir && (entry.newMode == "100644" || entry.newMode == "100755") &&
			(path.Ext(name) == ".txt" || path.Ext(name) == ".adoc") {
			names = append(names, name)
			ids = append(ids, entry.newOID)
		}
	}
	if err := p.prepare(ids); err != nil {
		return nil, err
	}
	sort.Strings(names)
	for _, name := range names {
		data, err := exec.Command("git", "cat-file", "blob", s.entries[name].newOID).Output()
		if err != nil {
			return nil, fmt.Errorf("read %q: %w", name, err)
		}
		items, err := parseConfigManpage(name, bytes.NewReader(data), false)
		if err != nil {
			return nil, err
		}
		configs = append(configs, items...)
	}
	return configs, nil
}
