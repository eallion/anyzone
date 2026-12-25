import React from "react";
import { createRoot } from "react-dom/client";
import { Toasty, TooltipProvider } from "@cloudflare/kumo";
import "@cloudflare/kumo/styles";
import "./styles.css";
import App from "./App.jsx";
import { toastManager } from "./toast.js";

function installClipboardFallback() {
  const fallback = async (text) => {
    const value = String(text ?? "");
    if (window.runtime && typeof window.runtime.ClipboardSetText === "function") {
      const ok = await window.runtime.ClipboardSetText(value);
      if (ok !== false) return;
    }
    const ta = document.createElement("textarea");
    ta.value = value;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    const copied = document.execCommand("copy");
    ta.remove();
    if (!copied) throw new Error("复制失败");
  };

  if (!navigator.clipboard || typeof navigator.clipboard.writeText !== "function") {
    try {
      Object.defineProperty(navigator, "clipboard", { value: { writeText: fallback }, configurable: true });
    } catch (e) {
      // ignore
    }
    return;
  }
  const original = navigator.clipboard.writeText.bind(navigator.clipboard);
  try {
    navigator.clipboard.writeText = async (text) => {
      try {
        await original(text);
      } catch (e) {
        await fallback(text);
      }
    };
  } catch (e) {
    // ignore
  }
}

installClipboardFallback();

function installToastHoverDismiss() {
  document.addEventListener("pointerover", (e) => {
    if (e.pointerType === "touch") return;
    const target = e.target instanceof Element ? e.target : null;
    const surface = target?.closest('[data-kumo-part="surface"]');
    if (!surface || surface.dataset.hoverDismissed === "true") return;
    surface.dataset.hoverDismissed = "true";
    const close = surface.querySelector('[data-kumo-part="close"]');
    if (close instanceof HTMLElement) close.click();
  });
}

installToastHoverDismiss();

createRoot(document.getElementById("root")).render(
  <React.StrictMode>
    <Toasty toastManager={toastManager}>
      <TooltipProvider>
        <App />
      </TooltipProvider>
    </Toasty>
  </React.StrictMode>
);
