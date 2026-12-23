# Set up a new project

**Date**: 2026-12-11

## What you will build

You will have a project with LDS documentation: an `engineering/` track,
a `docs/` track, a README index in each track and layer folder, and a
first page that passes `lds check`. You will also have an agent that can
add the next pages.

## Prerequisites

- A project folder, with no `.lds/` folder in it or in a folder above
  it.
- `curl` or Nix, to install lds.
- An agent harness, when you want an agent to write pages. lds supports
  Claude Code.

## Steps

### 1. Install lds

Install the binary with the installer:

```sh
curl -fsSL https://github.com/procrastivity/lds/releases/latest/download/lds-install.sh | sh
```

Or install it with Nix:

```sh
nix profile add 'github:procrastivity/lds/stable'
```

The installer puts `lds` in `~/.local/bin`. Make sure that this folder
is on your `PATH`. You do this step one time on each machine. For a pinned
release, a different folder or the newest build of `main`, see
[Advanced install options](../guides/install-advanced.md).

### 2. Give your agent the lds skill

```sh
lds install
lds doctor
```

`lds install` writes the lds skill into each agent harness that it
finds. `lds doctor` tells you when the skill is stale, or when someone
changed it by hand. When you do not use an agent, skip this step.

### 3. Set up the project

Go to the project root, and run `lds init`:

```sh
cd my-project
lds init
```

lds writes the config, a git ignore file, a README index in each track
and layer folder, and a manifest. It prints:

```text
created .lds/config.yaml
created .lds/.gitignore
created docs/README.md
created engineering/README.md
created engineering/architecture/README.md
created engineering/decisions/README.md
created engineering/implementation/README.md
created engineering/product/README.md
created engineering/reference/README.md
created engineering/specs/README.md
created .lds/manifest.yaml
```

It makes no type folder in `docs/` yet. `lds new` makes a type folder
and its README with the first page in it.

The first run sets the config, and later runs never change it. When you
want other templates or folders, give the flags on the first run. For
example, `lds init --layer specs=spec-rfc` or `lds init --no-user-track`.
`lds init --help` lists the flags and the templates.

The file `.lds/.gitignore` keeps `.lds/updates/` out of git. That folder
holds the recovery bundles of `lds template update` and `lds asset
update`. Commit `.lds/.gitignore` with the other files in `.lds/`.

When you run `lds init` again, it writes nothing:

```text
lds init: already current
```

### 4. Check the empty project

```sh
lds check
```

The run prints nothing and exits 0.

### 5. Make the first page

Make a page for your first decision:

```sh
lds new decision "Use SQLite"
```

```text
created engineering/decisions/0001-use-sqlite.md
updated engineering/decisions/README.md
```

lds gives the decision the next ADR number, and adds the page to the
README index of its folder. `lds new --help` lists the other kinds of
page, such as `product`, `architecture`, `spec` and `guide`.

### 6. Fill the page

Run `lds check` again. It exits 1 and prints one line for each guidance
comment in the page, then a line with the number of errors. This is the
first line:

```text
engineering/decisions/0001-use-sqlite.md:7: error: content.guidance: template guidance comment <!-- lds: … --> is still in the page
```

Each `<!-- lds: … -->` comment tells you what to write in its section.
Write the content, then remove the comment. When you do not know a fact,
write `TODO:` and the missing fact. When no guidance comment stays,
`lds check` passes again.

### 7. Let your agent add the next page

Open an agent session in the project. Ask for a page by its subject, for
example:

> Write a getting-started page for the install, and an ADR for our
> choice of SQLite.

The lds skill starts because you ask for docs. The agent reads the lds
create guide first. Then it chooses the layer for each fact, runs
`lds new`, fills the page and runs `lds check`. You review the pages.

You can also give step 3 to the agent. Ask it to set up the docs, for
example "Set up docs for this project". The skill starts on this request
also before the project has a `.lds/` folder. Tell the agent about other
templates or folders in the same request, because the first run sets the
config.

## What you learned

- `lds install` gives your agent the lds skill.
- `lds init` sets up the tracks, the layer folders and their indexes.
- `lds new` makes a page from a template and adds it to its index.
- `lds check` finds the guidance comments that stay in a page, and
  other problems.
- The agent decides where a fact goes. lds does the file work.

## Next steps

- When the project already has Markdown docs, sort them into the layers
  with `lds shape`. Run `lds shape --help`, or ask your agent to shape
  the docs.
- Read [the layers](../../engineering/product/layers.md) to learn what
  goes in each layer.
- Read [the routes](../../engineering/product/routes.md) to learn when
  to start fresh and when to shape existing docs.
