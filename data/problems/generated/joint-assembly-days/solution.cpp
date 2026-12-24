#include <bits/stdc++.h>
using namespace std;
int main(){
    ios::sync_with_stdio(false);
    cin.tie(nullptr);
    int n; long long D;
    cin >> n >> D;
    vector<long long> p(n);
    for (auto &x : p) cin >> x;
    long long L = 1;
    for (int i = 0; i < n; i++) {
        long long g = std::gcd(L, p[i]);
        __int128 nl = (__int128)(L / g) * p[i];
        if (nl > (__int128)D) { cout << 0 << "\n"; return 0; }
        L = (long long)nl;
    }
    cout << D / L << "\n";
    return 0;
}
