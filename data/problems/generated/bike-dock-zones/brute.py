def brute(inp):
    t = inp.split()
    n = int(t[0]); m = int(t[1])
    rows = t[2:2 + n]
    lab = {}
    for r in range(n):
        for c in range(m):
            if rows[r][c] != '.':
                lab[(r, c)] = r * m + c
    changed = True
    while changed:
        changed = False
        for (r, c) in list(lab.keys()):
            cur = lab[(r, c)]
            for dr, dc in ((1, 0), (-1, 0), (0, 1), (0, -1)):
                nb = (r + dr, c + dc)
                if nb in lab and lab[nb] < cur:
                    cur = lab[nb]
            if cur < lab[(r, c)]:
                lab[(r, c)] = cur
                changed = True
    sums = {}
    for (r, c), l in lab.items():
        sums[l] = sums.get(l, 0) + int(rows[r][c])
    if not sums:
        return "0 0\n"
    return f"{len(sums)} {max(sums.values())}\n"
