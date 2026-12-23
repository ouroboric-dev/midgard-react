/**
 * The addresses of the app, one for each route. The build writes an HTML file for each, with its title and
 * description, so a search engine and a link preview read the page without scripts. The build fails when this list
 * and the router's routes differ. An address takes no parameter.
 */
export const pages = [
  { path: "/", title: "Gallery", description: "What this site is about, in one sentence." },
  { path: "/styleguide", title: "Styleguide" },
] as const;
