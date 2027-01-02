// lists.js: which tasks the list on the left shows: all of them in their groups, or the favorites (the tasks that were
// started most often, see favoriteTasks in model.js).

import { FAVORITES, favoriteTasks, visualOrder } from "./model.js";
import { state } from "./state.js";

export function favorites() {
  return state.info ? favoriteTasks(visualOrder(state.groups), state.usage) : [];
}

// Which list the window shows: "fav" or "all". A project with few tasks needs no favorites. Not chosen yet: the
// favorites if there are any.
function effectiveView() {
  if (!state.info || state.info.tasks.length <= FAVORITES.max) return "all";
  return state.listView || (favorites().length ? "fav" : "all");
}

// What the list shows: its groups (the favorites are one list without heads) and which groups are open.
export function shownList() {
  if (effectiveView() === "all") return { groups: state.groups, open: state.open, favorites: false };
  const tasks = favorites();
  return { groups: tasks.length ? [{ name: "", title: "", parent: "", level: 0, color: "", tasks }] : [], open: new Map(), favorites: true };
}

// The group of the selected task gives the colors of its form.
export function groupOf(task) {
  const group = state.groups.find(function findGroup(group) { return group.tasks.some(function someTask(x) { return x.id === task.id; }); });
  return group?.color ? group.color : state.info.color;
}
