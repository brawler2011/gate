// Runs an ICPC input validator as a testlib validator: the input on standard input, then [--group name] [flags...].
#include "adapter.h"

int main(int argc, char *argv[]) {
    int first = argc > 2 && std::string(argv[1]) == "--group" ? 3 : 1;
    int code = run(std::vector<std::string>(argv + first, argv + argc), nullptr, nullptr);
    std::string message = slurp("wrapped.err");
    if (code == 42) quit(OK, message);
    if (code == 43) quit(WA, message);
    quit(FAIL, "exit code " + std::to_string(code) + ": " + message);
}
