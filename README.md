# skua

![logo](contrib/logo.svg)

[![CI](https://github.com/seamanticus/skua/actions/workflows/ci.yml/badge.svg)](https://github.com/seamanticus/skua/actions/workflows/ci.yml)

skua is an email client for your terminal.

skua is a hard fork of [aerc by Robin Jarry](https://sr.ht/~rjarry/aerc/),
itself a fork of [the original aerc](https://git.sr.ht/~sircmpwn/aerc) by
Drew DeVault. It does not track or send patches upstream, and upstream
support channels do not cover it. It drops the notmuch backend and adds
OAuth2 login with encrypted token storage (`:oauth2-login`).

## Usage

On its first run, skua will copy the default config files to `~/.config/skua`
on Linux or `~/Library/Preferences/skua` on MacOS (or `$XDG_CONFIG_HOME/skua` if set)
and show the account configuration wizard.

If you redirect stdout to a file, logging output will be written to that file:

    $ skua > log

Note that the default HTML filter additionally needs `w3m` to be installed
along with optional `unshare` (from `util-linux`) or `socksify` (from
`dante-utils`).

### Documentation

Read it at <https://seamanticus.github.io/skua/>, or in skua with
`:help <topic>` (`:help tutorial` to start). The pages are the Markdown
files in [docs/](docs/); `gmake site` builds the website into `build/site`
with [Hugo](https://gohugo.io/), and `gmake site-serve` previews it.

Integration recipes for external tools (written for upstream aerc, most apply):

- [wiki](https://man.sr.ht/~rjarry/aerc/)

## Installation

There are no distribution packages yet; build it from source.

### From Source

Install the dependencies:

- go (>=1.27)
- GNU make
- a C compiler, for the `colorize` and `wrap` filters

Then compile skua; everything is built into `build/`:

    $ gmake

To install skua locally (no need to be root):

    $ gmake install PREFIX=~/.local
    $ mandb -q ~/.local/share/man

By default, skua will install config files to directories under `/usr/local/share/skua`,
and will search for templates and stylesets in these locations in order:

- `${XDG_CONFIG_HOME:-~/.config}/skua`
- `${XDG_DATA_HOME:-~/.local/share}/skua`
- `/usr/local/share/skua`
- `/usr/share/skua`

At build time it is possible to add an extra location to this list and to use
that location as the default install location for config files by setting the
`PREFIX` option like so:

    # gmake PREFIX=/custom/location
    # gmake install PREFIX=/custom/location

This will install templates, other config files and the documentation read by
`:help` to `/custom/location/share/skua`. This extra location will have lower
priority than the XDG locations but higher than the fixed paths.

## Issues

Report bugs and feature requests at
[github.com/seamanticus/skua/issues](https://github.com/seamanticus/skua/issues).

Report security vulnerabilities privately through
[GitHub security advisories](https://github.com/seamanticus/skua/security/advisories/new),
not in public issues.

[License](LICENSE.md).
