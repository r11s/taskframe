// TaskFrame runs the tasks of a project in a window of its own: every project has a folder .tasks with one
// folder for each task (see docs/FORMAT.md). It is a Wails program for Windows, Linux and macOS.
//
// The program follows the MVC pattern:
//
//	Model       internal/tasks   read the project, check the inputs, variables, lists of choices, the fingerprint
//	            internal/store   remember (recent projects, what the user allowed)
//	Controller  internal/app     the calls from the window, the running of tasks, the windows
//	            internal/proc    start and end programs (differs between Windows and the rest)
//	            frontend/js/app.js   what happens on buttons and keys
//	View        frontend/        the page: head, list of tasks, form, output
//
// This package only puts the parts together: the Wails service (service.go), the version, the icon.
package main

import (
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"taskframe/frontend"
	"taskframe/internal/app"
	"taskframe/internal/store"
)

func main() {
	svc := app.New(app.Config{Memory: store.New(store.ConfigDir()), Version: describe(version, built, commit)})

	options := application.Options{
		Name:     "TaskFrame",
		Icon:     appIcon, // Dock icon on macOS, see icon_darwin.go
		Services: []application.Service{application.NewService(&TaskService{svc: svc})},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(frontend.Files)},
		OnShutdown: func() {
			svc.StopAll()
		},
	}
	// Starting the program again while it runs opens the project in the running one. Where the system
	// cannot do that (no session bus on Linux), every start is a program of its own.
	if singleInstancePossible() {
		options.SingleInstance = &application.SingleInstanceOptions{
			UniqueID: "io.github.r11s.taskframe",
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				if len(data.Args) > 0 {
					data.Args = data.Args[1:] // the first is the name of the program
				}
				svc.SecondLaunch(data.Args, data.WorkingDir)
			},
		}
	}
	wails := application.New(options)
	svc.Start(wails)

	wd, _ := os.Getwd()
	svc.FirstWindow(os.Args[1:], wd)

	if err := wails.Run(); err != nil {
		panic(err)
	}
}
