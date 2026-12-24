// Package conversation is what bp's commands about messages share: their
// text for people (Text), and the calls that send, change, delete, pin,
// vote on and mark them read (Client).
package conversation

import (
	"bytes"
	"context"
	"errors"
	"image"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/e2ee"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/upload"
)

// Client changes the messages of the chats of a workspace. Its session is
// one for transfers when it posts files (app.State.TransferSession).
type Client struct {
	St *app.State
	WS *session.Workspace
	R  *refs.Resolver
}

// Post uploads the files at paths for the chat, then posts in with them.
// They are deleted when the message is refused. In a private chat, the
// files and the message are encrypted first.
func (c Client) Post(
	ctx context.Context,
	chat *api.ChatsChatOutput,
	in api.ChatsPostMessageInput,
	paths []string,
) (*api.ChatsMessageOutput, error) {
	locals, clean, err := upload.Read(ctx, c.St, paths, "")
	defer clean()
	if err != nil {
		return nil, err
	}
	content := &e2ee.Content{Body: in.Body}
	if private.Is(chat) {
		if err = c.R.Private().Ready(ctx); err != nil {
			return nil, err //nolint:wrapcheck // Told as it is.
		}
		if content.Files, err = c.sealFiles(locals); err != nil {
			return nil, err
		}
	}
	ids := make([]uuid.UUID, 0, len(locals))
	for i, l := range locals {
		f, errUpload := upload.Send(ctx, c.St, c.WS, c.R, l, &chat.Id,
			c.St.Locale.Get("Uploading %s (%d of %d)", l.Name, i+1, len(locals)))
		if errUpload != nil {
			upload.Discard(ctx, c.R, ids...)
			return nil, errUpload
		}
		ids = append(ids, f.Id)
		if private.Is(chat) {
			content.Files[i].ID = f.Id
		}
	}
	if len(ids) > 0 {
		in.Files = &ids
	}
	// The server wants an id made in the last minutes: after the uploads.
	if in.Id, err = uuid.NewV7(); err != nil {
		return nil, err //nolint:wrapcheck // No randomness left.
	}
	m, err := c.post(ctx, chat, in, content)
	if err != nil {
		if _, unsure := errors.AsType[*unansweredError](err); !unsure {
			upload.Discard(ctx, c.R, ids...)
		}
		return nil, err
	}
	return m, nil
}

// Edit changes the text of a message, which was read before in a private
// chat: its files stay.
func (c Client) Edit(
	ctx context.Context,
	chat *api.ChatsChatOutput,
	message uuid.UUID,
	text string,
) (*api.ChatsMessageOutput, error) {
	patch := func(in api.ChatsPatchMessageInput) (*api.ChatsMessageOutput, error) {
		res, err := c.R.Client().ChatsIdMessagesMessageIdPatchWithResponse(ctx, chat.Id, message,
			&api.ChatsIdMessagesMessageIdPatchParams{XBusypeopleWorkspace: c.R.Workspace()}, in)
		if err != nil {
			return nil, err //nolint:wrapcheck // Told by the caller.
		}
		return res.JSON200, nil
	}
	if !private.Is(chat) {
		m, err := patch(api.ChatsPatchMessageInput{Body: &text})
		if err != nil {
			return nil, c.St.APIError(c.WS, err)
		}
		return m, nil
	}
	before := c.R.Private().Content(message)
	if before == nil || before.Reaction != nil {
		return nil, private.Explain(c.St, c.WS, e2ee.ErrUnreadable)
	}
	content := *before
	content.Body = text
	return c.sealed(ctx, chat, message, &content, func(s e2ee.Sealed) (*api.ChatsMessageOutput, error) {
		return patch(api.ChatsPatchMessageInput{
			Ciphertext: &s.Ciphertext, Epoch: &s.Epoch, Generation: &s.Generation,
		})
	})
}

// Delete deletes a message.
func (c Client) Delete(ctx context.Context, chat, message uuid.UUID) error {
	_, err := c.R.Client().ChatsIdMessagesMessageIdDeleteWithResponse(ctx, chat, message,
		&api.ChatsIdMessagesMessageIdDeleteParams{XBusypeopleWorkspace: c.R.Workspace()})
	if err != nil {
		return c.St.APIError(c.WS, err)
	}
	return nil
}

// React adds the user's reaction to a message, or takes it back when add
// is false. root is the first message of its thread, zero when it isn't a
// reply. In a private chat, the reaction is a message of its own.
func (c Client) React(
	ctx context.Context,
	chat *api.ChatsChatOutput,
	message, root uuid.UUID,
	emoji string,
	add bool,
) error {
	if private.Is(chat) {
		return c.reactPrivately(ctx, chat, message, root, emoji, add)
	}
	var err error
	if add {
		_, err = c.R.Client().ChatsIdMessagesMessageIdReactionsEmojiPutWithResponse(ctx, chat.Id, message, emoji,
			&api.ChatsIdMessagesMessageIdReactionsEmojiPutParams{XBusypeopleWorkspace: c.R.Workspace()})
	} else {
		_, err = c.R.Client().ChatsIdMessagesMessageIdReactionsEmojiDeleteWithResponse(ctx, chat.Id, message, emoji,
			&api.ChatsIdMessagesMessageIdReactionsEmojiDeleteParams{XBusypeopleWorkspace: c.R.Workspace()})
	}
	if err != nil {
		return c.St.APIError(c.WS, err)
	}
	return nil
}

// Pin pins a message in its chat, or unpins it when pinned is false.
func (c Client) Pin(ctx context.Context, chat, message uuid.UUID, pinned bool) error {
	var err error
	if pinned {
		_, err = c.R.Client().ChatsIdMessagesMessageIdPinPutWithResponse(ctx, chat, message,
			&api.ChatsIdMessagesMessageIdPinPutParams{XBusypeopleWorkspace: c.R.Workspace()})
	} else {
		_, err = c.R.Client().ChatsIdMessagesMessageIdPinDeleteWithResponse(ctx, chat, message,
			&api.ChatsIdMessagesMessageIdPinDeleteParams{XBusypeopleWorkspace: c.R.Workspace()})
	}
	if err != nil {
		return c.St.APIError(c.WS, err)
	}
	return nil
}

// MarkRead marks the chat read up to the change seq, or its thread of root
// when root isn't zero: replies are numbered with the chat's messages.
func (c Client) MarkRead(ctx context.Context, chat, root uuid.UUID, seq int64) (*api.ChatsReadOutput, error) {
	if root != uuid.Nil {
		res, err := c.R.Client().ChatsIdThreadsMessageIdReadPostWithResponse(ctx, chat, root,
			&api.ChatsIdThreadsMessageIdReadPostParams{XBusypeopleWorkspace: c.R.Workspace()},
			api.ChatsPostThreadReadInput{Seq: seq})
		if err != nil {
			return nil, c.St.APIError(c.WS, err)
		}
		return res.JSON200, nil
	}
	res, err := c.R.Client().ChatsIdReadPostWithResponse(ctx, chat,
		&api.ChatsIdReadPostParams{XBusypeopleWorkspace: c.R.Workspace()}, api.ChatsPostReadInput{Seq: seq})
	if err != nil {
		return nil, c.St.APIError(c.WS, err)
	}
	return res.JSON200, nil
}

// Named writes the members text names, @ada@example.com or @"Ada
// Lovelace", as the server reads mentions, but in code. Those naming
// nobody stay as typed, and are returned.
func (c Client) Named(ctx context.Context, text string) (string, []string, error) {
	var b strings.Builder
	var nobody []string
	from := 0
	for _, at := range naming.FindAllStringSubmatchIndex(text, -1) {
		if at[2] < 0 {
			continue // Code.
		}
		group := 4
		if at[group] < 0 {
			group = 6
		}
		ref := text[at[group]:at[group+1]]
		m, err := c.R.Member(ctx, ref)
		if err != nil {
			if !noMember(err) {
				return "", nil, err
			}
			nobody = append(nobody, refs.PrefixPerson+ref)
			continue
		}
		b.WriteString(text[from:at[3]])
		b.WriteString("<@")
		b.WriteString(m.ID.String())
		b.WriteString(">")
		from = at[1]
	}
	b.WriteString(text[from:])
	return b.String(), nobody, nil
}

// post posts in, whose text and files content has: encrypted in a private
// chat.
func (c Client) post(
	ctx context.Context,
	chat *api.ChatsChatOutput,
	in api.ChatsPostMessageInput,
	content *e2ee.Content,
) (*api.ChatsMessageOutput, error) {
	send := func() (*api.ChatsMessageOutput, error) {
		res, err := c.R.Client().ChatsIdMessagesPostWithResponse(ctx, chat.Id,
			&api.ChatsIdMessagesPostParams{XBusypeopleWorkspace: c.R.Workspace()}, in)
		if _, refused := errors.AsType[*api.APIError](err); err != nil && !refused {
			return nil, &unansweredError{err}
		}
		if err != nil {
			return nil, err //nolint:wrapcheck // Told by the caller.
		}
		return res.JSON201, nil
	}
	if !private.Is(chat) {
		m, err := send()
		if err != nil {
			return nil, c.St.APIError(c.WS, err)
		}
		return m, nil
	}
	in.Body = ""
	return c.sealed(ctx, chat, in.Id, content, func(s e2ee.Sealed) (*api.ChatsMessageOutput, error) {
		in.Ciphertext, in.Epoch, in.Generation = &s.Ciphertext, &s.Epoch, &s.Generation
		return send()
	})
}

// unansweredError is the error of a message sent without an answer: it may
// have been posted.
type unansweredError struct{ err error }

func (e *unansweredError) Error() string { return e.err.Error() }

func (e *unansweredError) Unwrap() error { return e.err }

// sealed encrypts content as the message id of a private chat, and hands it
// to send; again with the new keys when the encryption of the chat started
// over meanwhile. It returns the message sent, opened.
func (c Client) sealed(
	ctx context.Context,
	chat *api.ChatsChatOutput,
	id uuid.UUID,
	content *e2ee.Content,
	send func(s e2ee.Sealed) (*api.ChatsMessageOutput, error),
) (*api.ChatsMessageOutput, error) {
	for again := true; ; again = false {
		s, err := c.R.Private().Seal(ctx, chat, id, content)
		if err != nil {
			return nil, err //nolint:wrapcheck // Told as it is.
		}
		m, err := send(s)
		if err == nil {
			list := []api.ChatsMessageOutput{*m}
			c.R.Private().Open(ctx, chat.Id, list)
			return &list[0], nil
		}
		if !again || !errors.Is(err, api.ErrConflict) {
			return nil, c.St.APIError(c.WS, err)
		}
		if chat, err = c.R.Chat(ctx, chat.Id.String()); err != nil {
			return nil, err
		}
	}
}

// sealFiles encrypts the files of locals, each with a key of its own, and
// returns what their message says of them, their ids missing.
func (c Client) sealFiles(locals []upload.Local) ([]e2ee.File, error) {
	files := make([]e2ee.File, len(locals))
	for i := range locals {
		l := &locals[i]
		data, err := os.ReadFile(l.Path)
		if err != nil {
			return nil, c.St.Locale.Errorf("can't read %s: %v", l.Path, err)
		}
		files[i] = e2ee.File{Name: l.Name, MimeType: l.Mime, Size: int64(len(data))}
		if refs.IsPicture(l.Mime) {
			// The server can't measure it: its readers are told here.
			if about, _, errPicture := image.DecodeConfig(bytes.NewReader(data)); errPicture == nil {
				files[i].Width, files[i].Height = new(int64(about.Width)), new(int64(about.Height))
			}
		}
		if l.Sealed, files[i].Key, err = e2ee.SealFile(data); err != nil {
			return nil, err //nolint:wrapcheck // Says what failed.
		}
	}
	return files, nil
}

// reactPrivately is React in a private chat, whose server can't check the
// emoji.
func (c Client) reactPrivately(
	ctx context.Context,
	chat *api.ChatsChatOutput,
	message, root uuid.UUID,
	emoji string,
	add bool,
) error {
	if !isEmoji(emoji) {
		return app.UsageError{Err: c.St.Locale.Errorf("%s is not an emoji, nor the :shortcode: of one", emoji)}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err //nolint:wrapcheck // No randomness left.
	}
	in := api.ChatsPostMessageInput{Id: id}
	if root != uuid.Nil {
		in.ThreadRoot = &root
	}
	_, err = c.post(ctx, chat, in, &e2ee.Content{Reaction: &e2ee.Reaction{Emoji: emoji, Message: message, On: add}})
	return err
}

// shortcode is the name of a custom emoji.
var shortcode = regexp.MustCompile(`^:[a-z0-9_+-]+:$`)

// emojiRunes is more than any emoji has: families are several joined.
const emojiRunes = 16

// isEmoji tells whether s looks like one emoji, or the name of one.
func isEmoji(s string) bool {
	if shortcode.MatchString(s) {
		return true
	}
	symbol := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
		symbol = symbol || r > unicode.MaxLatin1
	}
	return symbol && utf8.RuneCountInString(s) <= emojiRunes
}

// naming finds the members a text names, @ada@example.com or @"Ada
// Lovelace", after code, which names nobody.
var naming = regexp.MustCompile(
	"(?s)```.*?(?:```|$)|`[^`\n]*`|" + `(^|[^\w@/.])@(?:"([^"\n]+)"|([\w.+-]+@[\w-]+(?:\.[\w-]+)+))`,
)

// noMember tells whether err is that a name is nobody's, or several
// members'.
func noMember(err error) bool {
	if _, ok := errors.AsType[app.UsageError](err); ok {
		return true
	}
	e, ok := errors.AsType[*exitcode.Error](err)
	return ok && (e.ExitCode() == exitcode.NotFound || e.ExitCode() == exitcode.Usage)
}
