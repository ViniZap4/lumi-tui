package ui

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinizap/lumi/tui-client/image"
)

// Images in the reader are drawn by an external program (timg, chafa,
// viu): tens of milliseconds per image warm, seconds on a cold start.
// That never runs on the event loop: a missing render shows the
// embed's caption at once, the image is drawn in the background (a few
// at a time, each key once), and when it lands the program gets an
// imageReadyMsg and the reader re-lays the note out (the prose comes
// from its cache; the cursor stays).

// imagesAsText reports whether images are drawn as ANSI text in the
// reader (timg, chafa or viu on PATH); tests swap it.
var imagesAsText = image.TextRenderer

// renderImageFn draws one image as ANSI text; tests swap it.
var renderImageFn = func(path string, cw, ch int, sized bool) string {
	if !sized {
		return image.Render(path, cw)
	}
	return image.RenderSize(path, cw, ch)
}

var (
	imageRenders sync.Map      // "path@WxH" → rendered rows
	imageJobs    sync.Map      // "path@WxH" → struct{}: renders in flight
	imageGen     atomic.Uint64 // bumps whenever a render lands
	imageSlots   = make(chan struct{}, 3)
	programSend  atomic.Pointer[func(tea.Msg)]
)

// imageReadyMsg: a background image render landed (redraw).
type imageReadyMsg struct{}

// SetProgramSend points background work (image renders) at the running
// program's Send; nil detaches it (the program ended).
func SetProgramSend(send func(tea.Msg)) {
	if send == nil {
		programSend.Store(nil)
		return
	}
	programSend.Store(&send)
}

func imageKey(path string, cw, ch int) string { return fmt.Sprintf("%s@%dx%d", path, cw, ch) }

// imageRows returns the rendered rows of an image, or ok=false while it
// is being drawn in the background (started here on the first miss).
func imageRows(path string, cw, ch int, sized bool) ([]string, bool) {
	key := imageKey(path, cw, ch)
	if v, ok := imageRenders.Load(key); ok {
		return v.([]string), true
	}
	if _, busy := imageJobs.LoadOrStore(key, struct{}{}); busy {
		return nil, false
	}
	go func() {
		imageSlots <- struct{}{}
		r := renderImageFn(path, cw, ch, sized)
		<-imageSlots
		imageRenders.Store(key, strings.Split(strings.TrimRight(r, "\n"), "\n"))
		imageJobs.Delete(key)
		imageGen.Add(1)
		if send := programSend.Load(); send != nil {
			(*send)(imageReadyMsg{})
		}
	}()
	return nil, false
}
