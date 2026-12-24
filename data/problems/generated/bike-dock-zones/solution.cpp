#include <bits/stdc++.h>
using namespace std;
int main(){
    ios::sync_with_stdio(false);cin.tie(nullptr);
    int n,m;
    if(!(cin>>n>>m))return 0;
    string g;g.reserve((size_t)n*m);
    for(int r=0;r<n;r++){string s;cin>>s;g+=s;}
    int N=n*m;
    vector<char> seen(N,0);
    for(int i=0;i<N;i++) if(g[i]=='.') seen[i]=1;
    vector<int> st;st.reserve(N);
    long long zones=0,best=0;
    for(int s=0;s<N;s++){
        if(seen[s])continue;
        seen[s]=1;zones++;
        long long tot=0;
        st.clear();st.push_back(s);
        while(!st.empty()){
            int i=st.back();st.pop_back();
            tot+=g[i]-'0';
            int c=i%m;
            int j=i-m;
            if(j>=0&&!seen[j]){seen[j]=1;st.push_back(j);}
            j=i+m;
            if(j<N&&!seen[j]){seen[j]=1;st.push_back(j);}
            if(c>0&&!seen[i-1]){seen[i-1]=1;st.push_back(i-1);}
            if(c<m-1&&!seen[i+1]){seen[i+1]=1;st.push_back(i+1);}
        }
        best=max(best,tot);
    }
    cout<<zones<<" "<<best<<"\n";
    return 0;
}
