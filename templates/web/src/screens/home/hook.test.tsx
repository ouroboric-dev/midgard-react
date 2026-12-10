import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { useHome } from "./hook";

// A hook's test stubs fetch and reads the screen the hook makes.
function renderHome() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return renderHook(() => useHome(), {
    wrapper: ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  });
}

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

function answer(status: number, body: unknown) {
  const fetch = vi.fn(async () => json(status, body));
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

describe("useHome", () => {
  it("is loading until the API answers, then ready with what /api/healthz says", async () => {
    answer(200, { status: "ok" });
    const { result } = renderHome();
    expect(result.current.state).toBe("loading");
    await waitFor(() => expect(result.current).toMatchObject({ state: "ready", api: "ok" }));
  });

  it("is ready, saying so, when the database is unavailable", async () => {
    answer(503, { status: "database unavailable" });
    const { result } = renderHome();
    await waitFor(() => expect(result.current).toMatchObject({ state: "ready", api: "database unavailable" }));
  });

  it("is unreachable when the request fails", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new TypeError("network"))));
    const { result } = renderHome();
    await waitFor(() => expect(result.current.state).toBe("unreachable"));
  });

  it("is unreachable on an answer the contract does not give", async () => {
    answer(500, { status: "ok" });
    const { result } = renderHome();
    await waitFor(() => expect(result.current.state).toBe("unreachable"));
  });

  it("asks the API again on retry", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new TypeError("network"))));
    const { result } = renderHome();
    await waitFor(() => expect(result.current.state).toBe("unreachable"));
    const fetch = answer(200, { status: "ok" });
    act(() => result.current.retry());
    await waitFor(() => expect(result.current).toMatchObject({ state: "ready", api: "ok" }));
    expect(fetch).toHaveBeenCalledTimes(1);
  });
});
