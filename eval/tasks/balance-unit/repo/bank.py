def balance(client, account_id):
    """The balance of the account, as the bank reports it."""
    return client.get(f"/accounts/{account_id}")["balance"]
