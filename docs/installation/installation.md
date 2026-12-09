---
title: "Installation"
description: "Building skua from source, installing it, and where its files go."
weight: 1
---

skua has no distribution packages yet: it is built from source. A build
takes a minute and needs no root access unless you install system-wide.

## Requirements

| Tool | Version | Why |
|:---:|:---:|:---:|
| Go | 1.27 or newer | skua itself |
| GNU make | any | the build (`gmake` on BSD and macOS) |
| C compiler | any | the `colorize` and `wrap` filters |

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
the [toolchain](https://go.dev/dl/) from Go:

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

The install location follows who runs it. For your user only, under `~/.local`, without root:

```sh
make install
```

`~/.local/bin` must then be in your `$PATH`.

---

For every user, under `/usr/local`. The build above, run as a user, recorded `~/.local`: rebuild for `/usr/local` first.

```sh
make PREFIX=/usr/local
sudo make install
```

---

For any other location, set `PREFIX`. `make` records it in the program, so build and install with the same value (`make install` warns when they differ):

```sh
make PREFIX=/opt/skua
sudo make install PREFIX=/opt/skua
```

When packaging, set `PREFIX` for both steps; with `DESTDIR` set, the default is `/usr/local` for every user.

---

- `make checkinstall` verifies an installation: every installed file is present, and the programs and filters are executable.
- `make uninstall` removes it, leaving `bin/` and other shared directories in place.

Both take the same `PREFIX` as the install, and run as the same user.

### What goes where

Under `/usr/local` (or `~/.local` for a user install):

| Path | Content |
|---|---|
| `/usr/local/bin/skua` | the program |
| `/usr/local/bin/carddav-query` | contact lookup, see [carddav-query]({{< relref "/tools/carddav-query" >}}) |
| `/usr/local/share/skua/` | default configuration |
| `/usr/local/share/skua/docs/` | this manual, read by `:help` |
| `/usr/local/lib/skua/filters/` | message filters |
| `/usr/local/share/applications/skua.desktop` | desktop entry, for `mailto:` links |

## First start

```sh
skua
```

The first start copies the default configuration to `~/.config/skua` and opens
the account wizard. Then learn the [keyboard shortcuts]({{< relref "/usage/shortcuts" >}}).

Your files:

| Path | Content |
|---|---|
| `~/.config/skua/` | `skua.conf`, `accounts.conf`, `keybindings.conf` |
| `~/.local/state/skua/` | drafts, OAuth2 tokens, POP3 state, history |
| `~/.local/share/skua/` | the built-in PGP keyring |
| `~/.cache/skua/` | header caches, private to your user; safe to delete |

skua follows the XDG base directory variables (`$XDG_CONFIG_HOME` and so on)
when they are set.

### Search order

Themes, templates, filters and help pages are looked up in this order, the
first match winning; themes and templates are then taken from those built into
the program:

1. `$XDG_CONFIG_HOME/skua` (`~/.config/skua`)
2. `~/.local/lib/skua`
3. `$XDG_DATA_HOME/skua` (`~/.local/share/skua`)
4. the install prefix, when it is not `/usr/local` (`$PREFIX/lib/skua`, `$PREFIX/share/skua`)
5. `/usr/local/lib/skua`, `/usr/local/share/skua`
6. `/usr/lib/skua`, `/usr/share/skua`

To change a theme or template, copy it from `themes/` or `templates/` in the
source tree to `~/.config/skua/themes/` or `~/.config/skua/templates/` and edit
the copy.

## Logging

Redirect the output to log everything skua does:

```sh
skua > skua.log 2>&1
```

Or set **log-file** and **log-level** in the **[general]** section of
[skua.conf]({{< relref "/configuration/config" >}}).
