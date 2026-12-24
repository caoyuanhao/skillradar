#include <bits/stdc++.h>
using namespace std;
static int nxt_[500005][26];
static int cnt_[500005];
int main(){
    ios::sync_with_stdio(false);
    cin.tie(nullptr);
    int q;
    if(!(cin>>q)) return 0;
    int nodes = 1;
    long long total = 0;
    string op, s;
    string out;
    out.reserve((size_t)q * 12);
    for(int i=0;i<q;i++){
        cin>>op>>s;
        int node = 0;
        long long acc = 0;
        if(op[0]=='+'){
            for(char ch: s){
                int c = ch - 'a';
                if(!nxt_[node][c]) nxt_[node][c] = nodes++;
                node = nxt_[node][c];
                acc += cnt_[node];
                cnt_[node]++;
            }
            total += acc;
        } else {
            for(char ch: s){
                int c = ch - 'a';
                node = nxt_[node][c];
                cnt_[node]--;
                acc += cnt_[node];
            }
            total -= acc;
        }
        out += to_string(total);
        out += '\n';
    }
    fwrite(out.data(),1,out.size(),stdout);
    return 0;
}
