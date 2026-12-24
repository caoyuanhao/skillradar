#include <cstdio>
#include <cstdlib>
#include <vector>
#include <algorithm>
#include <string>

static std::string buf;
static size_t pos = 0;

static bool readLL(long long &out) {
    while (pos < buf.size() && (buf[pos] < '0' || buf[pos] > '9') && buf[pos] != '-') pos++;
    if (pos >= buf.size()) return false;
    bool neg = false;
    if (buf[pos] == '-') { neg = true; pos++; }
    long long v = 0;
    while (pos < buf.size() && buf[pos] >= '0' && buf[pos] <= '9') {
        v = v * 10 + (buf[pos] - '0');
        pos++;
    }
    out = neg ? -v : v;
    return true;
}

int main() {
    char tmp[1 << 16];
    size_t r;
    while ((r = fread(tmp, 1, sizeof(tmp), stdin)) > 0) buf.append(tmp, r);
    long long nn, w;
    if (!readLL(nn) || !readLL(w)) return 0;
    int n = (int)nn;
    std::vector<long long> a;
    a.reserve(n > 0 ? n : 0);
    for (int k = 0; k < n; k++) {
        long long x;
        if (!readLL(x)) break;
        a.push_back(x);
    }
    std::sort(a.begin(), a.end());
    long long cnt = 0;
    long long i = 0, j = (long long)a.size() - 1;
    while (i < j) {
        if (a[i] + a[j] <= w) {
            cnt += j - i;
            i++;
        } else {
            j--;
        }
    }
    printf("%lld\n", cnt);
    return 0;
}
