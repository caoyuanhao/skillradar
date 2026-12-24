def _events(rng, q, alpha, lmin, lmax, pdel):
    cur = []
    ev = []
    for _ in range(q):
        if cur and rng.random() < pdel:
            i = rng.randrange(len(cur))
            s = cur[i]
            cur[i] = cur[-1]
            cur.pop()
            ev.append(('-', s))
        else:
            L = rng.randint(lmin, lmax)
            s = ''.join(rng.choice(alpha) for _ in range(L))
            cur.append(s)
            ev.append(('+', s))
    return ev

def _mk(ev):
    return f"{len(ev)}\n" + ''.join(f"{o} {s}\n" for o, s in ev)

def tests(rng):
    out = []
    out.append(_mk([('+', 'a')]))
    out.append(_mk([('+', 'bed'), ('+', 'bean'), ('+', 'bed'), ('-', 'bed'), ('+', 'cot'), ('-', 'bean')]))
    out.append(_mk([('+', 'a'), ('+', 'a'), ('-', 'a')]))
    out.append(_mk([('+', 'a'), ('-', 'a'), ('+', 'a')]))
    out.append(_mk([('+', 'x' * 500000)]))
    out.append(_mk([('+', 'x' * 250000), ('+', 'x' * 250000)]))
    out.append(_mk([('+', 'ab' * 1000), ('+', 'ab' * 999 + 'aa'), ('+', 'b'), ('-', 'ab' * 1000), ('+', 'ab' * 1000)]))
    out.append(_mk(_events(rng, 50, 'ab', 1, 3, 0.3)))
    out.append(_mk(_events(rng, 200, 'abc', 1, 6, 0.4)))
    out.append(_mk(_events(rng, 1000, 'abcdefghijklmnopqrstuvwxyz', 1, 10, 0.3)))
    out.append(_mk(_events(rng, 3000, 'a', 1, 5, 0.45)))
    # long codes sharing a deep prefix
    cur = []
    ev = []
    for _ in range(1000):
        if cur and rng.random() < 0.3:
            i = rng.randrange(len(cur))
            s = cur[i]
            cur[i] = cur[-1]
            cur.pop()
            ev.append(('-', s))
        else:
            s = 'a' * 400 + ''.join(rng.choice('ab') for _ in range(100))
            cur.append(s)
            ev.append(('+', s))
    out.append(_mk(ev))
    # overflow: many identical codes
    out.append(_mk([('+', 'aaaaa')] * 100000))
    out.append(_mk(_events(rng, 100000, 'ab', 1, 4, 0.3)))
    out.append(_mk(_events(rng, 100000, 'abc', 1, 8, 0.4)))
    return out

def solve(inp):
    data = inp.split()
    q = int(data[0])
    child = {}
    cnt = [0]
    total = 0
    res = []
    p = 1
    for _ in range(q):
        op = data[p]
        s = data[p + 1]
        p += 2
        node = 0
        acc = 0
        if op == '+':
            for ch in s:
                key = node * 32 + (ord(ch) - 97)
                nx = child.get(key)
                if nx is None:
                    nx = len(cnt)
                    cnt.append(0)
                    child[key] = nx
                node = nx
                acc += cnt[node]
                cnt[node] += 1
            total += acc
        else:
            for ch in s:
                node = child[node * 32 + (ord(ch) - 97)]
                cnt[node] -= 1
                acc += cnt[node]
            total -= acc
        res.append(str(total))
    return '\n'.join(res) + '\n'

def small(rng):
    out = []
    out.append(_mk([('+', 'a')]))
    out.append(_mk([('+', 'a'), ('+', 'a'), ('-', 'a')]))
    out.append(_mk([('+', 'abc'), ('+', 'abd'), ('-', 'abc'), ('-', 'abd')]))
    for _ in range(250):
        q = rng.randint(1, 10)
        alpha = rng.choice(['a', 'ab', 'abc'])
        out.append(_mk(_events(rng, q, alpha, 1, 4, 0.4)))
    return out
