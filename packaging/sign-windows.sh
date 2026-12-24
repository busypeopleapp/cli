#!/bin/sh
# Signs bp.exe with Azure Artifact Signing, through jsign. GoReleaser runs
# it on each binary it builds, before the archives and the checksums are
# made; those of the other systems are left as they are.
#
#   packaging/sign-windows.sh <os> <file>
#
# Without AZURE_SIGNING_TOKEN, nothing is signed. With it, the others are
# required:
#   AZURE_SIGNING_TOKEN      an access token for https://codesigning.azure.net
#   AZURE_SIGNING_ENDPOINT   https://<region>.codesigning.azure.net
#   AZURE_SIGNING_ACCOUNT    the Artifact Signing account
#   AZURE_SIGNING_PROFILE    its certificate profile
#   JSIGN                    the path of jsign's .jar
set -eu

os=$1
file=$2

[ "$os" = windows ] || exit 0

if [ -z "${AZURE_SIGNING_TOKEN:-}" ]; then
	echo "$file is not signed: no AZURE_SIGNING_TOKEN" >&2
	exit 0
fi

: "${AZURE_SIGNING_ENDPOINT:?is missing}" "${AZURE_SIGNING_ACCOUNT:?is missing}"
: "${AZURE_SIGNING_PROFILE:?is missing}" "${JSIGN:?is missing}"

# jsign reads the token from the environment: the list of processes shows
# the arguments.
java -jar "$JSIGN" --storetype TRUSTEDSIGNING --keystore "${AZURE_SIGNING_ENDPOINT#https://}" \
	--storepass env:AZURE_SIGNING_TOKEN --alias "$AZURE_SIGNING_ACCOUNT/$AZURE_SIGNING_PROFILE" \
	--tsaurl http://timestamp.acs.microsoft.com --tsmode RFC3161 "$file"
