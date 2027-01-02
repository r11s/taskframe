// color.js: colors as numbers (no page): which text color is readable on a background.

const WHITE = "#ffffff";
const BLACK = "#111111";

export function isHex(value) {
  return typeof value === "string" && /^#[0-9a-fA-F]{6}$/.test(value);
}

function channels(hex) {
  return [hexByte(hex, 1), hexByte(hex, 3), hexByte(hex, 5)];
}

// hexByte: the two hex digits of a color text at this place, as a number (0 to 255).
function hexByte(hex, start) {
  const digits = hex.slice(start, start + 2);
  return Number(`0x${digits}`);
}

// luminance: 0 (black) to 1 (white), as WCAG defines it.
function luminance(hex) {
  const [red, green, blue] = channels(hex);
  return 0.2126 * linear(red) + 0.7152 * linear(green) + 0.0722 * linear(blue);
}

// linear: the light of a color channel (0 to 255) as WCAG counts it, 0 to 1.
function linear(channel) {
  const scaled = channel / 255;
  return scaled <= 0.03928 ? scaled / 12.92 : ((scaled + 0.055) / 1.055) ** 2.4;
}

// contrast: 1 (none) to 21 (black on white).
export function contrast(first, second) {
  const [high, low] = [luminance(first), luminance(second)].sort(function compareItems(x, y) { return y - x; });
  return (high + 0.05) / (low + 0.05);
}

// textOn: white or near black, whichever reads better on the background.
export function textOn(background) {
  if (!isHex(background)) return BLACK;
  return contrast(WHITE, background) >= contrast(BLACK, background) ? WHITE : BLACK;
}
