package main

import (
	"io/fs"
	"reflect"
	"testing"

	"taskframe/frontend"
	"taskframe/internal/app"
)

// Not for the window: the methods of app.Service that only the program itself calls.
var notForTheWindow = map[string]bool{"Start": true, "StopAll": true, "SecondLaunch": true, "FirstWindow": true}

// The window calls the methods of TaskService by name. Each one that app.Service offers must be there, with the same
// parameters and results, or the window would call a method that does not exist.
func TestServiceOffersEverything(t *testing.T) {
	inner := reflect.TypeOf(&app.Service{})
	outer := reflect.TypeOf(&TaskService{})
	for i := 0; i < inner.NumMethod(); i++ {
		m := inner.Method(i)
		if notForTheWindow[m.Name] {
			if _, there := outer.MethodByName(m.Name); there {
				t.Errorf("%s is not for the window", m.Name)
			}
			continue
		}
		o, ok := outer.MethodByName(m.Name)
		if !ok {
			t.Errorf("TaskService has no method %s", m.Name)
			continue
		}
		if o.Type.NumIn() != m.Type.NumIn() || o.Type.NumOut() != m.Type.NumOut() {
			t.Errorf("%s: parameters or results differ", m.Name)
			continue
		}
		for j := 1; j < m.Type.NumIn(); j++ {
			if o.Type.In(j) != m.Type.In(j) {
				t.Errorf("%s: parameter %d differs: %v and %v", m.Name, j, o.Type.In(j), m.Type.In(j))
			}
		}
		for j := 0; j < m.Type.NumOut(); j++ {
			if o.Type.Out(j) != m.Type.Out(j) {
				t.Errorf("%s: result %d differs", m.Name, j)
			}
		}
	}
	for i := 0; i < outer.NumMethod(); i++ {
		if _, ok := inner.MethodByName(outer.Method(i).Name); !ok {
			t.Errorf("TaskService.%s has nothing behind it", outer.Method(i).Name)
		}
	}
}

func TestDescribe(t *testing.T) {
	if got := describe("0.1.0", "2026-12-29 14:32", "b5c8e91"); got != "0.1.0 · 2026-12-29 14:32 · b5c8e91" {
		t.Errorf("describe: %q", got)
	}
	if got := describe("0.1.0", "", ""); got != "0.1.0" {
		t.Errorf("describe without parts: %q", got)
	}
}

// The window loads index.html from the top of the built-in files.
func TestFrontendIsBuiltIn(t *testing.T) {
	for _, name := range []string{"index.html", "style.css", "js/app.js", "js/backend.js", "img/taskframe.png"} {
		if _, err := fs.Stat(frontend.Files, name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
