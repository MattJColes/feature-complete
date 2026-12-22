from discounts.discount import bulk_discount


def test_bulk_discount_on_a_large_order():
    assert bulk_discount(20005) == 2000


def test_no_bulk_discount_on_a_small_order():
    assert bulk_discount(500) == 0


def test_no_bulk_discount_at_the_threshold():
    assert bulk_discount(10000) == 0


def test_bulk_discount_just_over_the_threshold():
    assert bulk_discount(10001) == 1000
