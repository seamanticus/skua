package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"git.sr.ht/~rjarry/go-opt/v2"

	"github.com/seamanticus/skua/app"
	"github.com/seamanticus/skua/commands"
	"github.com/seamanticus/skua/config"
	"github.com/seamanticus/skua/lib/crypto"
	"github.com/seamanticus/skua/lib/hooks"
	"github.com/seamanticus/skua/lib/instance"
	"github.com/seamanticus/skua/lib/ipc"
	"github.com/seamanticus/skua/lib/log"
	"github.com/seamanticus/skua/lib/pinentry"
	"github.com/seamanticus/skua/lib/templates"
	"github.com/seamanticus/skua/lib/ui"
	"github.com/seamanticus/skua/lib/xdg"
	"github.com/seamanticus/skua/models"

	_ "github.com/seamanticus/skua/commands/account"
	_ "github.com/seamanticus/skua/commands/compose"
	_ "github.com/seamanticus/skua/commands/msg"
	_ "github.com/seamanticus/skua/commands/msgview"
	_ "github.com/seamanticus/skua/commands/patch"
)

func execCommand(
	cmdline string,
	acct *config.AccountConfig, msg *models.MessageInfo,
) error {
	cmdline, cmd, err := commands.ResolveCommand(cmdline, acct, msg)
	if err != nil {
		return err
	}
	err = commands.ExecuteCommand(cmd, cmdline)
	if errors.As(err, new(commands.ErrorExit)) {
		ui.Exit()
		return nil
	}
	return err
}

func getCompletions(ctx context.Context, cmdline string) ([]opt.Completion, string) {
	// complete template terms
	if options, prefix, ok := commands.GetTemplateCompletion(cmdline); ok {
		slices.Sort(options)
		completions := make([]opt.Completion, 0, len(options))
		for _, o := range options {
			completions = append(completions, opt.Completion{
				Value:       o,
				Description: "Template",
			})
		}
		return completions, prefix
	}

	args := opt.LexArgs(cmdline)

	if args.Count() < 2 && args.TrailingSpace() == "" {
		// complete command names
		var completions []opt.Completion
		for _, cmd := range commands.ActiveCommands() {
			for _, alias := range cmd.Aliases() {
				if strings.HasPrefix(alias, cmdline) {
					completions = append(completions, opt.Completion{
						Value:       alias + " ",
						Description: cmd.Description(),
					})
				}
			}
		}
		slices.SortFunc(completions, func(a, b opt.Completion) int {
			return cmp.Compare(a.Value, b.Value)
		})
		return completions, ""
	}

	// complete command arguments
	_, cmd, err := commands.ExpandAbbreviations(args.Arg(0))
	if err != nil {
		return nil, cmdline
	}
	return commands.GetCompletions(cmd, args)
}

// set at build time
var (
	Version string
	Date    string
)

func buildInfo() string {
	info := Version
	info += fmt.Sprintf(" (%s %s %s %s)",
		runtime.Version(), runtime.GOARCH, runtime.GOOS, Date)
	return info
}

type Opts struct {
	Help         bool     `opt:"-h,--help" action:"ShowHelp"`
	Version      bool     `opt:"-v,--version" action:"ShowVersion"`
	Accounts     []string `opt:"-a,--account" action:"ParseAccounts" metavar:"<name>"`
	ConfSkua     string   `opt:"-C,--skua-conf" metavar:"<file>"`
	ConfAccounts string   `opt:"-A,--accounts-conf" metavar:"<file>"`
	ConfBinds    string   `opt:"-B,--keybindings-conf" metavar:"<file>"`
	NoIPC        bool     `opt:"-I,--no-ipc"`
	Command      []string `opt:"..." required:"false" metavar:"mailto:<address> | mbox:<file> | :<command...>"`
}

func (o *Opts) ShowHelp(arg string) error {
	fmt.Println("Usage: " + opt.NewCmdSpec(os.Args[0], o).Usage())
	fmt.Print(`
Skua is an email client for your terminal.

Options:

  -h, --help         Show this help message and exit.
  -v, --version      Print version information.
  -a <name>, --account <name>
                     Load only the named account, as opposed to all configured
                     accounts. It can also be a comma separated list of names.
                     This option may be specified multiple times. The account
                     order will be preserved.
  -C <file>, --skua-conf <file>
                     Path to configuration file to be used instead of the default.
  -A <file>, --accounts-conf <file>
                     Path to configuration file to be used instead of the default.
  -B <file>, --keybindings-conf <file>
                     Path to configuration file to be used instead of the default.
  -I, --no-ipc       Run any commands in this skua instance, and don't create a
                     socket for other skua instances to communicate with this one.
  mailto:<address>   Open the composer with the address(es) in the To field.
                     If skua is already running, the composer is started in
                     this instance, otherwise skua will be started.
  mbox:<file>        Open the specified mbox file as a virtual temporary account.
  :<command...>      Run an skua command as you would in Ex-Mode.
`)
	os.Exit(0)
	return nil
}

func (o *Opts) ShowVersion(arg string) error {
	fmt.Println("skua " + log.BuildInfo)
	os.Exit(0)
	return nil
}

func (o *Opts) ParseAccounts(arg string) error {
	o.Accounts = append(o.Accounts, strings.Split(arg, ",")...)
	return nil
}

func die(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}

// connectRunning hands args to the running instance. It holds the lock
// from its first instruction but listens only once its configuration is
// loaded, which may take a passphrase prompt: a refused or missing socket
// is retried for a while.
func connectRunning(args []string) (*ipc.Response, error) {
	deadline := time.Now().Add(10 * time.Second)
	for {
		response, err := ipc.ConnectAndExec(args)
		retry := errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ENOENT)
		if !retry || time.Now().After(deadline) {
			return response, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func main() {
	defer log.PanicHandler()
	log.BuildInfo = buildInfo()

	var opts Opts

	args := opt.QuoteArgs(os.Args...)
	err := opt.ArgsToStruct(args, &opts)
	if err != nil {
		die("%s", err)
	}
	switch {
	case len(opts.Command) == 0:
		break
	case strings.HasPrefix(opts.Command[0], ":"):
	case strings.HasPrefix(opts.Command[0], "mailto:"):
	case strings.HasPrefix(opts.Command[0], "mbox:"):
		break
	default:
		die("unknown argument: %s", opts.Command[0])
	}

	// Taken before the configuration is loaded: loading runs the
	// *-cred-cmd commands, which may prompt for a passphrase.
	lock, err := instance.Lock(xdg.RuntimePath("skua.lock"))
	if errors.Is(err, instance.ErrRunning) {
		if len(opts.Command) == 0 || opts.NoIPC {
			die("%s", err)
		}
		// The running instance takes the command, whatever this
		// invocation's disable-ipc-* options say: it is the only one.
		response, ipcErr := connectRunning(opts.Command)
		if ipcErr != nil {
			die("%s and does not accept commands (disable-ipc?): %s", err, ipcErr)
		}
		switch {
		case response.Error != "":
			fmt.Printf("response: %s\n", response.Error)
		case response.Queued && os.Getenv(ipc.NoWaitEnv) == "":
			fmt.Println("response: skua is busy; the command was queued " +
				"and its result will be shown in skua")
		}
		return
	}
	if err != nil {
		die("%s", err)
	}
	// Held until the process exits; flock is released by the kernel even
	// on a crash.
	defer func() { _ = lock.Close() }()

	err = config.LoadConfigFromFile(
		nil, opts.Accounts, opts.ConfSkua, opts.ConfBinds, opts.ConfAccounts,
	)
	if err != nil {
		die("%s", err)
	}

	noIPC := opts.NoIPC || config.General().DisableIPC

	log.Infof("Starting up version %s", log.BuildInfo)

	// Inherited by every child process (hooks, filters, terminals...) so
	// that an `skua :cmd` they run does not wait on this instance.
	if err := os.Setenv(ipc.NoWaitEnv, "1"); err != nil {
		log.Warnf("failed to set %s: %v", ipc.NoWaitEnv, err)
	}

	deferLoop := make(chan struct{})

	c := crypto.New()
	err = c.Init()
	if err != nil {
		log.Warnf("failed to initialise crypto interface: %v", err)
	}
	defer c.Close()

	app.Init(c, execCommand, getCompletions, &commands.CmdHistory, deferLoop)

	err = ui.Initialize(app.Drawable())
	if err != nil {
		panic(err)
	}
	defer ui.Close()
	log.UICleanup = func() {
		ui.Close()
	}
	close(deferLoop)

	config.EnablePinentry = pinentry.Enable
	config.DisablePinentry = pinentry.Disable
	config.SetPinentryEnv = pinentry.SetCmdEnv

	startup, startupDone := context.WithCancel(context.Background())

	if !noIPC {
		as, err := ipc.StartServer(app.IPCHandler(), startup)
		if err != nil {
			log.Warnf("Failed to start Unix server: %v", err)
		} else {
			defer as.Close()
		}
	}

	// set the skua version so that we can use it in the template funcs
	templates.SetVersion(Version)
	templates.SetExecPath(config.SearchDirs)

	endStartup := func() {
		startupDone()
		if len(opts.Command) == 0 {
			return
		}
		// This is the only instance (it holds the lock): run the
		// command directly.
		err := app.Command(opts.Command)
		if err != nil {
			// no other skua instance is running, so let
			// this one stay running but show the error
			errMsg := fmt.Sprintf("Startup command (%s) failed: %s\n",
				strings.Join(opts.Command, " "), err)
			log.Errorf(errMsg)
			app.PushError(errMsg)
		}
	}

	go func() {
		defer log.PanicHandler()
		err := hooks.RunHook(&hooks.SkuaStartup{Version: Version})
		if err != nil {
			msg := fmt.Sprintf("skua-startup hook: %s", err)
			app.PushError(msg)
		}
	}()
	defer func(start time.Time) {
		err := hooks.RunHook(
			&hooks.SkuaShutdown{Lifetime: time.Since(start)},
		)
		if err != nil {
			log.Errorf("skua-shutdown hook: %s", err)
		}
	}(time.Now())
	var once sync.Once
loop:
	for {
		select {
		case event := <-ui.Events:
			ui.HandleEvent(event)
		case msg := <-app.WorkerMessages:
			app.HandleMessage(msg)
			// XXX: The app may not be 100% ready at this point.
			// The issue is that there is no real way to tell when
			// it will be ready. And in some cases, it may never be.
			// At least, we can be confident that accepting IPC
			// commands will not crash the whole process.
			once.Do(endStartup)
		case callback := <-ui.Callbacks:
			callback()
		case <-ui.Redraw:
			ui.Render()
		case <-ui.SuspendQueue:
			err = ui.Suspend()
			if err != nil {
				app.PushError(fmt.Sprintf("suspend: %s", err))
			}
		case <-ui.Quit:
			err = app.CloseBackends()
			if err != nil {
				log.Warnf("failed to close backends: %v", err)
			}
			break loop
		}
	}
}
