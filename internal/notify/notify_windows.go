//go:build windows

package notify

import (
	"strconv"
	"sync"

	toast "git.sr.ht/~jackmordaunt/go-toast"
)

// push shows a Windows toast.
//
// Errors are dropped: a notification is a courtesy on top of the menu status,
// and failing to show one must never fail the operation it reports on.
func (n Notifier) push(title, body string) {
	_ = (&toast.Notification{
		AppID: n.AppID,
		Title: title,
		Body:  body,
	}).Push()
}

// ask shows a Windows toast with buttons.
//
// The activation callback is global in go-toast and must be installed before
// the first interactive toast. It fires on a COM thread, so the callback it
// invokes is responsible for getting back to its own event loop.
//
// Every prompt carries its own activation argument, and only the latest one is
// honoured: a stale "start recording" toast left in the action centre must not
// fire after a "stop recording" one has replaced it, and the other way round.
func (n Notifier) ask(title, body, accept, decline string, onAccept func()) {
	askMu.Lock()
	askSeq++
	id := "accept-" + strconv.FormatUint(askSeq, 10)
	askID, askAccept = id, onAccept
	askMu.Unlock()

	askOnce.Do(func() {
		toast.SetActivationCallback(func(args string, _ []toast.UserData) {
			askMu.Lock()
			cb := askAccept
			if args != askID {
				cb = nil
			}
			askMu.Unlock()
			if cb != nil {
				cb()
			}
		})
	})

	_ = (&toast.Notification{
		AppID:               n.AppID,
		Title:               title,
		Body:                body,
		ActivationType:      toast.Foreground,
		ActivationArguments: id,
		Actions: []toast.Action{
			{Type: toast.Foreground, Content: accept, Arguments: id},
			{Type: toast.Foreground, Content: decline, Arguments: "dismiss"},
		},
	}).Push()
}

var (
	askOnce   sync.Once
	askMu     sync.Mutex
	askSeq    uint64
	askID     string
	askAccept func()
)
