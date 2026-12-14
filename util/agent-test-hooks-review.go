package util

import (
	"fmt"
	"os"
	"strings"

	"github.com/git-l10n/git-po-helper/config"
	log "github.com/sirupsen/logrus"
)

// ReviewPostResult is returned by review's PostProcess and holds the aggregated
// score and merged review JSON for display in ReportSummary and for the caller.
type ReviewPostResult struct {
	Score      int
	Aggregated *ReviewResult
}

// agentTestHooksReview cleans review output files before each loop.
// workflowReview PostCheck performs pending/input validation.
type agentTestHooksReview struct{}

type reviewRunSnapshot struct {
	baseDir  string
	input    []byte
	context  *ReviewContext
	precheck *ReviewPrecheck
	err      error
}

func captureReviewRun(ps ReviewPathSet, result *ReviewResult) *reviewRunSnapshot {
	snapshot := &reviewRunSnapshot{baseDir: ps.BaseDir}
	// Resolve lazy statistics while the run's files are still available.
	if _, err := result.GetTotalEntries(); err != nil {
		snapshot.err = err
		return snapshot
	}
	snapshot.context, snapshot.err = loadReviewInputContext(ps.InputPO)
	if snapshot.err == nil {
		if snapshot.context == nil {
			snapshot.err = fmt.Errorf("missing embedded context in %q", ps.InputPO)
		} else {
			snapshot.input, snapshot.err = snapshot.context.readBoundInput(ps.InputPO)
			if result.Precheck != nil && result.Precheck.InputDigest == reviewDigest(snapshot.input) {
				snapshot.precheck = result.Precheck
			}
		}
	}
	return snapshot
}

func (agentTestHooksReview) CleanupBeforeLoop(ctx *AgentRunContext, runNum, totalRuns int) error {
	poFile := ""
	if ctx != nil && ctx.Target != nil {
		poFile = ctx.Target.NewFile
	}
	paths := GetReviewPathSet(poFile)
	lock, err := lockReviewResults(paths.BaseDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	cleanReviewOutputFilesForTest(paths)
	return nil
}

func (agentTestHooksReview) ValidateAfterPreCheck(ctx *AgentRunContext, cfg *config.AgentConfig) error {
	return nil
}

func (agentTestHooksReview) ValidateAfterPostCheck(ctx *AgentRunContext, cfg *config.AgentConfig) error {
	if !ctx.Success() || ctx.Result == nil || ctx.Result.ReviewResult == nil {
		return nil
	}
	poFile := ""
	if ctx.Target != nil {
		poFile = ctx.Target.NewFile
	}
	ctx.reviewSnapshot = captureReviewRun(GetReviewPathSet(poFile), ctx.Result.ReviewResult)
	return nil
}

// PostProcess aggregates review JSONs from all runs (same msgid takes lowest score),
// saves the merged JSON, applies it to the output PO, and returns the aggregated score and result.
func (agentTestHooksReview) PostProcess(results []TestRunResult, cfg *config.AgentConfig) (interface{}, error) {
	var first *reviewRunSnapshot
	var reviewJSONs []*ReviewResult

	for i := range results {
		result := &results[i]
		if result.Error != nil {
			log.Errorf("loop %d: agent-run returned error: %v", result.RunNumber, result.Error)
			continue
		}
		if !result.Success() {
			continue
		}
		if result.ReviewResult == nil {
			return nil, fmt.Errorf("loop %d: missing successful review report", result.RunNumber)
		}
		if result.Ctx == nil || result.Ctx.reviewSnapshot == nil {
			return nil, fmt.Errorf("loop %d: missing successful review snapshot", result.RunNumber)
		}
		snapshot := result.Ctx.reviewSnapshot
		if snapshot.err != nil {
			return nil, fmt.Errorf("loop %d: invalid successful review snapshot: %w", result.RunNumber, snapshot.err)
		}
		if first == nil {
			first = snapshot
		} else if !first.context.sameSources(snapshot.context) || first.context.InputDigest != snapshot.context.InputDigest {
			return nil, fmt.Errorf("loop %d: review sources or input differ across successful runs", result.RunNumber)
		}
		reviewJSONs = append(reviewJSONs, result.ReviewResult)
		score, _ := result.Score()
		totalEntries, _ := result.ReviewResult.GetTotalEntries()
		log.Infof("loop %d: review score: %d (total_entries=%d, issues=%d)",
			result.RunNumber,
			score,
			totalEntries,
			len(result.ReviewResult.Issues))
	}

	aggregated := aggregateReviewJSONResult(reviewJSONs, false)
	if aggregated == nil {
		return &ReviewPostResult{}, nil
	}
	baseDir := first.baseDir
	info, err := os.Stat(baseDir)
	if err != nil {
		return nil, fmt.Errorf("open successful review directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("successful review path %q is not a directory", baseDir)
	}
	lock, err := lockReviewResults(baseDir)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	ps := getReviewPathSetInDir(baseDir)
	if err := archiveReviewTestArtifacts(ps); err != nil {
		return nil, fmt.Errorf("archive current review artifacts: %w", err)
	}
	inputPath := getReviewPathSetInDir(baseDir).InputPO
	if err := os.WriteFile(inputPath, first.input, 0644); err != nil {
		return nil, fmt.Errorf("restore successful review input: %w", err)
	}
	ps = getReviewPathSetInDir(baseDir)
	if err := first.context.ValidateInput(ps.InputPO); err != nil {
		return nil, fmt.Errorf("validate restored review input: %w", err)
	}
	aggregated.Context = first.context
	aggregated.Precheck = first.precheck
	aggregated.SetReviewSource(ps.InputPO)
	aggregatedScore, err := aggregated.GetScore()
	if err != nil {
		return nil, fmt.Errorf("calculate aggregated review score: %w", err)
	}
	applied, err := applyReviewJSON(aggregated, ps.InputPO, ps.OutputPO)
	if err != nil {
		return nil, fmt.Errorf("apply aggregated review to %s: %w", ps.OutputPO, err)
	}
	appliedPath := ""
	if applied {
		appliedPath = ps.OutputPO
	}
	aggregated.SetReviewPaths(ps.ResultJSON, appliedPath)
	if err := saveReviewJSON(aggregated, ps.ResultJSON); err != nil {
		return nil, fmt.Errorf("save aggregated review JSON: %w", err)
	}
	log.Infof("aggregated review: score=%d/100 (from %d runs, %d unique issues)",
		aggregatedScore, len(reviewJSONs), len(aggregated.Issues))

	return &ReviewPostResult{Score: aggregatedScore, Aggregated: aggregated}, nil
}

// ReportSummary prints per-run status and the aggregated report (when postResult is *ReviewPostResult).
// Full review report for each run is produced by workflowReview.Report and shown via ReportOutput in the workflow.
func (agentTestHooksReview) ReportSummary(results []TestRunResult, cfg *config.AgentConfig, postResult interface{}) {
	var runScores []string
	w := ReportLabelWidth
	for _, result := range results {
		status := "FAIL"
		if result.Success() {
			status = "PASS"
		}
		s, _ := result.Score()
		fmt.Printf("  %-*s loop %d: %s (Score: %d/100)\n", w, "Run:", result.RunNumber, status, s)
		runScores = append(runScores, fmt.Sprintf("%d", s))
	}
	if len(runScores) > 0 {
		fmt.Printf("  %-*s (%s)\n", w, "Per-run scores:", strings.Join(runScores, ", "))
	}

	// Aggregated report: header + per-run scores, then use the same print as workflow Report
	if postResult != nil {
		if r, ok := postResult.(*ReviewPostResult); ok && r.Aggregated != nil {
			fmt.Println()
			fmt.Println("🧩 Aggregated review report (all issues merged)")
			fmt.Println()
			PrintReviewReportResult(r.Aggregated)
		}
	}
	flushStdout()
}
