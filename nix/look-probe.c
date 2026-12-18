// VM fixture: a Wayland toplevel that asks for a pointer lock as a game or a browser does, and logs the pointer's
// motion, its relative motion and what becomes of the lock.
//
//   hyprmasq-look-probe TITLE MODE [BUTTON]
//
// It shows a toplevel TITLE in a gray shm buffer of the size of each configure, 320×240 when the compositor leaves it
// the choice, and MODE says when it asks for a lock:
//
//   free   Never. It has a relative pointer from the start, as an app that turns its view by a drag.
//   small  As free, with a buffer that stays 320×240, so that its surface is smaller than a window that the compositor
//          tiles.
//   hold   While BUTTON, an evdev code, 272 by default, is held, as a game that turns its camera while a mouse button
//          is down: a lock of the persistent lifetime from the press, which it destroys at the release. It has a
//          relative pointer from the start.
//   click  On the release of any button, as a browser does when a page asks for the pointer lock in a click: a lock of
//          the one-shot lifetime. It makes its relative pointer only once the compositor grants the lock, as Chromium
//          does, and destroys both when the lock ends or Escape is pressed.
//   boot   As it starts, before any input, as a game does that has a menu at its start: a lock of the persistent
//          lifetime, which it destroys at the release of the first button. It has a relative pointer from the start.
//   twins  As it starts, as boot, and keeps it. It also shows a second toplevel, TITLE-twin, of the same connection,
//          which asks for no lock.
//   game   As it starts, as boot, and keeps it until Escape is pressed, as a game that then shows its menu. It draws all
//          of itself anew at every frame callback, each frame in another gray than the one before, as a game that never
//          stops drawing.
//
// It logs, without timestamps, "pointer enter", with " X Y" in boot and twins mode, and "pointer leave", as "pointer
// enter twin" and "pointer leave twin" and "twin motion X Y" for the second toplevel, "motion X Y", "button CODE STATE", "key CODE
// STATE", "relative DX DY" with the motion that is not accelerated, "lock requested", "locked", "unlocked" and "lock
// destroyed".
#define _GNU_SOURCE
#include <wayland-client.h>
#include "xdg-shell-client-protocol.h"
#include "relative-pointer-unstable-v1-client-protocol.h"
#include "pointer-constraints-unstable-v1-client-protocol.h"
#include "probe-common.h"
#include <linux/input-event-codes.h>

#define GRAY 0xff606060

enum mode {
    MODE_FREE,
    MODE_SMALL,
    MODE_HOLD,
    MODE_CLICK,
    MODE_BOOT,
    MODE_TWINS,
    MODE_GAME,
};

static struct wl_display*                      display;
static struct wl_compositor*                   compositor;
static struct wl_shm*                          shm;
static struct wl_seat*                         seat;
static struct xdg_wm_base*                     wm;
static struct zwp_relative_pointer_manager_v1* relative_manager;
static struct zwp_pointer_constraints_v1*      constraints;
static struct wl_surface*                      surface;
static struct wl_surface*                      twin;
static bool                                    on_twin;
static struct zwp_relative_pointer_v1*         relative;
static struct zwp_locked_pointer_v1*           lock;
static enum mode                               mode;
static uint32_t                                hold_button = BTN_LEFT;

static void relative_motion(void* data, struct zwp_relative_pointer_v1* r, uint32_t hi, uint32_t lo, wl_fixed_t dx, wl_fixed_t dy, wl_fixed_t dx_unaccel, wl_fixed_t dy_unaccel) {
    say("relative %.10g %.10g", wl_fixed_to_double(dx_unaccel), wl_fixed_to_double(dy_unaccel));
}
static const struct zwp_relative_pointer_v1_listener relative_listener = {.relative_motion = relative_motion};

static struct seat_input                             seat_input;

static void listen_relative(void) {
    if (relative || !seat_input.pointer)
        return;
    relative = zwp_relative_pointer_manager_v1_get_relative_pointer(relative_manager, seat_input.pointer);
    zwp_relative_pointer_v1_add_listener(relative, &relative_listener, NULL);
}

static void end_lock(void) {
    if (!lock)
        return;
    zwp_locked_pointer_v1_destroy(lock);
    lock = NULL;
    say("lock destroyed");
    if (mode == MODE_CLICK && relative) {
        zwp_relative_pointer_v1_destroy(relative);
        relative = NULL;
    }
}

static void lock_locked(void* data, struct zwp_locked_pointer_v1* l) {
    say("locked");
    if (mode == MODE_CLICK)
        listen_relative();
}
static void lock_unlocked(void* data, struct zwp_locked_pointer_v1* l) {
    say("unlocked");
    // A lock of the one-shot lifetime is over, and a browser tells its page so.
    if (mode == MODE_CLICK)
        end_lock();
}
static const struct zwp_locked_pointer_v1_listener lock_listener = {.locked = lock_locked, .unlocked = lock_unlocked};

static void request_lock(uint32_t lifetime) {
    if (lock)
        return;
    lock = zwp_pointer_constraints_v1_lock_pointer(constraints, surface, seat_input.pointer, NULL, lifetime);
    zwp_locked_pointer_v1_add_listener(lock, &lock_listener, NULL);
    say("lock requested");
}

static void pointer_enter(void* data, struct wl_pointer* p, uint32_t serial, struct wl_surface* s, wl_fixed_t x, wl_fixed_t y) {
    on_twin = s && s == twin;
    if (on_twin)
        say("pointer enter twin");
    else if (mode == MODE_BOOT || mode == MODE_TWINS)
        say("pointer enter %g %g", wl_fixed_to_double(x), wl_fixed_to_double(y));
    else
        say("pointer enter");
}
static void pointer_leave(void* data, struct wl_pointer* p, uint32_t serial, struct wl_surface* s) {
    if (s && s == twin)
        say("pointer leave twin");
    else
        say("pointer leave");
    on_twin = false;
}
static void pointer_motion(void* data, struct wl_pointer* p, uint32_t time, wl_fixed_t x, wl_fixed_t y) {
    if (on_twin)
        say("twin motion %g %g", wl_fixed_to_double(x), wl_fixed_to_double(y));
    else
        say("motion %g %g", wl_fixed_to_double(x), wl_fixed_to_double(y));
}
static void pointer_button(void* data, struct wl_pointer* p, uint32_t serial, uint32_t time, uint32_t button, uint32_t state) {
    const bool pressed = state == WL_POINTER_BUTTON_STATE_PRESSED;
    say("button %u %u", button, pressed);
    if (mode == MODE_HOLD && button == hold_button) {
        if (pressed)
            request_lock(ZWP_POINTER_CONSTRAINTS_V1_LIFETIME_PERSISTENT);
        else
            end_lock();
    }
    if (mode == MODE_CLICK && !pressed)
        request_lock(ZWP_POINTER_CONSTRAINTS_V1_LIFETIME_ONESHOT);
    if (mode == MODE_BOOT && !pressed)
        end_lock();
}
static void pointer_axis(void* data, struct wl_pointer* p, uint32_t time, uint32_t axis, wl_fixed_t value) {}
static const struct wl_pointer_listener pointer_listener = {
    .enter = pointer_enter, .leave = pointer_leave, .motion = pointer_motion, .button = pointer_button, .axis = pointer_axis};

static void keyboard_keymap(void* data, struct wl_keyboard* kb, uint32_t format, int32_t fd, uint32_t size) {
    close(fd);
}
static void keyboard_enter(void* data, struct wl_keyboard* kb, uint32_t serial, struct wl_surface* s, struct wl_array* keys) {}
static void keyboard_leave(void* data, struct wl_keyboard* kb, uint32_t serial, struct wl_surface* s) {}
static void keyboard_key(void* data, struct wl_keyboard* kb, uint32_t serial, uint32_t time, uint32_t key, uint32_t state) {
    say("key %u %u", key, state);
    if ((mode == MODE_CLICK || mode == MODE_GAME) && key == KEY_ESC && state == WL_KEYBOARD_KEY_STATE_PRESSED)
        end_lock();
}
static void keyboard_modifiers(void* data, struct wl_keyboard* kb, uint32_t serial, uint32_t dep, uint32_t lat, uint32_t locked, uint32_t group) {}
static const struct wl_keyboard_listener keyboard_listener = {
    .keymap = keyboard_keymap, .enter = keyboard_enter, .leave = keyboard_leave, .key = keyboard_key, .modifiers = keyboard_modifiers};

static struct seat_input seat_input = {.pointer_listener = &pointer_listener, .keyboard_listener = &keyboard_listener};

// A toplevel's surface and the size of its last configure.
struct view {
    struct wl_surface* surface;
    int                width, height;
};

static void toplevel_configure(void* data, struct xdg_toplevel* top, int32_t w, int32_t h, struct wl_array* states) {
    struct view* v = data;
    if (mode != MODE_SMALL && w > 0 && h > 0) {
        v->width  = w;
        v->height = h;
    }
}
static void toplevel_close(void* data, struct xdg_toplevel* top) {
    exit(0);
}
static const struct xdg_toplevel_listener toplevel_listener = {.configure = toplevel_configure, .close = toplevel_close};

// Game mode: a frame in one of ten grays, 25 levels apart and never the one before, and the callback for the next.
static void game_frame(struct view* v);
static void game_frame_done(void* data, struct wl_callback* callback, uint32_t time) {
    wl_callback_destroy(callback);
    game_frame(data);
}
static const struct wl_callback_listener game_frame_listener = {.done = game_frame_done};

static void game_frame(struct view* v) {
    static uint32_t frame, shade;
    uint32_t        n = ++frame * 0x9e3779b1u;
    n ^= n >> 15;
    n *= 0x2c1b3c6du;
    n ^= n >> 12;
    shade               = (shade + 1 + n % 9) % 10;
    const uint32_t gray = 10 + 25 * shade;
    wl_surface_attach(v->surface, shm_buffer(shm, v->width, v->height, 0xff000000 | gray << 16 | gray << 8 | gray, NULL), 0, 0);
    wl_surface_damage_buffer(v->surface, 0, 0, v->width, v->height);
    wl_callback_add_listener(wl_surface_frame(v->surface), &game_frame_listener, v);
    wl_surface_commit(v->surface);
}

static void surface_configure(void* data, struct xdg_surface* xdg, uint32_t serial) {
    struct view* v = data;
    xdg_surface_ack_configure(xdg, serial);
    // The game's first configure starts its frames, which go on at the size of the last one.
    if (mode == MODE_GAME) {
        static bool started;
        if (!started)
            game_frame(v);
        started = true;
        return;
    }
    wl_surface_attach(v->surface, shm_buffer(shm, v->width, v->height, GRAY, NULL), 0, 0);
    wl_surface_damage_buffer(v->surface, 0, 0, v->width, v->height);
    wl_surface_commit(v->surface);
}
static const struct xdg_surface_listener surface_listener = {.configure = surface_configure};

static struct wl_surface* show(struct view* v, const char* title) {
    v->surface              = wl_compositor_create_surface(compositor);
    struct xdg_surface* xdg = xdg_wm_base_get_xdg_surface(wm, v->surface);
    xdg_surface_add_listener(xdg, &surface_listener, v);
    struct xdg_toplevel* toplevel = xdg_surface_get_toplevel(xdg);
    xdg_toplevel_add_listener(toplevel, &toplevel_listener, v);
    xdg_toplevel_set_title(toplevel, title);
    xdg_toplevel_set_app_id(toplevel, "hyprmasq-look-probe");
    wl_surface_commit(v->surface);
    return v->surface;
}

int main(int argc, char** argv) {
    static const char* const modes[] = {
        [MODE_FREE] = "free", [MODE_SMALL] = "small", [MODE_HOLD] = "hold", [MODE_CLICK] = "click", [MODE_BOOT] = "boot", [MODE_TWINS] = "twins", [MODE_GAME] = "game"};
    int found = -1;
    for (int i = 0; argc >= 3 && i < (int)(sizeof(modes) / sizeof(modes[0])); ++i)
        if (!strcmp(argv[2], modes[i]))
            found = i;
    if (found < 0 || argc > (found == MODE_HOLD ? 4 : 3)) {
        fprintf(stderr, "usage: hyprmasq-look-probe TITLE free|small|hold|click|boot|twins|game [BUTTON]\n");
        return 2;
    }
    mode = (enum mode)found;
    if (argc == 4)
        hold_button = (uint32_t)parse_int(argv[3], "BUTTON", BTN_MOUSE, KEY_MAX);
    say_stamped = false;
    CHECK((display = wl_display_connect(NULL)));
    const struct probe_global globals[] = {
        {.proxy = &compositor, .interface = &wl_compositor_interface, .version = 4},
        {.proxy = &shm, .interface = &wl_shm_interface, .version = 1},
        {.proxy = &seat, .interface = &wl_seat_interface, .version = 1, .listener = &seat_input_listener, .data = &seat_input},
        {.proxy = &wm, .interface = &xdg_wm_base_interface, .version = 1, .listener = &pong_listener},
        {.proxy = &relative_manager, .interface = &zwp_relative_pointer_manager_v1_interface, .version = 1},
        {.proxy = &constraints, .interface = &zwp_pointer_constraints_v1_interface, .version = 1},
        {0},
    };
    bind_globals(display, globals);
    // The seat's capabilities, and with them its pointer.
    CHECK(wl_display_roundtrip(display) >= 0);
    CHECK(seat_input.pointer);
    if (mode != MODE_CLICK)
        listen_relative();

    static struct view views[2] = {{.width = 320, .height = 240}, {.width = 320, .height = 240}};
    surface                     = show(&views[0], argv[1]);
    if (mode == MODE_TWINS) {
        char* title;
        CHECK(asprintf(&title, "%s-twin", argv[1]) > 0);
        twin = show(&views[1], title);
    }
    if (mode == MODE_BOOT || mode == MODE_TWINS || mode == MODE_GAME)
        request_lock(ZWP_POINTER_CONSTRAINTS_V1_LIFETIME_PERSISTENT);

    struct pollfd fds[1];
    while (dispatch_display(display, fds, 1, -1)) {}
    return 0;
}
