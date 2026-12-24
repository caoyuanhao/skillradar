def brute(inp):
    data = list(map(int, inp.split()))
    m = data[0]
    cnt = {}
    for i in range(m):
        l, r = data[1 + 2 * i], data[2 + 2 * i]
        for b in range(l, r + 1):
            cnt[b] = cnt.get(b, 0) + 1
    odd = [b for b, c in cnt.items() if c % 2 == 1]
    return f"{odd[0]}\n" if len(odd) == 1 else "\n"
