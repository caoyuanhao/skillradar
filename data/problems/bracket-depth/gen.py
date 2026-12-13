def tests(rng):
    out = []
    def balanced(n):
        s, st = [], []
        while len(s) + len(st) < n:
            if st and (rng.random() < 0.5 or len(s) + 2 * len(st) >= n):
                s.append(")]}"["([{".index(st.pop())])
            else:
                c = rng.choice("([{"); st.append(c); s.append(c)
        while st:
            s.append(")]}"["([{".index(st.pop())])
        return "".join(s)
    for s in ("()", ")(", "{", "]", "[{}]()"):
        out.append(s + "\n")
    for n in (20, 1000, 999_998):
        out.append(balanced(n) + "\n")
    out.append("(" * 500_000 + ")" * 500_000 + "\n")             # depth 500 000
    b = list(balanced(999_998)); i = rng.randrange(len(b))
    b[i] = {"(": "[", "[": "{", "{": "(", ")": "]", "]": "}", "}": ")"}[b[i]]
    out.append("".join(b) + "\n")                                  # one wrong kind
    out.append(balanced(999_998) + "(\n")                           # left open
    out.append("()" * 499_999 + ")\n")                               # extra close
    return out

def solve(inp):
    s = inp.strip()
    match = {")": "(", "]": "[", "}": "{"}
    st, best = [], 0
    for c in s:
        if c in "([{":
            st.append(c); best = max(best, len(st))
        elif not st or st.pop() != match[c]:
            return "-1\n"
    return f"{-1 if st else best}\n"
