"use client";

import Image from "next/image";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { Eye, EyeOff } from "lucide-react";
import { api, errorMessage } from "../lib/api";
import { PendingLabel } from "./shared";

export function Account({ registerMode, ready }: { registerMode: boolean; ready: boolean }) {
  const router = useRouter();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [registered, setRegistered] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const values = new FormData(event.currentTarget);
    const read = (name: string) => String(values.get(name) ?? "");
    if (!ready || pending) return;
    setPending(true);
    setError("");
    try {
      if (registerMode) {
        const result = await api.register({
          name: read("name"), email: read("email"), password: read("password"),
          memberId: read("memberId"), contact: read("contact"),
        });
        setRegistered(result.message);
      } else {
        const user = await api.login(read("email"), read("password"));
        router.push(user.role === "admin" ? "/admin" : "/");
      }
    } catch (error) {
      setError(errorMessage(error));
    } finally {
      setPending(false);
    }
  }

  return <section className="wrap account-wrap">
    <div className="account-photo"><Image src="/images/hero-essentials.webp" alt="" fill sizes="(min-width: 800px) 40vw, 1px" /></div>
    <div className="account-panel">
      <h1>{registerMode ? "Register" : "Sign in"}</h1>
      <p className="muted">{registerMode ? "Use your cooperative member details to request access." : "Sign in with your co-op account to shop and view your orders."}</p>
      {registered ? <div className="stack mt-6"><p className="callout" role="status">{registered}</p><Link className="button" href="/login">Sign in</Link></div> :
        <form onSubmit={submit} className="stack mt-6">
          {registerMode && <label>Name<input name="name" required maxLength={100} autoComplete="name" /></label>}
          <label>Email<input name="email" type="email" required maxLength={150} autoComplete="email" /></label>
          <div className="password-field">
            <label htmlFor="account-password">Password</label>
            <div className="password-input">
              <input
                id="account-password"
                name="password"
                type={showPassword ? "text" : "password"}
                required
                minLength={registerMode ? 8 : undefined}
                maxLength={72}
                autoComplete={registerMode ? "new-password" : "current-password"}
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
              />
              <button
                type="button"
                aria-label={showPassword ? "Hide password" : "Show password"}
                onClick={() => setShowPassword((visible) => !visible)}
              >
                {showPassword ? <EyeOff size={18} aria-hidden /> : <Eye size={18} aria-hidden />}
              </button>
            </div>
          </div>
          {registerMode && <>
            <label>Member ID<input name="memberId" required maxLength={40} /></label>
            <label>Contact number<input name="contact" type="tel" required maxLength={20} autoComplete="tel" /></label>
          </>}
          {error && <p className="callout error-text" role="alert">{error}</p>}
          <button className="button" disabled={!ready || Boolean(pending)}>
            {pending ? <PendingLabel>Processing...</PendingLabel> : registerMode ? "Create account" : "Sign in"}
          </button>
          {!registerMode && <Link className="text-link" href="/forgot-password">Forgot password?</Link>}
          <p className="muted text-sm">{registerMode ? "Already registered? " : "New to the market? "}<Link className="text-link" href={registerMode ? "/login" : "/register"}>{registerMode ? "Sign in" : "Register"}</Link></p>
        </form>}
    </div>
  </section>;
}
