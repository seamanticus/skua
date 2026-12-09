---
title: "skua"
description: "Command line, environment and every command."
weight: 1
---

## Synopsis

**skua** [**-h**] [**-v**] [**-a** _\<name>_] [**-C** _\<file>_] [**-A** _\<file>_] [**-B** _\<file>_] [**-I**] [**mailto:**_<...>_ | **mbox:**_\<file>_ | :_\<command...>_]

For the basic keys, use **:help keys** (or press **?**) from skua, or read [Keyboard Shortcuts]({{< relref "/usage/shortcuts" >}}).

## Options

**-h**, **--help**

Show skua usage help and exit.

**-v**, **--version**

Print the installed version of skua and exit.

**-a** _\<name>_\
**--account** _\<name>_

Load only the named account, as opposed to all configured accounts. It can also be a comma separated list of names. This option may be specified multiple times. The account order will be preserved.

**-C** _\</path/to/skua.conf>_\
**--skua-conf** _\</path/to/skua.conf>_

Instead of using _$XDG_CONFIG_HOME/skua/skua.conf_ use the file at the specified path for configuring skua.

**-A** _\</path/to/accounts.conf>_\
**--accounts-conf** _\</path/to/accounts.conf>_

Instead of using _$XDG_CONFIG_HOME/skua/accounts.conf_ use the file at the specified path for configuring accounts.

**-B** _\</path/to/keybindings.conf>_\
**--keybindings-conf** _\</path/to/keybindings.conf>_

Instead of using _$XDG_CONFIG_HOME/skua/keybindings.conf_ use the file at the specified path for configuring key bindings.

**-I**, **--no-ipc**

Run commands (**mailto:**_..._, **:**_\<command...>_, **mbox:**_\<file>_) directly in this instance rather than over IPC in an existing skua instance. Also disable creation of an IPC server for subsequent skua instances to communicate with this one. Refused while another skua is running.

Only one skua runs at a time per user: it holds a lock on _$XDG_RUNTIME_DIR/skua.lock_, next to the IPC socket, until it exits. A second **skua** exits with an error, or passes its **mailto:**, **mbox:** or **:**_\<command>_ to the running one over IPC. The lock is released when the process ends, crashes included.

**mailto:**_address[,address][?query[&query]]_

Open the composer with the address(es) in the To field. These addresses must not be percent encoded.

If skua is already running (and IPC is not disabled), the composer is started in that instance; otherwise a new instance is started with the composer.

The following (optional) query parameters are supported:

| **Query** | **Description** |
|---|---|
| _subject=\<text>_ | Subject line will be completed with the _\<text>_ |
| _body=\<text>_ | Message body will be completed with the _\<text>_ |
| _cc=\<address>[,\<address>]_ | Cc header will be completed with the list of addresses |
| _bcc=\<address>[,\<address>]_ | Bcc header will be completed with the list of addresses |
| _in-reply-to=\<message-id>_ | In-reply-to header will be set to the message id |
| _account=\<accountname>_ | Specify the account (must be in _accounts.conf_; default is the selected account) |
| _template=\<template-file>_ | Template sets the template file for creating the message |

Note that reserved characters in the queries must be percent encoded.

**:**_\<command...>_

Run a skua-internal command as you would in Ex-Mode. See **RUNTIME COMMANDS** below.

The command to be executed and its arguments can either be passed as separate arguments in the shell (e.g., _skua :cmd arg1 arg2_) or as a single argument in the shell (e.g., _skua ":cmd arg1 arg2"_). In the former case, skua may add quotes to the command before it is parsed in an attempt to preserve arguments containing spaces and other special characters. In the latter case, skua will parse the command verbatim, as if it had been typed directly on skua's command line. This latter form can be helpful for commands that don't interpret quotes in their arguments.

If skua is already running (and IPC is not disabled), the command is run in that instance; otherwise a new instance is started with the command.

**mbox:**_\<file>_

Open the specified mbox file as a virtual temporary account.

If skua is already running (and IPC is not disabled), the file is opened in that instance; otherwise a new instance is started with the file.

## IPC

When **mailto:**, **:**_\<command...>_ or **mbox:** is handed over to a running skua instance, the command runs in that instance as if it had been typed there, and an error is printed by the calling **skua** process as _response: \<error>_. Errors are also written to the log of the running instance.

The running instance may be busy waiting for a process it started (a hook, a filter, a template **exec**, ...). To avoid waiting forever, the calling **skua** only waits for the result of a command once the running instance has started it. If the command is not started in time (see **SKUA_IPC_TIMEOUT**), the calling **skua** prints _response: skua is busy; the command was queued and its result will be shown in skua_ and returns. The command still runs, and its error, if any, is shown in the status line of the running instance and written to its log.

### Environment

**SKUA_IPC_NOWAIT**

Set to _1_ by skua in the environment of every process it starts (hooks, filters, the editor, **:terminal**, **:exec**, **:pipe**, ...). When it is set to any non-empty value, the calling **skua** does not wait for the result: it returns as soon as the command is queued and prints nothing. The error, if any, is shown in the status line of the running instance and written to its log. This prevents a deadlock when the running instance is waiting for the very process that runs **skua :**_\<command>_.

Unset it (e.g. _env -u SKUA_IPC_NOWAIT skua :cmd_) to get the error printed in a terminal started by skua. Doing so from a hook or any process skua waits for falls back to **SKUA_IPC_TIMEOUT**.

Setting it in your own shell makes every **skua** IPC call return without printing errors.

**SKUA_IPC_TIMEOUT**

Read by the running instance when it starts its IPC server. How long a calling **skua** is kept waiting for its command to be started before it gets the _queued_ response above. The value is a positive duration with a unit, such as _500ms_, _2s_ or _1m_. When it is unset or empty the default is used; an invalid or non-positive value is ignored with a warning in the log. Changing it requires restarting skua.

Default: _2s_

## Runtime commands

To execute a command, press **:** to bring up the command interface. Commands may also be bound to keys, see [keybindings.conf]({{< relref "/configuration/keybindings" >}}) for details. In some contexts, such as the terminal emulator, **\<c-x>** is used to bring up the command interface.

Different commands work in different contexts, depending on the kind of tab you have selected.

Dynamic arguments are expanded following [templates]({{< relref "/configuration/templates" >}}) depending on the context. For example, if you have a message selected, the following command:

```
:filter -f "{{index (.From | emails) 0}}"
```

Will filter all messages sent by the same sender.

Skua stores a history of commands, which can be cycled through in command mode. Pressing the up key cycles backwards in history, while pressing down cycles forwards.

### Global commands

These commands work in any context.

#### :cd

**:cd** _\<directory>_

Changes skua's current working directory.

#### :change-tab, :ct

**:change-tab** [**+**|**-**]_\<tab name or index>_\
**:ct** [**+**|**-**]_\<tab name or index>_

Changes the focus to the tab with the given name. If a number is given, it's treated as an index. If the number is prepended with **+** or **-**, the number is interpreted as a delta from the selected tab. If only a **-** is given, changes the focus to the previously selected tab.

#### :choose

**:choose** **-o** _\<key>_ _\<text>_ _\<command>_ [**-o** _\<key>_ _\<text>_ _\<command>_]...

Prompts the user to choose from various options.

#### :echo

**:echo** _\<string>_

Resolve templates in _\<string>_ and print it.

#### :eml, :preview

**:eml** [_\<path>_]\
**:preview** [_\<path>_]

Opens an eml file and displays the message in the message viewer.

Can also be used in the message viewer to open an rfc822 attachment or in the composer to preview the message.

#### :exec

**:exec** _\<command>_

Executes an arbitrary command in the background. Skua will set the environment variables **$account** and **$folder** when the command is executed from an Account tab or an opened message.

Note: commands executed in this way are not executed with the shell.

#### :help, :man

**:help** _\<topic>_\
**:man** _\<topic>_

Display a documentation page in the embedded terminal, without the website front matter, in the **[viewer].pager** (or _$PAGER_, or _less_). The topic is the page name: _skua_, _shortcuts_, _config_, _accounts_, _imap_ and so on; press \<Tab> to list them.

**:help** **keys**\
**:man** **keys**

Open the [Keyboard Shortcuts]({{< relref "/usage/shortcuts" >}}) page, the same as **:help** _shortcuts_.

#### :menu

**:menu** [**-c** _"\<shell-cmd>"_] [**-e**] [**-b**] [**-a**] [**-d**] [**-l**] [**-t** _"\<title>"_]
_\<skua-cmd ...>_

Opens a popover dialog running _sh -c "\<shell-cmd>"_ (if not specified **[general].default-menu-cmd** will be used). When the command exits, all lines printed on its standard output will be appended to _\<skua-cmd ...>_ and executed as a standard skua command like **xargs**(1) would do when used in a shell. A colon (**:**) prefix is supported for _\<skua-cmd ...>_ but is not required.

**:menu** can be used without an external program by setting _\<shell-cmd>_ to _-_. This also acts as a fallback in case where no _\<shell-cmd>_ was specified at all or the executable in the _\<shell-cmd>_ was not found.

- **-c** _"\<shell-cmd>"_:
  Override **[general].default-menu-cmd**. See [config]({{< relref "/configuration/config" >}}) for
  more details.

**-e**: Stop executing commands on the first error.

**-b**: Do **NOT** spawn the popover dialog. Start the commands in the background (**NOT** in a virtual terminal). Use this if _\<shell-cmd>_ is a graphical application that does not need a terminal.

**-t**: Override the dialog title (otherwise derived from _\<shell-cmd>_)

- _\<shell-cmd>_ may be fed with input text using the following flags::
  **-a**: All account names, one per line. E.g.:

```
'<account>' LF
```

```
-d: All current account directory names, one per line. E.g.:

	'<directory>' LF

-ad: All directories of all accounts, one per line. E.g.:

	'<account>' '<directory>' LF

-l: All links extracted from the current message.

Quotes may be added by skua when either tokens contain special
characters. The quotes should be preserved for <skua-cmd ...>.
```

Examples:

```
:menu -adc fzf :cf -a
:menu -c 'fzf --multi' :attach
:menu -dc 'fzf --multi' :cp
:menu -bc 'dmenu -l 20' :cf
:menu -c 'ranger --choosefiles=%f' :attach
:menu -lc fzf :open-link
```

This may also be used in key bindings (see [keybindings.conf]({{< relref "/configuration/keybindings" >}})):

```
<C-p> = :menu -adc fzf :cf -a<Enter>
```

#### :move-tab

**:move-tab** [_+_|_-_]_\<index>_

Moves the selected tab to the given index. If _+_ or _-_ is specified, the number is interpreted as a delta from the selected tab.

#### :new-account

**:new-account** [**-t**]

Start the new account wizard.

**-t**: Create a temporary account. Do not modify _accounts.conf_.

#### :pin-tab

**:pin-tab**

Moves the current tab to the left of all non-pinned tabs and displays the **pinned-tab-marker** (default: _`_) to the left of the tab title.

#### :prev-tab, :next-tab

**:prev-tab** [_\<n>_]\
**:next-tab** [_\<n>_]

Cycles to the previous or next tab in the list, repeating _\<n>_ times (default: _1_).

#### :prompt

**:prompt** _\<prompt>_ _\<command>..._

Displays the prompt on the status bar, waits for user input, then appends that input as the last argument to the command and executes it. The input is passed as one argument to the command, unless it is empty, in which case no extra argument is added.

#### :pwd

**:pwd**

Displays skua's current working directory in the status bar.

#### :quit, :exit, :q

**:quit** [**-f**]\
**:exit** [**-f**]\
**:q**    [**-f**]

Exits skua. If a task is being performed that should not be interrupted (like sending a message), a normal quit call might fail. In this case, closing skua can be forced with the **-f** option.

#### :redraw

**:redraw**

Force a full redraw of the screen.

#### :reload

**:reload** [**-B**] [**-C**] [**-s** _\<theme>_]

Hot-reloads the config files for the key bindings and general **skua** config. Reloading of the account config file is not supported.

If no flags are provided, _keybindings.conf_, _skua.conf_, and the current theme will all be reloaded.

**-B**: Reload _keybindings.conf_.

**-C**: Reload _skua.conf_.

- **-s** _\<theme>_:
  Load the specified theme.

Sending the **SIGHUP** signal to the **skua** process will cause **:reload** to be performed (with no flags).

#### :repeat

**:repeat**

Repeats skua's previously executed command when you last pressed **:**.

#### :send-keys

**:send-keys** _\<keystrokes>_

Send keystrokes to the currently visible terminal, if any. Can be used to control embedded editors to save drafts or quit in a safe manner.

Here's an example of quitting a Vim-like editor:

```
:send-keys <Esc>:wq!<Enter>
```

Note: when used in _keybindings.conf_ (see [keybindings.conf]({{< relref "/configuration/keybindings" >}})), angle brackets need to be escaped in order to make their way to the command:

```
<C-q> = :send-keys \\<Esc\\>:wq!\\<Enter\\><Enter>
```

This way the _\<Esc>_ and the first _\<Enter>_ keystrokes are passed to **:send-keys**, while the last _\<Enter>_ keystroke is executed directly, committing the **:send-keys** command's execution.

#### :suspend

**:suspend**

Suspends the skua process. Some ongoing connections may be terminated.

#### :term, :terminal

**:term** [_\<command>..._]\
**:terminal** [_\<command>..._]

Opens a new terminal tab with a shell running in the current working directory, or the specified command.

#### :theme

**:theme** [_\<name>_]

Without a name, opens a bar on the right listing every theme, built in or found in **theme-dirs**, by name and whether it is dark or light. The interface takes the highlighted theme as you move through the list, so each one is previewed in place; typing filters the list. **\<Enter>** keeps the highlighted theme, **\<Esc>** goes back to the theme you had.

With a name, switches to that theme directly; **\<Tab>** completes the names.

Either way, the chosen theme is written to the **theme** option in the **[ui]** section of _skua.conf_: an existing **theme** line there is replaced, otherwise one is added. The rest of the file is kept as written. Messages that are open are filtered again, so the message bodies take the new colours too.

The preview changes the colours skua draws itself. A theme set for an account in a **[ui:account=...]** section still wins in that account, and programs in an embedded terminal, such as the editor or **:term**, keep the terminal's own colours.

#### :unpin-tab

**:unpin-tab**

Removes the **pinned-tab-marker** from the current tab and returns the tab to its previous location.

#### :version

**:version**

Displays the version of the running skua instance.

#### :z

**:z** _\<directory or zoxide query>_

Changes skua's current working directory using zoxide. If zoxide is not on **$PATH**, the command will not be registered.

### Message commands

These commands are valid in any context that has a selected message (e.g. the message list, the message in the message viewer, etc).

#### :accept

**:accept** [**-e**|**-E**] [**-s**]

Accepts an iCalendar meeting invitation. This opens a compose window with a specially crafted attachment. Sending the email will let the inviter know that you accepted and will likely update their calendar as well. This will NOT add the meeting to your own calendar, that must be done as a separate manual step (e.g. by piping the text/calendar part to an appropriate script).

**-e**: Forces **[compose].edit-headers** = _true_ for this message only.

**-E**: Forces **[compose].edit-headers** = _false_ for this message only.

**-s**: Skips the editor and goes directly to the review screen.

#### :accept-tentative

**:accept-tentative** [**-e**|**-E**] [**-s**]

Accepts an iCalendar meeting invitation tentatively.

**-e**: Forces **[compose].edit-headers** = _true_ for this message only.

**-E**: Forces **[compose].edit-headers** = _false_ for this message only.

**-s**: Skips the editor and goes directly to the review screen.

#### :archive

**:archive** _\<scheme>_

Moves the selected message to the archive. The available schemes are:

_flat_: No special structure, all messages in the archive directory

_year_: Messages are stored in folders per year

_month_: Messages are stored in folders per year and subfolders per month

#### :copy, :cp

**:copy** [**-dp**] [**-a** _\<account>_] _\<folder>_\
**:cp** [**-dp**] [**-a** _\<account>_] _\<folder>_

Copies the selected message(s) to _\<folder>_.

**-d**: Decrypt the message before copying.

**-p**: Create _\<folder>_ if it does not exist.

**-a**: Copy to _\<folder>_ of _\<account>_. If _\<folder>_ does not exist, it will be created whether or not **-p** is used.

#### :decline

**:decline** [**-e**|**-E**] [**-s**]

Declines an iCalendar meeting invitation.

**-e**: Forces **[compose].edit-headers** = _true_ for this message only.

**-E**: Forces **[compose].edit-headers** = _false_ for this message only.

**-s**: Skips the editor and goes directly to the review screen.

#### :delete, :delete-message

**:delete**\
**:delete-message**

Deletes the selected message.

#### :envelope

**:envelope** [**-h**] [**-s** _\<format-specifier>_]

Opens the message envelope in a dialog popup.

**-h**: Show all header fields

- **-s** _\<format-specifier>_:
  User-defined format specifier requiring two _%s_ for the key and
  value strings. Default format: _%-20.20s: %s_

#### :flag

**:flag** [**-t**] [**-a**] [**-f**] [**-x** _\<flag>_]

Sets (enables) a certain flag on the marked or selected messages.

**-t**: Toggle the flag instead of setting (enabling) it.

**-a**: Mark message as answered/unanswered.

**-f**: Mark message as forwarded/not-forwarded.

- **-x** _\<flag>_: Mark message with specific flag.:
  The available flags are (adapted from RFC 3501, section 2.3.2):

```
seen
	Message has been read
answered
	Message has been answered
forwarded
	Message has been forwarded
flagged
	Message is flagged for urgent/special attention
draft
	Message is a draft
```

(Arbitrary IMAP keyword flags are managed using **:modify-labels** / **:tag**.)

#### :forward

**:forward** [**-A**|**-F**] [**-T** _\<template-file>_] [**-x** _\<account>_] [**-e**|**-E**] [**-s**] [_\<address>_...]

Opens the composer to forward the selected message to another recipient.

**-A**: Forward the message and all attachments.

**-F**: Forward the full message as an RFC 2822 attachment.

- **-T** _\<template-file>_:
  Use the specified template file for creating the initial
  message body. Unless **-F** is specified, this defaults to what
  is set as **forwards** in the **[templates]** section of
  _skua.conf_.

- **-x**: _\<account>_:
  Forward with the specified account instead of the current one.

**-e**: Forces **[compose].edit-headers** = _true_ for this message only.

**-E**: Forces **[compose].edit-headers** = _false_ for this message only.

**-s**: Skips the editor and goes directly to the review screen.

#### :modify-labels, :tag

**:modify-labels** [_+_|_-_|_!_]_\<label>_...\
**:tag** [_+_|_-_|_!_]_\<label>_...

Modify message labels (e.g. IMAP keywords, GMail or Proton labels). Labels prefixed with a **+** are added, those prefixed with a **-** are removed and those prefixed with a **!** are toggled (toggling is not supported for IMAP, GMail nor Proton). As a convenience, labels without either operand add the specified label.

Example: add _inbox_ and _unread_ labels, remove _spam_ label.

```
:modify-labels +inbox -spam unread
```

#### :move, :mv

**:move** [**-p**] [**-a** _\<account>_] _\<folder>_\
**:mv** [**-p**] [**-a** _\<account>_] _\<folder>_

Moves the selected message(s) to _\<folder>_.

**-p**: Create _\<folder>_ if it does not exist.

**-a**: Move to _\<folder>_ of _\<account>_. If _\<folder>_ does not exist, it will be created whether or not **-p** is used.

#### :patch

**:patch** _\<args ...>_

Patch management sub-commands. See [patch]({{< relref "/usage/patch" >}}) for more details.

#### :pipe

**:pipe** [**-bdmps**] _\<cmd>_

Downloads and pipes the selected message into the given shell command (executed with _sh -c "\<cmd>"_), and opens a new terminal tab to show the result. By default, the selected message part is used in the message viewer and the full message is used in the message list. In the compose review mode, pipes the composed message that is about to be sent.

Operates on multiple messages when they are marked. When piping multiple messages, skua will write them with mbox format separators.

**-b**: Run the command in the background instead of opening a terminal tab

**-d**: Pipe the (full) message but decrypt it first.

**-m**: Pipe the full message

**-p**: Pipe just the selected message part, if applicable

**-s**: Silently close the terminal tab after the command is completed

This can be used to apply patch series with git:

```
:pipe -m git am -3
```

When at least one marked message subject matches a patch series (e.g. _[PATCH X/Y]_), all marked messages will be sorted by subject to ensure that the patches are applied in order.

#### :read

**:read** [**-t**]

Marks the marked or selected messages as read.

**-t**: Toggle the messages between read and unread.

#### :recall

**:recall** [**-f**] [**-e**|**-E**] [**-s**]

Opens the selected message for re-editing. Messages can only be recalled from the postpone directory.

**-f**: Open the message for re-editing even if it is not in the postpone directory. Skua remembers the folder, so the further **:postpone** call will save the message back there.

**-e**: Forces **[compose].edit-headers** = _true_ for this message only.

**-E**: Forces **[compose].edit-headers** = _false_ for this message only.

**-s**: Skips the editor and goes directly to the review screen.

Original recalled messages are deleted if they are sent or postponed again. In both cases you have another copy of the message somewhere. Otherwise the recalled message is left intact. This happens if the recalled message is discarded after editing. It can be deleted with **:rm** if it is not needed.

#### :reply

**:reply** [**-acflqs**] [**-T** _\<template-file>_] [**-A** _\<account>_] [**-e**|**-E**]

Opens the composer to reply to the selected message.

**-a**: Reply all

**-c**: Close the view tab when replying. If the reply is not sent, reopen the view tab.

**-f**: Reply to all addresses in From and Reply-To headers.

**-l**: Reply to the mailing list in **List-Post** header.

**-q**: Insert a quoted version of the selected message into the reply editor. This defaults to what is set as **quoted-reply** in the **[templates]** section of _skua.conf_.

**-s**: Skip opening the text editor and go directly to the review screen.

- **-T** _\<template-file>_:
  Use the specified template file for creating the initial
  message body.

- **-A** _\<account>_:
  Reply with the specified account instead of the current one.

**-e**: Forces **[compose].edit-headers** = _true_ for this message only.

**-E**: Forces **[compose].edit-headers** = _false_ for this message only.

#### :unflag

**:unflag** [**-t**] [**-a**] [**-f**] [**-x** _\<flag>_]

Operates exactly like **:flag**, defaulting to unsetting (disabling) flags.

#### :unread

**:unread** [**-t**]

Marks the marked or selected messages as unread.

**-t**: Toggle the messages between read and unread.

#### :unsubscribe

**:unsubscribe** [**-e**|**-E**] [**-s**]

Attempt to automatically unsubscribe the user from the mailing list through use of the List-Unsubscribe header. If supported, skua may open a compose window pre-filled with the unsubscribe information or open the unsubscribe URL in a web browser.

**-e**: Forces **[compose].edit-headers** = _true_ for this message only.

**-E**: Forces **[compose].edit-headers** = _false_ for this message only.

**-s**: Skips the editor and goes directly to the review screen.

### Message list commands

#### :align

**:align** _top|center|bottom_

Aligns the selected message. The available positions are:

_top_: Top of the message list.\
_center_: Center of the message list.\
_bottom_: Bottom of the message list.

#### :bounce, :resend

**:bounce** [**-A** _\<account>_] _\<address>_ [_\<address>_...]\
**:resend** [**-A** _\<account>_] _\<address>_ [_\<address>_...]

Bounce the selected message or all marked messages to the specified addresses, optionally using the specified account. This forwards the message while preserving all the existing headers. The new sender (**From**), date (**Date**), **Message-ID** and recipients (**To**) are prepended to the headers with the **Resent-** prefix. For more information please refer to section 3.6.6 of RFC 2822. Note that the bounced message is not copied over to the **sent** folder.

Also please note that some providers (notably for instance Microsoft's O365) do not allow sending messages with the **From** header not matching any of the account's identities (even if **Resent-From** matches some).

#### :cf

**:cf** [**-a** _\<account>_] _\<folder>_

Change the folder shown in the message list to _\<folder>_.

- **-a** _\<account>_:
  Change to _\<folder>_ of _\<account>_ and focus its corresponding
  tab.

#### :check-mail

**:check-mail**

Check for new mail on the selected account. Non-IMAP backends require check-mail-cmd to be set in order for skua to initiate a check for new mail. Issuing a manual **:check-mail** command will reset the timer for automatic checking.

#### :clear

**:clear** [**-s**]

Clears the current search or filter criteria.

By default, the selected message will be kept. To clear the selected message and move cursor to the top of the message list, use the **-s** flag.

**-s**: Selects the message at the top of the message list after clearing.

#### :compose

**:compose** [**-H** _"\<header>: \<value>"_] [**-T** _\<template-file>_] [**-e**|**-E**] [**-s**] [_\<body>_]

Open the compose window to send a new email. The new email will be sent with the current account's outgoing transport configuration. For details on configuring outgoing mail delivery consult [accounts]({{< relref "/configuration/accounts" >}}).

- **-H** _"\<header>: \<value>"_:
  Add the specified header to the message, e.g:

```
:compose -H "X-Custom: custom value"
```

- **-T** _\<template-file>_:
  Use the specified template file for creating the initial
  message body.

**-e**: Forces **[compose].edit-headers** = _true_ for this message only.

**-E**: Forces **[compose].edit-headers** = _false_ for this message only.

**-s**: Skips the editor and goes directly to the review screen.

_\<body>_: The initial message body.

#### :disconnect, :connect

**:disconnect**\
**:connect**

Disconnect or reconnect the current account. This only applies to certain email sources.

#### :expand-folder, :collapse-folder, :toggle-folder

**:expand-folder** [_\<folder>_]\
**:collapse-folder** [_\<folder>_]\
**:toggle-folder** [_\<folder>_]

Expands, collapses, or toggles a folder when the directory tree is enabled. If no _\<folder>_ argument is specified, the currently selected folder is acted upon.

#### :export-mbox

**:export-mbox** _\<file>_

Exports messages in the current folder to an mbox file. If there are marked messages in the folder, only the marked ones are exported. Otherwise the whole folder is exported.

#### :filter

**:filter** [_\<options>_] _\<terms>_...

Similar to **:search**, but filters the displayed messages to only the search results. The search syntax is dependent on the underlying backend. Refer to [search]({{< relref "/usage/search" >}}) for details.

#### :fold, :unfold

**:fold** [**-at**]\
**:unfold** [**-at**]

Collapse or un-collapse the thread children of the selected message. If the toggle flag **-t** is set, the folded status is changed. If the **-a** flag is set, all threads in the current view are affected. Folded threads can be identified by `{{.Thread\*}}` template attributes in **[ui].index-columns**. See [config]({{< relref "/configuration/config" >}}) and [templates]({{< relref "/configuration/templates" >}}) for more details.

#### :hsplit, :split

**:hsplit** [[_+_|_-_]_\<n>_]
**:split** [[_+_|_-_]_\<n>_]

Creates a horizontal split, showing _\<n>_ messages and a message view below the message list. If a _+_ or _-_ is prepended, the message list size will grow or shrink accordingly. The split can be cleared by calling **:[h]split** _0_, or just **:[h]split**. The split can be toggled by calling split with the same (absolute) size repeatedly. For example, **:[h]split** _10_ will create a split. Calling **:[h]split** _10_ again will remove the split. If not specified, _\<n>_ is set to an estimation based on the user's terminal. Also see **:vsplit**.

#### :import-mbox

**:import-mbox** _\<path>_

Imports all messages from an (gzipped) mbox file to the current folder. _\<path>_ can either be a path to a file or an URL.

Examples:

```
:import-mbox ~/messages.mbox
:import-mbox https://lists.sr.ht/~rjarry/aerc-devel/patches/55634/mbox
:import-mbox https://lore.kernel.org/all/20190807155524.5112-1-steve.capper@arm.com/t.mbox.gz
```

#### :mkdir

**:mkdir** _\<name>_

Creates a new folder for this account and changes to that folder.

#### :next, :next-message, :prev, :prev-message

**:next** _\<n>_[_%_]\
**:next-message** _\<n>_[_%_]\
**:prev** _\<n>_[_%_]\
**:prev-message** _\<n>_[_%_]

Selects the next (or previous) message in the message list. If specified as a percentage, the percentage is applied to the number of messages shown on screen and the cursor advances that far.

#### :next-folder, :prev-folder

**:next-folder** [**-u**] _\<n>_\
**:prev-folder** [**-u**] _\<n>_

Cycles to the next (or previous) folder shown in the sidebar, repeated _\<n>_ times (default: _1_).

- **-u**:
  Cycles to the next (or previous) folder shown in the sidebar with unseen
  emails.

#### :next-result, :prev-result

**:next-result**\
**:prev-result**

Selects the next or previous search result.

#### :oauth2-login

**:oauth2-login** [**-d**]

Authorize the current account with the OAuth2 provider configured in its **source** or **outgoing** URI (see [imap]({{< relref "/protocols/imap" >}})) and store the refresh token with **oauth2-encrypt-cmd** (see [accounts]({{< relref "/configuration/accounts" >}})). Once authorization is complete, a disconnected account connects once. If the server rejects the login, the account stays disconnected until **:connect**.

By default, the provider's login page is opened in a web browser which redirects to a temporary listener on _127.0.0.1_.

**-d**: Use the device authorization flow instead: a URL and a code are displayed in the status line, to be entered in a web browser on any device. Not available for Gmail, whose default client cannot use this flow.

#### :recover

**:recover** [**-f**] [**-e**|**-E**] _\<file>_

Resume composing a message that was not sent nor postponed. The file may not contain header data unless **[compose].edit-headers** was enabled when originally composing the aborted message.

**-f**: Delete the _\<file>_ after opening the composer.

**-e**: Forces **[compose].edit-headers** = _true_ for this message only.

**-E**: Forces **[compose].edit-headers** = _false_ for this message only.

#### :rmdir

**:rmdir** [**-f**] [_\<folder>_]

Removes the folder _\<folder>_, or the current folder if not specified.

By default, it will fail if the directory is non-empty (see **-f**).

- **-f**:
  Remove the directory even if it contains messages.

Some programs that sync maildirs may recover deleted directories (e.g. **offlineimap**). These can either be specially configured to properly handle directory deletion, or special commands need to be run to delete directories (e.g. _offlineimap --delete-folder_).

It is possible, with a slow connection and the IMAP backend, that new messages arrive in the directory before they show up - using **:rmdir** at this moment would delete the directory and such new messages before the user sees them.

#### :search

**:search** [_\<options>_] _\<terms>_...

Searches the current folder for messages matching the given set of conditions.  The search syntax is dependent on the underlying backend. Refer to [search]({{< relref "/usage/search" >}}) for details.

#### :select, :select-message

**:select** _\<n>_\
**:select-message** _\<n>_

Selects the _\<n>_\th message in the message list (and scrolls it into view if necessary).

#### :sort

**:sort** [[**-r**] _\<criterion>_]...

Sorts the message list by the given criteria. **-r** sorts the immediately following criterion in reverse order.

Available criteria:

| **Criterion** | **Description** |
|---|---|
| _arrival_ | Date and time of the messages arrival |
| _cc_ | Addresses in the Cc field |
| _date_ | Date and time of the message |
| _from_ | Addresses in the From field |
| _read_ | Presence of the read flag |
| _flagged_ | Presence of the flagged flag |
| _size_ | Size of the message |
| _subject_ | Subject of the message |
| _to_ | Addresses in the To field |

#### :toggle-sidebar

**:toggle-sidebar**

Toggles the sidebar on or off.

#### :toggle-threads

**:toggle-threads**

Toggles between message threading and the normal message list.

#### :view, :view-message

**:view** [**-pb**]\
**:view-message** [**-pb**]

Opens the message viewer to display the selected message. If the peek flag **-p** is set, the message will not be marked as seen and ignores the **auto-mark-read** config. If the background flag **-b** is set, the message will be opened in a background tab.

#### :vsplit

**:vsplit** [[_+_|_-_]_\<n>_]

Creates a vertical split of the message list. The message list will be _\<n>_ columns wide, and a vertical message view will be shown to the right of the message list. If a _+_ or _-_ is prepended, the message list size will grow or shrink accordingly. The split can be cleared by calling **:vsplit** _0_, or just **:vsplit**. The split can be toggled by calling split with the same (absolute) size repeatedly. For example, **:vsplit** _10_ will create a split. Calling **:vsplit** _10_ again will remove the split. If not specified, _\<n>_ is set to an estimation based on the user's terminal. Also see **:split**.

### Message view commands

#### :close

**:close**

Closes the message viewer.

#### :copy-link

**:copy-link** _\<url>_

Copy the specified URL to the system clipboard. This uses the OSC52 escape sequence which must be supported by the terminal.

#### :mark

**:mark** [**-atuUvVTsr**] _\<filter>_

Marks messages. Commands will execute on all marked messages instead of the highlighted one if applicable. The flags below can be combined as needed. The existence of a filter implies **-a** unless **-T** has been specified.

**-a**: Apply to all messages in the current folder

**-t**: toggle the mark state instead of marking a message

**-v**: Enter / leave visual mark mode

**-V**: Same as **-v** but does not clear existing selection

**-T**: Marks the displayed message thread of the selected message.

**-s**: apply the filter to the From: header (does not work with **-v** or **-V**)

**-r**: apply the filter to the To:, Cc:, Bcc: headers (does not work with **-v** or **-V**)

**-u**: mark unread messages. Can be combined with other filters.

**-U**: mark read messages. Can be combined with other filters.

#### :next, :prev

**:next** _\<n>_[_%_]\
**:prev** _\<n>_[_%_]

Selects the next (or previous) message in the message list. If specified as a percentage, the percentage is applied to the number of messages shown on screen and the cursor advances that far.

#### :next-part, :prev-part

**:next-part**\
**:prev-part**

Cycles between message parts being shown. The list of message parts is shown at the bottom of the message viewer.

#### :open

**:open** [**-d**] [_\<args...>_]

Saves the current message part to a temporary file, then opens it. If no arguments are provided, it will open the current MIME part with the matching command in the **[openers]** section of _skua.conf_. When no match is found in **[openers]**, it falls back to the default system handler.

**-d**: Delete the temporary file after the opener exits

When arguments are provided:

- The first argument must be the program to open the message part with. Subsequent args are passed to that program.
- _{}_ will be expanded as the temporary filename to be opened. If it is not encountered in the arguments, the temporary filename will be appended to the end of the command.

#### :open-link

**:open-link** _\<url>_ [_\<args...>_]

Open the specified URL with an external program. The opening logic is the same as for **:open** but the opener program will be looked up according to the URL scheme MIME type: _x-scheme-handler/\<scheme>_.

#### :remark

**:remark**

Re-select the last set of marked messages. Can be used to chain commands after a selection has been acted upon

#### :save

**:save** [**-fpaA**] _\<path>_

Saves the current message part to the given path. If the path is not an absolute path, **[general].default-save-path** from _skua.conf_ will be prepended to the path given. If path ends in a trailing slash or if a folder exists on disc or if **-a** is specified, skua assumes it to be a directory. When passed a directory **:save** infers the filename from the mail part if possible, or if that fails, uses _skua\_$DATE_.

**-f**: Overwrite the destination whether or not it exists

**-p**: Create any directories in the path that do not exist

**-a**: Save all attachments. Individual filenames cannot be specified.

**-A**: Same as **-a** but saves all the named parts, not just attachments.

#### :toggle-headers

**:toggle-headers**

Toggles the visibility of the message headers.

#### :toggle-key-passthrough

**:toggle-key-passthrough**

Enter or exit the **[view::passthrough]** key bindings context. See [keybindings.conf]({{< relref "/configuration/keybindings" >}}) for more details.

#### :unmark

**:unmark** [**-atTsr**] _\<filter>_

Unmarks messages. The flags below can be combined as needed. The existence of a filter implies **-a** unless **-T** has been specified.

**-a**: Apply to all messages in the current folder

**-t**: toggle the mark state instead of unmarking a message

**-T**: Marks the displayed message thread of the selected message.

**-s**: apply the filter to the From: header (does not work with **-v** or **-V**)

**-r**: apply the filter to the To:, Cc:, Bcc: headers (does not work with **-v** or **-V**)

### Message compose commands

#### :abort

**:abort**

Close the composer without sending, discarding the message in progress.

If the text editor exits with an error (e.g. **:cq** in **vim**(1)), the message is immediately discarded.

#### :attach

**:attach** _\<path>_\
**:attach** **-m** [_\<arg>_]\
**:attach** **-r** \<name> \<cmd>

Attaches the file at the given path to the email. The path can contain globbing syntax described at https://godocs.io/path/filepath#Match.

- **-m** [_\<arg>_]:
  Runs the **file-picker-cmd** to select files to be attached.
  Requires an argument when **file-picker-cmd** contains the _%s_ verb.

- **-r** \<name> \<cmd>:
  Runs the \<cmd>, reads its output and attaches it as \<name>. The
  attachment MIME type is derived from the \<name>'s extension.

#### :attach-key

**:attach-key**

Attaches the public key for the configured account to the email.

#### :cc, :bcc

**:cc** _\<addresses>_\
**:bcc** _\<addresses>_

Sets the Cc or Bcc header to the given addresses. If an editor for the header is not currently visible in the compose window, a new one will be added.

#### :detach

**:detach** [_\<path>_]

Detaches the file with the given path from the composed email. If no path is specified, detaches the first attachment instead. The path can contain globbing syntax described at https://godocs.io/path/filepath#Match.

#### :edit

**:edit** [**-e**|**-E**]

(Re-)opens your text editor to edit the message in progress. This will also allow editing the message headers. Only available from the review screen.

**-e**: Forces **[compose].edit-headers** = _true_ for this message only.

**-E**: Forces **[compose].edit-headers** = _false_ for this message only.

#### :encrypt

**:encrypt**

Encrypt the message to all recipients. If a key for a recipient cannot be found the message will not be encrypted.

#### :header

**:header** [**-f**] _\<name>_ [_\<value>_]
**:header** [**-d**] _\<name>_

Add a new email header to the compose window. If the header is already set and is not empty, **-f** must be used to overwrite its value.

**-f**: Overwrite any existing header.

**-d**: Remove the header instead of adding it.

#### :multipart

**:multipart** [**-d**] _\<mime/type>_

Converts the message to multipart/alternative and adds the specified _\<mime/type>_ part. Only the MIME types that are configured in the **[multipart-converters]** section of _skua.conf_ are supported and their related commands will be used to generate the alternate part.

- **-d**::
  Remove the specified alternative _\<mime/type>_ instead of
  adding it. If no alternative parts are left, make the message
  text/plain (i.e. not multipart/alternative).

#### :next-field, :prev-field

**:next-field**\
**:prev-field**

Cycles between input fields in the compose window. Only available when the text editor is visible and **[compose].edit-headers** = _false_.

#### :postpone

**:postpone** [**-t** _\<folder>_]

Saves the current state of the message to the **postpone** folder (from _accounts.conf_) for the current account by default. Only available from the review screen.

**-t**: Overrides the target folder for saving the message

If the message was force-recalled with **:recall -f** from a different folder, the **:postpone** command will save it back to that folder instead of the default **postpone** folder configured in settings. Use **-t** to override that or use **:mv** to move the saved message to a different folder.

#### :send

**:send** [**-a** _\<scheme>_] [**-t** _\<folder>_] [**-r**|**-R**] [**--dsn**]

Sends the message using this accounts default outgoing transport configuration. For details on configuring outgoing mail delivery consult [accounts]({{< relref "/configuration/accounts" >}}). Only available from the review screen.

**-a**: Archive the message being replied to. See **:archive** for schemes.

**-t**: Overrides the Copy-To folder for saving the message.

**-r**: Also save the sent message to the folder of the message being replied to.

**-R**: Do not save the sent message to the folder of the message being replied to (overrides **copy-to-replied** account setting).

**--dsn**: Request delivery status notification from the server. This will request notification on successful delivery, delayed delivery, and delivery failure.

#### :sign

**:sign**

Sign the message using the account's default key. If **pgp-key-id** is set in _accounts.conf_ (see [accounts]({{< relref "/configuration/accounts" >}})), it will be used in priority. Otherwise, the **From** header address will be used to look for a matching private key in the pgp keyring.

#### :switch-account

**:switch-account** _\<account-name>_\
**:switch-account** **-n**\
**:switch-account** **-p**

Switches the account. Can be used to switch to a specific account from its name or to cycle through accounts using the **-p** and **-n** flags.

**-p**: switch to previous account

**-n**: switch to next account

### Terminal commands

#### :close

**:close**

Closes the terminal.

## Logging

Skua does not log by default, but collecting log output can be useful for troubleshooting and reporting issues. Redirecting stdout when invoking skua will write log messages to that file:

$ skua > skua.log

Persistent logging can be configured via the **log-file** and **log-level** settings in _skua.conf_.
