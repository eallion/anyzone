import { createKumoToastManager } from "@cloudflare/kumo";

export const toastManager = createKumoToastManager();

export function notify(title, variant = "info", description) {
  toastManager.add({ title, variant, description });
}
