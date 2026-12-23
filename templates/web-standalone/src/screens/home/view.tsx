import type { HomeScreen } from "./screen";

export function HomeView({ screen }: { screen: HomeScreen }) {
  return (
    <main className="ds-page">
      <section className="ds-stack">
        <h1>{screen.title}</h1>
        <p>{screen.intro}</p>
      </section>
    </main>
  );
}
