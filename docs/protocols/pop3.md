---
title: "POP3"
description: "Fetching mail from a POP3 server into a maildir."
weight: 3
---

## Synopsis

POP3 is a download protocol: the server keeps a single mailbox, and the client copies messages out of it. skua does not read a POP3 server the way it reads IMAP. It fetches new messages into a folder of a [Maildir]({{< relref "/storage/maildir" >}}) or [Maildir++]({{< relref "/storage/maildirpp" >}}) account, which you then read, sort and move like any local mail. No external program such as **mpop**(1) or **fetchmail**(1) is needed.

A fetch runs on every **check-mail** (see [accounts.conf]({{< relref "/configuration/accounts" >}})), and on **:check-mail**. When **check-mail-cmd** is also set, it runs after the fetch.

A minimal account:

```
[Home]
source        = maildir://~/mail/home
pop3-source   = pop3s://me%40example.com@pop.example.com
pop3-cred-cmd = pass email/me@example.com
check-mail    = 5m
outgoing      = smtps://me%40example.com@smtp.example.com
from          = Me <me@example.com>
```

## Delivery

Messages already fetched are remembered by their POP3 unique-id in _$XDG_STATE_HOME/skua/pop3/\<account>/\<user>@\<host>:\<port>.uidl_ (a new server or user starts afresh) and never fetched twice. A message is written to disk before it is recorded, and recorded before it is deleted from the server, so an interrupted fetch loses nothing.

## Configuration

These options are only valid in an account whose **source** is _maildir://_ or _maildirpp://_.

**pop3-source** = _\<scheme>_://_\<user>_[:_\<password>_]@_\<host>_[:_\<port>_]

Fetch mail from a POP3 server into the **pop3-folder** on every **check-mail**.

_scheme_ is one of:

- _pop3s_:
  TLS (default port 995).

- _pop3_:
  STARTTLS (default port 110). The fetch fails if the server does
  not offer it.

- _pop3+insecure_:
  No encryption (default port 110). The password is sent in clear
  text: only use it on loopback or a trusted network.

Append _+plain_ (SASL PLAIN) or _+user_ (USER/PASS) to the scheme to choose the login method, e.g. _pop3s+user://_. Without it, PLAIN is used when the server offers it, USER/PASS otherwise. OAuth2 is not supported. The server must support the UIDL command.

The user name must be URL encoded (_@_ becomes _%40_). Example:

```
pop3-source = pop3s://me%40example.com@pop.example.com
pop3-cred-cmd = pass email/me@example.com
pop3-server-retention = 30d
```

**pop3-cred-cmd** = _\<command>_

Command run with _sh -c_ to get the password for **pop3-source**. It runs once, when skua loads _accounts.conf_, so **check-mail** never prompts for a passphrase. A password in **pop3-source** takes precedence.

**pop3-folder** = _\<folder>_

Maildir folder receiving the messages fetched by **pop3-source**, named as on disk (before any **folder-map**), with _/_ between levels for both _maildir_ and _maildirpp_ sources. The folder must exist: skua does not create it, so a misspelt name fails instead of hiding new mail.

Default: _INBOX_

**pop3-max-message-size** = _\<MiB>_

Messages larger than this many MiB, by the size the server reports, are not fetched: they stay on the server and are reported at every **check-mail**. A message that turns out larger than the server said ends the fetch. _0_ means no limit. The server's size includes the encoding: an attachment takes about a third more.

Default: _50_

**pop3-server-retention** = _keep_|_delete_|_\<N>d_

What happens to fetched messages on the POP3 server:

- _keep_:
  Leave them on the server.

- _delete_:
  Delete them once they are fetched.

- _\<N>d_:
  Delete them _N_ days (1 to 36500) after skua first fetched them,
  e.g. _30d_.

Default: _keep_

**pop3-timeout** = _\<duration>_

Fail a POP3 fetch when the server sends nothing for this long, and bound connecting to it. A slow but progressing download is not interrupted. See https://pkg.go.dev/time#ParseDuration.

Default: the value of **check-mail-timeout**
