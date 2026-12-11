import { createRouter, createWebHistory } from 'vue-router'

import HomeView from './views/HomeView.vue'
import MatchView from './views/MatchView.vue'
import PlayerView from './views/PlayerView.vue'

// Real URLs (no #): nginx sends unknown paths to index.html (try_files), Vite does it in dev
export default createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'home', component: HomeView },
    { path: '/matches/:hash', name: 'match', component: MatchView },
    { path: '/players/:steamid', name: 'player', component: PlayerView },
    { path: '/:pathMatch(.*)*', redirect: '/' }
  ],
  scrollBehavior: (to, from, saved) => saved || { top: 0 }
})
