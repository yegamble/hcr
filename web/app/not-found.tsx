import Link from "next/link";
import { Card, buttonClass } from "@/components/ui";

export default function NotFound() {
  return (
    <Card className="mx-auto max-w-xl text-center">
      <h1 className="text-2xl font-semibold">This page is not available</h1>
      <p className="mt-3 text-muted">
        If you were looking for an apartment, it may have been rented, reserved or withdrawn, or its availability may
        not have been reconfirmed in time.
      </p>
      <Link href="/" className={`${buttonClass()} mt-6`}>
        See available apartments
      </Link>
    </Card>
  );
}
