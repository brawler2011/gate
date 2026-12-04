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
ll Q, L, R, P[1000005];

bool nice(ll x) {
	for (ll p : primes) {
		while (x % p == 0) x /= p;
	}
	return (x == 1);
}

int main() {

	ios_base::sync_with_stdio(0);
	cin.tie(0);
	cout.tie(0);
	
	cin >> Q;
	
	P[0] = 0;
	for (ll i = 1; i <= 1000000; i++) {
		P[i] = P[i - 1] + nice(i);
	}
	
	for (ll q = 1; q <= Q; q++) {
		cin >> L >> R;
		cout << P[R] - P[L - 1] << "\n";
	}
	
    return 0;
}














