import { defineConfig } from "vite"
import vue from "@vitejs/plugin-vue"
import tailwindcss from "@tailwindcss/vite"
import path from "node:path"

export default defineConfig({
  plugins: [
    vue(),
    tailwindcss(),
    {
      name: "xamt-sw-allowed",
      configureServer(server) {
        server.middlewares.use((req, res, next) => {
          if (req.url?.startsWith("/pwa/service-worker.js")) {
            res.setHeader("Service-Worker-Allowed", "/")
          }
          next()
        })
      },
    },
  ],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "src"),
    },
  },
  server: {
    host: "0.0.0.0",
    port: 5173,
    strictPort: true,
    proxy: {
      "/api": {
        target: "http://100.64.0.8:4002",
        changeOrigin: true,
        ws: true,
      },
      "/uploads": {
        target: "http://100.64.0.8:4002",
        changeOrigin: true,
      },
    },
  },
})
