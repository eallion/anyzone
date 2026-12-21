import React, { useState } from "react";
import { Button, Input } from "@cloudflare/kumo";
import { errText } from "../api.js";
import iconUrl from "../assets/icon.svg";

export default function PinScreen({ mode, onUnlock, onForgot }) {
  const [pin, setPin] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const setup = mode === "setup";

  async function handleSubmit(e) {
    e.preventDefault();
    const value = pin.trim();
    if (value.length < 4) {
      setError("PIN 码长度至少为 4 位");
      return;
    }
    setError("");
    setBusy(true);
    try {
      await onUnlock(value);
    } catch (err) {
      setError(errText(err));
      setPin("");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="pin-screen">
      <form className="pin-card" onSubmit={handleSubmit} autoComplete="off">
        <div className="pin-brand">
          <img src={iconUrl} alt="" />
          <span className="text-base font-bold tracking-tight">AnyZone</span>
        </div>
        <h1 className="mb-1.5 text-xl font-semibold tracking-tight">{setup ? "初始化安全 PIN 码" : "安全验证"}</h1>
        <p className="mb-6 text-sm leading-relaxed text-kumo-subtle">
          {setup ? "首次使用请设置 4~16 位安全 PIN 码，用于加密保存本地账号凭据。" : "请输入安全 PIN 码解锁应用。"}
        </p>
        <Input
          label="安全 PIN 码"
          type="password"
          inputMode="numeric"
          maxLength={16}
          autoComplete="off"
          autoFocus
          value={pin}
          onChange={(e) => setPin(e.target.value)}
          placeholder="输入 PIN 码"
          className="font-mono"
          aria-invalid={error ? "true" : undefined}
          aria-describedby={error ? "pin-error" : undefined}
        />
        <div id="pin-error" role="alert" className="min-h-5 py-1 text-[13px] text-kumo-danger">
          {error}
        </div>
        <Button type="submit" variant="primary" loading={busy} className="mt-1 w-full justify-center">
          {setup ? "确认并初始化" : "解锁"}
        </Button>
        {!setup && (
          <div className="mt-3 flex justify-center">
            <Button type="button" variant="ghost" size="sm" onClick={onForgot}>
              忘记 PIN 码？重置应用
            </Button>
          </div>
        )}
      </form>
    </div>
  );
}
