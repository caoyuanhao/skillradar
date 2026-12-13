def tests(rng):
    out = []
    def case(t, coins):
        out.append(f"{len(coins)} {t}\n{' '.join(map(str, coins))}\n")
    case(7, [8])
    case(1, [1])
    for n, t in ((3, 20), (10, 500), (30, 5000)):
        case(t, rng.sample(range(1, t + 1), n))
    case(100_000, list(range(1, 101)))                      # huge counts: modulo matters
    case(100_000, rng.sample(range(1, 100_001), 100))
    case(99_999, [2 * k for k in range(1, 101)])            # odd fare, even coins: 0
    return out

def solve(inp):
    data = list(map(int, inp.split()))
    n, t, coins = data[0], data[1], data[2:]
    mod = 1_000_000_007
    dp = [0] * (t + 1)
    dp[0] = 1
    for c in coins:
        for v in range(c, t + 1):
            dp[v] = (dp[v] + dp[v - c]) % mod
    return f"{dp[t]}\n"
