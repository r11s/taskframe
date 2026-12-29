// color.js: colors as numbers (no page): which text color is readable on a background.

const WHITE = "#ffffff";
const BLACK = "#111111";

export const isHex = value => typeof value === "string" && /^#[0-9a-fA-F]{6}$/.test(value);

const channels = hex => [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16));

// luminance: 0 (black) to 1 (white), as WCAG defines it.
export function luminance(hex) {
  const [r, g, b] = channels(hex).map(c => {
    const v = c / 255;
    return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

// contrast: 1 (none) to 21 (black on white).
export function contrast(a, b) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

// textOn: white or near black, whichever reads better on the background.
export function textOn(background) {
  if (!isHex(background)) return BLACK;
  return contrast(WHITE, background) >= contrast(BLACK, background) ? WHITE : BLACK;
}
