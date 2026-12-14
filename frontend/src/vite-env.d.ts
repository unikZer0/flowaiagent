/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** "true" runs the app on built-in sample data instead of the backend. */
  readonly VITE_USE_MOCKS?: string;
  /** A real Google Doc to open from sample results during a demo. */
  readonly VITE_DEMO_DOC_URL?: string;
  /** Must match GEMINI_MODEL on the backend. Defaults to gemini-2.5-flash. */
  readonly VITE_AI_MODEL?: string;
  /** Comma list of AI providers the backend accepts, e.g. "gemini,openai". Defaults to gemini. */
  readonly VITE_AI_PROVIDERS?: string;
}
