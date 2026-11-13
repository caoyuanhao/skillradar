"""LLM-assisted skill discovery.

Runs Claude over a sample of job postings, maps the skills it reports onto the
taxonomy, and records the rest as candidates for human review. Also compares
the LLM's taxonomy-covered skills with the dictionary extractor's output to
surface aliases the dictionary misses.
"""
