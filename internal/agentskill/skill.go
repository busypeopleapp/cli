package agentskill

import _ "embed"

//go:embed skill/SKILL.md
var skillMD string

// ReferencePath is where the command reference goes in the skill.
const ReferencePath = "references/commands.md"

// Files returns the files of the skill, by path in its folder: SKILL.md,
// and reference (bp's command reference, in Markdown) at ReferencePath.
func Files(reference string) map[string]string {
	return map[string]string{"SKILL.md": skillMD, ReferencePath: reference}
}
