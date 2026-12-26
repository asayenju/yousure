from stock import reserve


def fulfil(db, warehouse, order):
    reserve(db, order["sku"], order["qty"])
    warehouse.send(order)
