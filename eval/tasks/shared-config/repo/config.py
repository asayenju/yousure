import json
from functools import lru_cache


@lru_cache
def load(path):
    with open(path) as f:
        return json.load(f)
