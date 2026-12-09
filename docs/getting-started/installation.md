---
title: "Installation"
description: "Building skua from source, installing it, and where its files go."
weight: 1
---

skua has no distribution packages yet: it is built from source. A build
takes a minute and needs no root access unless you install system-wide.

## Requirements

| Tool | Version | Why |
|---|---|---|
| Go | 1.27 or newer | skua itself |
| GNU make | any | the build (`gmake` on BSD and macOS) |
| A C compiler | any | the `colorize` and `wrap` filters |
| Hugo, extended | 0.156 or newer | only to build the website |

Optional, at run time:

| Tool | Used by |
|---|---|
| `w3m` | the default HTML filter |
| `unshare` (util-linux) or `socksify` (dante) | network isolation of the HTML filter |
| `gpg` | PGP, when **pgp-provider** is _gpg_ or _auto_ |
| `less` | `:help`, when no pager is configured |

On Fedora:

```sh
sudo dnf install golang make gcc w3m
```

On Debian and Ubuntu (check that the packaged Go is 1.27 or newer, or use
the toolchain from <https://go.dev/dl/>):

```sh
sudo apt install golang make gcc w3m
```

On Arch Linux:

```sh
sudo pacman -S go make gcc w3m
```

## Building

```sh
git clone https://github.com/seamanticus/skua.git
cd skua
make
```

Everything is built into `build/`:

| Path | Content |
|---|---|
| `build/skua` | the program |
| `build/filters/colorize` | colours plain text and patches |
| `build/filters/wrap` | rewraps long lines |

`make clean` removes `build/`.

## Installing

For your user only, without root:

```sh
make install PREFIX=~/.local
```

`~/.local/bin` must then be in your `$PATH`.

System-wide, in `/usr/local`:

```sh
sudo make install
```

The `PREFIX` given to `make install` must be the one given to `make`, which
records it in the program: build and install with the same value.

```sh
make PREFIX=/opt/skua
sudo make install PREFIX=/opt/skua
```

`make checkinstall` verifies an installation; `make uninstall` removes it.

### What goes where

With the default prefix `/usr/local`:

| Path | Content |
|---|---|
| `/usr/local/bin/skua` | the program |
| `/usr/local/bin/carddav-query` | contact lookup, see [carddav-query]({{< relref "/tools/carddav-query" >}}) |
| `/usr/local/share/skua/` | default configuration, stylesets, templates |
| `/usr/local/share/skua/docs/` | this manual, read by `:help` |
| `/usr/local/libexec/skua/filters/` | message filters |
| `/usr/local/share/applications/skua.desktop` | desktop entry, for `mailto:` links |

## First start

```sh
skua
```

The first start copies the default configuration to `~/.config/skua` and opens
the account wizard. Then follow the [tutorial]({{< relref "/getting-started/tutorial" >}}).

Your files:

| Path | Content |
|---|---|
| `~/.config/skua/` | `skua.conf`, `accounts.conf`, `binds.conf` |
| `~/.local/state/skua/` | drafts, OAuth2 tokens, POP3 state, history |
| `~/.local/share/skua/` | the built-in PGP keyring |
| `~/.cache/skua/` | header caches, private to your user; safe to delete |

skua follows the XDG base directory variables (`$XDG_CONFIG_HOME` and so on)
when they are set.

### Search order

Stylesets, templates, filters and help pages are looked up in this order, the
first match winning:

1. `$XDG_CONFIG_HOME/skua` (`~/.config/skua`)
2. `~/.local/libexec/skua`
3. `$XDG_DATA_HOME/skua` (`~/.local/share/skua`)
4. the install prefix, when it is not `/usr/local` (`$PREFIX/share/skua`, `$PREFIX/libexec/skua`)
5. `/usr/local/libexec/skua`, `/usr/local/share/skua`
6. `/usr/libexec/skua`, `/usr/share/skua`

To override a styleset or template, copy it to `~/.config/skua/stylesets/` or
`~/.config/skua/templates/` and edit the copy.

## Logging

Redirect the output to log everything skua does:

```sh
skua > skua.log 2>&1
```

Or set **log-file** and **log-level** in the **[general]** section of
[skua.conf]({{< relref "/configuration/config" >}}).

## Building the website

The manual is these Markdown pages, built with Hugo:

```sh
make site          # into build/site
make site-serve    # preview at http://localhost:1313/skua/
```
