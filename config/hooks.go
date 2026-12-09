package config

import (
	"sync/atomic"

	"github.com/go-ini/ini"
	"github.com/seamanticus/skua/lib/log"
)

type HooksConfig struct {
	SkuaStartup  string `ini:"skua-startup"`
	SkuaShutdown string `ini:"skua-shutdown"`
	FlagChanged  string `ini:"flag-changed"`
	MailReceived string `ini:"mail-received"`
	MailDeleted  string `ini:"mail-deleted"`
	MailAdded    string `ini:"mail-added"`
	MailSent     string `ini:"mail-sent"`
	TagModified  string `ini:"tag-modified"`
}

var hooksConfig atomic.Pointer[HooksConfig]

func Hooks() *HooksConfig {
	return hooksConfig.Load()
}

func parseHooks(file *ini.File) (*HooksConfig, error) {
	conf := new(HooksConfig)
	err := MapToStruct(file.Section("hooks"), conf, true)
	if err != nil {
		return nil, err
	}

	log.Debugf("skua.conf: [hooks] %#v", conf)
	return conf, nil
}
