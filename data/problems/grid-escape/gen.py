def tests(rng):
    out = []
    def case(g):
        out.append(f"{len(g)} {len(g[0])}\n" + "".join(row + "\n" for row in g))
    def place(r, c, density):
        cells = [[("#" if rng.random() < density else ".") for _ in range(c)] for _ in range(r)]
        cells[0][0] = "S"; cells[r - 1][c - 1] = "E"
        return ["".join(row) for row in cells]
    case(["SE"])
    case(["S", "#", "E"])
    for r, c, d in ((5, 5, 0.2), (30, 40, 0.3), (200, 200, 0.35)):
        case(place(r, c, d))
    n = 1000
    case(place(n, n, 0.0))                                    # open floor: 1998 steps
    case(place(n, n, 0.3))
    # Serpentine corridor: the path visits about half of all cells.
    g = []
    for i in range(n):
        if i % 2 == 0:
            g.append("." * n)
        else:
            gap = n - 1 if (i // 2) % 2 == 0 else 0
            g.append("".join("." if j == gap else "#" for j in range(n)))
    g[0] = "S" + g[0][1:]; g[-1] = g[-1][:-1] + "E"
    case(g)
    g = ["." * n for _ in range(n)]
    g[n // 2] = "#" * n                                       # wall across: unreachable
    g[0] = "S" + g[0][1:]; g[-1] = g[-1][:-1] + "E"
    case(g)
    return out

def solve(inp):
    lines = inp.split("\n")
    r, c = map(int, lines[0].split())
    grid = "".join(lines[1:1 + r])
    s, e = grid.index("S"), grid.index("E")
    dist = [-1] * (r * c)
    dist[s] = 0
    frontier = [s]
    while frontier:
        nxt = []
        for v in frontier:
            if v == e:
                return f"{dist[v]}\n"
            y, x = divmod(v, c)
            for ny, nx in ((y - 1, x), (y + 1, x), (y, x - 1), (y, x + 1)):
                if 0 <= ny < r and 0 <= nx < c:
                    w = ny * c + nx
                    if dist[w] < 0 and grid[w] != "#":
                        dist[w] = dist[v] + 1; nxt.append(w)
        frontier = nxt
    return "-1\n"
