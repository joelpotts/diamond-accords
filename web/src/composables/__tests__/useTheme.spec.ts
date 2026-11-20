import { afterEach, describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { applyStoredTheme, DEFAULT_THEME, isThemeId, THEMES, useTheme } from '../useTheme'

afterEach(() => {
  localStorage.clear()
  useTheme().setTheme(DEFAULT_THEME)
})

describe('useTheme', () => {
  it('lists the seven corpo themes, Accord Arcade first', () => {
    expect(THEMES.map((t) => t.id)).toEqual([
      'accord',
      'omnidyne',
      'synthexa',
      'novacast',
      'aurelian',
      'gulp',
      'helios',
    ])
    expect(THEMES.every((t) => t.name && t.org && t.slogan)).toBe(true)
  })

  it('sets data-theme and remembers the choice', async () => {
    const { setTheme, theme } = useTheme()
    setTheme('helios')
    await nextTick()
    expect(document.documentElement.dataset.theme).toBe('helios')
    expect(localStorage.getItem('baseball-sim.theme')).toBe('helios')
    expect(theme.value.org).toBe('Helios Power & Light')
  })

  it('falls back to the default for unknown values', async () => {
    const { setTheme, themeId } = useTheme()
    setTheme('neon-noir')
    expect(themeId.value).toBe(DEFAULT_THEME)
    localStorage.setItem('baseball-sim.theme', 'nope')
    applyStoredTheme()
    expect(document.documentElement.dataset.theme).toBe(DEFAULT_THEME)
    expect(isThemeId('gulp')).toBe(true)
    expect(isThemeId(42)).toBe(false)
  })

  it('applies the stored theme before mount', () => {
    localStorage.setItem('baseball-sim.theme', 'synthexa')
    applyStoredTheme()
    expect(document.documentElement.dataset.theme).toBe('synthexa')
  })
})
