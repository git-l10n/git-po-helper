package util

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

// PreCheckResult holds pre-check outcome for all agent-run commands.
// Each command sets only the fields it uses; others remain zero.
type PreCheckResult struct {
	Error                error // Pre-validation error; nil = success
	AllEntries           int   // Update-pot/po: PO/POT msgid count before agent update
	UntranslatePoEntries int   // Translate: new (untranslated) entries before
	FuzzyPoEntries       int   // Translate: fuzzy entries before
	ReviewTotalEntries   int   // Review: total entries in review-input (.json or .po)
}

// PostCheckResult holds post-check outcome for all agent-run commands.
// Each command sets only the fields it uses; others remain zero.
// Use AgentRunContext.Success() and Score() for pass/fail and score; do not add Score here.
type PostCheckResult struct {
	Error                error // Post-validation error (incl. syntax validation); nil = success
	AllEntries           int   // Update-pot/po: PO/POT msgid count after agent update
	UntranslatePoEntries int   // Translate: new (untranslated) entries after
	FuzzyPoEntries       int   // Translate: fuzzy entries after
	ReviewPendingEntries int   // Review: remaining entries in review-pending.po
}

// AgentRunResult holds the result of a single agent-run execution.
// Pre/post check data lives in AgentRunContext; use ctx.Success() and ctx.Score() for pass/fail and score.
type AgentRunResult struct {
	AgentExecuted bool
	Error         error // AgentRun failure; nil when agent process succeeded

	// Review: set when from review; nil when not from review
	ReviewResult   *ReviewResult
	reviewPrepared bool
	reviewChecks   *ReviewChecks

	// Agent output (for saving logs in agent-test)
	AgentStdout []byte `json:"-"`
	AgentStderr []byte `json:"-"`

	// Agent diagnostics (filled by GetAgentDiagnostics from stream parse result; printed by PrintAgentDiagnosticsFromResult)
	NumTurns           int // Number of turns in the conversation
	AgentInputTokens   int // Usage input tokens when reported by agent JSON
	AgentOutputTokens  int // Usage output tokens when reported by agent JSON
	AgentDurationAPIMS int // API duration in milliseconds when reported by agent JSON
	ExecutionTime      time.Duration
}

// ReviewIssue score constants (0-3). Lower = more severe.
// Used for JSON "score" field in ReviewIssue.
const (
	ReviewIssueScoreCritical = 0 // critical issue (most severe)
	ReviewIssueScoreMajor    = 1 // major issue (serious)
	ReviewIssueScoreMinor    = 2 // minor issue (small)
	ReviewIssueScorePerfect  = 3 // no issue (perfect)
	ReviewIssueScoreMax      = 3 // maximum valid score

	// ReviewIssuePointsPerEntry is max points per entry for score calculation.
	ReviewIssuePointsPerEntry = ReviewIssueScoreMax
)

// ReviewIssueSeverityLabel returns the display label for an issue score
// (P0/P1/P2/P3). Used only in review report output; JSON still uses numeric score.
func ReviewIssueSeverityLabel(score int) string {
	return fmt.Sprintf("P%d", score)
}

// ReviewIssue represents a single issue in a review JSON result.
// MsgStr and SuggestMsgstr are always JSON arrays: one element for singular,
// multiple for plural forms (same shape as GettextEntry.MsgStr).
type ReviewIssue struct {
	MsgID         string   `json:"msgid"`                  // original msgid (singular)
	MsgStr        []string `json:"msgstr,omitempty"`       // original translation forms
	MsgIDPlural   string   `json:"msgid_plural,omitempty"` // original msgid (plural)
	Score         int      `json:"score"`                  // issue score (ReviewIssueScoreCritical..ReviewIssueScorePerfect)
	Description   string   `json:"description"`            // issue description
	SuggestMsgstr []string `json:"suggest_msgstr"`         // corrected translation forms
}

// UnmarshalJSON accepts msgstr and suggest_msgstr as JSON string or array of strings,
// normalizing to MsgStr and SuggestMsgstr []string (same shape as GettextEntry.MsgStr).
func (issue *ReviewIssue) UnmarshalJSON(data []byte) error {
	var aux struct {
		MsgID            string          `json:"msgid"`
		MsgStrRaw        json.RawMessage `json:"msgstr"`
		MsgIDPlural      string          `json:"msgid_plural,omitempty"`
		Score            int             `json:"score"`
		Description      string          `json:"description"`
		SuggestMsgstrRaw json.RawMessage `json:"suggest_msgstr"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	issue.MsgID = aux.MsgID
	issue.MsgIDPlural = aux.MsgIDPlural
	issue.Score = aux.Score
	issue.Description = aux.Description
	var err error
	if issue.MsgStr, err = unmarshalStringOrStringSlice(aux.MsgStrRaw, "msgstr"); err != nil {
		return err
	}
	if issue.SuggestMsgstr, err = unmarshalStringOrStringSlice(aux.SuggestMsgstrRaw, "suggest_msgstr"); err != nil {
		return err
	}
	return nil
}

// unmarshalStringOrStringSlice decodes raw as JSON string -> []string{s}, array -> []string, null/absent -> nil.
func unmarshalStringOrStringSlice(raw json.RawMessage, field string) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return []string{s}, nil
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr, nil
	}
	return nil, fmt.Errorf("%s: want string or array of strings", field)
}

// ReviewResult represents the overall review JSON format produced by an agent.
// TotalEntries/Score/CriticalCount/MajorCount/MinorCount are initialized on first Get* call via GetPoStats and CalculateReviewScore/CountReviewIssueScores.
// SetReviewSource sets the PO file used for TotalEntries (default ps.InputPO); SetReviewPaths sets ReportFile/AppliedFile.
type ReviewResult struct {
	TotalEntries int            `json:"total_entries"` // set from JSON; overwritten by init from GetPoStats(sourceFile)
	Issues       []ReviewIssue  `json:"issues"`
	Context      *ReviewContext `json:"-"`

	score         int
	criticalCount int
	majorCount    int
	minorCount    int

	sourceFile  string
	reportFile  string
	appliedFile string
	initOnce    sync.Once
	initErr     error
}

// SetReviewSource sets the PO file path used to initialize TotalEntries (e.g. ps.InputPO).
func (r *ReviewResult) SetReviewSource(sourceFile string) {
	if r == nil {
		return
	}
	r.sourceFile = sourceFile
}

// GetReviewSource returns the PO file path set by SetReviewSource.
func (r *ReviewResult) GetReviewSource() string {
	if r == nil {
		return ""
	}
	return r.sourceFile
}

// SetReviewPaths sets the report JSON path and applied PO path for GetReportFile/GetAppliedFile.
func (r *ReviewResult) SetReviewPaths(reportFile, appliedFile string) {
	if r == nil {
		return
	}
	r.reportFile = reportFile
	r.appliedFile = appliedFile
}

// init runs once: when sourceFile is set, GetPoStats(sourceFile) -> TotalEntries then score/counts;
// when sourceFile is empty (e.g. aggregated result), use existing TotalEntries/Issues and only set score/counts.
// If sourceFile is set but the file does not exist, initErr is set and TotalEntries remains 0.
func (r *ReviewResult) init() error {
	if r == nil {
		return nil
	}
	r.initOnce.Do(func() {
		if r.sourceFile != "" {
			if !Exist(r.sourceFile) {
				r.initErr = fmt.Errorf("file does not exist: %s (need review-input.json or review-input.po for total_entries)", r.sourceFile)
				return
			}
			stats, err := GetPoStats(r.sourceFile)
			if err != nil {
				r.initErr = fmt.Errorf("failed to count entries in %s: %w", r.sourceFile, err)
				return
			}
			r.TotalEntries = stats.Total()
		}
		score, err := CalculateReviewScore(r)
		if err != nil {
			r.initErr = fmt.Errorf("failed to calculate review score: %w", err)
			return
		}
		r.score = score
		critical, major, minor := CountReviewIssueScores(r)
		r.criticalCount = critical
		r.majorCount = major
		r.minorCount = minor
	})
	return r.initErr
}

// GetTotalEntries returns total entries (from GetPoStats on source file). Initializes on first call.
func (r *ReviewResult) GetTotalEntries() (int, error) {
	if r == nil {
		return 0, nil
	}
	if err := r.init(); err != nil {
		return 0, err
	}
	return r.TotalEntries, nil
}

// GetScore returns the 0-100 review score. Initializes on first call.
func (r *ReviewResult) GetScore() (int, error) {
	if r == nil {
		return 0, nil
	}
	if err := r.init(); err != nil {
		return 0, err
	}
	return r.score, nil
}

// GetCriticalCount returns the count of critical issues. Initializes on first call.
func (r *ReviewResult) GetCriticalCount() (int, error) {
	if r == nil {
		return 0, nil
	}
	if err := r.init(); err != nil {
		return 0, err
	}
	return r.criticalCount, nil
}

// GetMajorCount returns the count of major issues. Initializes on first call.
func (r *ReviewResult) GetMajorCount() (int, error) {
	if r == nil {
		return 0, nil
	}
	if err := r.init(); err != nil {
		return 0, err
	}
	return r.majorCount, nil
}

// GetMinorCount returns the count of minor issues. Initializes on first call.
func (r *ReviewResult) GetMinorCount() (int, error) {
	if r == nil {
		return 0, nil
	}
	if err := r.init(); err != nil {
		return 0, err
	}
	return r.minorCount, nil
}

// GetReportFile returns the report JSON file path set by SetReviewPaths.
func (r *ReviewResult) GetReportFile() (string, error) {
	if r == nil {
		return "", nil
	}
	return r.reportFile, nil
}

// GetAppliedFile returns the applied PO file path set by SetReviewPaths.
func (r *ReviewResult) GetAppliedFile() (string, error) {
	if r == nil {
		return "", nil
	}
	return r.appliedFile, nil
}

// PerfectCount returns the number of entries with no reported issue. Calls init; returns 0 on error.
func (r *ReviewResult) PerfectCount() int {
	if r == nil {
		return 0
	}
	if err := r.init(); err != nil {
		return 0
	}
	n := r.TotalEntries - (r.criticalCount + r.minorCount + r.majorCount)
	if n < 0 {
		return 0
	}
	return n
}

// IssueCount returns the number of issues that count as problems (score < ReviewIssueScorePerfect).
// Issues with score ReviewIssueScorePerfect are not counted as problems.
func (r *ReviewResult) IssueCount() int {
	if r == nil {
		return 0
	}
	n := 0
	for _, issue := range r.Issues {
		if issue.Score < ReviewIssueScorePerfect {
			n++
		}
	}
	return n
}

var (
	ReviewDefaultOutputFile = filepath.Join(PoDir, "review.json")
	// ReviewDefaultBase is the default base for Task 4 review paths (review).
	ReviewDefaultBase = "review"
)

const (
	// ReviewInputJSONSuffix and ReviewContextJSONSuffix are appended to the review base path.
	ReviewInputJSONSuffix   = reviewInputSuffix + ".json"
	ReviewContextJSONSuffix = "-context.json"

	reviewInputSuffix       = "-input"
	reviewInputPOSuffix     = reviewInputSuffix + ".po"
	reviewOutputSuffix      = "-output"
	reviewOutputPOSuffix    = reviewOutputSuffix + ".po"
	reviewOutputJSONSuffix  = reviewOutputSuffix + ".json"
	reviewBatchResultPrefix = "-result-"
)

// ReviewPathSet holds paths for Task 4 review workflow (AGENTS.md).
// Naming: review-input(.json|.po), review-pending.po, review-result.json,
// review-output(.json|.po), review-todo.json, review-done.json, review-batch.txt,
// review-result-<N>.json, review-context.json. For input/output, .json is preferred when both exist.
type ReviewPathSet struct {
	BaseDir     string // directory containing all review files (e.g. "po")
	BaseName    string // base name prefix (e.g. "review")
	InputPO     string // po/review-input.json or .po (extracted entries, immutable)
	PendingPO   string // po/review-pending.po (remaining entries to review)
	ResultJSON  string // po/review-result.json
	ContextJSON string // po/review-context.json
	OutputPO    string // po/review-output.json or .po
}

// resolveReviewL10nFile picks stem.json if present, else stem.po if present,
// else stem+defaultExt. Pass defaultExt ".po" for write-side defaults (local
// orchestration); use ".json" when matching an existing JSON input for new output.
func resolveReviewL10nFile(baseDir, stem, defaultExt string) string {
	jsonPath := filepath.Join(baseDir, stem+".json")
	poPath := filepath.Join(baseDir, stem+".po")
	if Exist(jsonPath) {
		return jsonPath
	}
	if Exist(poPath) {
		return poPath
	}
	if strings.EqualFold(defaultExt, ".json") {
		return jsonPath
	}
	return poPath
}

// IsReviewJSONPath reports whether path should be treated as gettext JSON by extension.
func IsReviewJSONPath(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".json")
}

// GetReviewPathSet returns paths for Task 4 review files under BaseDir.
// If pathName names an existing directory, BaseDir is that path (cleaned).
// If pathName names a file (or does not exist yet), BaseDir is its parent directory.
// If pathName is empty, BaseDir is PoDir when that directory exists, otherwise ".".
// review-input / review-output: prefer .json when that file exists, else .po.
// When neither exists, input defaults to .po (local orchestration); new output
// matches the resolved input extension (.json if input is .json).
func GetReviewPathSet(pathName string) ReviewPathSet {
	var baseDir string
	if strings.TrimSpace(pathName) != "" {
		pathName = filepath.Clean(pathName)
		if fi, err := os.Stat(pathName); err == nil && fi.IsDir() {
			baseDir = pathName
		} else {
			baseDir = filepath.Dir(pathName)
		}
	} else {
		if fi, err := os.Stat(PoDir); err == nil && fi.IsDir() {
			baseDir = PoDir
		} else {
			baseDir = "."
		}
	}
	return getReviewPathSetInDir(baseDir)
}

func getReviewPathSetInDir(baseDir string) ReviewPathSet {
	baseName := ReviewDefaultBase
	inputPath := resolveReviewL10nFile(baseDir, baseName+reviewInputSuffix, ".po")
	outputDefaultExt := ".po"
	if IsReviewJSONPath(inputPath) {
		outputDefaultExt = ".json"
	}
	return ReviewPathSet{
		BaseDir:     baseDir,
		BaseName:    baseName,
		InputPO:     inputPath,
		PendingPO:   filepath.Join(baseDir, baseName+"-pending.po"),
		ResultJSON:  filepath.Join(baseDir, baseName+"-result.json"),
		ContextJSON: filepath.Join(baseDir, baseName+ReviewContextJSONSuffix),
		OutputPO:    resolveReviewL10nFile(baseDir, baseName+reviewOutputSuffix, outputDefaultExt),
	}
}

// ReviewTodoJSONPath returns po/review-todo.json (AGENTS.md step 4).
func (p ReviewPathSet) ReviewTodoJSONPath() string {
	return filepath.Join(p.BaseDir, p.BaseName+"-todo.json")
}

// ReviewDoneJSONPath returns po/review-done.json (AGENTS.md step 5).
func (p ReviewPathSet) ReviewDoneJSONPath() string {
	return filepath.Join(p.BaseDir, p.BaseName+"-done.json")
}

// ReviewBatchTxtPath returns po/review-batch.txt (AGENTS.md step 4).
func (p ReviewPathSet) ReviewBatchTxtPath() string {
	return filepath.Join(p.BaseDir, p.BaseName+"-batch.txt")
}

// ReviewResultJSONPath returns po/review-result-<N>.json.
func (p ReviewPathSet) ReviewResultJSONPath(n int) string {
	return filepath.Join(p.BaseDir, p.BaseName+reviewBatchResultPrefix+strconv.Itoa(n)+".json")
}

// CalculateReviewScore calculates a 0-100 score from a ReviewJSONResult.
// The scoring model treats each entry as having a maximum of ReviewIssueScoreMax points.
// For each reported issue, the score is reduced by (ReviewIssueScoreMax - issue.Score).
// The final score is normalized to 0-100.
func CalculateReviewScore(review *ReviewResult) (int, error) {
	// If total_entries is 0, we can't calculate a meaningful score
	// This might happen if the calculation hasn't been performed yet
	if review.TotalEntries <= 0 {
		// If there are no entries, and no issues, we can consider it as perfect
		if len(review.Issues) == 0 {
			log.Debugf("no entries and no issues, returning perfect score of 100")
			return 100, nil
		}
		// If there are issues but no entries, this is an inconsistent state
		log.Debugf("calculate score failed: total_entries=%d but has %d issues", review.TotalEntries, len(review.Issues))
		return 0, fmt.Errorf("invalid review result: total_entries must be greater than 0, got %d", review.TotalEntries)
	}

	totalPossible := review.TotalEntries * ReviewIssuePointsPerEntry
	totalScore := totalPossible

	log.Debugf("calculating review score: total_entries=%d, total_possible=%d, issues_count=%d",
		review.TotalEntries, totalPossible, len(review.Issues))

	for i, issue := range review.Issues {
		if issue.Score < ReviewIssueScoreCritical || issue.Score > ReviewIssueScoreMax {
			log.Debugf("calculate score failed: issue[%d].score=%d (must be %d-%d)", i, issue.Score, ReviewIssueScoreCritical, ReviewIssueScoreMax)
			return 0, fmt.Errorf("invalid issue score %d: must be between %d and %d", issue.Score, ReviewIssueScoreCritical, ReviewIssueScoreMax)
		}
		deduction := ReviewIssueScoreMax - issue.Score
		totalScore -= deduction
		log.Debugf("issue[%d]: score=%d, deduction=%d, remaining=%d", i, issue.Score, deduction, totalScore)
	}

	if totalScore < 0 {
		log.Debugf("total score is negative (%d), clamping to 0", totalScore)
		totalScore = 0
	}

	scorePercent := int(math.Round(float64(totalScore) * 100.0 / float64(totalPossible)))
	if scorePercent < 0 {
		scorePercent = 0
	} else if scorePercent > 100 {
		scorePercent = 100
	}

	log.Debugf("review score calculated: %d/100 (total_score=%d, total_possible=%d)",
		scorePercent, totalScore, totalPossible)

	return scorePercent, nil
}
