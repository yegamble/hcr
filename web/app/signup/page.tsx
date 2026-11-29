import type { Metadata } from "next";
import Link from "next/link";
import { signupAction } from "@/app/actions";
import { ActionForm, Submit } from "@/components/action-form";
import { Card, Field, Input, Select } from "@/components/ui";

export const metadata: Metadata = { title: "List an apartment" };

export default function SignupPage() {
  return (
    <Card className="mx-auto max-w-md sm:p-8">
      <h1 className="text-2xl font-semibold tracking-tight">List vacant apartments</h1>
      <p className="mt-2 text-muted">
        For owners, managing agents and authorized brokers only. Before anything is published we review your authority
        to advertise each building and your documents for each apartment.
      </p>
      <ActionForm action={signupAction} className="mt-6 space-y-4">
        <Field label="Company or owner name">
          <Input name="organization_name" required maxLength={200} autoComplete="organization" />
        </Field>
        <Field label="You are">
          <Select name="organization_kind" required defaultValue="manager">
            <option value="owner">The owner</option>
            <option value="manager">The managing agent</option>
            <option value="broker">A broker authorized by the owner</option>
          </Select>
        </Field>
        <Field label="Work email">
          <Input name="email" type="email" required autoComplete="email" />
        </Field>
        <Field label="Password" hint="At least 10 characters.">
          <Input name="password" type="password" required minLength={10} maxLength={72} autoComplete="new-password" />
        </Field>
        <Submit>Create account</Submit>
      </ActionForm>
      <p className="mt-6 text-sm text-muted">
        Already registered?{" "}
        <Link href="/login" className="underline underline-offset-4">
          Sign in
        </Link>
      </p>
    </Card>
  );
}
