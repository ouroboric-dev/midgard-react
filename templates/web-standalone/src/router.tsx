import { createRootRoute, createRoute, createRouter, Outlet, type RouterHistory } from "@tanstack/react-router";
import { Home } from "@/routes";
import { NotFound } from "@/routes/not-found";
import { Styleguide } from "@/routes/styleguide";

// A page is a route here, a file under src/routes that joins a screen's hook and view, and a line in
// src/routes/pages.ts: the build writes one HTML file for each line. A provider that every page needs goes in the
// root route's component, so that the build and the browser draw the same page.
const root = createRootRoute({ component: () => <Outlet />, notFoundComponent: NotFound });
const index = createRoute({ getParentRoute: () => root, path: "/", component: Home });
// Every component in every state. No page of the product links to it.
const styleguide = createRoute({ getParentRoute: () => root, path: "/styleguide", component: Styleguide });
const routeTree = root.addChildren([index, styleguide]);

/** The app's router. The build passes a history in memory; the browser uses its own. */
export function createAppRouter(history?: RouterHistory) {
  return createRouter({ routeTree, history });
}

export const router = createAppRouter();

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
