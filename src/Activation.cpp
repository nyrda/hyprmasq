#include "Activation.hpp"
#include "Hyprland.hpp"
#include "PrivateAccess.hpp"

#if HYPRMASQ_HYPRLAND >= 58
#include <hyprland/src/seat/SeatManager.hpp>
#else
#include <hyprland/src/managers/SeatManager.hpp>
#endif
#include <hyprland/src/protocols/XDGActivation.hpp>
#include <hyprland/src/protocols/core/Compositor.hpp>

#include <algorithm>
#include <utility>
#include <vector>

namespace hyprmasq::activation {
    namespace {
        // Hyprland's handlers, while the plugin's replace them.
        std::vector<std::pair<WP<CXdgActivationV1>, GetActivationToken>> tokenManagers;
        std::vector<std::pair<WP<CXdgActivationV1>, ActivateToken>>      presentManagers;
        std::vector<std::pair<WP<CXDGActivationToken>, CommitToken>>     tokens;
        TokenHandler                                                     tokenHandler   = nullptr;
        PresentHandler                                                   presentHandler = nullptr;

        void forget() {
            std::erase_if(tokenManagers, [](const auto& m) { return m.first.expired(); });
            std::erase_if(presentManagers, [](const auto& m) { return m.first.expired(); });
            std::erase_if(tokens, [](const auto& t) { return t.first.expired(); });
        }

        // The client's managers whose handler is not in list yet. Hyprland keeps a manager whose wire resource it could
        // not create.
        template <typename Handler, typename Each>
        void eachNew(wl_client* client, const std::vector<std::pair<WP<CXdgActivationV1>, Handler>>& list, Each&& each) {
            if (!PROTO::activation || !client)
                return;
            forget();
            for (const auto& manager : managersOf(*PROTO::activation))
                if (manager && manager->resource() && manager->client() == client && std::ranges::none_of(list, [&](const auto& m) { return m.first.get() == manager.get(); }))
                    each(manager);
        }

        // Tells the handler which token Hyprland's commit sent, by the newest token before and after it: Hyprland adds the
        // token it sends last, and sends none for a request that it refuses, as a second commit.
        void wrapCommit(const UP<CXDGActivationToken>& token) {
            auto& commit = commitOf(*wireOf(*token));
            tokens.emplace_back(token, commit);
            commit = [original = commit, token = WP<CXDGActivationToken>(token)](CXdgActivationTokenV1* r) {
                const uint32_t serial = token ? serialOf(*token.get()) : 0;
                // As Hyprland's commit tests it, which then spends the serial.
                const bool input  = serial && hl::seat()->serialValid(hl::seat()->seatResourceForClient(r->client()), serial, false);
                const auto before = newestSentToken(*PROTO::activation);
                original(r);
                const auto after = newestSentToken(*PROTO::activation);
                if (tokenHandler && after && after != before && after->second == r->client())
                    tokenHandler(r->client(), serial, input, after->first);
            };
        }
    }

    void onToken(TokenHandler handler) {
        tokenHandler = handler;
    }

    void onPresent(PresentHandler handler) {
        presentHandler = handler;
    }

    void watchTokens(wl_client* client) {
        eachNew(client, tokenManagers, [](const UP<CXdgActivationV1>& manager) {
            auto& getToken = getActivationTokenOf(*manager);
            tokenManagers.emplace_back(manager, getToken);
            // Hyprland's handler adds the token request it creates last, or none when it runs out of memory.
            getToken = [original = getToken](CXdgActivationV1* r, uint32_t id) {
                original(r, id);
                if (!PROTO::activation)
                    return;
                // Forgets the token requests that clients destroyed here too, since a client can keep asking for tokens
                // long after the agent's last input, when watchTokens() no longer runs.
                std::erase_if(tokens, [](const auto& t) { return t.first.expired(); });
                const auto& list = tokensOf(*PROTO::activation);
                if (list.empty() || !list.back())
                    return;
                const auto& wire = wireOf(*list.back());
                if (wire && wire->resource() && wire->client() == r->client() && wl_resource_get_id(wire->resource()) == id)
                    wrapCommit(list.back());
            };
        });
    }

    void watchPresents(wl_client* client) {
        eachNew(client, presentManagers, [](const UP<CXdgActivationV1>& manager) {
            auto& activate = activateOf(*manager);
            presentManagers.emplace_back(manager, activate);
            activate = [original = activate](CXdgActivationV1* r, const char* token, wl_resource* surface) {
                const auto resource = surface ? CWLSurfaceResource::fromResource(surface) : nullptr;
                // A token is spent once presented, as Hyprland's handler spends it, so the app cannot present it again.
                if (presentHandler && token && resource && presentHandler(token, resource)) {
                    if (PROTO::activation)
                        spendSentToken(*PROTO::activation, token);
                    return;
                }
                original(r, token, surface);
            };
        });
    }

    void shutdown() {
        for (auto& [manager, original] : tokenManagers)
            if (manager)
                getActivationTokenOf(*manager.get()) = std::move(original);
        for (auto& [manager, original] : presentManagers)
            if (manager)
                activateOf(*manager.get()) = std::move(original);
        for (auto& [token, original] : tokens)
            if (token && wireOf(*token.get()))
                commitOf(*wireOf(*token.get())) = std::move(original);
        tokenManagers.clear();
        presentManagers.clear();
        tokens.clear();
        tokenHandler   = nullptr;
        presentHandler = nullptr;
    }
}
