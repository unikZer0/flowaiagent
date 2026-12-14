import { usingMocks } from "./api/flowApi";

function httpsUrl(value?: string | null): string | undefined {
  if (!value) return undefined;
  try {
    const url = new URL(value);
    return url.protocol === "https:" ? url.href : undefined;
  } catch {
    return undefined;
  }
}

// Sample data only has placeholder links. Set VITE_DEMO_DOC_URL to a real Google Doc
// so the "open document" buttons work during a demo; otherwise they stay hidden.
const demoDocUrl = httpsUrl(import.meta.env.VITE_DEMO_DOC_URL);

/** A link that is safe to open, or undefined when there is nothing real to show. */
export function documentLink(...candidates: (string | null | undefined)[]): string | undefined {
  if (usingMocks) return demoDocUrl;
  for (const candidate of candidates) {
    const url = httpsUrl(candidate);
    if (url) return url;
  }
  return undefined;
}
