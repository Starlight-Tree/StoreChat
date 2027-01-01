import { NextResponse } from "next/server";
import { SESSION_COOKIES } from "@/lib/session";

export async function POST() {
  const done = new NextResponse(null, { status: 204 });
  for (const name of SESSION_COOKIES) done.cookies.delete(name);
  return done;
}
