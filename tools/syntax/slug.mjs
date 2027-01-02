// slug.mjs: the id of a heading for links to it ("#my-heading"), as GitHub makes it: lower case, letters, digits,
// "-" and "_" stay, spaces become "-", the rest goes. The same heading again gets "-1", "-2" ... The check of the
// anchors (links.mjs, markdown.mjs) needs the same ids as the pages that the Markdown files become.

// The id of one heading. seen counts the ids of the text so far (a Map).
export function slug(text, seen) {
  const base = String(text).trim().toLowerCase().replace(/[^\p{L}\p{N}\p{M} _-]/gu, "").replace(/ /g, "-");
  const count = seen.get(base) || 0;
  seen.set(base, count + 1);
  return count ? `${base}-${count}` : base;
}
