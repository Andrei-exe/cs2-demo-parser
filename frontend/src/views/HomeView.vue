<script setup>
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { RouterLink, useRouter } from 'vue-router'

import { uploadDemo, followJob, rememberUpload, listMatches, isNoDatabase } from '../api.js'
import { teamName, formatAdded, formatAddedFull } from '../format.js'

const router = useRouter()

// ---- Upload ----

const selectedFile = ref(null)
const errorMsg = ref('')

// Where the current analysis is: idle -> uploading -> queued -> running -> idle
const phase = ref('idle')
const progress = ref(0) // 0..1, meaning depends on the phase
const isLoading = computed(() => phase.value !== 'idle')
const progressPercent = computed(() => Math.round(progress.value * 100))

const phaseLabels = {
  uploading: 'Uploading demo',
  queued: 'Waiting in queue',
  running: 'Parsing demo'
}

let stopFollowing = null
const closeStream = () => {
  if (stopFollowing) {
    stopFollowing()
    stopFollowing = null
  }
}

const fail = (message) => {
  closeStream()
  errorMsg.value = message
  phase.value = 'idle'
}

const onFileChange = (event) => {
  selectedFile.value = event.target.files[0]
  errorMsg.value = ''
}

// When the job is done, the match gets its own page (and a link you can share)
const onDone = (job) => {
  phase.value = 'idle'
  if (!job.hash) {
    fail('The server finished but sent no match id')
    return
  }
  rememberUpload(job.hash, job.result, Boolean(job.cached))
  router.push({ name: 'match', params: { hash: job.hash } })
}

const analyze = async () => {
  if (!selectedFile.value) {
    errorMsg.value = 'Please select a .dem file first'
    return
  }

  closeStream()
  errorMsg.value = ''
  progress.value = 0
  phase.value = 'uploading'

  try {
    const jobId = await uploadDemo(selectedFile.value, (p) => (progress.value = p))
    phase.value = 'queued'
    progress.value = 0
    stopFollowing = followJob(jobId, {
      onProgress: (status, p) => {
        phase.value = status === 'queued' ? 'queued' : 'running'
        progress.value = p
      },
      onDone,
      onFailed: fail
    })
  } catch (err) {
    fail(err.message)
  }
}

onBeforeUnmount(closeStream)

// ---- Recent matches ----

const PAGE = 10
const matches = ref([])
const listState = ref('loading') // loading | ready | nodb | error
const listError = ref('')
const loadingMore = ref(false)
const hasMore = ref(false)

const loadMatches = async () => {
  try {
    const page = await listMatches(PAGE, matches.value.length)
    matches.value.push(...page)
    hasMore.value = page.length === PAGE
    listState.value = 'ready'
  } catch (err) {
    if (isNoDatabase(err)) {
      listState.value = 'nodb'
    } else if (matches.value.length === 0) {
      listState.value = 'error'
      listError.value = err.message
    } else {
      listError.value = err.message
    }
  }
}

const loadMore = async () => {
  loadingMore.value = true
  listError.value = ''
  await loadMatches()
  loadingMore.value = false
}

onMounted(loadMatches)
</script>

<template>
  <div>
    <p class="mb-4 text-zinc-400">Upload a .dem file to see the match stats.</p>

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
        class="cursor-pointer rounded-lg bg-[#FF5533] px-5 py-2 text-sm font-semibold whitespace-nowrap text-zinc-950 transition hover:bg-[#ff6e52] disabled:cursor-wait disabled:bg-zinc-700 disabled:text-zinc-400"
        :disabled="isLoading"
        @click="analyze"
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
          <div class="h-4 w-4 animate-spin rounded-full border-2 border-[#FF5533] border-t-transparent"></div>
          <span class="font-medium">{{ phaseLabels[phase] }}</span>
        </div>
        <span v-if="phase !== 'queued'" class="text-zinc-400 tabular-nums">{{ progressPercent }}%</span>
      </div>
      <div class="h-2 overflow-hidden rounded-full bg-zinc-800">
        <div v-if="phase === 'queued'" class="h-full w-1/3 animate-pulse rounded-full bg-zinc-600"></div>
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

    <!-- Recent matches -->
    <section class="mt-10">
      <h2 class="mb-3 text-lg font-semibold">Recent matches</h2>

      <p v-if="listState === 'loading'" class="text-sm text-zinc-500">Loading matches...</p>

      <p
        v-else-if="listState === 'nodb'"
        class="rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-3 text-sm text-zinc-400"
      >
        Match history needs the database. Start the API with <code class="text-zinc-200">DATABASE_URL</code>
        set to keep every analyzed demo here.
      </p>

      <p
        v-else-if="listState === 'error'"
        class="rounded-lg border border-rose-900 bg-rose-950/60 px-4 py-3 text-sm text-rose-200"
      >
        {{ listError }}
      </p>

      <p
        v-else-if="matches.length === 0"
        class="rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-3 text-sm text-zinc-400"
      >
        No matches yet. Analyze a demo and it will show up here.
      </p>

      <template v-else>
        <div class="divide-y divide-zinc-800 overflow-hidden rounded-xl border border-zinc-800 bg-zinc-900">
          <RouterLink
            v-for="m in matches"
            :key="m.hash"
            :to="{ name: 'match', params: { hash: m.hash } }"
            class="grid grid-cols-[7rem_1fr_auto] items-center gap-4 px-5 py-3 text-sm transition-colors hover:bg-zinc-800/60 sm:grid-cols-[8rem_1fr_auto_7rem]"
          >
            <span class="truncate font-medium text-zinc-100">{{ m.map_name || 'Unknown map' }}</span>
            <span class="flex min-w-0 items-center gap-2">
              <span class="truncate text-sky-400">{{ teamName(m, 'CT') }}</span>
              <span class="font-semibold whitespace-nowrap text-white tabular-nums">
                {{ m.ct.score }} – {{ m.t.score }}
              </span>
              <span class="truncate text-amber-400">{{ teamName(m, 'T') }}</span>
            </span>
            <span class="text-xs whitespace-nowrap text-zinc-500 tabular-nums">{{ m.rounds }} rounds</span>
            <span
              class="hidden text-right text-xs whitespace-nowrap text-zinc-500 sm:block"
              :title="'Added ' + formatAddedFull(m.created_at)"
            >
              {{ formatAdded(m.created_at) }}
            </span>
          </RouterLink>
        </div>

        <p v-if="listError" class="mt-3 text-sm text-rose-300">{{ listError }}</p>
        <button
          v-if="hasMore"
          class="mt-3 cursor-pointer rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-2 text-sm font-medium text-zinc-200 transition hover:bg-zinc-800 disabled:cursor-wait disabled:text-zinc-500"
          :disabled="loadingMore"
          @click="loadMore"
        >
          {{ loadingMore ? 'Loading...' : 'Load more' }}
        </button>
      </template>
    </section>
  </div>
</template>
