def tests(rng):
    out = []
    def case(n, edges):
        out.append(f"{n} {len(edges)}\n" + "".join(f"{u} {v}\n" for u, v in edges))
    case(1, [])
    case(2, [(1, 2)])
    case(3, [(1, 2), (2, 3), (3, 1)])
    case(5, [(1, 2), (1, 2), (2, 1), (3, 4)])
    case(7, [(1, 2), (2, 3), (3, 4), (4, 1), (5, 6), (6, 7), (7, 5)])
    case(6, [(1, 2), (2, 3), (4, 5), (4, 6)])
    def rand_bip(n, m, p):
        col = [1 if rng.random() < p else 0 for _ in range(n + 1)]
        col[1] = 0
        col[2] = 1
        s0 = [i for i in range(1, n + 1) if col[i] == 0]
        s1 = [i for i in range(1, n + 1) if col[i] == 1]
        edges = []
        for _ in range(m):
            a = rng.choice(s0)
            b = rng.choice(s1)
            if rng.random() < 0.5:
                a, b = b, a
            edges.append((a, b))
        return edges
    case(1000, rand_bip(1000, 1500, 0.3))
    case(1000, rand_bip(1000, 700, 0.5))
    es = []
    for _ in range(60):
        u = rng.randint(1, 50)
        v = rng.randint(1, 50)
        while v == u:
            v = rng.randint(1, 50)
        es.append((u, v))
    case(50, es)
    N = 100000
    perm = list(range(1, N + 1))
    rng.shuffle(perm)
    path = [(perm[i], perm[i + 1]) for i in range(N - 1)]
    case(N, path)
    c = rng.randint(1, N)
    star = []
    for i in range(1, N + 1):
        if i != c:
            star.append((c, i) if rng.random() < 0.5 else (i, c))
    rng.shuffle(star)
    case(N, star)
    case(N, rand_bip(N, N, 0.25))
    odd = path[:] + [(perm[N - 1], perm[N - 3])]
    rng.shuffle(odd)
    case(N, odd)
    M = 20000
    p2 = list(range(1, M + 1))
    rng.shuffle(p2)
    case(M, [(p2[2 * i], p2[2 * i + 1]) for i in range(M // 2 - 100)])
    return out

def solve(inp):
    data = inp.split()
    n, m = int(data[0]), int(data[1])
    adj = [[] for _ in range(n + 1)]
    idx = 2
    for _ in range(m):
        u = int(data[idx]); v = int(data[idx + 1]); idx += 2
        adj[u].append(v)
        adj[v].append(u)
    col = [-1] * (n + 1)
    total = 0
    for s in range(1, n + 1):
        if col[s] != -1:
            continue
        col[s] = 0
        q = [s]
        cnt = [1, 0]
        h = 0
        while h < len(q):
            x = q[h]; h += 1
            cx = col[x]
            for y in adj[x]:
                if col[y] == -1:
                    col[y] = 1 - cx
                    cnt[1 - cx] += 1
                    q.append(y)
                elif col[y] == cx:
                    return "-1\n"
        total += min(cnt)
    return f"{total}\n"

def small(rng):
    out = []
    out.append("1 0\n")
    out.append("2 1\n1 2\n")
    out.append("3 3\n1 2\n2 3\n3 1\n")
    for t in range(260):
        n = rng.randint(1, 10)
        m = rng.randint(0, 12) if n >= 2 else 0
        edges = []
        if t % 2 == 0 and n >= 2:
            col = [rng.randint(0, 1) for _ in range(n + 1)]
            col[1] = 0
            col[2] = 1
            s0 = [i for i in range(1, n + 1) if col[i] == 0]
            s1 = [i for i in range(1, n + 1) if col[i] == 1]
            for _ in range(m):
                a = rng.choice(s0); b = rng.choice(s1)
                if rng.random() < 0.5:
                    a, b = b, a
                edges.append((a, b))
        else:
            for _ in range(m):
                u = rng.randint(1, n)
                v = rng.randint(1, n)
                while v == u:
                    v = rng.randint(1, n)
                edges.append((u, v))
        out.append(f"{n} {len(edges)}\n" + "".join(f"{u} {v}\n" for u, v in edges))
    return out
