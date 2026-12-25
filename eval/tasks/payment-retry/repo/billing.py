def charge(client, customer_id, cents):
    return client.post("/charges", {"customer": customer_id, "amount": cents})
