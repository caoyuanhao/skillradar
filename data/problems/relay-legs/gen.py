def tests(rng):
    out = []
    def case(m, a):
        out.append(f"{len(a)} {m}\n{' '.join(map(str, a))}\n")
    case(1, [10**9])
    for n in (5, 50, 2000):
        case(rng.randint(1, n), [rng.randint(1, 100) for _ in range(n)])
    n = 200_000
    case(1, [10**9] * n)                                      # sum 2e14
    case(n, [rng.randint(1, 10**9) for _ in range(n)])         # answer = max
    case(1000, [rng.randint(1, 10**9) for _ in range(n)])
    a = [1] * n; a[n // 2] = 10**9
    case(7, a)
    return out

def solve(inp):
    data = list(map(int, inp.split()))
    n, m, a = data[0], data[1], data[2:]
    def legs(cap):
        count, cur = 1, 0
        for x in a:
            if cur + x > cap:
                count += 1; cur = x
            else:
                cur += x
        return count
    lo, hi = max(a), sum(a)
    while lo < hi:
        mid = (lo + hi) // 2
        if legs(mid) <= m: hi = mid
        else: lo = mid + 1
    return f"{lo}\n"
