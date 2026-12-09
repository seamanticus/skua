package hooks

import (
	"fmt"

	"github.com/seamanticus/skua/config"
)

type TagModified struct {
	Account string
	Backend string
	Add     []string
	Remove  []string
	Toggle  []string
}

func (m *TagModified) Cmd() string {
	return config.Hooks().TagModified
}

func (m *TagModified) Env() []string {
	env := []string{
		fmt.Sprintf("SKUA_ACCOUNT=%s", m.Account),
		fmt.Sprintf("SKUA_TAG_ADDED=%v", m.Add),
		fmt.Sprintf("SKUA_TAG_REMOVED=%v", m.Remove),
		fmt.Sprintf("SKUA_TAG_TOGGLED=%v", m.Toggle),
	}

	return env
}
