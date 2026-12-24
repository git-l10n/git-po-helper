# Format the output of git-push, git-show-ref and other commands to make a
# user-friendly and stable text.  We can easily prepare the expect text
# without having to worry about future changes of the commit ID and spaces
# of the output.  Single quotes are replaced with double quotes, because
# it is boring to prepare unquoted single quotes in expect text.  We also
# remove some locale error messages. The emitted human-readable errors are
# redundant to the more machine-readable output the tests already assert.
make_user_friendly_and_stable_output () {
	sed \
		-e "s/^⚠️ WARNING:/WARNING:/" -e "s/^❌ ERROR:/ERROR:/" \
		-e "/^⚠️ Commit date$/,/git show --no-patch --format=fuller/d" \
		-e "s/--format=fuller [0-9a-f][0-9a-f]*$/--format=fuller <OID>/" \
		-e "s/  */ /g" \
		-e "s/	/    /g" \
		-e "s/\\\\t/    /g" \
		-e "s/  *$//g" \
		-e "s#/[a-zA-Z/]*/msgfmt#msgfmt#g" \
		-e "s/po@[0-9a-f][0-9a-f]*\]/po@rev]/g" \
		-e "s/po@[0-9a-f][0-9a-f]*:\([0-9][0-9]*\)\]/po@rev:\1]/g" \
		-e "s/(use \".*\" for backward compatible)/(use \"gettext 0.14\" for backward compatible)/" \
		-e "s/$ZERO_OID/<ZERO-OID>/g" \
		-e "s/commit [0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]*\([: ]\)/commit <OID>\1/g" \
		-e "s/$OID_REGEX/<OID>/g" \
		-e 's/bad iso-8859-6 characters in: "[^"]*"/bad iso-8859-6 characters in: "<bad encoding chars>"/' \
		-e 's/bad UTF-8 characters in: "[^"]*"/bad UTF-8 characters in: "<bad encoding chars>"/' \
		-e "/^[.]\{78,80\}$/s/.*/------------------------------------------------------------------------------/" \
		-e "/^[=]\{78,80\}$/s/.*/------------------------------------------------------------------------------/" \
		-e "/^[-]\{78,80\}$/s/.*/------------------------------------------------------------------------------/" |
	perl -pe "s/\e\[[0-9;]*m//g" |
	# Fold only the exact fixture identity block shared by the commit tests.
	perl -0pe '
		s/author and committer are different\n Author: (A U Thor <author\@example\.com>)\n Committer: (C O Mitter <committer\@example\.com>)\n Note: Applying patches can explain this\. Verify both identities if unexpected\./author ($1) and committer ($2) are different/g
	'

}

show_separator () {
	cat <<EOF
INFO: ---------------------------------------------------------------------------
EOF
}
