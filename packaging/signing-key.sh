#!/bin/sh
# Prepares the GPG signing key of the Linux packages and repositories:
# writes the signing subkey into a file, without its passphrase, for
# GoReleaser (GPG_KEY_FILE) and repository.sh.
#
#   packaging/signing-key.sh <file>
#
# GPG_SIGNING_KEY is the armored secret subkey (gpg --armor
# --export-secret-subkeys), and GPG_PASSPHRASE its passphrase. Without
# GPG_SIGNING_KEY, no file is written.
#
# The passphrase has to go because nfpm, which makes the packages, can't
# unlock a subkey whose primary key is not in the file, and ours never is.
# Write the file where it doesn't outlive the release, such as the
# temporary folder of the workflow's runner.
set -eu

file=$1

if [ -z "${GPG_SIGNING_KEY:-}" ]; then
	echo "No GPG_SIGNING_KEY: the Linux packages are not signed" >&2
	exit 0
fi

umask 077
GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'gpgconf --kill all; rm -rf "$GNUPGHOME"' EXIT

printf '%s\n' "$GPG_SIGNING_KEY" | gpg --batch --quiet --pinentry-mode loopback --passphrase '' --import
key=$(gpg --batch --list-secret-keys --with-colons | awk -F: '/^fpr/ { print $10; exit }')
# The last signing subkey whose secret part is there (+).
subkey=$(gpg --batch --list-secret-keys --with-colons | awk -F: '
	/^ssb/ { sign = $12 ~ /s/ && $15 == "+" }
	/^fpr/ { if (sign) found = $10; sign = 0 }
	END { print found }')
if [ -z "$subkey" ]; then
	echo "GPG_SIGNING_KEY has no signing subkey: never give the primary key alone" >&2
	exit 1
fi

# The old passphrase, then the new one, empty, and its confirmation. gpg
# says it fails, for want of the primary key, once it has changed the
# subkeys: the signature below tells whether it worked.
if [ -n "${GPG_PASSPHRASE:-}" ]; then
	printf '%s\n\n\n' "$GPG_PASSPHRASE" |
		gpg --batch --quiet --no-tty --pinentry-mode loopback --command-fd 0 --passwd "$key" 2> /dev/null || true
fi

gpgconf --kill gpg-agent
if ! echo test | gpg --batch --quiet --pinentry-mode error --local-user "$subkey!" --detach-sign > /dev/null; then
	echo "The signing key can't sign: check GPG_SIGNING_KEY and GPG_PASSPHRASE" >&2
	exit 1
fi

gpg --batch --quiet --pinentry-mode error --armor --export-secret-subkeys "$subkey!" > "$file"
