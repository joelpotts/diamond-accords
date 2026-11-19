<script setup lang="ts">
import { ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { APP_NAME } from '@/router'

const links = [
  { to: '/', label: 'Live' },
  { to: '/schedule', label: 'Schedule' },
  { to: '/standings', label: 'Standings' },
  { to: '/leaders', label: 'Leaders' },
  { to: '/admin', label: 'Admin' },
]

// Below md the nav folds behind a menu button; it closes after navigating.
const menuOpen = ref(false)
const route = useRoute()
watch(
  () => route.fullPath,
  () => (menuOpen.value = false),
)

const focusRing =
  'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sky-500'
</script>

<template>
  <div class="min-h-screen bg-slate-50 text-slate-900 dark:bg-slate-950 dark:text-slate-100">
    <a
      href="#main"
      :class="[
        'sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50 focus:rounded focus:bg-white focus:px-3 focus:py-2 focus:text-slate-900 focus:shadow',
        focusRing,
      ]"
    >
      Skip to content
    </a>

    <header class="border-b border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900">
      <div class="mx-auto flex max-w-7xl flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3">
        <RouterLink to="/" :class="['text-lg font-bold tracking-tight', focusRing]">{{
          APP_NAME
        }}</RouterLink>

        <div class="ml-auto flex items-center gap-3 md:order-last">
          <!-- Connection status (E7.1a) -->
          <slot name="status" />
          <button
            type="button"
            :class="[
              'rounded px-2 py-1 text-sm font-medium ring-1 ring-slate-300 md:hidden dark:ring-slate-700',
              focusRing,
            ]"
            aria-controls="main-nav"
            :aria-expanded="menuOpen"
            @click="menuOpen = !menuOpen"
          >
            Menu
          </button>
        </div>

        <nav
          id="main-nav"
          aria-label="Main"
          :class="[menuOpen ? 'block' : 'hidden', 'w-full md:block md:w-auto']"
        >
          <ul class="flex flex-col gap-1 md:flex-row md:gap-1">
            <li v-for="link in links" :key="link.to">
              <RouterLink
                :to="link.to"
                :class="[
                  'block rounded px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800',
                  'aria-[current=page]:bg-slate-900 aria-[current=page]:text-white dark:aria-[current=page]:bg-slate-100 dark:aria-[current=page]:text-slate-900',
                  focusRing,
                ]"
              >
                {{ link.label }}
              </RouterLink>
            </li>
          </ul>
        </nav>
      </div>
    </header>

    <main id="main" tabindex="-1" class="mx-auto max-w-7xl px-4 py-6 focus:outline-none">
      <!-- A new game id remounts the page (replay sets up per game); query
           changes such as ?seq= or ?tab= don't. -->
      <RouterView v-slot="{ Component, route: r }">
        <component :is="Component" :key="`${String(r.name)}:${String(r.params.id ?? '')}`" />
      </RouterView>
    </main>
  </div>
</template>
