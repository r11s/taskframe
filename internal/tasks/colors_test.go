package tasks

import (
	"testing"
)

func TestColors(t *testing.T) {
	if paletteColor("monacoframe", 0) != paletteColor("MonacoFrame", 0) {
		t.Error("the color of a name does not depend on the case")
	}
	if colorOr("#ABCDEF", "x", 0) != "#abcdef" {
		t.Error("a color is written in lower case")
	}
	for _, bad := range []string{"", "red", "#fff", "#12345g", "123456", "#1234567"} {
		if got := colorOr(bad, "x", 0); got != paletteColor("x", 0) {
			t.Errorf("colorOr(%q) = %s, want the color of the name", bad, got)
		}
	}
	for i := 0; i < 30; i++ {
		if !colorPattern.MatchString(paletteColor("name"+string(rune('a'+i)), 3)) {
			t.Fatal("a color of the palette is not #rrggbb")
		}
	}
}
