import { Link } from "@/components/ui/link";

export function NotFound() {
  return (
    <main className="ds-page">
      <section className="ds-stack">
        <h1>Page not found</h1>
        <p>
          <Link href="/">Go to the home page</Link>
        </p>
      </section>
    </main>
  );
}
