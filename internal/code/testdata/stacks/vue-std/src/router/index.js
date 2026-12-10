import { createRouter, createWebHistory } from 'vue-router'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/orders', name: 'orders', component: () => import('../views/OrdersView.vue') },
    { path: '/orders/:id', name: 'order', component: () => import('../views/OrderView.vue') },
    { path: '/clients', name: 'clients', component: () => import('../views/ClientsView.vue') },
  ],
})

export default router
