#include <cstdio>
#include <vector>

static char buf[1 << 16];
static int bufLen = 0, bufPos = 0;
static inline int readChar() {
    if (bufPos == bufLen) {
        bufLen = (int)fread(buf, 1, sizeof(buf), stdin);
        bufPos = 0;
        if (bufLen <= 0) return -1;
    }
    return buf[bufPos++];
}
static inline long long readInt() {
    int ch = readChar();
    while (ch != '-' && (ch < '0' || ch > '9')) ch = readChar();
    bool neg = false;
    if (ch == '-') { neg = true; ch = readChar(); }
    long long x = 0;
    while (ch >= '0' && ch <= '9') { x = x * 10 + (ch - '0'); ch = readChar(); }
    return neg ? -x : x;
}

int main() {
    long long n = readInt();
    long long k = readInt();
    long long c = readInt();
    const long long NEG = -(1LL << 62);
    std::vector<long long> dp(k, NEG);
    for (long long i = 0; i < n; i++) {
        long long m = NEG;
        for (long long z = 0; z < k; z++) if (dp[z] > m) m = dp[z];
        long long base = m - c;
        if (base < 0) base = 0;
        for (long long z = 0; z < k; z++) {
            long long v = readInt();
            long long d = dp[z];
            long long b = d > base ? d : base;
            long long w = b + v;
            if (w > d) dp[z] = w;
        }
    }
    long long ans = 0;
    for (long long z = 0; z < k; z++) if (dp[z] > ans) ans = dp[z];
    printf("%lld\n", ans);
    return 0;
}
