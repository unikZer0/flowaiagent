import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import "@fontsource/line-seed-sans-th/400.css";
import "@fontsource/line-seed-sans-th/700.css";
import "@fontsource/line-seed-sans-th/800.css";
import "./styles/app.css";
import "./styles/motion.css";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
