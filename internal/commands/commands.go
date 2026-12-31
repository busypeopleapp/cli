// Package commands lists bp's top-level commands, one package each under
// internal/commands. cmd/bp hands them to app.Run; they import internal/app
// for its State, which is why internal/app can't list them itself.
package commands

import (
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/admin"
	"busypeople.tech/cli/internal/commands/alias"
	"busypeople.tech/cli/internal/commands/api"
	"busypeople.tech/cli/internal/commands/auth"
	"busypeople.tech/cli/internal/commands/calendar"
	"busypeople.tech/cli/internal/commands/calls"
	"busypeople.tech/cli/internal/commands/chat"
	"busypeople.tech/cli/internal/commands/chats"
	"busypeople.tech/cli/internal/commands/config"
	"busypeople.tech/cli/internal/commands/docs"
	"busypeople.tech/cli/internal/commands/doctor"
	"busypeople.tech/cli/internal/commands/e2ee"
	"busypeople.tech/cli/internal/commands/events"
	"busypeople.tech/cli/internal/commands/files"
	"busypeople.tech/cli/internal/commands/forms"
	"busypeople.tech/cli/internal/commands/groups"
	"busypeople.tech/cli/internal/commands/guests"
	"busypeople.tech/cli/internal/commands/home"
	"busypeople.tech/cli/internal/commands/integrations"
	"busypeople.tech/cli/internal/commands/licences"
	"busypeople.tech/cli/internal/commands/me"
	"busypeople.tech/cli/internal/commands/members"
	"busypeople.tech/cli/internal/commands/messages"
	"busypeople.tech/cli/internal/commands/notifications"
	"busypeople.tech/cli/internal/commands/open"
	"busypeople.tech/cli/internal/commands/planning"
	"busypeople.tech/cli/internal/commands/poll"
	"busypeople.tech/cli/internal/commands/presence"
	"busypeople.tech/cli/internal/commands/projectgroups"
	"busypeople.tech/cli/internal/commands/projects"
	"busypeople.tech/cli/internal/commands/reminders"
	"busypeople.tech/cli/internal/commands/search"
	"busypeople.tech/cli/internal/commands/skill"
	"busypeople.tech/cli/internal/commands/tasks"
	"busypeople.tech/cli/internal/commands/workspace"
)

// All returns the top-level commands, in the order of bp --help.
func All() []app.CommandFunc {
	return []app.CommandFunc{
		auth.Command,
		home.Command,
		notifications.Command,
		reminders.Command,
		search.Command,
		open.Command,
		docs.Command,
		docs.FoldersCommand,
		files.Command,
		projectgroups.Command,
		projects.Command,
		planning.Milestones,
		planning.Sprints,
		tasks.Command,
		chat.Command,
		chats.Command,
		messages.Command,
		poll.Command,
		forms.Command,
		calls.Command,
		presence.Command,
		calendar.Command,
		events.Command,
		me.Command,
		e2ee.Command,
		workspace.Command,
		members.Command,
		groups.Command,
		guests.Command,
		integrations.Command,
		admin.Command,
		config.Command,
		alias.Command,
		api.Command,
		doctor.Command,
		skill.Command,
		licences.Command,
	}
}
