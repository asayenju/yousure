# Mockup: /yousure:yousure

A made-up example for feedback. Nothing here is real output.

```
> /yousure:yousure

Before I open the PR, please check 2 assumptions:

1. I assumed `call_api` is safe to retry. Correct?
2. I assumed the `items` list is never empty. Correct?

> 1 yes. 2 no, it can be empty.

Fixed the empty-list case. Committed, pushed, opened PR #12.
```

The PR description:

```
Retry failed API calls in the sync job
Adds up to 3 retries with backoff to `call_api`.
Handles an empty `items` list.

Confirmed by the author
- `call_api` is safe to retry
- `items` can be empty (corrected)

Where to look
- sync/client.py: retry loop
```

## Questions to ask

1. Would you run this before pushing?
2. Would you want your teammates to?
3. Note whether the person is a team lead or an individual contributor.
