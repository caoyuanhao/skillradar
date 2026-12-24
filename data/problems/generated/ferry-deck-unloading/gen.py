def _chain(rng, n):
    order = list(range(1, n + 1))
    rng.shuffle(order)
    nxt = [0] * (n + 1)
    for i in range(n - 1):
        nxt[order[i]] = order[i + 1]
    return order[0], nxt

def _fmt(n, k, head, nxt):
    return f"{n} {k}\n{head}\n{' '.join(map(str, nxt[1:]))}\n"

def _ident(n):
    nxt = [0] * (n + 1)
    for i in range(1, n):
        nxt[i] = i + 1
    return 1, nxt

def tests(rng):
    out = []
    out.append("1 1\n1\n0\n")
    h, nx = _chain(rng, 2); out.append(_fmt(2, 1, h, nx))
    h, nx = _chain(rng, 2); out.append(_fmt(2, 2, h, nx))
    h, nx = _ident(7); out.append(_fmt(7, 7, h, nx))
    h, nx = _ident(7); out.append(_fmt(7, 3, h, nx))
    h, nx = _ident(10); out.append(_fmt(10, 3, h, nx))
    h, nx = _chain(rng, 9); out.append(_fmt(9, 4, h, nx))
    h, nx = _chain(rng, 13); out.append(_fmt(13, 5, h, nx))
    for _ in range(5):
        n = rng.randint(20, 500)
        k = rng.randint(1, n)
        h, nx = _chain(rng, n); out.append(_fmt(n, k, h, nx))
    n = 1000
    h, nx = _chain(rng, n); out.append(_fmt(n, 999, h, nx))
    n = 100000
    h, nx = _chain(rng, n); out.append(_fmt(n, 1, h, nx))
    h, nx = _chain(rng, n); out.append(_fmt(n, n, h, nx))
    h, nx = _chain(rng, n); out.append(_fmt(n, 317, h, nx))
    return out

def solve(inp):
    data = inp.split()
    n, k = int(data[0]), int(data[1])
    head = int(data[2])
    nxt = [0] + [int(x) for x in data[3:3 + n]]
    order = []
    cur = head
    while cur:
        order.append(cur)
        cur = nxt[cur]
    new = []
    g = 0
    for s in range(0, n, k):
        g += 1
        block = order[s:s + k]
        if g % 2 == 1:
            block.reverse()
        new.extend(block)
    res = [0] * (n + 1)
    for i in range(n - 1):
        res[new[i]] = new[i + 1]
    res[new[-1]] = 0
    return f"{new[0]}\n{' '.join(map(str, res[1:]))}\n"

def small(rng):
    out = []
    out.append("1 1\n1\n0\n")
    for _ in range(250):
        n = rng.randint(1, 9)
        k = rng.randint(1, n)
        h, nx = _chain(rng, n)
        out.append(_fmt(n, k, h, nx))
    return out
