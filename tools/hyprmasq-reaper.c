// hyprmasq-reaper: runs a command as its child and stays until the command and every process descending from it have
// exited.
//
//   hyprmasq-reaper COMMAND [ARG...]
//
// The plugin starts the command of a launch through it. As the subreaper of the command's processes, it becomes the
// parent of every one whose own parent exits, as the GUI of an app whose launcher forks it away and exits, so the
// plugin still finds the launch among the parents of each window's process. Its exit status is the command's, or 128
// plus the number of the signal that ended the command. When the kernel refuses to make it a subreaper, it runs the
// command all the same; when it cannot fork, it executes the command in its place.
//
// The plugin cannot wait for it, since Hyprland has the kernel reap its children. So when HYPRMASQ_STATUS_FD names an
// open file descriptor, a pipe of the plugin's, it writes its exit status there as one byte before it exits. The command
// gets neither the variable nor the descriptor.

#define _GNU_SOURCE

#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/prctl.h>
#include <sys/wait.h>
#include <unistd.h>

int main(int argc, char** argv) {
    if (argc < 2) {
        fprintf(stderr, "usage: hyprmasq-reaper COMMAND [ARG...]\n");
        return 2;
    }
    const char* const status_fd = getenv("HYPRMASQ_STATUS_FD");
    const int         report    = status_fd ? atoi(status_fd) : -1;
    unsetenv("HYPRMASQ_STATUS_FD");
    if (report > STDERR_FILENO)
        fcntl(report, F_SETFD, FD_CLOEXEC);
    if (prctl(PR_SET_CHILD_SUBREAPER, 1) != 0)
        perror("hyprmasq-reaper: cannot become a subreaper");
    const pid_t child = fork();
    if (child <= 0) {
        if (child < 0)
            perror("hyprmasq-reaper: cannot fork");
        execvp(argv[1], argv + 1);
        fprintf(stderr, "hyprmasq-reaper: cannot execute %s: %m\n", argv[1]);
        _exit(127);
    }
    // Reaps the command and the orphans that the kernel gives it, until it has no child left.
    int result = 0;
    for (;;) {
        int         status = 0;
        const pid_t pid    = waitpid(-1, &status, 0);
        if (pid < 0) {
            if (errno == EINTR)
                continue;
            break;
        }
        if (pid == child)
            result = WIFEXITED(status) ? WEXITSTATUS(status) : 128 + WTERMSIG(status);
    }
    if (report > STDERR_FILENO) {
        const unsigned char byte = (unsigned char)result;
        signal(SIGPIPE, SIG_IGN); // the plugin may have been unloaded
        if (write(report, &byte, 1) != 1)
            perror("hyprmasq-reaper: cannot report the exit status");
    }
    return result;
}
