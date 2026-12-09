---
title: "Themes"
description: "Colours and text attributes of the interface."
weight: 4
---

## Synopsis

skua uses a simple configuration syntax to configure the theme for its ui.

## Built-in themes

skua comes with 48 themes, compiled into the program. **:theme** lists and previews them, see [skua]({{< relref "/usage/skua" >}}). The default is _tokyo-night_. Each theme paints its own background, so skua looks the same whatever the terminal's colours. On a terminal with a translucent background, such as foot, **theme-background-alpha** in [skua.conf]({{< relref "/configuration/config" >}}) lets it show through.

A file in one of the **theme-dirs** (see [skua.conf]({{< relref "/configuration/config" >}})) replaces the built-in theme of the same name. To change a theme, copy it from the _themes_ directory of the source tree to _~/.config/skua/themes_ under a new name, and edit it.

Dark (36):

| Theme | Name | Origin and licence |
|---|---|---|
| Andromeda | `andromeda` | [MIT](https://github.com/EliverLara/Andromeda) |
| Atom One Dark | `atom-one-dark` | [MIT](https://github.com/atom/atom) |
| Ayu Dark | `ayu-dark` | [MIT](https://github.com/ayu-theme/ayu-colors) |
| Ayu Mirage | `ayu-mirage` | [MIT](https://github.com/ayu-theme/ayu-colors) |
| Bluloco Dark | `bluloco-dark` | [LGPL-3.0](https://github.com/uloco/theme-bluloco-dark) |
| Catppuccin Macchiato | `catppuccin-macchiato` | [MIT](https://github.com/catppuccin/catppuccin) |
| Catppuccin Mocha | `catppuccin-mocha` | [MIT](https://github.com/catppuccin/catppuccin) |
| Cobalt2 | `cobalt2` | [MIT](https://github.com/wesbos/cobalt2-vscode) |
| Darcula | `darcula` | [Apache-2.0](https://github.com/JetBrains/intellij-community) |
| Dracula | `dracula` | [MIT](https://github.com/dracula/dracula-theme) |
| Everforest Dark | `everforest-dark` | [MIT](https://github.com/sainnhe/everforest) |
| Flexoki Dark | `flexoki-dark` | [MIT](https://github.com/kepano/flexoki) |
| GitHub Dark Default | `github-dark` | [MIT](https://github.com/primer/github-vscode-theme) |
| GitHub Dark Dimmed | `github-dark-dimmed` | [MIT](https://github.com/primer/github-vscode-theme) |
| Gruvbox Dark | `gruvbox-dark` | [MIT](https://github.com/morhetz/gruvbox) |
| Gruvbox Material Dark | `gruvbox-material-dark` | [MIT](https://github.com/sainnhe/gruvbox-material) |
| Horizon | `horizon` | [MIT](https://github.com/jolaleye/horizon-theme-vscode) |
| Kanagawa Wave | `kanagawa-wave` | [MIT](https://github.com/rebelot/kanagawa.nvim) |
| Material Darker | `material-darker` | [MIT](https://github.com/mbadolato/iTerm2-Color-Schemes) |
| Material Ocean | `material-ocean` | [MIT](https://github.com/kaicataldo/material.vim) |
| Night Owl | `night-owl` | [MIT](https://github.com/sdras/night-owl-vscode-theme) |
| Noctis | `noctis` | [MIT](https://github.com/liviuschera/noctis) |
| Nord | `nord` | [MIT](https://github.com/arcticicestudio/nord) |
| Oceanic Next | `oceanic-next` | [Apache-2.0](https://github.com/mhartington/oceanic-next) |
| One Dark Pro | `one-dark-pro` | [MIT](https://github.com/Binaryify/OneDark-Pro) |
| One Monokai | `one-monokai` | [MIT](https://github.com/azemoh/vscode-one-monokai) |
| Palenight | `palenight` | [MIT](https://github.com/whizkydee/vscode-palenight-theme) |
| Panda | `panda` | [unknown](https://github.com/tinkertrain/panda-syntax-vscode) |
| Rosé Pine | `rose-pine` | [MIT](https://github.com/rose-pine/rose-pine-theme) |
| Shades of Purple | `shades-of-purple` | [MIT](https://github.com/ahmadawais/shades-of-purple-vscode) |
| Solarized Dark | `solarized-dark` | [MIT](https://github.com/altercation/solarized) |
| SynthWave '84 | `synthwave-84` | [MIT](https://github.com/robb0wen/synthwave-vscode) |
| Tokyo Night | `tokyo-night` | [Apache-2.0](https://github.com/folke/tokyonight.nvim) |
| Tokyo Night Moon | `tokyo-night-moon` | [Apache-2.0](https://github.com/folke/tokyonight.nvim) |
| Tokyo Night Storm | `tokyo-night-storm` | [Apache-2.0](https://github.com/folke/tokyonight.nvim) |
| Winter is Coming (Dark Blue) | `winter-is-coming` | [MIT](https://github.com/johnpapa/vscode-winteriscoming) |

Light (12):

| Theme | Name | Origin and licence |
|---|---|---|
| Atom One Light | `atom-one-light` | [MIT](https://github.com/atom/atom) |
| Ayu Light | `ayu-light` | [MIT](https://github.com/ayu-theme/ayu-colors) |
| Bluloco Light | `bluloco-light` | [LGPL-3.0](https://github.com/uloco/theme-bluloco-light) |
| Catppuccin Latte | `catppuccin-latte` | [MIT](https://github.com/catppuccin/catppuccin) |
| Everforest Light | `everforest-light` | [MIT](https://github.com/sainnhe/everforest) |
| Flexoki Light | `flexoki-light` | [MIT](https://github.com/kepano/flexoki) |
| GitHub Light | `github-light` | [MIT](https://github.com/primer/github-vscode-theme) |
| Gruvbox Light | `gruvbox-light` | [MIT](https://github.com/morhetz/gruvbox) |
| Light Owl | `light-owl` | [MIT](https://github.com/sdras/night-owl-vscode-theme) |
| Rosé Pine Dawn | `rose-pine-dawn` | [MIT](https://github.com/rose-pine/rose-pine-theme) |
| Solarized Light | `solarized-light` | [MIT](https://github.com/altercation/solarized) |
| Tokyo Night Day | `tokyo-night-day` | [Apache-2.0](https://github.com/folke/tokyonight.nvim) |

The built-in themes are generated: _contrib/themegen/palettes.json_ holds each theme's colours, taken from the theme itself or its terminal port, and _contrib/themegen_ turns every palette into a theme file with the same mapping. Interface colours a palette lacks (surface, border, muted text) are blended from its background and text, and an accent too faint to read on the background is lifted until it is.

A theme file may end with a **[meta]** section, which only **:theme** reads:

```
[meta]
name=Tokyo Night
dark=true
```

## Theme configuration

The theme is described as **\<object>**.**\<attribute>** = _\<value>_ pairs.

For example, in the line below, the foreground color of the style object **msglist_unread** is set to _cornflowerblue_

**msglist_unread**.**fg** = _cornflowerblue_

The configuration also allows wildcard matching of the keys to configure multiple style objects at a time.

## Attributes

The following options are available to be modified for each of the style objects.

**\<object>**.**fg** = _\<color>_

The foreground color of the style object is set.

**\<object>**.**bg** = _\<color>_

The background color of the style object is set.

**\<object>**.**bold** = _true_|_false_|_toggle_

The bold attribute of the style object is set/unset.

**\<object>**.**blink** = _true_|_false_|_toggle_

The blink attribute of the style object is set/unset. The terminal needs to support blinking text.

**\<object>**.**underline** = _true_|_false_|_toggle_

The underline attribute of the style object is set/unset. The terminal needs to support underline text.

**\<object>**.**italic** = _true_|_false_|_toggle_

The italic attribute of the style object is set/unset. The terminal needs to support italic text.

**\<object>**.**dim** = _true_|_false_|_toggle_

The dim attribute of the style object is set/unset. The terminal needs to support half-bright text.

**\<object>**.**reverse** = _true_|_false_|_toggle_

Reverses the color of the style object. Exchanges the foreground and background colors.

If the value is _false_, it doesn't change anything.

**\<object>**.**normal** = true

All the attributes of the style object are unset.

The value doesn't matter.

**\<object>**.**default** = true

Set the style object to the default style of the context. Usually based on the terminal.

The value doesn't matter.

## Style objects

The style objects represent the various ui elements or ui instances for styling.

| **Style Object** | **Description** |
|---|---|
| **default** | The default style object used for normal ui elements while not using specialized configuration. |
| **error** | The style used to show errors. |
| **warning** | The style used when showing warnings. |
| **success** | The style used for success messages. |
| **title** | The style object used to style titles in ui elements. |
| **header** | The style object used to style headers in ui elements. |
| **realname** | The style object used to style real name(s) in the email fields in the header section of the message viewer. |
| **email** | The style object used to style email(s) in the email fields in the header section of the message viewer. |
| **subject** | The style object used to style subject in the header section of the message viewer. |
| **date** | The style object used to style date in the header section of the message viewer. |
| **statusline_default** | The default style applied to the statusline. |
| **statusline_error** | The style used for error messages in statusline. |
| **statusline_success** | The style used for success messages in statusline. |
| **msglist_default** | The default style for messages in a message list. |
| **msglist_unread** | Unread messages in a message list. |
| **msglist_read** | Read messages in a message list. |
| **msglist_flagged** | The messages with the flagged flag. |
| **msglist_deleted** | The messages marked as deleted. |
| **msglist_marked** | The messages with the marked flag. |
| **msglist_result** | The messages which match the current search. |
| **msglist_answered** | The messages marked as answered. |
| **msglist_forwarded** | The messages marked as forwarded. |
| **msglist_gutter** | The message list gutter. |
| **msglist_pill** | The message list scrollbar. |
| **msglist_thread_folded** | Visible messages that have folded thread children. |
| **msglist_thread_orphan** | Threaded messages that have a missing parent message. |
| **dirlist_default** | The default style for directories in the directory list. |
| **dirlist_unread** | The style used for directories with unread messages |
| **dirlist_recent** | The style used for directories with recent messages |
| **part_switcher** | Background for the part switcher in the message viewer. |
| **part_filename** | Attachment file name in the part switcher. |
| **part_mimetype** | Attachment/part MIME type in the part switcher. |
| **completion_default** | The default style for the completion engine. |
| **completion_description** | Completion item descriptions. |
| **completion_gutter** | The completion gutter. |
| **completion_pill** | The completion pill. |
| **tab** | The style for the tab bar. |
| **stack** | The style for ui stack element. |
| **spinner** | The style for the loading spinner. |
| **border** | The style used to draw borders (only the **bg** color is used unless you customize **border-char-vertical** and/or **border-char-horizontal** in _skua.conf_). |
| **selector_default** | The default style for the selector ui element. |
| **selector_focused** | The focused item in a selector ui element. |
| **selector_chooser** | The item chooser in a selector ui element. |
| **keyhint_default** | The default style for the keyhint popup background. |
| **keyhint_key** | The style for the key column in the keyhint popup. |
| **keyhint_desc** | The style for the description column in the keyhint popup. |

These next style objects only affect the built-in **colorize** filter and must be declared under a **[viewer]** section of the theme file.

| **Style Object** | **Description** |
|---|---|
| **url** | URLs. |
| **header** | RFC-822-like header names. |
| **signature** | Email signatures. |
| **diff_meta** | Patch diff meta lines. |
| **diff_chunk** | Patch diff chunks. |
| **diff_chunk_func** | Patch diff chunk function names. |
| **diff_add** | Patch diff added lines. |
| **diff_del** | Patch diff deleted lines. |
| **diff_whitespace** | Patch diff trailing whitespace. |
| **quote_1** | First level quoted text. |
| **quote_2** | Second level quoted text. |
| **quote_3** | Third level quoted text. |
| **quote_4** | Fourth level quoted text. |
| **quote_x** | Above fourth level quoted text. |
| **code** | Code blocks fenced by ``` and inline `code`. |

User defined styles can be used to style arbitrary strings in go-templates (see _.Style_ in [templates]({{< relref "/configuration/templates" >}})). User styles must be defined in the _[user]_ ini section. Styles can be referenced by their name (e.g. _red.fg_ is named "red").

Example:

```
[user]
red.fg=red
```

User styles are layered with other styles applied to the context in which they are rendered. The user style colors (fg and/or bg) will only be effective if the context style does not define any. Other boolean attributes will be merged with the underlying style boolean attributes.

For example, if the context style is:

fg=red bold

And the inline style is:

fg=yellow italic underline

The effective style will be:

fg=red bold italic underline

## Fnmatch style wildcard matching

The theme configuration can be made simpler by using the fnmatch style wildcard matching for the style object.

The special characters used in the fnmatch wildcards are:

| **Pattern** | **Meaning** |
|---|---|
| **\*** | Matches everything |
| **\?** | Matches any single character |

For example, the following wildcards can be made using this syntax.

| **Example** | **Description** |
|---|---|
| `*.fg = blue` | Set the foreground color of all style objects to blue. |
| `*list.bg = hotpink` | Set the background color of all style objects that end in list to hotpink. |

Note that the statements in a given theme are parsed in the order in which they are written. That means that with the following theme:

```
msglist_marked.fg = pink
msglist_*.fg = white
```

The **msglist_marked.fg** attribute will be set to _white_.

## Selected modifier

The **selected** modifier can be applied to any style object. The style provided for the **selected** modifier is applied on top of the style object it corresponds to.

If you would like to make sure messages that are flagged as read in the msglist appear in yellow foreground and black background, you can specify that with this:

**msglist_default**.**selected**.**fg** = _yellow_

**msglist_default**.**selected**.**bg** = _black_

If we specify the global style selected modifier using fnmatch as below:

**\***.**selected**.**reverse** = _toggle_

This toggles the reverse switch for selected version of all the style objects.

**selected** objects inherit from all attributes of their non-selected counterparts. **selected** statements are parsed after non-selected ones and effectively override the attributes of the non-selected style object.

## Layered styles

Some styles, (currently the **msglist_\*** and **dirlist_\*** ones) are applied in layers. If a style differs from the base (in this case **\*list_default**) then that style applies, unless overridden by a higher layer. If **fg** and **bg** colors are not defined explicitly (or defined to the default color) they will be considered as "transparent" and the colors from the lower layer will be used instead.

The order that **msglist_\*** styles are applied in is, from first to last:

1. **msglist_default**
1. **msglist_unread**
1. **msglist_read**
1. **msglist_answered**
1. **msglist_forwarded**
1. **msglist_flagged**
1. **msglist_deleted**
1. **msglist_result**
1. **msglist_thread_folded**
1. **msglist_thread_orphan**
1. **msglist_marked**

So, the marked style will override all other msglist styles.

The order for **dirlist_\*** styles is:

1. **dirlist_default**
1. **dirlist_unread**
1. **dirlist_recent**

## Dynamic message list styles

All **msglist_\*** styles can be defined for specific email header values. The syntax is as follows:

**msglist_\<name>**._\<header>_,_\<header_value>_.**\<attribute>** = _\<attr_value>_

If _\<header_value>_ starts with a tilde character _~_, it will be interpreted as a regular expression. If you are writing regular expressions that try to match with _._ or _\\._ you need to wrap like this _~/\<expression>/_.

_\<header>,\<header_value>_ can be specified multiple times to narrow down matches to more than one email header value. In that case, all given headers must match for the dynamic style to apply.

Examples:

```
msglist\*.X-Sourcehut-Patchset-Update,APPROVED.fg = green
msglist\*.X-Sourcehut-Patchset-Update,NEEDS\_REVISION.fg = yellow
msglist\*.X-Sourcehut-Patchset-Update,REJECTED.fg = red
"msglist_*.Subject,~^(\\[[\w-]+\]\\s*)?\\[(RFC )?PATCH.fg" = #ffffaf
"msglist_*.Subject,~^(\\[[\w-]+\]\\s*)?\\[(RFC )?PATCH.selected.fg" = #ffffaf
"msglist_*.From,~^Bob.Subject,~^(\\[[\w-]+\]\\s*)?\\[(RFC )?PATCH.selected.fg" = #ffffaf
"msglist_*.List-ID,~/lists\\.sr\\.ht/selected.fg" = blue
```

When a dynamic style is matched to an email header, it will be used in priority compared to its non-dynamic counterpart. Provided the following theme:

```
msglist_marked.fg = blue
msglist_*.Subject,~foobar.fg = red
```

An email with _foobar_ in its subject will be colored in _red_ all the time, since **msglist_\*** also applies to **msglist\_marked**.

When multiple _\<header>,\<header_value>_ pairs are given, the last style which matches all given patterns will be applied. Provided the following theme:

```
msglist_*.From,~^Bob.Subject,~foobar.fg = red
msglist_*.From,~^Bob.fg = blue
```

An email from _Bob_ with _foobar_ in its subject will be colored in _blue_, since the second style is a full match too.

## Colors

The color values are set using any of the following methods:

_default_

The color is set as per the system or terminal default.

_\<Color name>_

Any w3c approved color name is used to set colors for the style.

_\<Hex code>_

Hexcode for a color can be used. The format must be _#XXXXXX_.

_\<Dec number>_

Color based on the terminal palette index. Valid numbers are between _0_ and _255_.

## Defaults

Before parsing a theme, it is first initialized with the following defaults:

```
*.selected.bg = 12
*.selected.fg = 15
*.selected.bold = true
statusline_*.dim = true
*warning.dim = false
*warning.bold = true
*warning.fg = 11
*success.dim = false
*success.bold = true
*success.fg = 10
*error.dim = false
*error.bold = true
*error.fg = 9
border.bg = 12
border.fg = 15
title.bg = 12
title.fg = 15
title.bold = true
header.fg = 4
header.bold = true
msglist_unread.bold = true
msglist_deleted.dim = true
msglist_marked.bg = 6
msglist_marked.fg = 15
msglist_pill.bg = 12
msglist_pill.fg = 15
part_mimetype.fg = 12
selector_chooser.bold = true
selector_focused.bold = true
selector_focused.bg = 12
selector_focused.fg = 15
completion_*.bg = 8
completion_pill.bg = 12
completion_default.fg = 15
completion_description.fg = 15
completion_description.dim = true

[viewer]
url.underline = true
url.fg = 3
header.bold = true
header.fg = 4
signature.dim = true
signature.fg = 4
diff_meta.bold = true
diff_chunk.fg = 6
diff_chunk_func.fg = 6
diff_chunk_func.dim = true
diff_add.fg = 2
diff_del.fg = 1
diff_whitespace.bg = 1
quote_1.fg = 6
quote_2.fg = 4
quote_3.fg = 6
quote_3.dim = true
quote_4.fg = 4
quote_4.dim = true
quote_x.fg = 5
quote_x.dim = true
code = 5
```

You can choose either to reset everything (except in the **[viewer]** section) by starting your theme with these two lines:

```
*.default=true
*.normal=true
```

Or selectively override style object attributes.

If you want to also reset the **[viewer]** section, you need to insert the same two lines:

```
[viewer]
*.default=true
*.normal=true
```
