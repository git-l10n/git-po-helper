// Package util provides business logic for agent-test review command.
package util

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/git-l10n/git-po-helper/config"
	log "github.com/sirupsen/logrus"
)

// CmdAgentTestReview implements the agent-test review command logic.
// It runs the agent-run review operation multiple times and calculates an average score.
// outputBase: base path for review output files (e.g. "po/review"); empty uses default.
// useLocalOrchestration: if true, use local orchestration (--use-local-orchestration);
// otherwise use agent with po/AGENTS.md (default).
func CmdAgentTestReview(agentName string, target *CompareTarget, runs int, skipConfirmation bool, outputBase string, useLocalOrchestration bool, batchSize int) error {
	// Require user confirmation before proceeding
	if err := ConfirmAgentTestExecution(skipConfirmation); err != nil {
		return err
	}

	cfg, err := LoadAgentConfigForCmd()
	if err != nil {
		log.Errorf("failed to load agent configuration: %v", err)
		return err
	}

	runs = ResolveAgentTestRuns(cfg, runs)

	log.Infof("starting agent-test review with %d runs", runs)

	// Run the test
	_, err = RunAgentTestReview(cfg, agentName, target, runs, outputBase, useLocalOrchestration, batchSize)
	if err != nil {
		log.Errorf("agent-test execution failed: %v", err)
		return fmt.Errorf("agent-test failed: %w", err)
	}

	log.Infof("agent-test review completed successfully")
	return nil
}

// cleanReviewOutputFilesForTest removes all review output files before each test run
// for a fresh start. Backs up the core files first.
func cleanReviewOutputFilesForTest(ps ReviewPathSet) {
	corePaths := reviewTestCorePaths(ps)
	backupFileIfExists(corePaths...)
	for _, p := range append(corePaths, reviewTestIntermediatePaths(ps)...) {
		_ = os.Remove(p)
	}
	if batches, err := reviewTestBatchPaths(ps); err == nil {
		for _, p := range batches {
			_ = os.Remove(p)
		}
	}
}

func reviewTestCorePaths(ps ReviewPathSet) []string {
	return []string{
		filepath.Join(ps.BaseDir, ps.BaseName+reviewInputPOSuffix),
		filepath.Join(ps.BaseDir, ps.BaseName+ReviewInputJSONSuffix),
		filepath.Join(ps.BaseDir, ps.BaseName+reviewOutputPOSuffix),
		filepath.Join(ps.BaseDir, ps.BaseName+reviewOutputJSONSuffix),
		ps.ResultJSON,
		ps.ContextJSON,
	}
}

func reviewTestIntermediatePaths(ps ReviewPathSet) []string {
	return []string{
		ps.PendingPO,
		ps.ReviewBatchTxtPath(),
		ps.ReviewTodoJSONPath(),
		ps.ReviewDoneJSONPath(),
	}
}

func reviewTestBatchPaths(ps ReviewPathSet) ([]string, error) {
	entries, err := os.ReadDir(ps.BaseDir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ps.BaseName+reviewBatchResultPrefix) && strings.HasSuffix(name, ".json") {
			paths = append(paths, filepath.Join(ps.BaseDir, name))
		}
	}
	return paths, nil
}

// archiveReviewTestArtifacts moves active files out of the report's search paths.
func archiveReviewTestArtifacts(ps ReviewPathSet) error {
	batches, err := reviewTestBatchPaths(ps)
	if err != nil {
		return err
	}
	archive, err := os.MkdirTemp(ps.BaseDir, ps.BaseName+"-archive-")
	if err != nil {
		return err
	}
	paths := append(reviewTestCorePaths(ps), reviewTestIntermediatePaths(ps)...)
	for _, path := range append(paths, batches...) {
		if err := os.Rename(path, filepath.Join(archive, filepath.Base(path))); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("move %q into %q: %w", path, archive, err)
		}
	}
	return nil
}

// RunAgentTestReview runs the agent-test review operation multiple times.
// It calls RunAgentReview for each run (dispatches to local or prompt orchestration),
// aggregates JSON results (for same msgid takes lowest score), and saves one aggregated
// JSON at the end. No per-run backup.
// Returns scores for each run and error. Aggregated score is computed in PostProcess and shown in ReportSummary.
// outputBase: base path for review output files (e.g. "po/review"); empty uses default.
// useLocalOrchestration: if true, use local orchestration; otherwise use agent with po/AGENTS.md.
func RunAgentTestReview(cfg *config.AgentConfig, agentName string, target *CompareTarget, runs int, outputBase string, useLocalOrchestration bool, batchSize int) ([]TestRunResult, error) {
	if _, err := SelectAgent(cfg, agentName); err != nil {
		return nil, err
	}

	return RunAgentTestWorkflowLoops(func() AgentRunWorkflow {
		return NewWorkflowReview(agentName, target, useLocalOrchestration, batchSize)
	}, agentTestHooksReview{}, cfg, runs)
}
