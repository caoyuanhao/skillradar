def _fmt(n, tr, cb):
    lines = [f"{n} {len(tr)} {len(cb)}"]
    lines += [f"{u} {v} {w}" for u, v, w in tr]
    lines += [f"{a} {b} {c}" for a, b, c in cb]
    return "\n".join(lines) + "\n"

def _edges(rng, lo, hi, cnt, wlo, whi):
    res = []
    if hi <= lo:
        return res
    for _ in range(cnt):
        u = rng.randint(lo, hi)
        v = rng.randint(lo, hi)
        while v == u:
            v = rng.randint(lo, hi)
        res.append((u, v, rng.randint(wlo, whi)))
    return res

def tests(rng):
    out = []
    out.append("1 0 0\n")
    out.append("2 0 0\n")
    out.append("2 0 1\n1 2 5\n")
    out.append("2 0 1\n2 1 5\n")
    out.append("4 3 2\n1 2 5\n2 3 5\n3 4 5\n1 3 2\n3 4 1\n")
    out.append("3 1 1\n1 2 4\n3 2 1\n")
    for _ in range(6):
        n = rng.randint(2, 30)
        tr = _edges(rng, 1, n, rng.randint(0, 2 * n), 1, 50)
        cb = _edges(rng, 1, n, rng.randint(0, n), 1, 50)
        out.append(_fmt(n, tr, cb))
    n = 2000
    tr = _edges(rng, 1, n, 4000, 1, 10**6)
    cb = _edges(rng, 1, n, 2000, 1, 10**6)
    out.append(_fmt(n, tr, cb))
    # max random graph
    n = 50000
    tr = _edges(rng, 1, n, 100000, 1, 10**6)
    cb = _edges(rng, 1, n, 50000, 1, 10**6)
    out.append(_fmt(n, tr, cb))
    # long path listed in reverse order (worst case for repeated relaxation), backward cables only, answer ~5e10
    n = 50000
    tr = [(i, i + 1, 10**6) for i in range(n - 1, 0, -1)]
    cb = []
    for _ in range(50000):
        a = rng.randint(2, n)
        b = rng.randint(1, a - 1)
        cb.append((a, b, rng.randint(1, 10**6)))
    out.append(_fmt(n, tr, cb))
    # long path, shuffled with random orientation, forward cables that may help
    n = 50000
    tr = []
    for i in range(1, n):
        if rng.random() < 0.5:
            tr.append((i, i + 1, rng.randint(1, 10**6)))
        else:
            tr.append((i + 1, i, rng.randint(1, 10**6)))
    rng.shuffle(tr)
    cb = []
    for _ in range(10000):
        a = rng.randint(1, n - 1)
        b = rng.randint(a + 1, n)
        cb.append((a, b, rng.randint(10**5, 10**6)))
    out.append(_fmt(n, tr, cb))
    # two components bridged only by cables
    n = 10000
    h = n // 2
    tr = _edges(rng, 1, h, 10000, 1, 10**6) + _edges(rng, h + 1, n, 10000, 1, 10**6)
    rng.shuffle(tr)
    cb = []
    for _ in range(10000):
        if rng.random() < 0.5:
            cb.append((rng.randint(1, h), rng.randint(h + 1, n), rng.randint(1, 10**6)))
        else:
            cb.append((rng.randint(h + 1, n), rng.randint(1, h), rng.randint(1, 10**6)))
    out.append(_fmt(n, tr, cb))
    return out

def solve(inp):
    import heapq
    d = inp.split()
    n, m, k = int(d[0]), int(d[1]), int(d[2])
    adj = [[] for _ in range(n + 1)]
    p = 3
    for _ in range(m):
        u, v, w = int(d[p]), int(d[p + 1]), int(d[p + 2])
        p += 3
        adj[u].append((v, w))
        adj[v].append((u, w))
    cabs = []
    for _ in range(k):
        cabs.append((int(d[p]), int(d[p + 1]), int(d[p + 2])))
        p += 3
    INF = float('inf')
    def dij(s):
        dist = [INF] * (n + 1)
        dist[s] = 0
        pq = [(0, s)]
        while pq:
            du, u = heapq.heappop(pq)
            if du > dist[u]:
                continue
            for v, w in adj[u]:
                nd = du + w
                if nd < dist[v]:
                    dist[v] = nd
                    heapq.heappush(pq, (nd, v))
        return dist
    d1 = dij(1)
    dn = dij(n)
    best = d1[n]
    for a, b, c in cabs:
        t = d1[a] + c + dn[b]
        if t < best:
            best = t
    return f"{-1 if best == INF else best}\n"

def small(rng):
    out = []
    out.append("1 0 0\n")
    out.append("2 0 0\n")
    out.append("2 1 1\n1 2 10\n1 2 3\n")
    for _ in range(250):
        n = rng.randint(1, 7)
        if n == 1:
            out.append("1 0 0\n")
            continue
        tr = _edges(rng, 1, n, rng.randint(0, 10), 1, 10)
        cb = _edges(rng, 1, n, rng.randint(0, 5), 1, 10)
        out.append(_fmt(n, tr, cb))
    return out
