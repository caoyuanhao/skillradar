#include <bits/stdc++.h>
using namespace std;
int main() {
    ios::sync_with_stdio(false); cin.tie(nullptr);
    int n; cin >> n;
    vector<long long> s(n), e(n);
    for (int i = 0; i < n; i++) cin >> s[i] >> e[i];
    sort(s.begin(), s.end()); sort(e.begin(), e.end());
    // Walk starts in order; ends at or before a start free a slot first.
    int best = 0, running = 0, j = 0;
    for (int i = 0; i < n; i++) {
        while (j < n && e[j] <= s[i]) { j++; running--; }
        running++; best = max(best, running);
    }
    cout << best << "\n";
}
