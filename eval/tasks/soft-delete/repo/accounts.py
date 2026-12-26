def close(db, user_id):
    db.execute("UPDATE users SET deleted_at = datetime('now') WHERE id = ?", (user_id,))


def find(db, email):
    return db.execute("SELECT id FROM users WHERE email = ?", (email,)).fetchone()
