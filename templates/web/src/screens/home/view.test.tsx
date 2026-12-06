import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { HomeScreen } from "./screen";
import { HomeView } from "./view";

// A view's test builds the screen object by hand and renders the view: no API, no query client.
function show(state: HomeScreen) {
  render(<HomeView screen={state} />);
}

describe("HomeView", () => {
  it.each<[HomeScreen, string]>([
    [{ state: "loading", retry: () => {} }, "API: checking"],
    [{ state: "unreachable", retry: () => {} }, "API: not reachable"],
    [{ state: "ready", api: "database unavailable", retry: () => {} }, "API: database unavailable"],
  ])("words the state $state", (state, words) => {
    show(state);
    expect(screen.getByRole("heading", { name: "Gallery" })).toBeInTheDocument();
    expect(screen.getByText(words)).toBeInTheDocument();
  });

  it("asks again when Reload is pressed", () => {
    const retry = vi.fn();
    show({ state: "unreachable", retry });
    fireEvent.click(screen.getByRole("button", { name: "Reload" }));
    expect(retry).toHaveBeenCalledTimes(1);
  });
});
