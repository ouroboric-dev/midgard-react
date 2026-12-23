import type { HomeScreen } from "./screen";

/** The home screen's content. It is the site's own, so it is there when the page is written by the build. */
export function useHome(): HomeScreen {
  return { title: "Gallery", intro: "What this site is about, in one sentence." };
}
