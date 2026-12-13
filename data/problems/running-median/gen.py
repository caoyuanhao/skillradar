def tests(rng):
    out = []
    def case(a):
        out.append(f"{len(a)}\n{' '.join(map(str, a))}\n")
    case([-7])
    case([3, 3])
    for n in (10, 1000):
        case([rng.randint(-50, 50) for _ in range(n)])
    n = 50_000
    case(list(range(n)))
    case(list(range(n, 0, -1)))
    n = 200_000
    case([rng.randint(-10**9, 10**9) for _ in range(n)])
    case([rng.choice((-10**9, 0, 10**9)) for _ in range(n)])
    return out

def solve(inp):
    import heapq
    data = list(map(int, inp.split()))
    lo, hi, out = [], [], []          # lo: max-heap (negated), hi: min-heap
    for x in data[1:]:
        if not lo or x <= -lo[0]: heapq.heappush(lo, -x)
        else: heapq.heappush(hi, x)
        if len(lo) > len(hi) + 1: heapq.heappush(hi, -heapq.heappop(lo))
        elif len(hi) > len(lo): heapq.heappush(lo, -heapq.heappop(hi))
        out.append(str(-lo[0]))
    return "\n".join(out) + "\n"
