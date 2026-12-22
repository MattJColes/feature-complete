"""Discounts on an order, in cents."""


def bulk_discount(cents):
    """Return the discount on an order over 10000 cents: a tenth of it."""
    if cents > 10000:
        return cents // 10
    return 0
