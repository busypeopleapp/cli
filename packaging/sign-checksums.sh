#!/bin/sh
# Signs checksums.txt with the GPG key of the Linux packages. GoReleaser runs
# it once every file of the release is made: the signature covers them all,
# through their checksums.
#
#   packaging/sign-checksums.sh <file> <signature>
#
# GPG_KEY_FILE is the file signing-key.sh writes. Without a key, run
# GoReleaser with --skip=sign, as make snapshot does.
set -eu

file=$1
signature=$2
: "${GPG_KEY_FILE:?is missing}"

GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'gpgconf --kill all; rm -rf "$GNUPGHOME"' EXIT

# The subkey is the only secret key there is.
gpg --batch --quiet --import "$GPG_KEY_FILE"
gpg --batch --quiet --yes --pinentry-mode error --digest-algo SHA256 \
	--armor --detach-sign --output "$signature" "$file"
