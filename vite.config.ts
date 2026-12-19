import {fileURLToPath} from "node:url";

import react from "@vitejs/plugin-react";
import {defineConfig} from "vite";

const backend = "http://localhost:8080";

export default defineConfig(() => {
  return {
    plugins: [react()],
    resolve: {
      alias: {"@": fileURLToPath(new URL("./frontend", import.meta.url))},
    },
    publicDir: "frontend/public",
    build: {
      outDir: "dist",
      rollupOptions: {
        output: {
          manualChunks: (id) => {
            if (!id.includes("node_modules")) {
              return undefined;
            }
            if (id.includes("/node_modules/@mantine/") || id.includes("/node_modules/@floating-ui/")) {
              return "vendor-mantine";
            }
            if (id.includes("/node_modules/react/") || id.includes("/node_modules/react-dom/") || id.includes("/node_modules/react-router")) {
              return "vendor-react";
            }
            if (id.includes("/node_modules/@tanstack/")) {
              return "vendor-query";
            }
            return undefined;
          },
        },
      },
    },
    server: {
      host: "0.0.0.0",
      port: 3000,
      proxy: {
        "^/mcp$": {target: backend, changeOrigin: true},
        "^/api(?:/|$)": {target: backend, changeOrigin: true},
        "^/ws(?:/|$)": {target: backend, ws: true},
      },
    },
  };
});
