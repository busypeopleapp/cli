# bp docs (d)

Read and write the pages

```sh
bp docs [command [command options]]
```

A page is named by its id, or by its path from the root: the names of its folders then its own, separated by /, case ignored (Specs/roadmap). A folder is named the same way; / is the root. bp d ls lists them. Without a subcommand in the interactive mode, the explorer of bp d ls, from the root: Enter opens a folder or a page, ctrl+o previews a page, Backspace goes up.

## bp docs list (ls)

List the folders and pages of a folder

```sh
bp docs list [options] [folder]
```

Without folder, the root. --tree lists the folders under it too, as deep as they go (100 entries at most); --project lists the pages linked to a project instead. In the interactive view, as in a file explorer, Enter opens a folder or a page, Backspace goes up to the parent folder, and ctrl+o previews a page with its pictures.

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--tree, -t` | lists the subfolders' content too |
| `--project, -p <project>` | lists the pages linked to this project instead |

## bp docs show (cat)

Show a page

```sh
bp docs show [options] <page>
```

Rendered in the interactive mode, with its pictures; in plain text its Markdown, links named and widgets as text; as it is with --raw in every mode. When it opens in the reader, e edits it; tab goes to a diagram or formula, which enter then edits alone, in your editor when one is set.

**Flags**

| Flag | Does |
|---|---|
| `--version, -V <number>` | shows this version number |
| `--raw` | prints its Markdown as it is |
| `--web, -W` | opens it in the browser rather than showing it |

## bp docs create (new)

Create a page

```sh
bp docs create [options] <title>
```

Empty, or holding the text of --body, --body-file or --editor, or a copy of the page of --template. In the root without --folder.

**Flags**

| Flag | Does |
|---|---|
| `--folder <folder>` | creates it in this folder |
| `--template <page>` | starts from this template, or any page |
| `--project, -p <project>` | links it to this project |
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp docs import

Import Markdown or HTML files as pages

```sh
bp docs import [options] <file...>
```

Each file makes a page named after its first heading (the title of HTML), else its file name; - reads stdin. The format comes from the extension (.html, .htm), else --format. 1 MiB a file at most.

**Flags**

| Flag | Does |
|---|---|
| `--folder <folder>` | imports them in this folder |
| `--format, -f <format>` | the format: md or html |

## bp docs export

Export a page to Markdown, HTML, PDF or Word

```sh
bp docs export [options] <page>
```

Written to stdout, or to the file of --output. PDF and Word go to a file when stdout is a terminal.

**Flags**

| Flag | Does |
|---|---|
| `--format, -f <format>` | the format: md, html, pdf or docx (default: "md") |
| `--output, -o <file>` | writes it to this file |
| `--toc` | starts with a table of contents (html, pdf, docx) |
| `--comments` | adds the comment threads as endnotes (html, pdf, docx) |
| `--paper <size>` | the size of a PDF's paper: a4 or letter |

## bp docs edit

Change the text of a page

```sh
bp docs edit [options] <page>
```

Its Markdown, from --body or --body-file, or written in the editor (--editor, and by default in the interactive mode), is saved as a new version. If someone saved the page meanwhile, nothing is saved and bp exits with code 6: read it again and write the change on it.

**Flags**

| Flag | Does |
|---|---|
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp docs rename (mv)

Rename a page

```sh
bp docs rename <page> <title>
```

## bp docs move

Move a page to another folder, or link it into one more

```sh
bp docs move [options] <page>
```

--to moves the page to the folder (/ for the root); with --link, the page stays where it is and shows in that folder too. --unlink takes it out of a folder it is linked into.

**Flags**

| Flag | Does |
|---|---|
| `--to <folder>` | the folder to move it to |
| `--link` | links it into the folder of --to instead |
| `--unlink <folder>` | unlinks it from this folder |

## bp docs trash (rm)

Put pages in the trash

```sh
bp docs trash [command [command options]] <page...>
```

bp d restore takes them out; bp d trash ls lists the trash, bp d trash empty deletes it for good. A page named ls or empty is written with its path: /ls. Without arguments in the interactive mode, the trash opens: r restores, d deletes for good.

## bp docs trash list (ls)

List the pages and folders in the trash

```sh
bp docs trash list
```

## bp docs trash empty

Delete every page and folder of the trash for good

```sh
bp docs trash empty
```

Those I manage, as bp d trash ls lists them. They can't be restored.

## bp docs restore

Take pages out of the trash

```sh
bp docs restore <page...>
```

A page is named by its id or its name, as bp d trash ls lists them. It goes back to its folder.

## bp docs purge

Delete pages of the trash for good

```sh
bp docs purge <page...>
```

A page is named by its id or its name, as bp d trash ls lists them. It can't be restored.

## bp docs search

Search the pages by words of their names and text

```sh
bp docs search [options] <words...>
```

Pages whose name or text holds words starting with each one, best first.

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--label, -l <label>` | pages with this label, category::value (repeat it) |
| `--labels <filter>` | a label filter, such as status::draft and not team::[ops, web] |

## bp docs recent

List the pages I opened last

```sh
bp docs recent
```

## bp docs favorites (fav)

List my favorite pages

```sh
bp docs favorites
```

## bp docs shared

List the pages and folders shared with me

```sh
bp docs shared
```

Those I see while I don't see the folder they are in, so bp d ls doesn't list them.

## bp docs favorite

Add pages to my favorites

```sh
bp docs favorite <page...>
```

## bp docs unfavorite

Take pages out of my favorites

```sh
bp docs unfavorite <page...>
```

## bp docs follow

Follow the changes of pages: I get notified of them

```sh
bp docs follow <page...>
```

## bp docs unfollow

Stop following the changes of pages

```sh
bp docs unfollow <page...>
```

## bp docs templates

List the templates

```sh
bp docs templates [command [command options]]
```

## bp docs templates list (ls)

List the templates, the pages bp d create --template starts from

```sh
bp docs templates list
```

## bp docs template

Make a page a template, or a page again

```sh
bp docs template <page> <on|off>
```

bp d templates ls lists the templates; bp d create --template starts a page from one.

## bp docs versions (v)

Read the versions of a page, and restore one

```sh
bp docs versions [command [command options]]
```

A version is named by its number, as bp d versions ls shows it. Each save of a page is a version; restoring one saves it again as the latest.

## bp docs versions list (ls)

List the versions of a page, the latest first

```sh
bp docs versions list <page>
```

WHO saved a version is empty when the server did not keep it yet. CHANGES counts the blocks (paragraphs, headings, list items...) each version added (+), changed (~) and removed (-). In the interactive mode Enter reads a version, ctrl+o previews it with its pictures and d shows its changes.

## bp docs versions show (cat)

Show a version of a page

```sh
bp docs versions show [options] <page> <version>
```

Rendered in the interactive mode, with its pictures; its Markdown in plain text, and with --raw in every mode. The same as bp d show --version.

**Flags**

| Flag | Does |
|---|---|
| `--raw` | prints its Markdown as it is |

## bp docs versions diff

Show what a version changed, block by block

```sh
bp docs versions diff <page> [version]
```

The blocks (paragraphs, headings, list items...) the version added (+), removed (-) or changed (- before, + after), from the version before it; the latest version by default.

## bp docs versions restore

Restore a version of a page: saved again as its latest version

```sh
bp docs versions restore <page> <version>
```

## bp docs history

Show the history of a block of a page, the latest first

```sh
bp docs history <page> <block>
```

A block is a top-level paragraph, heading, list... of the page, named by its id: the completion lists them with their text.

## bp docs backlinks

List the pages that link to a page

```sh
bp docs backlinks <page>
```

## bp docs comments (cm)

Read and write the comments of a page

```sh
bp docs comments [command [command options]]
```

Comments come in threads, on the page or on one of its blocks. A comment is named by its place, as bp d comments ls shows it (1.2: the second comment of the first thread), or by its id; a thread by its number (1), or by any of its comments.

## bp docs comments list (ls)

List the comment threads of a page, oldest first

```sh
bp docs comments list <page>
```

## bp docs comments add

Comment on a page, in a new thread

```sh
bp docs comments add [options] <page>
```

The comment is Markdown, without headings or tables, from --body, --body-file or the editor; without them, the editor opens in interactive mode. --block opens the thread on one block of the page, the whole page otherwise.

**Flags**

| Flag | Does |
|---|---|
| `--block <block>` | opens the thread on this block of the page, by id: the completion lists them |
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp docs comments reply

Reply in the thread of a comment

```sh
bp docs comments reply [options] <page> <comment>
```

The reply is Markdown, without headings or tables, from --body, --body-file or the editor; without them, the editor opens in interactive mode.

**Flags**

| Flag | Does |
|---|---|
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp docs comments resolve

Resolve a thread of comments

```sh
bp docs comments resolve <page> <thread>
```

## bp docs comments reopen

Reopen a resolved thread of comments

```sh
bp docs comments reopen <page> <thread>
```

## bp docs comments edit

Change a comment of yours

```sh
bp docs comments edit [options] <page> <comment>
```

The new text comes from --body, --body-file or the editor, opened on the comment; without them, the editor opens in interactive mode.

**Flags**

| Flag | Does |
|---|---|
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp docs comments delete (rm)

Delete a comment

```sh
bp docs comments delete <page> <comment>
```

## bp docs comments react

React to a comment with an emoji: one emoji, or :shortcode: of a custom one

```sh
bp docs comments react <page> <comment> <emoji>
```

## bp docs comments unreact

Take a reaction of yours back

```sh
bp docs comments unreact <page> <comment> <emoji>
```

## bp docs approvals

Approve a version of a page, or ask for changes

```sh
bp docs approvals [command [command options]]
```

Decisions are on a version of the page: the latest one unless --version. Members and guests with --can-approve decide.

## bp docs approvals list (ls)

List the decisions on a version of a page

```sh
bp docs approvals list [options] <page>
```

**Flags**

| Flag | Does |
|---|---|
| `--version, -V <number>` | the version number, the latest by default |

## bp docs approvals approve

Approve a version of a page

```sh
bp docs approvals approve [options] <page>
```

**Flags**

| Flag | Does |
|---|---|
| `--version, -V <number>` | the version number, the latest by default |
| `--note, -n <note>` | a note with the decision |

## bp docs approvals request-changes

Ask for changes to a version of a page

```sh
bp docs approvals request-changes [options] <page>
```

**Flags**

| Flag | Does |
|---|---|
| `--version, -V <number>` | the version number, the latest by default |
| `--note, -n <note>` | a note with the decision |

## bp docs access

Read and change who may open a page

```sh
bp docs access [command [command options]]
```

Each entry gives a level, view, comment, edit or manage, to the workspace's members, a member, a group, or a project's members. A page also gets the access of its folders, unless it is restricted: then only its own entries count.

## bp docs access get

Show who may open a page, and how

```sh
bp docs access get <page>
```

## bp docs access set

Change who may open a page

```sh
bp docs access set [options] <page>
```

Changes only the entries given, and keeps the others: --member alice@example.com=edit, --group design=comment, --project mobile=view, --workspace view; none takes an access away. --restricted=false gives the page the access of its folders again.

**Flags**

| Flag | Does |
|---|---|
| `--restricted` | only the page's own entries count, not its folders' |
| `--workspace <level>` | the level of the workspace's members: view, comment, edit, manage, or none to take it away |
| `--member <member=level>` | a member's access: member=level (repeat it) |
| `--group <group=level>` | a group's access: group=level (repeat it) |
| `--project, -p <project=level>` | the access of a project's members: project=level (repeat it) |

## bp docs owners

Add or remove the owners of a page

```sh
bp docs owners [command [command options]]
```

An owner manages the page, whatever its access. A member is named by email, name, id or me.

## bp docs owners add

Make members owners of a page

```sh
bp docs owners add <page> <member...>
```

## bp docs owners rm (remove)

Remove owners of a page

```sh
bp docs owners rm <page> <member...>
```

## bp docs guests

Invite people outside the workspace to read a page

```sh
bp docs guests [command [command options]]
```

A guest gets a link by email to read the page, and to approve it with --can-approve. A guest is named by email or id.

## bp docs guests list (ls)

List the guests of a page

```sh
bp docs guests list <page>
```

## bp docs guests invite

Invite people to read a page, by email

```sh
bp docs guests invite [options] <page> <email...>
```

**Flags**

| Flag | Does |
|---|---|
| `--can-approve` | they may approve the page, or ask for changes |

## bp docs guests revoke (rm)

Revoke the invitation of guests of a page

```sh
bp docs guests revoke <page> <guest...>
```

## bp docs properties (props)

Read and change the status, review and labels of a page

```sh
bp docs properties [command [command options]]
```

## bp docs properties get

Show the status, review date, reviewers and labels of a page

```sh
bp docs properties get <page>
```

## bp docs properties set

Change the status, review date, reviewers or labels of a page

```sh
bp docs properties set [options] <page>
```

Changes only what the flags give. A label is category::value, from bp d labels ls; none clears the status or the review date.

**Flags**

| Flag | Does |
|---|---|
| `--status <status>` | the status: draft, in_progress, in_review, published, archived or none |
| `--review-date <day>` | the day to review it by, YYYY-MM-DD, or none |
| `--add-reviewer <member>` | adds this member as a reviewer (repeat it) |
| `--rm-reviewer <member>` | removes this member from the reviewers (repeat it) |
| `--add-label <label>` | adds this label (repeat it) |
| `--rm-label <label>` | removes this label (repeat it) |

## bp docs labels (lb)

Manage the label categories and their values

```sh
bp docs labels [command [command options]]
```

A label is a value of a category, written category::value (status::draft). A category is single-choice unless --multiple. The page label categories are the workspace's: bp d properties set gives labels to a page.

## bp docs labels list (ls)

List the label categories and their values

```sh
bp docs labels list
```

## bp docs labels add (create)

Add a label category

```sh
bp docs labels add [options] <name> [value...]
```

**Flags**

| Flag | Does |
|---|---|
| `--short <name>` | a short name of 1 to 5 characters, shown where space is short |
| `--color <color>` | its color, such as #0a6cb0 |
| `--description <description>` | its description |
| `--multiple` | a page may have several of its values |
| `--priority <priority>` | its priority, from 0 (shown first) to 5 (last) |

## bp docs labels update (edit)

Change a label category

```sh
bp docs labels update [options] <category>
```

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | the new name |
| `--short <name>` | a short name of 1 to 5 characters, shown where space is short |
| `--color <color>` | its color, such as #0a6cb0 |
| `--description <description>` | its description |
| `--multiple` | a page may have several of its values |
| `--priority <priority>` | its priority, from 0 (shown first) to 5 (last) |

## bp docs labels rm (remove, delete)

Delete a label category and its values

```sh
bp docs labels rm <category>
```

## bp docs labels values (v)

Manage the values of a label category

```sh
bp docs labels values [command [command options]]
```

## bp docs labels values add (create)

Add a value to a label category

```sh
bp docs labels values add [options] <category> <value>
```

**Flags**

| Flag | Does |
|---|---|
| `--short <name>` | a short name of 1 to 5 characters, shown where space is short |
| `--color <color>` | its color, such as #0a6cb0 |
| `--description <description>` | its description |

## bp docs labels values update (edit)

Change or move a value of a label category

```sh
bp docs labels values update [options] <category> <value>
```

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | the new name |
| `--position <position>` | its new position in the category, from 0 |
| `--short <name>` | a short name of 1 to 5 characters, shown where space is short |
| `--color <color>` | its color, such as #0a6cb0 |
| `--description <description>` | its description |

## bp docs labels values rm (remove, delete)

Delete a value of a label category

```sh
bp docs labels values rm <category> <value>
```

## bp docs link

Link a page to projects and tasks

```sh
bp docs link [options] <page>
```

A linked page shows in the project's pages, or in the task's (bp t pages). bp d move --link files a page in one more folder.

**Flags**

| Flag | Does |
|---|---|
| `--project, -p <project>` | a project, by slug or id (repeat it) |
| `--task, -t <task>` | a task, such as #124 (repeat it) |

## bp docs unlink

Unlink a page from projects and tasks

```sh
bp docs unlink [options] <page>
```

**Flags**

| Flag | Does |
|---|---|
| `--project, -p <project>` | a project, by slug or id (repeat it) |
| `--task, -t <task>` | a task, such as #124 (repeat it) |

## bp docs read-first (rf)

The pages newcomers read first: of the workspace, a group or a project

```sh
bp docs read-first [command [command options]]
```

The workspace's list by default; --group for a group of members, --project for a project's members. Pinning, unpinning and ordering take a workspace admin.

## bp docs read-first list (ls)

List the pages to read first, in their order

```sh
bp docs read-first list [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--group <group>` | the pages of this group of members |
| `--project, -p <project>` | the pages of this project's members |
| `--all` | every pinned page, those I can't open too (workspace admins) |

## bp docs read-first pin

Add pages to read first, at the end of the list

```sh
bp docs read-first pin [options] <page...>
```

**Flags**

| Flag | Does |
|---|---|
| `--group <group>` | the pages of this group of members |
| `--project, -p <project>` | the pages of this project's members |

## bp docs read-first unpin

Take pages out of the pages to read first

```sh
bp docs read-first unpin [options] <page...>
```

**Flags**

| Flag | Does |
|---|---|
| `--group <group>` | the pages of this group of members |
| `--project, -p <project>` | the pages of this project's members |

## bp docs read-first order

Order the pages to read first

```sh
bp docs read-first order [options] <page...>
```

The pages given come first, in this order; the other pinned pages keep their order after them.

**Flags**

| Flag | Does |
|---|---|
| `--group <group>` | the pages of this group of members |
| `--project, -p <project>` | the pages of this project's members |

## bp docs editors

List who has a page open now

```sh
bp docs editors <page>
```

[All the commands and the global flags](README.md)
