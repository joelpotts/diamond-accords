// Vue Query for component tests: a fresh client with no retries.

import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'

export function queryPlugin(): [typeof VueQueryPlugin, { queryClient: QueryClient }] {
  return [
    VueQueryPlugin,
    { queryClient: new QueryClient({ defaultOptions: { queries: { retry: false } } }) },
  ]
}

/** noSeasons answers every request with an empty season list (no side panel). */
export const noSeasons = async () => new Response(JSON.stringify({ seasons: [] }), { status: 200 })
