"""Runs one test of test_solution.py against the submission, solution.py.

The test's name ("Class.test_method") comes on stdin. A test that passes
prints "ok". A failed assertion prints "failed": a wrong answer. Anything else
that goes wrong, such as an exception in the submission, exits with status 1:
a runtime error. Tracebacks go to stderr, and so does whatever the submission
prints, so debugging with print() never changes the verdict.
"""

import os
import sys
import traceback

name = sys.stdin.readline().strip()
verdict, sys.stdout = sys.stdout, sys.stderr
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))  # python3 -I leaves it out

import unittest  # noqa: E402

result = unittest.TestResult()
try:
    unittest.defaultTestLoader.loadTestsFromName("test_solution." + name).run(result)
except BaseException:  # importing the submission failed, or it called sys.exit()
    traceback.print_exc()
    sys.exit(1)
for _, trace in result.failures + result.errors:
    print(trace, file=sys.stderr)
if result.errors or result.testsRun != 1:
    sys.exit(1)
print("ok" if result.wasSuccessful() else "failed", file=verdict)
