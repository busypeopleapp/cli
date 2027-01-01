package refs

import (
	"context"
	"sync"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
)

// Profile is what bp asks of a member besides their name; zero for one
// gone.
type Profile struct {
	// Admin is that they are an admin of the workspace.
	Admin bool
	// Integration is the one a bot is of, zero for people.
	Integration uuid.UUID
	// OnlySends is that a bot only sends messages: nobody writes to it in
	// their direct chat.
	OnlySends bool
}

// profiles are those of the members read, by id. Views read members in
// several commands at once.
type profiles struct {
	mu   sync.Mutex
	list map[uuid.UUID]Profile
}

// Profile reads the profile of a member, once.
func (r *Resolver) Profile(ctx context.Context, id uuid.UUID) (Profile, error) {
	if p, known := r.Known(id); known {
		return p, nil
	}
	if _, err := r.MemberNames(ctx, nil, id); err != nil {
		return Profile{}, err
	}
	p, _ := r.Known(id)
	return p, nil
}

// Known is the profile of a member as last read with their name; false when
// it wasn't.
func (r *Resolver) Known(id uuid.UUID) (Profile, bool) {
	r.profiles.mu.Lock()
	defer r.profiles.mu.Unlock()
	p, known := r.profiles.list[id]
	return p, known
}

// Bot tells whether a member is a bot, as last read with their name.
func (r *Resolver) Bot(id uuid.UUID) bool {
	p, _ := r.Known(id)
	return p.Integration != uuid.Nil
}

// Administers tells whether the user is an admin of the workspace.
func (r *Resolver) Administers(ctx context.Context) (bool, error) {
	m, err := r.me(ctx)
	if err != nil {
		return false, err
	}
	p, err := r.Profile(ctx, m.ID)
	return p.Admin, err
}

// keep keeps the profiles of the members read.
func (p *profiles) keep(members []api.WorkspacesWorkspaceMemberOutput) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range members {
		m := &members[i]
		profile := Profile{Admin: m.IsAdmin}
		if m.Bot != nil {
			profile.Integration, profile.OnlySends = m.Bot.Integration, m.Bot.DirectChatsReadOnly
		}
		p.list[m.UserId] = profile
	}
}
