package ui

import (
	"errors"
	"io"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"
)

// fakeExec is an ExecCommand that does nothing.
type fakeExec struct{}

func (fakeExec) Run() error          { return nil }
func (fakeExec) SetStdin(io.Reader)  {}
func (fakeExec) SetStdout(io.Writer) {}
func (fakeExec) SetStderr(io.Writer) {}

func editPager(t *testing.T, cfg Config) pagerModel {
	t.Helper()
	cfg.GlamourEnabled = true
	common := commonModel{cfg: cfg, styles: newStyles(true), width: 80, height: 10}
	pager := newPagerModel(&common)
	pager.setSize(80, 10)
	pager.currentDocument = markdown{localPath: "page.md"}
	pager.setContent("text")
	return pager
}

func TestPagerEditHook(t *testing.T) {
	var edited string
	m := editPager(t, Config{Edit: func(path string) tea.ExecCommand {
		edited = path
		return fakeExec{}
	}})
	if _, cmd := m.update(key("e")); cmd == nil || edited != "page.md" {
		t.Fatalf("expected e to run Edit on page.md, got %q", edited)
	}
	m, _ = m.update(editorFinishedMsg{errors.New("page changed meanwhile")})
	if !strings.Contains(xansi.Strip(m.View()), "page changed meanwhile") {
		t.Error("expected the edit's error in the status bar")
	}
}

func TestPagerReadOnly(t *testing.T) {
	m := editPager(t, Config{ReadOnly: true})
	if _, cmd := m.update(key("e")); cmd != nil {
		t.Error("expected e to do nothing")
	}
	if strings.Contains(m.helpView(), "edit this document") {
		t.Error("expected no e in the help")
	}
	if !strings.Contains(editPager(t, Config{}).helpView(), "edit this document") {
		t.Error("expected e in the help of a document that can be edited")
	}
}
