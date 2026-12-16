import pg from "pg";

// One pool per server process. Next.js can load this module more than once,
// so the pool lives on globalThis.
const holder = globalThis as typeof globalThis & { shopPool?: pg.Pool };

export function db(): pg.Pool {
  holder.shopPool ??= new pg.Pool({ connectionString: process.env.DATABASE_URL, max: 5 });
  return holder.shopPool;
}
