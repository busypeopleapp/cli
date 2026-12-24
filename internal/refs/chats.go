package refs

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/paging"
)

// Chat returns the chat ref names:
//   - its id;
//   - #name or ch:name: a channel (# starts a comment in shells: quote it,
//     or use ch:);
//   - @ and a member, me, or an email: the direct chat with that member;
//   - a task number: the topic of that task, when the user has it;
//   - otherwise the name of a channel, a group or a topic, case ignored.
//
// Names are those of the user's chats, hidden and archived ones too, then
// of the public channels.
func (r *Resolver) Chat(ctx context.Context, ref string) (*api.ChatsChatOutput, error) {
	loc := r.st.Locale
	missing := loc.Errorf("no chat %s in %s: see bp chats ls and bp chats directory", ref, r.ws.Host)
	if id, err := uuid.Parse(ref); err == nil {
		return r.chatByID(ctx, id, missing)
	}
	if ref == Me || strings.Contains(ref, "@") {
		return r.directWith(ctx, strings.TrimPrefix(ref, PrefixPerson))
	}
	chats, err := r.Chats(ctx, api.ChatsGetParams{WithHidden: new(true), WithArchived: new(true)})
	if err != nil {
		return nil, err
	}
	if n, ok := TaskNumber(ref); ok {
		for i, c := range chats {
			if c.SubjectNumber != nil && *c.SubjectNumber == n {
				return &chats[i], nil
			}
		}
	}
	name, channel := channelName(ref)
	if channel {
		chats = slices.DeleteFunc(chats, func(c api.ChatsChatOutput) bool {
			return c.Kind != api.ChatsChatOutputKindChannel
		})
	}
	c, err := Pick(loc, name, chats,
		func(c api.ChatsChatOutput) (uuid.UUID, []string) { return c.Id, []string{deref(c.Name)} }, missing)
	if !notFound(err) {
		return c, err
	}
	public, err := r.Directory(ctx, paging.Options{All: true}, api.ChatsDirectoryGetParams{Name: &name})
	if err != nil {
		return nil, err
	}
	entry, err := Pick(loc, name, public,
		func(c api.ChatsDirectoryEntryOutput) (uuid.UUID, []string) { return c.Id, []string{deref(c.Name)} }, missing)
	if err != nil {
		return nil, err
	}
	return r.chatByID(ctx, entry.Id, missing)
}

// Chats lists the user's chats params picks, the most recently active
// first.
func (r *Resolver) Chats(ctx context.Context, params api.ChatsGetParams) ([]api.ChatsChatOutput, error) {
	params.XBusypeopleWorkspace = r.id
	res, err := r.c.ChatsGetWithResponse(ctx, &params)
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	if res.JSON200 == nil {
		return nil, nil
	}
	return res.JSON200.List, nil
}

// Unread tells what the user has not read in each of their chats, by id.
func (r *Resolver) Unread(ctx context.Context) (map[uuid.UUID]api.ChatsSyncEntryOutput, error) {
	res, err := r.c.ChatsSyncGetWithResponse(ctx, &api.ChatsSyncGetParams{XBusypeopleWorkspace: r.id})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	reads := map[uuid.UUID]api.ChatsSyncEntryOutput{}
	if res.JSON200 != nil {
		for _, e := range res.JSON200.List {
			reads[e.Chat] = e
		}
	}
	return reads, nil
}

// Directory lists the public channels params picks.
func (r *Resolver) Directory(
	ctx context.Context,
	opts paging.Options,
	params api.ChatsDirectoryGetParams,
) ([]api.ChatsDirectoryEntryOutput, error) {
	params.XBusypeopleWorkspace = r.id
	return collect(
		ctx,
		opts,
		func(ctx context.Context, rng string) (paging.Page[api.ChatsDirectoryEntryOutput], error) {
			params.Range = &rng
			res, err := r.c.ChatsDirectoryGetWithResponse(ctx, &params)
			if err != nil {
				return paging.Page[api.ChatsDirectoryEntryOutput]{}, r.st.APIError(r.ws, err)
			}
			return paging.Page[api.ChatsDirectoryEntryOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
	)
}

// ChatNames names chats, by id: #general, the person of a direct chat, the
// name of a group or topic. A failure to read the people leaves their
// direct chats without their name.
func (r *Resolver) ChatNames(ctx context.Context, chats ...api.ChatsChatOutput) map[uuid.UUID]string {
	loc := r.st.Locale
	var peers []uuid.UUID
	for _, c := range chats {
		if c.Peer != nil {
			peers = append(peers, *c.Peer)
		}
	}
	people, _ := r.MemberNames(ctx, nil, peers...)
	names := make(map[uuid.UUID]string, len(chats))
	for _, c := range chats {
		name := deref(c.Name)
		switch {
		case c.Kind == api.ChatsChatOutputKindDirect:
			name = loc.Get("a direct chat")
			if c.Peer != nil && people[*c.Peer] != "" {
				name = people[*c.Peer]
			}
		case c.Kind == api.ChatsChatOutputKindChannel:
			name = "#" + name
		case name != "":
		case c.SubjectNumber != nil:
			name = "#" + strconv.FormatInt(*c.SubjectNumber, 10)
		default:
			name = loc.GetN("a group of %d member", "a group of %d members", int(c.MembersCount), c.MembersCount)
		}
		names[c.Id] = name
	}
	return names
}

// CompleteChats completes the user's chats: the names of channels, groups
// and topics, or their ids when a name has spaces, and the ids of direct
// chats, described by who they are with.
func CompleteChats(st *app.State) complete.Func {
	return Cached(st, func(*cli.Command) string { return "chats" },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			chats, err := r.Chats(ctx, api.ChatsGetParams{})
			if err != nil {
				return nil, err
			}
			names := r.ChatNames(ctx, chats...)
			values := make([]complete.Value, len(chats))
			for i, c := range chats {
				values[i] = complete.Value{Value: c.Id.String(), Description: names[c.Id]}
				if name := deref(c.Name); name != "" {
					values[i] = Named(c.Id, name, names[c.Id])
				}
			}
			return values, nil
		})
}

// CompletePublicChannels completes the public channels the user is not in.
func CompletePublicChannels(st *app.State) complete.Func {
	return Cached(st, func(*cli.Command) string { return "public channels" },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			list, err := r.Directory(ctx, paging.Options{Limit: MaxValues}, api.ChatsDirectoryGetParams{})
			if err != nil {
				return nil, err
			}
			var values []complete.Value
			for _, c := range list {
				if !c.IsMember {
					values = append(values, Named(c.Id, deref(c.Name), deref(c.Description)))
				}
			}
			return values, nil
		})
}

// chatByID is the chat id, or missing.
func (r *Resolver) chatByID(ctx context.Context, id uuid.UUID, missing error) (*api.ChatsChatOutput, error) {
	res, err := r.c.ChatsIdGetWithResponse(ctx, id, &api.ChatsIdGetParams{XBusypeopleWorkspace: r.id})
	return found(r, err, jsonOf(res, func() *api.ChatsChatOutput { return res.JSON200 }), missing)
}

// directWith is the user's direct chat with the member ref names.
func (r *Resolver) directWith(ctx context.Context, ref string) (*api.ChatsChatOutput, error) {
	m, err := r.Member(ctx, ref)
	if err != nil {
		return nil, err
	}
	chats, err := r.Chats(ctx, api.ChatsGetParams{
		Kind: new(api.ChatsGetParamsKindDirect), WithHidden: new(true), WithArchived: new(true),
	})
	if err != nil {
		return nil, err
	}
	for i, c := range chats {
		if c.Peer != nil && *c.Peer == m.ID {
			return &chats[i], nil
		}
	}
	return nil, exitcode.New(exitcode.NotFound, r.st.Locale.Errorf("you have no direct chat with %s yet", ref))
}

// channelName is ref without the # or ch: of a channel, and whether it had
// one.
func channelName(ref string) (string, bool) {
	for _, prefix := range []string{"#", PrefixChannel} {
		if name, ok := strings.CutPrefix(ref, prefix); ok {
			return name, true
		}
	}
	return ref, false
}
