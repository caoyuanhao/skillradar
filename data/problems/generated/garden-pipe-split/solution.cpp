#include <bits/stdc++.h>
using namespace std;
int main(){
    ios::sync_with_stdio(false);
    cin.tie(nullptr);
    int n;
    if(!(cin>>n)) return 0;
    vector<long long> sub(n+1);
    for(int i=1;i<=n;i++) cin>>sub[i];
    vector<int> par(n+1,0), head(n+1,0), nxt(n+1,0);
    for(int v=2;v<=n;v++){
        cin>>par[v];
        nxt[v]=head[par[v]];
        head[par[v]]=v;
    }
    vector<int> order;
    order.reserve(n);
    order.push_back(1);
    for(size_t i=0;i<order.size();i++){
        int u=order[i];
        for(int c=head[u];c;c=nxt[c]) order.push_back(c);
    }
    for(int i=(int)order.size()-1;i>=0;i--){
        int u=order[i];
        if(u!=1) sub[par[u]]+=sub[u];
    }
    long long total=sub[1];
    long long best=LLONG_MAX; int bv=-1;
    for(int v=2;v<=n;v++){
        long long d=total-2*sub[v];
        if(d<0) d=-d;
        if(d<best){best=d;bv=v;}
    }
    cout<<best<<" "<<bv<<"\n";
    return 0;
}
