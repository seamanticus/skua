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

Also available as man pages:

- [skua(1)](docs/skua.1.scd)
- [skua-accounts(5)](docs/skua-accounts.5.scd)
- [skua-binds(5)](docs/skua-binds.5.scd)
- [skua-config(5)](docs/skua-config.5.scd)
- [skua-imap(5)](docs/skua-imap.5.scd)
- [skua-jmap(5)](docs/skua-jmap.5.scd)
- [skua-maildir(5)](docs/skua-maildir.5.scd)
- [skua-mbox(5)](docs/skua-mbox.5.scd)
- [skua-patch(7)](docs/skua-patch.7.scd)
- [skua-search(1)](docs/skua-search.1.scd)
- [skua-sendmail(5)](docs/skua-sendmail.5.scd)
- [skua-smtp(5)](docs/skua-smtp.5.scd)
- [skua-stylesets(7)](docs/skua-stylesets.7.scd)
- [skua-templates(7)](docs/skua-templates.7.scd)
- [skua-tutorial(7)](docs/skua-tutorial.7.scd)
- [carddav-query(1)](docs/carddav-query.1.scd)

Integration recipes for external tools (written for upstream aerc, most apply):

- [wiki](https://man.sr.ht/~rjarry/aerc/)

## Installation

There are no distribution packages yet; build it from source.

### From Source

Install the dependencies:

- go (>=1.27)
- [scdoc](https://git.sr.ht/~sircmpwn/scdoc)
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
    # mandb -q /custom/location/share/man

This will install templates and other config files to `/custom/location/share/skua`,
and man pages to `/custom/location/share/man`. This extra location will have lower
priority than the XDG locations but higher than the fixed paths.

## Issues

Report bugs and feature requests at
[github.com/seamanticus/skua/issues](https://github.com/seamanticus/skua/issues).

Report security vulnerabilities privately through
[GitHub security advisories](https://github.com/seamanticus/skua/security/advisories/new),
not in public issues.

[License](LICENSE.md).
