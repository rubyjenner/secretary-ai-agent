import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    // allow opening the dev server through an ngrok address (e.g. from a phone)
    allowedHosts: [".ngrok-free.app", ".ngrok-free.dev"],
    proxy: {
  "/api": "http://localhost:8080",
  "/webhook": "http://localhost:8080",
},
  },
});
