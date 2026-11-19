// Colour helpers for team colours.

/** relativeLuminance of a #rgb or #rrggbb colour (WCAG), 0 (black) to 1 (white). */
export function relativeLuminance(hex: string): number {
  let h = hex.trim().replace(/^#/, '')
  if (h.length === 3) h = [...h].map((c) => c + c).join('')
  if (!/^[0-9a-f]{6}$/i.test(h)) return 0
  const [r, g, b] = [0, 2, 4].map((i) => {
    const c = parseInt(h.slice(i, i + 2), 16) / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }) as [number, number, number]
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

/** readableTextColor is black or white, whichever contrasts more with bg. */
export function readableTextColor(bg: string): '#000000' | '#ffffff' {
  const l = relativeLuminance(bg)
  // Contrast with white is 1.05/(l+0.05), with black (l+0.05)/0.05: equal at l ≈ 0.179.
  return l > 0.179 ? '#000000' : '#ffffff'
}
