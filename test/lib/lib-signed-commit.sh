sign_fixture_head () {
	git cat-file commit HEAD >unsigned &&
	sed "/^committer /a\\
gpgsig -----BEGIN PGP SIGNATURE-----
" unsigned >signed &&
	signed_oid=$(git hash-object -t commit -w signed)
}

setup_signed_commit () {
	sign_fixture_head &&
	mkdir verify-bin &&
	REAL_GIT=$(command -v git) &&
	write_script verify-bin/git <<-EOF &&
	if test "\$1" = verify-commit
	then
		test "\$2" = --raw || exit 3
		case " \$signed_oid \$second_oid \$ssh_oid \$fixture_oids " in
		*" \$3 "*) ;;
		*) exit 3 ;;
		esac
		case "\$SIGNATURE" in
		CONFLICT) echo "[GNUPG:] VALIDSIG ABCDEF0123456789" >&2
			echo "[GNUPG:] BADSIG ABCDEF0123456789" >&2
			exit 1 ;;
		ERROR_EXIT) exit 128 ;;
		esac
		if test "\$SIGNATURE" = NO_PUBKEY
		then
			echo "[GNUPG:] ERRSIG ABCDEF0123456789 22 10 00 1797473769 9" >&2
			echo "[GNUPG:] NO_PUBKEY ABCDEF0123456789" >&2
			echo "[GNUPG:] FAILURE gpg-exit 33554433" >&2
			exit 1
		fi
		echo "[GNUPG:] \$SIGNATURE ABCDEF0123456789" >&2
		test "\$SIGNATURE" = VALIDSIG
		exit \$?
	fi
	exec "$REAL_GIT" "\$@"
	EOF
	PATH="$PWD/verify-bin:$PATH" &&
	export REAL_GIT signed_oid PATH &&
	helper="$TEST_TARGET_DIRECTORY/git-po-helper"
}
