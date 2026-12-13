def tests(rng):
    out = []
    def case(k, a):
        out.append(f"{len(a)} {k}\n{' '.join(map(str, a))}\n")
    case(0, [5])
    case(10**9, [0, 10**9])
    for n in (10, 300, 5000):
        case(rng.randint(0, 5), [rng.randint(0, 10) for _ in range(n)])
    n = 200_000
    case(0, [7] * n)
    case(1000, list(range(n)))                                 # strictly increasing
    case(10**8, [rng.randint(0, 10**9) for _ in range(n)])
    walk, x = [], 5 * 10**8
    for _ in range(n):
        x = min(10**9, max(0, x + rng.randint(-1000, 1000))); walk.append(x)
    case(20_000, walk)
    case(0, [rng.randint(0, 1) for _ in range(n)])
    return out

def solve(inp):
    from collections import deque
    data = list(map(int, inp.split()))
    n, k, a = data[0], data[1], data[2:]
    mx, mn = deque(), deque()
    best = left = 0
    for right in range(n):
        x = a[right]
        while mx and a[mx[-1]] <= x: mx.pop()
        while mn and a[mn[-1]] >= x: mn.pop()
        mx.append(right); mn.append(right)
        while a[mx[0]] - a[mn[0]] > k:
            left += 1
            if mx[0] < left: mx.popleft()
            if mn[0] < left: mn.popleft()
        best = max(best, right - left + 1)
    return f"{best}\n"
