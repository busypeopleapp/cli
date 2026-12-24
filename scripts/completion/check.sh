#!/usr/bin/env bash
# Checks bp's shell completion in real shells: each completes the command
# lines of cases.txt and must give the candidates of expected.txt. bash and
# zsh run here (every bash of the PATH, and /bin/bash: 3.2 on macOS); fish and
# pwsh run here when installed, else in an Ubuntu container when Docker is
# available (it downloads them), else they are skipped.
set -euo pipefail

dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "${dir}/../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

go build -o "${tmp}/bin/bp" "${root}/cmd/bp"
# Nothing of the user's: an empty home, config and cache, English.
export PATH="${tmp}/bin:${PATH}" HOME="${tmp}/home" BP_CONFIG_DIR="${tmp}/config" \
	XDG_CACHE_HOME="${tmp}/cache" LANG=en_US.UTF-8 LC_ALL='' LC_MESSAGES=''
mkdir -p "${HOME}"

failed=0

# check NAME: compares the output of a shell, in ${tmp}/NAME.out, with
# expected.txt. The candidates are those that match the word being typed,
# from what they start with or from their description: bp keeps them for
# bash, zsh and pwsh, fish by itself.
check() {
	LC_ALL=C sort "${tmp}/$1.out" >"${tmp}/$1.txt"
	if diff -u "${dir}/expected.txt" "${tmp}/$1.txt" >"${tmp}/$1.diff"; then
		echo "ok      $1"
	else
		echo "FAIL    $1"
		cat "${tmp}/$1.diff"
		failed=1
	fi
}

# in_docker NAME SCRIPT: runs SCRIPT in an Ubuntu container, with a Linux
# bp and this folder in /t.
in_docker() {
	local arch
	arch="$(docker version --format '{{.Server.Arch}}')"
	GOOS=linux GOARCH="${arch}" CGO_ENABLED=0 go build -o "${tmp}/linux/bp" "${root}/cmd/bp"
	docker run --rm --platform "linux/${arch}" -v "${dir}:/t:ro" -v "${tmp}/linux:/bp:ro" \
		-e LANG=en_US.UTF-8 -e PSARCH="${arch/amd64/x64}" ubuntu:24.04 bash -c "
			set -e
			apt-get update -qq >/dev/null
			DEBIAN_FRONTEND=noninteractive apt-get install -y -qq curl ca-certificates libicu74 fish >/dev/null 2>&1
			export PATH=/bp:/opt/pwsh:\$PATH
			$2" >"${tmp}/$1.out"
}

# Runs in the container's shell, hence the single quotes.
# shellcheck disable=SC2016
pwsh_install='tag=$(curl -fsSLI -o /dev/null -w "%{url_effective}" https://github.com/PowerShell/PowerShell/releases/latest)
v=${tag##*/v}
curl -fsSL https://github.com/PowerShell/PowerShell/releases/download/v$v/powershell-$v-linux-$PSARCH.tar.gz | { mkdir -p /opt/pwsh; tar -xz -C /opt/pwsh; }
chmod +x /opt/pwsh/pwsh'

seen=" "
for bash in /bin/bash $(type -ap bash); do
	if [[ -x "${bash}" && "${seen}" != *" ${bash} "* ]]; then
		seen+="${bash} "
		# shellcheck disable=SC2016 # expanded by that bash
		name="bash-$("${bash}" -c 'echo "${BASH_VERSINFO[0]}.${BASH_VERSINFO[1]}"')"
		"${bash}" "${dir}/complete.bash" >"${tmp}/${name}.out"
		check "${name}"
	fi
done

if command -v zsh >/dev/null; then
	zsh -f "${dir}/complete.zsh" >"${tmp}/zsh.out"
	check zsh
else
	echo "skipped zsh (not installed)"
fi

if command -v fish >/dev/null; then
	fish --no-config "${dir}/complete.fish" >"${tmp}/fish.out"
	check fish
elif command -v docker >/dev/null; then
	in_docker fish 'fish --no-config /t/complete.fish'
	check "fish"
else
	echo "skipped fish (neither fish nor docker installed)"
fi

if command -v pwsh >/dev/null; then
	pwsh -NoProfile -File "${dir}/complete.ps1" >"${tmp}/pwsh.out"
	check pwsh
elif command -v docker >/dev/null; then
	in_docker pwsh "${pwsh_install}
pwsh -NoProfile -File /t/complete.ps1"
	check pwsh
else
	echo "skipped pwsh (neither pwsh nor docker installed)"
fi

# Values matched by name share the start of their ids: in a real shell,
# zsh must show a menu of them and bash keep the word typed, not put their
# common start in its place.
if command -v expect >/dev/null; then
	mkdir -p "${tmp}/names"
	cat >"${tmp}/names/bp" <<EOF
#!/bin/sh
if [ "\$1" = completion ]; then exec "${tmp}/bin/bp" "\$@"; fi
[ "\$BP_COMPLETION_WORD" = mobi ] || exit 0
echo '01a287f5-f373-7231-847c-b9dd2b4ba2aa:projects/Mobile apps/Mobile apps: plan'
echo '01a28800-1111-7231-847c-b9dd2b4ba2aa:projects/Mobile apps/Release notes'
EOF
	chmod +x "${tmp}/names/bp"
	cat >"${tmp}/names/.zshrc" <<'EOF'
PS1='> '
autoload -Uz compinit && compinit -u
source <(bp completion zsh)
show-line() { print -r -- "LINE:$BUFFER" }
zle -N show-line
bindkey -e '^T' show-line
EOF
	# names SHELL WANT [BASH]: the command line SHELL leaves.
	names() {
		local got
		got="$(PATH="${tmp}/names:${PATH}" DIR="${tmp}/names" expect "${dir}/names.exp" "$@")"
		if [[ "${got}" == "$2" ]]; then
			echo "ok      names in $1"
		else
			echo "FAIL    names in $1: got \"${got}\", want \"$2\""
			failed=1
		fi
	}
	if command -v zsh >/dev/null; then
		names zsh "bp docs show 01a287f5-f373-7231-847c-b9dd2b4ba2aa"
	fi
	# bash 4 and later: 3.2 has no bind -x line to read.
	for bash in $(type -ap bash); do
		# shellcheck disable=SC2016 # expanded by that bash
		if [[ "$("${bash}" -c 'echo "${BASH_VERSINFO[0]}"')" -ge 4 ]]; then
			names bash "bp docs show mobi" "${bash}"
			break
		fi
	done
else
	echo "skipped names (expect not installed)"
fi

exit "${failed}"
