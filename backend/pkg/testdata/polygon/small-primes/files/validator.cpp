#include <bits/stdc++.h>
using namespace std;
#include "testlib.h"

int main(int argc, char** argv) {
	
	registerValidation(argc, argv);
	
	int Q = inf.readInt(1, 100000, "Q");
	inf.readEoln();
	
	for (int i = 1; i <= Q; i++) {
		long long L = inf.readLong(1, (long long)(1e18), "L_i");
		inf.readSpace();
		long long R = inf.readLong(1, (long long)(1e18), "R_i");
		inf.readEoln();
		ensure(L <= R);
	}
	
	inf.readEof();
	
	return 0;	
}
