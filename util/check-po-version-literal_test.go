package util

import "testing"

func TestVersionLiterals(t *testing.T) {
	const delegation = "Delegation control is not supported with cURL < 7.22.0"
	for _, tc := range []struct{ locale, source, target, want string }{
		{"ko", delegation, "딜리게이션 컨트롤은 cURL 7.44.0 앞 버전에서는 지원하지 않습니다", `literal.version: expected "7.22.0", found "7.44.0"`},
		{"ko", delegation, "딜리게이션 컨트롤은 cURL 7.22.0 앞 버전에서는 지원하지 않습니다", ""},
		{"zh_CN", "Git 2.40.0", "Git 2.4.0", `literal.version: expected "2.40.0", found "2.4.0"`},
		{"fr", "Requires Git version 2.40.0.", "Git requis.", `literal.version: expected "2.40.0", found ""`},
		{"ja", "Git >= v2.40.0", "2.40.0 以降の Git", ""},
		{"ar", "Git 2.40.0", "Git 2.40.0 مطلوب", ""},
		{"fr", "Git 2.40.0 or cURL 7.22.0", "cURL 7.22.0 ou Git 2.40.0", ""},
		{"fr", "Git 2.40.0", "Git 2.30.0 ou 2.40.0", ""},
		{"fr", "Git 127.0.0.1", "Git 127.0.0.2", ""},
		{"fr", "Git 1.2.3/file", "Git 1.3.4/file", ""},
		{"fr", "/bin/git 1.2.3", "/bin/git 1.3.4", ""},
		{"fr", "version %s", "version %s", ""},
		{"fr", "1.000.000 bytes", "1 000 000 octets", ""},
	} {
		msgs, _ := checkTyposInPoEntry(tc.locale, tc.source, tc.target)
		assertTypoDiagnostic(t, msgs, tc.want)
		if tc.want != "" && len(msgs) != 4 {
			t.Errorf("%s: expected one diagnostic, got %q", tc.source, msgs)
		}
	}
}
