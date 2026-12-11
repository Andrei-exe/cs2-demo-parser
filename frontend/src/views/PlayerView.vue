<script setup>
import { ref, computed, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'

import { getPlayer, listPlayerMatches, isNoDatabase } from '../api.js'
import { ratingClass, diffClass, signed, matchResult, formatAdded, formatAddedFull } from '../format.js'

const route = useRoute()
const router = useRouter()

const PAGE = 10
const player = ref(null)
const matches = ref([])
const state = ref('loading') // loading | ready | notfound | nodb | invalid | error
const errorMsg = ref('')
const hasMore = ref(false)
const loadingMore = ref(false)
const moreError = ref('')

// Kept as a string from the URL: Steam IDs don't fit in a JS number
const steamId = computed(() => String(route.params.steamid))

const load = async (id) => {
  player.value = null
  matches.value = []
  errorMsg.value = ''
  moreError.value = ''
  state.value = 'loading'

  try {
    const [totals, page] = await Promise.all([getPlayer(id), listPlayerMatches(id, PAGE, 0)])
    player.value = totals
    matches.value = page
    hasMore.value = page.length === PAGE
    state.value = 'ready'
  } catch (err) {
    if (err.status === 404) state.value = 'notfound'
    else if (err.status === 400) state.value = 'invalid'
    else if (isNoDatabase(err)) state.value = 'nodb'
    else {
      state.value = 'error'
      errorMsg.value = err.message
    }
  }
}

const loadMore = async () => {
  loadingMore.value = true
  moreError.value = ''
  try {
    const page = await listPlayerMatches(steamId.value, PAGE, matches.value.length)
    matches.value.push(...page)
    hasMore.value = page.length === PAGE
  } catch (err) {
    moreError.value = err.message
  }
  loadingMore.value = false
}

// The same component is reused when only the Steam ID changes
watch(steamId, load, { immediate: true })

const openMatch = (hash) => router.push({ name: 'match', params: { hash } })

// ---- Totals ----

const openingDuels = computed(() => (player.value?.opening_kills ?? 0) + (player.value?.opening_deaths ?? 0))

// The big numbers at the top
const cards = computed(() => {
  const p = player.value
  if (!p) return []
  return [
    {
      label: 'Rating',
      value: p.rating.toFixed(2),
      class: ratingClass(p.rating),
      title: 'HLTV 2.0-style rating over all matches, from the summed stats'
    },
    { label: 'K/D', value: p.kd.toFixed(2), class: p.kd >= 1 ? 'text-emerald-400' : 'text-rose-400' },
    { label: 'ADR', value: p.adr.toFixed(1), title: 'Average damage per round played' },
    { label: 'KAST', value: `${p.kast}%`, title: 'Rounds with a Kill, Assist, Survival or Traded death' },
    { label: 'HS%', value: `${p.headshot_percentage}%`, class: 'text-amber-300' },
    {
      label: 'Entry %',
      value: openingDuels.value ? `${p.opening_success}%` : '—',
      title: 'Share of opening duels won'
    }
  ]
})

// Smaller counters under the cards
const details = computed(() => {
  const p = player.value
  if (!p) return []
  return [
    { label: 'Kills', value: p.kills, class: 'text-emerald-400' },
    { label: 'Deaths', value: p.deaths, class: 'text-rose-400' },
    { label: 'Assists', value: p.assists },
    { label: '+/–', value: signed(p.kills - p.deaths), class: diffClass(p.kills - p.deaths) },
    { label: 'Damage', value: p.total_damage.toLocaleString('en-US') },
    { label: 'Utility DMG', value: p.utility_damage.toLocaleString('en-US') },
    { label: 'Enemies flashed', value: p.enemies_flashed, class: 'text-sky-300' },
    { label: 'Entry K–D', value: `${p.opening_kills} – ${p.opening_deaths}` },
    { label: 'Trade kills', value: p.trade_kills, title: 'Killed the enemy who had just killed a teammate (5s)' },
    { label: 'Traded deaths', value: p.traded_deaths, title: 'Died and a teammate killed the killer (5s)' }
  ]
})

// 1K..5K as separate columns: here they make sense, on a match scoreboard they'd be noise
const multiKills = computed(() =>
  [1, 2, 3, 4, 5].map((n) => ({
    label: `${n}K`,
    count: player.value?.[`${n}k`] ?? 0,
    class: n === 5 ? 'text-[#FF5533]' : n === 4 ? 'text-amber-300' : 'text-white'
  }))
)

// clutches / clutches_won are [1v1, ..., 1v5]
const clutches = computed(() =>
  [0, 1, 2, 3, 4].map((i) => ({
    label: `1v${i + 1}`,
    played: player.value?.clutches?.[i] ?? 0,
    won: player.value?.clutches_won?.[i] ?? 0
  }))
)
const clutchTotals = computed(() =>
  clutches.value.reduce((acc, c) => ({ played: acc.played + c.played, won: acc.won + c.won }), {
    played: 0,
    won: 0
  })
)
</script>

<template>
  <div>
    <RouterLink to="/" class="mb-4 inline-block text-sm text-zinc-400 hover:text-zinc-100">
      ← All matches
    </RouterLink>

    <p v-if="state === 'loading'" class="text-sm text-zinc-500">Loading player...</p>

    <div
      v-else-if="state === 'notfound'"
      class="rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-3 text-sm text-zinc-400"
    >
      No stored match has this player yet.
    </div>

    <div
      v-else-if="state === 'invalid'"
      class="rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-3 text-sm text-zinc-400"
    >
      That doesn't look like a Steam ID.
    </div>

    <div
      v-else-if="state === 'nodb'"
      class="rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-3 text-sm text-zinc-400"
    >
      Player profiles need the database. Start the API with <code class="text-zinc-200">DATABASE_URL</code> set.
    </div>

    <div
      v-else-if="state === 'error'"
      class="rounded-lg border border-rose-900 bg-rose-950/60 px-4 py-3 text-sm text-rose-200"
      role="alert"
    >
      {{ errorMsg }}
    </div>

    <div v-else class="space-y-6">
      <!-- Header -->
      <div class="flex flex-wrap items-end justify-between gap-3">
        <div class="min-w-0">
          <h1 class="truncate text-2xl font-bold" :title="player.name">{{ player.name }}</h1>
          <a
            :href="`https://steamcommunity.com/profiles/${steamId}`"
            target="_blank"
            rel="noopener noreferrer"
            class="text-xs text-zinc-500 tabular-nums hover:text-zinc-300"
          >
            {{ steamId }} · Steam profile ↗
          </a>
        </div>
        <p class="text-sm text-zinc-400 tabular-nums">
          {{ player.matches }} {{ player.matches === 1 ? 'match' : 'matches' }} · {{ player.rounds }} rounds
        </p>
      </div>

      <!-- Main numbers -->
      <div class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
        <div
          v-for="card in cards"
          :key="card.label"
          class="rounded-xl border border-zinc-800 bg-zinc-900 px-4 py-3"
          :title="card.title"
        >
          <p class="text-xs text-zinc-400">{{ card.label }}</p>
          <p class="mt-1 text-2xl font-bold tabular-nums" :class="card.class || 'text-white'">{{ card.value }}</p>
        </div>
      </div>

      <!-- Counters -->
      <div class="grid grid-cols-2 gap-x-6 gap-y-3 rounded-xl border border-zinc-800 bg-zinc-900 px-5 py-4 sm:grid-cols-5">
        <div v-for="d in details" :key="d.label" :title="d.title">
          <p class="text-xs text-zinc-500">{{ d.label }}</p>
          <p class="font-semibold tabular-nums" :class="d.class || 'text-zinc-100'">{{ d.value }}</p>
        </div>
      </div>

      <div class="grid gap-6 lg:grid-cols-2">
        <!-- Multi-kills -->
        <div class="rounded-xl border border-zinc-800 bg-zinc-900 px-5 py-4">
          <h2 class="mb-3 text-sm font-semibold text-zinc-200">Rounds with N kills</h2>
          <div class="grid grid-cols-5 gap-2 text-center">
            <div v-for="mk in multiKills" :key="mk.label" class="rounded-lg bg-zinc-950/50 py-2">
              <p class="text-xs text-zinc-500">{{ mk.label }}</p>
              <p class="text-lg font-bold tabular-nums" :class="mk.count ? mk.class : 'text-zinc-600'">
                {{ mk.count }}
              </p>
            </div>
          </div>
        </div>

        <!-- Clutches -->
        <div class="rounded-xl border border-zinc-800 bg-zinc-900 px-5 py-4">
          <div class="mb-3 flex items-baseline justify-between">
            <h2 class="text-sm font-semibold text-zinc-200">Clutches won / played</h2>
            <span class="text-xs text-zinc-500 tabular-nums">
              {{ clutchTotals.won }}/{{ clutchTotals.played }} total
            </span>
          </div>
          <div class="grid grid-cols-5 gap-2 text-center">
            <div v-for="c in clutches" :key="c.label" class="rounded-lg bg-zinc-950/50 py-2">
              <p class="text-xs text-zinc-500">{{ c.label }}</p>
              <p class="text-lg font-bold tabular-nums">
                <span v-if="c.played === 0" class="text-zinc-600">—</span>
                <template v-else>
                  <span :class="c.won ? 'text-white' : 'text-zinc-400'">{{ c.won }}</span>
                  <span class="text-sm text-zinc-600">/{{ c.played }}</span>
                </template>
              </p>
            </div>
          </div>
        </div>
      </div>

      <!-- Match history -->
      <section>
        <h2 class="mb-3 text-lg font-semibold">Match history</h2>
        <div class="overflow-x-auto rounded-xl border border-zinc-800 bg-zinc-900">
          <table class="w-full min-w-[760px] text-left text-sm">
            <thead>
              <tr class="bg-zinc-950/50 text-xs text-zinc-400">
                <th class="px-5 py-3 font-medium" title="When the demo was uploaded">Added</th>
                <th class="px-4 py-3 font-medium">Map</th>
                <th class="px-4 py-3 text-center font-medium">Score</th>
                <th class="px-4 py-3 text-center font-medium">K / D / A</th>
                <th class="px-4 py-3 text-center font-medium">+/–</th>
                <th class="px-4 py-3 text-center font-medium">ADR</th>
                <th class="px-4 py-3 text-center font-medium">KAST</th>
                <th class="border-l border-zinc-800 px-4 py-3 text-center font-medium">Rating</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-zinc-800">
              <tr
                v-for="m in matches"
                :key="m.hash"
                class="cursor-pointer transition-colors hover:bg-zinc-800/60"
                @click="openMatch(m.hash)"
              >
                <td class="px-5 py-3 whitespace-nowrap text-zinc-400" :title="'Added ' + formatAddedFull(m.created_at)">
                  {{ formatAdded(m.created_at) }}
                </td>
                <td class="px-4 py-3">
                  <RouterLink
                    :to="{ name: 'match', params: { hash: m.hash } }"
                    class="font-medium text-zinc-100 hover:text-[#FF5533]"
                    @click.stop
                  >
                    {{ m.map_name || 'Unknown map' }}
                  </RouterLink>
                </td>

                <!-- His line can be missing only if the stored JSON changed shape -->
                <template v-if="m.player">
                  <td class="px-4 py-3 text-center whitespace-nowrap tabular-nums">
                    <template v-if="matchResult(m, m.player.team)">
                      <span
                        class="mr-2 inline-block w-5 rounded text-xs font-bold"
                        :class="matchResult(m, m.player.team).class"
                      >
                        {{ matchResult(m, m.player.team).label }}
                      </span>
                      <span class="text-zinc-200">
                        {{ matchResult(m, m.player.team).own }} – {{ matchResult(m, m.player.team).other }}
                      </span>
                    </template>
                    <span v-else class="text-zinc-400">{{ m.ct.score }} – {{ m.t.score }}</span>
                  </td>
                  <td class="px-4 py-3 text-center whitespace-nowrap tabular-nums">
                    <span class="text-emerald-400">{{ m.player.kills }}</span>
                    <span class="text-zinc-600"> / </span>
                    <span class="text-rose-400">{{ m.player.deaths }}</span>
                    <span class="text-zinc-600"> / </span>
                    <span class="text-zinc-300">{{ m.player.assists }}</span>
                  </td>
                  <td class="px-4 py-3 text-center tabular-nums" :class="diffClass(m.player.kills - m.player.deaths)">
                    {{ signed(m.player.kills - m.player.deaths) }}
                  </td>
                  <td class="px-4 py-3 text-center text-zinc-200 tabular-nums">{{ m.player.adr.toFixed(1) }}</td>
                  <td class="px-4 py-3 text-center text-zinc-200 tabular-nums">{{ m.player.kast }}%</td>
                  <td
                    class="border-l border-zinc-800 px-4 py-3 text-center font-semibold tabular-nums"
                    :class="ratingClass(m.player.rating)"
                  >
                    {{ m.player.rating.toFixed(2) }}
                  </td>
                </template>
                <td v-else colspan="6" class="px-4 py-3 text-center text-zinc-500">No stats for this match</td>
              </tr>
            </tbody>
          </table>
        </div>

        <p v-if="moreError" class="mt-3 text-sm text-rose-300">{{ moreError }}</p>
        <button
          v-if="hasMore"
          class="mt-3 cursor-pointer rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-2 text-sm font-medium text-zinc-200 transition hover:bg-zinc-800 disabled:cursor-wait disabled:text-zinc-500"
          :disabled="loadingMore"
          @click="loadMore"
        >
          {{ loadingMore ? 'Loading...' : 'Load more' }}
        </button>
      </section>
    </div>
  </div>
</template>
