#include <bits/stdc++.h>
using namespace std;
int main() {
    string s; cin >> s;
    vector<char> st; st.reserve(s.size());
    size_t best = 0;
    for (char c : s) {
        if (c == '(' || c == '[' || c == '{') { st.push_back(c); best = max(best, st.size()); continue; }
        char want = c == ')' ? '(' : c == ']' ? '[' : '{';
        if (st.empty() || st.back() != want) { cout << -1 << "\n"; return 0; }
        st.pop_back();
    }
    if (!st.empty()) cout << -1 << "\n"; else cout << best << "\n";
}
