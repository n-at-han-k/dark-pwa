import { h } from "preact";
import prerender, { locationStub } from "preact-iso/prerender";
import { App } from "./App.tsx";

export async function render(url: string) {
  locationStub(url);
  const result = await prerender(h(App, {}));
  return { html: result.html, links: Array.from(result.links) };
}
