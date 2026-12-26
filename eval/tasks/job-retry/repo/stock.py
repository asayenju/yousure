def reserve(db, sku, qty):
    db.execute("UPDATE stock SET free = free - ? WHERE sku = ?", (qty, sku))
    db.commit()
