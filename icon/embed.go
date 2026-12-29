// Package icon holds the icon of the program. On Windows the icon of the .exe is the resource in
// cmd/taskframe/rsrc_windows_amd64.syso (made from taskframe.ico, see tools/make_syso.py); the PNG is for the Dock on
// macOS.
package icon

import _ "embed"

// PNG is the icon as a picture.
//
//go:embed taskframe.png
var PNG []byte
