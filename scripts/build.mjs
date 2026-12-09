import { build } from "esbuild";
import fs from "node:fs";

fs.rmSync("dist", { recursive: true, force: true });

// Route manifest for the Go server (polyglot-utils README pattern).
const routesSrc = fs.readFileSync("web/routes.ts", "utf8");
const routes = [];
const objRe = /\{([^}]+)\}/g;
for (const m of routesSrc.matchAll(objRe)) {
  const obj = m[1];
  const path = obj.match(/path:\s*"([^"]+)"/)?.[1];
  const comp = obj.match(/import\("([^"]+)"\)/)?.[1];
  const title = obj.match(/title:\s*"([^"]+)"/)?.[1];
  if (!path || !comp || !title) continue;
  routes.push({
    path,
    component: comp.replace(/^\.\//, "web/"), // source key, resolved below via metafile
    title,
    default: /\bdefault:\s*true\b/.test(obj)
  });
}
fs.mkdirSync("dist", { recursive: true });
fs.writeFileSync("dist/routes.json", JSON.stringify(routes, null, 2));

const common = {
  bundle: true,
  jsx: "automatic",
  jsxImportSource: "preact",
  loader: { ".ts": "ts", ".tsx": "tsx" },
  logLevel: "info"
};

// Client bundle (hashed, with metafile for preload lookups).
const client = await build({
  ...common,
  entryPoints: ["web/entry-client.tsx"],
  outdir: "dist/client/assets",
  format: "esm",
  splitting: true,
  entryNames: "[name]-[hash]",
  chunkNames: "chunk-[hash]",
  metafile: true
});

// Build manifest: source module -> emitted JS/CSS/imports (public paths).
// Includes the client entry and lazy route chunks.
const meta = client.metafile;
const manifest = {};
const pub = (p) => "/" + p.replace(/^dist\/client\//, "");
for (const [outfile, info] of Object.entries(meta.outputs)) {
  if (!outfile.endsWith(".js")) continue;
  const file = pub(outfile);
  const imports = (info.imports || []).filter((i) => !i.external && i.kind === "import-statement").map((i) => pub(i.path));
  const css = (info.css || []).map(pub);
  for (const imp of info.imports || []) {
    const out = meta.outputs[imp.path];
    if (out && out.css) css.push(...out.css.map(pub));
  }
  const entry = { file, css: [...new Set(css)], imports: [...new Set(imports)] };
  if (info.entryPoint) manifest[info.entryPoint] = entry; // e.g. web/entry-client.tsx
  // also map by any source input that corresponds to a route component
  for (const input of Object.keys(info.inputs)) {
    if (input.startsWith("web/pages/")) manifest[input] = entry;
  }
}
fs.writeFileSync("dist/client/manifest.json", JSON.stringify(manifest, null, 2));

// Server SSR bundle (runs in node; imported by the Go server).
await build({
  ...common,
  entryPoints: ["web/entry-server.tsx"],
  outfile: "dist/server/entry-server.mjs",
  platform: "node",
  format: "esm"
});

console.log("built", routes.length, "routes");
