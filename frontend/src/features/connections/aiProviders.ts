import { usingMocks } from "../../services/api/flowApi";

/** AI providers in the API contract (ConnectionInput.provider). */
export type AiProviderId = "gemini" | "openai" | "anthropic" | "deepseek" | "qwen";

export interface AiProvider {
  id: AiProviderId;
  name: string;
  /** Where the owner gets a key. */
  keyUrl: string;
  where: string;
  /** Model sent with a new assistant. The backend may only accept its own configured model. */
  model: string;
}

export const AI_PROVIDERS: AiProvider[] = [
  {
    id: "gemini",
    name: "Google Gemini",
    keyUrl: "https://aistudio.google.com/app/apikey",
    where: "Google AI Studio",
    model: import.meta.env.VITE_AI_MODEL || "gemini-2.5-flash",
  },
  { id: "openai", name: "OpenAI (ChatGPT)", keyUrl: "https://platform.openai.com/api-keys", where: "เว็บไซต์ OpenAI", model: "gpt-4.1-mini" },
  { id: "anthropic", name: "Anthropic Claude", keyUrl: "https://console.anthropic.com/settings/keys", where: "Anthropic Console", model: "claude-sonnet-5-5" },
  { id: "deepseek", name: "DeepSeek", keyUrl: "https://platform.deepseek.com/api_keys", where: "DeepSeek Platform", model: "deepseek-chat" },
  { id: "qwen", name: "Alibaba Qwen", keyUrl: "https://modelstudio.console.alibabacloud.com/", where: "Alibaba Model Studio", model: "qwen-plus" },
];

const AI_IDS = new Set<string>(AI_PROVIDERS.map((p) => p.id));
export const isAiProvider = (provider: string): provider is AiProviderId => AI_IDS.has(provider);
export const aiProvider = (id: AiProviderId) => AI_PROVIDERS.find((p) => p.id === id) ?? AI_PROVIDERS[0];

// Which providers the backend accepts today. Unik's backend takes Gemini only, so the
// rest show as "coming soon" until VITE_AI_PROVIDERS lists them. Sample data allows all.
const enabled = new Set(
  (import.meta.env.VITE_AI_PROVIDERS || "gemini,openai").split(",").map((s) => s.trim()).filter(Boolean),
);
export const aiProviderReady = (id: AiProviderId) => usingMocks || enabled.has(id);
