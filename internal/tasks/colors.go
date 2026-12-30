// colors.go: the colors of projects and groups.

package tasks

import (
	"hash/fnv"
	"regexp"
	"strings"
)

// palette: the colors for projects and groups that name none. Muted, so that white or black text is readable.
var palette = []string{"#2f6fb3", "#2e8b6f", "#a35a17", "#8250a8", "#b0485a", "#4a7c2f", "#007c89", "#a1822a", "#5c6bc0", "#6b5b4b"}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// paletteColor is a color for a name, always the same one. offset makes groups differ from projects.
func paletteColor(name string, offset int) string {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(name)))
	return palette[(int(h.Sum32()%uint32(len(palette)))+offset)%len(palette)]
}

// colorOr is color if it is written as #rrggbb, else the color of the name.
func colorOr(color, name string, offset int) string {
	if colorPattern.MatchString(color) {
		return strings.ToLower(color)
	}
	return paletteColor(name, offset)
}
