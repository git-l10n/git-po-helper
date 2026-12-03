package util

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

func reviewDigest(data []byte) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256(data))
}

func readReviewSourceDigest(path string) (string, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		if _, linkErr := os.Lstat(path); errors.Is(linkErr, os.ErrNotExist) {
			return ReviewSourceMissing, nil
		}
	}
	if err != nil {
		return "", fmt.Errorf("access review source %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("review source %q is not a regular file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read review source %q: %w", path, err)
	}
	return reviewDigest(data), nil
}

// prepareReviewSourceContext freezes a review target and captures its source
// digests where the comparison uses working files.
func prepareReviewSourceContext(target *CompareTarget) (*CompareTarget, *ReviewContext, error) {
	if target.OldCommit != "" || target.NewCommit != "" {
		return gitReviewContext(target)
	}
	oldDigest, err := readReviewSourceDigest(target.OldFile)
	if err != nil {
		return nil, nil, err
	}
	newDigest, err := readReviewSourceDigest(target.NewFile)
	if err != nil {
		return nil, nil, err
	}
	fixed := *target
	return &fixed, &ReviewContext{
		State: ReviewContextPreparing, OldFile: target.OldFile, NewFile: target.NewFile,
		OldSourceDigest: oldDigest, NewSourceDigest: newDigest,
	}, nil
}

const (
	ReviewContextPreparing = "preparing"
	ReviewContextBound     = "bound"

	// ReviewSourceMissing distinguishes an absent file from an empty file.
	ReviewSourceMissing = "missing"
)

var (
	reviewCommitPattern = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
	reviewDigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// ReviewCommit records a file-related commit at the time of review.
type ReviewCommit struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
}

// ReviewContext records the original sources and, when bound, the actual
// input used by a review. It is stored separately from Agent results.
type ReviewContext struct {
	State              string         `json:"state"`
	OldFile            string         `json:"old_file"`
	NewFile            string         `json:"new_file"`
	OldRevision        string         `json:"old_revision,omitempty"`
	NewRevision        string         `json:"new_revision"`
	BaseCommit         string         `json:"base_commit,omitempty"`
	HeadCommit         string         `json:"head_commit,omitempty"`
	UncommittedChanges *bool          `json:"uncommitted_changes,omitempty"`
	Commits            []ReviewCommit `json:"commits"`
	OldSourceDigest    string         `json:"old_source_digest,omitempty"`
	NewSourceDigest    string         `json:"new_source_digest,omitempty"`
	InputFile          string         `json:"input_file,omitempty"`
	InputFormat        string         `json:"input_format,omitempty"`
	InputDigest        string         `json:"input_digest,omitempty"`
	Checks             *ReviewChecks  `json:"checks,omitempty"`
}

func (context *ReviewContext) hasObsoleteRisk() bool {
	if context == nil || context.Checks == nil {
		return false
	}
	for _, risk := range context.Checks.Risks {
		if risk.Reason == ReviewRiskObsolete {
			return true
		}
	}
	return false
}

// Use the saved digest so changes to the input cannot hide a checks-only review.
func (context *ReviewContext) checksOnly() bool {
	return context.hasObsoleteRisk() && context.State == ReviewContextBound &&
		context.InputDigest == reviewDigest(nil)
}

func validReviewSourceDigest(digest string) bool {
	return digest == ReviewSourceMissing || reviewDigestPattern.MatchString(digest)
}

func (context *ReviewContext) validate() error {
	if context == nil || context.OldFile == "" || context.NewFile == "" {
		return fmt.Errorf("review context requires old_file and new_file")
	}
	if err := context.validateSources(); err != nil {
		return err
	}
	switch context.State {
	case ReviewContextPreparing:
		if context.InputFile != "" || context.InputFormat != "" || context.InputDigest != "" {
			return fmt.Errorf("preparing review context includes an input binding")
		}
	case ReviewContextBound:
		if context.InputFormat != "po" && context.InputFormat != "json" {
			return fmt.Errorf("invalid review input_format %q", context.InputFormat)
		}
		if name := context.InputFile; name == "" || name == "." || name == ".." || name != filepath.Base(name) || filepath.IsAbs(name) {
			return fmt.Errorf("invalid review input_file %q", name)
		}
		if !reviewDigestPattern.MatchString(context.InputDigest) {
			return fmt.Errorf("invalid review input_digest")
		}
	default:
		return fmt.Errorf("invalid review context state %q", context.State)
	}
	return nil
}

func (context *ReviewContext) validateSources() error {
	if context.BaseCommit == "" && context.HeadCommit == "" {
		if context.OldRevision != "" || context.NewRevision != "" || len(context.Commits) != 0 || context.UncommittedChanges != nil {
			return fmt.Errorf("two-file review context includes Git metadata")
		}
		if !validReviewSourceDigest(context.OldSourceDigest) || !validReviewSourceDigest(context.NewSourceDigest) {
			return fmt.Errorf("two-file review context requires valid old and new source digests")
		}
		return nil
	}

	if !reviewCommitPattern.MatchString(context.BaseCommit) || !reviewCommitPattern.MatchString(context.HeadCommit) || context.OldRevision == "" {
		return fmt.Errorf("review context requires full base and head commit IDs and an old revision")
	}
	for _, commit := range context.Commits {
		if !reviewCommitPattern.MatchString(commit.Hash) {
			return fmt.Errorf("invalid review commit hash %q", commit.Hash)
		}
	}
	if context.NewRevision == "" {
		if context.UncommittedChanges == nil || context.OldSourceDigest != "" || !validReviewSourceDigest(context.NewSourceDigest) {
			return fmt.Errorf("worktree review context requires its change status and new source digest")
		}
	} else if context.UncommittedChanges != nil || context.OldSourceDigest != "" || context.NewSourceDigest != "" {
		return fmt.Errorf("commit-range review context includes working file metadata")
	}
	return nil
}

// ValidateInput checks that the selected input matches a bound context.
func (context *ReviewContext) ValidateInput(path string) error {
	_, err := context.readBoundInput(path)
	return err
}

func (context *ReviewContext) readBoundInput(path string) ([]byte, error) {
	if err := context.validate(); err != nil {
		return nil, err
	}
	if context.State != ReviewContextBound {
		return nil, fmt.Errorf("review context state %q has no input binding", context.State)
	}
	if name := filepath.Base(path); name != context.InputFile {
		return nil, fmt.Errorf("selected review input %q does not match bound input %q", name, context.InputFile)
	}
	data, err := readReviewInput(path)
	if err != nil {
		return nil, err
	}
	if reviewDigest(data) != context.InputDigest {
		return nil, fmt.Errorf("review input digest does not match %q", path)
	}
	return data, nil
}

func readReviewInput(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("access review input %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("review input %q is not a regular file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read review input %q: %w", path, err)
	}
	return data, nil
}

// LoadReviewContext reads and validates a sidecar. A missing sidecar is
// reported through an error matching os.ErrNotExist.
func LoadReviewContext(path string) (*ReviewContext, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if _, statErr := os.Lstat(path); !errors.Is(statErr, os.ErrNotExist) {
				return nil, fmt.Errorf("access review context: %v", err)
			}
		}
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("review context %q is not a regular file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read review context: %v", err)
	}
	var context ReviewContext
	if err := json.Unmarshal(data, &context); err != nil {
		return nil, fmt.Errorf("decode review context %s: %w", path, err)
	}
	if err := context.validate(); err != nil {
		return nil, fmt.Errorf("validate review context %s: %w", path, err)
	}
	return &context, nil
}

// SaveReviewContext validates a sidecar and atomically replaces its contents.
func SaveReviewContext(path string, context *ReviewContext) error {
	if err := context.validate(); err != nil {
		return fmt.Errorf("validate review context %s: %w", path, err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	encoder := json.NewEncoder(tmp)
	encoder.SetIndent("", "  ")
	writeErr := encoder.Encode(context)
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
