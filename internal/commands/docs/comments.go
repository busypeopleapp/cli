package docs

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/richtext"
)

// flagBlock is --block of bp d comments add.
const flagBlock = "block"

// placedComment is a comment found in the threads of a page: its thread,
// and its place (1.2: the second comment of the first thread).
type placedComment struct {
	thread  *api.DocumentsThreadOutput
	comment *api.DocumentsCommentOutput
	place   string
}

func commentsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "comments",
		Aliases: []string{"cm"},
		Usage:   loc.Get("Read and write the comments of a page"),
		Description: loc.Get(
			"Comments come in threads, on the page or on one of its blocks. A comment is named by its place, as bp d comments ls shows it (1.2: the second comment of the first thread), or by its id; a thread by its number (1), or by any of its comments.",
		),
		Commands: []*cli.Command{
			commentsListCommand(st),
			commentAddCommand(st),
			commentReplyCommand(st),
			threadCommand(st, true),
			threadCommand(st, false),
			commentEditCommand(st),
			commentDeleteCommand(st),
			reactCommand(st, true),
			reactCommand(st, false),
		},
	}
}

func commentsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbList,
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the comment threads of a page, oldest first"),
		ArgsUsage: loc.Get("<page>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
					threads, err := o.threads(ctx, st, page.Id)
					if err != nil {
						return err
					}
					if len(threads) == 0 {
						return st.Printer.Markdown(ctx, threads, loc.Get("No comment on %s.", page.Name))
					}
					return st.Printer.Markdown(ctx, threads, o.threadsMarkdown(ctx, st, threads))
				})
		},
	}, pageArgs(st))
}

func commentAddCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "add",
		Usage:     loc.Get("Comment on a page, in a new thread"),
		ArgsUsage: loc.Get("<page>"),
		Description: loc.Get(
			"The comment is Markdown, without headings or tables, from --body, --body-file or the editor; without them, the editor opens in interactive mode. --block opens the thread on one block of the page, the whole page otherwise.",
		),
		Flags: append([]cli.Flag{&cli.StringFlag{
			Name:  flagBlock,
			Usage: loc.Get("opens the thread on this `block` of the page, by id: the completion lists them"),
		}}, richtext.Flags(st)...),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
					in := api.DocumentsPostThreadInput{}
					if cmd.IsSet(flagBlock) {
						block, err := uuid.Parse(cmd.String(flagBlock))
						if err != nil {
							return app.UsageError{Err: loc.Errorf(
								"--block: %s is no block id: its completion lists the blocks", cmd.String(flagBlock))}
						}
						in.Block = &block
					}
					text, err := commentText(ctx, st, cmd, "")
					if err != nil {
						return err
					}
					in.Markdown = &text
					res, err := o.r.Client().DocumentsDocumentIdThreadsPostWithResponse(ctx, page.Id,
						&api.DocumentsDocumentIdThreadsPostParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
					if err != nil {
						return st.APIError(o.ws, err)
					}
					return st.Printer.Message(res.JSON201, loc.Get("comment added to %s", page.Name))
				})
		},
	}, complete.Spec{Args: []complete.Func{refs.CompletePages(st)}, Flags: map[string]complete.Func{
		flagBlock: completeBlocks(st),
	}})
}

func commentReplyCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return commentAction(st, &cli.Command{
		Name:  "reply",
		Usage: loc.Get("Reply in the thread of a comment"),
		Description: loc.Get(
			"The reply is Markdown, without headings or tables, from --body, --body-file or the editor; without them, the editor opens in interactive mode.",
		),
		Flags: richtext.Flags(st),
	}, func(ctx context.Context, cmd *cli.Command, o *opened, page *api.DocumentsDocumentDetailsOutput,
		c placedComment,
	) error {
		text, err := commentText(ctx, st, cmd, "")
		if err != nil {
			return err
		}
		res, err := o.r.Client().DocumentsDocumentIdThreadsThreadIdCommentsPostWithResponse(ctx, page.Id, c.thread.Id,
			&api.DocumentsDocumentIdThreadsThreadIdCommentsPostParams{XBusypeopleWorkspace: o.r.Workspace()},
			api.DocumentsPostCommentInput{Markdown: &text})
		if err != nil {
			return st.APIError(o.ws, err)
		}
		place := fmt.Sprintf("%s.%d", threadPlace(c.place), len(c.thread.Comments)+1)
		return st.Printer.Message(res.JSON201, loc.Get("comment %s added to %s", place, page.Name))
	})
}

// threadCommand is bp d comments resolve, or reopen when resolve is
// false.
func threadCommand(st *app.State, resolve bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{Name: "resolve", Usage: loc.Get("Resolve a thread of comments")}
	if !resolve {
		cmd.Name, cmd.Usage = "reopen", loc.Get("Reopen a resolved thread of comments")
	}
	cmd = commentAction(st, cmd, func(ctx context.Context, _ *cli.Command, o *opened,
		page *api.DocumentsDocumentDetailsOutput, c placedComment,
	) error {
		ws := o.r.Workspace()
		thread := threadPlace(c.place)
		if resolve {
			res, err := o.r.Client().
				DocumentsDocumentIdThreadsThreadIdResolvePostWithResponse(ctx, page.Id, c.thread.Id,
					&api.DocumentsDocumentIdThreadsThreadIdResolvePostParams{XBusypeopleWorkspace: ws})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("thread %s of %s resolved", thread, page.Name))
		}
		res, err := o.r.Client().DocumentsDocumentIdThreadsThreadIdReopenPostWithResponse(ctx, page.Id, c.thread.Id,
			&api.DocumentsDocumentIdThreadsThreadIdReopenPostParams{XBusypeopleWorkspace: ws})
		if err != nil {
			return st.APIError(o.ws, err)
		}
		return st.Printer.Message(res.JSON200, loc.Get("thread %s of %s reopened", thread, page.Name))
	})
	cmd.ArgsUsage = loc.Get("<page> <thread>")
	return cmd
}

func commentEditCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return commentAction(st, &cli.Command{
		Name:  verbEdit,
		Usage: loc.Get("Change a comment of yours"),
		Description: loc.Get(
			"The new text comes from --body, --body-file or the editor, opened on the comment; without them, the editor opens in interactive mode.",
		),
		Flags: richtext.Flags(st),
	}, func(ctx context.Context, cmd *cli.Command, o *opened, page *api.DocumentsDocumentDetailsOutput,
		c placedComment,
	) error {
		current := commentMarkdown(c.comment)
		text, err := commentText(ctx, st, cmd, current)
		if err != nil {
			return err
		}
		if strings.TrimSpace(text) == strings.TrimSpace(current) {
			return st.Printer.Message(c.comment, loc.Get("comment %s unchanged", c.place))
		}
		res, err := o.r.Client().DocumentsDocumentIdCommentsCommentIdPatchWithResponse(ctx, page.Id, c.comment.Id,
			&api.DocumentsDocumentIdCommentsCommentIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()},
			api.DocumentsPatchCommentInput{Markdown: &text})
		if err != nil {
			return st.APIError(o.ws, err)
		}
		return st.Printer.Message(res.JSON200, loc.Get("comment %s changed", c.place))
	})
}

func commentDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return commentAction(st, &cli.Command{
		Name:    "delete",
		Aliases: []string{"rm"},
		Usage:   loc.Get("Delete a comment"),
	}, func(ctx context.Context, _ *cli.Command, o *opened, page *api.DocumentsDocumentDetailsOutput,
		c placedComment,
	) error {
		if err := st.Confirm(ctx, loc.Get("Delete the comment %s of %s?", c.place, page.Name)); err != nil {
			return err
		}
		_, err := o.r.Client().DocumentsDocumentIdCommentsCommentIdDeleteWithResponse(ctx, page.Id, c.comment.Id,
			&api.DocumentsDocumentIdCommentsCommentIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
		if err != nil {
			return st.APIError(o.ws, err)
		}
		return st.Printer.Message(c.comment, loc.Get("comment %s deleted", c.place))
	})
}

// reactCommand is bp d comments react, or unreact when add is false.
func reactCommand(st *app.State, add bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{
		Name:  "react",
		Usage: loc.Get("React to a comment with an emoji: one emoji, or :shortcode: of a custom one"),
	}
	if !add {
		cmd.Name, cmd.Usage = "unreact", loc.Get("Take a reaction of yours back")
	}
	cmd = commentAction(st, cmd, func(ctx context.Context, cmd *cli.Command, o *opened,
		page *api.DocumentsDocumentDetailsOutput, c placedComment,
	) error {
		emoji := cmd.Args().Get(2) //nolint:mnd // After the page and the comment.
		if emoji == "" {
			return usage(st, cmd)
		}
		ws := o.r.Workspace()
		if add {
			_, err := o.r.Client().DocumentsDocumentIdCommentsCommentIdReactionsEmojiPutWithResponse(ctx,
				page.Id, c.comment.Id, emoji,
				&api.DocumentsDocumentIdCommentsCommentIdReactionsEmojiPutParams{XBusypeopleWorkspace: ws})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(nil, loc.Get("%s added to the comment %s", emoji, c.place))
		}
		_, err := o.r.Client().DocumentsDocumentIdCommentsCommentIdReactionsEmojiDeleteWithResponse(ctx,
			page.Id, c.comment.Id, emoji,
			&api.DocumentsDocumentIdCommentsCommentIdReactionsEmojiDeleteParams{XBusypeopleWorkspace: ws})
		if err != nil {
			return st.APIError(o.ws, err)
		}
		return st.Printer.Message(nil, loc.Get("%s taken back from the comment %s", emoji, c.place))
	})
	cmd.ArgsUsage = loc.Get("<page> <comment> <emoji>")
	return cmd
}

// commentAction completes cmd, a command about one comment of a page:
// its arguments <page> <comment> (and more), and an action that gets
// them.
func commentAction(
	st *app.State,
	cmd *cli.Command,
	run func(ctx context.Context, cmd *cli.Command, o *opened, page *api.DocumentsDocumentDetailsOutput,
		c placedComment) error,
) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<page> <comment>")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		want := strings.Count(cmd.ArgsUsage, "<")
		return withPage(ctx, st, cmd, want,
			func(o *opened, page *api.DocumentsDocumentDetailsOutput) []app.Field {
				return []app.Field{{Title: st.Locale.Get("Comment"), Required: true,
					Complete: func(ctx context.Context, _ *cli.Command) ([]complete.Value, error) {
						return o.commentValues(ctx, st, page.Id)
					}}}
			},
			func(o *opened, page *api.DocumentsDocumentDetailsOutput, args []string) error {
				threads, err := o.threads(ctx, st, page.Id)
				if err != nil {
					return err
				}
				c, err := findComment(st, threads, args[0])
				if err != nil {
					return err
				}
				return run(ctx, cmd, o, page, c)
			})
	}
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{refs.CompletePages(st), completeComments(st)}})
}

// completeComments completes the places of the comments of the page of
// the first argument.
func completeComments(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		o, err := open(ctx, st)
		if err != nil {
			return nil, err
		}
		page, err := o.r.Page(ctx, cmd.Args().First())
		if err != nil {
			return nil, err
		}
		return o.commentValues(ctx, st, page.Id)
	}
}

// commentValues are the places of the comments of the page id, with the
// start of their text.
func (o *opened) commentValues(ctx context.Context, st *app.State, id uuid.UUID) ([]complete.Value, error) {
	threads, err := o.threads(ctx, st, id)
	if err != nil {
		return nil, err
	}
	var values []complete.Value
	for i, th := range threads {
		for j, c := range th.Comments {
			if c.DeletedAt != nil {
				continue
			}
			values = append(values,
				complete.Value{Value: fmt.Sprintf("%d.%d", i+1, j+1), Description: excerpt(commentMarkdown(&c))})
		}
	}
	return values, nil
}

// commentMarkdown is the text of c: its Markdown.
func commentMarkdown(c *api.DocumentsCommentOutput) string {
	return strings.TrimSpace(deref(c.Markdown))
}

// commentText is the text of a comment: from the rich text flags, else
// the editor in interactive mode, opened on current; empty is refused.
func commentText(ctx context.Context, st *app.State, cmd *cli.Command, current string) (string, error) {
	loc := st.Locale
	text, given, err := richtext.Read(ctx, st, cmd, current)
	if err != nil {
		return "", err
	}
	if !given {
		if _, views := st.Printer.Views(); !views {
			return "", app.UsageError{Err: loc.Errorf("give the text with --body, --body-file or --editor")}
		}
		if text, err = richtext.Edit(ctx, st, current); err != nil {
			return "", err
		}
	}
	if strings.TrimSpace(text) == "" {
		return "", app.UsageError{Err: loc.Errorf("the comment is empty: nothing sent")}
	}
	return text, nil
}

// threads lists the comment threads of the page id, oldest first.
func (o *opened) threads(ctx context.Context, st *app.State, id uuid.UUID) ([]api.DocumentsThreadOutput, error) {
	res, err := o.r.Client().DocumentsDocumentIdThreadsGetWithResponse(ctx, id,
		&api.DocumentsDocumentIdThreadsGetParams{XBusypeopleWorkspace: o.r.Workspace(), Markdown: new(true)})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return res.JSON200.List, nil
}

// findComment finds the comment ref names in threads: its id, its place
// (2.1), or a thread (2, or its id) for its first comment.
func findComment(st *app.State, threads []api.DocumentsThreadOutput, ref string) (placedComment, error) {
	id, errID := uuid.Parse(ref)
	for i := range threads {
		for j := range threads[i].Comments {
			place := fmt.Sprintf("%d.%d", i+1, j+1)
			first := j == 0 && (ref == strconv.Itoa(i+1) || (errID == nil && threads[i].Id == id))
			if first || place == ref || (errID == nil && threads[i].Comments[j].Id == id) {
				return placedComment{thread: &threads[i], comment: &threads[i].Comments[j], place: place}, nil
			}
		}
	}
	return placedComment{}, exitcode.New(exitcode.NotFound, st.Locale.Errorf(
		"no comment %s on this page: see bp d comments ls", ref,
	))
}

// threadPlace is the number of the thread of a comment's place (2 of 2.1).
func threadPlace(place string) string {
	thread, _, _ := strings.Cut(place, ".")
	return thread
}

// threadsMarkdown writes threads in Markdown: what each is on, whether it
// is resolved, then its comments with their place, author, day, text and
// reactions.
func (o *opened) threadsMarkdown(ctx context.Context, st *app.State, threads []api.DocumentsThreadOutput) string {
	var ids []uuid.UUID
	for _, th := range threads {
		for _, c := range th.Comments {
			if c.Author != nil {
				ids = append(ids, *c.Author)
			}
		}
	}
	names, _ := o.r.MemberNames(ctx, nil, ids...)
	var b strings.Builder
	for i, th := range threads {
		if i > 0 {
			b.WriteString("\n---\n\n")
		}
		if about := threadAbout(st, th); about != "" {
			fmt.Fprintf(&b, "*%s*\n\n", about)
		}
		for j, c := range th.Comments {
			writeComment(&b, st, fmt.Sprintf("%d.%d", i+1, j+1), &c, names)
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

// threadAbout says what a thread is on and whether it is resolved; empty
// for an open thread on the page.
func threadAbout(st *app.State, th api.DocumentsThreadOutput) string {
	loc := st.Locale
	var about []string
	if th.Quote != nil && *th.Quote != "" {
		about = append(about, loc.Get("on “%s”", excerpt(*th.Quote)))
	}
	if th.ResolvedAt != nil {
		about = append(about, loc.Get("resolved"))
	}
	if th.Orphaned {
		about = append(about, loc.Get("its text is gone from the page"))
	}
	return strings.Join(about, " · ")
}

// writeComment writes the comment c at place: its author, day, text and
// reactions.
func writeComment(b *strings.Builder, st *app.State, place string, c *api.DocumentsCommentOutput,
	names map[uuid.UUID]string,
) {
	loc := st.Locale
	when := day(loc, c.CreatedAt)
	if c.EditedAt != nil {
		when = loc.Get("%s, edited", when)
	}
	who := "-"
	if c.Author != nil {
		who = cmp.Or(names[*c.Author], c.Author.String())
	}
	fmt.Fprintf(b, "**%s** %s · %s\n\n", place, who, when)
	text := commentMarkdown(c)
	if c.DeletedAt != nil {
		text = "*" + loc.Get("deleted") + "*"
	}
	fmt.Fprintf(b, "%s\n\n", text)
	if len(c.Reactions) > 0 {
		reactions := make([]string, len(c.Reactions))
		for k, r := range c.Reactions {
			reactions[k] = fmt.Sprintf("%s %d", r.Emoji, len(r.Users))
		}
		fmt.Fprintf(b, "%s\n\n", strings.Join(reactions, " · "))
	}
}
