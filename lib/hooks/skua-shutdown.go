package hooks

import (
	"fmt"
	"time"

	"github.com/seamanticus/skua/config"
)

type SkuaShutdown struct {
	Lifetime time.Duration
}

func (a *SkuaShutdown) Cmd() string {
	return config.Hooks().SkuaShutdown
}

func (a *SkuaShutdown) Env() []string {
	return []string{
		fmt.Sprintf("SKUA_LIFETIME=%s", a.Lifetime.String()),
	}
}
