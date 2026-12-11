import { createRouter, createWebHistory, type RouteRecordRaw, type RouterHistory } from 'vue-router'

declare module 'vue-router' {
  interface RouteMeta {
    /** the page title, before " · Diamond Accords" */
    title?: string
    /**
     * built to the Diamond Accords redesign: the page sits on the themed
     * ground. Pages without it keep their earlier look in a plain panel.
     */
    redesigned?: boolean
  }
}

export const APP_NAME = 'Diamond Accords'

// Every view is lazy-loaded. Views owned by later stories are placeholders
// until then (plan §15.1).
export const routes: RouteRecordRaw[] = [
  {
    path: '/',
    name: 'live-board',
    component: () => import('@/views/LiveBoardView.vue'),
    meta: { title: 'Live', redesigned: true },
  },
  {
    path: '/games/:id',
    name: 'game',
    component: () => import('@/views/LiveGameView.vue'),
    props: true,
    meta: { title: 'Game', redesigned: true },
  },
  {
    path: '/games/:id/replay',
    name: 'game-replay',
    component: () => import('@/views/ReplayView.vue'),
    props: true,
    meta: { title: 'Replay', redesigned: true },
  },
  {
    path: '/schedule',
    name: 'schedule',
    component: () => import('@/views/ScheduleView.vue'),
    meta: { title: 'Schedule', redesigned: true },
  },
  {
    path: '/standings',
    name: 'standings',
    component: () => import('@/views/StandingsView.vue'),
    meta: { title: 'Standings', redesigned: true },
  },
  {
    path: '/teams/:id',
    name: 'team',
    component: () => import('@/views/TeamView.vue'),
    props: true,
    meta: { title: 'Team', redesigned: true },
  },
  {
    path: '/players/:id',
    name: 'player',
    component: () => import('@/views/PlayerView.vue'),
    props: true,
    meta: { title: 'Player', redesigned: true },
  },
  {
    path: '/gear',
    name: 'lost-and-found',
    component: () => import('@/views/LostAndFoundView.vue'),
    meta: { title: 'Lost & Found', redesigned: true },
  },
  {
    path: '/gear/:serial',
    name: 'gear',
    component: () => import('@/views/GearView.vue'),
    props: true,
    meta: { title: 'Gear', redesigned: true },
  },
  {
    path: '/leaders',
    name: 'leaders',
    component: () => import('@/views/LeadersView.vue'),
    meta: { title: 'Leaders', redesigned: true },
  },
  {
    path: '/offseason',
    name: 'offseason',
    component: () => import('@/views/OffseasonView.vue'),
    meta: { title: 'Offseason', redesigned: true },
  },
  {
    path: '/history',
    name: 'history',
    component: () => import('@/views/HistoryView.vue'),
    meta: { title: 'History', redesigned: true },
  },
  {
    path: '/admin',
    name: 'admin',
    component: () => import('@/views/AdminView.vue'),
    meta: { title: 'Admin' },
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'not-found',
    component: () => import('@/views/NotFoundView.vue'),
    meta: { title: 'Not found' },
  },
]

export function createAppRouter(
  history: RouterHistory = createWebHistory(import.meta.env.BASE_URL),
) {
  const router = createRouter({ history, routes })
  router.afterEach((to) => {
    document.title = to.meta.title ? `${to.meta.title} · ${APP_NAME}` : APP_NAME
  })
  return router
}

export default createAppRouter()
