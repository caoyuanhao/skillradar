#include <bits/stdc++.h>
using namespace std;
static long long F(long long n){
    switch(n&3){
        case 0: return n;
        case 1: return 1;
        case 2: return n+1;
        default: return 0;
    }
}
int main(){
    ios::sync_with_stdio(false);
    cin.tie(nullptr);
    int m;
    if(!(cin>>m)) return 0;
    long long res=0;
    for(int i=0;i<m;i++){
        long long l,r;
        cin>>l>>r;
        res^=F(r)^F(l-1);
    }
    cout<<res<<"\n";
    return 0;
}
