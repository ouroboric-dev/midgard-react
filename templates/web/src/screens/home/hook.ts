import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { HomeScreen } from "./screen";

/** What /api/healthz says, as a short sentence. */
async function readHealth(): Promise<string> {
  const { data, error, response } = await api.GET("/api/healthz");
  if (data) return data.status;
  // 503 is an answer: the server is up and its database is not.
  if (error && response.status === 503) return error.status;
  throw new Error(`unexpected answer ${response.status}`);
}

/** The home screen, from the API's health. */
export function useHome(): HomeScreen {
  const health = useQuery({ queryKey: ["health"], queryFn: readHealth, refetchInterval: 30_000 });
  const retry = () => void health.refetch();
  if (health.isPending) return { state: "loading", retry };
  if (health.isError) return { state: "unreachable", retry };
  return { state: "ready", api: health.data, retry };
}
