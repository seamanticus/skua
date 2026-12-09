---
title: "Maildir"
description: "Local mail in maildir folders: layout, flags and options."
weight: 1
---

## Synopsis

Maildir is a way of storing mail on disk: one file per message, in a set of directories that several programs can read and write at once without locks. Mail fetched by **mbsync**(1), **offlineimap**(1), **getmail**(1), a local MDA such as **procmail**(1) or **maildrop**(1), or by skua itself over [POP3]({{< relref "/protocols/pop3" >}}), can be read with a _maildir://_ account.

A minimal account:

```
[Local]
source   = maildir://~/mail
outgoing = /usr/sbin/sendmail
from     = Me <me@example.com>
```

Basic Maildir configuration may be done interactively with the **:new-account** command.

## Structure

A maildir is a directory with three subdirectories:

- _tmp/_:
  Messages being written. A delivering program writes here first,
  then renames the finished file into _new/_, so a reader never sees
  half a message.

- _new/_:
  Delivered messages that no mail client has looked at yet.

- _cur/_:
  Messages a client has seen. Their state is kept in the file name.

A message's file name is a unique key, followed in _cur/_ by _:2,_ and its flags, in alphabetical order:

```
1712345678.M123P4567.host,S=2048:2,FS
```

| Flag | Meaning | In skua |
|---|---|---|
| _D_ | draft | draft |
| _F_ | flagged | flagged |
| _P_ | passed | forwarded |
| _R_ | replied | answered |
| _S_ | seen | read |
| _T_ | trashed | deleted |

The **source** of a _maildir://_ account is a directory of maildirs, not one maildir. Every directory under it that has _tmp/_, _new/_ and _cur/_ is a folder, named by its path; folders can nest:

```
~/mail/
    INBOX/{cur,new,tmp}
    Archive/{cur,new,tmp}
    Lists/{cur,new,tmp}
    Lists/go/{cur,new,tmp}       -> folder Lists/go
```

## How skua uses it

- **Folders:**
  listed by walking the **source** directory. **:mkdir** creates a
  maildir (mode 0700); **:rmdir** removes one.

- **New mail:**
  messages in _new/_ are moved to _cur/_ when skua lists the folders
  and on every **check-mail**, and are marked recent until their
  headers are first loaded. Mail delivered to the selected folder
  appears at once, through a file system watcher; other folders update
  on **check-mail**, when **check-mail-cmd** and **pop3-source** also
  fetch more.

- **Flags:**
  changing a flag renames the file, so other programs see it at once.

- **Moving and copying:**
  a move renames the file into the destination's _cur/_, a copy writes
  a new file. A move drops the _,U=\<n>_ that **mbsync** and
  **offlineimap** put in file names, so they do not mistake the moved
  message for the original.

- **Header cache:**
  sorting, threading and header searches read the cache instead of
  every message file (see **cache-headers** below). Flags are never
  cached, they come from the file names.

## Configuration

The following maildir-specific options are available. They apply to _maildirpp://_ accounts too, see [Maildir++]({{< relref "/storage/maildirpp" >}}).

**cache-headers** = _true_|_false_

Keep the headers needed to sort, thread and search (envelope, threading ids, size, date, and the raw _From_, _To_, _Cc_, _Subject_ and _Date_) in _$XDG_CACHE_HOME/skua/maildir/\<account>_, a database private to the user (mode 0700). Sorting, threading and searches on those headers then read no message file. A folder is loaded from the cache only when it is sorted, threaded or searched. The cache is rebuilt from the messages when it is missing, damaged or from another skua version: deleting it is always safe.

Default: _true_

**cache-verify** = _true_|_false_

Check the size and modification time of each message against the cache. Maildir messages never change once delivered, so this is only needed when a program edits message files in place. Costs a _stat_(2) per message.

Default: _false_

**check-mail-cmd** = _\<command>_

Command to run in conjunction with **check-mail** option. When **pop3-source** is also set (see [POP3]({{< relref "/protocols/pop3" >}})), the command runs after the POP3 fetch.

The command runs in its own process group, so it cannot read from skua's terminal: a program that tries is stopped by the system until the timeout. A passphrase it needs (e.g. **gpg** in **mpop**'s _passwordeval_) must come from a running agent or a graphical pinentry; or use **pop3-source** with **pop3-cred-cmd**, which prompts once at startup.

Example:
```
check-mail-cmd = mbsync -a
```

**check-mail-timeout** = _\<duration>_

Timeout for the **check-mail-cmd**. The command and the processes it started will be stopped if it does not complete in this interval and an error will be displayed. Increase from the default if repeated errors occur. Also the POP3 timeout when **pop3-timeout** is not set.

Default: 10s

**source** = _maildir_://_\<path>_

The **source** indicates the path to the directory containing your maildirs rather than one maildir specifically.

The path portion of the URL following _maildir://_ must be either an absolute path prefixed by _/_ or a path relative to your home directory prefixed with **~**. For example:

```
source = maildir:///home/me/mail

source = maildir://~/mail
```

For the Maildir++ layout, use _maildirpp://_ instead, see [Maildir++]({{< relref "/storage/maildirpp" >}}).

The POP3 options (**pop3-source** and the like) are described in [POP3]({{< relref "/protocols/pop3" >}}).
