package hooks

import (
	"fmt"

	"github.com/seamanticus/skua/config"
)

type FlagChanged struct {
	Account  string
	Backend  string
	Folder   string
	Role     string
	FlagName string
}

func (m *FlagChanged) Cmd() string {
	return config.Hooks().FlagChanged
}

func (m *FlagChanged) Env() []string {
	env := []string{
		fmt.Sprintf("SKUA_ACCOUNT=%s", m.Account),
		fmt.Sprintf("SKUA_ACCOUNT_BACKEND=%s", m.Backend),
		fmt.Sprintf("SKUA_FOLDER=%s", m.Folder),
		fmt.Sprintf("SKUA_FOLDER_ROLE=%s", m.Role),
		fmt.Sprintf("SKUA_FLAG=%s", m.FlagName),
	}

	return env
}
