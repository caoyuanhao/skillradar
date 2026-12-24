def brute(inp):
    nums = list(map(int, inp.split()))
    n, d = nums[0], nums[1]
    p = nums[2:2 + n]
    cnt = 0
    for day in range(1, d + 1):
        if all(day % x == 0 for x in p):
            cnt += 1
    return f"{cnt}\n"
