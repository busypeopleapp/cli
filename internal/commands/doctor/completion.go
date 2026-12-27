package doctor

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"busypeople.tech/cli/internal/output"
)

// completion checks that the user's shell loads bp's completion: from its
// startup file, or from a completion folder where a package installs it.
func (d *doctor) completion(ctx context.Context) output.Check {
	c := output.Check{ID: "completion.shell", Label: d.loc.Get("Shell"), Status: output.CheckOK}
	shell := strings.TrimSuffix(filepath.Base(d.st.Getenv("SHELL")), ".exe")
	home := d.st.Getenv("HOME")
	if shell == "." || shell == "" || home == "" {
		c.Status, c.Detail = output.CheckSkipped, d.loc.Get("unknown shell")
		c.Hint = d.loc.Get("see bp completion --help")
		return c
	}
	var files, folders []string
	var hint string
	switch shell {
	case "bash":
		files = []string{".bashrc", ".bash_profile", ".profile"}
		folders = d.systemPaths(
			"/usr/share/bash-completion/completions/bp", "/usr/local/share/bash-completion/completions/bp",
			"/opt/homebrew/etc/bash_completion.d/bp", "/usr/local/etc/bash_completion.d/bp",
		)
		hint = d.loc.Get(`add 'eval "$(bp completion bash)"' to ~/.bashrc`)
	case "zsh":
		if omz := d.ohMyZsh(home); omz != "" {
			return d.ohMyZshCompletion(ctx, c, home, omz)
		}
		files = []string{filepath.Join(d.zdotdir(home), ".zshrc")}
		folders = d.zshCompletions(ctx, files[0])
		hint = d.loc.Get(`add "source <(bp completion zsh)" to ~/.zshrc, after compinit`)
	case "fish":
		conf := d.st.Getenv("XDG_CONFIG_HOME")
		if conf == "" {
			conf = filepath.Join(home, ".config")
		}
		files = []string{filepath.Join(conf, "fish", "config.fish")}
		folders = append(
			[]string{filepath.Join(conf, "fish", "completions", "bp.fish")},
			d.systemPaths(
				"/usr/share/fish/vendor_completions.d/bp.fish", "/opt/homebrew/share/fish/vendor_completions.d/bp.fish",
			)...,
		)
		hint = d.loc.Get("run: bp completion fish > ~/.config/fish/completions/bp.fish")
	default:
		// PowerShell's profile can't be read from here.
		c.Status, c.Detail = output.CheckSkipped, d.loc.Get("%s: can't tell", shell)
		c.Hint = d.loc.Get("see bp completion --help")
		return c
	}
	for _, name := range files {
		path := name
		if !filepath.IsAbs(path) {
			path = filepath.Join(home, name)
		}
		if data, err := os.ReadFile(
			path,
		); err == nil &&
			bytes.Contains(data, []byte("bp completion "+shell)) {
			c.Detail = d.loc.Get("%s, loaded by %s", shell, path)
			return c
		}
	}
	if path := firstExisting(folders); path != "" {
		c.Detail = d.loc.Get("%s, installed in %s", shell, path)
		return c
	}
	c.Status, c.Detail, c.Hint = output.CheckWarning, d.loc.Get("%s: not set up", shell), hint
	return c
}

// zshCompletions returns the paths where zsh finds a completion of bp: in
// the folders of its fpath, which differ between systems (Debian's leaves
// /usr/share/zsh/site-functions out), and in the system folders zshrc names.
func (d *doctor) zshCompletions(ctx context.Context, zshrc string) []string {
	ctx, cancel := context.WithTimeout(ctx, zshTimeout)
	defer cancel()
	// -f: without the startup files of the user, which can do anything.
	zsh := d.st.Getenv("SHELL")
	cmd := exec.CommandContext(ctx, zsh, "-fc", "print -rl -- $fpath")
	cmd.WaitDelay = zshTimeout
	cmd.Env = []string{"PATH=" + d.st.Getenv("PATH")}
	if fpath := d.st.Getenv("FPATH"); fpath != "" {
		cmd.Env = append(cmd.Env, "FPATH="+fpath)
	}
	out, err := cmd.Output()
	if err != nil {
		return d.systemPaths(zshSystemPaths...)
	}
	var paths []string
	for dir := range strings.Lines(string(out)) {
		if dir = strings.TrimSpace(dir); filepath.IsAbs(dir) {
			paths = append(paths, filepath.Join(dir, "_bp"))
		}
	}
	data, _ := os.ReadFile(zshrc)
	for _, path := range zshSystemPaths {
		if bytes.Contains(data, []byte(filepath.Dir(path))) {
			paths = append(paths, d.systemPaths(path)...)
		}
	}
	return paths
}

// systemPaths returns paths under the root of the system's folders.
func (d *doctor) systemPaths(paths ...string) []string {
	if d.st.SystemRoot == "" {
		return paths
	}
	rooted := make([]string, len(paths))
	for i, path := range paths {
		rooted[i] = filepath.Join(d.st.SystemRoot, path)
	}
	return rooted
}

// zshTimeout is how long zsh has to print its fpath.
const zshTimeout = 2 * time.Second

// zshSystemPaths are where packages install the zsh completion.
var zshSystemPaths = []string{
	"/usr/share/zsh/site-functions/_bp", "/usr/share/zsh/vendor-completions/_bp",
	"/usr/local/share/zsh/site-functions/_bp", "/opt/homebrew/share/zsh/site-functions/_bp",
}

// ohMyZsh returns the folder of oh-my-zsh ($ZSH, ~/.oh-my-zsh), empty when
// it is not installed.
func (d *doctor) ohMyZsh(home string) string {
	for _, dir := range []string{d.st.Getenv("ZSH"), filepath.Join(home, ".oh-my-zsh")} {
		if dir == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "oh-my-zsh.sh")); err == nil {
			return dir
		}
	}
	return ""
}

// ohMyZshCompletion checks zsh with oh-my-zsh, where the completion is best
// a custom plugin: _bp in $ZSH_CUSTOM/plugins/bp, which oh-my-zsh puts on
// fpath before compinit, and bp in plugins=(...).
func (d *doctor) ohMyZshCompletion(ctx context.Context, c output.Check, home, omz string) output.Check {
	zshrc := filepath.Join(d.zdotdir(home), ".zshrc")
	data, _ := os.ReadFile(zshrc)
	if bytes.Contains(data, []byte("bp completion zsh")) {
		c.Detail = d.loc.Get("%s, loaded by %s", "zsh", zshrc)
		return c
	}
	custom := d.st.Getenv("ZSH_CUSTOM")
	if custom == "" {
		custom = filepath.Join(omz, "custom")
	}
	plugin := filepath.Join(custom, "plugins", "bp")
	listed := pluginListed(data, "bp")
	switch {
	case firstExisting([]string{filepath.Join(plugin, "_bp"), filepath.Join(plugin, "bp.plugin.zsh")}) == "":
		if path := firstExisting(d.zshCompletions(ctx, zshrc)); path != "" {
			c.Detail = d.loc.Get("%s, installed in %s", "zsh", path)
			return c
		}
		c.Status, c.Detail = output.CheckWarning, d.loc.Get("zsh with oh-my-zsh: not set up")
		c.Hint = d.loc.Get(
			"run: mkdir -p %[1]s && bp completion zsh > %[1]s/_bp, then add bp to plugins=(...) in %[2]s",
			plugin,
			zshrc,
		)
	case !listed:
		c.Status, c.Detail = output.CheckWarning, d.loc.Get("zsh with oh-my-zsh: the bp plugin is not in plugins=(...)")
		c.Hint = d.loc.Get("add bp to plugins=(...) in %s", zshrc)
	default:
		c.Detail = d.loc.Get("zsh, oh-my-zsh plugin in %s", plugin)
	}
	return c
}

// pluginListed reports whether a .zshrc lists plugin in plugins=(...),
// over one or several lines.
func pluginListed(zshrc []byte, plugin string) bool {
	for _, m := range pluginsRe.FindAllSubmatch(zshrc, -1) {
		for line := range strings.SplitSeq(string(m[1]), "\n") {
			line, _, _ = strings.Cut(line, "#")
			if slices.Contains(strings.Fields(line), plugin) {
				return true
			}
		}
	}
	return false
}

var pluginsRe = regexp.MustCompile(`(?m)^[ \t]*plugins=\(([^)]*)\)`)

func firstExisting(paths []string) string {
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

func (d *doctor) zdotdir(home string) string {
	if dir := d.st.Getenv("ZDOTDIR"); dir != "" {
		return dir
	}
	return home
}
