def _fmt(n, k, c, rows):
    return f"{n} {k} {c}\n" + "".join(' '.join(map(str, r)) + "\n" for r in rows)

def tests(rng):
    out = []
    out.append(_fmt(1, 1, 0, [[5]]))
    out.append(_fmt(1, 1, 7, [[-5]]))
    out.append(_fmt(1, 3, 10, [[-1, 4, 2]]))
    out.append(_fmt(4, 2, 5, [[3, 1], [1, 10], [2, 2], [8, -1]]))
    out.append(_fmt(3, 1, 0, [[5], [-10], [7]]))
    out.append(_fmt(3, 2, 10**9, [[10**9, 0], [0, 10**9], [0, 10**9]]))
    out.append(_fmt(5, 3, 0, [[rng.randint(-10, 10) for _ in range(3)] for _ in range(5)]))
    out.append(_fmt(4, 4, 3, [[-1] * 4 for _ in range(4)]))
    for _ in range(6):
        n = rng.randint(5, 50)
        k = rng.randint(1, 8)
        c = rng.randint(0, 30)
        out.append(_fmt(n, k, c, [[rng.randint(-20, 20) for _ in range(k)] for _ in range(n)]))
    n, k = 300, 20
    out.append(_fmt(n, k, 10**9, [[rng.randint(-10**9, 10**9) for _ in range(k)] for _ in range(n)]))
    # all-max values: overflow check
    n = 200000
    out.append(f"{n} 1 0\n" + "1000000000\n" * n)
    n, k = 1000, 200
    out.append(_fmt(n, k, rng.randint(0, 10**6), [[rng.randint(-10**6, 10**6) for _ in range(k)] for _ in range(n)]))
    n, k = 400, 500
    out.append(_fmt(n, k, rng.randint(0, 10**5), [[rng.randint(-10**5, 10**5) for _ in range(k)] for _ in range(n)]))
    n, k = 2, 100000
    out.append(_fmt(n, k, 5, [[rng.randint(-100, 100) for _ in range(k)] for _ in range(n)]))
    return out

def solve(inp):
    data = inp.split()
    n, k, c = int(data[0]), int(data[1]), int(data[2])
    NEG = -(1 << 62)
    dp = [NEG] * k
    p = 3
    for _ in range(n):
        m = max(dp)
        base = m - c if m - c > 0 else 0
        for z in range(k):
            v = int(data[p + z])
            d = dp[z]
            b = d if d > base else base
            w = b + v
            if w > d:
                dp[z] = w
        p += k
    ans = max(dp)
    if ans < 0:
        ans = 0
    return f"{ans}\n"

def small(rng):
    out = []
    for _ in range(250):
        n = rng.randint(1, 6)
        k = rng.randint(1, 3)
        c = rng.randint(0, 15)
        rows = [[rng.randint(-10, 10) for _ in range(k)] for _ in range(n)]
        out.append(_fmt(n, k, c, rows))
    out.append(_fmt(1, 1, 0, [[0]]))
    out.append(_fmt(2, 2, 0, [[-3, -3], [-1, -2]]))
    return out
