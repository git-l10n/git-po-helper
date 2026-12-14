package util

import (
	"fmt"
	"path/filepath"

	"github.com/git-l10n/git-po-helper/repository"
)

// ReviewPrecheck binds deterministic checks to the original review input bytes.
type ReviewPrecheck struct {
	InputDigest string `json:"input_digest"`
	ReviewChecks
}

func (precheck *ReviewPrecheck) matchesInput(path string) bool {
	if precheck == nil {
		return false
	}
	data, err := readReviewInput(path)
	return err == nil && precheck.InputDigest == reviewDigest(data)
}

func savedReviewPrecheck(paths ReviewPathSet) *ReviewPrecheck {
	saved, err := loadReviewJSONFromFile(paths.ResultJSON)
	if err == nil {
		return saved.Precheck
	}
	return nil
}

func (prep *reviewPreparation) beginPrecheck(result *AgentRunResult) (*ReviewPrecheck, bool, error) {
	if err := checkReviewOutputPaths(prep.paths); err != nil {
		return nil, false, err
	}
	if err := prep.finish(); err != nil {
		return nil, false, err
	}
	paths := prep.paths
	precheck := savedReviewPrecheck(paths)
	if !precheck.matchesInput(paths.InputPO) {
		precheck = nil
	}
	if precheck == nil && prep.context != nil {
		input, err := prep.context.readBoundInput(paths.InputPO)
		if err != nil {
			return nil, false, err
		}
		pot := filepath.Join(PoDir, GitPot)
		if repository.Opened() {
			pot = filepath.Join(repository.WorkDir(), pot)
		}
		checks, err := CheckReviewEntries(prep.target, pot)
		if err != nil {
			return nil, false, err
		}
		if err := prep.checkSources(); err != nil {
			return nil, false, err
		}
		precheck = &ReviewPrecheck{InputDigest: reviewDigest(input), ReviewChecks: *checks}
	}
	result.reviewPrepared = true
	if precheck == nil {
		return nil, false, nil
	}
	result.reviewChecks = &precheck.ReviewChecks
	if !prep.context.hasEmptyCatalog() || !precheck.hasObsoleteRisk() {
		return precheck, false, nil
	}
	if !precheck.matchesInput(paths.InputPO) {
		return nil, false, fmt.Errorf("review precheck input digest does not match %q", paths.InputPO)
	}
	err := saveReviewJSON(&ReviewResult{Issues: []ReviewIssue{}, Precheck: precheck}, paths.ResultJSON)
	return precheck, true, err
}

func (r *ReviewResult) checks() *ReviewChecks {
	if r.Precheck != nil {
		return &r.Precheck.ReviewChecks
	}
	return nil
}
