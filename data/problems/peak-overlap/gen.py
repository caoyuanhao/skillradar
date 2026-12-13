def tests(rng):
    out = []
    def case(iv):
        out.append(f"{len(iv)}\n" + "".join(f"{s} {e}\n" for s, e in iv))
    case([(0, 1)])
    case([(0, 5), (5, 10), (10, 15)])                       # touching only
    for n in (10, 1000):
        iv = []
        for _ in range(n):
            s = rng.randint(0, 50); iv.append((s, s + rng.randint(1, 20)))
        case(iv)
    n = 50_000
    case([(i, i + 1) for i in range(n)])                      # answer 1
    case([(0, 10**9)] * n)                                    # answer n
    n = 200_000
    iv = []
    for _ in range(n):
        s = rng.randint(0, 10**9 - 1); iv.append((s, rng.randint(s + 1, min(10**9, s + 10**6))))
    case(iv)
    iv = []
    for _ in range(n):
        s = rng.randint(0, 1000); iv.append((s, s + rng.randint(1, 3)))
    case(iv)
    return out

def solve(inp):
    data = list(map(int, inp.split()))
    n = data[0]
    events = []
    for i in range(n):
        s, e = data[1 + 2 * i], data[2 + 2 * i]
        events.append((s, 1)); events.append((e, -1))
    events.sort()                    # at equal times, -1 (end) sorts before +1 (start)
    best = cur = 0
    for _, d in events:
        cur += d; best = max(best, cur)
    return f"{best}\n"
