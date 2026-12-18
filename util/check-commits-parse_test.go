package util

import (
	"strings"
	"testing"
)

func TestDualSignatureAdvice(t *testing.T) {
	const pgp = " -----BEGIN PGP SIGNATURE-----\n"
	const ssh = " -----BEGIN SSH SIGNATURE-----\n"
	for _, headers := range [][2]string{{"gpgsig", "gpgsig-sha256"}, {"gpgsig-sha256", "gpgsig"}} {
		for _, formats := range [][2]string{{pgp, pgp}, {pgp, ssh}, {ssh, pgp}, {pgp, " unknown\n"}} {
			raw := headers[0] + formats[0] + "mergetag tag\n" + headers[1] + formats[1] + "\n"
			v := newCommitLog("abcdef0")
			want := formats[0] == pgp && formats[1] == pgp
			if !v.Parse(strings.NewReader(raw)) || !v.hasGpgSig() || v.openPGP != want {
				t.Errorf("parsing %q: openPGP = %v, want %v", raw, v.openPGP, want)
			}
		}
	}
}
