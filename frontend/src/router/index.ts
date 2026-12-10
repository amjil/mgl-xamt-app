import { createRouter, createWebHistory } from "vue-router"
import { useAuthStore } from "@/stores/useAuthStore"

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/login", name: "login", component: () => import("@/views/LoginView.vue") },
    {
      path: "/auth/callback",
      name: "auth-callback",
      component: () => import("@/views/AuthCallbackView.vue"),
    },
    {
      path: "/",
      name: "home",
      meta: { requiresAuth: true },
      component: () => import("@/views/HomeView.vue"),
    },
    {
      path: "/servers/:serverSlug/:channelSlug?",
      name: "chat",
      meta: { requiresAuth: true },
      component: () => import("@/views/ChatView.vue"),
    },
    {
      path: "/settings",
      name: "settings",
      meta: { requiresAuth: true },
      component: () => import("@/views/SettingsView.vue"),
    },
    {
      path: "/saved",
      name: "saved",
      meta: { requiresAuth: true },
      component: () => import("@/views/SavedView.vue"),
    },
    {
      path: "/profile/:username",
      name: "profile",
      meta: { requiresAuth: true },
      component: () => import("@/views/ProfileView.vue"),
    },
    {
      path: "/invite/:code",
      name: "invite",
      meta: { requiresAuth: true },
      component: () => import("@/views/InviteView.vue"),
    },
    {
      path: "/admin/users",
      name: "admin-users",
      meta: { requiresAuth: true, requiresAdmin: true },
      component: () => import("@/views/AdminUsersView.vue"),
    },
  ],
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (!auth.initialized) {
    await auth.bootstrap()
  }

  if (to.meta.requiresAuth && !auth.isAuthenticated) {
    return { name: "login", query: { redirect: to.fullPath } }
  }

  if (to.meta.requiresAdmin && auth.user?.global_role !== "admin") {
    return { name: "settings" }
  }

  if (to.name === "login" && auth.isAuthenticated) {
    const redirect = typeof to.query.redirect === "string" ? to.query.redirect : null
    return redirect || { name: "home" }
  }
})

export default router
