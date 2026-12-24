package util

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/git-l10n/git-po-helper/config"
	"github.com/git-l10n/git-po-helper/flag"
	"github.com/git-l10n/git-po-helper/repository"
	"github.com/mattn/go-isatty"
	log "github.com/sirupsen/logrus"
)

// DefaultPotAction is the default --pot-file when "auto".
type DefaultPotAction int

const (
	DefaultPotActionUndefined DefaultPotAction = iota
	DefaultPotActionNo
	DefaultPotActionAuto
	DefaultPotActionBuild
	DefaultPotActionDownload
	DefaultPotActionUseIfExist
)

func (a DefaultPotAction) String() string {
	switch a {
	case DefaultPotActionUndefined:
		return "undefined"
	case DefaultPotActionNo:
		return "no"
	case DefaultPotActionAuto:
		return "auto"
	case DefaultPotActionBuild:
		return "build"
	case DefaultPotActionDownload:
		return "download"
	case DefaultPotActionUseIfExist:
		return "use_if_exist"
	default:
		return "no"
	}
}

// ParseDefaultPotAction converts a string (e.g. from YAML "default_action") to DefaultPotAction.
func ParseDefaultPotAction(s string) DefaultPotAction {
	action := potAction(strings.TrimSpace(s))
	if action == DefaultPotActionUndefined {
		return DefaultPotActionNo
	}
	return action
}

func potAction(s string) DefaultPotAction {
	switch strings.ToLower(s) {
	case "auto":
		return DefaultPotActionAuto
	case "no", "false":
		return DefaultPotActionNo
	case "build", "make", "update":
		return DefaultPotActionBuild
	case "download":
		return DefaultPotActionDownload
	case "use_if_exist":
		return DefaultPotActionUseIfExist
	default:
		return DefaultPotActionUndefined
	}
}

// ParsePotOption recognizes CLI actions and preserves explicit path spelling.
func ParsePotOption(value string) (DefaultPotAction, string, error) {
	if value == "" {
		return DefaultPotActionAuto, "", nil
	}
	if action := potAction(value); action != DefaultPotActionUndefined {
		return action, "", nil
	}
	if strings.Contains(value, "/") || strings.HasSuffix(strings.ToLower(value), ".pot") {
		return DefaultPotActionUseIfExist, value, nil
	}
	return DefaultPotActionUndefined, "", fmt.Errorf("invalid --pot-file value %q: expected auto, build, download, no, use_if_exist or a POT file path", value)
}

// ProjectPotConfig holds project-specific POT file defaults.
type ProjectPotConfig struct {
	// ProjectName is the project identifier for matching (e.g. "Git").
	ProjectName string
	// DownloadURL is the URL for downloading the POT file.
	DownloadURL string
	// BuildCmd is the command and args to build POT from source (e.g. []string{"make", "-j<job>", "pot"}).
	// Use <job> in an arg for job count substitution (replaced with runtime.NumCPU()).
	BuildCmd []string
	// BuildDirRel is relative to po dir, used to infer BuildDir (e.g. "../").
	BuildDirRel string
	// PotFilenameRel is the POT filename in po dir, used to infer PotFilename (e.g. "git.pot").
	PotFilenameRel string
	// DefaultAction is the default --pot-file when "auto".
	// Use GetEffectiveAction() to get the resolved value.
	DefaultAction DefaultPotAction
	// MinGettextVersion is the minimum gettext version required for this project (e.g. "0.14").
	// When set, check-po runs gettext compatibility checks (0.15+: msgctxt, #|, #~ msgctxt; 0.16+: #~|).
	// Empty falls back to 0.14 unless Go format checks are disabled.
	MinGettextVersion string

	// actualPotFile is the explicit or acquired path for this instance.
	actualPotFile   string
	trustedDownload bool
	transport       http.RoundTripper
	resolvedURL     string
	// buildDir is the working directory for executing build cmd (inferred from poFile).
	// E.g. repo root when poFile is "po/zh_CN.po".
	buildDir string
	// potFilename is the POT file path relative to working directory (inferred from poFile).
	// E.g. "po/git.pot" when buildDir is repo root.
	potFilename string
	// effectiveAction is the resolved --pot-file action, set by Init.
	effectiveAction DefaultPotAction
}

var projectPotConfigs = []*ProjectPotConfig{
	{
		ProjectName:       "Git",
		DownloadURL:       "https://github.com/git-l10n/pot-changes/raw/pot/master/po/git.pot",
		BuildCmd:          []string{"make", "-j", "<job>", "pot"},
		BuildDirRel:       "../",
		PotFilenameRel:    "git.pot",
		DefaultAction:     DefaultPotActionAuto,
		MinGettextVersion: "0.14",
	},
	{
		ProjectName:       "Gitk",
		BuildCmd:          []string{"make", "po/gitk.pot"},
		BuildDirRel:       "../",
		PotFilenameRel:    "gitk.pot",
		DefaultAction:     DefaultPotActionBuild,
		MinGettextVersion: "0.14",
	},
}

// defaultProjectPotConfig is the config for unknown projects.
var defaultProjectPotConfig = &ProjectPotConfig{
	DefaultAction: DefaultPotActionNo,
}

// cloneProjectPotConfig copies project defaults without per-file state.
func cloneProjectPotConfig(c *ProjectPotConfig) *ProjectPotConfig {
	clone := &ProjectPotConfig{
		ProjectName:       c.ProjectName,
		DownloadURL:       c.DownloadURL,
		BuildDirRel:       c.BuildDirRel,
		PotFilenameRel:    c.PotFilenameRel,
		DefaultAction:     c.DefaultAction,
		MinGettextVersion: c.MinGettextVersion,
	}
	if len(c.BuildCmd) > 0 {
		clone.BuildCmd = make([]string, len(c.BuildCmd))
		copy(clone.BuildCmd, c.BuildCmd)
	}
	return clone
}

// applyPotProjectEntry overlays non-zero fields from e onto c. name is the project name (map key).
func applyPotProjectEntry(c *ProjectPotConfig, name string, e *config.PotProjectEntry) {
	if e.DownloadURL != "" {
		c.DownloadURL = e.DownloadURL
	}
	if len(e.BuildCmd) > 0 {
		c.BuildCmd = e.BuildCmd
	}
	if e.BuildDirRel != "" {
		c.BuildDirRel = e.BuildDirRel
	}
	if e.PotFilenameRel != "" {
		c.PotFilenameRel = e.PotFilenameRel
	}
	if e.DefaultAction != "" {
		c.DefaultAction = ParseDefaultPotAction(e.DefaultAction)
	}
	if e.MinGettextVersion != "" {
		c.MinGettextVersion = e.MinGettextVersion
	}
	if name != "" {
		c.ProjectName = name
	}
}

// findProjectByName returns the config in slice with ProjectName equal to name (case-insensitive), or nil.
func findProjectByName(slice []*ProjectPotConfig, name string) *ProjectPotConfig {
	for _, c := range slice {
		if strings.EqualFold(c.ProjectName, name) {
			return c
		}
	}
	return nil
}

// mergeProjectPotOverlays merges overlay maps onto a base list (by project name, case-insensitive).
// Base entries are cloned so the built-in list is not mutated. New names from overlays are appended.
func mergeProjectPotOverlays(base []*ProjectPotConfig, overlays []map[string]config.PotProjectEntry) []*ProjectPotConfig {
	result := make([]*ProjectPotConfig, 0, len(base)+8)
	for _, c := range base {
		result = append(result, cloneProjectPotConfig(c))
	}
	for _, overlay := range overlays {
		for name, entry := range overlay {
			existing := findProjectByName(result, name)
			if existing != nil {
				applyPotProjectEntry(existing, existing.ProjectName, &entry)
			} else {
				newCfg := &ProjectPotConfig{ProjectName: name}
				applyPotProjectEntry(newCfg, name, &entry)
				if newCfg.DefaultAction == DefaultPotActionUndefined {
					newCfg.DefaultAction = DefaultPotActionNo
				}
				result = append(result, newCfg)
			}
		}
	}
	return result
}

var (
	cachedMergedProjectPotConfigs []*ProjectPotConfig
	cachedMergedProjectPotOnce    sync.Once
)

// getMergedProjectPotConfigs returns built-in project configs merged with projects from config files.
// Merge order: built-in, then ~/.git-po-helper.yaml, then repo .git-po-helper.yaml; or only --config file if set.
func getMergedProjectPotConfigs() []*ProjectPotConfig {
	cachedMergedProjectPotOnce.Do(func() {
		overlays := []map[string]config.PotProjectEntry{}
		customPath := flag.GetConfigFilePath()
		if customPath != "" {
			m, err := config.LoadPotProjectsFromFile(customPath)
			if err != nil {
				log.Warnf("load projects from %s: %v", customPath, err)
			} else if m != nil {
				overlays = append(overlays, m)
			}
		} else {
			if homeDir, err := os.UserHomeDir(); err == nil {
				path := filepath.Join(homeDir, config.GitPoHelperConfigFileName)
				if m, err := config.LoadPotProjectsFromFile(path); err != nil {
					log.Warnf("load projects from %s: %v", path, err)
				} else if m != nil {
					overlays = append(overlays, m)
				}
			}
			if repository.Opened() {
				workDir := repository.WorkDir()
				path := filepath.Join(workDir, config.GitPoHelperConfigFileName)
				if m, err := config.LoadPotProjectsFromFile(path); err != nil {
					log.Warnf("load projects from %s: %v", path, err)
				} else if m != nil {
					overlays = append(overlays, m)
				}
			}
		}
		cachedMergedProjectPotConfigs = mergeProjectPotOverlays(projectPotConfigs, overlays)
	})
	return cachedMergedProjectPotConfigs
}

// Init initializes buildDir, potFilename and effectiveAction from poFile and flags.
func (c *ProjectPotConfig) Init(poFile string) {
	if poFile != "" {
		poDir := filepath.Dir(poFile)
		if c.BuildDirRel != "" {
			buildDir := filepath.Join(poDir, c.BuildDirRel)
			if abs, err := filepath.Abs(buildDir); err == nil {
				c.buildDir = abs
			}
		}
		if c.PotFilenameRel != "" {
			potFilename := filepath.Join(poDir, c.PotFilenameRel)
			if abs, err := filepath.Abs(potFilename); err == nil {
				c.potFilename = abs
			}
		}
	}
	opt := c.DefaultAction.String()
	if flag.IsPotFileSet() {
		opt = flag.GetPotFileRaw()
	}
	// The CLI validates the option once before processing any files.
	c.effectiveAction, c.actualPotFile, _ = ParsePotOption(opt)
	if c.effectiveAction == DefaultPotActionAuto {
		if flag.GitHubActionEvent() != "" {
			c.effectiveAction = DefaultPotActionDownload
		} else {
			c.effectiveAction = DefaultPotActionBuild
		}
	}
}

// SetActualPotFile records the resolved path for this PO file.
func (c *ProjectPotConfig) SetActualPotFile(path string) {
	c.actualPotFile = path
}

// GetActualPotFile returns the actual POT file path.
func (c *ProjectPotConfig) GetActualPotFile() string {
	return c.actualPotFile
}

// GetEffectiveAction returns the effective action, set by Init.
// For configs that have not been initialized (e.g. defaultProjectPotConfig),
// computes and returns the action on the fly.
func (c *ProjectPotConfig) GetEffectiveAction() DefaultPotAction {
	if c.effectiveAction != DefaultPotActionUndefined {
		return c.effectiveAction
	}
	c.Init("")
	return c.effectiveAction
}

// A URL can span multiple writes from the builder. Redact complete lines
// and flush the final unterminated line after the command exits.
type buildStderr struct {
	line strings.Builder
}

func (w *buildStderr) flushLine() {
	out := outputFor(CheckError)
	if markdownPrimary() {
		// A fixed label keeps leading backticks from opening a fence.
		fmt.Fprintln(out, "- **Builder:** "+mdCode(w.line.String()))
	} else {
		fmt.Fprintln(out, diagnosticLine(w.line.String()))
	}
	w.line.Reset()
}

func (w *buildStderr) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			w.line.Write(p)
			break
		}
		w.line.Write(p[:i])
		w.flushLine()
		p = p[i+1:]
	}
	return n, nil
}

// BuildPotFile builds POT from source using BuildDir and BuildCmd.
// If actualPotFile is already set and exists, returns it without executing the command.
// On success, sets actualPotFile and returns the path.
func (c *ProjectPotConfig) BuildPotFile() (string, error) {
	actualPath := c.GetActualPotFile()
	if actualPath != "" {
		if Exist(actualPath) {
			return actualPath, nil
		} else {
			return "", fmt.Errorf("pot file %s does not exist", actualPath)
		}
	}
	if len(c.BuildCmd) == 0 {
		return "", errors.New("build command is not configured")
	}
	buildDir := c.buildDir
	if buildDir == "" {
		return "", errors.New("build directory is not set")
	}
	args := make([]string, len(c.BuildCmd))
	for i, a := range c.BuildCmd {
		if strings.Contains(a, "<job>") {
			args[i] = strings.ReplaceAll(a, "<job>", fmt.Sprintf("%d", runtime.NumCPU()))
		} else {
			args[i] = a
		}
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = buildDir
	var stderr buildStderr
	cmd.Stderr = &stderr
	reportBanner(log.InfoLevel, "Build pot template")
	log.Infof("update pot file by running: %s (in %s)", diagnosticLine(strings.Join(args, " ")), diagnosticLine(buildDir))
	err := cmd.Run()
	if stderr.line.Len() > 0 {
		stderr.flushLine()
	}
	if err != nil {
		if c.DownloadURL != "" {
			log.Info("Try --pot-file=download to use the coordinator's template")
		}
		return "", fmt.Errorf("fail to build pot file: %w", err)
	}
	potPath := c.potFilename
	if !Exist(potPath) {
		return "", fmt.Errorf("pot file %s does not exist after build", potPath)
	}
	c.SetActualPotFile(potPath)
	return potPath, nil
}

// DownloadPotFile downloads the POT file from DownloadURL to a temp file.
// Returns the path to the downloaded file.
func (c *ProjectPotConfig) DownloadPotFile() (string, error) {
	url := c.DownloadURL
	if url == "" {
		return "", fmt.Errorf("download URL is not set for project: %s", c.ProjectName)
	}
	tmpfile, err := os.CreateTemp("", "*.pot")
	if err != nil {
		return "", err
	}
	tmpfile.Close()
	path := tmpfile.Name()
	showProgress := flag.GitHubActionEvent() == "" && log.IsLevelEnabled(log.InfoLevel) && isatty.IsTerminal(os.Stderr.Fd())
	reportBanner(log.InfoLevel, "Download pot template")
	log.Infof("downloading pot file from %s", diagnosticLine(url))
	if err := c.httpDownload(path, showProgress); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("fail to download: %w", err)
	}
	return path, nil
}

func existingPotFile(path string, optional bool, stat func(string) (os.FileInfo, error)) (string, error) {
	info, err := stat(path)
	if os.IsNotExist(err) {
		if optional {
			return "", nil
		}
		return "", fmt.Errorf("pot file %s does not exist", path)
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("POT path %s is not a regular file", path)
	}
	return path, nil
}

// AcquirePotFile acquires the POT file by building, downloading, or using existing.
// On success, sets actualPotFile and returns the path. On error, returns the error.
func (c *ProjectPotConfig) AcquirePotFile(projectName string, poFile string) (string, error) {
	action := c.GetEffectiveAction()
	if path := c.GetActualPotFile(); path != "" {
		return existingPotFile(path, false, os.Stat)
	}
	var path string
	switch action {
	case DefaultPotActionDownload:
		var err error
		path, err = c.DownloadPotFile()
		if err != nil {
			return "", err
		}
	case DefaultPotActionBuild:
		var err error
		path, err = c.BuildPotFile()
		if err != nil {
			return "", err
		}
	case DefaultPotActionNo:
		return "", nil
	case DefaultPotActionUseIfExist:
		var err error
		path, err = existingPotFile(c.potFilename, true, os.Stat)
		if err != nil || path == "" {
			return "", err
		}
	default:
		return "", fmt.Errorf("unknown pot action: %s", action.String())
	}
	c.SetActualPotFile(path)
	return path, nil
}

// GetProjectPotConfig returns project config for projectName (case-insensitive match on ProjectName).
// Uses merged config (built-in + projects from .git-po-helper.yaml). When poFile is non-empty,
// infers BuildDir and PotFilename. Unknown projects get _default_ config (DefaultActionNo, empty other fields).
func GetProjectPotConfig(projectName string, poFile string) *ProjectPotConfig {
	merged := getMergedProjectPotConfigs()
	cfg := findProjectByName(merged, projectName)
	if cfg == nil {
		cfg = defaultProjectPotConfig
	}
	// Init and template acquisition must never mutate shared defaults.
	instance := cloneProjectPotConfig(cfg)
	instance.Init(poFile)
	return instance
}
