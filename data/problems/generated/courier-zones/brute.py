from itertools import product

def brute(inp):
    data = list(map(int, inp.split()))
    n, k, c = data[0], data[1], data[2]
    e = [data[3 + i * k: 3 + (i + 1) * k] for i in range(n)]
    best = 0
    for choice in product(range(-1, k), repeat=n):
        cur = None
        total = 0
        for i, z in enumerate(choice):
            if z == -1:
                continue
            if cur is not None and cur != z:
                total -= c
            total += e[i][z]
            cur = z
        if total > best:
            best = total
    return f"{best}\n"
