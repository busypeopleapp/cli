package ui

import tea "charm.land/bubbletea/v2"

// Config contains TUI-specific configuration.
type Config struct {
	ShowAllFiles     bool
	ShowLineNumbers  bool
	Gopath           string `env:"GOPATH"`
	HomeDir          string `env:"HOME"`
	GlamourMaxWidth  uint
	GlamourStyle     string `env:"GLAMOUR_STYLE"`
	EnableMouse      bool
	PreserveNewLines bool

	// Images controls whether to render images in the pager using the
	// terminal's graphics protocol. ImageProtocol can be one of "auto",
	// "kitty", "iterm2", "sixel", or "none" (see utils.ImageProtocol*
	// constants); Bubble Tea draws the iTerm2 and sixel ones (a bp change),
	// and "auto" only detects kitty. ImageMaxRows limits the number of terminal rows an image may occupy; zero means no
	// limit.
	Images        bool   `env:"GLOW_IMAGES"         envDefault:"true"`
	ImageProtocol string `env:"GLOW_IMAGE_PROTOCOL" envDefault:"auto"`
	ImageMaxRows  int    `env:"GLOW_IMAGE_MAX_ROWS" envDefault:"20"`

	// LoadRemoteImages controls whether images referenced by http(s) URLs
	// are fetched and rendered. It is disabled by default: fetching remote
	// images reveals your IP address to the image's host and uses
	// bandwidth, much like a tracking pixel would. While disabled, remote
	// images render as a link followed by a note saying they were not
	// loaded.
	LoadRemoteImages bool `env:"GLOW_LOAD_REMOTE_IMAGES" envDefault:"false"`

	// Working directory or file path
	Path string

	// Edit, when set, is what e runs instead of the editor on a document:
	// its file is read again afterwards, and an error it returns shows in
	// the status bar (a bp change).
	Edit func(path string) tea.ExecCommand

	// EditBlock, when set, is what e and enter run on the block selected with tab, or
	// a click on its button: the block's index in the document. The document
	// is read again afterwards, as for Edit (a bp change).
	EditBlock func(block int) tea.ExecCommand

	// BlockMark marks the buttons of the blocks EditBlock edits: a line
	// holding it, one after each block, is that block's button, its text the
	// label. It isn't shown (a bp change).
	BlockMark string

	// Restyle, when set, changes a document once rendered with glamour,
	// before it is laid out (a bp change).
	Restyle func(rendered string) string

	// ReadOnly turns e off and leaves it out of the help (a bp change).
	ReadOnly bool

	// For debugging the UI
	GlamourEnabled bool `env:"GLOW_ENABLE_GLAMOUR" envDefault:"true"`
}
