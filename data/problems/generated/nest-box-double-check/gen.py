def _make(rng, k, lo, hi, x=None):
    rs = []
    for _ in range(k):
        l = rng.randint(lo, hi)
        r = rng.randint(l, hi)
        rs.append((l, r))
    if x is None:
        x = rng.randint(lo, hi)
    par = {}
    for l, r in rs:
        par[l] = par.get(l, 0) ^ 1
        par[r + 1] = par.get(r + 1, 0) ^ 1
    S = [p for p, v in par.items() if v]
    rng.shuffle(S)
    for i in range(0, len(S), 2):
        a, b = S[i], S[i + 1]
        if a > b:
            a, b = b, a
        rs.append((a, b - 1))
    rs.append((x, x))
    rng.shuffle(rs)
    return rs

def _fmt(rs):
    return f"{len(rs)}\n" + ''.join(f"{l} {r}\n" for l, r in rs)

def tests(rng):
    out = []
    B = 10**9
    out.append(_fmt([(42, 42)]))
    out.append(_fmt([(1, 1)]))
    out.append(_fmt([(B, B)]))
    out.append(_fmt([(1, 5), (3, 7), (1, 2), (6, 6)]))
    out.append(_fmt([(1, B), (1, B), (B - 1, B - 1)]))
    out.append(_fmt([(1, B), (2, B)]))
    out.append(_fmt([(1, B), (1, B - 1)]))
    out.append(_fmt([(7, 7)] * 5))
    for _ in range(6):
        k = rng.randint(1, 1000)
        hi = rng.choice([20, 1000, B])
        out.append(_fmt(_make(rng, k, 1, hi)))
    out.append(_fmt(_make(rng, 2000, 1, B, 1)))
    out.append(_fmt(_make(rng, 2000, 1, B, B)))
    out.append(_fmt(_make(rng, 49999, 1, B)))
    out.append(_fmt(_make(rng, 49999, B // 2, B, B)))
    out.append(_fmt(_make(rng, 49999, 1, 10**6)))
    return out

def solve(inp):
    data = inp.split()
    m = int(data[0])
    def F(n):
        t = n & 3
        if t == 0:
            return n
        if t == 1:
            return 1
        if t == 2:
            return n + 1
        return 0
    res = 0
    idx = 1
    for _ in range(m):
        l = int(data[idx]); r = int(data[idx + 1]); idx += 2
        res ^= F(r) ^ F(l - 1)
    return f"{res}\n"

def small(rng):
    out = []
    for _ in range(250):
        k = rng.randint(0, 5)
        hi = rng.choice([1, 3, 6, 12, 25])
        out.append(_fmt(_make(rng, k, 1, hi)))
    return out
