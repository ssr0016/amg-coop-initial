"use client";

import { useState, type FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import { paymentEvidenceTypes, readPaymentEvidencePhoto } from "../lib/return-photo";
import type { ReturnDetail } from "../lib/returns";
import { useReturnMutation } from "../lib/use-return-mutation";

type EvidenceProps = {
  detail: ReturnDetail;
  disabled: boolean;
  reload: (message: string) => void;
};

export function ReturnPaymentEvidence({ detail, disabled, reload }: EvidenceProps) {
  const path = `/api/admin/returns/${encodeURIComponent(detail.id)}/payment-evidence`;
  return <section className="callout stack" aria-label="Refund payment evidence">
    <h3>Refund payment evidence</h3>
    {detail.hasPaymentEvidence && <p><a className="text-link" href={`${path}/original`}
      target="_blank" rel="noreferrer">View private original</a></p>}
    {detail.hasSharedPaymentEvidence && <p><a className="text-link" href={`${path}/shared`}
      target="_blank" rel="noreferrer">View shared redacted copy</a></p>}
    <PaymentEvidenceUpload detail={detail} disabled={disabled} reload={reload} />
    {detail.hasPaymentEvidence && <PaymentEvidenceUpload detail={detail} disabled={disabled} reload={reload} shared />}
  </section>;
}

function PaymentEvidenceUpload({ detail, disabled, reload, shared = false }: EvidenceProps & { shared?: boolean }) {
  const [reading, setReading] = useState(false);
  const label = shared ? "Share redacted copy" : detail.hasPaymentEvidence ? "Replace private original" : "Attach private original";
  const { submit, saving, retry, error, setError } = useReturnMutation<string>(
    (requestId, photo) => api.returnAction(detail.id, detail.version, requestId, shared
      ? { path: "payment-evidence/shared", body: { photo, redactionConfirmed: true } }
      : { path: "payment-evidence/original", body: { photo } }),
    () => reload(shared ? "Redacted payment proof shared with the member." : "Private payment proof saved."),
  );

  async function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (retry) { await submit(); return; }
    const data = new FormData(event.currentTarget);
    if (shared && data.get("redactionConfirmed") !== "on") {
      setError("Confirm that you reviewed the redacted copy.");
      return;
    }
    setReading(true);
    try {
      const photo = await readPaymentEvidencePhoto(data.get("photo"));
      if (!photo) { setError("Choose a payment proof image."); return; }
      await submit(photo);
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setReading(false);
    }
  }

  return <form className="stack" aria-label={label} onSubmit={send}>
    {shared && <p>Remove sensitive details from a separate copy before uploading it. The member can view this copy after you share it.</p>}
    {!shared && detail.hasSharedPaymentEvidence && <p>Replacing the original removes the copy currently shared with the member.</p>}
    <fieldset className="stack" disabled={disabled || reading || saving || retry}>
      <label className="field">{shared ? "Redacted copy" : "Private original"} (JPEG or PNG, up to 5 MB)
        <input name="photo" type="file" accept={paymentEvidenceTypes.join(",")} required />
      </label>
      {shared && <label className="payment-evidence-confirmation">
        <input name="redactionConfirmed" type="checkbox" required /> I reviewed this copy and removed sensitive payment details.
      </label>}
    </fieldset>
    {error && <p className="callout" role="alert">{error}</p>}
    <div><button className="button secondary" disabled={disabled || reading || saving}>
      {reading || saving ? "Saving…" : retry ? "Retry upload" : label}
    </button></div>
  </form>;
}
