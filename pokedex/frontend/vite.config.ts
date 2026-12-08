import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// In Docker the backend is reachable as http://backend:8081 (set via API_URL).
// Outside Docker it defaults to the Go server running on the host.
const apiUrl = process.env.API_URL ?? "http://localhost:8081";

export default defineConfig({
  plugins: [react()],
  server: {
    host: true,
    port: 5173,
    proxy: {
      "/api": apiUrl,
    },
  },
});
