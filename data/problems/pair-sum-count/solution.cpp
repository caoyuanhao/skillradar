#include <bits/stdc++.h>
using namespace std;
int main() {
    ios::sync_with_stdio(false); cin.tie(nullptr);
    int n; long long k; cin >> n >> k;
    vector<long long> a(n);
    for (auto& x : a) cin >> x;
    sort(a.begin(), a.end());
    // Two pointers over the sorted weights, counting runs of equal values.
    long long count = 0;
    int i = 0, j = n - 1;
    while (i < j) {
        long long s = a[i] + a[j];
        if (s < k) { i++; continue; }
        if (s > k) { j--; continue; }
        if (a[i] == a[j]) { long long m = j - i + 1; count += m * (m - 1) / 2; break; }
        long long ci = 1, cj = 1;
        while (i + 1 < j && a[i + 1] == a[i]) { i++; ci++; }
        while (j - 1 > i && a[j - 1] == a[j]) { j--; cj++; }
        count += ci * cj; i++; j--;
    }
    cout << count << "\n";
}
