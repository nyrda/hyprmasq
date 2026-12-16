#include "Wine.hpp"
#include "Process.hpp"

#include <array>
#include <cctype>
#include <cstdlib>
#include <format>
#include <map>
#include <memory>
#include <mutex>
#include <optional>
#include <set>
#include <string>
#include <utility>
#include <vector>

#include <dirent.h>
#include <unistd.h>

namespace hyprmasq::wine {
    namespace {
        struct SProcess {
            unsigned long long started = 0; // tells it from a later process with its pid
            pid_t              server  = 0;
        };
        std::mutex                mutex; // learn() runs on other threads
        std::map<pid_t, SProcess> processes;

        // What a link of /proc names, or "". The kernel answers without the process, unlike for its environment.
        std::string target(const std::string& path) {
            std::array<char, 4096> name{};
            const auto             n = readlink(path.c_str(), name.data(), name.size());
            return n > 0 ? std::string{name.data(), static_cast<size_t>(n)} : std::string{};
        }

        std::string executable(pid_t pid) {
            const auto path = target(std::format("/proc/{}/exe", pid));
            return path.substr(path.rfind('/') + 1);
        }

        std::vector<std::string> entries(const std::string& path) {
            std::vector<std::string>                  names;
            const std::unique_ptr<DIR, int (*)(DIR*)> dir{opendir(path.c_str()), &closedir};
            while (const auto* entry = dir ? readdir(dir.get()) : nullptr) {
                if (std::isdigit(static_cast<unsigned char>(entry->d_name[0])))
                    names.emplace_back(entry->d_name);
            }
            return names;
        }

        // The pipes that a process has open, as "pipe:[INODE]".
        std::set<std::string> pipes(pid_t pid) {
            std::set<std::string> found;
            const auto            path = std::format("/proc/{}/fd", pid);
            for (const auto& fd : entries(path)) {
                if (auto name = target(path + "/" + fd); name.starts_with("pipe:"))
                    found.insert(std::move(name));
            }
            return found;
        }

        bool server(const std::string& name) {
            return name.starts_with("wineserver");
        }

        // Wine's loaders are wine, wine64 and these with -preloader, also behind a wrapper of NixOS as .wine-wrapped.
        bool loader(const std::string& name) {
            return name.contains("wine") && !server(name);
        }

        std::optional<SProcess> find(pid_t pid) {
            const std::lock_guard lock{mutex};
            const auto            it = processes.find(pid);
            return it == processes.end() ? std::nullopt : std::optional{it->second};
        }
    }

    bool process(pid_t pid) {
        return pid > 0 && loader(executable(pid));
    }

    void learn() {
        std::map<std::string, pid_t> serverOf; // by pipe
        std::vector<pid_t>           clients;
        for (const auto& entry : entries("/proc")) {
            const auto pid  = static_cast<pid_t>(std::atoi(entry.c_str()));
            const auto name = executable(pid);
            if (server(name)) {
                for (const auto& pipe : pipes(pid))
                    serverOf.emplace(pipe, pid);
            } else if (loader(name))
                clients.push_back(pid);
        }
        std::map<pid_t, SProcess> found;
        for (const auto pid : clients) {
            const auto started = process::started(pid);
            for (const auto& pipe : pipes(pid)) {
                if (const auto it = serverOf.find(pipe); started && it != serverOf.end()) {
                    found[pid] = {.started = *started, .server = it->second};
                    break;
                }
            }
        }
        const std::lock_guard lock{mutex};
        processes = std::move(found);
    }

    bool known(pid_t pid) {
        return find(pid).has_value();
    }

    bool together(pid_t a, pid_t b) {
        const auto first = find(a), second = find(b);
        return first && second && first->server == second->server && process::started(a) == first->started && process::started(b) == second->started;
    }
}
