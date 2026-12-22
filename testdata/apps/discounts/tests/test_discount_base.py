from discounts.discount import bulk_discount


def test_a_free_order_has_no_discount():
    assert bulk_discount(0) == 0
