def brute(inp):
    data = list(map(int, inp.split()))
    n, m = data[0], data[1]
    edges = [(data[2 + 2 * i] - 1, data[3 + 2 * i] - 1) for i in range(m)]
    best = -1
    for mask in range(1 << n):
        ok = True
        for u, v in edges:
            if ((mask >> u) & 1) == ((mask >> v) & 1):
                ok = False
                break
        if ok:
            c = bin(mask).count('1')
            if best == -1 or c < best:
                best = c
    return f"{best}\n"
