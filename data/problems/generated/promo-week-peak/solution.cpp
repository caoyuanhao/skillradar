#include <bits/stdc++.h>
using namespace std;
int main(){
    ios::sync_with_stdio(false);
    cin.tie(nullptr);
    int n, k;
    if (!(cin >> n >> k)) return 0;
    vector<long long> a(n);
    for (auto &x : a) cin >> x;
    long long cur = 0;
    for (int i = 0; i < k; i++) cur += a[i];
    long long best = cur;
    int start = 1;
    for (int i = k; i < n; i++) {
        cur += a[i] - a[i - k];
        if (cur > best) {
            best = cur;
            start = i - k + 2;
        }
    }
    cout << best << ' ' << start << '\n';
    return 0;
}
