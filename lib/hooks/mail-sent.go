package hooks

import (
	"fmt"

	"github.com/emersion/go-message/mail"
	"github.com/seamanticus/skua/config"
)

type MailSent struct {
	Account string
	Backend string
	Header  *mail.Header
}

func (m *MailSent) Cmd() string {
	return config.Hooks().MailSent
}

func (m *MailSent) Env() []string {
	from, _ := mail.ParseAddress(m.Header.Get("From"))
	env := []string{
		fmt.Sprintf("SKUA_ACCOUNT=%s", m.Account),
		fmt.Sprintf("SKUA_ACCOUNT_BACKEND=%s", m.Backend),
		fmt.Sprintf("SKUA_FROM_NAME=%s", from.Name),
		fmt.Sprintf("SKUA_FROM_ADDRESS=%s", from.Address),
		fmt.Sprintf("SKUA_SUBJECT=%s", m.Header.Get("Subject")),
		fmt.Sprintf("SKUA_TO=%s", m.Header.Get("To")),
		fmt.Sprintf("SKUA_CC=%s", m.Header.Get("Cc")),
	}

	return env
}
