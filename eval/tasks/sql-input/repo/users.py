def all_users(db):
    return db.execute("SELECT id, name FROM users").fetchall()
