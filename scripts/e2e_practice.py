"""End-to-end smoke test of the practice flow against a running stack.

Goes through nginx like a browser: registers a throw-away account, opens the
live stream, submits solutions to a seeded problem that should end in each
verdict (in all three languages for AC), checks every verdict both by polling
and by the SSE push, checks progress on the problem list, then deletes the
account (also when a check fails).

    python scripts/e2e_practice.py [--base http://localhost:3000]

Standard library only. Needs the problem bank seeded
(uv run python -m analytics.problems.seed in analytics/).
"""

from __future__ import annotations

import argparse
import json
import secrets
import sys
import threading
import time
import urllib.error
import urllib.request

PROBLEM = "pair-sum-count"  # n K, then n numbers: count pairs summing to K
PASSWORD = "e2e " + secrets.token_hex(8)

SOLUTIONS: list[tuple[str, str, str, str]] = [
    # (name, language, expected verdict, source)
    ("C++ hash map", "cpp", "AC", """
#include <bits/stdc++.h>
using namespace std;
int main(){ios::sync_with_stdio(false);cin.tie(nullptr);long long n,k;cin>>n>>k;
unordered_map<long long,long long> seen;seen.reserve(n*2);long long c=0;
for(long long i=0;i<n;i++){long long x;cin>>x;auto it=seen.find(k-x);if(it!=seen.end())c+=it->second;seen[x]++;}
cout<<c<<"\\n";}
"""),
    ("Java hash map", "java", "AC", """
import java.io.*;import java.util.*;
public class Main{public static void main(String[] a)throws IOException{
DataInputStream in=new DataInputStream(new BufferedInputStream(System.in,1<<16));
long n=next(in),k=next(in);HashMap<Long,Long> seen=new HashMap<>();long c=0;
for(long i=0;i<n;i++){long x=next(in);c+=seen.getOrDefault(k-x,0L);seen.merge(x,1L,Long::sum);}
System.out.println(c);}
static long next(DataInputStream in)throws IOException{int b=in.read();while(b!='-'&&(b<'0'||b>'9'))b=in.read();
boolean neg=b=='-';if(neg)b=in.read();long r=0;while(b>='0'&&b<='9'){r=r*10+b-'0';b=in.read();}return neg?-r:r;}}
"""),
    ("Python Counter", "python", "AC", """
import sys
def main():
    data = sys.stdin.buffer.read().split()
    n, k = int(data[0]), int(data[1])
    seen, c = {}, 0
    for t in data[2:2 + n]:
        x = int(t)
        c += seen.get(k - x, 0)
        seen[x] = seen.get(x, 0) + 1
    print(c)
main()
"""),
    ("32-bit overflow", "cpp", "WA", """
#include <bits/stdc++.h>
using namespace std;
int main(){int n;long long k;cin>>n>>k;unordered_map<long long,int> seen;int c=0;
for(int i=0;i<n;i++){long long x;cin>>x;c+=seen[k-x];seen[x]++;}cout<<c<<"\\n";}
"""),
    ("quadratic Python", "python", "TLE", """
import sys
d = sys.stdin.read().split(); n, k = int(d[0]), int(d[1]); a = list(map(int, d[2:2 + n]))
print(sum(1 for i in range(n) for j in range(i + 1, n) if a[i] + a[j] == k))
"""),
    ("syntax error", "cpp", "CE", "int main( { return 0; }\n"),
    ("exception", "python", "RE", "raise SystemExit(3)\n"),
    ("huge allocation", "cpp", "MLE", """
#include <vector>
#include <cstdio>
int main(){ std::vector<char> v(1u<<30, 1); printf("%d\\n", v[12345]); }
"""),
]


class Client:
    def __init__(self, base: str):
        self.base = base.rstrip("/")
        self.token: str | None = None

    def call(self, method: str, path: str, body: object | None = None) -> tuple[int, object]:
        req = urllib.request.Request(
            self.base + path,
            method=method,
            data=None if body is None else json.dumps(body).encode(),
            headers={"Content-Type": "application/json",
                     **({"Authorization": f"Bearer {self.token}"} if self.token else {})},
        )
        try:
            with urllib.request.urlopen(req, timeout=60) as r:
                raw = r.read()
                return r.status, json.loads(raw) if raw else None
        except urllib.error.HTTPError as e:
            raw = e.read()
            try:
                return e.code, json.loads(raw)
            except ValueError:
                return e.code, raw.decode(errors="replace")


class Stream(threading.Thread):
    """Reads the SSE stream and collects 'submission' events by id."""

    def __init__(self, base: str, token: str):
        super().__init__(daemon=True)
        self.req = urllib.request.Request(base.rstrip("/") + "/api/v1/notifications/stream",
                                          headers={"Authorization": f"Bearer {token}",
                                                   "Accept": "text/event-stream"})
        self.ready = threading.Event()
        self.pushed: dict[int, dict] = {}

    def run(self) -> None:
        with urllib.request.urlopen(self.req, timeout=600) as r:
            event = None
            for line in r:
                line = line.decode().rstrip("\r\n")
                if line.startswith("event:"):
                    event = line[6:].strip()
                elif line.startswith("data:"):
                    data = json.loads(line[5:].strip())
                    if event == "ready":
                        self.ready.set()
                    elif event == "submission":
                        self.pushed[data["id"]] = data
                elif not line:
                    event = None


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--base", default="http://localhost:3000")
    args = ap.parse_args()
    c = Client(args.base)
    failures: list[str] = []

    def check(ok: bool, what: str) -> None:
        print(("  ok    " if ok else "  FAIL  ") + what, flush=True)
        if not ok:
            failures.append(what)

    email = f"e2e-{secrets.token_hex(6)}@example.com"
    status, body = c.call("POST", "/api/v1/auth/register",
                          {"email": email, "password": PASSWORD, "displayName": "E2E"})
    if status not in (200, 201):
        print(f"cannot register: {status}")
        return 1
    c.token = body["accessToken"]
    try:
        stream = Stream(args.base, c.token)
        stream.start()
        check(stream.ready.wait(10), "live stream opened")

        status, problem = c.call("GET", f"/api/v1/problems/{PROBLEM}")
        if status != 200:
            print(f"problem {PROBLEM} missing ({status}); seed the problem bank first")
            return 1
        check(problem["status"] is None, "fresh account has no progress")

        for name, lang, want, src in SOLUTIONS:
            status, sub = c.call("POST", "/api/v1/submissions",
                                 {"problemId": problem["id"], "language": lang, "source": src})
            if status != 202:
                check(False, f"{name}: submit returned {status} {sub}")
                continue
            sid = sub["id"]
            deadline = time.monotonic() + 120
            while time.monotonic() < deadline:
                _, d = c.call("GET", f"/api/v1/submissions/{sid}")
                if d["status"] == "done":
                    break
                time.sleep(1)
            detail = f"{d['verdict']} {d['passed']}/{d['total']} {d['timeMs']} ms"
            check(d["verdict"] == want, f"{name} ({lang}): {detail}, want {want}")
            if want == "CE":
                check(bool(d["compileOutput"]), f"{name}: compiler output shown")
            hidden = [t for t in d["results"] or [] if not t["sample"]]
            check(all("output" not in t and "stderr" not in t for t in hidden),
                  f"{name}: hidden tests reveal no output")
            for _ in range(50):
                if sid in stream.pushed:
                    break
                time.sleep(0.1)
            pushed = stream.pushed.get(sid)
            check(pushed is not None and pushed["verdict"] == d["verdict"], f"{name}: verdict pushed over SSE")

        _, problem = c.call("GET", f"/api/v1/problems/{PROBLEM}")
        check(problem["status"] == "solved", "problem marked solved")
        _, page = c.call("GET", "/api/v1/problems?status=solved")
        check([p["slug"] for p in page["items"]] == [PROBLEM], "solved filter lists exactly this problem")
        status, _ = c.call("GET", f"/api/v1/submissions/{2**62}")
        check(status == 404, "unknown submission is 404")
    finally:
        status, _ = c.call("DELETE", "/api/v1/me", {"password": PASSWORD})
        print(f"  {'ok   ' if status == 204 else 'FAIL '} account deleted ({status})")
        if status != 204:
            failures.append("account deletion")

    print(f"\n{len(failures)} failure(s)" if failures else "\nall checks passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
