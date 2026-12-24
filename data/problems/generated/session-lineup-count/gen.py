def _fmt(n, k, B, mus, pairs):
    lines = [f"{n} {k} {B} {len(pairs)}"]
    for c, sk in mus:
        lines.append(' '.join(map(str, [c, len(sk)] + list(sk))))
    for u, v in pairs:
        lines.append(f"{u} {v}")
    return '\n'.join(lines) + '\n'

def _rand_case(rng, n, k, cmax, B, prob, smin=0):
    mus = []
    for _ in range(n):
        t = rng.randint(smin, k)
        mus.append((rng.randint(1, cmax), rng.sample(range(1, k + 1), t)))
    pairs = []
    for u in range(1, n + 1):
        for v in range(u + 1, n + 1):
            if rng.random() < prob:
                if rng.random() < 0.5:
                    pairs.append((u, v))
                else:
                    pairs.append((v, u))
    rng.shuffle(pairs)
    return _fmt(n, k, B, mus, pairs)

def tests(rng):
    out = []
    out.append("4 3 10 1\n3 1 1\n4 2 2 3\n5 2 1 2\n2 1 3\n1 3\n")
    out.append("1 1 5 0\n5 1 1\n")
    out.append("1 1 4 0\n5 1 1\n")
    out.append("1 2 10 0\n1 1 2\n")
    n = 20
    full = list(range(1, 11))
    # every subset is valid: 2^20 - 1, and the total fee reaches 2e9
    out.append(_fmt(n, 10, 2 * 10**9, [(10**8, full[:]) for _ in range(n)], []))
    # B = 0
    out.append(_fmt(n, 10, 0, [(10**8, full[:]) for _ in range(n)], []))
    # complete conflict graph: only single musicians can form a lineup
    pairs = [(u, v) for u in range(1, n + 1) for v in range(u + 1, n + 1)]
    mus = [(rng.randint(1, 10), full[:] if i % 3 == 0 else [1]) for i in range(n)]
    out.append(_fmt(n, 10, 10**9, mus, pairs))
    # the last part is held only by the last musician
    mus = [(rng.randint(1, 10**8), rng.sample(range(1, 10), rng.randint(0, 9))) for _ in range(n - 1)]
    mus.append((5, [10]))
    out.append(_fmt(n, 10, 2 * 10**9, mus, []))
    # each musician covers exactly one part
    mus = [(rng.randint(1, 100), [i % 10 + 1]) for i in range(n)]
    out.append(_fmt(n, 10, 2 * 10**9, mus, []))
    # a large budget with few conflicts: many valid lineups
    out.append(_rand_case(rng, 20, 3, 10**8, 2 * 10**9, 0.02, smin=2))
    out.append(_rand_case(rng, 20, 10, 10**8, 10**9, 0.1))
    out.append(_rand_case(rng, 20, 5, 1000, 6000, 0.05))
    out.append(_rand_case(rng, 20, 10, 10**8, 2 * 10**9, 0.3))
    out.append(_rand_case(rng, 20, 1, 10**8, 2 * 10**9, 0.0, smin=1))
    for _ in range(5):
        n = rng.randint(10, 20)
        k = rng.randint(1, 10)
        out.append(_rand_case(rng, n, k, rng.choice([10, 1000, 10**8]), rng.randint(0, 2 * 10**9), rng.random() * 0.3))
    return out

def solve(inp):
    it = iter(inp.split())
    n = int(next(it)); k = int(next(it)); B = int(next(it)); p = int(next(it))
    cost = []
    skill = []
    for _ in range(n):
        c = int(next(it)); t = int(next(it))
        s = 0
        for _ in range(t):
            s |= 1 << (int(next(it)) - 1)
        cost.append(c)
        skill.append(s)
    low = [0] * n
    for _ in range(p):
        u = int(next(it)) - 1; v = int(next(it)) - 1
        if u > v:
            u, v = v, u
        low[v] |= 1 << u
    full = (1 << k) - 1
    fee = [0]
    sk = [0]
    ok = [True]
    for i in range(n):
        c = cost[i]; s = skill[i]; cf = low[i]
        fee += [f + c for f in fee]
        sk += [x | s for x in sk]
        ok += [o and not (j & cf) for j, o in enumerate(ok)]
    cnt = sum(1 for f, x, o in zip(fee, sk, ok) if o and f <= B and x == full)
    return f"{cnt}\n"

def small(rng):
    out = []
    out.append("1 1 0 0\n1 1 1\n")
    out.append("1 1 1 0\n1 1 1\n")
    out.append("2 1 10 1\n1 1 1\n1 1 1\n2 1\n")
    out.append("2 2 10 0\n1 0\n1 0\n")
    for _ in range(250):
        n = rng.randint(1, 10)
        k = rng.randint(1, 4)
        B = rng.randint(0, 40)
        out.append(_rand_case(rng, n, k, 10, B, rng.random() * 0.5))
    return out
