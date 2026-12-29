package tasks

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseChoices(t *testing.T) {
	got := parseChoices("main\n\n  dev  \nmain\nbad\x01line\nfeature/x\r\n" + strings.Repeat("x", 201) + "\n")
	if want := []string{"main", "dev", "feature/x"}; !reflect.DeepEqual(got, want) {
		t.Errorf("choices: %q, want %q", got, want)
	}
	var many strings.Builder
	for i := 0; i < 500; i++ {
		many.WriteString("b" + strings.Repeat("0", 3) + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + "\n")
	}
	if n := len(parseChoices(many.String())); n != maxChoices {
		t.Errorf("at most %d choices, got %d", maxChoices, n)
	}
}

func TestCheckFieldsOptionsFrom(t *testing.T) {
	ok, detail := checkFields([]Field{{Name: "branch", Type: "choice", OptionsFrom: []string{"git", "branch"}}})
	if detail != "" || len(ok) != 1 || ok[0].Type != "choice" || len(ok[0].OptionsFrom) != 2 {
		t.Errorf("a choice with optionsFrom: %v %+v", detail, ok)
	}
	for name, f := range map[string]Field{
		"both":    {Name: "a", Type: "choice", Options: []string{"x"}, OptionsFrom: []string{"git"}},
		"control": {Name: "a", Type: "choice", OptionsFrom: []string{"git", "a\x01b"}},
		"empty":   {Name: "a", Type: "choice", OptionsFrom: []string{" "}},
		"toomany": {Name: "a", Type: "choice", OptionsFrom: make([]string, 21)},
	} {
		if _, detail := checkFields([]Field{f}); detail == "" {
			t.Errorf("%s should be refused", name)
		}
	}
	// a text field may have a default with variables, whatever its pattern
	if _, detail := checkFields([]Field{{Name: "m", Default: "{date} {git.files}", Pattern: "[a-z]+"}}); detail != "" {
		t.Errorf("default with variables: %s", detail)
	}
}

// choiceProject makes a project with a task whose field "branch" has its list from the helper "choices".
