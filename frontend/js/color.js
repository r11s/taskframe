// color.js: colors as numbers (no page): which text color is readable on a background.

const WHITE = "#ffffff";
const BLACK = "#111111";

export const isHex = value => typeof value === "string" && /^#[0-9a-fA-F]{6}$/.test(value);

const channels = hex => [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16));

// luminance: 0 (black) to 1 (white), as WCAG defines it.
function luminance(hex) {
  const [red, green, blue] = channels(hex).map(channel => {
    const scaled = channel / 255;
    return scaled <= 0.03928 ? scaled / 12.92 : ((scaled + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

// contrast: 1 (none) to 21 (black on white).
export function contrast(first, second) {
  const [high, low] = [luminance(first), luminance(second)].sort((x, y) => y - x);
  return (high + 0.05) / (low + 0.05);
}

// textOn: white or near black, whichever reads better on the background.
export function textOn(background) {
  if (!isHex(background)) return BLACK;
  return contrast(WHITE, background) >= contrast(BLACK, background) ? WHITE : BLACK;
}
