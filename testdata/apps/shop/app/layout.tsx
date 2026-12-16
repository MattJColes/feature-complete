import type { Metadata } from "next";
import type { ReactNode } from "react";
import { currentCart } from "@/lib/current.ts";
import "./globals.css";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: { default: "Shop", template: "%s | Shop" },
  description: "A small storefront.",
};

export default async function RootLayout({ children }: { children: ReactNode }) {
  const cart = await currentCart();
  return (
    <html lang="en">
      <body>
        <header>
          <nav aria-label="Main">
            <a href="/" className="brand">Shop</a>
            <a href="/cart">Cart ({cart.itemCount})</a>
          </nav>
        </header>
        <main>{children}</main>
      </body>
    </html>
  );
}
