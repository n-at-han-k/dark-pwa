import { lazy } from "preact-iso";

export const routes = [
  { path: "/", component: lazy(() => import("./pages/home.tsx")), title: "Home" },
  { path: "/about", component: lazy(() => import("./pages/about.tsx")), title: "About" },
  { path: "/posts/:id", component: lazy(() => import("./pages/post.tsx")), title: "Post :id" },
  { path: "*", component: lazy(() => import("./pages/not-found.tsx")), title: "Not found", default: true }
];
