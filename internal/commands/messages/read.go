package messages

import (
	"context"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
)

func historyCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onMessage(st, &cli.Command{
		Name:        "history",
		Aliases:     []string{"h"},
		Usage:       loc.Get("Show the previous texts of a message"),
		ArgsUsage:   loc.Get("<chat> <message>"),
		Description: loc.Get("Of a message of yours, or anyone's for an admin of the channel or of the workspace."),
	}, 2, 2, func(ctx context.Context, _ *cli.Command, o *opened, m target) error {
		h, err := o.history(ctx, m.id)
		if err != nil {
			return err
		}
		now, err := refs.AsMessage(h.Message)
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(h.Edits))
		for _, e := range h.Edits {
			ids = append(append(ids, deref(e.EditedBy)), deref(e.Mentions)...)
		}
		if err = o.warn(); err != nil {
			return err
		}
		o.know(ctx, []api.ChatsMessageOutput{*now}, ids...)
		var b strings.Builder
		b.WriteString(o.text.Markdown([]api.ChatsMessageOutput{*now}, nil))
		if len(h.Edits) == 0 {
			b.WriteString("\n*")
			b.WriteString(loc.Get("never changed"))
			b.WriteString("*\n")
		}
		// The latest first, under the message as it is.
		for _, e := range slices.Backward(h.Edits) {
			b.WriteString("\n---\n\n")
			b.WriteString(loc.Get("Version %d, until %s", e.Version, conversation.Moment(loc, e.EditedAt)))
			b.WriteString("\n\n")
			version := versionOf(now, &e)
			text := o.text.Body(version)
			if o.text.Dimmed(version) {
				text = output.DimBlock(text)
			}
			b.WriteString(text)
			b.WriteString("\n")
		}
		return st.Printer.MarkdownPictures(ctx, h, b.String(), pictures(), o.r.Picture)
	})
}

// versionOf is the message m as its previous version e was.
func versionOf(m *api.ChatsMessageOutput, e *api.ChatsMessageEditOutput) *api.ChatsMessageOutput {
	return &api.ChatsMessageOutput{
		Id: m.Id, Chat: m.Chat, Author: m.Author, Kind: api.ChatsMessageOutputKindText,
		Body: e.Body, Ciphertext: e.Ciphertext, Generation: e.Generation, Epoch: e.Epoch,
		Payload: e.Payload,
	}
}

// history reads the message id and its previous versions, opened in a
// private chat.
func (o *opened) history(ctx context.Context, id uuid.UUID) (*api.ChatsMessageHistoryOutput, error) {
	res, err := o.r.Client().ChatsIdMessagesMessageIdEditsGetWithResponse(ctx, o.chat.Id, id,
		&api.ChatsIdMessagesMessageIdEditsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.apiError(err)
	}
	h := res.JSON200
	now, err := refs.AsMessage(h.Message)
	if err != nil {
		return nil, err
	}
	// The message itself last: Edit changes what was read last.
	for i := range h.Edits {
		e := &h.Edits[i]
		list := []api.ChatsMessageOutput{*versionOf(now, e)}
		o.r.Private().Open(ctx, o.chat.Id, list)
		e.Body, e.Ciphertext = list[0].Body, list[0].Ciphertext
	}
	list := []api.ChatsMessageOutput{*now}
	o.r.Private().Open(ctx, o.chat.Id, list)
	return h, refs.FromMessage(&h.Message, &list[0])
}

func pinsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "pins",
		Usage:     loc.Get("List the pinned messages of a chat, the latest pinned first"),
		ArgsUsage: loc.Get("<chat>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, chatField(st))
			if err != nil {
				return err
			}
			if len(args) != 1 {
				return usage(st, cmd)
			}
			o, err := openChat(ctx, st, args[0])
			if err != nil {
				return err
			}
			pins, err := o.r.Pins(ctx, o.chat.Id)
			if err != nil {
				return err
			}
			if err = o.warn(); err != nil {
				return err
			}
			return o.printPins(ctx, pins)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteChats(st)}})
}

func searchCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "search",
		Aliases:   []string{"find"},
		Usage:     loc.Get("Search the messages of the chats, the latest first"),
		ArgsUsage: loc.Get("<words...>"),
		Description: loc.Get(
			"Finds the messages holding words that start with each word given, case and accents ignored, in the public channels, and the closed channels and topics I am in. Private chats are never searched.",
		),
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: flagChat, Aliases: []string{"c"}, Usage: loc.Get("only in this `chat`")},
			&cli.StringFlag{
				Name:  flagFrom,
				Usage: loc.Get("only the messages of this `member`: me, an email or a name"),
			},
		}, app.ListFlags(loc)...),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runSearch(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{
		flagChat: refs.CompleteChats(st), flagFrom: refs.CompleteMembers(st),
	}})
}

func runSearch(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	opts, err := app.ListOptionsOf(loc, cmd)
	if err != nil {
		return err
	}
	args, err := st.Args(ctx, cmd, app.Field{Title: loc.Get("Words"), Required: true})
	if err != nil {
		return err
	}
	words := strings.TrimSpace(strings.Join(args, " "))
	if words == "" {
		return usage(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	params := api.ChatsSearchGetParams{Q: words}
	if ref := cmd.String(flagChat); ref != "" {
		c, errChat := o.r.Chat(ctx, ref)
		if errChat != nil {
			return errChat
		}
		if c.Visibility == api.ChatsChatOutputVisibilityPrivate {
			return loc.Errorf("the messages of this chat are end-to-end encrypted: they can't be searched")
		}
		params.Chat = &c.Id
	}
	if ref := cmd.String(flagFrom); ref != "" {
		m, errMember := o.r.Member(ctx, ref)
		if errMember != nil {
			return errMember
		}
		params.Author = &m.ID
	}
	found, err := o.r.FoundMessages(ctx, opts.Options, params)
	if err != nil {
		return err
	}
	return o.printFound(ctx, found)
}

// printPins prints the pinned messages, with who pinned them.
func (o *opened) printPins(ctx context.Context, pins []api.ChatsPinOutput) error {
	loc := o.st.Locale
	list := make([]api.ChatsMessageOutput, len(pins))
	people := make([]uuid.UUID, 0, len(pins))
	for i, p := range pins {
		m, err := refs.AsMessage(p.Message)
		if err != nil {
			return err
		}
		m.Pinned = nil // Said with who pinned it.
		list[i] = *m
		if p.PinnedBy != nil {
			people = append(people, *p.PinnedBy)
		}
	}
	o.know(ctx, list, people...)
	if o.reading() {
		if len(list) == 0 {
			return o.st.Printer.Markdown(ctx, pins, loc.Get("No message."))
		}
		return o.read(ctx, list, func(i int) string {
			if pins[i].PinnedBy == nil {
				return loc.Get("pinned")
			}
			return loc.Get("pinned by %s", conversation.Escape(o.text.Person(*pins[i].PinnedBy)))
		})
	}
	w := o.rows()
	for i := range list {
		if err := o.row(w, pins[i], &list[i]); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

// printFound prints the messages found, with their chat.
func (o *opened) printFound(ctx context.Context, found []api.ChatsSearchResultOutput) error {
	loc := o.st.Locale
	list := make([]api.ChatsMessageOutput, len(found))
	chats := make([]string, len(found))
	for i, f := range found {
		m, err := refs.AsMessage(f)
		if err != nil {
			return err
		}
		list[i], chats[i] = *m, deref(f.ChatName)
		if f.ChatKind == api.ChatsSearchResultOutputChatKindChannel {
			chats[i] = "#" + chats[i]
		}
	}
	o.know(ctx, list)
	if o.reading() {
		if len(list) == 0 {
			return o.st.Printer.Markdown(ctx, found, loc.Get("No message found."))
		}
		return o.read(ctx, list, func(i int) string { return conversation.Escape(chats[i]) })
	}
	w := o.st.Printer.List(loc.Get("ID"), loc.Get("NUMBER"), loc.Get("CHAT"), loc.Get("DATE"),
		loc.Get("AUTHOR"), loc.Get("MESSAGE"))
	for i := range list {
		m := &list[i]
		if err := w.Add(found[i], m.Id.String(), number(m.Seq), chats[i], conversation.Moment(loc, m.CreatedAt),
			o.text.Author(m), o.text.Line(m, wholeLine)); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}
