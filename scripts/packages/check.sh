#!/usr/bin/env bash
# Checks the signed Linux packages and their repositories, with a throwaway
# key like the real one (a subkey with a passphrase, without its primary
# key): builds them, then installs bp from them in Debian and Fedora
# containers, which verify the signatures and must refuse another key's. Checks
# the signature of the checksums too. Needs gpg, which signs them, and Docker,
# which downloads the images and the other tools.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
image=bp-packages-check

docker build --quiet --tag "${image}" - >/dev/null <<'END'
FROM ubuntu:24.04
RUN apt-get update && apt-get install --yes --no-install-recommends apt-utils createrepo-c gpg gpg-agent gpgconf rpm
END

# in_tools COMMAND...: runs it in the image of the tools, as the user of this
# script, with the repository in /src and the temporary folder in /work.
in_tools() {
	docker run --rm --user "$(id -u):$(id -g)" --env HOME=/tmp \
		--volume "${root}:/src:ro" --volume "${tmp}:/work" --workdir /src "${image}" "$@"
}

echo ">> Making the throwaway keys"
# shellcheck disable=SC2016 # expanded by that bash
in_tools bash -euc '
	for name in key other; do
		export GNUPGHOME="$(mktemp -d)"
		gpg() { command gpg --batch --quiet --pinentry-mode loopback --passphrase "a passphrase" "$@"; }
		gpg --quick-gen-key "bp check <check@example.com>" ed25519 cert never
		gpg --quick-add-key "$(gpg --list-keys --with-colons | awk -F: "/^fpr/ { print \$10; exit }")" ed25519 sign never
		gpg --armor --export-secret-subkeys >"/work/${name}.asc"
		gpg --armor --export >"/work/${name}.pub"
	done
	GPG_SIGNING_KEY="$(cat /work/key.asc)" GPG_PASSPHRASE="a passphrase" packaging/signing-key.sh /work/signing.asc
	if GPG_SIGNING_KEY="$(cat /work/key.asc)" GPG_PASSPHRASE=wrong packaging/signing-key.sh /work/wrong.asc 2>/dev/null; then
		echo "signing-key.sh accepts a wrong passphrase"
		exit 1
	fi
' 2>"${tmp}/keys.log" || { cat "${tmp}/keys.log"; exit 1; }

echo ">> Building the packages"
GPG_KEY_FILE="${tmp}/signing.asc" make -C "${root}" snapshot >"${tmp}/snapshot.log" 2>&1 ||
	{ cat "${tmp}/snapshot.log"; exit 1; }

echo ">> Checking the signature of the checksums"
# shellcheck disable=SC2016 # expanded by that bash
in_tools bash -euc '
	cd /src/dist
	verify() { GNUPGHOME="$1" gpg --batch --verify checksums.txt.asc "$2"; }
	key="$(mktemp -d)" other="$(mktemp -d)"
	GNUPGHOME="${key}" gpg --batch --import /work/key.pub
	GNUPGHOME="${other}" gpg --batch --import /work/other.pub

	verify "${key}" checksums.txt
	sha256sum --check checksums.txt
	if verify "${other}" checksums.txt; then echo "another key verifies the checksums"; exit 1; fi
	{ cat checksums.txt; echo changed; } >/tmp/changed.txt
	if verify "${key}" /tmp/changed.txt; then echo "changed checksums are accepted"; exit 1; fi
' >"${tmp}/checksums.log" 2>&1 || { cat "${tmp}/checksums.log"; exit 1; }

echo ">> Building the repositories"
# Twice: a release adds its packages to the repositories of the previous one.
for _ in 1 2; do
	in_tools env GPG_KEY_FILE=/work/signing.asc packaging/repository.sh dist /work/repository file:///repository \
		>"${tmp}/repository.log" 2>&1 || { cat "${tmp}/repository.log"; exit 1; }
done

if in_tools env GPG_KEY_FILE=/work/other.asc packaging/repository.sh dist /work/refused file:///repository \
	>"${tmp}/refused.log" 2>&1 || ! grep -q "is not signed with the key" "${tmp}/refused.log"; then
	echo "repository.sh accepts packages signed with another key"
	cat "${tmp}/refused.log"
	exit 1
fi

# install NAME IMAGE SCRIPT: runs SCRIPT in a container of IMAGE, with the
# repositories in /repository and the other key in /other.pub.
install() {
	if docker run --rm --volume "${tmp}/repository:/repository:ro" --volume "${tmp}/other.pub:/other.pub:ro" \
		"$2" bash -euc "$3" >"${tmp}/$1.log" 2>&1; then
		echo "ok      $1"
	else
		echo "FAILED  $1"
		cat "${tmp}/$1.log"
		return 1
	fi
}

# Run in the containers: zsh, as it comes, must load the completion that the
# package installed, and bp doctor must find it.
# shellcheck disable=SC2016 # expanded by the zsh of the container
zsh_check='
	loaded="$(zsh -fc "autoload -Uz compinit; compinit -u -D; print -r -- \"\${_comps[bp]}\"")"
	if [ "${loaded}" != _bp ]; then echo "zsh does not load the completion"; exit 1; fi
	SHELL="$(command -v zsh)" bp -n doctor | tee /tmp/doctor.txt
	grep -q "^completion.shell[[:space:]]*ok[[:space:]]" /tmp/doctor.txt
'

echo ">> Installing bp"
# Only from our repository: bp needs nothing else. zsh comes after it, from
# the repositories of the system.
install debian debian:stable-slim '
	mkdir /tmp/sources
	mv /etc/apt/sources.list.d/* /tmp/sources/
	mkdir -p /etc/apt/keyrings
	cp /repository/deb/busypeople.sources /etc/apt/sources.list.d/

	cp /other.pub /etc/apt/keyrings/busypeople.asc
	if apt-get -o APT::Update::Error-Mode=any update; then echo "apt accepts another key"; exit 1; fi

	cp /repository/busypeople.asc /etc/apt/keyrings/busypeople.asc
	apt-get -o APT::Update::Error-Mode=any update
	apt-get install --yes bp
	bp version

	mv /tmp/sources/* /etc/apt/sources.list.d/
	apt-get update
	apt-get install --yes --no-install-recommends zsh
'"${zsh_check}" &
debian=$!
install fedora fedora:latest '
	cp /repository/rpm/busypeople.repo /etc/yum.repos.d/

	sed -i "s|^gpgkey=.*|gpgkey=file:///other.pub|" /etc/yum.repos.d/busypeople.repo
	if dnf --repo=busypeople install --assumeyes bp; then echo "dnf accepts another key"; exit 1; fi

	cp /repository/rpm/busypeople.repo /etc/yum.repos.d/
	dnf --repo=busypeople install --assumeyes bp
	bp version

	dnf install --assumeyes zsh
'"${zsh_check}" &
fedora=$!

failed=0
wait "${debian}" || failed=1
wait "${fedora}" || failed=1
exit "${failed}"
