import { LocationProvider, ErrorBoundary, Router, Route } from "preact-iso";
import { routes } from "./routes.ts";

export function App() {
  return (
    <LocationProvider>
      <ErrorBoundary onError={(e) => console.error(e)}>
        <nav>
          <a href="/">Home</a>{" | "}
          <a href="/about">About</a>{" | "}
          <a href="/posts/hello">A post</a>
        </nav>
        <Router>
          {routes.map((r) => (
            <Route
              key={r.path}
              path={r.path === "*" ? undefined : r.path}
              default={r.default}
              component={r.component}
            />
          ))}
        </Router>
      </ErrorBoundary>
    </LocationProvider>
  );
}
