package util

import (
	"bytes"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strings"

	log "github.com/sirupsen/logrus"
)

// A missing registry is empty. An ambiguous or malformed one is unknown:
// it must not turn a repair into a list of apparent team additions.
func (p *treePolicy) teamIndex(s *treeSnapshot) (map[string]Team, error) {
	const path = "po/TEAMS"
	index := make(map[string]Team)
	entry, ok := s.entries[path]
	if !ok {
		return index, nil
	}
	if entry.newMode != "100644" || s.collision(path) || s.checksFor(path).blocked {
		return nil, nil
	}
	if err := p.prepare([]string{entry.newOID}); err != nil {
		return nil, err
	}
	data, err := exec.Command("git", "cat-file", "blob", entry.newOID).Output()
	if err != nil {
		return nil, fmt.Errorf("read blob %s: %w", entry.newOID, err)
	}
	teams, syntax, err := readTeams(bytes.NewReader(data), true)
	if err != nil || len(syntax) != 0 {
		return nil, err
	}
	for _, team := range teams {
		index[teamLanguageCode(team.Language)] = team
	}
	return index, nil
}

// Compare net changes so a catalog and its registration may land in either
// order. Ordinary translation edits need no additional blobs.
func (p *prCoverage) reviewTeams() error {
	changed := false
	added := make(map[string]bool)
	for _, c := range p.final {
		if c.path == "po/TEAMS" {
			if c.status == 'D' {
				return nil // already rejected by tree policy
			}
			changed = true
		} else if c.status == 'A' && catalogPath(c.path) {
			code := strings.TrimSuffix(strings.TrimPrefix(c.path, "po/"), ".po")
			if len(ValidateLocale(code)) == 0 {
				added[code] = true
			}
		}
	}
	if !changed && len(added) == 0 {
		return nil
	}
	head, err := p.policy.snapshot(p.head)
	if err != nil {
		return err
	}
	current, err := p.policy.teamIndex(head)
	if err != nil || current == nil {
		return err
	}
	var previous map[string]Team
	if changed {
		base, err := p.policy.snapshot(p.mergeBase)
		if err != nil {
			return err
		}
		previous, err = p.policy.teamIndex(base)
		if err != nil {
			return err
		}
	}
	reportTeamChanges(head, previous, current, added)
	return nil
}

func reportTeamChanges(head *treeSnapshot, previous, current map[string]Team, added map[string]bool) {
	var warnings, notes []string
	for _, code := range slices.Sorted(maps.Keys(previous)) {
		old := previous[code]
		now, ok := current[code]
		if !ok {
			path := "po/" + code + ".po"
			if head.entries[path].newMode == "100644" && !head.collision(path) {
				warnings = append(warnings, fmt.Sprintf("po/TEAMS: team removed for %q", path))
				delete(added, code)
			}
			continue
		}
		if old.Leader != now.Leader {
			switch {
			case old.Leader.Email == "":
				notes = append(notes, fmt.Sprintf("po/TEAMS: %q Leader assigned", code))
			case now.Leader.Email == "":
				warnings = append(warnings, fmt.Sprintf("po/TEAMS: %q Leader removed", code))
			default:
				warnings = append(warnings, fmt.Sprintf("po/TEAMS: %q Leader changed", code))
			}
		}
		if old.Repository != "" && old.Repository != now.Repository {
			action := "changed"
			if now.Repository == "" {
				action = "removed"
			}
			warnings = append(warnings, fmt.Sprintf("po/TEAMS: %q Repository %s", code, action))
		}
	}
	if previous != nil {
		for _, code := range slices.Sorted(maps.Keys(current)) {
			if _, ok := previous[code]; !ok {
				notes = append(notes, fmt.Sprintf("po/TEAMS: new team %q", code))
			}
		}
	}
	for _, code := range slices.Sorted(maps.Keys(added)) {
		path := "po/" + code + ".po"
		if _, ok := current[code]; !ok && !head.checksFor(path).blocked {
			warnings = append(warnings, fmt.Sprintf("%s: no team registered in po/TEAMS", path))
		}
	}
	reportFindings("Team changes", log.WarnLevel, warnings)
	reportFindings("Team registrations", log.InfoLevel, notes)
}
