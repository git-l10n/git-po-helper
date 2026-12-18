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
	var lines []string
	for _, key := range groups.repeated() {
		var hashes []string
		for _, id := range groups[key] {
			hashes = append(hashes, AbbrevCommit(id))
		}
		lines = append(lines, fmt.Sprintf("%s: %d commits by %s", key.file, len(hashes), key.author),
			strings.Join(hashes, " "))
	}
	if len(lines) == 0 {
		return
	}
	lines = append(lines,
		"Squash trivial commits to make history clear.",
		"https://github.com/git/git/blob/master/po/README.md",
		"Translation updates rarely need individual review, bisection or reversion.",
		"Consider git rebase -i <base> to keep your first related commit and",
		"use squash or fixup for later trivial changes. Summarize the main changes.",
		"Keep other authors' commits separate. If commits are interleaved,",
		"check the target first to avoid folding your changes into someone else's commit.")
	ReportDiagnostic("Multiple translation commits", log.WarnLevel, "", lines...)
}
