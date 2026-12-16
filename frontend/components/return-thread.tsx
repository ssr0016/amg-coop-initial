"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import { returnPhotoTypes } from "../lib/models";
import { readReturnPhoto } from "../lib/return-photo";
import type { ReturnMessageInput, ReturnMessageKind, ReturnMessages } from "../lib/returns";
import { useReturnMutation } from "../lib/use-return-mutation";

const instructionLabels = {
  pickup: "Pickup instructions",
  drop_off: "Drop-off instructions",
};

export function ReturnThread({ id, staff = false }: { id: string; staff?: boolean }) {
  const path = staff ? `admin/returns/${encodeURIComponent(id)}/messages` : `orders/${encodeURIComponent(id)}/return/messages`;
  const messageKindId = `return-message-kind-${id}`;
  const form = useRef<HTMLFormElement>(null);
  const [open, setOpen] = useState(false);
  const [page, setPage] = useState<ReturnMessages>();
  const [before, setBefore] = useState<string>();
  const [revision, setRevision] = useState(0);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");
  const [readingPhoto, setReadingPhoto] = useState(false);
  const { submit, saving, retry, error, setError } = useReturnMutation<ReturnMessageInput>(
    (requestId, input) => api.postReturnMessage(path, { ...input, requestId }),
    () => { form.current?.reset(); reload(); },
  );

  function reload() {
    setBefore(undefined);
    setRevision((current) => current + 1);
  }

  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    setLoadError("");
    setLoading(true);
    api.returnMessages(path, controller.signal, before).then((result) => {
      if (controller.signal.aborted) return;
      setPage((current) => before && current
        ? { ...result, messages: [...current.messages, ...result.messages] }
        : result);
    }).catch((failure) => {
      if (!controller.signal.aborted) setLoadError(errorMessage(failure));
    }).finally(() => {
      if (!controller.signal.aborted) setLoading(false);
    });
    return () => controller.abort();
  }, [path, open, before, revision]);

  async function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (retry) { await submit(); return; }
    const data = new FormData(event.currentTarget);
    const body = String(data.get("body") ?? "").trim();
    const kind = String(data.get("kind") ?? "message") as ReturnMessageKind;
    setReadingPhoto(true);
    try {
      const photo = await readReturnPhoto(data.get("photo"));
      if (!body && (kind !== "message" || !photo)) {
        setError(kind === "message" ? "Enter a message or attach a photo." : "Enter the return instructions.");
        return;
      }
      await submit({ body, kind, photo });
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setReadingPhoto(false);
    }
  }

  return <details onToggle={(event) => {
    if (event.currentTarget.open) setBefore(undefined);
    setOpen(event.currentTarget.open);
  }}>
    <summary>Case messages</summary>
    <section className="stack mt-6" aria-label="Case messages">
      <div><button className="button secondary" type="button" onClick={reload} disabled={loading}>Refresh messages</button></div>
      {loading && <p role="status">Loading messages…</p>}
      {loadError && <p role="alert">{loadError}</p>}
      {page?.nextBefore && <div><button className="button secondary" type="button" disabled={loading || Boolean(loadError)}
        onClick={() => setBefore(page.nextBefore ?? undefined)}>Load earlier messages</button></div>}
      {page?.messages.length === 0 && <p>No messages yet.</p>}
      {page && page.messages.length > 0 && <ol className="stack">
        {[...page.messages].reverse().map((message) => <li key={message.id} className="panel stack">
          <p className="muted text-sm wrap-anywhere">
            <strong>{message.sender}</strong> · {message.senderRole === "staff" ? "Staff" : "Member"} · {" "}
            <time dateTime={message.sentAt}>{new Date(message.sentAt).toLocaleString()}</time>
          </p>
          {message.kind !== "message" && <p><strong>{instructionLabels[message.kind]}</strong></p>}
          {message.body && <p className="whitespace-pre-wrap wrap-anywhere">{message.body}</p>}
          {message.hasPhoto && <p><a className="text-link" href={`/api/${path}/${encodeURIComponent(message.id)}/photo`}
            target="_blank" rel="noreferrer">View photo<span className="sr-only"> from {message.sender}</span></a></p>}
        </li>)}
      </ol>}
      <form ref={form} onSubmit={send} className="stack">
        <fieldset className="stack" disabled={saving || readingPhoto || retry}>
          {staff && <div className="field">
            <label htmlFor={messageKindId}>Message type</label>
            <select id={messageKindId} name="kind">
              <option value="message">Message</option>
              <option value="pickup">Pickup instructions</option>
              <option value="drop_off">Drop-off instructions</option>
            </select>
          </div>}
          <label className="field">Message<textarea name="body" rows={3} maxLength={1000} /></label>
          <label className="field">Photo (optional, up to 512 KB)<input name="photo" type="file" accept={returnPhotoTypes.join(",")} /></label>
        </fieldset>
        {error && <p className="callout" role="alert">{error}</p>}
        <div><button className="button" disabled={saving || readingPhoto}>{saving ? "Sending…" : retry ? "Retry message" : "Send message"}</button></div>
      </form>
    </section>
  </details>;
}
