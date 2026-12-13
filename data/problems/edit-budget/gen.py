def tests(rng):
    out = []
    def word(n, alphabet="abcdefghijklmnopqrstuvwxyz"):
        return "".join(rng.choice(alphabet) for _ in range(n))
    def case(s, t):
        out.append(f"{s}\n{t}\n")
    case("a", "a")
    case("a", "b")
    for n in (8, 60, 400):
        case(word(n, "ab"), word(rng.randint(1, n), "ab"))
    case("a" * 2000, "b" * 2000)
    s = word(2000)
    t = list(s)
    for _ in range(150):
        t[rng.randrange(len(t))] = rng.choice("xyz")
    case(s, "".join(t))
    case(word(2000, "abc"), word(1500, "abc"))
    case(word(1), word(2000))
    return out

def solve(inp):
    s, t = inp.split()[:2]
    prev = list(range(len(t) + 1))
    for i, a in enumerate(s, 1):
        cur = [i] + [0] * len(t)
        for j, b in enumerate(t, 1):
            cur[j] = min(prev[j] + 1, cur[j - 1] + 1, prev[j - 1] + (a != b))
        prev = cur
    return f"{prev[-1]}\n"
