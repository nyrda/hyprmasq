#pragma once

#include <sys/types.h>

// The processes of one Wine prefix are one app to the clipboard: its desktop process reads and writes the clipboard for
// all of them, as an X11 client or a Wayland client of its own. Nothing in either protocol says which windows it does
// that for. What they share is the prefix's Wine server, to which every Wine process holds pipes.
namespace hyprmasq::wine {
    // Whether a process runs in Wine, from the name of its executable. Cheap.
    bool process(pid_t pid);
    // Finds the Wine server of every Wine process that runs now, for known() and together(). It reads the open files of
    // each, which takes milliseconds, so it runs on a thread of its own.
    void learn();
    // Runs learn() on a thread of its own, for a caller that cannot wait for it. Until it ends, which takes milliseconds,
    // the processes that started since the last are not known. Main thread only.
    void learnLater();
    // Waits for learnLater()'s thread. Call before the plugin unloads.
    void shutdown();
    // Whether the last learn() found the Wine server of a process.
    bool known(pid_t pid);
    // Whether the last learn() found two processes, which still run, with the same Wine server.
    bool together(pid_t a, pid_t b);
}
