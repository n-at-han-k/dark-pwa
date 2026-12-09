import { defineConfig } from "vite";
import preact from "@preact/preset-vite";
import { VitePWA } from "vite-plugin-pwa";
import fs from "node:fs";
import path from "node:path";

// Moves build.mjs into vite: generate the polyglot-utils route manifest (from web/routes.ts)
// and a preload manifest (from Vite's manifest) for the Go server.
function darkPwaPlugin() {
  let outDir;
  return {
    name: "dark-pwa",
    configResolved(config) {
      outDir = path.resolve(config.root, config.build.outDir);
    },
    closeBundle() {
      // Only run for the client build (the SSR build outputs to dist/server).
      if (!outDir.endsWith(path.join("dist", "client"))) return;

      // Route manifest for the Go server (polyglot-utils README pattern).
      const routesSrc = fs.readFileSync("web/routes.ts", "utf8");
      const routes = [];
      const objRe = /\{([^}]+)\}/g;
      for (const m of routesSrc.matchAll(objRe)) {
        const obj = m[1];
        const routePath = obj.match(/path:\s*"([^"]+)"/)?.[1];
        const comp = obj.match(/import\("([^"]+)"\)/)?.[1];
        const title = obj.match(/title:\s*"([^"]+)"/)?.[1];
        if (!routePath || !comp || !title) continue;
        routes.push({
          path: routePath,
          component: comp.replace(/^\.\//, "web/"),
          title,
          default: /\bdefault:\s*true\b/.test(obj)
        });
      }
      fs.mkdirSync("dist", { recursive: true });
      fs.writeFileSync("dist/routes.json", JSON.stringify(routes, null, 2));

      // Preload manifest for the Go server: source module -> {file, css, imports} (public paths).
      // Derived from Vite's manifest so Go can preload the matched route's chunk.
      const viteManifestPath = path.join(outDir, ".vite/manifest.json");
      const meta = JSON.parse(fs.readFileSync(viteManifestPath, "utf8"));
      const manifest = {};
      for (const [key, entry] of Object.entries(meta)) {
        if (!entry.file) continue;
        const file = "/" + entry.file;
        const imports = (entry.imports || []).map((k) => "/" + (meta[k]?.file || k));
        const css = [...(entry.css || []).map((c) => "/" + c)];
        for (const k of entry.imports || []) {
          for (const c of meta[k]?.css || []) css.push("/" + c);
        }
        manifest[key] = { file, css: [...new Set(css)], imports: [...new Set(imports)] };
      }
      fs.writeFileSync(path.join(outDir, "manifest.json"), JSON.stringify(manifest, null, 2));

      console.log(`dark-pwa: wrote dist/routes.json (${routes.length} routes) and client preload manifest`);
    }
  };
}

export default defineConfig(({ isSsrBuild }) => ({
  plugins: [
    preact(),
    darkPwaPlugin(),
    // Only generate the service worker/manifest for the client build.
    !isSsrBuild &&
      VitePWA({
        registerType: "autoUpdate",
        // SSR serves HTML per route (not a static index.html), so don't use navigateFallback.
        // Precache built assets; navigations are network-first with cache fallback for offline routing.
        workbox: {
          navigateFallback: null,
          globPatterns: ["**/*.{js,css,html,svg}"],
          runtimeCaching: [
            {
              urlPattern: ({ request }) => request.mode === "navigate",
              handler: "NetworkFirst",
              options: { cacheName: "pages", networkTimeoutSeconds: 3 }
            }
          ]
        },
        manifest: {
          name: "Dark PWA",
          short_name: "DarkPWA",
          start_url: "/",
          scope: "/",
          display: "standalone",
          background_color: "#111111",
          theme_color: "#111111",
          icons: [{ src: "/icon.svg", sizes: "any", type: "image/svg+xml", purpose: "any maskable" }]
        }
      })
  ],
  build: {
    manifest: true, // dist/client/.vite/manifest.json
    outDir: "dist/client",
    rollupOptions: { input: "web/entry-client.tsx" }
  },
  // The SSR bundle runs from the Nix store where node_modules is absent, so
  // bundle the runtime deps into dist/server instead of leaving bare imports.
  ssr: {
    noExternal: isSsrBuild ? ["preact", "preact-iso", "preact-render-to-string"] : []
  }
}));
