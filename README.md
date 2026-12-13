# Frontgen

Frontgen is a small Go static site generator. A site is a directory of Markdown, Go templates, and static files. `frontgen build` writes that site to `public/`.

`frontgen init` scaffolds a blank site. It does not copy any particular site's content or theme.

## Install

Go 1.26 or newer.

```sh
go install github.com/aliharis/frontgen/cmd/frontgen@latest
```

Or build from this checkout:

```sh
go build -o frontgen ./cmd/frontgen
```

## Use it from a site

Pin the generator in the site module so every checkout and CI job builds with the same version. The site repo holds `frontgen.yaml`, `content/`, `layouts/`, and `static/`. It does not vendor this source.

```sh
go get -tool github.com/aliharis/frontgen/cmd/frontgen@v0.1.0
go tool frontgen build
go tool frontgen serve
```

`go get -tool` records the tool in the site's `go.mod`. `go tool frontgen` runs that pinned version. The Go tool directive needs Go 1.24 or newer. This module needs Go 1.26 or newer.

## Commands

```text
frontgen init [dir]
frontgen build [--root dir] [--drafts]
frontgen serve [--root dir] [--no-drafts]
frontgen studio [--root dir] [--no-open]
```

Exit codes: `0` success, `1` a user error (unknown command, non-empty init directory), `2` a failure while building or serving.

`build` writes `public/` and excludes drafts unless `frontgen.yaml` sets `build.includeDrafts` or you pass `--drafts`. A failed build leaves the previous `public/` in place. The generator writes a temporary directory beside the output, then swaps it in.

`serve` listens on `127.0.0.1:8080`, rebuilds when content, layouts, static files, or `frontgen.yaml` change, and includes drafts unless you pass `--no-drafts`. HTML responses get a live-reload snippet. That snippet is never written into `public/`.

`studio` listens on `127.0.0.1:8081` and opens a browser. Pass `--no-open` to skip that. Studio is loopback only. It edits Markdown under `content/` and uploads images under `static/images/`.

`frontgen.yaml` sets the site title, menu, and profile stamps. `baseURL` defaults to `https://example.com` in a new site. Change it before you publish.

## A new site

```sh
frontgen init notes
cd notes
frontgen serve
```

`init` refuses a directory that already has files. Deploy the contents of `public/` to any static host.

## Content

Pages are Markdown with YAML between `---` fences.

```yaml
---
title: Shape Up in a team of four
date: 2026-10-30
description: One sentence for the card and the meta description.
tags: [shape up]
draft: false
---
```

Known keys: `title`, `description`, `date`, `lastmod`, `slug`, `layout`, `draft`, `tags`, `cover`, `weight`. Anything else stays in page params. `hand` is the handwritten line in the header when a layout uses it.

A folder's `_index.md` is that section's list page. `content/work/payer.md` becomes `/work/payer/`. `slug` replaces the filename only. Dotfiles and files whose names start with `_` are skipped, except `_index.md`.

Reading time is computed at 200 words per minute. Journal tag pages live at `/journal/tags/{slug}/` when the site's journal templates use them.

Directory names come from `frontgen.yaml`:

```yaml
directories:
  content: content
  layouts: layouts
  static: static
  output: public
```

## Templates

Layouts are Go templates.

1. If the page sets `layout`, frontgen uses `layouts/{layout}.html`.
2. The home page tries `home.html`, then `index.html`, then `list.html`.
3. Other pages walk up their section looking for `list.html` (section indexes) or `single.html` (pages), then fall back to the generic `list.html` or `single.html`.

Partials live in `layouts/partials/`. `layouts/base.html` defines `base`. Each page defines `main`. The generator also writes `sitemap.xml`, `robots.txt`, `404.html`, and `journal/feed.xml`.

Useful template functions: `param`, `paramStr`, `rows`, `get`, `slug`, `section`, `find`, `where`, `first`, `groupByYear`, `categories`.

`find "work/payer.md"` looks up a page by its path under `content/`. `section "work"` is the direct pages in that folder, not nested sections. `where "card" "extra"` keeps pages whose param matches.

## Studio

Studio is a Markdown editor (CodeMirror), not a visual page builder. The toolbar inserts Markdown. Preview renders the same pipeline as the site.

1. Edit the text.
2. **Apply metadata** rewrites the known front-matter fields into the editor. It does not save.
3. **Save** writes the editor buffer after checking the file hash. If the file changed on disk, save returns 409 and you reload.

Front-matter comments do not survive Apply. Save writes the buffer you see. New pages start as drafts. Images must be jpg, png, gif, webp, or svg, and at most 8 MB. Preview of a single page is served by Studio. Links inside that preview stay on the Studio origin, so they are not a full-site browse. Use `serve` for that.
