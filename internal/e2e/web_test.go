package e2e_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
	"github.com/chromedp/chromedp/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// webTimeout is how long an action of the web app has to happen: joins
	// of private chats go through the server and the other devices.
	webTimeout = 45 * time.Second

	encryptionPage = "/preferences/encryption"
	// Not the one of a message being changed.
	composer = `//*[@data-slot="chat-composer-input"][not(ancestor::*[@data-slot="chat-message"])]`
)

// web is the web app, signed in as somebody, in a browser of its own: its
// cookies and its encryption keys are its.
type web struct {
	name string
	// console is what the pages wrote to the browser's.
	console output
	ctx     context.Context //nolint:containedctx // chromedp's page is its context.
}

// openBrowser connects to the stack's browser, for openWeb.
func (s *stack) openBrowser(t *testing.T) {
	t.Helper()
	// Not the test's context: it ends before the screenshots of a failure.
	allocator, stop := remote.NewAllocator(context.WithoutCancel(t.Context()), s.browser)
	t.Cleanup(stop)
	ctx, stopBrowser := chromedp.NewContext(allocator)
	t.Cleanup(stopBrowser)
	require.NoError(t, chromedp.Do(ctx), "connect to the browser")
	s.chrome = ctx
}

// openWeb signs in to the workspace as the member name, in a new browser
// profile.
func (s *stack) openWeb(t *testing.T, name string) *web {
	t.Helper()
	ctx, stop := chromedp.NewContext(s.chrome, chromedp.WithNewBrowserContext())
	w := &web{name: name, ctx: ctx}
	t.Cleanup(func() {
		if t.Failed() {
			w.screenshot(t)
			t.Logf("console of %s:\n%s", name, &w.console)
		}
		stop()
	})
	// The first actions open the page, which lives as long as their context:
	// no timeout there.
	require.NoError(t, chromedp.Do(ctx), "open a page for %s", name)
	messages := chromedp.Console(ctx)
	go func() {
		for m, err := range messages {
			if err != nil {
				return
			}
			_, _ = fmt.Fprintln(&w.console, m.Time.Format(time.TimeOnly), m)
		}
	}()
	w.do(t, "sign in",
		chromedp.Navigate(workspaceURL+"/login"),
		chromedp.SendKeys(`input[name=email]`, address(name)),
		chromedp.SendKeys(`input[type=password]`, password+kb.Enter),
		chromedp.WaitNotPresent(`input[type=password]`),
	)
	return w
}

// do runs actions on the page, which have webTimeout altogether.
func (w *web) do(t *testing.T, what string, actions ...chromedp.Action[chromedp.Void]) {
	t.Helper()
	ctx, cancel := context.WithTimeout(w.ctx, webTimeout)
	defer cancel()
	require.NoError(t, chromedp.Do(ctx, actions...), "%s, in the web app: %s", w.name, what)
}

// get is do for an action that returns something.
func get[T any](t *testing.T, w *web, what string, action chromedp.Action[T]) T {
	t.Helper()
	ctx, cancel := context.WithTimeout(w.ctx, webTimeout)
	defer cancel()
	out, err := chromedp.Run(ctx, action)
	require.NoError(t, err, "%s, in the web app: %s", w.name, what)
	return out
}

// setUpEncryption makes this browser the first device of its user.
func (w *web) setUpEncryption(t *testing.T) {
	t.Helper()
	w.do(t, "set up the encryption",
		chromedp.Navigate(workspaceURL+encryptionPage),
		click(button("Set up")),
	)
	w.seesEncryptionReady(t)
}

// seesEncryptionReady waits for this browser to be a device of its user.
func (w *web) seesEncryptionReady(t *testing.T) {
	t.Helper()
	w.do(t, "wait for the encryption", chromedp.WaitVisible(text("Encryption is set up")))
}

// showLinkCode asks for this browser to be added to its user's devices,
// and returns the code another device approves.
func (w *web) showLinkCode(t *testing.T) string {
	t.Helper()
	w.do(t, "show a link code",
		chromedp.Navigate(workspaceURL+encryptionPage),
		click(button("Show a link code")),
	)
	return strings.TrimSpace(get(t, w, "read the link code", chromedp.Text(`(//code)[1]`)))
}

// approve adds the device that shows code to those of its user, once the
// page shows its digits.
func (w *web) approve(t *testing.T, code, digits string) {
	t.Helper()
	w.do(t, "approve a device",
		chromedp.Navigate(workspaceURL+encryptionPage),
		click(button("Add a device")),
		click(`//*[@role="tab" and normalize-space()="Paste the code"]`),
		chromedp.SendKeys(`input[name=code]`, code),
		click(button("Continue")),
		chromedp.WaitVisible(button("The numbers match, add it")),
		chromedp.WaitVisible(text(digits)),
		click(button("The numbers match, add it")),
	)
}

func (w *web) openChat(t *testing.T, chat string) {
	t.Helper()
	w.do(t, "open the chat", chromedp.Navigate(workspaceURL+"/chats/"+chat))
}

// sees waits for a message with this text.
func (w *web) sees(t *testing.T, body string) {
	t.Helper()
	w.do(t, "wait for the message "+body, chromedp.WaitVisible(message(body)))
}

func (w *web) send(t *testing.T, body string) {
	t.Helper()
	w.do(t, "send "+body,
		chromedp.SendKeys(composer, body+kb.Enter),
		chromedp.WaitVisible(message(body)),
	)
}

// react adds a quick reaction to the message with this text.
func (w *web) react(t *testing.T, body, emoji string) {
	t.Helper()
	w.clickIn(t, body, "React with "+emoji)
}

// seesReaction waits for a reaction under the message with this text.
func (w *web) seesReaction(t *testing.T, body, emoji string) {
	t.Helper()
	w.do(t, "wait for the reaction "+emoji, chromedp.WaitVisible(
		message(body)+`//button[contains(., "`+emoji+`")][not(ancestor::*[@data-slot="chat-message-actions"])]`))
}

// edit replaces the text of the message.
func (w *web) edit(t *testing.T, body, with string) {
	t.Helper()
	w.clickIn(t, body, "Edit")
	field := `//*[@data-slot="chat-message"]//*[@data-slot="chat-composer-input"]`
	w.do(t, "edit "+body,
		chromedp.WaitVisible(field),
		// What is typed takes the place of what is selected.
		chromedp.Evaluate[chromedp.Void](
			`void document.querySelector('[data-slot=chat-message] [data-slot=chat-composer-input]').select()`),
		chromedp.SendKeys(field, with+kb.Enter),
		chromedp.WaitVisible(message(with)),
	)
}

// clickIn clicks a button of a message, which shows on hover.
func (w *web) clickIn(t *testing.T, body, label string) {
	t.Helper()
	w.do(t, label+" on "+body,
		chromedp.WaitVisible(message(body)),
		chromedp.WaitReady(message(body)+`//button[@aria-label="`+label+`"]`),
		// The button is transparent until the mouse is on the message, which
		// Click would wait for.
		chromedp.Evaluate[chromedp.Void](fmt.Sprintf(
			`void document.evaluate(%q, document, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue.click()`,
			message(body)+`//button[@aria-label="`+label+`"]`,
		)),
	)
}

// sendFile sends a file of the folder shared with the browser.
func (w *web) sendFile(t *testing.T, name string) {
	t.Helper()
	w.do(t, "send the file "+name,
		chromedp.WaitVisible(composer),
		chromedp.SetUploadFiles(`//input[@type="file" and @aria-hidden]`, []string{path.Join("/shared", name)}),
		chromedp.WaitVisible(`//*[@data-slot="chat-uploads"]//*[contains(text(), "`+name+`")]`),
		chromedp.SendKeys(composer, kb.Enter),
		chromedp.WaitVisible(file(name)),
	)
}

// download saves the file of a message, and returns its content. It stays in
// the browser's container, whose user owns it: another one than this test's.
func (w *web) download(t *testing.T, s *stack, name string) []byte {
	t.Helper()
	const folder = "/tmp/downloads"
	_, err := chromedp.CallBrowser(w.ctx, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{
		Behavior:         browser.SetDownloadBehaviorBehaviorAllow,
		BrowserContextID: chromedp.FromContext(w.ctx).BrowserContextID,
		DownloadPath:     folder,
	})
	require.NoError(t, err)
	w.do(t, "download "+name, click(file(name)+`//button[@title="Download"]`))
	var data string
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		out, errOut, errRead := s.tryCompose(t.Context(), "exec", "-T", "browser", "cat", path.Join(folder, name))
		assert.NoError(c, errRead, errOut)
		assert.NotEmpty(c, out)
		data = out
	}, webTimeout, pollEvery, "%s was not downloaded", name)
	return []byte(data)
}

// authorize does what the user does in the browser when bp signs in: opens
// link, agrees, and is sent back to bp. The browser can't reach bp from
// its container: its last step is done here.
func (w *web) authorize(t *testing.T, link string) {
	t.Helper()
	w.do(t, "open the page bp gave", chromedp.Navigate(link))
	request := get(t, w, "sign bp in", chromedp.WaitEvent(network.RequestWillBeSent,
		func(ev network.EventRequestWillBeSent) bool {
			return strings.HasPrefix(ev.Request.URL, "http://127.0.0.1:")
		},
		click(button("Open BusyPeople")),
	))
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, request.Request.URL, http.NoBody)
	require.NoError(t, err)
	// Not followed: bp sends the browser back to the web app.
	res, err := http.DefaultTransport.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	require.Equal(t, http.StatusFound, res.StatusCode)
}

// screenshot keeps what the page shows, for a test that failed: go test
// -artifacts keeps it after the test.
func (w *web) screenshot(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(w.ctx, stopTimeout/4)
	defer cancel()
	png, err := chromedp.Run(ctx, chromedp.CaptureScreenshot())
	if err != nil {
		t.Logf("no screenshot of %s: %v", w.name, err)
		return
	}
	name := filepath.Join(t.ArtifactDir(), w.name+".png")
	if err = os.WriteFile(name, png, 0o600); err != nil {
		t.Log(err)
		return
	}
	t.Logf("what %s sees: %s", w.name, name)
}

// click waits for an element to be there and usable, then clicks it.
func click(xpath string) chromedp.Action[chromedp.Void] {
	return chromedp.Steps(chromedp.WaitVisible(xpath), chromedp.WaitEnabled(xpath), chromedp.Click(xpath))
}

func button(label string) string { return `//button[normalize-space()="` + label + `"]` }

func text(s string) string { return `//*[normalize-space(text())="` + s + `"]` }

// message is the message whose text is body.
func message(body string) string {
	return `//*[@data-slot="chat-message"][.//*[@data-slot="chat-markdown"][contains(normalize-space(), "` + body + `")]]`
}

// file is the attached file called name.
func file(name string) string {
	return `//*[@data-slot="chat-message"]//*[@data-slot="chat-file"][contains(., "` + name + `")]`
}
