import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import { gzipSync } from "node:zlib";
import { readFile, writeFile } from "node:fs/promises";
import { resolve } from "node:path";
export default defineConfig({
  plugins: [
    react(),
    {
      name: "precompress-assets",
      async writeBundle(options, bundle) {
        // Read the final bytes: Vite rewrites import/preload references after
        // generateBundle hooks, so compressing there can corrupt lazy imports.
        for (const output of Object.values(bundle)) {
          if (!/\.(js|css)$/.test(output.fileName)) continue;
          const path = resolve(options.dir!, output.fileName);
          await writeFile(
            path + ".gz",
            gzipSync(await readFile(path), { level: 9 }),
          );
        }
      },
    },
  ],
  base: "./",
  build: {
    outDir: "../internal/server/dashboard/dist",
    emptyOutDir: true,
    // Console is lazy-loaded; keep an explicit 1 MB ceiling for UI/chart chunks.
    chunkSizeWarningLimit: 1000,
  },
  server: {
    proxy: {
      "/dashboard/api": "http://127.0.0.1:3050",
      "/metrics": "http://127.0.0.1:3050",
    },
  },
  test: { include: ["src/**/*.test.ts"], environment: "node" },
});
