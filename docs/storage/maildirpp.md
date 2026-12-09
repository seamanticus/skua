---
title: "Maildir++"
description: "Local mail in the Maildir++ layout used by Courier and Dovecot."
weight: 2
---

## Synopsis

Maildir++ is a way of arranging many [Maildir]({{< relref "/storage/maildir" >}}) folders in one directory. It was introduced by the Courier mail server and is used by Dovecot and others. The messages themselves are plain maildir: the same _tmp/_, _new/_ and _cur/_ directories, and the same flags in file names. Only the folder layout differs.

Use a _maildirpp://_ account when the mail on disk was written by such a server, or by a program configured for its layout, for example **mbsync**(1) with _SubFolders Maildir++_.

A minimal account:

```
[Local]
source   = maildirpp://~/Maildir
outgoing = sendmail:///usr/sbin/sendmail
from     = Me <me@example.com>
```

Basic Maildir++ configuration may be done interactively with the **:new-account** command.

## Structure

The **source** directory is itself a maildir, and holds the _INBOX_. Every other folder is a maildir directly under it, named with a leading dot; dots separate the levels of nested folders:

```
~/Maildir/{cur,new,tmp}               -> INBOX
~/Maildir/.Sent/{cur,new,tmp}         -> Sent
~/Maildir/.Lists/{cur,new,tmp}        -> Lists
~/Maildir/.Lists.go/{cur,new,tmp}     -> Lists/go
```

All folders sit side by side, never inside each other. Compare with the _maildir://_ layout, where _INBOX_ is an ordinary subdirectory and nested folders are nested directories.

## How skua uses it

- **Folders:**
  the **source** directory is _INBOX_. Its subdirectories starting with
  a dot are the other folders, each dot after the first read as _/_.
  Subdirectories without a leading dot are ignored, and so is any
  directory lacking _tmp/_, _new/_ or _cur/_.

- **Folder names:**
  skua shows and accepts _/_ between levels, as for every other
  source: **:mkdir** _Lists/rust_ creates _.Lists.rust_. A dot typed in
  a folder name is read back as a level separator, so avoid it.

- **Everything else:**
  new mail, flags, moving, copying and the header cache work as for
  _maildir://_, see [Maildir]({{< relref "/storage/maildir" >}}).

## Configuration

**source** = _maildirpp_://_\<path>_

The path to the Maildir++ root, the directory holding _INBOX_'s own _tmp/_, _new/_ and _cur/_. It must be either an absolute path prefixed by _/_ or a path relative to your home directory prefixed with **~**. For example:

```
source = maildirpp:///home/me/Maildir

source = maildirpp://~/Maildir
```

All other options (**cache-headers**, **cache-verify**, **check-mail-cmd** and **check-mail-timeout**) are those of [Maildir]({{< relref "/storage/maildir" >}}). A Maildir++ account can also fetch mail over [POP3]({{< relref "/protocols/pop3" >}}); **pop3-folder** names its folder with _/_, as everywhere else.
