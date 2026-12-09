import { hydrate } from "preact-iso";
import { App } from "./App.tsx";

hydrate(<App />, document.getElementById("app")!);

if ("serviceWorker" in navigator) {
  window.addEventListener("load", () => {
    navigator.serviceWorker.register("/sw.js");
  });
}
