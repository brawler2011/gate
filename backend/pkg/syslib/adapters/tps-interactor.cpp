// Runs a TPS communication manager as a testlib interactor: input output [answer]. The manager takes, for each solution copy,
// the path it reads from and the path it writes to; it reads the input on standard input and writes the output for the checker.
#include "adapter.h"

int main(int argc, char *argv[]) {
    if (argc < 3) quit(FAIL, "usage: input output [answer]");
    std::vector<std::string> pipes;
    for (int fd = 5; fcntl(fd, F_GETFD) != -1; fd += 2) {
        pipes.push_back("/dev/fd/" + std::to_string(fd));
        pipes.push_back("/dev/fd/" + std::to_string(fd + 1));
    }
    if (pipes.empty()) quit(FAIL, "adapter: no solution pipes, so the problem is not a communication one");
    int code = run(pipes, argv[1], argv[2]);
    if (code != 0) quit(FAIL, "exit code " + std::to_string(code) + ": " + slurp("wrapped.err"));
    quit(OK, slurp("wrapped.err"));
}
