// windows.go: one window for each project. A project has at most one window (two windows in one folder could
// start two builds at once); opening it again brings that window to the front.

package app

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"taskframe/internal/store"
)

const (
	windowWidth  = 1000
	windowHeight = 680
	windowMinW   = 640
	windowMinH   = 420
)

// pwin is a window and the project it shows ("" for the start view).
type pwin struct {
	win     *application.WebviewWindow
	project string
}

// OpenResult is the answer of OpenProject and ChooseProject. Navigate: the window that asked had no project, it
// shows this one itself (the page loads /?project=Path). Focused: a window had it already, that one is in front now.
type OpenResult struct {
	Err      string `json:"err"`
	Detail   string `json:"detail"`
	Cancel   bool   `json:"cancelled"`
	Navigate bool   `json:"navigate"`
	Focused  bool   `json:"focused"`
	Path     string `json:"path"`
}

// windowID is the id of the window that made a call, 0 if the call has none.
func windowID(ctx context.Context) uint {
	if w, ok := ctx.Value(application.WindowKey).(application.Window); ok && w != nil {
		return w.ID()
	}
	return 0
}

// windowOf finds the window of a call. A window that has just been made may not be in the list yet.
func (s *Service) windowOf(ctx context.Context) *pwin {
	id := windowID(ctx)
	for try := 0; try < 20; try++ {
		s.mu.Lock()
		for _, w := range s.wins {
			if id != 0 && w.win.ID() == id {
				s.mu.Unlock()
				return w
			}
		}
		var first *pwin
		if len(s.wins) > 0 {
			first = s.wins[0]
		}
		s.mu.Unlock()
		if id == 0 {
			return first
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

func (w *pwin) bringToFront() {
	if w.win.IsMinimised() {
		w.win.UnMinimise()
	}
	w.win.Show()
	w.win.Focus()
}

// newWindow opens a window for the project ("" for the start view).
func (s *Service) newWindow(project string) *pwin {
	options := application.WebviewWindowOptions{
		Title:     "TaskFrame",
		Width:     windowWidth,
		Height:    windowHeight,
		MinWidth:  windowMinW,
		MinHeight: windowMinH,
		URL:       "/",
	}
	if project != "" {
		options.URL = "/?project=" + url.QueryEscape(project)
	}
	s.mu.Lock()
	n := len(s.wins)
	s.mu.Unlock()
	if n > 0 { // the next window lies a little beside the one before
		options.InitialPosition = application.WindowXY
		options.X, options.Y = 120+40*(n%8), 100+40*(n%8)
	}
	w := &pwin{project: project}
	w.win = s.app.Window.NewWithOptions(options)
	s.mu.Lock()
	s.wins = append(s.wins, w)
	s.mu.Unlock()
	w.win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { s.windowGone(w) })
	return w
}

// windowGone: the window closed. What runs in its project ends; the last window ends the program.
func (s *Service) windowGone(w *pwin) {
	s.mu.Lock()
	for i, other := range s.wins {
		if other == w {
			s.wins = append(s.wins[:i], s.wins[i+1:]...)
			break
		}
	}
	last := len(s.wins) == 0 && !s.quitting
	if last {
		s.quitting = true
	}
	s.mu.Unlock()
	if w.project != "" {
		s.cancelKey(store.SameKey(w.project))
	}
	if last {
		go s.app.Quit()
	}
}

// Attach is the first call of a window: it says which project it shows (the program knows it from the address
// of the page), and the title of the window is made from its name.
func (s *Service) Attach(ctx context.Context, project, name string) {
	w := s.windowOf(ctx)
	if w == nil {
		return
	}
	if project != "" {
		if abs, err := filepath.Abs(project); err == nil {
			s.mu.Lock()
			w.project = abs
			s.mu.Unlock()
		}
	}
	title := "TaskFrame"
	if name != "" {
		title = fmt.Sprintf("%s – TaskFrame", name)
	}
	w.win.SetTitle(title)
}

// OpenProject shows a project in a window: the window that has it comes to the front, the window of the call
// shows it if it has no project, else a new window opens.
func (s *Service) OpenProject(ctx context.Context, path string) OpenResult {
	return s.open(s.windowOf(ctx), path)
}

// placement is what happens with a project that is to be shown.
type placement int

const (
	focusExisting placement = iota // a window has it: that one comes to the front
	showHere                       // the window that asked has no project: it shows this one
	openNewWindow                  // a window of its own
)

// place decides what to do with a project. projects holds the project of every window ("" for a start view), from
// is the index of the window that asked (-1 if none). For focusExisting the second result is the window that has the
// project, and closeFrom tells that the window that asked was an empty start view that is not needed any more.
func place(projects []string, from int, project string) (act placement, target int, closeFrom bool) {
	for i, p := range projects {
		if p != "" && store.SameKey(p) == store.SameKey(project) {
			return focusExisting, i, from >= 0 && from != i && projects[from] == ""
		}
	}
	if from >= 0 && projects[from] == "" {
		return showHere, from, false
	}
	return openNewWindow, -1, false
}

func (s *Service) open(from *pwin, path string) OpenResult {
	abs, err := filepath.Abs(path)
	if err != nil {
		return OpenResult{Err: "notFound", Detail: err.Error()}
	}
	st, err := os.Stat(abs)
	if err != nil {
		return OpenResult{Err: "notFound", Detail: err.Error()}
	}
	if !st.IsDir() {
		return OpenResult{Err: "notFolder"}
	}
	s.mu.Lock()
	projects := make([]string, len(s.wins))
	fromIndex := -1
	for i, w := range s.wins {
		projects[i] = w.project
		if w == from {
			fromIndex = i
		}
	}
	act, target, closeFrom := place(projects, fromIndex, abs)
	var existing *pwin
	switch act {
	case focusExisting:
		existing = s.wins[target]
	case showHere:
		from.project = abs
	}
	s.mu.Unlock()
	switch act {
	case focusExisting:
		existing.bringToFront()
		if closeFrom {
			go func() { // the empty start window is not needed any more
				time.Sleep(30 * time.Millisecond)
				from.win.Close()
			}()
		}
		return OpenResult{Focused: true, Path: abs}
	case showHere:
		return OpenResult{Navigate: true, Path: abs}
	}
	s.newWindow(abs)
	return OpenResult{Path: abs}
}

// ChooseProject lets the user choose a folder and shows it as OpenProject does.
func (s *Service) ChooseProject(ctx context.Context) OpenResult {
	from := s.windowOf(ctx)
	dialog := s.app.Dialog.OpenFile().
		CanChooseFiles(false).
		CanChooseDirectories(true).
		SetTitle("TaskFrame")
	if from != nil {
		dialog = dialog.AttachToWindow(from.win)
	}
	if dir := s.startDir(); dir != "" {
		dialog = dialog.SetDirectory(dir)
	}
	path, err := dialog.PromptForSingleSelection()
	if err != nil || path == "" {
		return OpenResult{Cancel: true}
	}
	return s.open(from, path)
}

// startDir is where the dialog starts: the folder that holds the last project.
func (s *Service) startDir() string {
	if list := s.mem.Recent(); len(list) > 0 {
		return filepath.Dir(list[0])
	}
	home, _ := os.UserHomeDir()
	return home
}

// secondLaunch: the program was started again (command line, file manager): the project in it opens here.
func (s *Service) secondLaunch(args []string, wd string) {
	if project := projectArg(args, wd); project != "" {
		s.open(nil, project)
		return
	}
	s.mu.Lock()
	var first *pwin
	if len(s.wins) > 0 {
		first = s.wins[0]
	}
	s.mu.Unlock()
	if first != nil {
		first.bringToFront()
	} else {
		s.newWindow("")
	}
}

// projectArg is the first folder that the command line names ("" if none).
func projectArg(args []string, wd string) string {
	for _, arg := range args {
		if arg == "" || len(arg) > 5 && arg[:5] == "-psn_" {
			continue
		}
		path := arg
		if wd != "" && !filepath.IsAbs(path) {
			path = filepath.Join(wd, path)
		}
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			return path
		}
	}
	return ""
}

// StopAll ends the programs of all tasks (the program is closing).
func (s *Service) StopAll() { s.stopAll() }

// SecondLaunch is the program started a second time, with these arguments in this folder: it opens the project in a
// window of the program that runs already.
func (s *Service) SecondLaunch(args []string, wd string) { s.secondLaunch(args, wd) }

// FirstWindow opens the first window: the project that the arguments name, else the start view.
func (s *Service) FirstWindow(args []string, wd string) { s.newWindow(projectArg(args, wd)) }
