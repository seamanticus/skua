---
title: "mbox"
description: "Reading local mbox files."
weight: 4
---

## Synopsis

skua implements the mbox file format, specifically the "mboxo" variant.

In addition to static configuration in _accounts.conf_, an _mbox:_ URL can be given as a command-line argument (see skua(1)).

Mailboxes created via _mbox:_ exist only in memory.  An mbox file is effectively opened read-only; changes (including creating and deleting messages) are not written back to the file.

## Configuration

The following mbox-specific options are available:

**source** = _mbox_:_\<path>_

The **source** indicates the path to a single mbox file or to a directory containing any number of mbox files with the _mbox_ extension.

The remainder of the URL following _mbox:_ must be either an absolute path prefixed by _/_ or a path relative to your home directory prefixed with **~**. For example:

```
source = mbox:/home/me/mail/archive.mbox

source = mbox:~/mail/archive.mbox
```

## See also

- [skua]({{< relref "/usage/skua" >}})
- [accounts]({{< relref "/configuration/accounts" >}})
- [smtp]({{< relref "/backends/smtp" >}})
