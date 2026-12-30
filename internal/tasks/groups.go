// groups.go: the groups of the list: names with a parent ("Build / Go"), and their order.

package tasks

import (
	"strings"
)

// normalizeGroup is the name of a group as it is used: blanks around the parts removed, and "Parent/Child" kept only
// when both parts are there (else the slashes are dropped).
func normalizeGroup(name string) string {
	name = strings.TrimSpace(name)
	if i := strings.Index(name, "/"); i >= 0 {
		parent, child := strings.TrimSpace(name[:i]), strings.TrimSpace(name[i+1:])
		if parent != "" && child != "" {
			return parent + "/" + child
		}
		return strings.TrimSpace(strings.Trim(name, "/ \t"))
	}
	return name
}

// splitGroup is the parent and the title of a normalized group name.
func splitGroup(name string) (parent, title string) {
	if i := strings.Index(name, "/"); i > 0 {
		return name[:i], name[i+1:]
	}
	return "", name
}

// arrangeGroups makes the list of groups for the window: the ones of project.json first, in its order, then those that
// only a task names; a group inside another comes right after its parent (which is added if nobody listed it). A
// group has its own color if project.json gives a valid one; else a group inside another has the color of the parent,
// and a group of the top level one chosen from its name.
func arrangeGroups(listed []Group, tasks []Task) []Group {
	var names []string
	raw := map[string]string{}
	collapsed := map[string]bool{}
	add := func(name, color string) {
		if name == "" {
			return
		}
		if parent, _ := splitGroup(name); parent != "" {
			if _, ok := raw[parent]; !ok {
				names = append(names, parent)
				raw[parent] = ""
			}
		}
		if _, ok := raw[name]; ok {
			if raw[name] == "" && colorPattern.MatchString(color) {
				raw[name] = color
			}
			return
		}
		names = append(names, name)
		if colorPattern.MatchString(color) {
			raw[name] = strings.ToLower(color)
		} else {
			raw[name] = ""
		}
	}
	for _, g := range listed {
		add(normalizeGroup(g.Name), g.Color)
		if g.Collapsed && normalizeGroup(g.Name) != "" {
			collapsed[normalizeGroup(g.Name)] = true
		}
	}
	for _, task := range tasks {
		add(task.Group, "")
	}
	resolved := map[string]string{}
	out := make([]Group, 0, len(names))
	emit := func(name string) {
		parent, title := splitGroup(name)
		color := raw[name]
		if color == "" {
			if parent != "" {
				color = resolved[parent]
			} else {
				color = paletteColor(name, 3)
			}
		}
		resolved[name] = color
		out = append(out, Group{Name: name, Title: title, Parent: parent, Color: color, Collapsed: collapsed[name]})
	}
	for _, top := range names {
		if parent, _ := splitGroup(top); parent != "" {
			continue
		}
		emit(top)
		for _, name := range names {
			if parent, _ := splitGroup(name); parent == top {
				emit(name)
			}
		}
	}
	return out
}

func containsInt(list []int, n int) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
}
