def brute(inp):
    data = list(map(int, inp.split()))
    n, k, head = data[0], data[1], data[2]
    nxt = [0] + data[3:3 + n]
    def node_at(i):
        cur = head
        for _ in range(i):
            cur = nxt[cur]
        return cur
    new = []
    for pos in range(n):
        g = pos // k
        start = g * k
        end = min(n, start + k) - 1
        if g % 2 == 0:
            src = start + end - pos
        else:
            src = pos
        new.append(node_at(src))
    res = {}
    for i in range(n):
        res[new[i]] = new[i + 1] if i + 1 < n else 0
    return str(new[0]) + "\n" + " ".join(str(res[v]) for v in range(1, n + 1)) + "\n"
