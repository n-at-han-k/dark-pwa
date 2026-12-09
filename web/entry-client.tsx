import { hydrate } from "preact-iso";
import { registerSW } from "virtual:pwa-register";
import { App } from "./App.tsx";

hydrate(<App />, document.getElementById("app")!);
registerSW({ immediate: true });
