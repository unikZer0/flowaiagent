// The LINE bot answers "connect" with a link to "/#line-connect=<challenge>". The owner may not be
// signed in yet (LINE opens links in its own browser), so the challenge is kept until sign-in is done.
const KEY = "flow.lineChallenge";
const OWNER_KEY = "flow.lineOwner";
const TTL_MS = 10 * 60 * 1000;

function takeFromHash(): boolean {
  const match = /^#line-connect=([A-Za-z0-9_-]{8,128})$/.exec(window.location.hash);
  if (!match) return false;
  sessionStorage.setItem(KEY, JSON.stringify({ challenge: match[1], at: Date.now() }));
  window.history.replaceState(null, "", window.location.pathname + window.location.search);
  return true;
}

/**
 * Moves a challenge from the URL into session storage. Call once before the app renders.
 * A link opened in a tab that already runs the app only changes the hash, so reload into "/".
 */
export function captureLineChallenge() {
  takeFromHash();
  window.addEventListener("hashchange", () => {
    if (takeFromHash()) window.location.replace("/");
  });
}

export function pendingLineChallenge(): string | null {
  try {
    const saved = JSON.parse(sessionStorage.getItem(KEY) ?? "null") as { challenge: string; at: number } | null;
    if (saved && Date.now() - saved.at < TTL_MS) return saved.challenge;
  } catch {
    /* fall through */
  }
  sessionStorage.removeItem(KEY);
  return null;
}

export function clearLineChallenge() {
  sessionStorage.removeItem(KEY);
}

/** The backend can't report the owner's link yet, so remember it per LINE connection in this browser. */
export function rememberOwnerLinked(lineConnectionId: string) {
  localStorage.setItem(OWNER_KEY, lineConnectionId);
}

export function ownerLinkedHere(lineConnectionId: string | undefined) {
  return Boolean(lineConnectionId) && localStorage.getItem(OWNER_KEY) === lineConnectionId;
}
