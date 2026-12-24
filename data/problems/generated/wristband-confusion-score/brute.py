def brute(inp):
    lines = inp.strip().split('\n')
    q = int(lines[0])
    ward = []
    res = []
    for i in range(1, q + 1):
        op, s = lines[i].split()
        if op == '+':
            ward.append(s)
        else:
            ward.remove(s)
        tot = 0
        for a in range(len(ward)):
            for b in range(a + 1, len(ward)):
                x, y = ward[a], ward[b]
                k = 0
                while k < len(x) and k < len(y) and x[k] == y[k]:
                    k += 1
                tot += k
        res.append(str(tot))
    return '\n'.join(res) + '\n'
