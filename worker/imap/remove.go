package imap

import (
	"github.com/seamanticus/skua/worker/types"
)

func (imapw *IMAPWorker) handleRemoveDirectory(msg *types.RemoveDirectory) error {
	if err := imapw.client.Delete(msg.Directory); err != nil && !msg.Quiet {
		return err
	}
	return nil
}
