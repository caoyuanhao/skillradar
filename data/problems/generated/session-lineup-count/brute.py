from itertools import combinations

def brute(inp):
    data = inp.split()
    pos = 0
    def nxt():
        nonlocal pos
        pos += 1
        return int(data[pos - 1])
    n = nxt(); k = nxt(); B = nxt(); p = nxt()
    mus = []
    for _ in range(n):
        c = nxt(); t = nxt()
        parts = set(nxt() for _ in range(t))
        mus.append((c, parts))
    bad = set()
    for _ in range(p):
        u = nxt(); v = nxt()
        bad.add(frozenset((u, v)))
    count = 0
    for r in range(1, n + 1):
        for group in combinations(range(1, n + 1), r):
            if sum(mus[i - 1][0] for i in group) > B:
                continue
            covered = set()
            for i in group:
                covered |= mus[i - 1][1]
            if covered != set(range(1, k + 1)):
                continue
            if any(frozenset((a, b)) in bad for a, b in combinations(group, 2)):
                continue
            count += 1
    return f"{count}\n"
