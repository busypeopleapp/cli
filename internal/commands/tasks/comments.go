package tasks

import (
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
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/richtext"
)

// flagReplyTo is --reply-to of bp t comment.
const flagReplyTo = "reply-to"

// placed is a comment found in the threads of a task: its thread, and
// its place (1.2: the second comment of the first thread).
type placed struct {
	thread  *api.ProjectsTaskThreadOutput
	comment *api.DocumentsCommentOutput
	place   string
}

func commentsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "comments",
		Aliases: []string{"c"},
		Usage:   loc.Get("Read and change the comments of a task"),
		Description: loc.Get(
			"A comment is named by its place, as bp t comments ls shows it (1.2: the second comment of the first thread), or by its id. bp t comment writes one.",
		),
		Commands: []*cli.Command{
			commentsListCommand(st),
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
		Usage:     loc.Get("List the comment threads of a task, oldest first"),
		ArgsUsage: loc.Get("<task>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 1 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			t, err := o.task(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			threads, err := o.threads(ctx, st, t)
			if err != nil {
				return err
			}
			if len(threads) == 0 {
				return st.Printer.Markdown(ctx, threads, loc.Get("No comment on %s.", number(t.Number)))
			}
			return o.printMarkdown(ctx, st, threads, o.commentsText(ctx, st, t, threads))
		},
	}, taskCompletion(st))
}

func commentCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "comment",
		Aliases:   []string{"cm"},
		Usage:     loc.Get("Comment on a task, or reply in a thread"),
		ArgsUsage: loc.Get("<task>"),
		Description: loc.Get(
			"The comment is Markdown, without headings or tables, from --body, --body-file or the editor; without them, the editor opens in interactive mode. --reply-to answers in the thread of a comment.",
		),
		Flags: append([]cli.Flag{&cli.StringFlag{
			Name: flagReplyTo, Aliases: []string{"r"},
			Usage: loc.Get("replies in the thread of this `comment`: its place (1, 1.2) or id"),
		}}, richtext.Flags(st)...),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return runComment(ctx, st, cmd)
		},
	}, taskCompletion(st))
}

// runComment is the action of bp t comment.
func runComment(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 1 {
		return usage(st, cmd)
	}
	text, err := commentText(ctx, st, cmd, "")
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	t, err := o.task(ctx, cmd.Args().First())
	if err != nil {
		return err
	}
	body, err := jsonBody(map[string]string{keyMarkdown: text})
	if err != nil {
		return err
	}
	ws := o.r.Workspace()
	if !cmd.IsSet(flagReplyTo) {
		res, errPost := o.client().ProjectsIdTasksTaskIdThreadsPostWithBodyWithResponse(ctx, t.Project, t.Id,
			&api.ProjectsIdTasksTaskIdThreadsPostParams{XBusypeopleWorkspace: ws}, contentJSON, body)
		if errPost != nil {
			return st.APIError(o.ws, errPost)
		}
		return st.Printer.Message(res.JSON201, loc.Get("comment added to %s", number(t.Number)))
	}
	threads, err := o.threads(ctx, st, t)
	if err != nil {
		return err
	}
	to, err := findComment(st, threads, cmd.String(flagReplyTo))
	if err != nil {
		return err
	}
	res, err := o.client().ProjectsIdTasksTaskIdThreadsThreadIdCommentsPostWithBodyWithResponse(ctx,
		t.Project, t.Id, to.thread.Id,
		&api.ProjectsIdTasksTaskIdThreadsThreadIdCommentsPostParams{XBusypeopleWorkspace: ws},
		contentJSON, body)
	if err != nil {
		return st.APIError(o.ws, err)
	}
	place := fmt.Sprintf("%s.%d", strings.SplitN(to.place, ".", 2)[0], len(to.thread.Comments)+1)
	return st.Printer.Message(res.JSON201, loc.Get("comment %s added to %s", place, number(t.Number)))
}

func commentEditCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return commentAction(st, &cli.Command{
		Name:  "edit",
		Usage: loc.Get("Change a comment of yours"),
		Description: loc.Get(
			"The new text comes from --body, --body-file or the editor, opened on the comment; without them, the editor opens in interactive mode.",
		),
		Flags: richtext.Flags(st),
	}, func(ctx context.Context, cmd *cli.Command, o *opened, t *api.ProjectsTaskOutput, c placed) error {
		current := commentMarkdown(c.comment)
		text, err := commentText(ctx, st, cmd, current)
		if err != nil {
			return err
		}
		if strings.TrimSpace(text) == strings.TrimSpace(current) {
			return st.Printer.Message(c.comment, loc.Get("comment %s unchanged", c.place))
		}
		body, err := jsonBody(map[string]string{keyMarkdown: text})
		if err != nil {
			return err
		}
		res, err := o.client().ProjectsIdTasksTaskIdCommentsCommentIdPatchWithBodyWithResponse(ctx,
			t.Project, t.Id, c.comment.Id,
			&api.ProjectsIdTasksTaskIdCommentsCommentIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()},
			contentJSON, body)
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
	}, func(ctx context.Context, _ *cli.Command, o *opened, t *api.ProjectsTaskOutput, c placed) error {
		if err := st.Confirm(ctx, loc.Get("Delete the comment %s of %s?", c.place, number(t.Number))); err != nil {
			return err
		}
		_, err := o.client().ProjectsIdTasksTaskIdCommentsCommentIdDeleteWithResponse(ctx,
			t.Project, t.Id, c.comment.Id,
			&api.ProjectsIdTasksTaskIdCommentsCommentIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
		if err != nil {
			return st.APIError(o.ws, err)
		}
		return st.Printer.Message(c.comment, loc.Get("comment %s deleted", c.place))
	})
}

// reactCommand is bp t comments react, or unreact when add is false.
func reactCommand(st *app.State, add bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{
		Name:  "react",
		Usage: loc.Get("React to a comment with an emoji: one emoji, or :shortcode: of a custom one"),
	}
	if !add {
		cmd.Name, cmd.Usage = "unreact", loc.Get("Take a reaction of yours back")
	}
	cmd = commentAction(st, cmd,
		func(ctx context.Context, cmd *cli.Command, o *opened, t *api.ProjectsTaskOutput, c placed) error {
			emoji := cmd.Args().Get(2)
			ws := o.r.Workspace()
			if add {
				_, err := o.client().ProjectsIdTasksTaskIdCommentsCommentIdReactionsEmojiPutWithResponse(ctx,
					t.Project, t.Id, c.comment.Id, emoji,
					&api.ProjectsIdTasksTaskIdCommentsCommentIdReactionsEmojiPutParams{XBusypeopleWorkspace: ws})
				if err != nil {
					return st.APIError(o.ws, err)
				}
				return st.Printer.Message(nil, loc.Get("%s added to the comment %s", emoji, c.place))
			}
			_, err := o.client().ProjectsIdTasksTaskIdCommentsCommentIdReactionsEmojiDeleteWithResponse(ctx,
				t.Project, t.Id, c.comment.Id, emoji,
				&api.ProjectsIdTasksTaskIdCommentsCommentIdReactionsEmojiDeleteParams{XBusypeopleWorkspace: ws})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(nil, loc.Get("%s taken back from the comment %s", emoji, c.place))
		})
	cmd.ArgsUsage = loc.Get("<task> <comment> <emoji>")
	return cmd
}

// commentAction completes cmd, a command about one comment of a task:
// its arguments <task> <comment> (and more), and an action that gets
// them.
func commentAction(
	st *app.State,
	cmd *cli.Command,
	run func(ctx context.Context, cmd *cli.Command, o *opened, t *api.ProjectsTaskOutput, c placed) error,
) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<task> <comment>")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		want := strings.Count(cmd.ArgsUsage, "<")
		if cmd.Args().Len() != want {
			return usage(st, cmd)
		}
		o, err := open(ctx, st)
		if err != nil {
			return err
		}
		t, err := o.task(ctx, cmd.Args().First())
		if err != nil {
			return err
		}
		threads, err := o.threads(ctx, st, t)
		if err != nil {
			return err
		}
		c, err := findComment(st, threads, cmd.Args().Get(1))
		if err != nil {
			return err
		}
		return run(ctx, cmd, o, t, c)
	}
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{refs.CompleteTasks(st), completeComments(st)}})
}

// completeComments completes the places of the comments of the task of
// the first argument.
func completeComments(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		o, err := open(ctx, st)
		if err != nil {
			return nil, err
		}
		t, err := o.task(ctx, cmd.Args().First())
		if err != nil {
			return nil, err
		}
		threads, err := o.threads(ctx, st, t)
		if err != nil {
			return nil, err
		}
		var values []complete.Value
		for i, th := range threads {
			for j, c := range th.Comments {
				if c.DeletedAt != nil {
					continue
				}
				text, _, _ := strings.Cut(commentMarkdown(&c), "\n")
				values = append(values, complete.Value{Value: fmt.Sprintf("%d.%d", i+1, j+1), Description: text})
			}
		}
		return values, nil
	}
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

// threads lists the comment threads of t, oldest first.
func (o *opened) threads(
	ctx context.Context,
	st *app.State,
	t *api.ProjectsTaskOutput,
) ([]api.ProjectsTaskThreadOutput, error) {
	res, err := o.client().ProjectsIdTasksTaskIdThreadsGetWithResponse(ctx, t.Project, t.Id,
		&api.ProjectsIdTasksTaskIdThreadsGetParams{XBusypeopleWorkspace: o.r.Workspace(), Markdown: new(true)})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return res.JSON200.List, nil
}

// findComment finds the comment ref names in threads: its id, or its
// place (2.1; 2 is the first comment of the second thread).
func findComment(st *app.State, threads []api.ProjectsTaskThreadOutput, ref string) (placed, error) {
	id, errID := uuid.Parse(ref)
	for i := range threads {
		for j := range threads[i].Comments {
			place := fmt.Sprintf("%d.%d", i+1, j+1)
			if (errID == nil && threads[i].Comments[j].Id == id) || place == ref ||
				(j == 0 && ref == strconv.Itoa(i+1)) {
				return placed{thread: &threads[i], comment: &threads[i].Comments[j], place: place}, nil
			}
		}
	}
	return placed{}, exitcode.New(exitcode.NotFound, st.Locale.Errorf(
		"no comment %s on this task: see bp t comments ls", ref,
	))
}

// commentsText writes threads in Markdown: each comment with its place,
// author, day, text and reactions.
func (o *opened) commentsText(
	ctx context.Context,
	st *app.State,
	t *api.ProjectsTaskOutput,
	threads []api.ProjectsTaskThreadOutput,
) string {
	loc := st.Locale
	var b strings.Builder
	for i, th := range threads {
		if i > 0 {
			b.WriteString("\n---\n\n")
		}
		if th.StatusChange != nil {
			fmt.Fprintf(&b, "*%s*\n\n", o.statusChange(ctx, st, t, th))
		}
		for j, c := range th.Comments {
			when := i18n.Moment(loc, c.CreatedAt.Local())
			if c.EditedAt != nil {
				when = loc.Get("%s, edited", when)
			}
			fmt.Fprintf(&b, "**%d.%d** %s · %s\n\n", i+1, j+1, o.personName(ctx, t.Project, c.Author), when)
			text := commentMarkdown(&c)
			if c.DeletedAt != nil {
				text = "*" + loc.Get("deleted") + "*"
			}
			fmt.Fprintf(&b, "%s\n\n", text)
			if len(c.Reactions) > 0 {
				reactions := make([]string, len(c.Reactions))
				for k, r := range c.Reactions {
					reactions[k] = fmt.Sprintf("%s %d", r.Emoji, len(r.Users))
				}
				fmt.Fprintf(&b, "%s\n\n", strings.Join(reactions, " · "))
			}
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

// statusChange says what change a thread was opened on.
func (o *opened) statusChange(
	ctx context.Context,
	st *app.State,
	t *api.ProjectsTaskOutput,
	th api.ProjectsTaskThreadOutput,
) string {
	loc := st.Locale
	switch th.StatusChange.Kind {
	case api.Complete:
		return loc.Get("On its completion")
	case api.Close:
		return loc.Get("On its closing")
	case api.Reopen:
		return loc.Get("On its reopening")
	case api.Archive:
		return loc.Get("On its archiving")
	case api.Unarchive:
		return loc.Get("On its unarchiving")
	case api.Status:
	}
	return loc.Get("On its move to %s", o.statusName(ctx, st, t.Project, th.StatusChange.Status))
}
