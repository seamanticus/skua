package app

import (
	"context"
	"time"

	"git.sr.ht/~rjarry/go-opt/v2"
	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/seamanticus/skua/config"
	"github.com/seamanticus/skua/lib"
	"github.com/seamanticus/skua/lib/crypto"
	"github.com/seamanticus/skua/lib/ipc"
	"github.com/seamanticus/skua/lib/log"
	"github.com/seamanticus/skua/lib/state"
	"github.com/seamanticus/skua/lib/ui"
	"github.com/seamanticus/skua/models"
	"github.com/seamanticus/skua/worker/types"
)

var skua Skua

func Init(
	crypto crypto.Provider,
	cmd func(string, *config.AccountConfig, *models.MessageInfo) error,
	complete func(ctx context.Context, cmd string) ([]opt.Completion, string), history lib.History,
	deferLoop chan struct{},
) {
	skua.Init(crypto, cmd, complete, history, deferLoop)
}

func Drawable() ui.DrawableInteractive      { return &skua }
func IPCHandler() ipc.Handler               { return &skua }
func Command(args []string) error           { return skua.Command(args) }
func HandleMessage(msg types.WorkerMessage) { skua.HandleMessage(msg) }

func CloseBackends() error { return skua.CloseBackends() }

func AddDialog(d ui.DrawableInteractive) { skua.AddDialog(d) }
func CloseDialog()                       { skua.CloseDialog() }

func HumanReadableBindings() []string {
	return skua.HumanReadableBindings()
}

func Account(name string) (*AccountView, error) { return skua.Account(name) }
func AccountNames() []string                    { return skua.AccountNames() }
func NextAccount() (*AccountView, error)        { return skua.NextAccount() }
func PrevAccount() (*AccountView, error)        { return skua.PrevAccount() }
func SelectedAccount() *AccountView             { return skua.SelectedAccount() }
func SelectedAccountUiConfig() *config.UIConfig { return skua.SelectedAccountUiConfig() }

func NextTab()                                     { skua.NextTab() }
func PrevTab()                                     { skua.PrevTab() }
func PinTab()                                      { skua.PinTab() }
func UnpinTab()                                    { skua.UnpinTab() }
func MoveTab(i int, relative bool)                 { skua.MoveTab(i, relative) }
func TabNames() []string                           { return skua.TabNames() }
func GetTab(i int) *ui.Tab                         { return skua.tabs.Get(i) }
func SelectTab(name string) bool                   { return skua.SelectTab(name) }
func SelectPreviousTab() bool                      { return skua.SelectPreviousTab() }
func SelectedTab() *ui.Tab                         { return skua.SelectedTab() }
func SelectedTabContent() ui.Drawable              { return skua.SelectedTabContent() }
func SelectTabIndex(index int) bool                { return skua.SelectTabIndex(index) }
func SelectTabAtOffset(offset int)                 { skua.SelectTabAtOffset(offset) }
func RemoveTab(tab ui.Drawable, closeContent bool) { skua.RemoveTab(tab, closeContent) }
func NewTab(clickable ui.Drawable, name string) *ui.Tab {
	return skua.NewTab(clickable, name, false)
}

func NewBackgroundTab(clickable ui.Drawable, name string) *ui.Tab {
	return skua.NewTab(clickable, name, true)
}

func ReplaceTab(tabSrc ui.Drawable, tabTarget ui.Drawable, name string, closeSrc bool) {
	skua.ReplaceTab(tabSrc, tabTarget, name, closeSrc)
}

func ExecuteLastCommand() error {
	lastCommand := skua.cmdHistory.Last()
	log.Tracef("repeating last command: %s", lastCommand)
	return skua.DirectCommand(lastCommand)
}

func UpdateStatus()                          { skua.UpdateStatus() }
func PushPrompt(prompt *ExLine)              { skua.PushPrompt(prompt) }
func SetError(text string)                   { skua.SetError(text) }
func PushError(text string) *StatusMessage   { return skua.PushError(text) }
func PushWarning(text string) *StatusMessage { return skua.PushWarning(text) }
func PushSuccess(text string) *StatusMessage { return skua.PushSuccess(text) }
func PushStatus(text string, expiry time.Duration) *StatusMessage {
	return skua.PushStatus(text, expiry)
}

func PushSticky(text string, expiry time.Duration) *StatusMessage {
	return skua.PushSticky(text, expiry)
}
func RemoveStatus(msg *StatusMessage) { skua.RemoveStatus(msg) }

func RegisterChoices(choices []Choice)         { skua.RegisterChoices(choices) }
func RegisterPrompt(prompt string, cmd string) { skua.RegisterPrompt(prompt, cmd) }

func CryptoProvider() crypto.Provider { return skua.Crypto }
func DecryptKeys(keys []openpgp.Key, symmetric bool) (b []byte, err error) {
	return skua.DecryptKeys(keys, symmetric)
}

func SetKeyPassthrough(value bool) {
	config.Viewer().KeyPassthrough = value
	for _, name := range AccountNames() {
		if acct, _ := Account(name); acct != nil {
			acct.SetStatus(state.Passthrough(value))
		}
	}
}
