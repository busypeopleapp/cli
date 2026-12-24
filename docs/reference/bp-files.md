# bp files (f)

List, upload and download the files of the workspace

```sh
bp files [options] [command [command options]]
```

The files uploaded to the workspace and those its pages show; the files of a chat are listed with --chat. In interactive mode, a view: Enter shows a file, w downloads it to the current folder, o opens it on this computer, d deletes it.

**Flags**

| Flag | Does |
|---|---|
| `--name <text>` | only the files whose name has this text |
| `--type, -t <type>` | only the files of this type: image, video, audio, text, pdf, or a media type |
| `--page <page>` | only the files this page shows, in its order |
| `--chat <chat>` | only the files attached to the latest messages of this chat; to all of them with --all |
| `--pending` | the files whose content was never uploaded, instead |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--sort <field>` | sorts by this field: created |
| `--desc` | sorts in descending order |

## bp files list (ls)

List the files, the latest first

```sh
bp files list [options]
```

The files uploaded to the workspace and those its pages show; the files of a chat are listed with --chat. In interactive mode, a view: Enter shows a file, w downloads it to the current folder, o opens it on this computer, d deletes it.

**Flags**

| Flag | Does |
|---|---|
| `--name <text>` | only the files whose name has this text |
| `--type, -t <type>` | only the files of this type: image, video, audio, text, pdf, or a media type |
| `--page <page>` | only the files this page shows, in its order |
| `--chat <chat>` | only the files attached to the latest messages of this chat; to all of them with --all |
| `--pending` | the files whose content was never uploaded, instead |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--sort <field>` | sorts by this field: created |
| `--desc` | sorts in descending order |

## bp files show

Show a file, with a preview of a picture

```sh
bp files show [options] <file>
```

A file is named by its id, its name when only one has it, or its link in a page's Markdown. --open downloads it to the cache and opens it on this computer: documents, pictures, sounds and videos only, since a program would run.

**Flags**

| Flag | Does |
|---|---|
| `--open, -o` | opens it in its app on this computer |

## bp files upload (up)

Upload files to the workspace

```sh
bp files upload [options] [path...]
```

Data piped to it is uploaded too (echo test | bp files upload), named by --name; among paths, - is stdin. Every member of the workspace can read the files. --page adds them at the end of a page, saved as a new version: pictures are shown, other files attached. Prints the files, their ids alone with --quiet.

**Flags**

| Flag | Does |
|---|---|
| `--page <page>` | adds them at the end of this page |
| `--name <name>` | uploads the file, or stdin, under this name |

## bp files download (dl)

Download files

```sh
bp files download [options] <file...>
```

To the current folder under their names, or to the file or folder of --output (- for stdout). A file already there is replaced once confirmed (--yes in scripts). --variant takes a smaller picture instead: see the renditions of bp f show.

**Flags**

| Flag | Does |
|---|---|
| `--output, -o <path>` | writes to this path: a file, a folder, or - for stdout |
| `--variant <kind>` | this kind of rendition instead: thumbnail or avatar |
| `--width <pixels>` | the rendition this many pixels wide, else the widest |

## bp files delete (rm)

Delete files for good

```sh
bp files delete <file...>
```

There is no trash for files, and the pages showing one keep a broken picture or attachment. Asks first (--yes in scripts).

[All the commands and the global flags](README.md)
