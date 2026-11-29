import "server-only";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { api } from "./api";

const COOKIE = "session";

export type User = {
  id: number;
  email: string;
  role: "manager" | "admin";
  organization_id: number | null;
  organization_name: string | null;
};

export async function sessionToken() {
  return (await cookies()).get(COOKIE)?.value;
}

export async function setSession(token: string) {
  (await cookies()).set(COOKIE, token, {
    httpOnly: true,
    sameSite: "lax",
    secure: process.env.NODE_ENV === "production",
    path: "/",
    maxAge: 60 * 60 * 24 * 14,
  });
}

export async function clearSession() {
  (await cookies()).delete(COOKIE);
}

export async function currentUser(): Promise<User | null> {
  const token = await sessionToken();
  if (!token) return null;
  const res = await api<User>("/me", { token });
  return res.ok ? res.data : null;
}

// The API enforces roles on every call; this only sends people to the right page.
export async function requireRole(role: User["role"]) {
  const token = await sessionToken();
  const user = await currentUser();
  if (!token || !user) redirect("/login");
  if (user.role !== role) redirect(user.role === "admin" ? "/admin" : "/manager");
  return { token, user };
}
