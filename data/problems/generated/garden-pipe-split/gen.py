def _tree(rng, n, mode):
    perm = list(range(2, n + 1))
    rng.shuffle(perm)
    perm = [1] + perm
    par = [0] * (n + 1)
    for i in range(1, n):
        if mode == 'chain':
            j = i - 1
        elif mode == 'star':
            j = 0
        elif mode == 'bushy':
            j = rng.randint(max(0, i - 3), i - 1)
        elif mode == 'caterpillar':
            j = i - 1 if rng.random() < 0.5 else rng.randint(max(0, i - 2), i - 1)
        else:
            j = rng.randint(0, i - 1)
        par[perm[i]] = perm[j]
    return par

def _fmt(n, w, par):
    return f"{n}\n{' '.join(map(str, w))}\n{' '.join(str(par[i]) for i in range(2, n + 1))}\n"

def tests(rng):
    out = []
    out.append("2\n7 7\n1\n")
    out.append("2\n1 1000000000\n1\n")
    out.append("3\n5 5 5\n3 1\n")
    out.append("5\n3 1 4 1 5\n1 1 2 3\n")
    out.append("4\n2 3 5 10\n4 1 3\n")
    # ties: star with equal weights
    n = 1000
    out.append(_fmt(n, [4] * n, _tree(rng, n, 'star')))
    for mode in ['chain', 'random', 'bushy', 'caterpillar']:
        n = rng.randint(50, 3000)
        w = [rng.randint(1, 10**9) for _ in range(n)]
        out.append(_fmt(n, w, _tree(rng, n, mode)))
    for mode in ['random', 'chain']:
        n = rng.randint(10, 200)
        w = [rng.randint(1, 3) for _ in range(n)]
        out.append(_fmt(n, w, _tree(rng, n, mode)))
    N = 100000
    out.append(_fmt(N, [10**9] * N, _tree(rng, N, 'chain')))
    out.append(_fmt(N, [rng.randint(1, 10**9) for _ in range(N)], _tree(rng, N, 'random')))
    out.append(_fmt(N, [rng.randint(9 * 10**8, 10**9) for _ in range(N)], _tree(rng, N, 'caterpillar')))
    return out

def solve(inp):
    data = inp.split()
    n = int(data[0])
    sub = [0] + [int(x) for x in data[1:n + 1]]
    par = [0, 0] + [int(x) for x in data[n + 1:2 * n]]
    head = [0] * (n + 1)
    nxt = [0] * (n + 1)
    for v in range(2, n + 1):
        p = par[v]
        nxt[v] = head[p]
        head[p] = v
    order = [1]
    i = 0
    while i < len(order):
        u = order[i]
        i += 1
        c = head[u]
        while c:
            order.append(c)
            c = nxt[c]
    for u in reversed(order):
        if u != 1:
            sub[par[u]] += sub[u]
    total = sub[1]
    best = None
    bv = -1
    for v in range(2, n + 1):
        d = abs(total - 2 * sub[v])
        if best is None or d < best:
            best = d
            bv = v
    return f"{best} {bv}\n"

def small(rng):
    out = []
    out.append("2\n7 7\n1\n")
    out.append("3\n1 1 1\n1 1\n")
    out.append("3\n5 5 5\n3 1\n")
    modes = ['chain', 'star', 'random', 'bushy', 'caterpillar']
    for _ in range(300):
        n = rng.randint(2, 9)
        mode = rng.choice(modes)
        hi = rng.choice([1, 3, 10, 1000])
        w = [rng.randint(1, hi) for _ in range(n)]
        out.append(_fmt(n, w, _tree(rng, n, mode)))
    return out
