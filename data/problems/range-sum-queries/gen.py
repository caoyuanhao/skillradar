def tests(rng):
    out = []
    def case(a, qs):
        lines = [f"{len(a)} {len(qs)}", " ".join(map(str, a))] + [f"{l} {r}" for l, r in qs]
        out.append("\n".join(lines) + "\n")
    def rand_q(n, q):
        res = []
        for _ in range(q):
            l = rng.randint(1, n); r = rng.randint(l, n); res.append((l, r))
        return res
    case([42], [(1, 1)])
    for n, q in ((10, 10), (1000, 1000)):
        case([rng.randint(-100, 100) for _ in range(n)], rand_q(n, q))
    n = q = 30_000                                            # 3*10^13: still needs 64-bit
    case([10**9] * n, [(1, n)] * q)
    case([rng.choice((-10**9, 10**9)) for _ in range(n)], [(1, rng.randint(1, n)) for _ in range(q)])
    n = q = 200_000                                           # one test at the limits
    case([rng.randint(-10**9, 10**9) for _ in range(n)], rand_q(n, q))
    return out

def solve(inp):
    data = inp.split()
    n, q = int(data[0]), int(data[1])
    pre = [0] * (n + 1)
    for i in range(n):
        pre[i + 1] = pre[i] + int(data[2 + i])
    out, p = [], 2 + n
    for _ in range(q):
        l, r = int(data[p]), int(data[p + 1]); p += 2
        out.append(str(pre[r] - pre[l - 1]))
    return "\n".join(out) + "\n"
