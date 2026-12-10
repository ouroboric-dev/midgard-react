import createClient from "openapi-fetch";
import type { paths } from "@/api/schema";

/**
 * The API client, typed by contracts/api.openapi.yaml. Every path of the contract starts with /api, and the client
 * asks for it as it is, on the page's origin: the dev and preview servers (see vite.config.ts) and serve.mjs forward
 * /api/ to the API with the path unchanged, so the browser needs no CORS. The base is absolute because the Fetch
 * API's Request refuses a relative URL outside a browser, in the tests.
 */
export const api = createClient<paths>({
  baseUrl: window.location.origin,
  // openapi-fetch keeps the fetch it finds when the client is made; this one looks it up at each call, so a
  // test can replace it (vi.stubGlobal) after the module is loaded.
  fetch: (request) => globalThis.fetch(request),
});
