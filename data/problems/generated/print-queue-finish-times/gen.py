def _fmt(jobs):
    return f"{len(jobs)}\n" + "".join(f"{c} {p}\n" for c, p in jobs)

def tests(rng):
    out = []
    out.append(_fmt([(1, 1)]))
    out.append(_fmt([(3, 100000)]))
    out.append(_fmt([(2, 10), (1, 4), (2, 3), (1, 4), (3, 1)]))
    out.append(_fmt([(2, 5)] * 3))
    out.append(_fmt([(3, 1), (2, 1), (1, 1)]))
    out.append(_fmt([(1, 9), (1, 8), (1, 7), (1, 6)]))
    out.append(_fmt([(3, 1), (1, 100000), (2, 50)]))
    for _ in range(5):
        n = rng.randint(5, 50)
        out.append(_fmt([(rng.randint(1, 3), rng.randint(1, 10)) for _ in range(n)]))
    for _ in range(3):
        n = rng.randint(500, 3000)
        out.append(_fmt([(rng.randint(1, 3), rng.randint(1, 100000)) for _ in range(n)]))
    n = 100000
    out.append(_fmt([(rng.randint(1, 3), 100000) for _ in range(n)]))
    out.append(_fmt([(rng.randint(1, 3), rng.randint(1, 100000)) for _ in range(n)]))
    out.append(_fmt([(2, rng.randint(99990, 100000)) for _ in range(50000)]))
    return out

def solve(inp):
    data = inp.split()
    n = int(data[0])
    c = [0] * n
    p = [0] * n
    for i in range(n):
        c[i] = int(data[1 + 2 * i])
        p[i] = int(data[2 + 2 * i])
    order = sorted(range(n), key=lambda i: (c[i], p[i], i))
    res = [0] * n
    t = 0
    for i in order:
        t += p[i]
        res[i] = t
    return " ".join(map(str, res)) + "\n"

def small(rng):
    out = []
    out.append(_fmt([(1, 1)]))
    out.append(_fmt([(3, 3), (3, 3)]))
    for _ in range(250):
        n = rng.randint(1, 8)
        maxp = rng.choice([1, 2, 3, 10])
        out.append(_fmt([(rng.randint(1, 3), rng.randint(1, maxp)) for _ in range(n)]))
    return out
