// Shared code of the adapters, which run a program of another format as a testlib jury program.
#include <algorithm>
#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <fstream>
#include <sstream>
#include <string>
#include <vector>
#include <dirent.h>
#include <fcntl.h>
#include <sys/stat.h>
#include <sys/syscall.h>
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

inline void close_non_stderr() {
    close(0);
    close(1);
#ifdef SYS_close_range
    if (syscall(SYS_close_range, 3U, ~0U, 0U) == 0) return;
#endif
    DIR *d = opendir("/proc/self/fd");
    if (!d) return;
    int dfd = dirfd(d);
    for (dirent *e; (e = readdir(d));) {
        int fd = std::atoi(e->d_name);
        if (fd >= 3 && fd != dfd) close(fd);
    }
    closedir(d);
}

// run starts the program whose NUL-separated command line the sandbox wrote to wrapped/cmd, adding args, and returns its exit code,
// or -1 when it did not exit. Standard input comes from in unless null; standard output goes to out unless null; standard error
// goes to wrapped.err, so that the adapter's own report comes first.
inline int run(const std::vector<std::string> &args, const char *in, const char *out) {
    std::vector<std::string> argv;
    std::ifstream cmd("wrapped/cmd", std::ios::binary);
    for (std::string arg; std::getline(cmd, arg, '\0');) argv.push_back(arg);
    if (argv.empty()) quit(FAIL, "adapter: wrapped/cmd names no program");
    argv.insert(argv.end(), args.begin(), args.end());
    pid_t pid = fork();
    if (pid < 0) quit(FAIL, "adapter: fork failed");
    if (pid == 0) {
        auto redirect = [](const char *path, int flags, int fd) {
            int f = open(path, flags, 0600);
            if (f < 0 || dup2(f, fd) < 0) _exit(127);
            if (f != fd) close(f);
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
    close_non_stderr();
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

// verdict reads an ICPC result: 42 accepts, 43 rejects, and score.txt counts against worth when worth is positive.
[[noreturn]] inline void verdict(int code, double worth) {
    std::string message = slurp("feedback/judgemessage.txt");
    if (message.empty()) message = slurp("wrapped.err");
    if (code == 43) quit(WA, message);
    if (code != 42) quit(FAIL, "exit code " + std::to_string(code) + ": " + slurp("wrapped.err"));
    std::ifstream file("feedback/score.txt");
    if (worth <= 0 || !file) quit(OK, message);
    double score;
    std::string rest;
    if (!(file >> score) || file >> rest) quit(FAIL, "score.txt holds no single number");
    if (score < 0 || score > worth) quit(FAIL, "score.txt gives " + std::to_string(score) + " of " + std::to_string(worth));
    points(score / worth, message);
}

// An ICPC feedback directory lasts the whole multi-pass test, so Gate's state file carries it from pass to pass
// as a sequence of framed entries: <relative-path>\0 <uint64 LE size> <raw bytes>.

inline void write_u64_le(std::ostream &out, uint64_t v) {
    unsigned char b[8];
    for (int i = 0; i < 8; i++) b[i] = static_cast<unsigned char>((v >> (8 * i)) & 0xFF);
    out.write(reinterpret_cast<const char *>(b), 8);
}

inline bool read_u64_le(std::istream &in, uint64_t &v) {
    unsigned char b[8];
    if (!in.read(reinterpret_cast<char *>(b), 8)) return false;
    v = 0;
    for (int i = 0; i < 8; i++) v |= static_cast<uint64_t>(b[i]) << (8 * i);
    return true;
}

inline bool copy_exact(std::istream &in, std::ostream &out, uint64_t remaining) {
    char buf[65536];
    while (remaining > 0) {
        auto chunk = static_cast<std::streamsize>(std::min<uint64_t>(remaining, sizeof(buf)));
        if (!in.read(buf, chunk)) return false;
        if (!out.write(buf, chunk)) return false;
        remaining -= static_cast<uint64_t>(chunk);
    }
    return true;
}

// restore makes feedback/ and unpacks what the pass before saved in state.
inline void restore() {
    mkdir("feedback", 0700);
    std::ifstream in("state", std::ios::binary);
    if (!in) return;
    std::string name;
    while (std::getline(in, name, '\0')) {
        uint64_t size = 0;
        if (!read_u64_le(in, size) || name.empty() || name[0] == '/' || ("/" + name + "/").find("/../") != std::string::npos)
            quit(FAIL, "adapter: broken state");
        for (size_t i = name.find('/'); i != std::string::npos; i = name.find('/', i + 1))
            mkdir(("feedback/" + name.substr(0, i)).c_str(), 0700);
        std::ofstream dst("feedback/" + name, std::ios::binary);
        if (!dst || !copy_exact(in, dst, size))
            quit(FAIL, "adapter: broken state");
    }
}

// pack appends the regular files under feedback/dir to out, named relative to feedback/.
inline void pack(std::ofstream &out, const std::string &dir) {
    DIR *d = opendir(("feedback/" + dir).c_str());
    for (dirent *e; d && (e = readdir(d));) {
        std::string name = dir + e->d_name, path = "feedback/" + name;
        struct stat st;
        if (std::string(e->d_name) == "." || std::string(e->d_name) == ".." || lstat(path.c_str(), &st) != 0) continue;
        if (S_ISDIR(st.st_mode)) {
            pack(out, name + "/");
        } else if (S_ISREG(st.st_mode)) {
            std::ifstream f(path, std::ios::binary);
            if (!f) quit(FAIL, "adapter: cannot read feedback file");
            uint64_t size = static_cast<uint64_t>(st.st_size);
            out.write(name.data(), static_cast<std::streamsize>(name.size()));
            out.put('\0');
            write_u64_le(out, size);
            if (!copy_exact(f, out, size)) quit(FAIL, "adapter: cannot pack feedback file");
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
