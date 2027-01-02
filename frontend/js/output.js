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

export class OutputBuffer {
  constructor(maxLines = MAX_LINES) {
    this.maxLines = maxLines;
    this.clear();
  }

  clear() {
    this.lines = [];     // finished lines
    this.current = "";   // the line that is written now
    this.overwrite = false; // a carriage return came: the next character starts the line again
    this.carry = "";     // the start of a control code that is not finished
    this.dropped = 0;    // lines that were cut off at the top
  }

  // push adds text as it comes (any piece, also the middle of a line or of a control code).
  push(text) {
    let all = this.carry + text;
    this.carry = "";
    all = stripAnsi(all);
    const esc = all.lastIndexOf("\x1b");
    if (esc >= 0 && all.length - esc < 64) {
      this.carry = all.slice(esc);
      all = all.slice(0, esc);
    }
    for (const symbol of all) {
      if (symbol === "\n") {
        this.lines.push(this.current);
        this.current = "";
        this.overwrite = false;
      } else if (symbol === "\r") {
        this.overwrite = true;
      } else {
        if (this.overwrite) {
          this.current = "";
          this.overwrite = false;
        }
        this.current += symbol;
      }
    }
    if (this.lines.length > this.maxLines) {
      const cut = this.lines.length - this.maxLines;
      this.lines.splice(0, cut);
      this.dropped += cut;
    }
  }

  // finish: nothing more comes; what waits is shown as it is.
  finish() {
    if (this.carry) {
      // biome-ignore lint/suspicious/noControlCharactersInRegex: a lone ESC is what is taken away
      const rest = this.carry.replace(/\x1b/g, "");
      this.carry = "";
      this.push(rest);
    }
  }

  // text is everything, with the line that is not finished.
  text() {
    return this.current === "" ? this.lines.join("\n") + (this.lines.length ? "\n" : "") : this.lines.join("\n") + (this.lines.length ? "\n" : "") + this.current;
  }

  get empty() {
    return this.lines.length === 0 && this.current === "" && this.dropped === 0;
  }
}
