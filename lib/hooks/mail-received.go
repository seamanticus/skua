package hooks

import (
	"fmt"

	"github.com/seamanticus/skua/config"
	"github.com/seamanticus/skua/models"
)

type MailReceived struct {
	Account string
	Backend string
	Folder  string
	Role    string
	MsgInfo *models.MessageInfo
}

func (m *MailReceived) Cmd() string {
	return config.Hooks().MailReceived
}

func (m *MailReceived) Env() []string {
	from := m.MsgInfo.Envelope.From[0]
	return []string{
		fmt.Sprintf("SKUA_ACCOUNT=%s", m.Account),
		fmt.Sprintf("SKUA_ACCOUNT_BACKEND=%s", m.Backend),
		fmt.Sprintf("SKUA_FOLDER=%s", m.Folder),
		fmt.Sprintf("SKUA_FROM_NAME=%s", from.Name),
		fmt.Sprintf("SKUA_FROM_ADDRESS=%s", from.Address),
		fmt.Sprintf("SKUA_SUBJECT=%s", m.MsgInfo.Envelope.Subject),
		fmt.Sprintf("SKUA_MESSAGE_ID=%s", m.MsgInfo.Envelope.MessageId),
		fmt.Sprintf("SKUA_FOLDER_ROLE=%s", m.Role),
	}
}
