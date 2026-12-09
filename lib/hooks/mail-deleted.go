package hooks

import (
	"fmt"

	"github.com/seamanticus/skua/config"
)

type MailDeleted struct {
	Account string
	Backend string
	Folder  string
	Role    string
}

func (m *MailDeleted) Cmd() string {
	return config.Hooks().MailDeleted
}

func (m *MailDeleted) Env() []string {
	return []string{
		fmt.Sprintf("SKUA_ACCOUNT=%s", m.Account),
		fmt.Sprintf("SKUA_ACCOUNT_BACKEND=%s", m.Backend),
		fmt.Sprintf("SKUA_FOLDER=%s", m.Folder),
		fmt.Sprintf("SKUA_FOLDER_ROLE=%s", m.Role),
	}
}
