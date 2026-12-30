package notifications

import (
	"cmp"
	"strings"

	"busypeople.tech/server/pkg/api"

	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/i18n"
)

// kindBotNotJoined tells who invited a bot to a call that it didn't join.
const kindBotNotJoined = "call.bot_not_joined"

// sentence says what n tells, with who did it: one sentence per kind the
// web app shows, the kind itself for others. Subjects (pages, tasks,
// events) are not named: reading them takes a call each.
func sentence(loc i18n.Locale, n api.NotificationsNotificationOutput, who string) string {
	if s, ok := documentSentence(loc, n, who); ok {
		return s
	}
	if s, ok := calendarSentence(loc, n, who); ok {
		return s
	}
	return otherSentence(loc, n, who)
}

func documentSentence(loc i18n.Locale, n api.NotificationsNotificationOutput, who string) (string, bool) {
	switch n.Kind {
	case "document.mention":
		return loc.Get("%s mentioned you in a page", who), true
	case "document.updated":
		return loc.Get("%s updated a page", who), true
	case "document.comment":
		return loc.Get("%s commented in a page", who), true
	case "document.approval":
		if decision, _ := dataString(n.Data, "decision"); decision == "changes_requested" {
			return loc.Get("%s asked for changes to a page", who), true
		}
		return loc.Get("%s approved a page", who), true
	case "document.review_due":
		return loc.Get("A page is due for review"), true
	case "document.reminder":
		return loc.Get("Reminder about a date"), true
	case "task.comment":
		return taskCommentSentence(loc, n, who), true
	case "task.assigned":
		if tasks := dataIDs(n.Data, "tasks"); len(tasks) > 1 {
			return loc.GetN("%s assigned you %d task", "%s assigned you %d tasks", len(tasks), who, len(tasks)), true
		}
		return loc.Get("%s assigned you a task", who), true
	case "chat.reminder", "reminder":
		if note, ok := dataString(n.Data, "note"); ok {
			return loc.Get("Reminder: %s", conversation.Clean(note)), true
		}
		return loc.Get("Reminder about a message"), true
	}
	return "", false
}

func taskCommentSentence(loc i18n.Locale, n api.NotificationsNotificationOutput, who string) string {
	switch reason, _ := dataString(n.Data, "reason"); reason {
	case "mention":
		return loc.Get("%s mentioned you in a comment on a task", who)
	case "assignee":
		return loc.Get("%s commented on a task assigned to you", who)
	case "creator":
		return loc.Get("%s commented on a task you created", who)
	case "participant":
		return loc.Get("%s replied in a thread you follow on a task", who)
	}
	return loc.Get("%s commented on a task", who)
}

func calendarSentence(loc i18n.Locale, n api.NotificationsNotificationOutput, who string) (string, bool) {
	switch n.Kind {
	case "calendar.invitation":
		return loc.Get("%s invited you to an event", who), true
	case "calendar.answer":
		switch answer, _ := dataString(n.Data, "answer"); answer {
		case "accepted":
			return loc.Get("%s accepted an event", who), true
		case "declined":
			return loc.Get("%s declined an event", who), true
		}
		return loc.Get("%s answered maybe to an event", who), true
	case "calendar.guest_waiting":
		if email, ok := dataString(n.Data, "external", "email"); ok {
			return loc.Get("%s is waiting in a call", email), true
		}
		return loc.Get("A guest is waiting in a call"), true
	}
	return "", false
}

func otherSentence(loc i18n.Locale, n api.NotificationsNotificationOutput, who string) string {
	name, _ := dataString(n.Data, "name")
	switch n.Kind {
	case kindBotNotJoined:
		return botSentence(loc, n, name)
	case "member.picture_set":
		return loc.Get("%s changed your profile picture", who)
	case "member.picture_removed":
		return loc.Get("%s removed your profile picture", who)
	case "emoji.deleted":
		shortcode, _ := dataString(n.Data, "shortcode")
		return loc.Get("%s deleted your emoji :%s:", who, shortcode)
	case "workspace.export_ready":
		return loc.Get("Your data export is ready")
	case "workspace.export_failed":
		return loc.Get("Your data export failed")
	case "integration.update_pending":
		return loc.Get("%s asks for more access: approve its update", name)
	case "integration.manifest_warning":
		return loc.Get("The manifest of %s can't be read", name)
	case "integration.terms_changed":
		return loc.Get("%s changed its terms, privacy policy, license or publisher", name)
	case "integration.webhooks_paused":
		return loc.Get("The webhook of %s failed for a day and was paused", name)
	}
	return n.Kind
}

// botSentence says that the bot name didn't answer the invitation to a call,
// or refused it, and why when it told.
func botSentence(loc i18n.Locale, n api.NotificationsNotificationOutput, name string) string {
	theirs, _ := dataString(n.Data, "reason", loc.Code())
	english, _ := dataString(n.Data, "reason", i18n.SourceLocale)
	refused, _ := n.Data["refused"].(bool)
	switch reason := strings.Join(strings.Fields(cmp.Or(theirs, english)), " "); {
	case reason != "":
		return loc.Get("%s refused to join the call you invited it to: %s", name, reason)
	case refused:
		return loc.Get("%s refused to join the call you invited it to", name)
	}
	return loc.Get("%s did not join the call you invited it to", name)
}
