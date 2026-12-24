def _fmt(n, m, rows):
    return f"{n} {m}\n" + "\n".join(rows) + "\n"

def _rand_grid(rng, n, m, p):
    rows = []
    for _ in range(n):
        rows.append(''.join(str(rng.randint(1, 9)) if rng.random() < p else '.' for _ in range(m)))
    return rows

def tests(rng):
    out = []
    out.append(_fmt(1, 1, ['.']))
    out.append(_fmt(1, 1, ['5']))
    out.append(_fmt(3, 4, ['....', '....', '....']))
    out.append(_fmt(1, 7, ['1.2.3.4']))
    out.append(_fmt(5, 1, ['9', '9', '.', '9', '9']))
    out.append(_fmt(4, 4, ['9.9.', '.9.9', '9.9.', '.9.9']))
    for _ in range(4):
        n = rng.randint(5, 60); m = rng.randint(5, 60)
        out.append(_fmt(n, m, _rand_grid(rng, n, m, rng.choice([0.3, 0.5, 0.6, 0.8]))))
    n = m = 200
    out.append(_fmt(n, m, _rand_grid(rng, n, m, 0.59)))
    N = 700
    # all 9s: one huge zone, max total
    out.append(_fmt(N, N, ['9' * N] * N))
    # checkerboard: many tiny zones
    rows = [''.join('9' if (r + c) % 2 == 0 else '.' for c in range(N)) for r in range(N)]
    out.append(_fmt(N, N, rows))
    # snake: very deep path
    rows = []
    for r in range(N):
        if r % 2 == 0:
            rows.append(''.join(str(rng.randint(1, 9)) for _ in range(N)))
        elif r % 4 == 1:
            rows.append('.' * (N - 1) + str(rng.randint(1, 9)))
        else:
            rows.append(str(rng.randint(1, 9)) + '.' * (N - 1))
    out.append(_fmt(N, N, rows))
    out.append(_fmt(N, N, _rand_grid(rng, N, N, 0.6)))
    return out

def solve(inp):
    t = inp.split()
    n = int(t[0]); m = int(t[1])
    g = ''.join(t[2:2 + n])
    N = n * m
    vals = [0 if ch == '.' else ord(ch) - 48 for ch in g]
    seen = bytearray(1 if ch == '.' else 0 for ch in g)
    zones = 0
    best = 0
    for s in range(N):
        if seen[s]:
            continue
        seen[s] = 1
        zones += 1
        tot = 0
        st = [s]
        while st:
            i = st.pop()
            tot += vals[i]
            c = i % m
            j = i - m
            if j >= 0 and not seen[j]:
                seen[j] = 1; st.append(j)
            j = i + m
            if j < N and not seen[j]:
                seen[j] = 1; st.append(j)
            if c > 0 and not seen[i - 1]:
                seen[i - 1] = 1; st.append(i - 1)
            if c < m - 1 and not seen[i + 1]:
                seen[i + 1] = 1; st.append(i + 1)
        if tot > best:
            best = tot
    return f"{zones} {best}\n"

def small(rng):
    out = []
    out.append(_fmt(1, 1, ['.']))
    out.append(_fmt(1, 1, ['1']))
    out.append(_fmt(2, 2, ['99', '99']))
    for _ in range(250):
        n = rng.randint(1, 6); m = rng.randint(1, 6)
        out.append(_fmt(n, m, _rand_grid(rng, n, m, rng.random())))
    return out
