# bp api

Call any route of the API

```sh
bp api [command [command options]]
```

Calls a route of the API with your session, and prints the answer: indented JSON, colored in a terminal. bp api workspace uses the session of the workspace (--workspace, else the current one), bp api admin the session of an instance's administration (bp auth instance).

  bp api ws GET /projects
  bp api ws POST /projects -f name=Website -f private:=true
  bp api ws PATCH /tasks/01J... -d @task.json
  bp api ws POST /projects -e
  bp api ws GET /projects --paginate --jq '.list[].name'
  bp api adm GET /settings -v

The exit code follows the answer's status: 3 for 401, 4 for 404, 5 for 403...

## bp api workspace (ws)

Call a route with the workspace's session

```sh
bp api workspace [options] [method] <path>
```

The method is GET, or POST when a body is given; the path starts with / and may hold a query (/tasks?status=done).

The body is -d (JSON as is, @file to read a file, - to read stdin), or fields given with -f: key=value is a string, key:=value a JSON value (number, true, null, array, object), and a dotted key (user.name=Ana) builds nested objects. -f fields can't be used with GET or HEAD: use -Q for the query.

-e opens the editor (the editor preference, $VISUAL or $EDITOR) on a template of the route's body: every field with its description, type and limits, the required ones filled in, the others commented out. Comments and trailing commas are allowed. bp checks the body against the route's schema before sending it, and opens the editor again with what is wrong at the top until it is right; an empty file sends nothing.

**Flags**

| Flag | Does |
|---|---|
| `--data, -d <body>` | request body: JSON, @file, or - for stdin |
| `--editor, -e` | write the body in the editor, from a template of the route's fields |
| `--field, -f <field>` | body field: key=string or key:=JSON, repeatable |
| `--query, -Q <parameter>` | query parameter: key=value, repeatable |
| `--header, -H <header>` | request header: "Key: value", repeatable |
| `--paginate` | follow the pages of a list and merge them into one {"list": [...]} |
| `--raw` | print the answer as the server sent it |
| `--output, -o <file>` | write the answer to a file instead |

## bp api admin (adm)

Call a route with the session of an instance's administration

```sh
bp api admin [options] [method] <path>
```

The method is GET, or POST when a body is given; the path starts with / and may hold a query (/tasks?status=done).

The body is -d (JSON as is, @file to read a file, - to read stdin), or fields given with -f: key=value is a string, key:=value a JSON value (number, true, null, array, object), and a dotted key (user.name=Ana) builds nested objects. -f fields can't be used with GET or HEAD: use -Q for the query.

-e opens the editor (the editor preference, $VISUAL or $EDITOR) on a template of the route's body: every field with its description, type and limits, the required ones filled in, the others commented out. Comments and trailing commas are allowed. bp checks the body against the route's schema before sending it, and opens the editor again with what is wrong at the top until it is right; an empty file sends nothing.

**Flags**

| Flag | Does |
|---|---|
| `--data, -d <body>` | request body: JSON, @file, or - for stdin |
| `--editor, -e` | write the body in the editor, from a template of the route's fields |
| `--field, -f <field>` | body field: key=string or key:=JSON, repeatable |
| `--query, -Q <parameter>` | query parameter: key=value, repeatable |
| `--header, -H <header>` | request header: "Key: value", repeatable |
| `--paginate` | follow the pages of a list and merge them into one {"list": [...]} |
| `--raw` | print the answer as the server sent it |
| `--output, -o <file>` | write the answer to a file instead |

## bp api routes (ls)

List the routes of the API, with who may call them

```sh
bp api routes [options] [filter...]
```

Lists the routes of the API this bp knows: method, path, who may call them and what they do. The words given filter them: each must be in the method, the path or the summary (bp api routes post projects).

**Flags**

| Flag | Does |
|---|---|
| `--tag <tag>` | only the routes of this tag, such as projects |

## bp api describe (desc)

Show a route: who may call it, its parameters, body and answers

```sh
bp api describe <method> <path>
```

[All the commands and the global flags](README.md)
