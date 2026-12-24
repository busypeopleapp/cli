# Completes each line of cases.txt (the cursor at its end) with bp's fish
# completion, and prints "line|value|description" for each candidate.
set -l dir (status dirname)
bp completion fish | source
function __fish_complete_path; end # file names are not checked, as in zsh
for line in (string split \n -- (cat $dir/cases.txt))
    for candidate in (complete -C "$line")
        set -l parts (string split -m 1 \t -- $candidate)
        set -q parts[2]; or set parts[2] ''
        printf '%s|%s|%s\n' "$line" $parts[1] $parts[2]
    end
end
