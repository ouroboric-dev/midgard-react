import { createRootRoute, createRoute, createRouter, Outlet } from "@tanstack/react-router";
import { Home } from "@/routes";
import { Styleguide } from "@/routes/styleguide";

const root = createRootRoute({ component: () => <Outlet /> });
const index = createRoute({ getParentRoute: () => root, path: "/", component: Home });
// Every component in every state. No page of the product links to it.
const styleguide = createRoute({ getParentRoute: () => root, path: "/styleguide", component: Styleguide });

/** The routes of the app. A page is a route here and a file under src/routes that joins a screen's hook and view. */
export const router = createRouter({ routeTree: root.addChildren([index, styleguide]) });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
