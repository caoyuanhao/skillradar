#include <bits/stdc++.h>
using namespace std;
int main() {
    ios::sync_with_stdio(false); cin.tie(nullptr);
    int n, m; cin >> n >> m;
    vector<long long> a(n);
    long long lo = 0, hi = 0;
    for (auto& x : a) { cin >> x; lo = max(lo, x); hi += x; }
    auto fits = [&](long long cap) {
        int legs = 1; long long cur = 0;
        for (long long x : a) {
            if (cur + x > cap) { if (++legs > m) return false; cur = x; } else cur += x;
        }
        return true;
    };
    while (lo < hi) { long long mid = lo + (hi - lo) / 2; if (fits(mid)) hi = mid; else lo = mid + 1; }
    cout << lo << "\n";
}
