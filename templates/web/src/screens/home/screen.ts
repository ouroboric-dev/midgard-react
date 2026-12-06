/** The home screen: what it shows and can do, in UI terms. */
export type HomeScreen =
  | { state: "loading"; retry: () => void }
  | { state: "unreachable"; retry: () => void }
  | { state: "ready"; api: string; retry: () => void };
