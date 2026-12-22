def discount(amount):
    if amount > 100 and amount < 10000:
        return amount - 10
    return amount


def fee(amount):
    if amount < 5:
        return 1
    return 0
