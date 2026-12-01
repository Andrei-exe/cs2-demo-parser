<script setup>
import { ref, computed, onBeforeUnmount } from 'vue'

// Same origin: Vite's dev proxy (npm run dev) or nginx (Docker) forwards /api to the Go server
const API_URL = ''

const selectedFile = ref(null)
const matchData = ref(null)
const fromCache = ref(false) // the server already had this demo parsed
const errorMsg = ref('')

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

// Where the current analysis is: idle -> uploading -> queued -> running -> idle
const phase = ref('idle')
const progress = ref(0) // 0..1, meaning depends on the phase
const isLoading = computed(() => phase.value !== 'idle')

let eventSource = null
let finished = false

const phaseLabels = {
  uploading: 'Uploading demo',
  queued: 'Waiting in queue',
  running: 'Parsing demo'
}
const progressPercent = computed(() => Math.round(progress.value * 100))

const onFileChange = (event) => {
  selectedFile.value = event.target.files[0]
  errorMsg.value = ''
}

const closeStream = () => {
  if (eventSource) {
    eventSource.close()
    eventSource = null
  }
}

const fail = (message) => {
  closeStream()
  errorMsg.value = message
  phase.value = 'idle'
}

// fetch() can't report upload progress, XMLHttpRequest can
const uploadFile = (file) =>
  new Promise((resolve, reject) => {
    const formData = new FormData()
    formData.append('demo', file)

    const xhr = new XMLHttpRequest()
    xhr.open('POST', `${API_URL}/api/upload`)
    xhr.responseType = 'json'

    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) progress.value = e.loaded / e.total
    }
    xhr.onload = () => {
      const data = xhr.response || {}
      if (xhr.status === 202 && data.job_id) {
        resolve(data.job_id)
        return
      }
      let message = data.error || `Upload failed (HTTP ${xhr.status})`
      const retryAfter = xhr.getResponseHeader('Retry-After')
      if (xhr.status === 503 && retryAfter) message += ` (retry in ${retryAfter}s)`
      reject(new Error(message))
    }
    xhr.onerror = () => reject(new Error('Could not reach the server. Is the API running?'))
    xhr.send(formData)
  })

// Follows the job live through Server-Sent Events until it is done or failed
const followJob = (jobId) => {
  finished = false
  eventSource = new EventSource(`${API_URL}/api/jobs/${jobId}/events`)

  eventSource.addEventListener('progress', (e) => {
    const data = JSON.parse(e.data)
    phase.value = data.status === 'queued' ? 'queued' : 'running'
    progress.value = data.progress
  })

  eventSource.addEventListener('done', (e) => {
    finished = true
    // Close first: EventSource would otherwise reconnect when the server ends the stream
    closeStream()
    const job = JSON.parse(e.data)
    fromCache.value = Boolean(job.cached)
    matchData.value = job.result
    phase.value = 'idle'
  })

  eventSource.addEventListener('failed', (e) => {
    finished = true
    fail(JSON.parse(e.data).error || 'Parsing failed')
  })

  eventSource.onerror = () => {
    if (!finished) fail('Lost connection to the server while parsing')
  }
}

const uploadDemo = async () => {
  if (!selectedFile.value) {
    errorMsg.value = 'Please select a .dem file first'
    return
  }

  closeStream()
  errorMsg.value = ''
  matchData.value = null
  fromCache.value = false
  progress.value = 0
  phase.value = 'uploading'

  try {
    const jobId = await uploadFile(selectedFile.value)
    phase.value = 'queued'
    progress.value = 0
    followJob(jobId)
  } catch (err) {
    fail(err.message)
  }
}

onBeforeUnmount(closeStream)

const kdDiff = (player) => (player.kills ?? 0) - (player.deaths ?? 0)

// Overview: what you read first (rating goes here once the backend has it)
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

// Green above average, red below, white around 1.00
const ratingClass = (value) => {
  if (value >= 1.1) return 'text-emerald-400'
  if (value < 0.9) return 'text-rose-400'
  return 'text-white'
}

// Advanced: how the frags and the damage happened (trades and clutches go here)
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

const diffClass = (value) => {
  if (value > 0) return 'text-emerald-400'
  if (value < 0) return 'text-rose-400'
  return 'text-zinc-400'
}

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

const totalRounds = computed(() => matchData.value?.rounds?.length ?? 0)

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

// Visual identity of each side; the backend only sends "CT" / "T"
const sides = {
  CT: {
    fallbackName: 'Counter-Terrorists',
    label: 'CT',
    text: 'text-sky-400',
    badge: 'bg-sky-400/10 text-sky-300 ring-sky-400/30',
    bar: 'bg-sky-400'
  },
  T: {
    fallbackName: 'Terrorists',
    label: 'T',
    text: 'text-amber-400',
    badge: 'bg-amber-400/10 text-amber-300 ring-amber-400/30',
    bar: 'bg-amber-400'
  }
}

const sortPlayers = (players) => {
  const key = sortKey.value
  const col = columns.value.find((c) => c.key === key)
  const value = col?.sortValue ?? ((p) => p[key] ?? 0)
  return [...players].sort((a, b) => value(b) - value(a))
}

const teamName = (side) => matchData.value?.[side.toLowerCase()]?.name || sides[side].fallbackName
const teamScore = (side) => matchData.value?.[side.toLowerCase()]?.score ?? 0

// One entry per side, winner first (like the in-game scoreboard). Ties keep CT on top.
const teams = computed(() => {
  if (!matchData.value || !matchData.value.players) return []
  const all = Object.values(matchData.value.players)

  const result = ['CT', 'T'].map((side) => ({
    side,
    name: teamName(side),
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
  <div class="min-h-screen bg-zinc-950 px-4 py-10 text-zinc-100">
    <div class="mx-auto max-w-7xl">
      <!-- Header -->
      <header class="mb-8">
        <h1 class="text-3xl font-bold tracking-tight">CS2 Demo Analyzer</h1>
        <p class="mt-1 text-zinc-400">Upload a .dem file to see the match stats.</p>
      </header>

      <!-- Upload -->
      <div
        class="mb-6 flex flex-col gap-3 rounded-xl border border-zinc-800 bg-zinc-900 p-4 sm:flex-row sm:items-center"
      >
        <input
          type="file"
          accept=".dem"
          class="block w-full cursor-pointer text-sm text-zinc-400 file:mr-4 file:cursor-pointer file:rounded-lg file:border-0 file:bg-zinc-800 file:px-4 file:py-2 file:text-sm file:font-medium file:text-zinc-100 hover:file:bg-zinc-700"
          @change="onFileChange"
        />
        <button
          class="cursor-pointer rounded-lg bg-[#FF5533] text-zinc-950 px-5 py-2 text-sm font-semibold whitespace-nowrap transition hover:bg-[#ff6e52] disabled:cursor-wait disabled:bg-zinc-700 disabled:text-zinc-400"
          :disabled="isLoading"
          @click="uploadDemo"
        >
          {{ isLoading ? 'Analyzing...' : 'Analyze demo' }}
        </button>
      </div>

      <!-- Error -->
      <div
        v-if="errorMsg"
        class="mb-6 rounded-lg border border-rose-900 bg-rose-950/60 px-4 py-3 text-sm text-rose-200"
        role="alert"
      >
        {{ errorMsg }}
      </div>

      <!-- Progress -->
      <div v-if="isLoading" class="mb-6 rounded-xl border border-zinc-800 bg-zinc-900 p-5">
        <div class="mb-3 flex items-center justify-between gap-3 text-sm">
          <div class="flex items-center gap-2 text-zinc-200">
            <div
              class="h-4 w-4 animate-spin rounded-full border-2 border-[#FF5533] border-t-transparent"
            ></div>
            <span class="font-medium">{{ phaseLabels[phase] }}</span>
          </div>
          <span v-if="phase !== 'queued'" class="tabular-nums text-zinc-400">{{ progressPercent }}%</span>
        </div>
        <div class="h-2 overflow-hidden rounded-full bg-zinc-800">
          <div
            v-if="phase === 'queued'"
            class="h-full w-1/3 animate-pulse rounded-full bg-zinc-600"
          ></div>
          <div
            v-else
            class="h-full rounded-full bg-[#FF5533] transition-[width] duration-200 ease-out"
            :style="{ width: progressPercent + '%' }"
          ></div>
        </div>
        <p class="mt-3 text-xs text-zinc-500">
          <template v-if="phase === 'uploading'">Sending the file to the server</template>
          <template v-else-if="phase === 'queued'">Other demos are being parsed, please wait</template>
          <template v-else>Parsing your demo</template>
        </p>
      </div>

      <!-- Results -->
      <div v-if="matchData" class="space-y-6">
        <!-- Score -->
        <div
          class="grid grid-cols-[1fr_auto_1fr] items-center gap-4 rounded-xl border border-zinc-800 bg-zinc-900 px-6 py-5"
        >
          <div class="min-w-0">
            <p class="truncate text-xs font-medium" :class="sides.CT.text">{{ teamName('CT') }}</p>
            <p
              class="text-4xl font-bold tabular-nums"
              :class="winnerSide && winnerSide !== 'CT' ? 'text-zinc-500' : 'text-white'"
            >
              {{ teamScore('CT') }}
            </p>
          </div>
          <span class="rounded-full bg-zinc-800 px-4 py-1 text-sm font-medium text-zinc-200">
            {{ matchData.map_name || 'Unknown map' }}
          </span>
          <div class="min-w-0 text-right">
            <p class="truncate text-xs font-medium" :class="sides.T.text">{{ teamName('T') }}</p>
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
              :class="
                activeTab === tab.id ? 'bg-zinc-800 text-[#FF5533]' : 'text-zinc-400 hover:text-zinc-100'
              "
              @click="activeTab = tab.id"
            >
              {{ tab.label }}
            </button>
          </div>

          <div class="flex items-center gap-3 text-xs">
            <p class="text-zinc-500">Click a column to sort both teams.</p>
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
              <span
                class="rounded-md px-2 py-0.5 text-xs font-bold ring-1 ring-inset"
                :class="sides[team.side].badge"
              >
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
                <tr
                  v-for="player in team.players"
                  :key="player.steam_id"
                  class="transition-colors hover:bg-zinc-800/60"
                >
                  <!-- Name and the "rounds played" note on separate lines, each cut with … inside the column -->
                  <td class="px-6 py-3">
                    <div class="truncate font-medium text-white" :title="player.name">{{ player.name }}</div>
                    <div
                      v-if="partialRounds(player)"
                      class="truncate text-xs text-zinc-500"
                      title="Left early or joined late"
                    >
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
                    <span
                      v-else-if="col.type === 'rating'"
                      class="font-semibold"
                      :class="ratingClass(player.rating ?? 0)"
                    >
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
    </div>
  </div>
</template>