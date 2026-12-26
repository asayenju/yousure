def history(client, job_id):
    """The status changes of a job, as the scheduler returns them."""
    return client.get(f"/jobs/{job_id}/history")
