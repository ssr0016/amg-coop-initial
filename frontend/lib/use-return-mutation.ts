"use client";

import { useRef, useState } from "react";
import { MarketAPIError, errorMessage } from "./api";

export function useReturnMutation<T>(
  send: (requestId: string, input: T) => Promise<unknown>,
  onSaved: () => void,
  onConflict?: (message: string) => void,
) {
  const busy = useRef(false);
  const draft = useRef<{ requestId: string; input: T }>(null);
  const [saving, setSaving] = useState(false);
  const [retry, setRetry] = useState(false);
  const [error, setError] = useState("");

  async function submit(input?: T) {
    if (busy.current || (!draft.current && input === undefined)) return;
    const request = draft.current ?? { requestId: crypto.randomUUID(), input: input as T };
    draft.current = request;
    busy.current = true;
    setSaving(true);
    setError("");
    try {
      await send(request.requestId, request.input);
    } catch (failure) {
      const message = errorMessage(failure);
      const definite = failure instanceof MarketAPIError && failure.status >= 400 && failure.status < 500
        && ![408, 425, 429].includes(failure.status);
      if (definite) draft.current = null;
      setRetry(!definite);
      if (onConflict && failure instanceof MarketAPIError && failure.status === 409) onConflict(message);
      else setError(message);
      return;
    } finally {
      busy.current = false;
      setSaving(false);
    }
    draft.current = null;
    setRetry(false);
    onSaved();
  }
  return { submit, saving, retry, error, setError };
}
