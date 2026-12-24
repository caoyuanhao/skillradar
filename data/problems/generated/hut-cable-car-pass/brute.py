def brute(inp):
    d = list(map(int, inp.split()))
    n, m, k = d[0], d[1], d[2]
    p = 3
    tr = []
    for _ in range(m):
        tr.append((d[p], d[p + 1], d[p + 2]))
        p += 3
    cb = []
    for _ in range(k):
        cb.append((d[p], d[p + 1], d[p + 2]))
        p += 3
    INF = float('inf')
    dist = [[INF, INF] for _ in range(n + 1)]
    dist[1][0] = 0
    changed = True
    while changed:
        changed = False
        for u, v, w in tr:
            for s in range(2):
                if dist[u][s] + w < dist[v][s]:
                    dist[v][s] = dist[u][s] + w
                    changed = True
                if dist[v][s] + w < dist[u][s]:
                    dist[u][s] = dist[v][s] + w
                    changed = True
        for a, b, c in cb:
            if dist[a][0] + c < dist[b][1]:
                dist[b][1] = dist[a][0] + c
                changed = True
    ans = min(dist[n])
    return f"{-1 if ans == INF else ans}\n"
