"use client";

// A select that submits its form when changed. Without JavaScript it still
// works through the form's own submit button.
export function AutoSubmitSelect(props: React.SelectHTMLAttributes<HTMLSelectElement>) {
  return <select {...props} onChange={(e) => e.currentTarget.form?.requestSubmit()} />;
}
