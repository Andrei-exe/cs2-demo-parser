<script setup>
import { ref, computed } from 'vue'
import { RouterLink } from 'vue-router'

import { sides, teamName, ratingClass, diffClass } from '../format.js'

const props = defineProps({
  // MatchStats as the API sends it (job result or GET /api/matches/:hash)
  match: { type: Object, required: true },
  // The server already had this demo parsed
  fromCache: { type: Boolean, default: false }
})

// Scoreboard tabs: the basics first, the deeper stats on a second tab.
// Each tab remembers its own sort column.
const tabs = [
  { id: 'overview', label: 'Overview', minWidth: 'min-w-[640px]' },
  { id: 'advanced', label: 'Advanced', minWidth: 'min-w-[1200px]' }
]
const activeTab = ref('overview')
const sortKeys = ref({ overview: 'rating', advanced: 'multi_kills' })
const sortKey = computed(() => sortKeys.value[activeTab.value])
const setSort = (key) => {
  sortKeys.value[activeTab.value] = key
}

const kdDiff = (player) => (player.kills ?? 0) - (player.deaths ?? 0)

// Overview: what you read first
const overviewColumns = [
  { key: 'kills', label: 'K', color: 'text-emerald-400' },
  { key: 'deaths', label: 'D', color: 'text-rose-400' },
  { key: 'assists', label: 'A', color: 'text-zinc-300' },
  { key: 'kd_diff', label: '+/–', title: 'Kills minus deaths', type: 'diff', sortValue: kdDiff },
  {
    key: 'adr',
    label: 'ADR',
    title: 'Average damage per round of the match (like the in-game scoreboard)',
    color: 'text-zinc-200',
    decimals: 1
  },
  {
    key: 'kast',
    label: 'KAST',
    title: 'Share of rounds played with a Kill, Assist, Survival or Traded death',
    color: 'text-zinc-200',
    suffix: '%'
  },
  // Last, like on HLTV: the one number that sums up the match
  {
    key: 'rating',
    label: 'Rating',
    title: 'HLTV 2.0-style rating (community approximation): 1.00 is an average player',
    type: 'rating',
    divider: true
  }
]

// Advanced: how the frags and the damage happened
const advancedColumns = [
  { key: 'headshot_percentage', label: 'HS%', color: 'text-amber-300', suffix: '%' },
  // Opening duels: first kill of each round. "duel" cells render kills–deaths, sorted by kills.
  {
    key: 'opening_kills',
    label: 'Entry K–D',
    title: 'Opening duels: first kills – first deaths of a round',
    type: 'duel',
    divider: true
  },
  {
    key: 'opening_success',
    label: 'Entry %',
    title: 'Share of opening duels won',
    type: 'entryRate'
  },
  // Multi-kills: rounds with 2+ enemy kills. Sorted by the best one first (5K, then 4K, ...).
  {
    key: 'multi_kills',
    label: 'Multi-kills',
    title: 'Rounds with 2, 3, 4 or 5 enemy kills',
    type: 'multiKills',
    divider: true,
    width: 'w-44',
    sortValue: (p) => [5, 4, 3, 2].reduce((acc, n) => acc * 100 + (p[`${n}k`] ?? 0), 0)
  },
  // Trades: revenge within 5 seconds of a teammate's death
  {
    key: 'trade_kills',
    label: 'Trade K',
    title: 'Trade kills: killed the enemy who had just killed a teammate (within 5s)',
    color: 'text-emerald-400',
    divider: true
  },
  {
    key: 'traded_deaths',
    label: 'Traded',
    title: 'Traded deaths: died and a teammate killed the killer within 5s',
    color: 'text-zinc-300'
  },
  // Clutches: won/played over all 1vX. Sorted by wins, then by attempts.
  {
    key: 'clutches',
    label: 'Clutches',
    title: 'Clutches won / played (last alive on the team)',
    type: 'clutches',
    divider: true,
    sortValue: (p) => clutchSummary(p).won * 100 + clutchSummary(p).played
  },
  { key: 'total_damage', label: 'DMG', color: 'text-zinc-300', divider: true },
  { key: 'utility_damage', label: 'Utility DMG', color: 'text-zinc-300' },
  { key: 'enemies_flashed', label: 'Flashed', color: 'text-sky-300' }
]

const columnsByTab = { overview: overviewColumns, advanced: advancedColumns }
const columns = computed(() => columnsByTab[activeTab.value])
const tableMinWidth = computed(() => tabs.find((t) => t.id === activeTab.value).minWidth)

// Highest first; the ace gets the accent color
const multiKillTiers = [
  { n: 5, color: 'text-[#FF5533] font-semibold' },
  { n: 4, color: 'text-amber-300' },
  { n: 3, color: 'text-zinc-200' },
  { n: 2, color: 'text-zinc-400' }
]

// clutches / clutches_won are [1v1, 1v2, 1v3, 1v4, 1v5]; the scoreboard shows only the totals
const clutchSummary = (player) => {
  const sum = (arr) => (arr ?? []).reduce((a, b) => a + b, 0)
  return { played: sum(player.clutches), won: sum(player.clutches_won) }
}

const multiKills = (player) =>
  multiKillTiers
    .map((tier) => ({ ...tier, count: player[`${tier.n}k`] ?? 0 }))
    .filter((tier) => tier.count > 0)

const cellValue = (player, col) => {
  const value = player[col.key] ?? 0
  return col.decimals ? value.toFixed(col.decimals) : value
}

const totalRounds = computed(() => props.match.rounds?.length ?? 0)

// Only set for players who missed rounds (left early, joined late), so a low ADR is explained
const partialRounds = (player) => {
  const played = player.rounds_played ?? 0
  return played < totalRounds.value ? `${played}/${totalRounds.value} rounds played` : ''
}

const openingDuels = (player) => (player.opening_kills ?? 0) + (player.opening_deaths ?? 0)

// Green when the player wins most of his opening duels, red when he loses most of them
const entryRateClass = (player) => {
  const rate = player.opening_success ?? 0
  if (rate > 50) return 'text-emerald-400'
  if (rate < 50) return 'text-rose-400'
  return 'text-zinc-300'
}

const sortPlayers = (players) => {
  const key = sortKey.value
  const col = columns.value.find((c) => c.key === key)
  const value = col?.sortValue ?? ((p) => p[key] ?? 0)
  return [...players].sort((a, b) => value(b) - value(a))
}

const teamScore = (side) => props.match[side.toLowerCase()]?.score ?? 0

// One entry per side, winner first (like the in-game scoreboard). Ties keep CT on top.
const teams = computed(() => {
  // The map key is the Steam ID as a string; the numeric steam_id field loses
  // precision in JavaScript, so it's never used for links or row keys
  const all = Object.entries(props.match.players ?? {}).map(([id, p]) => ({ ...p, id }))

  const result = ['CT', 'T'].map((side) => ({
    side,
    name: teamName(props.match, side),
    score: teamScore(side),
    players: sortPlayers(all.filter((p) => p.team === side))
  }))

  return result.sort((a, b) => b.score - a.score)
})

const winnerSide = computed(() => {
  const ct = teamScore('CT')
  const t = teamScore('T')
  if (ct === t) return null
  return ct > t ? 'CT' : 'T'
})
</script>

<template>
  <div class="space-y-6">
    <!-- Score -->
    <div
      class="grid grid-cols-[1fr_auto_1fr] items-center gap-4 rounded-xl border border-zinc-800 bg-zinc-900 px-6 py-5"
    >
      <div class="min-w-0">
        <p class="truncate text-xs font-medium" :class="sides.CT.text">{{ teamName(match, 'CT') }}</p>
        <p
          class="text-4xl font-bold tabular-nums"
          :class="winnerSide && winnerSide !== 'CT' ? 'text-zinc-500' : 'text-white'"
        >
          {{ teamScore('CT') }}
        </p>
      </div>
      <span class="rounded-full bg-zinc-800 px-4 py-1 text-sm font-medium text-zinc-200">
        {{ match.map_name || 'Unknown map' }}
      </span>
      <div class="min-w-0 text-right">
        <p class="truncate text-xs font-medium" :class="sides.T.text">{{ teamName(match, 'T') }}</p>
        <p
          class="text-4xl font-bold tabular-nums"
          :class="winnerSide && winnerSide !== 'T' ? 'text-zinc-500' : 'text-white'"
        >
          {{ teamScore('T') }}
        </p>
      </div>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-3">
      <!-- Tabs -->
      <div class="inline-flex rounded-lg border border-zinc-800 bg-zinc-900 p-1" role="tablist">
        <button
          v-for="tab in tabs"
          :key="tab.id"
          role="tab"
          :aria-selected="activeTab === tab.id"
          class="cursor-pointer rounded-md px-4 py-1.5 text-sm font-medium transition-colors"
          :class="activeTab === tab.id ? 'bg-zinc-800 text-[#FF5533]' : 'text-zinc-400 hover:text-zinc-100'"
          @click="activeTab = tab.id"
        >
          {{ tab.label }}
        </button>
      </div>

      <div class="flex items-center gap-3 text-xs">
        <p class="text-zinc-500">Click a column to sort both teams, a name to open the profile.</p>
        <span
          v-if="fromCache"
          class="rounded-full bg-zinc-800 px-2.5 py-0.5 font-medium text-zinc-300 ring-1 ring-inset ring-zinc-700"
          title="This demo was already parsed, the stats were loaded instantly"
        >
          Loaded from cache
        </span>
      </div>
    </div>

    <!-- One scoreboard per team -->
    <div
      v-for="team in teams"
      :key="team.side"
      class="overflow-hidden rounded-xl border border-zinc-800 bg-zinc-900"
    >
      <div class="relative flex items-center justify-between gap-3 border-b border-zinc-800 px-6 py-3">
        <span class="absolute inset-y-0 left-0 w-1" :class="sides[team.side].bar"></span>
        <div class="flex min-w-0 items-center gap-3">
          <span class="rounded-md px-2 py-0.5 text-xs font-bold ring-1 ring-inset" :class="sides[team.side].badge">
            {{ sides[team.side].label }}
          </span>
          <h2 class="truncate font-semibold">{{ team.name }}</h2>
          <span
            v-if="winnerSide === team.side"
            class="rounded-full bg-[#FF5533]/15 px-2 py-0.5 text-xs font-medium text-[#FF5533]"
          >
            Winner
          </span>
        </div>
        <span class="text-2xl font-bold tabular-nums text-zinc-200">{{ team.score }}</span>
      </div>

      <div class="overflow-x-auto">
        <table class="w-full table-fixed text-left text-sm" :class="tableMinWidth">
          <thead>
            <tr class="bg-zinc-950/50 text-xs text-zinc-400">
              <th class="w-48 px-6 py-3 font-medium">Player</th>
              <th
                v-for="col in columns"
                :key="col.key"
                class="cursor-pointer px-4 py-3 text-center font-medium whitespace-nowrap select-none hover:text-zinc-100"
                :class="[
                  sortKey === col.key ? 'text-[#FF5533]' : '',
                  col.divider ? 'border-l border-zinc-800' : '',
                  col.width || ''
                ]"
                :title="col.title"
                @click="setSort(col.key)"
              >
                {{ col.label }}<span v-if="sortKey === col.key"> ↓</span>
              </th>
            </tr>
          </thead>
          <tbody class="divide-y divide-zinc-800">
            <tr v-if="team.players.length === 0">
              <td :colspan="columns.length + 1" class="px-6 py-4 text-center text-zinc-500">
                No players found for this side
              </td>
            </tr>
            <tr v-for="player in team.players" :key="player.id" class="transition-colors hover:bg-zinc-800/60">
              <!-- Name and the "rounds played" note on separate lines, each cut with … inside the column -->
              <td class="px-6 py-3">
                <RouterLink
                  :to="{ name: 'player', params: { steamid: player.id } }"
                  class="block truncate font-medium text-white hover:text-[#FF5533]"
                  :title="player.name"
                >
                  {{ player.name }}
                </RouterLink>
                <div v-if="partialRounds(player)" class="truncate text-xs text-zinc-500" title="Left early or joined late">
                  {{ partialRounds(player) }}
                </div>
              </td>
              <td
                v-for="col in columns"
                :key="col.key"
                class="px-4 py-3 text-center tabular-nums whitespace-nowrap"
                :class="[col.color, col.divider ? 'border-l border-zinc-800' : '']"
              >
                <span v-if="col.type === 'duel' && openingDuels(player) === 0" class="text-zinc-600">0 – 0</span>
                <template v-else-if="col.type === 'duel'">
                  <span class="text-emerald-400">{{ player.opening_kills ?? 0 }}</span>
                  <span class="text-zinc-600"> – </span>
                  <span class="text-rose-400">{{ player.opening_deaths ?? 0 }}</span>
                </template>
                <template v-else-if="col.type === 'entryRate'">
                  <span v-if="openingDuels(player) === 0" class="text-zinc-600" title="No opening duels">—</span>
                  <span v-else :class="entryRateClass(player)">{{ player.opening_success }}%</span>
                </template>
                <span v-else-if="col.type === 'diff'" :class="diffClass(kdDiff(player))">
                  {{ kdDiff(player) > 0 ? '+' : '' }}{{ kdDiff(player) }}
                </span>
                <span v-else-if="col.type === 'rating'" class="font-semibold" :class="ratingClass(player.rating ?? 0)">
                  {{ (player.rating ?? 0).toFixed(2) }}
                </span>
                <template v-else-if="col.type === 'clutches'">
                  <span v-if="clutchSummary(player).played === 0" class="text-zinc-600">—</span>
                  <span v-else>
                    <span :class="clutchSummary(player).won > 0 ? 'text-white' : 'text-zinc-400'">{{
                      clutchSummary(player).won
                    }}</span>
                    <span class="text-zinc-600">/{{ clutchSummary(player).played }}</span>
                  </span>
                </template>
                <template v-else-if="col.type === 'multiKills'">
                  <span v-if="multiKills(player).length === 0" class="text-zinc-600">—</span>
                  <span v-else class="inline-flex gap-2">
                    <span v-for="tier in multiKills(player)" :key="tier.n" :class="tier.color">
                      {{ tier.count }}×{{ tier.n }}K
                    </span>
                  </span>
                </template>
                <template v-else>{{ cellValue(player, col) }}{{ col.suffix || '' }}</template>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>
