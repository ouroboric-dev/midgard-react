import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { HomeView } from "./view";

// A view's test builds the screen object by hand and renders the view.
describe("HomeView", () => {
  it("shows the title and the intro", () => {
    render(<HomeView screen={{ title: "Gallery", intro: "Photos of the coast." }} />);
    expect(screen.getByRole("heading", { name: "Gallery" })).toBeInTheDocument();
    expect(screen.getByText("Photos of the coast.")).toBeInTheDocument();
  });
});
