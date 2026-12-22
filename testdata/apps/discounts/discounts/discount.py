"""Discounts on an order, in cents."""


def bulk_discount(cents):
    """Return the discount on an order: a twentieth of it."""
    return cents // 20
