def tests(rng):
    out = []
    def case(n, k, a):
        out.append(f"{n} {k}\n{' '.join(map(str, a))}\n")
    case(1, 4, [2])
    case(2, 4, [2, 2])
    for n in (10, 100, 1000):
        a = [rng.randint(-20, 20) for _ in range(n)]
        case(n, rng.randint(-20, 20), a)
    n = 200_000
    case(n, 14, [7] * n)                       # n(n-1)/2 pairs: needs 64-bit
    a = [rng.randint(-10**9, 10**9) for _ in range(n)]
    case(n, a[0] + a[1], a)
    a = [rng.randint(-1000, 1000) for _ in range(n)]
    case(n, 0, a)
    a = [rng.choice((-10**9, 10**9)) for _ in range(n)]
    case(n, 0, a)
    return out

def solve(inp):
    it = iter(inp.split())
    n, k = int(next(it)), int(next(it))
    seen, count = {}, 0
    for _ in range(n):
        x = int(next(it))
        count += seen.get(k - x, 0)
        seen[x] = seen.get(x, 0) + 1
    return f"{count}\n"
