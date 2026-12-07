<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { APP_NAME } from '@/router'
import { useTheme } from '@/composables/useTheme'
import SelectField from '@/components/ds/SelectField.vue'
import { useCurrentSeason } from '@/composables/useSeason'

const links = [
  { to: '/', label: 'Live' },
  { to: '/schedule', label: 'Schedule' },
  { to: '/standings', label: 'Standings' },
  { to: '/leaders', label: 'Leaders' },
  { to: '/offseason', label: 'Offseason' },
  { to: '/history', label: 'History' },
  { to: '/admin', label: 'Admin' },
]

const { themes, themeId, theme, setTheme } = useTheme()
const themeModel = computed({ get: () => themeId.value, set: (id: string) => setTheme(id) })

// Pages built to the redesign (route meta `redesigned`) sit on the themed
// ground. The others keep their earlier look in a plain panel until their
// own redesign, so a theme never leaves them unreadable.
const route = useRoute()
const redesigned = computed(() => route.meta.redesigned === true)

// The current season's sky (E23.3), as text in the footer all season: the
// same GET /seasons read as the season picker's.
const { seasons, current } = useCurrentSeason()
const sky = computed(() => seasons.data.value?.seasons.find((s) => s.id === current.value)?.sky)
</script>

<template>
  <div class="grid-backdrop flex min-h-screen flex-col font-body text-text">
    <a
      href="#main"
      class="focus-ring sr-only bg-surface px-3 py-2 text-text focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50"
    >
      Skip to content
    </a>

    <header class="border-b-3 border-line bg-surface">
      <div
        class="mx-auto flex max-w-[1280px] flex-wrap items-center gap-x-9 gap-y-1.5 lg:gap-x-6 px-4 pt-2.5 md:px-6 md:py-3.5"
      >
        <RouterLink
          to="/"
          class="focus-ring flex min-h-11 items-center gap-2.5 font-display text-lg text-text no-underline md:gap-3 md:text-[22px]"
        >
          <svg viewBox="0 0 34 34" class="size-7 md:size-[34px]" fill="none" aria-hidden="true">
            <path
              d="M17 2 L32 17 L17 32 L2 17 Z"
              class="fill-accent stroke-line"
              stroke-width="2"
            />
            <path d="M17 10 L24 17 L17 24 L10 17 Z" class="fill-surface" />
            <rect x="14.5" y="14.5" width="5" height="5" class="fill-accent-2" />
          </svg>
          {{ APP_NAME }}
        </RouterLink>

        <div class="ml-auto flex items-center gap-3 md:order-last md:ml-0">
          <!-- Connection status (E7.1a) -->
          <slot name="status" />
          <!-- the label is visually hidden on phones, not removed -->
          <SelectField
            v-model="themeModel"
            label="Theme"
            hide-label="mobile"
            compact="mobile"
            select-class="max-w-[150px] md:max-w-none"
            data-test="theme-select"
          >
            <option v-for="t in themes" :key="t.id" :value="t.id">{{ t.name }}</option>
          </SelectField>
        </div>

        <!-- One nav: a sideways scroller under the brand row on phones,
             inline on wider screens. -->
        <nav
          id="main-nav"
          aria-label="Main"
          class="-mx-4 w-[calc(100%+2rem)] overflow-x-auto px-4 pb-2.5 md:mx-0 md:w-auto md:flex-1 md:overflow-visible md:p-0"
        >
          <ul class="flex gap-1 whitespace-nowrap md:flex-wrap">
            <li v-for="link in links" :key="link.to" class="focus-ring-wrap shrink-0">
              <RouterLink
                :to="link.to"
                class="flex min-h-11 items-center px-3 text-[15px] font-semibold tracking-[0.06em] text-muted uppercase no-underline md:px-2 md:text-base aria-[current=page]:cut-md aria-[current=page]:bg-accent aria-[current=page]:font-bold aria-[current=page]:text-on-accent"
              >
                {{ link.label }}
              </RouterLink>
            </li>
          </ul>
        </nav>
      </div>
    </header>
    <div class="hazard" aria-hidden="true" />

    <main id="main" tabindex="-1" class="flex-1 focus:outline-none">
      <!-- A new game id remounts the page (replay sets up per game); query
           changes such as ?seq= or ?tab= don't. -->
      <RouterView v-slot="{ Component, route: r }">
        <div
          v-if="redesigned"
          class="mx-auto max-w-[1280px] px-4 pt-7 pb-10 md:px-6 md:pt-11 md:pb-14"
        >
          <component :is="Component" :key="`${String(r.name)}:${String(r.params.id ?? '')}`" />
        </div>
        <div
          v-else
          class="bg-slate-50 font-sans text-slate-900 [color-scheme:light_dark] dark:bg-slate-950 dark:text-slate-100"
          data-test="legacy-page"
        >
          <div class="mx-auto max-w-7xl px-4 py-6">
            <component :is="Component" :key="`${String(r.name)}:${String(r.params.id ?? '')}`" />
          </div>
        </div>
      </RouterView>
    </main>

    <footer
      class="mx-auto w-full max-w-[1280px] px-4 py-8 text-sm font-medium text-muted md:px-6 md:pb-10"
      data-test="footer"
    >
      <span class="font-display text-text">{{ theme.org }}</span> · “{{ theme.slogan }}”
      <template v-if="sky">
        ·
        <span class="inline-flex items-center gap-1.5" data-test="footer-sky">
          <span
            class="inline-block size-3 border border-line"
            :style="{ backgroundColor: sky.color }"
            aria-hidden="true"
          />
          Sky: {{ sky.name }}
        </span>
      </template>
    </footer>
  </div>
</template>
