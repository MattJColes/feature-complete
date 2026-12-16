// Creates the shop's tables and seeds its catalogue. It drops what was
// there first, so running it again resets every cart and order.
//
//   node db/seed.mjs
import pg from "pg";

const schema = `
CREATE TABLE products (
  id          integer PRIMARY KEY,
  name        text NOT NULL,
  description text NOT NULL,
  price_cents integer NOT NULL CHECK (price_cents > 0)
);
CREATE TABLE carts (
  id         uuid PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE cart_items (
  cart_id    uuid NOT NULL REFERENCES carts (id) ON DELETE CASCADE,
  product_id integer NOT NULL REFERENCES products (id),
  quantity   integer NOT NULL CHECK (quantity > 0),
  added_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
  PRIMARY KEY (cart_id, product_id)
);
CREATE TABLE orders (
  id            serial PRIMARY KEY,
  charged_cents integer NOT NULL,
  placed_at     timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE order_items (
  id               serial PRIMARY KEY,
  order_id         integer NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
  product_id       integer NOT NULL,
  name             text NOT NULL,
  unit_price_cents integer NOT NULL,
  quantity         integer NOT NULL
);
`;

const products = [
  [1, "Canvas Tote Bag", "A sturdy cotton canvas tote with long handles.", 1800],
  [2, "Ceramic Mug", "A 350 ml stoneware mug, glazed inside and out.", 1250],
  [3, "Linen Apron", "A full-length apron in washed linen, with two pockets.", 3400],
  [4, "Bamboo Cutting Board", "A 40 cm board cut from one piece of bamboo.", 2600],
  [5, "Beeswax Wraps", "Three reusable food wraps in small, medium and large.", 950],
  [6, "Enamel Water Bottle", "A 750 ml bottle that keeps drinks cold for a day.", 2900],
];

const client = new pg.Client({ connectionString: process.env.DATABASE_URL });
await client.connect();
try {
  await client.query("BEGIN");
  await client.query("DROP TABLE IF EXISTS order_items, orders, cart_items, carts, products");
  await client.query(schema);
  for (const row of products) {
    await client.query(
      "INSERT INTO products (id, name, description, price_cents) VALUES ($1, $2, $3, $4)",
      row,
    );
  }
  await client.query("COMMIT");
  console.log(`seed: ${products.length} products, no carts or orders`);
} catch (err) {
  await client.query("ROLLBACK");
  throw err;
} finally {
  await client.end();
}
