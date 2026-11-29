"use client";

import { useActionState } from "react";
import { useFormStatus } from "react-dom";
import type { FormState } from "@/lib/types";
import { buttonClass, type ButtonTone } from "./ui";

type Action = (state: FormState, formData: FormData) => Promise<FormState>;

// A form bound to a server action, with its outcome announced to assistive
// technology. Works without client-side JavaScript.
export function ActionForm({
  action,
  children,
  className,
}: {
  action: Action;
  children: React.ReactNode;
  className?: string;
}) {
  const [state, formAction] = useActionState(action, {});
  return (
    <form action={formAction} className={className}>
      {children}
      <div aria-live="polite" className="empty:hidden">
        {state.error && (
          <div role="alert" className="mt-3 rounded-xl bg-bad-soft px-4 py-3 text-sm text-bad">
            <p className="font-semibold">{state.error}</p>
            {state.problems && state.problems.length > 0 && (
              <ul className="mt-1 list-disc pl-5">
                {state.problems.map((p) => (
                  <li key={p}>{p}</li>
                ))}
              </ul>
            )}
          </div>
        )}
        {state.ok && (
          <div className="mt-3 rounded-xl bg-good-soft px-4 py-3 text-sm text-good">
            <p className="font-semibold">{state.ok}</p>
            {state.link && (
              <p className="mt-2 break-all rounded-lg bg-surface px-3 py-2 font-mono text-xs text-ink select-all">
                {state.link}
              </p>
            )}
          </div>
        )}
      </div>
    </form>
  );
}

// A submit button that carries its own name/value, so one form can offer
// several outcomes (for example "passed" and "failed").
export function Submit({
  children,
  tone = "primary",
  name,
  value,
}: {
  children: React.ReactNode;
  tone?: ButtonTone;
  name?: string;
  value?: string;
}) {
  const { pending } = useFormStatus();
  return (
    <button type="submit" name={name} value={value} disabled={pending} className={buttonClass(tone)}>
      {children}
    </button>
  );
}
