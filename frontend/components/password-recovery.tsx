"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import { PendingLabel } from "./shared";

export function PasswordRecovery({ reset }: { reset: boolean }) {
  const readLink = useRef(false);
  const [token, setToken] = useState<string>();
  const [pending, setPending] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    if (!reset || readLink.current) return;
    readLink.current = true;
    setToken(new URLSearchParams(window.location.hash.slice(1)).get("token") ?? "");
    // Keep the reset token in memory and remove it from the browser URL.
    window.history.replaceState(window.history.state, "", window.location.pathname);
  }, [reset]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const data = new FormData(event.currentTarget);
    setError("");
    const password = String(data.get("password") ?? "");
    if (reset && password !== data.get("confirmPassword")) {
      setError("Passwords do not match.");
      return;
    }
    setPending(true);
    try {
      if (reset) {
        await api.resetPassword(token ?? "", password);
        setToken("");
        setNotice("Your password has been reset. Sign in with your new password.");
      } else {
        const result = await api.requestPasswordReset(String(data.get("email") ?? ""));
        setNotice(result.message);
      }
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setPending(false);
    }
  }

  return <section className="wrap account-wrap">
    <div className="account-panel">
      <h1>{reset ? "Reset password" : "Forgot password"}</h1>
      {notice ? <p className="callout mt-6" role="status">{notice}</p> : reset && token === "" ?
        <p className="callout mt-6" role="alert">The reset link is invalid. <Link href="/forgot-password" className="text-link">Request a new link</Link>.</p> :
        <form className="stack mt-6" onSubmit={submit}>
          {reset ? <>
            <label>New password<input name="password" type="password" minLength={8} maxLength={72} required autoComplete="new-password" /></label>
            <label>Confirm password<input name="confirmPassword" type="password" minLength={8} maxLength={72} required autoComplete="new-password" /></label>
          </> : <label>Email<input name="email" type="email" required maxLength={150} autoComplete="email" /></label>}
          {error && <p className="callout error-text" role="alert">{error}</p>}
          <button className="button" disabled={pending || (reset && !token)}>{pending ? <PendingLabel>Processing...</PendingLabel> : reset ? "Reset password" : "Send reset link"}</button>
        </form>}
      <p className="muted text-sm mt-4"><Link className="text-link" href="/login">Back to sign in</Link></p>
    </div>
  </section>;
}
