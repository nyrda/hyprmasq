#pragma once

// The focus state of Hyprland's seat manager, which Hyprland main keeps private behind a getter since it routes every
// change of it through the seat manager's own methods. The plugin only reads it.
#include "Hyprland.hpp"

#if HYPRMASQ_HYPRLAND >= 58
#include <hyprland/src/seat/SeatManager.hpp>
#else
#include <hyprland/src/managers/SeatManager.hpp>
#endif

namespace hyprmasq::hl {
    inline const auto& seatState(const CSeatManager& seat) {
#if HYPRMASQ_HYPRLAND >= 58
        return seat.state();
#else
        return seat.m_state;
#endif
    }

    inline const auto& seatState() {
        return seatState(*seat());
    }
}
