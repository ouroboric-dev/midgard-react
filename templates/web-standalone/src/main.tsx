import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import { router } from "./router";

const client = new QueryClient();
const el = document.getElementById("root");
if (!el) throw new Error("index.html has no #root");

// The page arrives already written by the build. The router loads first, so that the app replaces that HTML with
// the same page, never with an empty one.
void router.load().then(() => {
  createRoot(el).render(
    <StrictMode>
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </StrictMode>,
  );
});
