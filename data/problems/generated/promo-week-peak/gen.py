def tests(rng):
    out = []
    def case(n, k, a):
        out.append(f"{n} {k}\n{' '.join(map(str, a))}\n")
    case(1, 1, [5])
    case(1, 1, [0])
    case(5, 2, [0] * 5)
    case(5, 5, [1, 2, 3, 4, 5])
    case(6, 2, [3, 1, 1, 3, 2, 2])
    case(4, 2, [1, 5, 1, 5])
    case(5, 1, [2, 9, 9, 1, 9])
    case(6, 3, [10**9] * 6)
    case(8, 3, [0, 0, 0, 0, 0, 0, 0, 7])
    for _ in range(5):
        n = rng.randint(10, 1000)
        k = rng.randint(1, n)
        case(n, k, [rng.randint(0, 10**9) for _ in range(n)])
    for _ in range(3):
        n = rng.randint(10, 2000)
        k = rng.randint(1, n)
        case(n, k, [rng.randint(0, 3) for _ in range(n)])
    n = 200000
    case(n, 100000, [10**9] * n)
    case(n, 777, [rng.randint(0, 10**9) for _ in range(n)])
    case(n, 200000, [rng.randint(0, 9) for _ in range(n)])
    a = [rng.randint(0, 9) for _ in range(n)]
    case(n, 1, a)
    return out

def solve(inp):
    data = inp.split()
    n, k = int(data[0]), int(data[1])
    a = list(map(int, data[2:2 + n]))
    cur = sum(a[:k])
    best, start = cur, 1
    for i in range(k, n):
        cur += a[i] - a[i - k]
        if cur > best:
            best = cur
            start = i - k + 2
    return f"{best} {start}\n"

def small(rng):
    out = []
    for _ in range(250):
        n = rng.randint(1, 10)
        k = rng.randint(1, n)
        hi = rng.choice([0, 1, 3, 10, 10**9])
        a = [rng.randint(0, hi) for _ in range(n)]
        out.append(f"{n} {k}\n{' '.join(map(str, a))}\n")
    return out
