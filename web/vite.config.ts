import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react()],
  // `npm run dev` serves the pages itself and leaves the API to `just serve`.
  server: { proxy: { "/api": "http://localhost:8080" } },
});
