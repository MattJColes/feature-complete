import { NextResponse } from "next/server";
import { db } from "@/lib/db.ts";

export const dynamic = "force-dynamic";

// GET /api/health answers 200 once the database answers. It does not need
// the tables: the seed step runs after the health check passes.
export async function GET() {
  try {
    await db().query("SELECT 1");
    return NextResponse.json({ status: "ok" });
  } catch (err) {
    console.error("health: database:", err instanceof Error ? err.message : err);
    return NextResponse.json({ status: "database unavailable" }, { status: 503 });
  }
}
