// Runs a TPS communication manager as a testlib interactor: input output [answer] [scores]. The manager takes, for each solution
// copy, the path it reads from and the path it writes to, and reads the input on standard input. With scores, it prints the share
// of the points on standard output and its message on standard error, as a CMS checker does; otherwise its output goes to the checker.
#include "adapter.h"

int main(int argc, char *argv[]) {
    if (argc < 3) quit(FAIL, "usage: input output [answer] [scores]");
    // The build runs the main solution before any answer exists, so scores may come third.
    bool scores = std::string(argv[argc - 1]) == "scores";
    std::vector<std::string> pipes;
    for (int fd = 5; fcntl(fd, F_GETFD) != -1; fd += 2) {
        pipes.push_back("/dev/fd/" + std::to_string(fd));
        pipes.push_back("/dev/fd/" + std::to_string(fd + 1));
    }
    if (pipes.empty()) quit(FAIL, "adapter: no solution pipes, so the problem is not a communication one");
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
