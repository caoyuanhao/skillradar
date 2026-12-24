def brute(inp):
    data = list(map(int, inp.split()))
    n = data[0]
    jobs = [(data[1 + 2 * i], data[2 + 2 * i]) for i in range(n)]
    remaining = list(range(n))
    res = [0] * n
    clock = 0
    while remaining:
        best = remaining[0]
        for j in remaining:
            cb, pb = jobs[best]
            cj, pj = jobs[j]
            if cj < cb or (cj == cb and pj < pb) or (cj == cb and pj == pb and j < best):
                best = j
        for _ in range(jobs[best][1]):
            clock += 1
        res[best] = clock
        remaining.remove(best)
    return " ".join(map(str, res)) + "\n"
