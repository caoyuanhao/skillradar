from math import gcd

def tests(rng):
    out = []
    def case(n, d, a):
        out.append(f"{n} {d}\n{' '.join(map(str, a))}\n")
    case(1, 1, [1])
    case(1, 1, [2])
    case(1, 10**18, [1])
    case(1, 10**18, [10**9])
    case(2, 10**18, [10**9, 10**9 - 1])
    case(3, 10**18, [10**9, 10**9 - 1, 10**9 - 3])
    case(2, 77, [7, 11])
    case(2, 76, [7, 11])
    case(4, 10**18, [999999937, 999999929, 2, 3])
    case(5, 10**17, [4, 6, 8, 12, 24])
    case(3, 1000, [10, 10, 10])
    # random medium
    for _ in range(4):
        n = rng.randint(1, 50)
        a = [rng.choice([1, 2, 3, 4, 5, 6, 8, 9, 10, 12]) for _ in range(n)]
        case(n, rng.randint(1, 10**18), a)
    # large: divisors of 720720
    base = 720720
    divs = [x for x in range(1, base + 1) if base % x == 0]
    n = 200000
    a = [rng.choice(divs) for _ in range(n)]
    case(n, 10**18, a)
    # large: all ones except a big one at the end
    a = [1] * (n - 1) + [999999937]
    case(n, 10**18, a)
    # large: random big values, lcm blows up early
    a = [rng.randint(1, 10**9) for _ in range(n)]
    case(n, 10**18, a)
    return out

def solve(inp):
    it = inp.split()
    n, d = int(it[0]), int(it[1])
    l = 1
    for i in range(n):
        p = int(it[2 + i])
        l = l // gcd(l, p) * p
        if l > d:
            return "0\n"
    return f"{d // l}\n"

def small(rng):
    out = []
    for _ in range(250):
        n = rng.randint(1, 5)
        d = rng.randint(1, 200)
        a = [rng.randint(1, 15) for _ in range(n)]
        out.append(f"{n} {d}\n{' '.join(map(str, a))}\n")
    out.append("1 1\n1\n")
    out.append("1 1\n2\n")
    out.append("2 12\n4 6\n")
    return out
