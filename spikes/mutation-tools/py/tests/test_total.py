from shop.total import discount, fee


def test_discount():
    assert discount(200) == 190
    assert discount(50) == 50


def test_fee():
    assert fee(1) == 1
    assert fee(10) == 0
