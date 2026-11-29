import type { Metadata } from "next";
import Link from "next/link";
import { loginAction } from "@/app/actions";
import { ActionForm, Submit } from "@/components/action-form";
import { Card, Field, Input } from "@/components/ui";

export const metadata: Metadata = { title: "Sign in" };

export default function LoginPage() {
  return (
    <Card className="mx-auto max-w-md sm:p-8">
      <h1 className="text-2xl font-semibold tracking-tight">Sign in</h1>
      <p className="mt-2 text-muted">For owners, managers, brokers and reviewers. Renters do not need an account.</p>
      <ActionForm action={loginAction} className="mt-6 space-y-4">
        <Field label="Email">
          <Input name="email" type="email" required autoComplete="email" />
        </Field>
        <Field label="Password">
          <Input name="password" type="password" required autoComplete="current-password" />
        </Field>
        <Submit>Sign in</Submit>
      </ActionForm>
      <p className="mt-6 text-sm text-muted">
        New here?{" "}
        <Link href="/signup" className="underline underline-offset-4">
          Create an account to list apartments
        </Link>
      </p>
    </Card>
  );
}
