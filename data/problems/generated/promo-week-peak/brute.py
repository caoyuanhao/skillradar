def brute(inp):
    nums = list(map(int, inp.split()))
    n, k, a = nums[0], nums[1], nums[2:]
    best = None
    bs = None
    for s in range(n - k + 1):
        t = 0
        for j in range(s, s + k):
            t += a[j]
        if best is None or t > best:
            best = t
            bs = s + 1
    return f"{best} {bs}\n"
