import { uploadEvidenceAction } from "@/app/actions";
import { CLAIMS } from "@/lib/format";
import type { EvidenceFile } from "@/lib/types";
import { ActionForm, Submit } from "./action-form";
import { Field, Select } from "./ui";

const claimLabel = (key: string) =>
  key === "authorization" ? "Authority to advertise" : (CLAIMS.find((c) => c.key === key)?.label ?? key);

export function EvidenceList({ files }: { files: EvidenceFile[] }) {
  if (files.length === 0) return <p className="text-sm text-muted">No documents uploaded yet.</p>;
  return (
    <ul className="space-y-1 text-sm">
      {files.map((f) => (
        <li key={f.id}>
          <a href={`/evidence/${f.id}`} className="inline-flex min-h-11 items-center underline underline-offset-4">
            {f.file_name}
          </a>{" "}
          <span className="text-muted">
            · {claimLabel(f.claim)} · {Math.max(1, Math.round(f.size_bytes / 1024))} KB
          </span>
        </li>
      ))}
    </ul>
  );
}

// Upload for either a building authorization or one claim about a listing.
export function EvidenceUpload({ listingId, authorizationId }: { listingId?: number; authorizationId?: number }) {
  return (
    <ActionForm action={uploadEvidenceAction} className="space-y-3">
      {listingId ? (
        <>
          <input type="hidden" name="listing_id" value={listingId} />
          <Field label="What does this document show?">
            <Select name="claim" required defaultValue="">
              <option value="" disabled>
                Choose one
              </option>
              {CLAIMS.map((c) => (
                <option key={c.key} value={c.key}>
                  {c.label}
                </option>
              ))}
            </Select>
          </Field>
        </>
      ) : (
        <>
          <input type="hidden" name="authorization_id" value={authorizationId} />
          <input type="hidden" name="claim" value="authorization" />
        </>
      )}
      <Field label="Document" hint="PDF, JPEG or PNG, up to 10 MB. Kept private; only reviewers can open it.">
        <input
          type="file"
          name="file"
          required
          accept="application/pdf,image/jpeg,image/png"
          className="mt-2 block min-h-11 w-full text-sm file:mr-3 file:min-h-11 file:rounded-xl file:border file:border-line file:bg-surface file:px-4 file:text-sm"
        />
      </Field>
      <Submit tone="secondary">Upload document</Submit>
    </ActionForm>
  );
}
