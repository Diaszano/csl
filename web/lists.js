// The list operations of the builder, kept apart from the DOM so node can test them.

const contains = (segment, list) =>
  segment.Children === list || (segment.Children ?? []).some((child) => contains(child, list));

// moveBefore moves from[i] before to[j] (j = to.length appends). It returns false, changing
// nothing, when the segment would end up inside itself.
export function moveBefore(from, i, to, j) {
  const moving = from[i];
  if (contains(moving, to)) return false;
  from.splice(i, 1);
  to.splice(from === to && i < j ? j - 1 : j, 0, moving);
  return true;
}
