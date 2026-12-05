import { HealthBadge } from "@/components/health-badge";
import { Button } from "@/components/ui/button";

export function Home() {
  return (
    <main className="mx-auto max-w-3xl p-s5">
      <h1>Gallery</h1>
      <HealthBadge />
      <Button className="mt-s3" variant="outlined" onClick={() => window.location.reload()}>
        Reload
      </Button>
    </main>
  );
}
