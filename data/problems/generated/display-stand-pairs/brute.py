def brute(inp):
    data = list(map(int, inp.split()))
    n, w = data[0], data[1]
    a = data[2:2 + n]
    c = 0
    for i in range(n):
        for j in range(i + 1, n):
            if a[i] + a[j] <= w:
                c += 1
    return f"{c}\n"
