#define _USE_MATH_DEFINES 1
#include <bits/stdc++.h>
#include <ext/pb_ds/assoc_container.hpp>
#include <ext/pb_ds/tree_policy.hpp>
using namespace std;
using namespace __gnu_pbds;
#define MOD 1000000007ll
#define INF 2000000000000000000ll
#define EPS 1e-9

#define getchar_unlocked _getchar_nolock
#define putchar_unlocked _putchar_nolock

typedef long long           ll;
typedef long double         ld;
typedef pair <ll,ll>        pl;
typedef tuple <ll,ll,ll>    tl;
typedef tuple <ll,ll,ll,ll> ql;

vector <ll> primes({2, 3, 5, 7});
vector <ll> vals;
ll Q, L, R;

void recurse(ll n, ll f) {
	vals.push_back(n);
	for (ll i = f; i < (ll)primes.size(); i++) {
		if (n <= (ll)(1e18) / primes[i]) recurse(n * primes[i], i);
	}
}

int main() {

	ios_base::sync_with_stdio(0);
	cin.tie(0);
	cout.tie(0);
	
	recurse(1, 0);
	sort(vals.begin(), vals.end());
	
	cin >> Q;
	
	for (ll q = 1; q <= Q; q++) {
		cin >> L >> R;
		auto it1 = lower_bound(vals.begin(), vals.end(), L);
		auto it2 = upper_bound(vals.begin(), vals.end(), R);
		cout << it2 - it1 << "\n";
	}
	
    return 0;
}














