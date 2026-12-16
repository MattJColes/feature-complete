Sort the product list by price or name

The product list gets a "Sort by" dropdown with four choices: Featured (the
existing order), "Price: low to high", "Price: high to low" and "Name".
Choosing one reloads the list in that order and puts the choice in the URL
as `?sort=price_asc`, `?sort=price_desc` or `?sort=name`, so a sorted list
can be shared or bookmarked. Opening `/?sort=name` directly shows the list
sorted by name with "Name" chosen in the dropdown. An unknown value in the
page's URL shows the existing order. Products with the same price are
ordered by name.

The API sorts the same way: `GET /api/products?sort=price_asc`,
`?sort=price_desc` or `?sort=name`. Without `sort` it keeps the existing
order. Any other value answers 400 with an error that lists the allowed
values.

How to see it: on the home page choose "Price: low to high". Beeswax Wraps
($9.50) comes first and Linen Apron ($34.00) last. Choose "Name" and
Bamboo Cutting Board comes first. `GET /api/products?sort=price_desc` lists
Linen Apron first, and `GET /api/products?sort=cheapest` answers 400.

Tests: `lib/sort.test.ts` covers reading the sort value and each order.
