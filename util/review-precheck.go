package util

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/git-l10n/git-po-helper/repository"
	log "github.com/sirupsen/logrus"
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

func (precheck *ReviewPrecheck) needsPOT() bool {
	if precheck == nil {
		return false
	}
	if precheck.POTStatus != "" {
		return precheck.POTStatus == reviewPOTMissing
	}
	// Older results only recorded the missing-file warning.
	const prefix = "missing "
	suffix := "; " + skippedPOTCheck
	if !strings.HasPrefix(precheck.Warning, prefix) || !strings.HasSuffix(precheck.Warning, suffix) {
		return false
	}
	path := strings.TrimSuffix(strings.TrimPrefix(precheck.Warning, prefix), suffix)
	template := filepath.Join(PoDir, GitPot)
	return path == template || strings.HasSuffix(path, string(filepath.Separator)+template)
}

func reviewArtifactGitEnv() ([]string, error) {
	vars, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		return nil, err
	}
	local := make(map[string]bool)
	for _, name := range strings.Fields(string(vars)) {
		local[name] = true
	}
	env := []string{}
	for _, entry := range os.Environ() {
		name := strings.SplitN(entry, "=", 2)[0]
		if !local[name] {
			env = append(env, entry)
		}
	}
	return env, nil
}

func reviewArtifactGit(dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = env
	return cmd.Output()
}

// refreshReviewPrecheck initializes a report precheck or retries its skipped POT check.
// The caller holds the review result directory lock.
func refreshReviewPrecheck(paths ReviewPathSet, result *ReviewResult) error {
	if result.Context == nil || (result.Precheck != nil && !result.Precheck.needsPOT()) {
		return nil
	}
	data, err := result.Context.readBoundInput(paths.InputPO)
	if err != nil {
		return nil
	}
	digest := reviewDigest(data)
	if result.Precheck != nil && result.Precheck.InputDigest != digest {
		return nil
	}
	env, err := reviewArtifactGitEnv()
	if err != nil {
		return nil
	}
	rootOutput, err := reviewArtifactGit(paths.BaseDir, env, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil
	}
	root := strings.TrimSuffix(string(rootOutput), "\n")
	pot := filepath.Join(root, PoDir, GitPot)
	var updated *ReviewPrecheck
	if result.Precheck == nil {
		checks, err := checkBoundReviewSources(result.Context, root, env, pot)
		if err != nil {
			log.Warnf("Review precheck unavailable: %v", err)
			return nil
		}
		updated = &ReviewPrecheck{InputDigest: digest, ReviewChecks: *checks}
	} else {
		keys, err := reviewPOTKeys(pot)
		if err != nil {
			return nil
		}
		catalog, err := LoadFileToGettextJSON(data, paths.InputPO)
		if err != nil {
			return err
		}
		updated = &ReviewPrecheck{InputDigest: digest, ReviewChecks: ReviewChecks{POTStatus: reviewPOTChecked}}
		updated.addNonAuthoritativeRisks(catalog.Entries, keys)
		for _, risk := range result.Precheck.Risks {
			if risk.Reason != ReviewRiskNonAuthoritative {
				updated.Risks = append(updated.Risks, risk)
			}
		}
	}

	return saveRefreshedReviewPrecheck(paths, result, updated)
}

func saveRefreshedReviewPrecheck(paths ReviewPathSet, result *ReviewResult, updated *ReviewPrecheck) error {
	agentLock, err := lockPromptReview(paths.BaseDir, true)
	if err != nil || agentLock == nil {
		return err
	}
	defer agentLock.Close()

	if !updated.matchesInput(paths.InputPO) {
		return nil
	}
	// Preserve the existing result fields and skip the update if the saved
	// precheck changed while the template was being checked.
	file, err := os.Open(paths.ResultJSON)
	if err != nil {
		return err
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil
	}
	var saved *ReviewPrecheck
	if field := document["precheck"]; field != nil {
		if err := json.Unmarshal(field, &saved); err != nil {
			return nil
		}
	}
	if !reflect.DeepEqual(saved, result.Precheck) {
		return nil
	}
	document["precheck"], err = json.Marshal(updated)
	if err != nil {
		return err
	}
	current, err := os.Stat(paths.ResultJSON)
	if err != nil {
		return err
	}
	if !os.SameFile(info, current) || !info.ModTime().Equal(current.ModTime()) || info.Size() != current.Size() {
		return nil
	}
	// A precheck update leaves batch and translation freshness unchanged.
	if err := saveReviewJSONDocument(document, paths.ResultJSON, info.ModTime()); err != nil {
		return err
	}
	result.Precheck = updated
	return nil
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
	lock, err := lockReviewResults(paths.BaseDir)
	if err != nil {
		return nil, false, err
	}
	defer lock.Close()
	if !precheck.matchesInput(paths.InputPO) {
		return nil, false, fmt.Errorf("review precheck input digest does not match %q", paths.InputPO)
	}
	err = saveReviewJSON(&ReviewResult{Issues: []ReviewIssue{}, Precheck: precheck}, paths.ResultJSON)
	return precheck, true, err
}

func (r *ReviewResult) checks() *ReviewChecks {
	if r.Precheck != nil {
		return &r.Precheck.ReviewChecks
	}
	return nil
}
