package util

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/git-l10n/git-po-helper/repository"
)

type reviewPreparation struct {
	target  *CompareTarget
	paths   ReviewPathSet
	context *ReviewContext
}

// inspectReviewArtifacts checks all artifact names, including the formats
// that are not currently selected and dangling directory entries.
func inspectReviewArtifacts(paths ReviewPathSet) (hasInput, hasOther bool, err error) {
	entries, err := os.ReadDir(paths.BaseDir)
	if err != nil {
		return false, false, err
	}
	batchPrefix := paths.BaseName + reviewBatchResultPrefix
	for _, entry := range entries {
		name := entry.Name()
		switch name {
		case paths.BaseName + reviewInputPOSuffix, paths.BaseName + ReviewInputJSONSuffix:
			hasInput = true
		case paths.BaseName + reviewOutputPOSuffix, paths.BaseName + reviewOutputJSONSuffix,
			filepath.Base(paths.PendingPO), filepath.Base(paths.ResultJSON),
			filepath.Base(paths.ReviewTodoJSONPath()), filepath.Base(paths.ReviewDoneJSONPath()),
			filepath.Base(paths.ReviewBatchTxtPath()):
			hasOther = true
		default:
			hasOther = hasOther || (strings.HasPrefix(name, batchPrefix) && strings.HasSuffix(name, ".json"))
		}
	}
	return hasInput, hasOther, nil
}

func reviewArtifactError(paths ReviewPathSet, err error) error {
	return fmt.Errorf("review artifacts in %q: %w; archive the entire review artifact set before retrying", paths.BaseDir, err)
}

func (context *ReviewContext) sameSources(other *ReviewContext) bool {
	return context.OldFile == other.OldFile && context.NewFile == other.NewFile &&
		context.BaseCommit == other.BaseCommit && context.HeadCommit == other.HeadCommit &&
		context.WorktreeHeadCommit == other.WorktreeHeadCommit &&
		(context.NewRevision == "") == (other.NewRevision == "") &&
		context.OldSourceDigest == other.OldSourceDigest && context.NewSourceDigest == other.NewSourceDigest
}

// prepareReview verifies active artifacts before callers can modify them.
// A missing context with an existing input preserves legacy behavior.
func prepareReview(target *CompareTarget, paths ReviewPathSet) (*reviewPreparation, error) {
	hasInput, hasOther, err := inspectReviewArtifacts(paths)
	if err != nil {
		return nil, reviewArtifactError(paths, err)
	}
	prep := &reviewPreparation{target: target, paths: paths}
	if err := prep.prepare(hasInput, hasOther); err != nil {
		return nil, reviewArtifactError(paths, err)
	}
	return prep, nil
}

func (prep *reviewPreparation) prepare(hasInput, hasOther bool) error {
	var saved *ReviewContext
	if hasInput {
		var err error
		saved, err = loadReviewInputContext(prep.paths.InputPO)
		if err != nil || saved == nil {
			return err
		}
	}
	if !hasInput && hasOther {
		return fmt.Errorf("existing review artifacts have no input")
	}

	fixed, current, err := prepareReviewSourceContext(prep.target)
	if err != nil {
		return err
	}
	prep.target, prep.context = fixed, current
	if saved != nil {
		if !saved.sameSources(current) {
			return fmt.Errorf("review request or source digest does not match the saved context")
		}
		prep.context = saved
		return saved.ValidateInput(prep.paths.InputPO)
	}

	catalog, err := prep.extractCatalog()
	if err != nil {
		return err
	}
	return writeReviewInputDocument(prep.paths.InputPO, catalog, current)
}

func (prep *reviewPreparation) extractCatalog() (*GettextJSON, error) {
	pot := filepath.Join(PoDir, GitPot)
	if repository.Opened() {
		pot = filepath.Join(repository.WorkDir(), pot)
	}
	oldCatalog, newCatalog, err := LoadCompareCatalogs(prep.target)
	if err != nil {
		return nil, err
	}
	prep.context.Checks = checkReviewCatalogs(oldCatalog, newCatalog, pot)
	catalog := extractReviewCatalog(oldCatalog, newCatalog, false)
	if err := prep.checkSources(); err != nil {
		return nil, err
	}
	return catalog, nil
}

func (prep *reviewPreparation) checks() *ReviewChecks {
	if prep.context == nil {
		return nil
	}
	return prep.context.Checks
}

func (prep *reviewPreparation) selectedInput() string {
	return prep.paths.InputPO
}

func (prep *reviewPreparation) checkSources() error {
	for _, source := range []struct{ path, digest string }{
		{prep.target.OldFile, prep.context.OldSourceDigest},
		{prep.target.NewFile, prep.context.NewSourceDigest},
	} {
		if source.digest == "" {
			continue
		}
		current, err := readReviewSourceDigest(source.path)
		if err != nil {
			return err
		}
		if current != source.digest {
			return fmt.Errorf("review source %q changed during preparation", source.path)
		}
	}
	return nil
}

// finish checks that the agent left the bound input and its context intact.
func (prep *reviewPreparation) finish() error {
	current, err := loadReviewInputContext(prep.paths.InputPO)
	if err == nil && !reflect.DeepEqual(current, prep.context) {
		if prep.context == nil {
			err = fmt.Errorf("unexpected review context appeared during legacy review")
		} else {
			err = fmt.Errorf("review context changed during review")
		}
	}
	if err == nil && current != nil {
		err = prep.checkSources()
		if err == nil {
			err = current.ValidateInput(prep.paths.InputPO)
		}
	}
	if err != nil {
		return reviewArtifactError(prep.paths, err)
	}
	return nil
}
