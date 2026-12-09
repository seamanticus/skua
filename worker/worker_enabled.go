package worker

// the following workers are always enabled
import (
	_ "github.com/seamanticus/skua/worker/imap"
	_ "github.com/seamanticus/skua/worker/jmap"
	_ "github.com/seamanticus/skua/worker/maildir"
	_ "github.com/seamanticus/skua/worker/mbox"
)
