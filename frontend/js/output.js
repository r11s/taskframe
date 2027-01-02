// output.js: the output of a task as lines of text (no page). Terminal control codes are removed, a carriage
// return (progress bars) writes over the line, and only the last lines are kept.

export const MAX_LINES = 5000;

// biome-ignore lint/suspicious/noControlCharactersInRegex: every terminal code starts with the control character ESC
const CSI = /\x1b\[[0-?]*[ -/]*[@-~]/g;
// biome-ignore lint/suspicious/noControlCharactersInRegex: every terminal code starts with the control character ESC
const OSC = /\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g;
// biome-ignore lint/suspicious/noControlCharactersInRegex: every terminal code starts with the control character ESC
const SHORT = /\x1b[@-Z\\-_]/g;

// stripAnsi removes the control codes of a terminal (colors, cursor moves, window titles).
export function stripAnsi(text) {
  return text.replace(OSC, "").replace(CSI, "").replace(SHORT, "");
}

// createOutputBuffer makes the buffer for the output of one task: lines of text that come in pieces, of which only the last
// maxLines are kept. The object has the methods clear, push, finish and text, and the fields lines, current and dropped.
export function createOutputBuffer(maxLines = MAX_LINES) {
  const buffer = {
    lines: [], // finished lines
    current: "", // the line that is written now
    overwrite: false, // a carriage return came: the next character starts the line again
    carry: "", // the start of a control code that is not finished
    dropped: 0, // lines that were cut off at the top
    clear,
    push,
    finish,
    text,
    get empty() {
      return buffer.lines.length === 0 && buffer.current === "" && buffer.dropped === 0;
    },
  };

  // clear forgets everything.
  function clear() {
    buffer.lines = [];
    buffer.current = "";
    buffer.overwrite = false;
    buffer.carry = "";
    buffer.dropped = 0;
  }

  // push adds text as it comes (any piece, also the middle of a line or of a control code).
  function push(piece) {
    let all = buffer.carry + piece;
    buffer.carry = "";
    all = stripAnsi(all);
    const esc = all.lastIndexOf("\x1b");
    if (esc >= 0 && all.length - esc < 64) {
      buffer.carry = all.slice(esc);
      all = all.slice(0, esc);
    }
    for (const symbol of all) {
      if (symbol === "\n") {
        buffer.lines.push(buffer.current);
        buffer.current = "";
        buffer.overwrite = false;
      } else if (symbol === "\r") {
        buffer.overwrite = true;
      } else {
        if (buffer.overwrite) {
          buffer.current = "";
          buffer.overwrite = false;
        }
        buffer.current += symbol;
      }
    }
    if (buffer.lines.length > maxLines) {
      const cut = buffer.lines.length - maxLines;
      buffer.lines.splice(0, cut);
      buffer.dropped += cut;
    }
  }

  // finish: nothing more comes; what waits is shown as it is.
  function finish() {
    if (!buffer.carry) return;
    // biome-ignore lint/suspicious/noControlCharactersInRegex: a lone ESC is what is taken away
    const rest = buffer.carry.replace(/\x1b/g, "");
    buffer.carry = "";
    push(rest);
  }

  // text is everything, with the line that is not finished.
  function text() {
    const done = buffer.lines.join("\n");
    const end = buffer.lines.length ? "\n" : "";
    return `${done}${end}${buffer.current}`;
  }

  return buffer;
}
