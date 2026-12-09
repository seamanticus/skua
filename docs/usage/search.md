---
title: "Search"
description: "Search and filter syntax."
weight: 3
---

## Syntax

This syntax is common to all backends.

**:filter** [**-rubave**] [**-x** _\<flag>_] [**-X** _\<flag>_] [**-H** _\<header>:[\<value>]_] [**-f** _\<from>_] [**-t** _\<to>_] [**-c** _\<cc>_] [**-d** _\<start[..end]>_] [_\<terms>_...]\
**:search** [**-rubave**] [**-x** _\<flag>_] [**-X** _\<flag>_] [**-H** _\<header>:[\<value>]_] [**-f** _\<from>_] [**-t** _\<to>_] [**-c** _\<cc>_] [**-d** _\<start[..end]>_] [_\<terms>_...]

Searches the current folder for messages matching the given set of conditions.

**:filter** restricts the displayed messages to only the search results.

Each space separated term of _\<terms>_, if provided, is searched among subject lines unless **-b** or **-a** are provided. Terms are searched case-insensitively when all letters are lower-case, but case-sensitively if at least one letter is upper-case.

**-r**: Search for read messages

**-u**: Search for unread messages

- **-x** _\<flag>_, **-X** _\<flag>_: Restrict search to messages with or without _\<flag>_:
  Use **-x** to search for messages with the flag set.
  Use **-X** to search for messages without the flag set.

```
Possible values are:
	seen
		Read messages
	answered
		Replied messages
	forwarded
		Forwarded messages
	flagged
		Flagged messages
	draft
		Draft messages
```

- **-H** _\<header>:[\<value>]_::
  Search in the headers of the messages for a specific _\<header>_ that matches _\<value>_,
  _\<value>_ can be omitted to only search for a _\<header>_.
  If either the _\<header>_ or the _\<value>_ contain a space then the whole argument needs
  to be escaped with quotes, note: spaces around _\<value>_ are trimmed.

**-b**: Search in the body of the messages

**-a**: Search in the entire text of the messages

**-v**: Exclude messages which match this search

- **-e**: Instruct the backend to use a custom search extension:
  (such as X-GM-EXT-1 if available). Search terms are expected
  in _\<terms>_; other flags will be ignored.

**-f** _\<from>_: Search for messages from _\<from>_

**-t** _\<to>_: Search for messages to _\<to>_

**-c** _\<cc>_: Search for messages cc'ed to _\<cc>_

- **-d** _\<since[..until]>_::
  Search for messages within a particular date range between
  _since_ and _until_, excluding the latter (in mathematical
  notation: search for messages in the [_since_, _until_)
  interval). _until_ can be omitted to only search for _\<since>_
  to present.

```
Spaces and underscores are allowed in relative dates to improve
readability.

YYYY-MM-DD

today, yesterday

(this|last) (year|month|week)

Weekdays, Monthnames
	Can also be abbreviated, so Monday..Tuesday can be written
	as Mon..Tue and February..March as Feb..Mar.

<N> (y[ear]|m[onth]|w[eek]|d[ay])
	<N> is a positive integer that represents the number
	of time units in the past. Multiple relative terms
	can be accumulated. The units can also be abbreviated
	by a single letter such that yesterday would
	correspond to 1d (equivalent to 1 day or 1_day)
	and 8 days ago would be either 1w1d or 8d.
```

## Custom IMAP extensions

The Gmail IMAP extension (X-GM-EXT-1) can be used for searching and filtering. To use this custom extension, make sure it is activated (see [imap]({{< relref "/backends/imap" >}})) and use the extension **-e** flag in your **:filter** or **:search** commands.

Example:

```
:filter -e filename:pdf from:bob
:filter -e has:attachment newer_than:2d

:search -e is:read is:starred
:search -e list:~rjarry/aerc-devel@lists.sr.ht
```

## See also

- [skua]({{< relref "/usage/skua" >}})
- [config]({{< relref "/configuration/config" >}})
