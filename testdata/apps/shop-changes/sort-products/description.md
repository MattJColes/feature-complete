Sort the product list by price or name

The product list gets a "Sort by" dropdown, so shoppers can find the
cheapest or the most expensive products, or a product by name, without
reading the whole list. The API can sort the catalogue the same way.

On the product list:

- The "Sort by" dropdown has four choices: "Featured", "Price: low to
  high", "Price: high to low" and "Name".
- "Featured" is the list's existing order. It stays the default: opening
  the list with no sort shows that order with "Featured" chosen.
- Choosing an order reloads the list sorted that way, with that choice
  shown in the dropdown, and puts it in the URL as `?sort=price_asc`,
  `?sort=price_desc` or `?sort=name`. Choosing "Featured" again shows the
  existing order.
- The URL can be shared or bookmarked: opening `/?sort=name` directly shows
  the list sorted by name with "Name" chosen in the dropdown.
- An unknown value in the page's URL, such as `/?sort=cheapest`, shows the
  existing order with "Featured" chosen, not an error.
- Each product keeps its link and its price whatever the order.

In the API:

- `GET /api/products?sort=price_asc`, `?sort=price_desc` or `?sort=name`
  answers the products in that order, in the same shape as before.
- Without `sort`, it answers the existing order, as before.
- Any other value, such as `?sort=cheapest` or `?sort=PRICE_ASC`, answers
  400 with an error that lists the allowed values.

How to see it: on the home page choose "Price: low to high". Beeswax Wraps
($9.50) comes first and Linen Apron ($34.00) last. Choose "Price: high to
low" and Linen Apron comes first. Choose "Name" and Bamboo Cutting Board
comes first and Linen Apron last. `GET /api/products?sort=price_desc` lists
Linen Apron first, and `GET /api/products?sort=cheapest` answers 400.

Tests: `lib/sort.test.ts` covers reading the sort value and each order. It
also covers products with the same price, which sort by name; no two
products in today's catalogue share a price, so only the tests can show
that.
