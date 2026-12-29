// TaskFrame runs the tasks of a project in a window of its own: every project has a folder .tasks with one
// folder for each task (see FORMAT.md). It is a Wails program for Windows, Linux and macOS.
//
// The program follows the MVC pattern:
//
//	Model       project.go, store.go, trust.go, decode.go   read the project, remember, check, read output
//	Controller  service.go, runner.go, windows.go           the calls from the window, the processes, the windows
//	            frontend/js/app.js                          what happens on buttons and keys
//	View        frontend/                                   the page: head, list of tasks, form, output
//
// main.go only puts the parts together.
package main

import (
	"embed"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// assets is the folder frontend/ with the user interface, built into the program.
//
//go:embed all:frontend
var assets embed.FS

func main() {
	service := newTaskService(&memory{dir: configDir()})

	options := application.Options{
		Name:     "TaskFrame",
		Icon:     appIcon, // Dock icon on macOS, see icon_darwin.go
		Services: []application.Service{application.NewService(service)},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		OnShutdown: func() {
			service.stopAll()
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
				service.secondLaunch(data.Args, data.WorkingDir)
			},
		}
	}
	app := application.New(options)
	service.app = app
	service.emit = func(name string, data any) { app.Event.Emit(name, data) }

	wd, _ := os.Getwd()
	service.newWindow(projectArg(os.Args[1:], wd))

	if err := app.Run(); err != nil {
		panic(err)
	}
}
