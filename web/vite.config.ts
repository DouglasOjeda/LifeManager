import { fileURLToPath, URL } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { VitePWA } from "vite-plugin-pwa";
import { defineConfig } from "vitest/config";

const themeColor = "#0f766e";

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    VitePWA({
      // "prompt", not "autoUpdate": a new deploy must never reload the open
      // app on its own, or a half typed expense is lost. The shell shows a
      // "tap to update" banner instead (app/UpdateBanner.tsx).
      registerType: "prompt",
      includeAssets: ["favicon.svg", "apple-touch-icon.png"],
      manifest: {
        name: "Life Manager",
        short_name: "Life",
        description: "Budget and life management for our household.",
        display: "standalone",
        start_url: "/",
        scope: "/",
        theme_color: themeColor,
        background_color: "#ffffff",
        icons: [
          { src: "/pwa-192x192.png", sizes: "192x192", type: "image/png" },
          { src: "/pwa-512x512.png", sizes: "512x512", type: "image/png" },
          {
            src: "/maskable-512x512.png",
            sizes: "512x512",
            type: "image/png",
            purpose: "maskable",
          },
        ],
      },
      workbox: {
        // Precache the app shell only. Financial data from /api must never
        // be cached, so there is no runtimeCaching and /api is excluded from
        // the SPA navigation fallback.
        navigateFallback: "/index.html",
        navigateFallbackDenylist: [/^\/api\//],
        runtimeCaching: [],
      },
    }),
  ],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  server: {
    // Listen on the LAN too, so the app can be tried on a phone at
    // http://<lan-ip>:5173 (see README, "Testing on your phone").
    host: true,
    port: 5173,
    strictPort: true,
    proxy: {
      // Keep the browser's Origin header (http://localhost:5173, or the LAN
      // address on a phone) so it can match APP_ORIGIN for the CSRF check.
      "/api": { target: "http://localhost:8080", changeOrigin: false },
    },
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
  },
});
