<div align="center">
  <img src="docs/images/logo.png" width="160" alt="skua" />
  <h1>skua</h1>
  <p><strong>A fast, keyboard-driven email client for your terminal.</strong></p>

[![CI](https://github.com/seamanticus/skua/actions/workflows/ci.yml/badge.svg)](https://github.com/seamanticus/skua/actions/workflows/ci.yml)
[![Documentation](https://img.shields.io/badge/docs-seamanticus.github.io%2Fskua-blue)](https://seamanticus.github.io/skua/)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE.md)

</div>

skua reads, threads, searches and sends mail without leaving the terminal.
Several accounts sit side by side in tabs, every action is a command you can
bind to a key, and anything skua does not do itself is one pipe away: your
editor writes the mail, your filters render it, your scripts react to it.

## Features

**Mail, wherever it lives**

- **IMAP** with IDLE push, server-side sort and threading, Gmail labels and a
  local header cache.
- **JMAP**, for reading and sending.
- **Maildir and Maildir++**, with a header cache that makes sorting,
  threading and header searches on large folders read no message file.
- **POP3** fetching built in: TLS or STARTTLS, a crash-safe delivery order
  that never loses or duplicates a message, and keep, delete or keep for _N_
  days on the server.
- **mbox** files, read-only.
- **SMTP** and **sendmail** to send.

**Sign-in and privacy**

- **OAuth2** login for Microsoft 365, Outlook.com and Gmail out of the box
  (`:oauth2-login`, browser or device code), tokens encrypted by a command
  you choose.
- Passwords read once at start-up from any command (`pass`, `gpg`, a
  keyring), never stored.
- **PGP** signing and encryption, with system `gpg` or a built-in keyring;
  DKIM and SPF results shown when the server provides them.
- Caches and state kept private to your user.

**Reading**

- Threaded or flat message lists, folded threads, configurable columns.
- `:filter` and `:search` by sender, recipient, subject, date, flags, any
  header or full text, answered from the header cache when possible.
- Message parts rendered by filters: colorized plain text and patches,
  HTML through `w3m`, calendar invitations, or any program of yours.
- `:open` and `:open-link` per MIME type; accept, decline and tentatively
  accept invitations; one-key unsubscribe from mailing lists.

**Writing**

- Compose in your own `$EDITOR`, in an embedded terminal.
- Templates for new messages, replies and forwards; signatures; attachments
  by path or file picker; drafts recovered after a crash.
- Address completion from any command, including CardDAV (`carddav-query`).
- `mailto:` links open the composer in the running instance.

**Working the way you do**

- Every action is a command; key bindings per context, multi-key sequences,
  with hints for pending keys.
- An embedded terminal (`:term`), with `:cd` and zoxide (`:z`) to move around.
- Hooks on new, sent, deleted and flagged mail, and on start and exit.
- Local patch management for mailing-list development (`:patch`).
- Stylesets for every element of the interface, nine included.
- One instance per user, remote-controlled over IPC (`skua :command`).

## Getting started

Build and install from source, then start `skua`: the account wizard takes it
from there. See [Installation](https://seamanticus.github.io/skua/getting-started/installation/)
and the [tutorial](https://seamanticus.github.io/skua/getting-started/tutorial/).

Inside skua, `:help <topic>` opens any page of the manual; `:help keys` lists
the active key bindings.

## Documentation

The manual is at <https://seamanticus.github.io/skua/>. Its pages are the
Markdown files in [docs/](docs/), also installed for `:help`.

## Issues

Report bugs and feature requests on
[GitHub issues](https://github.com/seamanticus/skua/issues), and security
vulnerabilities privately through
[security advisories](https://github.com/seamanticus/skua/security/advisories/new).

## Credits and license

skua is a fork of [aerc](https://aerc-mail.org/) by Drew DeVault and Robin
Jarry. MIT license, see [LICENSE.md](LICENSE.md).
