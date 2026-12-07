import { Button } from "@/components/ui/button";
import type { HomeScreen } from "./screen";

/** The words for each state a person can see. */
function health(screen: HomeScreen): string {
  switch (screen.state) {
    case "loading":
      return "checking";
    case "unreachable":
      return "not reachable";
    case "ready":
      return screen.api;
  }
}

export function HomeView({ screen }: { screen: HomeScreen }) {
  return (
    <main className="ds-page">
      <section className="ds-stack">
        <h1>Gallery</h1>
        <p className="text-small text-muted-foreground">API: {health(screen)}</p>
        <Button variant="outlined" onClick={screen.retry}>
          Reload
        </Button>
      </section>
    </main>
  );
}
