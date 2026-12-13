def tests(rng):
    out = []
    def case(n, edges):
        out.append(f"{n} {len(edges)}\n" + "".join(f"{a} {b}\n" for a, b in edges))
    def dag(n, m):
        rank = list(range(1, n + 1)); rng.shuffle(rank)
        edges = []
        for _ in range(m):
            i, j = sorted(rng.sample(range(n), 2)); edges.append((rank[i], rank[j]))
        return edges
    case(1, [])
    case(2, [(2, 1), (2, 1)])                                 # repeated rule
    for n, m in ((6, 8), (100, 300), (5000, 10000)):
        case(n, dag(n, m))
    n = 200_000
    case(n, [(i + 1, i) for i in range(1, n)])                # reverse chain
    case(n, dag(n, n))
    n = 50_000
    e = dag(n, n - 1); a, b = e[0]; e.append((b, a))           # one cycle
    case(n, e)
    case(n, [])
    return out

def solve(inp):
    import heapq
    data = list(map(int, inp.split()))
    n, m = data[0], data[1]
    adj = [[] for _ in range(n + 1)]
    indeg = [0] * (n + 1)
    for i in range(m):
        a, b = data[2 + 2 * i], data[3 + 2 * i]
        adj[a].append(b); indeg[b] += 1
    heap = [v for v in range(1, n + 1) if indeg[v] == 0]
    heapq.heapify(heap)
    order = []
    while heap:
        v = heapq.heappop(heap); order.append(v)
        for w in adj[v]:
            indeg[w] -= 1
            if indeg[w] == 0:
                heapq.heappush(heap, w)
    if len(order) < n:
        return "IMPOSSIBLE\n"
    return " ".join(map(str, order)) + "\n"
