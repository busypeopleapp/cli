package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/complete"
)

// scriptPatch replaces old, which must be in the script, with new.
type scriptPatch struct {
	old, new string
}

// scriptPatches are the changes bp makes to urfave/cli's completion
// scripts, by shell. bash, zsh and pwsh pass the word being typed in
// complete.WordEnv and no longer filter the values by prefix: bp keeps
// those that match it, names and paths included. fish filters by itself,
// on the descriptions too when no value starts with the word: its script
// only gets file names to fall back to.
var scriptPatches = map[string][]scriptPatch{
	"bash": {
		{
			old: `opts=$(eval "${request_comp}" 2>/dev/null)`,
			new: `opts=$(export ` + complete.WordEnv + `="${cur}"; eval "${request_comp}" 2>/dev/null)`,
		},
		{
			old: `if [[ -z "${token}" || "${token}" != "${cur}"* ]]; then`,
			new: `if [[ -z "${token}" ]]; then # bp kept the tokens matching ${cur}`,
		},
		// Values matched by name share the start of their ids, which bash
		// would put in place of the word typed: the word as one more value
		// leaves them no common start, and a second Tab lists them.
		{
			old: "    else\n      COMPREPLY=(\"${matches[@]}\")\n    fi\n",
			new: "    else\n      COMPREPLY=(\"${matches[@]}\")\n" +
				"      # Matched by name, not by their start: keep the word typed.\n" +
				"      if [[ ${#matches[@]} -gt 1 && -n \"${cur}\" && \"${matches[0]}\" != \"${cur}\"* ]]; then\n" +
				"        COMPREPLY+=(\"${cur}\")\n" +
				"      fi\n" +
				"    fi\n",
		},
	},
	"zsh": {
		// Stops the script when the command line holds no word: after an
		// unquoted # (a comment with interactivecomments), zsh would
		// otherwise run --generate-shell-completion as a command.
		{
			old: "() {\n",
			new: "() {\n\t[[ -n \"${words[1]}\" ]] || return 1 # nothing to complete in a comment\n",
		},
		{
			old: `$(${words[@]:0:#words[@]-1} ${current} --generate-shell-completion)`,
			new: `$(` + complete.WordEnv + `=${current} ${words[@]:0:#words[@]-1} ${current} --generate-shell-completion)`,
		},
		{
			old: `$(${words[@]:0:#words[@]-1} --generate-shell-completion)`,
			new: `$(` + complete.WordEnv + `=${current} ${words[@]:0:#words[@]-1} --generate-shell-completion)`,
		},
		// Values matched by name share the start of their ids, which zsh
		// would put in place of the word typed: a menu of the whole values
		// instead, Tab going to the next.
		{
			old: "\t\t_describe 'values' opts\n",
			new: "\t\t_describe 'values' opts -U # bp kept the values matching $current\n" +
				"\t\t# Matched by name, not by their start: a menu of the whole values.\n" +
				"\t\t[[ -n $current && ${opts[1]} != ${(b)current}* ]] && compstate[insert]=menu\n",
		},
	},
	// The script tells fish never to complete files (-f): when bp has
	// nothing to suggest (bp files upload), they are given here, as the
	// other shells do by themselves.
	"fish": {
		{
			old: "    for line in $results\n",
			new: "    if test (count $results) -eq 0 # bp has nothing to suggest: files\n" +
				"        __fish_complete_path (commandline -ct)\n" +
				"        return\n" +
				"    end\n\n" +
				"    for line in $results\n",
		},
	},
	"pwsh": {
		{
			old: "    & $words[0] @arguments | ForEach-Object {",
			new: "    $env:" + complete.WordEnv + " = $wordToComplete\n" +
				"    $lines = & $words[0] @arguments\n" +
				"    Remove-Item Env:" + complete.WordEnv + " -ErrorAction SilentlyContinue\n" +
				"    $lines | ForEach-Object {",
		},
		{
			old: `        # PowerShell shows the results of a native completer as they are, so
        # keep only the ones that start with the word being completed.
        if ($completion.StartsWith($wordToComplete, [System.StringComparison]::OrdinalIgnoreCase)) {
            [System.Management.Automation.CompletionResult]::new($completion, $completion, 'ParameterValue', $description)
        }`,
			new: `        # bp kept the ones that match the word being completed.
        [System.Management.Automation.CompletionResult]::new($completion, $completion, 'ParameterValue', $description)`,
		},
	},
}

// errScriptChanged is returned when urfave/cli's script no longer holds
// what a patch replaces, after an upgrade of urfave/cli.
var errScriptChanged = errors.New("the completion script of urfave/cli changed")

// patchScript applies patches to the script action prints.
func patchScript(action cli.ActionFunc, patches []scriptPatch) cli.ActionFunc {
	return func(ctx context.Context, cmd *cli.Command) error {
		root := cmd.Root()
		out := root.Writer
		var script bytes.Buffer
		root.Writer = &script
		err := action(ctx, cmd)
		root.Writer = out
		if err != nil {
			return err
		}
		text := script.String()
		for _, p := range patches {
			if !strings.Contains(text, p.old) {
				return fmt.Errorf("%w: no %q", errScriptChanged, p.old)
			}
			text = strings.Replace(text, p.old, p.new, 1)
		}
		if _, err = io.WriteString(out, text); err != nil {
			return fmt.Errorf("failed to write the completion script: %w", err)
		}
		return nil
	}
}
