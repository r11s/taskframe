// add.go: what adding a toolchain to a project would do (Plan) and doing it (Add). The rules:
//   - a task that the project has already is never changed: "same" is skipped because there is nothing to do,
//     "different" is skipped because it is the person's own version now;
//   - a flow brings the tasks it needs with it, unless the project has a task with that name already (then the
//     flow uses that one);
//   - only the groups that the new tasks use are added to project.json;
//   - when the project does not load cleanly afterwards, everything that was written is taken back.

package toolchain

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"taskframe/internal/tasks"
)

// Status of a task of a toolchain in relation to a project.
const (
	StatusNew       = "new"       // the project has no such task: it would be added
	StatusSame      = "same"      // the project has this task, with the same content
	StatusDifferent = "different" // the project has a task with this name that says something else: it stays as it is
)

// PlanItem is one task of a toolchain in relation to a project.
type PlanItem struct {
	Item
	Status string `json:"status"`
	// Needs lists the tasks that a flow needs and that the project does not have yet (they come along).
	Needs []string `json:"needs"`
}

// Plan is what adding would do: nothing is written to make it.
type Plan struct {
	Items     []PlanItem `json:"items"`
	NewGroups []string   `json:"newGroups"`
	// Room is how many more tasks the project may have.
	Room int `json:"room"`
}

// Plan compares the toolchain with the project.
func (tc *Toolchain) Plan(project string) (Plan, error) {
	loaded := tasks.Load(project, tc.goos)
	if loaded.Info.Err != "" {
		return Plan{}, fmt.Errorf("%s %s", loaded.Info.Err, loaded.Info.Detail)
	}
	plan := Plan{Room: tasks.MaxTasks - len(loaded.Info.Tasks)}
	status := map[string]string{}
	for _, it := range tc.Items {
		st := StatusNew
		if tasks.TaskExists(project, it.ID) {
			st = StatusDifferent
			if have, err := tasks.ReadTaskFile(project, it.ID); err == nil && have != nil && tasks.SameJSON(have, it.data) {
				st = StatusSame
			}
		}
		status[it.ID] = st
	}
	for _, it := range tc.Items {
		pi := PlanItem{Item: it, Status: status[it.ID], Needs: []string{}}
		for _, step := range it.Steps {
			if status[step] == StatusNew {
				pi.Needs = append(pi.Needs, step)
			}
		}
		plan.Items = append(plan.Items, pi)
	}
	sort.SliceStable(plan.Items, func(i, j int) bool {
		a, b := plan.Items[i], plan.Items[j]
		if a.Group != b.Group {
			return a.Group < b.Group
		}
		if a.Order != b.Order {
			return a.Order < b.Order
		}
		return a.ID < b.ID
	})
	// the groups that the new tasks use and project.json does not list yet
	var fresh []Item
	for _, pi := range plan.Items {
		if pi.Status == StatusNew {
			fresh = append(fresh, pi.Item)
		}
	}
	listed := map[string]bool{}
	for _, name := range tasks.ListedGroups(project) {
		listed[name] = true
	}
	plan.NewGroups = []string{}
	for _, g := range tc.groupsFor(fresh) {
		if !listed[g.Name] {
			plan.NewGroups = append(plan.NewGroups, g.Name)
		}
	}
	return plan, nil
}

// Result is what Add did. Skipped are the tasks that were left as they are because the project has a different task
// with that name.
type Result struct {
	Added   []string `json:"added"`
	Same    []string `json:"same"`
	Skipped []string `json:"skipped"`
	Groups  []string `json:"groups"`
}

// wantedItems is the tasks to add (the ones asked for, and what the flows among them need), in the order in which
// they are written: tasks before the flows that use them.
func (tc *Toolchain) wantedItems(ids []string) ([]Item, error) {
	byID := map[string]Item{}
	for _, it := range tc.Items {
		byID[it.ID] = it
	}
	want := map[string]bool{}
	var add func(id string, from string) error
	add = func(id, from string) error {
		it, ok := byID[id]
		if !ok {
			if from == "" {
				return fmt.Errorf("the toolchain has no task %q", id)
			}
			return fmt.Errorf("flow %s needs the task %q, which the toolchain does not have", from, id)
		}
		if it.Problem != "" {
			if from == "" {
				return fmt.Errorf("the task %q does not work on this system", id)
			}
			return fmt.Errorf("flow %s needs the task %q, which does not work on this system", from, id)
		}
		if want[id] {
			return nil
		}
		want[id] = true
		for _, step := range it.Steps {
			if err := add(step, id); err != nil {
				return err
			}
		}
		return nil
	}
	for _, id := range ids {
		if err := add(id, ""); err != nil {
			return nil, err
		}
	}
	var out []Item
	for _, it := range tc.Items {
		if want[it.ID] && !it.Flow {
			out = append(out, it)
		}
	}
	for _, it := range tc.Items {
		if want[it.ID] && it.Flow {
			out = append(out, it)
		}
	}
	return out, nil
}

// groupsFor is the groups of project.json that tasks in these groups need: each group, and the group above it.
func (tc *Toolchain) groupsFor(items []Item) []tasks.GroupDef {
	used := map[string]bool{}
	for _, it := range items {
		g := strings.TrimSpace(it.Group)
		if g == "" {
			continue
		}
		used[g] = true
		if i := strings.Index(g, "/"); i > 0 {
			used[g[:i]] = true
		}
	}
	var out []tasks.GroupDef
	for _, g := range tc.Groups {
		if used[strings.TrimSpace(g.Name)] {
			out = append(out, g)
		}
	}
	return out
}

// Add copies the tasks with these ids (and what their flows need) into the project. See the rules at the top.
func (tc *Toolchain) Add(project string, ids []string) (Result, error) {
	res := Result{Added: []string{}, Same: []string{}, Skipped: []string{}, Groups: []string{}}
	if len(ids) == 0 {
		return res, errors.New("no task was chosen")
	}
	plan, err := tc.Plan(project)
	if err != nil {
		return res, err
	}
	items, err := tc.wantedItems(ids)
	if err != nil {
		return res, err
	}
	status := map[string]string{}
	for _, pi := range plan.Items {
		status[pi.ID] = pi.Status
	}
	var write []Item
	for _, it := range items {
		switch status[it.ID] {
		case StatusSame:
			res.Same = append(res.Same, it.ID)
		case StatusDifferent:
			res.Skipped = append(res.Skipped, it.ID)
		default:
			write = append(write, it)
		}
	}
	if len(write) > plan.Room {
		return res, fmt.Errorf("the project may have %d tasks at most", tasks.MaxTasks)
	}
	if len(write) == 0 {
		return res, nil
	}

	// write; undo everything when something fails
	var undo []func()
	rollback := func() {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
	}
	for _, it := range write {
		made, err := tasks.CreateTask(project, it.ID, it.data)
		if made {
			undo = append(undo, func() { tasks.RemoveEmptyTasksDir(project) })
		}
		if err != nil {
			rollback()
			return Result{Added: []string{}, Same: []string{}, Skipped: []string{}, Groups: []string{}}, fmt.Errorf("%s: %w", it.ID, err)
		}
		id := it.ID
		undo = append(undo, func() { _ = tasks.RemoveTask(project, id) })
		res.Added = append(res.Added, it.ID)
	}
	groups, undoGroups, err := tasks.AddGroups(project, tc.groupsFor(write))
	if err != nil {
		rollback()
		return Result{Added: []string{}, Same: []string{}, Skipped: []string{}, Groups: []string{}}, err
	}
	undo = append(undo, func() { _ = undoGroups() })
	if groups != nil {
		res.Groups = groups
	}

	// the project must load cleanly: no new task with a problem, no flow with a missing step
	loaded := tasks.Load(project, tc.goos)
	added := map[string]bool{}
	for _, id := range res.Added {
		added[id] = true
	}
	for _, t := range loaded.Info.Tasks {
		if added[t.ID] && t.Problem != "" {
			rollback()
			return Result{Added: []string{}, Same: []string{}, Skipped: []string{}, Groups: []string{}},
				fmt.Errorf("task %s would not work in this project: %s %s", t.ID, t.Problem, t.Detail)
		}
	}
	return res, nil
}
