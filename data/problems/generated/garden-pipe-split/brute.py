def brute(inp):
    data = list(map(int, inp.split()))
    n = data[0]
    w = [0] + data[1:n + 1]
    par = [0, 0] + data[n + 1:2 * n]
    total = sum(w)
    best = None
    bv = -1
    for v in range(2, n + 1):
        s = 0
        for u in range(1, n + 1):
            x = u
            inside = False
            while True:
                if x == v:
                    inside = True
                    break
                if x == 1:
                    break
                x = par[x]
            if inside:
                s += w[u]
        other = total - s
        d = abs(s - other)
        if best is None or d < best:
            best = d
            bv = v
    return f"{best} {bv}\n"
