package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"slices"
	"strings"
	"time"
	"unicode"

	"git.sr.ht/~rjarry/go-opt/v2"
	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/emersion/go-message/mail"
	"go.rockorager.dev/vaxis"

	"github.com/seamanticus/skua/config"
	"github.com/seamanticus/skua/lib"
	"github.com/seamanticus/skua/lib/crypto"
	"github.com/seamanticus/skua/lib/log"
	"github.com/seamanticus/skua/lib/ui"
	"github.com/seamanticus/skua/models"
	"github.com/seamanticus/skua/worker/types"
)

type Skua struct {
	accounts       map[string]*AccountView
	cmd            func(string, *config.AccountConfig, *models.MessageInfo) error
	cmdHistory     lib.History
	complete       func(ctx context.Context, cmd string) ([]opt.Completion, string)
	focused        ui.Interactive
	grid           *ui.Grid
	simulating     int
	statusbar      *ui.Stack
	statusline     *StatusLine
	pasting        bool
	pendingKeys    []config.KeyStroke
	prompts        *ui.Stack
	tabs           *ui.Tabs
	beep           func()
	dialog         ui.DrawableInteractive
	keyhint        *KeyHint
	keyhintPending time.Time
	keyhintTimer   *time.Timer

	Crypto crypto.Provider
}

func (skua Skua) CmdHistory() lib.History {
	return skua.cmdHistory
}

type Choice struct {
	Key     string
	Text    string
	Command string
}

func (skua *Skua) Init(
	crypto crypto.Provider,
	cmd func(string, *config.AccountConfig, *models.MessageInfo) error,
	complete func(ctx context.Context, cmd string) ([]opt.Completion, string), cmdHistory lib.History,
	deferLoop chan struct{},
) {
	tabs := ui.NewTabs(func(d ui.Drawable) *config.UIConfig {
		acct := skua.account(d)
		if acct != nil {
			return config.Ui().ForAccount(acct.Name())
		}
		return config.Ui()
	})

	statusbar := ui.NewStack(config.Ui())
	statusline := &StatusLine{}
	statusbar.Push(statusline)

	grid := ui.NewGrid().Rows([]ui.GridSpec{
		{Strategy: ui.SIZE_EXACT, Size: ui.Const(1)},
		{Strategy: ui.SIZE_WEIGHT, Size: ui.Const(1)},
		{Strategy: ui.SIZE_EXACT, Size: ui.Const(1)},
	}).Columns([]ui.GridSpec{
		{Strategy: ui.SIZE_WEIGHT, Size: ui.Const(1)},
	})
	grid.AddChild(tabs.TabStrip)
	grid.AddChild(tabs.TabContent).At(1, 0)
	grid.AddChild(statusbar).At(2, 0)

	skua.accounts = make(map[string]*AccountView)
	skua.cmd = cmd
	skua.cmdHistory = cmdHistory
	skua.complete = complete
	skua.grid = grid
	skua.statusbar = statusbar
	skua.statusline = statusline
	skua.prompts = ui.NewStack(config.Ui())
	skua.tabs = tabs
	skua.Crypto = crypto

	for _, acct := range config.Accounts {
		view, err := NewAccountView(acct, deferLoop)
		if err != nil {
			tabs.Add(errorScreen(err.Error()), acct.Name, false)
		} else {
			skua.accounts[acct.Name] = view
			view.tab = tabs.Add(view, acct.Name, false)
		}
	}

	if len(config.Accounts) == 0 {
		wizard := NewAccountWizard()
		wizard.Focus(true)
		skua.NewTab(wizard, "New account", false)
	}

	tabs.Select(0)

	tabs.CloseTab = func(index int) {
		tab := skua.tabs.Get(index)
		if tab == nil {
			return
		}
		switch content := tab.Content.(type) {
		case *AccountView:
			return
		case *AccountWizard:
			return
		default:
			skua.RemoveTab(content, true)
		}
	}

	skua.showConfigWarnings()
}

func (skua *Skua) showConfigWarnings() {
	var dialogs []ui.DrawableInteractive

	callback := func(string, error) {
		skua.CloseDialog()
		if len(dialogs) > 0 {
			d := dialogs[0]
			dialogs = dialogs[1:]
			skua.AddDialog(d)
		}
	}

	for _, w := range config.Warnings {
		dialogs = append(dialogs, NewSelectorDialog(
			w.Title, w.Body, []string{"OK"}, 0,
			skua.SelectedAccountUiConfig(),
			callback,
		))
	}

	callback("", nil)
}

func (skua *Skua) OnBeep(f func()) {
	skua.beep = f
}

func (skua *Skua) Beep() {
	if skua.beep == nil {
		log.Warnf("should beep, but no beeper")
		return
	}
	skua.beep()
}

func (skua *Skua) HandleMessage(msg types.WorkerMessage) {
	if acct, ok := skua.accounts[msg.Account()]; ok {
		acct.onMessage(msg)
	}
}

func (skua *Skua) Invalidate() {
	ui.Invalidate()
}

func (skua *Skua) Focus(focus bool) {
	// who cares
}

func (skua *Skua) Draw(ctx *ui.Context) {
	if len(skua.prompts.Children()) > 0 {
		previous := skua.focused
		prompt := skua.prompts.Pop().(*ExLine)
		prompt.finish = func() {
			skua.statusbar.Pop()
			skua.focus(previous)
		}

		skua.statusbar.Push(prompt)
		skua.focus(prompt)
	}
	skua.grid.Draw(ctx)
	if skua.dialog != nil {
		w, h := ctx.Width(), ctx.Height()
		if d, ok := skua.dialog.(Dialog); ok {
			xstart, width := d.ContextWidth()
			ystart, height := d.ContextHeight()
			skua.dialog.Draw(
				ctx.Subcontext(xstart(w), ystart(h),
					width(w), height(h)))
		} else if w > 8 && h > 4 {
			skua.dialog.Draw(ctx.Subcontext(4, h/2-2, w-8, 4))
		}
	}
	if !skua.keyhintPending.IsZero() && skua.dialog == nil {
		uiConf := skua.SelectedAccountUiConfig()
		if time.Since(skua.keyhintPending) >= uiConf.KeyHintDelay {
			bindings := skua.getBindings()
			allBindings := bindings.Bindings
			if bindings.Globals {
				allBindings = append(allBindings, config.Binds().Global.Bindings...)
			}
			skua.keyhint = NewKeyHint(allBindings, skua.pendingKeys)
			skua.keyhintPending = time.Time{}
			skua.keyhintTimer = nil
		}
	}
	if skua.keyhint != nil && skua.dialog == nil &&
		skua.keyhint.HasEntries() {
		w, h := ctx.Width(), ctx.Height()
		uiConf := skua.SelectedAccountUiConfig()
		khW := skua.keyhint.RequiredWidth() + 2
		khH := min(skua.keyhint.RequiredHeight()+2, h-2)
		if khW > w-2 {
			khW = w - 2
		}
		if khW > 0 && khH > 0 {
			var x int
			switch skua.keyHintPosition(uiConf) {
			case "bottom-left":
				x = 1
			case "bottom-center":
				x = (w - khW) / 2
			default:
				x = w - khW - 1
			}
			y := max(h-khH-2, 1)
			prefixStr := config.FormatKeyStrokes(
				skua.keyhint.Prefix())
			box := ui.NewBox(skua.keyhint, prefixStr, "", uiConf)
			box.Draw(ctx.Subcontext(x, y, khW, khH))
		}
	}
}

func (skua *Skua) HumanReadableBindings() []string {
	var result []string
	binds := skua.getBindings()
	format := func(s string) string {
		return strings.ReplaceAll(s, "%", "%%")
	}
	annotate := func(b *config.Binding) string {
		if b.Annotation == "" {
			return ""
		}
		return "[" + b.Annotation + "]"
	}
	fmtStr := "%10s %s %s"
	for _, bind := range binds.Bindings {
		result = append(result, fmt.Sprintf(fmtStr,
			format(config.FormatKeyStrokes(bind.Input)),
			format(config.FormatKeyStrokes(bind.Output)),
			annotate(bind),
		))
	}
	if binds.Globals && config.Binds().Global != nil {
		for _, bind := range config.Binds().Global.Bindings {
			result = append(result, fmt.Sprintf(fmtStr+" (Globals)",
				format(config.FormatKeyStrokes(bind.Input)),
				format(config.FormatKeyStrokes(bind.Output)),
				annotate(bind),
			))
		}
	}
	result = append(result, fmt.Sprintf(fmtStr,
		"$ex",
		fmt.Sprintf("'%c'", binds.ExKey.Key), "",
	))
	result = append(result, fmt.Sprintf(fmtStr,
		"Globals",
		fmt.Sprintf("%v", binds.Globals), "",
	))
	slices.Sort(result)
	return result
}

func (skua *Skua) getBindings() *config.KeyBindings {
	selectedAccountName := ""
	if skua.SelectedAccount() != nil {
		selectedAccountName = skua.SelectedAccount().acct.Name
	}
	switch view := skua.SelectedTabContent().(type) {
	case *AccountView:
		binds := config.Binds().MessageList.ForAccount(selectedAccountName)
		return binds.ForFolder(view.SelectedDirectory())
	case *AccountWizard:
		return config.Binds().AccountWizard
	case *Composer:
		var binds *config.KeyBindings
		switch view.Bindings() {
		case "compose::editor":
			binds = config.Binds().ComposeEditor.ForAccount(
				selectedAccountName)
		case "compose::review":
			binds = config.Binds().ComposeReview.ForAccount(
				selectedAccountName)
		default:
			binds = config.Binds().Compose.ForAccount(
				selectedAccountName)
		}
		return binds.ForFolder(view.SelectedDirectory())
	case *MessageViewer:
		var binds *config.KeyBindings
		switch view.Bindings() {
		case "view::passthrough":
			binds = config.Binds().MessageViewPassthrough.ForAccount(
				selectedAccountName)
		default:
			binds = config.Binds().MessageView.ForAccount(
				selectedAccountName)
		}
		return binds.ForFolder(view.SelectedAccount().SelectedDirectory())
	case *Terminal:
		return config.Binds().Terminal
	default:
		return config.Binds().Global
	}
}

func (skua *Skua) clearKeyhint() {
	skua.keyhint = nil
	skua.keyhintPending = time.Time{}
	if skua.keyhintTimer != nil {
		skua.keyhintTimer.Stop()
		skua.keyhintTimer = nil
	}
}

func (skua *Skua) simulate(strokes []config.KeyStroke) {
	skua.pendingKeys = []config.KeyStroke{}
	skua.clearKeyhint()
	bindings := skua.getBindings()
	complete := skua.SelectedAccountUiConfig().CompletionMinChars != config.MANUAL_COMPLETE
	skua.simulating += 1

	for _, stroke := range strokes {
		simulated := vaxis.Key{
			Keycode:   stroke.Key,
			Modifiers: stroke.Modifiers,
		}
		if unicode.IsUpper(stroke.Key) {
			simulated.Keycode = unicode.ToLower(stroke.Key)
			simulated.Modifiers |= vaxis.ModShift
		}
		// If none of these mods are present, set the text field to
		// enable matching keys like ":"
		if stroke.Modifiers&vaxis.ModCtrl == 0 &&
			stroke.Modifiers&vaxis.ModAlt == 0 &&
			stroke.Modifiers&vaxis.ModSuper == 0 &&
			stroke.Modifiers&vaxis.ModHyper == 0 {

			simulated.Text = string(stroke.Key)
		}
		skua.Event(simulated)
		complete = stroke == bindings.CompleteKey
	}
	skua.simulating -= 1
	if exline, ok := skua.focused.(*ExLine); ok {
		// we are still focused on the exline, turn on tab complete
		exline.TabComplete(func(ctx context.Context, cmd string) ([]opt.Completion, string) {
			return skua.complete(ctx, cmd)
		})
		if complete {
			// force completion now
			exline.Event(vaxis.Key{Keycode: vaxis.KeyTab})
		}
	}
}

func (skua *Skua) Event(event vaxis.Event) bool {
	if config.General().QuakeMode {
		if e, ok := event.(vaxis.Key); ok && e.MatchString("F1") {
			ToggleQuake()
			return true
		}
	}

	if skua.dialog != nil {
		return skua.dialog.Event(event)
	}

	if skua.focused != nil {
		return skua.focused.Event(event)
	}

	switch event := event.(type) {
	// TODO: more vaxis events handling
	case vaxis.Key:
		// If we are in a bracketed paste, don't process the keys for
		// bindings
		if skua.pasting {
			interactive, ok := skua.SelectedTabContent().(ui.Interactive)
			if ok {
				return interactive.Event(event)
			}
			return false
		}
		skua.statusline.Expire()
		stroke := config.KeyStroke{
			Modifiers: event.Modifiers,
		}
		switch {
		case event.ShiftedCode != 0:
			stroke.Key = event.ShiftedCode
			stroke.Modifiers &^= vaxis.ModShift
		default:
			stroke.Key = event.Keycode
		}
		skua.pendingKeys = append(skua.pendingKeys, stroke)
		ui.Invalidate()
		bindings := skua.getBindings()
		incomplete := false
		result, strokes := bindings.GetBinding(skua.pendingKeys)
		switch result {
		case config.BINDING_FOUND:
			skua.clearKeyhint()
			skua.simulate(strokes)
			return true
		case config.BINDING_INCOMPLETE:
			incomplete = true
		case config.BINDING_NOT_FOUND:
		}
		if bindings.Globals {
			result, strokes = config.Binds().Global.GetBinding(skua.pendingKeys)
			switch result {
			case config.BINDING_FOUND:
				skua.clearKeyhint()
				skua.simulate(strokes)
				return true
			case config.BINDING_INCOMPLETE:
				incomplete = true
			case config.BINDING_NOT_FOUND:
			}
		}
		if !incomplete {
			skua.pendingKeys = []config.KeyStroke{}
			skua.clearKeyhint()
			exKey := bindings.ExKey
			if skua.simulating > 0 {
				// Keybindings still use : even if you change the ex key
				exKey = config.Binds().Global.ExKey
			}
			if skua.isExKey(event, exKey) {
				skua.BeginExCommand("")
				return true
			}
			interactive, ok := skua.SelectedTabContent().(ui.Interactive)
			if ok {
				return interactive.Event(event)
			}
			return false
		}
		if incomplete && skua.simulating == 0 && skua.SelectedAccountUiConfig().KeyHint {
			if skua.keyhint != nil {
				bindings := skua.getBindings()
				allBindings := bindings.Bindings
				if bindings.Globals {
					allBindings = append(allBindings, config.Binds().Global.Bindings...)
				}
				skua.keyhint = NewKeyHint(allBindings, skua.pendingKeys)
			} else if skua.keyhintPending.IsZero() {
				skua.keyhintPending = time.Now()
				delay := skua.SelectedAccountUiConfig().KeyHintDelay
				skua.keyhintTimer = time.AfterFunc(delay, func() {
					ui.Invalidate()
				})
			}
		}
	case vaxis.Mouse:
		skua.grid.MouseEvent(event.Col, event.Row, event)
		return true
	case vaxis.PasteStartEvent:
		skua.pasting = true
		interactive, ok := skua.SelectedTabContent().(ui.Interactive)
		if ok {
			return interactive.Event(event)
		}
		return false
	case vaxis.PasteEndEvent:
		skua.pasting = false
		interactive, ok := skua.SelectedTabContent().(ui.Interactive)
		if ok {
			return interactive.Event(event)
		}
		return false
	case vaxis.FocusIn:
		if focusable, ok := skua.SelectedTabContent().(ui.Focusable); ok {
			focusable.Focus(true)
			return true
		}
		return false
	case vaxis.FocusOut:
		if focusable, ok := skua.SelectedTabContent().(ui.Focusable); ok {
			focusable.Focus(false)
			return true
		}
		return false
	case vaxis.ColorThemeUpdate:
		// Color theme changes need to be sent to all the tabs because
		// there may be for instance multiple open virtual terminals
		// each running a program that needs to be made aware of the
		// change in order to repaint itself.
		processed := false
		i := 0
		for tab := skua.tabs.Get(0); tab != nil; tab = skua.tabs.Get(i) {
			i++
			if interactive, ok := tab.Content.(ui.Interactive); ok {
				processed = interactive.Event(event) || processed
			}
		}
		return processed
	}
	return false
}

func (skua *Skua) SelectedAccount() *AccountView {
	return skua.account(skua.SelectedTabContent())
}

func (skua *Skua) Account(name string) (*AccountView, error) {
	if acct, ok := skua.accounts[name]; ok {
		return acct, nil
	}
	return nil, fmt.Errorf("account <%s> not found", name)
}

func (skua *Skua) PrevAccount() (*AccountView, error) {
	cur := skua.SelectedAccount()
	if cur == nil {
		return nil, fmt.Errorf("no account selected, cannot get prev")
	}
	for i, conf := range config.Accounts {
		if conf.Name == cur.Name() {
			i -= 1
			if i == -1 {
				i = len(config.Accounts) - 1
			}
			conf = config.Accounts[i]
			return skua.Account(conf.Name)
		}
	}
	return nil, fmt.Errorf("no prev account")
}

func (skua *Skua) NextAccount() (*AccountView, error) {
	cur := skua.SelectedAccount()
	if cur == nil {
		return nil, fmt.Errorf("no account selected, cannot get next")
	}
	for i, conf := range config.Accounts {
		if conf.Name == cur.Name() {
			i += 1
			if i == len(config.Accounts) {
				i = 0
			}
			conf = config.Accounts[i]
			return skua.Account(conf.Name)
		}
	}
	return nil, fmt.Errorf("no next account")
}

func (skua *Skua) AccountNames() []string {
	results := make([]string, 0)
	for name := range skua.accounts {
		results = append(results, name)
	}
	return results
}

func (skua *Skua) account(d ui.Drawable) *AccountView {
	switch tab := d.(type) {
	case *AccountView:
		return tab
	case *MessageViewer:
		return tab.SelectedAccount()
	case *Composer:
		return tab.Account()
	}
	return nil
}

func (skua *Skua) SelectedAccountUiConfig() *config.UIConfig {
	acct := skua.SelectedAccount()
	if acct == nil {
		return config.Ui()
	}
	return acct.UiConfig()
}

func (skua *Skua) SelectedTabContent() ui.Drawable {
	tab := skua.tabs.Selected()
	if tab == nil {
		return nil
	}
	return tab.Content
}

func (skua *Skua) SelectedTab() *ui.Tab {
	return skua.tabs.Selected()
}

func (skua *Skua) NewTab(clickable ui.Drawable, name string, background bool) *ui.Tab {
	tab := skua.tabs.Add(clickable, name, background)
	skua.UpdateStatus()
	return tab
}

func (skua *Skua) RemoveTab(tab ui.Drawable, closeContent bool) {
	skua.tabs.Remove(tab)
	skua.UpdateStatus()
	if content, ok := tab.(ui.Closeable); ok && closeContent {
		content.Close()
	}
}

func (skua *Skua) ReplaceTab(tabSrc ui.Drawable, tabTarget ui.Drawable, name string, closeSrc bool) {
	skua.tabs.Replace(tabSrc, tabTarget, name)
	if content, ok := tabSrc.(ui.Closeable); ok && closeSrc {
		content.Close()
	}
}

func (skua *Skua) MoveTab(i int, relative bool) {
	skua.tabs.MoveTab(i, relative)
}

func (skua *Skua) PinTab() {
	skua.tabs.PinTab()
}

func (skua *Skua) UnpinTab() {
	skua.tabs.UnpinTab()
}

func (skua *Skua) NextTab() {
	skua.tabs.NextTab()
}

func (skua *Skua) PrevTab() {
	skua.tabs.PrevTab()
}

func (skua *Skua) SelectTab(name string) bool {
	ok := skua.tabs.SelectName(name)
	if ok {
		skua.UpdateStatus()
	}
	return ok
}

func (skua *Skua) SelectTabIndex(index int) bool {
	ok := skua.tabs.Select(index)
	if ok {
		skua.UpdateStatus()
	}
	return ok
}

func (skua *Skua) SelectTabAtOffset(offset int) {
	skua.tabs.SelectOffset(offset)
}

func (skua *Skua) TabNames() []string {
	return skua.tabs.Names()
}

func (skua *Skua) SelectPreviousTab() bool {
	return skua.tabs.SelectPrevious()
}

func (skua *Skua) UpdateStatus() {
	if acct := skua.SelectedAccount(); acct != nil {
		skua.statusline.Update(acct)
	} else {
		skua.statusline.Clear()
	}
}

func (skua *Skua) SetError(err string) {
	skua.statusline.SetError(err)
}

func (skua *Skua) PushStatus(text string, expiry time.Duration) *StatusMessage {
	return skua.statusline.Push(text, expiry)
}

func (skua *Skua) PushSticky(text string, expiry time.Duration) *StatusMessage {
	return skua.statusline.PushSticky(text, expiry)
}

func (skua *Skua) RemoveStatus(msg *StatusMessage) {
	skua.statusline.Remove(msg)
}

func (skua *Skua) PushError(text string) *StatusMessage {
	return skua.statusline.PushError(text)
}

func (skua *Skua) PushWarning(text string) *StatusMessage {
	return skua.statusline.PushWarning(text)
}

func (skua *Skua) PushSuccess(text string) *StatusMessage {
	return skua.statusline.PushSuccess(text)
}

func (skua *Skua) focus(item ui.Interactive) {
	if skua.focused == item {
		return
	}
	if skua.focused != nil {
		skua.focused.Focus(false)
	}
	skua.focused = item
	interactive, ok := skua.SelectedTabContent().(ui.Interactive)
	if item != nil {
		item.Focus(true)
		if ok {
			interactive.Focus(false)
		}
	} else if ok {
		interactive.Focus(true)
	}
}

func (skua *Skua) BeginExCommand(cmd string) {
	previous := skua.focused
	var tabComplete func(context.Context, string) ([]opt.Completion, string)
	if skua.simulating != 0 {
		// Don't try to draw completions for simulated events
		tabComplete = nil
	} else {
		tabComplete = skua.complete
	}
	exline := NewExLine(cmd, func(cmd string) {
		err := skua.cmd(cmd, nil, nil)
		if err != nil {
			skua.PushError(err.Error())
		}
		// only add to history if this is an unsimulated command,
		// ie one not executed from a keybinding
		if skua.simulating == 0 {
			skua.cmdHistory.Add(cmd)
		}
	}, func() {
		skua.statusbar.Pop()
		skua.focus(previous)
	}, tabComplete, skua.cmdHistory)
	skua.statusbar.Push(exline)
	skua.focus(exline)
}

func (skua *Skua) PushPrompt(prompt *ExLine) {
	skua.prompts.Push(prompt)
}

func (skua *Skua) RegisterPrompt(prompt string, cmd string) {
	p := NewPrompt(prompt, func(text string) {
		if text != "" {
			cmd += " " + opt.QuoteArg(text)
		}
		err := skua.cmd(cmd, nil, nil)
		if err != nil {
			skua.PushError(err.Error())
		}
	}, func(ctx context.Context, cmd string) ([]opt.Completion, string) {
		return nil, "" // TODO: completions
	})
	skua.prompts.Push(p)
}

func (skua *Skua) RegisterChoices(choices []Choice) {
	cmds := make(map[string]string)
	texts := []string{}
	for _, c := range choices {
		text := fmt.Sprintf("[%s] %s", c.Key, c.Text)
		if strings.Contains(c.Text, c.Key) {
			text = strings.Replace(c.Text, c.Key, "["+c.Key+"]", 1)
		}
		texts = append(texts, text)
		cmds[c.Key] = c.Command
	}
	prompt := strings.Join(texts, ", ") + "? "
	p := NewPrompt(prompt, func(text string) {
		cmd, ok := cmds[text]
		if !ok {
			return
		}
		err := skua.cmd(cmd, nil, nil)
		if err != nil {
			skua.PushError(err.Error())
		}
	}, func(ctx context.Context, cmd string) ([]opt.Completion, string) {
		return nil, "" // TODO: completions
	})
	skua.prompts.Push(p)
}

func (skua *Skua) Command(args []string) error {
	switch {
	case len(args) == 0:
		return nil // noop success, i.e. ping
	case strings.HasPrefix(args[0], "mailto:"):
		mailto, err := url.Parse(args[0])
		if err != nil {
			return err
		}
		return skua.mailto(mailto)
	case strings.HasPrefix(args[0], "mbox:"):
		return skua.mbox(args[0])
	case strings.HasPrefix(args[0], ":"):
		cmdline := args[0]
		if len(args) > 1 {
			cmdline = opt.QuoteArgs(args...).String()
		}
		defer ui.Invalidate()
		return skua.cmd(cmdline, nil, nil)
	default:
		return errors.New("command not understood")
	}
}

func (skua *Skua) DirectCommand(cmdline string) error {
	defer ui.Invalidate()
	return skua.cmd(cmdline, nil, nil)
}

// Schedule implements ipc.Handler: IPC commands run on the main loop like
// key bindings do.
func (skua *Skua) Schedule(fn func()) {
	ui.QueueFunc(fn)
}

// ReportError implements ipc.Handler for commands whose IPC client did not
// wait for the result. The IPC server has already logged the error.
func (skua *Skua) ReportError(err error) {
	skua.PushError(err.Error())
}

func (skua *Skua) mailto(addr *url.URL) error {
	var subject string
	var body string
	var acctName string
	var attachments []string
	h := &mail.Header{}
	to, err := mail.ParseAddressList(addr.Opaque)
	if err != nil && addr.Opaque != "" {
		return fmt.Errorf("could not parse to: %w", err)
	}
	h.SetAddressList("to", to)
	template := config.Templates().NewMessage
	for key, vals := range addr.Query() {
		switch strings.ToLower(key) {
		case "account":
			acctName = strings.Join(vals, "")
		case "bcc":
			list, err := mail.ParseAddressList(strings.Join(vals, ","))
			if err != nil {
				break
			}
			h.SetAddressList("Bcc", list)
		case "body":
			body = strings.Join(vals, "\r\n")
		case "cc":
			list, err := mail.ParseAddressList(strings.Join(vals, ","))
			if err != nil {
				break
			}
			h.SetAddressList("Cc", list)
		case "in-reply-to":
			for i, msgID := range vals {
				if len(msgID) > 1 && msgID[0] == '<' &&
					msgID[len(msgID)-1] == '>' {
					vals[i] = msgID[1 : len(msgID)-1]
				}
			}
			h.SetMsgIDList("In-Reply-To", vals)
		case "subject":
			subject = strings.Join(vals, ",")
			h.SetText("Subject", subject)
		case "template":
			template = strings.Join(vals, "")
			log.Tracef("template set to %s", template)
		case "attach":
			for _, path := range vals {
				// remove a potential file:// prefix.
				attachments = append(attachments, strings.TrimPrefix(path, "file://"))
			}
		default:
			// any other header gets ignored on purpose to avoid control headers
			// being injected
		}
	}

	acct := skua.SelectedAccount()
	if acctName != "" {
		if a, ok := skua.accounts[acctName]; ok && a != nil {
			acct = a
		}
	}

	if acct == nil {
		return errors.New("no account selected")
	}

	defer ui.Invalidate()

	composer, err := NewComposer(acct,
		acct.AccountConfig(), acct.Worker(),
		config.Compose().EditHeaders, template, h, nil,
		strings.NewReader(body))
	if err != nil {
		return err
	}
	composer.FocusEditor("subject")
	title := "New email"
	if subject != "" {
		title = subject
		composer.FocusTerminal()
	}
	if to == nil {
		composer.FocusEditor("to")
	}
	composer.Tab = skua.NewTab(composer, title, false)

	for _, file := range attachments {
		composer.AddAttachment(file)
	}
	return nil
}

func (skua *Skua) mbox(source string) error {
	acctConf := config.AccountConfig{}
	if selectedAcct := skua.SelectedAccount(); selectedAcct != nil {
		acctConf = *selectedAcct.acct
		info := fmt.Sprintf("Loading outgoing mbox mail settings from account [%s]", selectedAcct.Name())
		skua.PushStatus(info, 10*time.Second)
		log.Debugf(info)
	} else {
		acctConf.From = &mail.Address{Address: "user@localhost"}
	}
	acctConf.Name = "mbox"
	acctConf.Source = source
	acctConf.Default = "INBOX"
	acctConf.Archive = "Archive"
	acctConf.Postpone = "Drafts"
	acctConf.CopyTo = []string{"Sent"}

	defer ui.Invalidate()

	mboxView, err := NewAccountView(&acctConf, nil)
	if err != nil {
		skua.NewTab(errorScreen(err.Error()), acctConf.Name, false)
	} else {
		skua.accounts[acctConf.Name] = mboxView
		skua.NewTab(mboxView, acctConf.Name, false)
	}
	return nil
}

func (skua *Skua) CloseBackends() error {
	var returnErr error
	for _, acct := range skua.accounts {
		var raw any = acct.worker.Backend
		c, ok := raw.(io.Closer)
		if !ok {
			continue
		}
		err := c.Close()
		if err != nil {
			returnErr = err
			log.Errorf("Closing backend failed for %s: %v", acct.Name(), err)
		}
	}
	return returnErr
}

func (skua *Skua) AddDialog(d ui.DrawableInteractive) {
	skua.dialog = d
	skua.Invalidate()
}

func (skua *Skua) CloseDialog() {
	skua.dialog = nil
	skua.Invalidate()
}

func (skua *Skua) GetPassword(title string, prompt string) (chText chan string, chErr chan error) {
	chText = make(chan string, 1)
	chErr = make(chan error, 1)
	getPasswd := NewGetPasswd(title, prompt, func(pw string, err error) {
		defer func() {
			close(chErr)
			close(chText)
			skua.CloseDialog()
		}()
		if err != nil {
			chErr <- err
			return
		}
		chErr <- nil
		chText <- pw
	})
	skua.AddDialog(getPasswd)

	return
}

func (skua *Skua) DecryptKeys(keys []openpgp.Key, symmetric bool) (b []byte, err error) {
	for _, key := range keys {
		ident := key.Entity.PrimaryIdentity()
		chPass, chErr := skua.GetPassword("Decrypt PGP private key",
			fmt.Sprintf("Enter password for %s (%8X)\nPress <ESC> to cancel",
				ident.Name, key.PublicKey.KeyId))

		for err := range chErr {
			if err != nil {
				return nil, err
			}
			pass := <-chPass
			err = key.PrivateKey.Decrypt([]byte(pass))
			return nil, err
		}
	}
	return nil, err
}

// errorScreen is a widget that draws an error in the middle of the context
func errorScreen(s string) ui.Drawable {
	errstyle := config.Ui().GetStyle(config.STYLE_ERROR)
	text := ui.NewText(s, errstyle).Strategy(ui.TEXT_CENTER)
	grid := ui.NewGrid().Rows([]ui.GridSpec{
		{Strategy: ui.SIZE_WEIGHT, Size: ui.Const(1)},
		{Strategy: ui.SIZE_EXACT, Size: ui.Const(1)},
		{Strategy: ui.SIZE_WEIGHT, Size: ui.Const(1)},
	}).Columns([]ui.GridSpec{
		{Strategy: ui.SIZE_WEIGHT, Size: ui.Const(1)},
	})
	grid.AddChild(ui.NewFill(' ', vaxis.Style{})).At(0, 0)
	grid.AddChild(text).At(1, 0)
	grid.AddChild(ui.NewFill(' ', vaxis.Style{})).At(2, 0)
	return grid
}

func (skua *Skua) isExKey(key vaxis.Key, exKey config.KeyStroke) bool {
	return key.Matches(exKey.Key, exKey.Modifiers)
}

// CmdFallbackSearch checks cmds for the first executable available in PATH. An error is
// returned if none are found
func CmdFallbackSearch(cmds []string, silent bool) (string, error) {
	var tried []string
	for _, cmd := range cmds {
		if cmd == "" {
			continue
		}
		params := strings.Split(cmd, " ")
		_, err := exec.LookPath(params[0])
		if err != nil {
			tried = append(tried, cmd)
			if !silent {
				warn := fmt.Sprintf("cmd '%s' not found in PATH, using fallback", cmd)
				PushWarning(warn)
			}
			continue
		}
		return cmd, nil
	}
	return "", fmt.Errorf("no command found in PATH: %s", tried)
}

func (skua *Skua) keyHintPosition(uiConf *config.UIConfig) string {
	if uiConf.KeyHintPosition != "" {
		return uiConf.KeyHintPosition
	}
	sl := config.Statusline()
	idx := sl.PendingKeysColIndex()
	n := len(sl.StatusColumns)
	switch {
	case idx < 0 || n <= 1:
		return "bottom-center"
	case idx == 0:
		return "bottom-left"
	case idx == n-1:
		return "bottom-right"
	default:
		return "bottom-center"
	}
}
