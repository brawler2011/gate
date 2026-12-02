// Shared code of the adapters, which run a program of another format as a testlib jury program.
#include <cerrno>
#include <cstdio>
#include <cstdlib>
#include <fstream>
#include <sstream>
#include <string>
#include <vector>
#include <dirent.h>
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

// An ICPC feedback directory lasts the whole multi-pass test, so Gate's state file carries it from pass to pass.

// restore makes feedback/ and unpacks what the pass before saved in state.
inline void restore() {
    mkdir("feedback", 0700);
    std::ifstream in("state", std::ios::binary);
    std::string name;
    size_t size;
    while (std::getline(in, name) && in >> size && in.get() == '\n') {
        std::string data(size, '\0');
        if (name.empty() || name[0] == '/' || ("/" + name + "/").find("/../") != std::string::npos || !in.read(data.data(), size))
            quit(FAIL, "adapter: broken state");
        for (size_t i = name.find('/'); i != std::string::npos; i = name.find('/', i + 1)) mkdir(("feedback/" + name.substr(0, i)).c_str(), 0700);
        std::ofstream("feedback/" + name, std::ios::binary) << data;
    }
}

// pack appends the regular files under feedback/dir to out, named relative to feedback/.
inline void pack(std::ofstream &out, const std::string &dir) {
    DIR *d = opendir(("feedback/" + dir).c_str());
    for (dirent *e; d && (e = readdir(d));) {
        std::string name = dir + e->d_name, path = "feedback/" + name;
        struct stat st;
        if (std::string(e->d_name) == "." || std::string(e->d_name) == ".." || name.find('\n') != std::string::npos || lstat(path.c_str(), &st) != 0) continue;
        if (S_ISDIR(st.st_mode)) {
            pack(out, name + "/");
        } else if (S_ISREG(st.st_mode)) {
            std::ifstream f(path, std::ios::binary);
            std::stringstream data;
            data << f.rdbuf();
            out << name << '\n' << data.str().size() << '\n' << data.str();
        }
    }
    if (d) closedir(d);
}

// handoff gives Gate the validator's nextpass.in and saves the rest of feedback/ as state; only an accepting validator may ask
// for another pass.
inline bool handoff(int code) {
    if (access("feedback/nextpass.in", F_OK) != 0) return false;
    if (code != 42) quit(FAIL, "the validator wrote nextpass.in but exited with " + std::to_string(code));
    if (rename("feedback/nextpass.in", "nextpass.in") != 0) quit(FAIL, "adapter: cannot move nextpass.in");
    std::ofstream out("state", std::ios::binary);
    pack(out, "");
    return true;
}
