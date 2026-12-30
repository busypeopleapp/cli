package tui

import (
	"image"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Pager is a full-screen view of long text, such as rendered Markdown:
// the arrows, the page keys, g and G scroll, q or Esc quits. Keys can act on
// what it shows (Actions).
type Pager struct {
	env      Env
	keys     Keys
	help     help.Model
	title    string
	vp       viewport.Model
	pictures []Picture
	actions  []Action
	status   StatusMsg
	width    int
	height   int
}

// Picture is a picture in a pager's content, over the blank cells the
// content leaves for it.
type Picture struct {
	Image image.Image
	// Row is its first line in the content, Col its first column.
	Row, Col int
	// Cols and Rows are its size in cells.
	Cols, Rows int
}

// NewPager returns a pager of content, styled text, under an optional
// title.
func NewPager(env Env, title, content string) *Pager {
	p := &Pager{env: env, keys: NewKeys(env.Locale), help: help.New(), title: title}
	p.help.Styles.ShortKey = env.Theme.Heading()
	p.help.Styles.ShortDesc = env.Theme.Faint()
	p.help.Styles.ShortSeparator = env.Theme.Faint()
	p.vp = viewport.New()
	p.vp.KeyMap = viewport.KeyMap{
		PageDown:     p.keys.PageDn,
		PageUp:       p.keys.PageUp,
		HalfPageUp:   key.NewBinding(key.WithKeys("ctrl+u")),
		HalfPageDown: key.NewBinding(key.WithKeys("ctrl+d")),
		Up:           p.keys.Up,
		Down:         p.keys.Down,
		Left:         key.NewBinding(key.WithKeys("left", "h")),
		Right:        key.NewBinding(key.WithKeys("right", "l")),
	}
	p.vp.SetContent(strings.TrimRight(content, "\n"))
	p.resize(env.Width, env.Height)
	return p
}

// Pictures sets the pictures of the content, which scroll with it, drawn
// with Env.Images.
func (p *Pager) Pictures(pictures ...Picture) *Pager {
	p.pictures = pictures
	return p
}

// Wrap shows the lines longer than the screen on several rows, cut anywhere,
// instead of having them scrolled to: for plain text. It is not for a content
// with Pictures.
func (p *Pager) Wrap() *Pager {
	p.vp.SoftWrap = true
	return p
}

// Actions adds keys acting on what the pager shows: they run with the row -1,
// and take their key from the scrolling ones. A StatusMsg shows what they did,
// until the next key.
func (p *Pager) Actions(actions ...Action) *Pager {
	p.actions = append(p.actions, actions...)
	return p
}

// QuitHelp sets what the help line says q does, when the pager is part of a
// model that goes back to something else.
func (p *Pager) QuitHelp(does string) *Pager {
	p.keys.Quit.SetHelp(p.keys.Quit.Help().Key, does)
	return p
}

// Init starts nothing.
func (p *Pager) Init() tea.Cmd {
	return nil
}

// Update scrolls, resizes and quits.
func (p *Pager) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.resize(msg.Width, msg.Height)
		return p, nil
	case StatusMsg:
		p.status = msg
		return p, nil
	case tea.KeyPressMsg:
		p.status = StatusMsg{}
		if key.Matches(msg, p.keys.Quit) {
			return p, tea.Quit
		}
		for _, a := range p.actions {
			if key.Matches(msg, a.Key) {
				if a.Enabled != nil && !a.Enabled(-1) {
					return p, nil
				}
				return p, a.Run(-1)
			}
		}
		switch {
		case key.Matches(msg, p.keys.Top):
			p.vp.GotoTop()
			return p, nil
		case key.Matches(msg, p.keys.Bottom):
			p.vp.GotoBottom()
			return p, nil
		}
	}
	var cmd tea.Cmd
	p.vp, cmd = p.vp.Update(msg)
	return p, cmd
}

// View draws the title, the text and the help line, on the whole screen.
func (p *Pager) View() tea.View {
	var sb strings.Builder
	if p.title != "" {
		sb.WriteString(p.env.Theme.Heading().Render(p.title))
		sb.WriteString("\n")
	}
	sb.WriteString(p.vp.View())
	sb.WriteString("\n")
	sb.WriteString(p.footer())
	v := tea.NewView(sb.String())
	v.AltScreen = true
	v.Images = p.images()
	return v
}

// footer is how far the text is scrolled, or the status, then the help.
func (p *Pager) footer() string {
	said := p.env.Theme.Faint().Render(p.env.Locale.Get("%d%%", int(p.vp.ScrollPercent()*100)))
	if p.status.Text != "" {
		text := p.status.Text
		if p.width > 0 {
			text = ansi.Truncate(text, p.width, "…")
		}
		said = statusStyle(p.env.Theme, p.status.Level).Render(text)
	}
	bindings := []key.Binding{p.keys.Quit}
	for _, a := range p.actions {
		if a.Enabled == nil || a.Enabled(-1) {
			bindings = append(bindings, a.Key)
		}
	}
	line := p.help.ShortHelpView(
		append(bindings, p.keys.Up, p.keys.Down, p.keys.PageDn, p.keys.Top, p.keys.Bottom),
	)
	if p.width > 0 {
		line = ansi.Truncate(line, max(p.width-lipgloss.Width(said)-2, 0), "…")
	}
	return said + "  " + line
}

// images are the pictures on the screen, cut to the text's rows.
func (p *Pager) images() []tea.Image {
	top := 0
	if p.title != "" {
		top = 1
	}
	clip := image.Rect(0, top, p.vp.Width(), top+p.vp.Height())
	var imgs []tea.Image
	for _, pic := range p.pictures {
		x, y := pic.Col-p.vp.XOffset(), top+pic.Row-p.vp.YOffset()
		if !image.Rect(x, y, x+pic.Cols, y+pic.Rows).Overlaps(clip) {
			continue
		}
		imgs = append(imgs, tea.Image{
			Image: pic.Image, X: x, Y: y, Width: pic.Cols, Height: pic.Rows, Clip: &clip,
		})
	}
	return imgs
}

func (p *Pager) resize(width, height int) {
	p.width, p.height = width, height
	if width > 0 {
		p.vp.SetWidth(width)
	}
	if height > 0 {
		chrome := 1
		if p.title != "" {
			chrome++
		}
		p.vp.SetHeight(max(height-chrome, 1))
	}
}
