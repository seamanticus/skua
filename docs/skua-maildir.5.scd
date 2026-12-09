SKUA-MAILDIR(5)

# NAME

skua-maildir - maildir configuration for *skua*(1)

# SYNOPSIS

skua implements the maildir format.

# CONFIGURATION

Basic Maildir configuration may be done interactively with the *:new-account*
command.

The following maildir-specific options are available:

*cache-headers* = _true_|_false_
	Keep the headers needed to sort, thread and search (envelope, threading
	ids, size, date, and the raw _From_, _To_, _Cc_, _Subject_ and _Date_)
	in _$XDG_CACHE_HOME/skua/maildir/<account>_, a database private to the
	user (mode 0700). Sorting, threading and searches on those headers then
	read no message file. A folder is loaded from the cache only when it is
	sorted, threaded or searched. The cache is rebuilt from the messages
	when it is missing, damaged or from another skua version: deleting it
	is always safe.

	Default: _true_

*cache-verify* = _true_|_false_
	Check the size and modification time of each message against the
	cache. Maildir messages never change once delivered, so this is only
	needed when a program edits message files in place. Costs a _stat_(2)
	per message.

	Default: _false_

*check-mail-cmd* = _<command>_
	Command to run in conjunction with *check-mail* option. When
	*pop3-source* is also set, the command runs after the POP3 fetch.

	The command runs in its own process group, so it cannot read from
	skua's terminal: a program that tries is stopped by the system until
	the timeout. A passphrase it needs (e.g. *gpg* in *mpop*'s
	_passwordeval_) must come from a running agent or a graphical
	pinentry; or use *pop3-source* with *pop3-cred-cmd*, which prompts
	once at startup.

	Example:
		check-mail-cmd = mbsync -a

*check-mail-timeout* = _<duration>_
	Timeout for the *check-mail-cmd*. The command and the processes it
	started will be stopped if it does not complete in this interval and an
	error will be displayed. Increase from the default if repeated errors
	occur. Also the POP3 timeout when *pop3-timeout* is not set.

	Default: 10s

*pop3-source* = _<scheme>_://_<user>_[:_<password>_]@_<host>_[:_<port>_]
	Fetch mail from a POP3 server into the *pop3-folder* on every
	*check-mail*, without an external program such as *mpop*(1). Messages
	already fetched are remembered by their POP3 unique-id in
	_$XDG_STATE_HOME/skua/pop3/<account>/<user>@<host>:<port>.uidl_ (a
	new server or user starts afresh) and never fetched twice. A
	message is written to disk before it is recorded, and recorded before it
	is deleted from the server, so an interrupted fetch loses nothing.

	_scheme_ is one of:

	_pop3s_
		TLS (default port 995).

	_pop3_
		STARTTLS (default port 110). The fetch fails if the server does
		not offer it.

	_pop3+insecure_
		No encryption (default port 110). The password is sent in clear
		text: only use it on loopback or a trusted network.

	Append _+plain_ (SASL PLAIN) or _+user_ (USER/PASS) to the scheme to
	choose the login method, e.g. _pop3s+user://_. Without it, PLAIN is used
	when the server offers it, USER/PASS otherwise. OAuth2 is not supported.
	The server must support the UIDL command.

	The user name must be URL encoded (_@_ becomes _%40_). Example:

	```
	pop3-source = pop3s://me%40example.com@pop.example.com
	pop3-cred-cmd = pass email/me@example.com
	pop3-server-retention = 30d
	```

*pop3-cred-cmd* = _<command>_
	Command run with _sh -c_ to get the password for *pop3-source*. It runs
	once, when skua loads _accounts.conf_, so *check-mail* never prompts for
	a passphrase. A password in *pop3-source* takes precedence.

*pop3-folder* = _<folder>_
	Maildir folder receiving the messages fetched by *pop3-source*, named
	as on disk (before any *folder-map*), with _/_ between levels for both
	_maildir_ and _maildirpp_ sources. The folder must exist: skua does not
	create it, so a misspelt name fails instead of hiding new mail.

	Default: _INBOX_

*pop3-max-message-size* = _<MiB>_
	Messages larger than this many MiB, by the size the server reports,
	are not fetched: they stay on the server and are reported at every
	*check-mail*. A message that turns out larger than the server said
	ends the fetch. _0_ means no limit. The server's size includes the
	encoding: an attachment takes about a third more.

	Default: _50_

*pop3-server-retention* = _keep_|_delete_|_<N>d_
	What happens to fetched messages on the POP3 server:

	_keep_
		Leave them on the server.

	_delete_
		Delete them once they are fetched.

	_<N>d_
		Delete them _N_ days (1 to 36500) after skua first fetched them,
		e.g. _30d_.

	Default: _keep_

*pop3-timeout* = _<duration>_
	Fail a POP3 fetch when the server sends nothing for this long, and
	bound connecting to it. A slow but progressing download is not
	interrupted. See https://pkg.go.dev/time#ParseDuration.

	Default: the value of *check-mail-timeout*

*source* = _maildir_|_maildirpp_://_<path>_
	The *source* indicates the path to the directory containing your maildirs
	rather than one maildir specifically.

	The path portion of the URL following _maildir://_ must be either an absolute
	path prefixed by _/_ or a path relative to your home directory prefixed with
	*~*. For example:

		source = maildir:///home/me/mail

		source = maildir://~/mail

	If your maildir is using the Maildir++ directory layout, you can use the
	_maildirpp://_ scheme instead:

		source = maildirpp:///home/me/mail

		source = maildirpp://~/mail

# SEE ALSO

*skua*(1) *skua-accounts*(5) *skua-smtp*(5)

# AUTHORS

Originally created by Drew DeVault and maintained by Robin Jarry who is assisted
by other open source contributors. This hard fork is maintained at
_https://github.com/seamanticus/skua_.
