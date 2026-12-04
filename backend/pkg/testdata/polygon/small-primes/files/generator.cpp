#include <bits/stdc++.h>
using namespace std;
#include "testlib.h"

int main(int argc, char *argv[]) {
	
	registerGen(argc, argv, 1);
	
	int subtask = atoi(argv[1]);
	int Q;
	long long maxV;
	
	if (subtask == 1) Q = 1000, maxV = 1000;
	else if (subtask == 2) Q = 100000, maxV = 1000000;
	else Q = 100000, maxV = (long long)(1e18);
	
	printf("%d\n", Q);
	
	for (int i = 1; i <= Q; i++) {
		long long L = rnd.next(1ll, maxV);
		long long R = rnd.next(1ll, maxV);
		if (L > R) swap(L, R);
		printf("%lld %lld\n", L, R);
	}
	
	return 0;
}
