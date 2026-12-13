def tests(rng):
    out = []
    def case(n, ops):
        out.append(f"{n} {len(ops)}\n" + "".join(o + "\n" for o in ops))
    def rand_ops(n, q, pu):
        ops = []
        for _ in range(q):
            t = rng.random()
            if t < pu: ops.append(f"U {rng.randint(1, n)} {rng.randint(1, n)}")
            elif t < 0.95: ops.append(f"Q {rng.randint(1, n)} {rng.randint(1, n)}")
            else: ops.append("C")
        return ops + ["C"]
    case(1, ["C", "Q 1 1", "U 1 1", "C"])
    for n, q in ((10, 30), (1000, 3000)):
        case(n, rand_ops(n, q, 0.4))
    n = q = 200_000
    chain = [f"U {i} {i + 1}" for i in range(1, n // 2)]
    case(n, chain + [f"Q 1 {n // 2}"] * (q - len(chain)))      # long chain
    case(n, rand_ops(n, q - 1, 0.5))
    n = q = 50_000
    case(n, rand_ops(n, q - 1, 0.05))
    case(n, ["C"] * q)
    return out

def solve(inp):
    lines = inp.split("\n")
    n, q = map(int, lines[0].split())
    parent = list(range(n + 1))
    def find(x):
        root = x
        while parent[root] != root: root = parent[root]
        while parent[x] != root: parent[x], x = root, parent[x]
        return root
    groups, out = n, []
    for line in lines[1:1 + q]:
        p = line.split()
        if p[0] == "C":
            out.append(str(groups)); continue
        a, b = find(int(p[1])), find(int(p[2]))
        if p[0] == "U":
            if a != b: parent[a] = b; groups -= 1
        else:
            out.append("YES" if a == b else "NO")
    return "\n".join(out) + "\n"
