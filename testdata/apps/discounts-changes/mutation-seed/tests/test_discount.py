from discounts.discount import bulk_discount


def test_bulk_discount_on_a_large_order():
    assert bulk_discount(20005) == 2000


def test_no_bulk_discount_on_a_small_order():
    assert bulk_discount(500) == 0
