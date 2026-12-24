package util

import "github.com/git-l10n/git-po-helper/flag"

// poReport belongs to one direct check-po call, even when a fixed
// template replaces its initial session. Nested checks share the file.
type poReport struct {
	files []poFileResult
}

type poFileResult struct {
	path   string
	pot    bool
	result CheckResult
}

// Keep the catalog open through deferred Unicode review and core checks.
// Only the outer input loop records a file, in the existing check order.
func (s *checkSession) checkDirectPO(locale, path string) CheckResult {
	result := s.checkPoFileWithPrompt(locale, true, "", &FileRevision{File: path})
	// A disabled or failed comparison still needs static Unicode review.
	result = result.Merge(s.drainUnicode())
	if flag.Core() {
		result = result.Merge(s.checkCorePoFile(locale, path))
	}
	return result
}
