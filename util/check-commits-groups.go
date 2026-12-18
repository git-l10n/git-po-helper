package util

import (
	"fmt"
	"path"
	"sort"
	"strings"

	log "github.com/sirupsen/logrus"
)

type translationKey struct{ file, author string }

type translationGroups map[translationKey][]string

func (groups translationGroups) add(file, author, commit string) {
	if author == "" || path.Dir(file) != PoDir || path.Ext(file) != ".po" {
		return
	}
	key := translationKey{file, author}
	for _, id := range groups[key] {
		if id == commit {
			return
		}
	}
	groups[key] = append(groups[key], commit)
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

func (groups translationGroups) report() {
	var findings []string
	for _, key := range groups.repeated() {
		var hashes []string
		for _, id := range groups[key] {
			hashes = append(hashes, AbbrevCommit(id))
		}
		findings = append(findings, fmt.Sprintf("%s: %d commits by %s\nCommits: %s",
			key.file, len(hashes), key.author, strings.Join(hashes, " ")))
	}
	reportFindings("Multiple translation commits", log.WarnLevel, findings,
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
		"See: https://github.com/git/git/blob/master/po/README.md")
}
