#pragma once

// The plugin builds against the Hyprland release that flake.lock pins, and against Hyprland main. HYPRMASQ_HYPRLAND is
// the minor version of the headers at hand: 57 for 0.57. Hyprland main builds as the pinned release until it changes
// what the plugin uses, and then as the next minor version, which the first header it changed tells apart here. What
// differs goes through the helpers in Hyprland.hpp, or else behind #if HYPRMASQ_HYPRLAND in the file that needs it. See
// "Hyprland main" in docs/development.md.
// Hyprland main builds as 58 since it hit-tests a popup's surface tree through CPopup::surfaceAt, which replaced
// CPopup::at. src/render/SurfaceGeometry.hpp is a header that it added before that and that 0.57 lacks.
#if __has_include(<hyprland/src/render/SurfaceGeometry.hpp>)
#define HYPRMASQ_HYPRLAND 58
#else
#define HYPRMASQ_HYPRLAND 57
#endif
