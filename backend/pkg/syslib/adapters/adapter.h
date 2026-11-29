// Shared code of the adapters, which run a program of another format as a testlib jury program.
#include <cerrno>
#include <cstdio>
#include <cstdlib>
#include <fstream>
#include <sstream>
#include <string>
#include <vector>
#include <fcntl.h>
#include <sys/stat.h>
#include <sys/wait.h>
#include <unistd.h>

enum { OK = 0, WA = 1, FAIL = 3, POINTS = 7 };

[[noreturn]] inline void quit(int code, const std::string &message) {
    fprintf(stderr, "%s\n", message.c_str());
    exit(code);
}

inline std::string slurp(const char *path) {
    std::ifstream f(path);
    std::stringstream s;
    s << f.rdbuf();
    std::string text = s.str();
    return text.size() > 65536 ? text.substr(0, 65536) : text;
}

// run starts the program whose command line the sandbox wrote to wrapped/cmd, adding args, and returns its exit code, or -1
// when it did not exit. Standard input comes from in unless null; standard output goes to out unless null; standard error
// goes to wrapped.err, so that the adapter's own report comes first.
inline int run(const std::vector<std::string> &args, const char *in, const char *out) {
    std::vector<std::string> argv;
    std::ifstream cmd("wrapped/cmd");
    for (std::string line; std::getline(cmd, line);) argv.push_back(line);
    if (argv.empty()) quit(FAIL, "adapter: wrapped/cmd names no program");
    argv.insert(argv.end(), args.begin(), args.end());
    pid_t pid = fork();
    if (pid < 0) quit(FAIL, "adapter: fork failed");
    if (pid == 0) {
        auto redirect = [](const char *path, int flags, int fd) {
            int f = open(path, flags, 0600);
            if (f < 0 || dup2(f, fd) < 0) _exit(127);
        };
        if (in) redirect(in, O_RDONLY, 0);
        if (out) redirect(out, O_WRONLY | O_CREAT | O_TRUNC, 1);
        redirect("wrapped.err", O_WRONLY | O_CREAT | O_TRUNC, 2);
        std::vector<char *> p;
        for (auto &a : argv) p.push_back(a.data());
        p.push_back(nullptr);
        execv(p[0], p.data());
        _exit(127);
    }
    // Pipes to the solution must close when the wrapped program closes them, so only stderr stays open here.
    long open = sysconf(_SC_OPEN_MAX);
    for (int fd = 0; fd < (open > 0 && open < 65536 ? open : 65536); fd++)
        if (fd != 2) close(fd);
    int status;
    while (waitpid(pid, &status, 0) < 0)
        if (errno != EINTR) quit(FAIL, "adapter: wait failed");
    return WIFEXITED(status) ? WEXITSTATUS(status) : -1;
}

// points reports a share of the test's points as testlib's quitp does.
[[noreturn]] inline void points(double share, const std::string &message) {
    if (share >= 1) quit(OK, message);
    if (share <= 0) quit(WA, message);
    fprintf(stderr, "points %.17g %s\n", share, message.c_str());
    exit(POINTS);
}
