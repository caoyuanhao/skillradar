#include <bits/stdc++.h>
using namespace std;
int main() {
    ios::sync_with_stdio(false); cin.tie(nullptr);
    int n; long long k; cin >> n >> k;
    vector<long long> a(n);
    for (auto& x : a) cin >> x;
    // multiset window: an independent approach from the deque reference.
    multiset<long long> w;
    int best = 0, left = 0;
    for (int right = 0; right < n; right++) {
        w.insert(a[right]);
        while (*w.rbegin() - *w.begin() > k) w.erase(w.find(a[left++]));
        best = max(best, right - left + 1);
    }
    cout << best << "\n";
}
