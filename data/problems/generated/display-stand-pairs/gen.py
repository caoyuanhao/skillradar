def _fmt(n, w, a):
    return f"{n} {w}\n{' '.join(map(str, a))}\n"

def tests(rng):
    out = []
    out.append(_fmt(1, 5, [3]))
    out.append(_fmt(1, 1, [1]))
    out.append(_fmt(2, 2, [1, 1]))
    out.append(_fmt(2, 1, [1, 1]))
    out.append(_fmt(5, 10, [3, 7, 5, 2, 8]))
    out.append(_fmt(4, 4, [2, 2, 2, 2]))
    out.append(_fmt(3, 2000000000, [10**9, 10**9, 10**9]))
    out.append(_fmt(3, 1999999999, [10**9, 10**9, 10**9]))
    for _ in range(6):
        n = rng.randint(5, 2000)
        a = [rng.randint(1, 1000) for _ in range(n)]
        w = rng.randint(1, 2000)
        out.append(_fmt(n, w, a))
    for _ in range(3):
        n = rng.randint(1000, 5000)
        a = [rng.randint(1, 10**9) for _ in range(n)]
        w = rng.randint(1, 2 * 10**9)
        out.append(_fmt(n, w, a))
    n = 200000
    out.append(_fmt(n, 2, [1] * n))
    a = [rng.randint(1, 10**9) for _ in range(n)]
    s = sorted(a)
    out.append(_fmt(n, s[n // 2] + s[n // 2 + 1], a))
    a = [rng.randint(1, 10**9) for _ in range(n)]
    out.append(_fmt(n, 2 * 10**9, a))
    a = [rng.randint(1, 10**6) for _ in range(n)]
    out.append(_fmt(n, 10**6, a))
    return out

def solve(inp):
    data = inp.split()
    n, w = int(data[0]), int(data[1])
    a = sorted(map(int, data[2:2 + n]))
    i, j = 0, n - 1
    cnt = 0
    while i < j:
        if a[i] + a[j] <= w:
            cnt += j - i
            i += 1
        else:
            j -= 1
    return f"{cnt}\n"

def small(rng):
    out = []
    out.append(_fmt(1, 1, [1]))
    out.append(_fmt(2, 1, [1, 1]))
    out.append(_fmt(2, 2, [1, 1]))
    for _ in range(250):
        n = rng.randint(1, 9)
        a = [rng.randint(1, 10) for _ in range(n)]
        w = rng.randint(1, 22)
        out.append(_fmt(n, w, a))
    return out
