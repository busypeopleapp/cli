#!/usr/bin/env bash
# Completes each line of cases.txt (the cursor at its end) with bp's bash
# completion, and prints "line|value|description" for each candidate.
# No set -eu: it would apply to the sourced completion function too, which
# is not written for it (empty arrays on bash 3.2).
dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# eval, not source <(...): bash 3.2 (macOS) can't source a process substitution.
eval "$(bp completion bash)"

while IFS= read -r line; do
	read -ra COMP_WORDS <<<"${line}"
	if [[ "${line}" == *" " ]]; then
		COMP_WORDS+=("")
	fi
	COMP_CWORD=$((${#COMP_WORDS[@]} - 1))
	# 63 lists the candidates with their descriptions, as a second Tab does.
	COMP_TYPE=63
	COMPREPLY=()
	__bp_bash_autocomplete
	for reply in ${COMPREPLY[@]+"${COMPREPLY[@]}"}; do
		value="${reply%%  -- *}"
		description=""
		if [[ "${reply}" == *"  -- "* ]]; then
			description="${reply#*  -- }"
		fi
		value="${value%"${value##*[! ]}"}"
		printf '%s|%s|%s\n' "${line}" "${value}" "${description}"
	done
done <"${dir}/cases.txt"
