package ui

import (
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	"github.com/seamanticus/skua/config"
	"github.com/seamanticus/skua/lib/log"
	"go.rockorager.dev/vaxis"
)

// Use unbuffered channels (always blocking unless somebody can read
// immediately) We are merely using this as a proxy to the internal vaxis event
// channel.
var Events = make(chan vaxis.Event)

var Quit = make(chan struct{})

var Callbacks = make(chan func(), 50)

// QueueFunc queues a function to be called in the main goroutine. This can be
// used to prevent race conditions from delayed functions
func QueueFunc(fn func()) {
	Callbacks <- fn
}

// Use a buffered channel of size 1 to avoid blocking callers of Invalidate()
var Redraw = make(chan bool, 1)

// Invalidate marks the entire UI as invalid and request a redraw as soon as
// possible. Invalidate can be called from any goroutine and will never block.
func Invalidate() {
	if state.dirty.Swap(1) != 1 {
		Redraw <- true
	}
}

var state struct {
	content DrawableInteractive
	ctx     *Context
	vx      *vaxis.Vaxis
	popover *Popover
	dirty   atomic.Uint32 // == 1 if render has been queued in Redraw channel
	// == 1 if suspend is pending
	suspending atomic.Uint32
	refresh    atomic.Uint32 // == 1 if a refresh has been queued
	// alpha is nil unless the terminal applies theme-background-alpha;
	// seeThrough is then the colour drawn as the terminal default.
	alpha      *translucency
	seeThrough vaxis.Color
}

func Initialize(content DrawableInteractive) error {
	opts := vaxis.Options{
		DisableMouse: !config.Ui().MouseEnabled,
		WithTTY:      "/dev/tty",
	}
	vx, err := vaxis.New(opts)
	if err != nil {
		return err
	}

	vx.Window().Clear()
	vx.HideCursor()

	state.content = content
	state.vx = vx
	state.ctx = NewContext(state.vx, onPopover)
	vx.SetTitle("skua")
	state.alpha = startTranslucency(vx)

	Invalidate()
	if beeper, ok := content.(DrawableInteractiveBeeper); ok {
		beeper.OnBeep(vx.Bell)
	}
	content.Focus(true)

	go func() {
		defer log.PanicHandler()
		for event := range vx.Events() {
			Events <- event
		}
	}()

	go func() {
		defer log.PanicHandler()
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
		<-sig
		Exit()
	}()

	return nil
}

func onPopover(p *Popover) {
	state.popover = p
}

func Exit() {
	close(Quit)
}

var SuspendQueue = make(chan bool, 1)

func QueueSuspend() {
	if state.suspending.Swap(1) != 1 {
		SuspendQueue <- true
	}
}

// SuspendScreen should be called from the main thread.
func SuspendScreen() {
	state.alpha.pause()
	_ = state.vx.Suspend()
}

func ResumeScreen() {
	err := state.vx.Resume()
	state.alpha.resume()
	if err != nil {
		log.Errorf("ui: cannot resume after suspend: %v", err)
	}
	Invalidate()
}

func Suspend() error {
	var err error
	if state.suspending.Swap(0) != 0 {
		state.alpha.pause()
		err = state.vx.Suspend()
		if err == nil {
			sigcont := make(chan os.Signal, 1)
			signal.Notify(sigcont, syscall.SIGCONT)
			err = syscall.Kill(0, syscall.SIGTSTP)
			if err == nil {
				<-sigcont
			}
			signal.Reset(syscall.SIGCONT)
			err = state.vx.Resume()
			state.alpha.resume()
			state.content.Draw(state.ctx)
			state.vx.Render()
		}
	}
	return err
}

func Close() {
	state.alpha.close()
	state.vx.Close()
}

func QueueRefresh() {
	if state.refresh.Swap(1) != 1 {
		Invalidate()
	}
}

func Vaxis() *vaxis.Vaxis {
	return state.vx
}

func PushClipboard(text string) {
	state.vx.ClipboardPush(text)
}

func Render() {
	if state.dirty.Swap(0) != 0 {
		state.vx.Window().Clear()
		state.seeThrough = state.alpha.background()
		// Paint the theme's background everywhere, so no gap between
		// widgets shows the terminal's own.
		state.vx.Window().Fill(vaxis.Cell{
			Grapheme: " ", Width: 1,
			Style: seeThrough(config.Ui().GetStyle(config.STYLE_DEFAULT)),
		})
		// reset popover for the next Draw
		state.popover = nil
		state.vx.HideCursor()
		state.content.Draw(state.ctx)
		if state.popover != nil {
			// if the Draw resulted in a popover, draw it
			state.popover.Draw(state.ctx)
		}
		switch state.refresh.Swap(0) {
		case 0:
			state.vx.Render()
		case 1:
			state.vx.Refresh()
		}
	}
}

func HandleEvent(event vaxis.Event) {
	switch event := event.(type) {
	case vaxis.Resize:
		state.vx.Resize(event)
		state.ctx = NewContext(state.vx, onPopover)
		Invalidate()
	case vaxis.Redraw:
		Invalidate()
	default:
		// We never care about num or caps lock. Remove them so it
		// doesn't interfere with key matching
		if key, ok := event.(vaxis.Key); ok {
			if ignoredKey(key) {
				return
			}
			log.Tracef("registered key event: %#v", key)
			key.Modifiers &^= vaxis.ModCapsLock
			key.Modifiers &^= vaxis.ModNumLock
			event = remapKeys(key)
		}
		// if we have a popover, and it can handle the event, it does so
		if state.popover == nil || !state.popover.Event(event) {
			// otherwise, we send the event to the main content
			state.content.Event(event)
		}
	}
}

func remapKeys(key vaxis.Key) vaxis.Key {
	// accept number block <CR> as regular <CR>
	switch key.Keycode {
	case vaxis.KeyKeyPadEnter:
		key.Keycode = vaxis.KeyEnter
	case vaxis.KeyKeyPadUp:
		key.Keycode = vaxis.KeyUp
	case vaxis.KeyKeyPadDown:
		key.Keycode = vaxis.KeyDown
	case vaxis.KeyKeyPadLeft:
		key.Keycode = vaxis.KeyLeft
	case vaxis.KeyKeyPadRight:
		key.Keycode = vaxis.KeyRight
	}
	return key
}

// ignoredKey reports key events that are not key presses for any widget.
// vaxis enables every kitty keyboard flag, so terminals supporting the
// protocol also report releases, and modifiers pressed on their own: a
// Shift between the two keys of "zM" would otherwise break the binding.
// Repeats stay presses.
func ignoredKey(key vaxis.Key) bool {
	return key.EventType == vaxis.EventRelease ||
		key.Keycode >= vaxis.KeyLeftShift && key.Keycode <= vaxis.KeyL5Shift
}
