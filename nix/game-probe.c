// VM fixture: a Wayland toplevel that reads its keys as a game does, from their state once a frame.
//
//   hyprmasq-game-probe TITLE FPS [game|lock|vsync]...
//
// It shows a toplevel TITLE in a shm buffer and draws all of it FPS times a second by its own clock. With "game" it gives
// its surface the content type game. With "lock" it locks the pointer until Escape is pressed, as a game that then shows
// its menu. With "vsync" it also waits for the frame callback of each frame before the next, so that it stands still on
// a hidden workspace while nothing sends it any. Before each frame it takes the events that have come, which change the state of the
// keys and buttons, and then reads that state: a press and its release that both came since the last frame leave nothing
// to read.
//
// After each frame that changed a count, it logs "CODE events E polled P" for the evdev code of the key or button: how
// often its press came as an event, and in how many frames it was down after one in which it was up.
#define _GNU_SOURCE
#include <wayland-client.h>
#include "xdg-shell-client-protocol.h"
#include "content-type-v1-client-protocol.h"
#include "pointer-constraints-unstable-v1-client-protocol.h"
#include "probe-common.h"
#include <linux/input-event-codes.h>

static struct wl_display*                 display;
static struct wl_compositor*              compositor;
static struct wl_shm*                     shm;
static struct wl_seat*                    seat;
static struct xdg_wm_base*                wm;
static struct wp_content_type_manager_v1* content_types;
static struct zwp_pointer_constraints_v1* constraints;
static struct zwp_locked_pointer_v1*      lock;
static struct wl_surface*                 surface;
static bool                               vsync, frame_due = true;
static int                                width = 320, height = 240;
static bool                               configured;

static struct {
    bool down, was_down;
    int  events, polled, told_events, told_polled;
} keys[KEY_CNT];

static void set_key(uint32_t code, bool down) {
    if (code >= KEY_CNT)
        return;
    keys[code].events += down && !keys[code].down;
    keys[code].down = down;
}

static void pointer_enter(void* data, struct wl_pointer* p, uint32_t serial, struct wl_surface* s, wl_fixed_t x, wl_fixed_t y) {}
static void pointer_leave(void* data, struct wl_pointer* p, uint32_t serial, struct wl_surface* s) {}
static void pointer_motion(void* data, struct wl_pointer* p, uint32_t time, wl_fixed_t x, wl_fixed_t y) {}
static void pointer_button(void* data, struct wl_pointer* p, uint32_t serial, uint32_t time, uint32_t button, uint32_t state) {
    set_key(button, state == WL_POINTER_BUTTON_STATE_PRESSED);
}
static void pointer_axis(void* data, struct wl_pointer* p, uint32_t time, uint32_t axis, wl_fixed_t value) {}
static const struct wl_pointer_listener pointer_listener = {
    .enter = pointer_enter, .leave = pointer_leave, .motion = pointer_motion, .button = pointer_button, .axis = pointer_axis};

static void keyboard_keymap(void* data, struct wl_keyboard* kb, uint32_t format, int32_t fd, uint32_t size) {
    close(fd);
}
static void keyboard_enter(void* data, struct wl_keyboard* kb, uint32_t serial, struct wl_surface* s, struct wl_array* down) {}
static void keyboard_leave(void* data, struct wl_keyboard* kb, uint32_t serial, struct wl_surface* s) {
    for (uint32_t code = 0; code < BTN_MISC; ++code)
        keys[code].down = false;
}
static void keyboard_key(void* data, struct wl_keyboard* kb, uint32_t serial, uint32_t time, uint32_t key, uint32_t state) {
    set_key(key, state == WL_KEYBOARD_KEY_STATE_PRESSED);
    if (key == KEY_ESC && lock) {
        zwp_locked_pointer_v1_destroy(lock);
        lock = NULL;
    }
}
static void keyboard_modifiers(void* data, struct wl_keyboard* kb, uint32_t serial, uint32_t dep, uint32_t lat, uint32_t locked, uint32_t group) {}
static const struct wl_keyboard_listener keyboard_listener = {
    .keymap = keyboard_keymap, .enter = keyboard_enter, .leave = keyboard_leave, .key = keyboard_key, .modifiers = keyboard_modifiers};

static struct seat_input seat_input = {.pointer_listener = &pointer_listener, .keyboard_listener = &keyboard_listener};

static void toplevel_configure(void* data, struct xdg_toplevel* top, int32_t w, int32_t h, struct wl_array* states) {
    if (w > 0 && h > 0) {
        width  = w;
        height = h;
    }
}
static void toplevel_close(void* data, struct xdg_toplevel* top) {
    exit(0);
}
static const struct xdg_toplevel_listener toplevel_listener = {.configure = toplevel_configure, .close = toplevel_close};

static void surface_configure(void* data, struct xdg_surface* xdg, uint32_t serial) {
    xdg_surface_ack_configure(xdg, serial);
    configured = true;
}
static const struct xdg_surface_listener surface_listener = {.configure = surface_configure};

static void poll_keys(void) {
    for (int code = 0; code < KEY_CNT; ++code) {
        keys[code].polled += keys[code].down && !keys[code].was_down;
        keys[code].was_down = keys[code].down;
        if (keys[code].events == keys[code].told_events && keys[code].polled == keys[code].told_polled)
            continue;
        keys[code].told_events = keys[code].events;
        keys[code].told_polled = keys[code].polled;
        say("%d events %d polled %d", code, keys[code].events, keys[code].polled);
    }
}

static void frame_done(void* data, struct wl_callback* callback, uint32_t time) {
    wl_callback_destroy(callback);
    frame_due = true;
}
static const struct wl_callback_listener frame_listener = {.done = frame_done};

static void draw(void) {
    static uint32_t frame;
    const uint32_t  gray = 40 + 8 * (++frame % 16);
    wl_surface_attach(surface, shm_buffer(shm, width, height, 0xff000000 | gray << 16 | gray << 8 | gray, NULL), 0, 0);
    wl_surface_damage_buffer(surface, 0, 0, width, height);
    if (vsync) {
        frame_due = false;
        wl_callback_add_listener(wl_surface_frame(surface), &frame_listener, NULL);
    }
    wl_surface_commit(surface);
}

int main(int argc, char** argv) {
    bool game = false, locks = false, usage = argc < 3;
    for (int i = 3; i < argc; ++i) {
        bool* option = !strcmp(argv[i], "game") ? &game : !strcmp(argv[i], "lock") ? &locks : !strcmp(argv[i], "vsync") ? &vsync : &usage;
        *option      = true;
    }
    if (usage) {
        fprintf(stderr, "usage: hyprmasq-game-probe TITLE FPS [game|lock|vsync]...\n");
        return 2;
    }
    const int fps = parse_int(argv[2], "FPS", 1, 1000);
    say_stamped   = false;
    CHECK((display = wl_display_connect(NULL)));
    const struct probe_global globals[] = {
        {.proxy = &compositor, .interface = &wl_compositor_interface, .version = 4},
        {.proxy = &shm, .interface = &wl_shm_interface, .version = 1},
        {.proxy = &seat, .interface = &wl_seat_interface, .version = 1, .listener = &seat_input_listener, .data = &seat_input},
        {.proxy = &wm, .interface = &xdg_wm_base_interface, .version = 1, .listener = &pong_listener},
        {.proxy = &content_types, .interface = &wp_content_type_manager_v1_interface, .version = 1},
        {.proxy = &constraints, .interface = &zwp_pointer_constraints_v1_interface, .version = 1},
        {0},
    };
    bind_globals(display, globals);
    surface = wl_compositor_create_surface(compositor);
    if (game)
        wp_content_type_v1_set_content_type(wp_content_type_manager_v1_get_surface_content_type(content_types, surface), WP_CONTENT_TYPE_V1_TYPE_GAME);
    struct xdg_surface* xdg = xdg_wm_base_get_xdg_surface(wm, surface);
    xdg_surface_add_listener(xdg, &surface_listener, NULL);
    struct xdg_toplevel* toplevel = xdg_surface_get_toplevel(xdg);
    xdg_toplevel_add_listener(toplevel, &toplevel_listener, NULL);
    xdg_toplevel_set_title(toplevel, argv[1]);
    xdg_toplevel_set_app_id(toplevel, "hyprmasq-game-probe");
    wl_surface_commit(surface);
    while (!configured)
        CHECK(wl_display_dispatch(display) >= 0);

    if (locks) {
        CHECK(wl_display_roundtrip(display) >= 0);
        CHECK(seat_input.pointer);
        lock = zwp_pointer_constraints_v1_lock_pointer(constraints, surface, seat_input.pointer, NULL, ZWP_POINTER_CONSTRAINTS_V1_LIFETIME_PERSISTENT);
    }
    struct timespec due;
    clock_gettime(CLOCK_MONOTONIC, &due);
    struct pollfd fds[1];
    for (;;) {
        // All that has come until now, then the state once, then the frame.
        do {
            if (!dispatch_display(display, fds, 1, 0))
                return 0;
        } while (fds[0].revents & POLLIN);
        if (!frame_due) {
            if (!dispatch_display(display, fds, 1, -1))
                return 0;
            continue;
        }
        poll_keys();
        draw();
        if (wl_display_flush(display) < 0 && errno != EAGAIN)
            return 0;
        // A frame that waited for its callback does not make the next ones come sooner.
        struct timespec now;
        clock_gettime(CLOCK_MONOTONIC, &now);
        if (now.tv_sec > due.tv_sec + 1)
            due = now;
        due.tv_nsec += 1000000000 / fps;
        if (due.tv_nsec >= 1000000000) {
            due.tv_nsec -= 1000000000;
            ++due.tv_sec;
        }
        while (clock_nanosleep(CLOCK_MONOTONIC, TIMER_ABSTIME, &due, NULL) == EINTR) {}
    }
}
