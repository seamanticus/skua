---
title: "sendmail"
description: "Sending mail through a local sendmail command."
weight: 6
---

## Synopsis

skua can defer to sendmail for the delivery of outgoing messages.

## Configuration

Basic sendmail configuration may be done interactively with the **:new-account** command.

In _accounts.conf_ (see [accounts]({{< relref "/configuration/accounts" >}})), the following sendmail-specific options are available:

**outgoing** = _\</path/to/sendmail>_

This should be set to the path to the sendmail binary you wish to use, which is generally _/usr/sbin/sendmail_. skua will execute it with a list of recipients on the command line and pipe the message to deliver to stdin.

## See also

- [skua]({{< relref "/usage/skua" >}})
- [accounts]({{< relref "/configuration/accounts" >}})
