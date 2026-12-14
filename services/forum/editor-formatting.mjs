// Use Answer's Markdown tree to distinguish structural marks from literal text.
function contentBounds(line, tree) {
  let { from, to } = line;
  let heading;
  let separator = '';
  const skipSpaces = () => {
    while (from < to && /[ \t]/.test(line.text[from - line.from])) from += 1;
  };
  skipSpaces();
  while (from < to) {
    const node = tree.resolve(from, 1);
    if (node.name === 'HeaderMark') heading = from;
    else if (!['QuoteMark', 'ListMark', 'TaskMarker'].includes(node.name))
      break;
    from = node.to;
    skipSpaces();
    separator = from === node.to && from === to ? ' ' : '';
    if (heading !== undefined) break;
  }
  for (let node = tree.resolve(from, 1); node; node = node.parent) {
    if (['FencedCode', 'CodeBlock', 'HorizontalRule'].includes(node.name))
      return null;
  }
  const trimEnd = () => {
    while (to > from && /[ \t]/.test(line.text[to - 1 - line.from])) to -= 1;
  };
  trimEnd();
  if (heading !== undefined && to > from) {
    const last = tree.resolve(to, -1);
    if (last.name === 'HeaderMark') {
      to = last.from;
      trimEnd();
    }
  }
  return { from, to, heading, separator };
}

// Neither an insertion nor the edge of a selection may split a literal.
function inLiteral(tree, at, side) {
  for (let node = tree.resolve(at, side); node; node = node.parent) {
    if (node.name === 'URL') return true;
    if (node.name === 'InlineCode' && node.from < at && at < node.to)
      return true;
  }
  return false;
}

// A button may receive the entire markup or just its still-selected text.
// Peel only complete pairs, never the stars of two different styled spans.
function emphasis(doc, tree, from, to, marker) {
  for (let node = tree.resolve(from, 1); node; node = node.parent) {
    if (
      (node.name === 'Emphasis' || node.name === 'StrongEmphasis') &&
      node.firstChild.to === from &&
      node.lastChild.from === to
    ) {
      from = node.from;
      to = node.to;
    }
  }
  let start = from;
  let end = to;
  let left = '';
  let right = '';
  let active = false;
  while (start < end) {
    const open = tree.resolve(start, 1);
    if (
      open.name !== 'EmphasisMark' ||
      open.parent.from !== start ||
      open.parent.to !== end
    )
      break;
    const close = open.parent.lastChild;
    const token = doc.sliceString(start, open.to);
    if (token.length === marker.length) active = true;
    else {
      left += token;
      right = token + right;
    }
    start = open.to;
    end = close.from;
  }
  if (!active) {
    left += marker;
    right = marker + right;
  }
  const text = doc.sliceString(start, end);
  return {
    from,
    to,
    insert: left + text + right,
    offset: left.length,
    length: text.length,
  };
}

function lineEdit(doc, tree, line, range, format, multiline) {
  const bounds = contentBounds(line, tree);
  if (!bounds) return null;
  const { level, marker, placeholder = '' } = format;
  const { from, to, heading, separator } = bounds;
  const start = range.empty ? from : Math.min(to, Math.max(range.from, from));
  const end = range.empty ? to : Math.max(start, Math.min(range.to, to));
  if (level) {
    if (multiline && from === to) return null;
    const prefix = `${heading === undefined ? separator : ''}${'#'.repeat(level)} `;
    const fill = from === to ? placeholder : '';
    return {
      from: heading ?? from,
      to: from,
      insert: prefix + fill,
      offset: prefix.length + start - from,
      length: fill.length || end - start,
    };
  }
  if (range.empty) {
    const at = Math.max(from, range.from);
    if (inLiteral(tree, at, 1)) return null;
    return {
      from: at,
      to: at,
      insert: separator + marker + placeholder + marker,
      offset: separator.length + marker.length,
      length: placeholder.length,
    };
  }
  const selected = doc.sliceString(start, end);
  if (!selected.trim()) return null;
  const left = end - selected.trimStart().length;
  const right = start + selected.trimEnd().length;
  if (inLiteral(tree, left, 1) || inLiteral(tree, right, -1)) return null;
  return emphasis(doc, tree, left, right, marker);
}

// Use one transaction for undo. A selection ending at the start of the
// following line must not format that line.
export function formatMarkdown(state, parser, format) {
  const { doc } = state;
  const range = state.selection.main;
  const first = doc.lineAt(range.from).number;
  const last = doc.lineAt(Math.max(range.from, range.to - 1)).number;
  const tree = parser.parse(doc.toString());
  const changes = [];
  let anchor;
  let head;
  let delta = 0;
  for (let i = first; i <= last; i += 1) {
    const edit = lineEdit(
      doc,
      tree,
      doc.line(i),
      range,
      format,
      first !== last,
    );
    if (edit) {
      // Include whole pairs across lines so the next click can toggle each one.
      const selectPair = format.marker && first !== last;
      const start = edit.from + delta + (selectPair ? 0 : edit.offset);
      anchor ??= start;
      head = start + (selectPair ? edit.insert.length : edit.length);
      delta += edit.insert.length - (edit.to - edit.from);
      changes.push({ from: edit.from, to: edit.to, insert: edit.insert });
    }
  }
  if (!changes.length) return null;
  const selection =
    range.anchor > range.head
      ? { anchor: head, head: anchor }
      : { anchor, head };
  return { changes, selection };
}
