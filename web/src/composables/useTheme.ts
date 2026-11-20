// The viewer's colour theme: one per corpo (the Diamond Accords design
// system). The choice sets data-theme on <html>, which switches every colour
// token (assets/theme/tokens.css), and the footer line. Remembered in
// localStorage as `baseball-sim.theme`.
//
// The corpo names and slogans here describe the viewer's theme only. They
// never say which corpo a team, player, ability or park belongs to.

import { computed, ref, watch } from 'vue'

export interface Theme {
  id: ThemeId
  /** the theme's name in the picker */
  name: string
  /** the corpo behind the theme, in the footer */
  org: string
  slogan: string
}

export type ThemeId =
  'accord' | 'omnidyne' | 'synthexa' | 'novacast' | 'aurelian' | 'gulp' | 'helios'

/** THEMES in picker order; the first is the default. */
export const THEMES: readonly Theme[] = [
  {
    id: 'accord',
    name: 'Accord Arcade',
    org: 'Accord League',
    slogan: 'The Accords are observed.',
  },
  {
    id: 'omnidyne',
    name: 'OmniDyne',
    org: 'OmniDyne Heavy Industries',
    slogan: 'Tomorrow, Bolted Down.',
  },
  { id: 'synthexa', name: 'Synthexa', org: 'Synthexa BioLabs', slogan: 'Life, Improved™.' },
  {
    id: 'novacast',
    name: 'NovaCast',
    org: 'NovaCast Media Conglomerate',
    slogan: 'Stay Tuned. Forever.',
  },
  { id: 'aurelian', name: 'Aurelian', org: 'Aurelian Sky Consortium', slogan: 'Above It All.' },
  { id: 'gulp', name: 'Gulp', org: 'Gulp Corporation', slogan: 'Gulp It Down!' },
  { id: 'helios', name: 'Helios', org: 'Helios Power & Light', slogan: 'We Keep the Lights On.' },
]

export const DEFAULT_THEME: ThemeId = 'accord'
const STORAGE_KEY = 'baseball-sim.theme'

/** isThemeId narrows a stored or selected value to a known theme. */
export function isThemeId(v: unknown): v is ThemeId {
  return typeof v === 'string' && THEMES.some((t) => t.id === v)
}

function load(): ThemeId {
  try {
    const v = localStorage.getItem(STORAGE_KEY)
    return isThemeId(v) ? v : DEFAULT_THEME
  } catch {
    return DEFAULT_THEME
  }
}

function apply(id: ThemeId): void {
  if (typeof document !== 'undefined') document.documentElement.dataset.theme = id
}

/** shared by every component: one theme per tab */
const current = ref<ThemeId>(load())

watch(current, (id) => {
  apply(id)
  try {
    localStorage.setItem(STORAGE_KEY, id)
  } catch {
    // not remembered
  }
})

/**
 * applyStoredTheme sets data-theme from storage before the app mounts, so the
 * first paint is already in the viewer's theme.
 */
export function applyStoredTheme(): void {
  current.value = load()
  apply(current.value)
}

/** useTheme reads and sets the viewer's theme. */
export function useTheme() {
  const theme = computed(() => THEMES.find((t) => t.id === current.value) ?? THEMES[0]!)
  function setTheme(id: string): void {
    current.value = isThemeId(id) ? id : DEFAULT_THEME
  }
  return { themes: THEMES, themeId: current, theme, setTheme }
}
