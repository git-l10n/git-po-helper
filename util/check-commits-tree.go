package util

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/git-l10n/git-po-helper/repository"
	log "github.com/sirupsen/logrus"
)

const (
	treeDenied     = "tree.path-denied"
	treeMode       = "tree.mode-invalid"
	treeReview     = "tree.review-required"
	attributesPath = "po/.gitattributes"
)

func catalogPath(path string) bool {
	if !strings.HasPrefix(path, "po/") || !strings.HasSuffix(path, ".po") {
		return false
	}
	// Validate the locale during content checks so a misspelling cannot
	// exempt a catalog from syntax, translation or template checks.
	return !strings.Contains(path[3:], "/")
}

// Classify the original Git path, before converting it to any filesystem path.
func treeRule(c treeChange) (string, string) {
	if !utf8.ValidString(c.path) || strings.IndexFunc(c.path, unicode.IsControl) >= 0 {
		return treeDenied, "invalid path encoding or control character"
	}
	if c.status != 'D' && (c.newMode != "100644" || c.status == 'T' || (c.status == 'M' && c.oldMode != c.newMode)) {
		return treeMode, "expected a regular 100644 blob without a type or mode change"
	}
	if !strings.HasPrefix(c.path, "po/") && c.path != l10nWorkflow {
		return treeDenied, "outside allowed paths (po/ and " + l10nWorkflow + ")"
	}
	if c.status == 'D' && (c.path == "po/TEAMS" || c.path == attributesPath) {
		return treeDenied, "cannot delete " + c.path
	}
	if c.path == "po/TEAMS" {
		return "", ""
	}
	if !catalogPath(c.path) {
		return treeReview, "non-catalog change requires review"
	}
	if c.status == 'D' {
		return treeReview, "catalog deletion requires review"
	}
	return "", ""
}

type fileChecks struct {
	blocked, content, locations, filterDenied bool
}

type treeSnapshot struct {
	entries   map[string]treeChange
	conflicts map[string]bool
	filters   map[string]string
	listed    map[string]bool
	checks    map[string]*fileChecks
}

func (s *treeSnapshot) checksFor(path string) *fileChecks {
	if s.checks[path] == nil {
		s.checks[path] = &fileChecks{}
	}
	return s.checks[path]
}

// Load the directories needed for catalog and attribute checks up front.
func readSnapshot(commit string) (*treeSnapshot, error) {
	s := &treeSnapshot{
		entries:   make(map[string]treeChange),
		conflicts: make(map[string]bool),
		filters:   make(map[string]string),
		listed:    make(map[string]bool),
		checks:    make(map[string]*fileChecks),
	}
	if err := s.listTree("", commit); err != nil {
		return nil, err
	}
	if dir := s.entries["po"]; dir.newMode == "040000" {
		if err := s.listTree("po/", dir.newOID); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Inspect siblings along changed paths without walking unrelated subtrees
// or fetching their blobs in a partial clone.
func (s *treeSnapshot) loadParents(path string) error {
	for i := 0; i < len(path); i++ {
		if path[i] != '/' || s.listed[path[:i+1]] {
			continue
		}
		dir := s.entries[path[:i]]
		if dir.newMode != "040000" {
			return fmt.Errorf("missing directory %q in result tree", path[:i])
		}
		if err := s.listTree(path[:i+1], dir.newOID); err != nil {
			return err
		}
	}
	return nil
}

func (s *treeSnapshot) listTree(prefix, tree string) error {
	seen := make(map[string]string)
	out, err := exec.Command("git", "ls-tree", "--full-tree", "-z", tree).Output()
	if err != nil {
		return fmt.Errorf("cannot list %s tree %s: %w", prefix, tree, err)
	}
	if len(out) > 0 && out[len(out)-1] != 0 {
		return fmt.Errorf("truncated tree %s", tree)
	}
	for _, line := range strings.Split(string(out), "\x00") {
		if line == "" {
			continue
		}
		pair := strings.SplitN(line, "\t", 2)
		fields := strings.Fields(pair[0])
		if len(pair) != 2 || len(fields) != 3 || !fullObjectID.MatchString(fields[2]) {
			return fmt.Errorf("invalid tree entry %q", line)
		}
		name := prefix + pair[1]
		key := strings.ToLower(name)
		if other, ok := seen[key]; ok && name != other {
			s.conflicts[name] = true
			s.conflicts[other] = true
		}
		seen[key] = name
		if prefix == "po/" || prefix == "Documentation/config/" || name == ".gitattributes" || name == ".mailmap" || fields[0] == "040000" {
			s.entries[name] = treeChange{path: name, newMode: fields[0], newOID: fields[2]}
		}
	}
	s.listed[prefix] = true
	return nil
}

func (s *treeSnapshot) collision(path string) bool {
	for i := 0; i < len(path); i++ {
		if path[i] == '/' && s.conflicts[path[:i]] {
			return true
		}
	}
	return s.conflicts[path]
}

// A non-regular attributes file can make Git read unrelated blob bytes as
// rules. Skip filter lookup for that snapshot and keep catalog reads.
func (s *treeSnapshot) attributesUnsafe() bool {
	for _, path := range []string{".gitattributes", attributesPath} {
		entry, ok := s.entries[path]
		if ok && (entry.newMode != "100644" || s.collision(path)) {
			return true
		}
	}
	return false
}

// Even with --source, info/attributes overrides committed rules. Use a
// private bare Git directory sharing only the original object store.
func (p *treePolicy) initAttributes(width int) error {
	if p.attrDir != "" {
		return nil
	}
	out, err := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-path", "objects").Output()
	if err != nil {
		return fmt.Errorf("cannot locate object store: %w", err)
	}
	dir, err := os.MkdirTemp("", "git-po-attrs-*")
	if err != nil {
		return err
	}
	format := "sha1"
	if width == 64 {
		format = "sha256"
	}
	initCmd := exec.Command("git", "init", "--bare", "--template=", "--object-format="+format, dir)
	initCmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	if err := initCmd.Run(); err != nil {
		os.RemoveAll(dir)
		return fmt.Errorf("cannot initialize attribute lookup: %w", err)
	}
	p.attrDir = dir
	p.objects = strings.TrimSuffix(string(out), "\n")
	return nil
}

func (p *treePolicy) cleanup() {
	if p.attrDir != "" {
		os.RemoveAll(p.attrDir)
	}
}

func (p *treePolicy) attributes(s *treeSnapshot, commit string, paths []string) error {
	var pending []string
	for _, path := range paths {
		if _, ok := s.filters[path]; !ok {
			pending = append(pending, path)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	if err := p.initAttributes(len(commit)); err != nil {
		return err
	}
	var ids []string
	for _, path := range []string{".gitattributes", attributesPath} {
		if entry, ok := s.entries[path]; ok && entry.newMode == "100644" {
			ids = append(ids, entry.newOID)
		}
	}
	if err := p.prepare(ids); err != nil {
		return err
	}
	cmd := exec.Command("git", "-c", "core.attributesFile="+os.DevNull, "check-attr", "--source="+commit, "-z", "--stdin", "filter")
	cmd.Dir = p.attrDir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_DIR=" + p.attrDir, "GIT_OBJECT_DIRECTORY=" + p.objects,
		"GIT_ATTR_NOSYSTEM=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	if alternates := os.Getenv("GIT_ALTERNATE_OBJECT_DIRECTORIES"); alternates != "" {
		cmd.Env = append(cmd.Env, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+alternates)
	}
	cmd.Stdin = strings.NewReader(strings.Join(pending, "\x00") + "\x00")
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("git check-attr failed at %s: %w", commit, err)
	}
	parts := strings.Split(string(out), "\x00")
	if len(parts) != 3*len(pending)+1 || parts[len(parts)-1] != "" {
		return fmt.Errorf("invalid attribute output at %s", commit)
	}
	for i, name := range pending {
		if parts[3*i] != name || parts[3*i+1] != "filter" {
			return fmt.Errorf("unexpected attribute at %s for %q", commit, name)
		}
		s.filters[name] = parts[3*i+2]
	}
	return nil
}

type treePolicy struct {
	configDocs       map[string]func() ([]string, error)
	attrDir, objects string
	snapshots        map[string]*treeSnapshot
	sizes            map[string]int64
}

func (p *treePolicy) snapshot(commit string) (*treeSnapshot, error) {
	if p.snapshots == nil {
		p.snapshots = make(map[string]*treeSnapshot)
		p.sizes = make(map[string]int64)
	}
	if s := p.snapshots[commit]; s != nil {
		return s, nil
	}
	s, err := readSnapshot(commit)
	if err == nil {
		p.snapshots[commit] = s
	}
	return s, err
}

// Size accounting is per unique OID. Do not enforce uncalibrated limits.
func (p *treePolicy) prepare(oids []string) error {
	var ids []string
	seen := map[string]bool{}
	for _, id := range oids {
		if _, ok := p.sizes[id]; !ok && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	if len(ids) == 0 {
		return nil
	}
	query := func(noFetch bool) ([]string, error) {
		cmd := exec.Command("git", "cat-file", "--batch-check")
		if noFetch {
			cmd.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1")
		}
		cmd.Stdin = strings.NewReader(strings.Join(ids, "\n") + "\n")
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("cannot inspect range blobs: %w", err)
		}
		lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
		if len(lines) != len(ids) {
			return nil, fmt.Errorf("incomplete blob metadata")
		}
		return lines, nil
	}
	partial := repository.Config().GetBool("remote.origin.promisor", false)
	lines, err := query(partial)
	if err != nil {
		return err
	}
	if partial {
		var missing []string
		for i, line := range lines {
			if line == ids[i]+" missing" {
				missing = append(missing, ids[i])
			}
		}
		if len(missing) > 0 {
			if err := fetchBlobIDs(missing); err != nil {
				log.Warnf("batch fetch failed; retrying on demand: %v", err)
			}
			lines, err = query(false)
			if err != nil {
				return err
			}
		}
	}
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[0] != ids[i] || fields[1] != "blob" {
			return fmt.Errorf("missing or invalid blob %s", ids[i])
		}
		size, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || size < 0 {
			return fmt.Errorf("invalid size for %s", ids[i])
		}
		p.sizes[ids[i]] = size
	}
	return nil
}

func supportedFilter(value string) bool {
	return value == "gettext-no-location" || value == "gettext-no-line-number"
}

func (s *treeSnapshot) checkFilter(stage, commit, path string) CheckResult {
	value := s.filters[path]
	if supportedFilter(value) {
		return CheckPassed
	}
	checks := s.checksFor(path)
	if checks.filterDenied {
		return CheckFailed
	}
	checks.filterDenied = true
	if s.attributesUnsafe() {
		log.Errorf("%s %s %s %q: cannot verify filter: check mode and case of .gitattributes and po/.gitattributes", treeDenied, stage, commit, path)
	} else {
		log.Errorf("%s %s %s %q: unsupported filter %q; set gettext-no-location or gettext-no-line-number in the same commit", treeDenied, stage, commit, path, value)
	}
	return CheckFailed
}

func (p *treePolicy) checkTemplates(head string, touched map[string]bool, session *checkSession) CheckResult {
	if len(touched) == 0 {
		return CheckPassed
	}
	s, err := p.snapshot(head)
	if err != nil {
		executionLog().Error(err)
		return CheckError
	}
	var paths, ids []string
	blobs := map[string]string{}
	result := CheckPassed
	for path := range touched {
		c, exists := s.entries[path]
		if !exists || s.checksFor(path).blocked {
			continue
		}
		if !catalogPath(path) || c.newMode != "100644" || s.collision(path) {
			log.Errorf("%s final %s %q: invalid catalog at head (mode %s)", treeMode, head, path, c.newMode)
			result = result.Merge(CheckFailed)
			continue
		}
		paths = append(paths, path)
		ids = append(ids, c.newOID)
		blobs[path] = c.newOID
		if task := session.regressions[path]; task != nil && task.oldOID != "" {
			if err := p.prepare([]string{task.oldOID}); err != nil {
				task.baselineErr = err
			}
		}
	}
	sort.Strings(paths)
	if err := p.prepare(ids); err != nil {
		executionLog().Error(err)
		return CheckError
	}
	return result.Merge(session.checkUnfinishedBlobs(head, paths, blobs))
}
