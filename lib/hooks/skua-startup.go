package hooks

import (
	"fmt"
	"os"

	"github.com/seamanticus/skua/config"
)

type SkuaStartup struct {
	Version string
}

func (m *SkuaStartup) Cmd() string {
	return config.Hooks().SkuaStartup
}

func (m *SkuaStartup) Env() []string {
	return []string{
		fmt.Sprintf("SKUA_VERSION=%s", m.Version),
		fmt.Sprintf("SKUA_BINARY=%s", os.Args[0]),
	}
}
