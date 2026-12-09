SKUA-SENDMAIL(5)

# NAME

skua-sendmail - sendmail configuration for *skua*(1)

# SYNOPSIS

skua can defer to sendmail for the delivery of outgoing messages.

# CONFIGURATION

Basic sendmail configuration may be done interactively with the *:new-account*
command.

In _accounts.conf_ (see *skua-accounts*(5)), the following sendmail-specific
options are available:

*outgoing* = _</path/to/sendmail>_
	This should be set to the path to the sendmail binary you wish to use,
	which is generally _/usr/sbin/sendmail_. skua will execute it with a list of
	recipients on the command line and pipe the message to deliver to stdin.

# SEE ALSO

*skua*(1) *skua-accounts*(5)

# AUTHORS

Originally created by Drew DeVault and maintained by Robin Jarry who is assisted
by other open source contributors. This hard fork is maintained at
_https://github.com/seamanticus/skua_.
