<script setup>
import { RouterLink, RouterView } from 'vue-router'
</script>

<template>
  <div class="min-h-screen bg-zinc-950 px-4 py-10 text-zinc-100">
    <div class="mx-auto max-w-7xl">
      <header class="mb-6">
        <RouterLink to="/" class="text-3xl font-bold tracking-tight hover:text-[#FF5533]">
          CS2 Demo Analyzer
        </RouterLink>
      </header>

      <RouterView />
    </div>
  </div>
</template>
