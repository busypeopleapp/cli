// Package images shows pictures in the terminal. Views put them in their
// tea.View (Bubble Tea v2.4 draws them); this package tells which protocol
// the terminal speaks, correcting two choices of Bubble Tea's own check.
// Outside views, Support.Encode draws them at the cursor.
package images

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

// Protocol is a way of drawing pictures in a terminal, as the images key of
// config.toml and BP_IMAGES name it.
type Protocol string

// The protocols. Auto (empty) detects the terminal's.
const (
	Auto   Protocol = ""
	Kitty  Protocol = "kitty"
	ITerm  Protocol = "iterm"
	Sixel  Protocol = "sixel"
	Blocks Protocol = "blocks"
)

// ErrInvalidProtocol is a protocol name that is none of Protocol's.
var ErrInvalidProtocol = errors.New("invalid image protocol")

// Support is what the terminal draws pictures with, and the size of its
// cells in pixels, which gives the shape of a picture's box in cells.
type Support struct {
	Protocol   Protocol `json:"protocol"`
	CellWidth  int      `json:"cell_width"`
	CellHeight int      `json:"cell_height"`
	// Forced is true when the protocol came from the images preference
	// rather than from the terminal.
	Forced bool `json:"forced"`
}

// ParseProtocol returns the protocol named s.
func ParseProtocol(s string) (Protocol, error) {
	p := Protocol(s)
	if !slices.Contains([]Protocol{Auto, Kitty, ITerm, Sixel, Blocks}, p) {
		return Auto, ErrInvalidProtocol
	}
	return p, nil
}

// Tea returns the protocol for tea.WithImageProtocol.
func (p Protocol) Tea() tea.ImageProtocol {
	switch p {
	case Kitty:
		return tea.ImageProtocolKitty
	case ITerm:
		return tea.ImageProtocolITerm2
	case Sixel:
		return tea.ImageProtocolSixel
	case Blocks:
		return tea.ImageProtocolHalfBlocks
	case Auto:
	}
	return tea.ImageProtocolAuto
}

// Terminal is the terminal Detect asks.
type Terminal struct {
	// In and Out are its streams.
	In  io.Reader
	Out io.Writer
	// Getenv reads the environment.
	Getenv func(string) string
	// Profile is its colors; Bubble Tea detects them when Unknown (zero).
	// Kitty images need 256 colors at least.
	Profile colorprofile.Profile
	// Forced is the images preference: a protocol used as it is, the cell
	// size still asked.
	Forced Protocol
}

// Detect asks the terminal what it draws pictures with. It runs Bubble
// Tea's check in an empty inline program, so it takes the terminal for up
// to a second (when it doesn't answer), and corrects it:
//
//   - LC_TERMINAL is dropped when TERM_PROGRAM names another terminal: a
//     VS Code started from iTerm2 inherits LC_TERMINAL=iTerm2, which makes
//     Bubble Tea pick iTerm2 images VS Code may not draw (Environ).
//   - VS Code's terminal reports Sixel once its image support is on (images
//     and GPU acceleration on), and then draws iTerm2 images too, in full
//     color where Sixel has 256: iTerm2 it is.
func Detect(ctx context.Context, term Terminal) (Support, error) {
	m := &detectModel{}
	opts := []tea.ProgramOption{
		tea.WithContext(ctx), tea.WithInput(term.In), tea.WithOutput(term.Out),
		tea.WithEnvironment(Environ(term.Getenv)),
	}
	if term.Profile != colorprofile.Unknown {
		opts = append(opts, tea.WithColorProfile(term.Profile))
	}
	forced := term.Forced
	if forced != Auto {
		opts = append(opts, tea.WithImageProtocol(forced.Tea()))
	}
	if _, err := tea.NewProgram(m, opts...).Run(); err != nil {
		return Support{}, err
	}
	if !m.done {
		return Support{}, ErrNoAnswer
	}
	s := Support{
		Protocol:   fromTea(m.support.Protocol),
		CellWidth:  m.support.CellWidth,
		CellHeight: m.support.CellHeight,
		Forced:     forced != Auto,
	}
	if !s.Forced && s.Protocol == Sixel && term.Getenv("TERM_PROGRAM") == "vscode" {
		s.Protocol = ITerm
	}
	return s, nil
}

// ErrNoAnswer is a detection that ended before Bubble Tea's check did.
var ErrNoAnswer = errors.New("the image check ended without an answer")

// Environ returns the environment Bubble Tea reads to tell the terminal
// and its colors ("KEY=value"), without a stale LC_TERMINAL: iTerm2 sets it
// so that it survives ssh, where TERM_PROGRAM doesn't, so a program started
// from iTerm2 passes it on to its own terminal. It is stale when
// TERM_PROGRAM names another terminal. Views pass it to
// tea.WithEnvironment.
func Environ(getenv func(string) string) []string {
	program, terminal := getenv("TERM_PROGRAM"), getenv("LC_TERMINAL")
	stale := program != "" && terminal != "" && !sameTerminal(program, terminal)
	// Not nil: Bubble Tea reads the process's own environment then.
	environ := []string{}
	for _, key := range terminalKeys {
		if stale && strings.HasPrefix(key, "LC_TERMINAL") {
			continue
		}
		if v := getenv(key); v != "" {
			environ = append(environ, key+"="+v)
		}
	}
	return environ
}

// terminalKeys are the variables that tell the terminal, the multiplexer
// and the colors.
var terminalKeys = []string{
	"TERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "LC_TERMINAL", "LC_TERMINAL_VERSION",
	"COLORTERM", "NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE", "TMUX", "TMUX_PANE", "STY",
	"SSH_TTY", "SSH_CONNECTION", "WT_SESSION", "KITTY_WINDOW_ID", "WEZTERM_EXECUTABLE",
}

type detectModel struct {
	support tea.ImageSupportMsg
	done    bool
}

func (m *detectModel) Init() tea.Cmd { return tea.RequestImageSupport }

func (m *detectModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.ImageSupportMsg:
		m.support, m.done = msg, true
		return m, tea.Quit
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *detectModel) View() tea.View { return tea.NewView("") }

func fromTea(p tea.ImageProtocol) Protocol {
	switch p {
	case tea.ImageProtocolKitty:
		return Kitty
	case tea.ImageProtocolITerm2:
		return ITerm
	case tea.ImageProtocolSixel:
		return Sixel
	case tea.ImageProtocolAuto, tea.ImageProtocolHalfBlocks:
	}
	return Blocks
}

// sameTerminal reports whether TERM_PROGRAM and LC_TERMINAL name the same
// terminal: iTerm2 sets them to iTerm.app and iTerm2.
func sameTerminal(program, terminal string) bool {
	p, t := strings.ToLower(program), strings.ToLower(terminal)
	return strings.Contains(p, t) || strings.Contains(t, strings.TrimSuffix(p, ".app"))
}
