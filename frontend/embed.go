// Package frontend holds the user interface (HTML, CSS and JavaScript in this folder) so that the program can carry
// it inside.
package frontend

import "embed"

// Files is this folder as the window loads it: index.html at the top.
//
//go:embed index.html style.css js img
var Files embed.FS
