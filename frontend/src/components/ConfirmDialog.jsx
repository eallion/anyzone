import React, { useState } from "react";
import { LayerDialog } from "@cloudflare/kumo";

export default function ConfirmDialog({ state, onClose }) {
  const [busy, setBusy] = useState(false);
  const open = !!state;

  async function handleConfirm() {
    if (!state) return;
    setBusy(true);
    try {
      await state.onConfirm?.();
    } finally {
      setBusy(false);
      onClose();
    }
  }

  return (
    <LayerDialog.Alert
      open={open}
      onOpenChange={(next) => {
        if (!next && !busy) onClose();
      }}
      dismissDisabled={busy}
    >
      <LayerDialog.Content size="sm">
        <LayerDialog.Title>
          <span className="dialog-title">{state?.title || "确认操作"}</span>
        </LayerDialog.Title>
        <LayerDialog.Body>
          <p className="whitespace-pre-line text-sm leading-relaxed text-kumo-default">{state?.message || ""}</p>
        </LayerDialog.Body>
        <LayerDialog.Actions dismissLabel="取消">
          <LayerDialog.Action variant={state?.variant || "destructive"} loading={busy} onClick={handleConfirm}>
            {state?.okLabel || "确认"}
          </LayerDialog.Action>
        </LayerDialog.Actions>
      </LayerDialog.Content>
    </LayerDialog.Alert>
  );
}
