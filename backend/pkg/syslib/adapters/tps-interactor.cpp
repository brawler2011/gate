// Runs a TPS communication manager as a testlib interactor: input output [answer] [--scores]. The manager takes, for each solution
// copy, the path it reads from and the path it writes to (passed via GATE_PIPE_FDS), and reads the input on standard input.
// With --scores, it prints the share of the points on standard output and its message on standard error, as a CMS checker does;
// otherwise its output goes to the checker.
#include "adapter.h"

int main(int argc, char *argv[]) {
    if (argc < 3) quit(FAIL, "usage: input output [answer] [--scores]");
    bool scores = false;
    for (int i = 3; i < argc; i++) {
        if (std::string(argv[i]) == "--scores") {
            scores = true;
        }
    }
    const char *env = std::getenv("GATE_PIPE_FDS");
    if (!env || !*env) quit(FAIL, "adapter: GATE_PIPE_FDS is not set");
    std::vector<std::string> pipes;
    std::stringstream ss(env);
    for (std::string fd; std::getline(ss, fd, ',');) {
        if (fd.empty()) quit(FAIL, "adapter: invalid GATE_PIPE_FDS");
        pipes.push_back("/dev/fd/" + fd);
    }
    if (pipes.empty() || pipes.size() % 2 != 0) quit(FAIL, "adapter: invalid GATE_PIPE_FDS");
    int code = run(pipes, argv[1], argv[2]);
    std::string message = slurp("wrapped.err");
    if (code != 0) quit(FAIL, "exit code " + std::to_string(code) + ": " + message);
    message = message.substr(0, message.find('\n'));
    if (!scores) quit(OK, message);
    std::istringstream out(slurp(argv[2]));
    double share;
    if (!(out >> share) || share < 0 || share > 1) quit(FAIL, "the manager printed no share of the points from 0 to 1");
    points(share, message);
}
