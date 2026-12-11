<script setup>
import { ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'

import Scoreboard from '../components/Scoreboard.vue'
import { getMatch, recallUpload, isNoDatabase } from '../api.js'

const route = useRoute()

const match = ref(null)
const fromCache = ref(false)
const state = ref('loading') // loading | ready | notfound | nodb | error
const errorMsg = ref('')

const load = async (hash) => {
  match.value = null
  fromCache.value = false
  errorMsg.value = ''

  // Just uploaded in this tab: show it straight away, no database needed
  const recent = recallUpload(hash)
  if (recent) {
    match.value = recent.result
    fromCache.value = recent.cached
    state.value = 'ready'
    return
  }

  state.value = 'loading'
  try {
    match.value = await getMatch(hash)
    state.value = 'ready'
  } catch (err) {
    if (err.status === 404) state.value = 'notfound'
    else if (isNoDatabase(err)) state.value = 'nodb'
    else {
      state.value = 'error'
      errorMsg.value = err.message
    }
  }
}

// The same component is reused when only the hash changes
watch(() => route.params.hash, load, { immediate: true })
</script>

<template>
  <div>
    <RouterLink to="/" class="mb-4 inline-block text-sm text-zinc-400 hover:text-zinc-100">
      ← All matches
    </RouterLink>

    <p v-if="state === 'loading'" class="text-sm text-zinc-500">Loading match...</p>

    <div
      v-else-if="state === 'notfound'"
      class="rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-3 text-sm text-zinc-400"
    >
      This match isn't stored. Upload the demo again to see its stats.
    </div>

    <div
      v-else-if="state === 'nodb'"
      class="rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-3 text-sm text-zinc-400"
    >
      Saved matches need the database. Start the API with <code class="text-zinc-200">DATABASE_URL</code> set,
      or upload the demo again.
    </div>

    <div
      v-else-if="state === 'error'"
      class="rounded-lg border border-rose-900 bg-rose-950/60 px-4 py-3 text-sm text-rose-200"
      role="alert"
    >
      {{ errorMsg }}
    </div>

    <Scoreboard v-else :match="match" :from-cache="fromCache" />
  </div>
</template>
