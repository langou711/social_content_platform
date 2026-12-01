import { createRouter, createWebHistory } from 'vue-router'
import HomeView from './views/HomeView.vue'
import DetailView from './views/DetailView.vue'
import AuthView from './views/AuthView.vue'
import ComposerView from './views/ComposerView.vue'
import NotificationsView from './views/NotificationsView.vue'
import MyProfileView from './views/MyProfileView.vue'
import PeopleView from './views/PeopleView.vue'
import { signedIn } from './session'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: HomeView },
    { path: '/notes/:id', component: DetailView },
    { path: '/auth', component: AuthView },
    { path: '/compose', component: ComposerView, meta: { auth: true } },
    { path: '/notifications', component: NotificationsView, meta: { auth: true } },
    { path: '/me', component: MyProfileView, meta: { auth: true } },
    { path: '/people/:id?', name: 'people', component: PeopleView },
  ],
})

router.beforeEach(to =>
  to.meta.auth && !signedIn.value
    ? { path: '/auth', query: { next: to.fullPath } }
    : true,
)
