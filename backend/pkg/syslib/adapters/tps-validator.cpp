// Runs a TPS validator that takes the subtask as its first argument as a testlib validator: the input on standard input,
// then [--group name].
#include "adapter.h"

int main(int argc, char *argv[]) {
    std::vector<std::string> args;
    if (argc > 2 && std::string(argv[1]) == "--group") args.push_back(argv[2]);
    int code = run(args, nullptr, nullptr);
    quit(code == 0 ? OK : WA, slurp("wrapped.err"));
}
