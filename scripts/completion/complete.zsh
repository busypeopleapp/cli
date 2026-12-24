#!/usr/bin/env zsh
# Completes each line of cases.txt (the cursor at its end) with bp's zsh
# completion, and prints "line|value|description" for each candidate.
# compsys is stubbed: _describe prints what it is given, unfiltered, as
# the -U the script passes it asks.
emulate -L zsh
dir=${0:A:h}
compdef() { :; }
typeset -A compstate # set by the script, read by nothing here
_describe() {
	local entry value description
	for entry in "${(@P)2}"; do
		# "value:description", the colons of the value escaped.
		if [[ $entry =~ '^((\\\\:|[^:])*):(.*)$' ]]; then
			value=$match[1] description=$match[3]
		else
			value=$entry description=
		fi
		print -r -- "$line|${value//\\:/:}|$description"
	done
}
_files() { :; } # the shell completes file names
source <(bp completion zsh)

local line
local -a words
while IFS= read -r line; do
	words=(${(s: :)line})
	[[ $line == *' ' ]] && words+=("")
	_bp
done <"$dir/cases.txt"
