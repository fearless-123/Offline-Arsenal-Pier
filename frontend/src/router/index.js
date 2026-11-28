import { createRouter, createWebHistory } from 'vue-router'

import Notes from '../views/Notes.vue'
import Home from '../views/Home.vue'
import Detail from '../views/Detail.vue'
import Stats from '../views/Stats.vue'
import DomainGuide from '../views/DomainGuide.vue'
import Agent from '../views/Agent.vue'
import Settings from '../views/Settings.vue'
import Files from '../views/Files.vue'

export default createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'notes', component: Notes },
    { path: '/knowledge', name: 'knowledge', component: Home },
    { path: '/vulns/:id', name: 'detail', component: Detail, props: true },
    { path: '/domain-guide', name: 'domain-guide', component: DomainGuide },
    { path: '/agent', name: 'agent', component: Agent },
    { path: '/stats', name: 'stats', component: Stats },
    { path: '/files', name: 'files', component: Files },
    { path: '/settings', name: 'settings', component: Settings },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})
