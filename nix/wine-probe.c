// VM fixture: a Win32 window whose loop runs like a game's: once per frame it takes the messages that wait, looks at the
// keys that are down and draws. It logs to stdout, each line stamped with CLOCK_MONOTONIC milliseconds as Wine's
// performance counter gives them:
//
//   foreground yes|no     whether its window is Windows' foreground window, as GetForegroundWindow says
//   focus, unfocus        WM_SETFOCUS and WM_KILLFOCUS
//   down VK, up VK        WM_KEYDOWN or WM_SYSKEYDOWN and their releases, with the virtual key in hex, without repeats
//   raw-down VK, raw-up VK, raw-motion DX DY, raw-button FLAGS   WM_INPUT, which games read
//   held VK, let-go VK    GetAsyncKeyState of Esc at each frame
//   button, button-up     WM_LBUTTONDOWN and WM_LBUTTONUP
//
//   raw-wheel, wheel      a wheel's WM_INPUT and WM_MOUSEWHEEL
//
// SECOND is the title of a second window of the same thread, whose focus, key and button lines end in " second". Raw
// input is the process's.
//
//   hyprmasq-wine-probe TITLE FRAME_MS [SECOND]
#include <windows.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>

static HWND second;

static void say(const char* format, ...) {
    LARGE_INTEGER now, rate;
    QueryPerformanceCounter(&now);
    QueryPerformanceFrequency(&rate);
    printf("%.0f ", 1000.0 * now.QuadPart / rate.QuadPart);
    va_list args;
    va_start(args, format);
    vprintf(format, args);
    va_end(args);
    putchar('\n');
    fflush(stdout);
}

static void raw_input(HRAWINPUT handle) {
    RAWINPUT raw;
    UINT     size = sizeof(raw);
    if (GetRawInputData(handle, RID_INPUT, &raw, &size, sizeof(RAWINPUTHEADER)) == (UINT)-1)
        return;
    if (raw.header.dwType == RIM_TYPEKEYBOARD)
        say("raw-%s %02x", raw.data.keyboard.Flags & RI_KEY_BREAK ? "up" : "down", raw.data.keyboard.VKey);
    else if (raw.header.dwType == RIM_TYPEMOUSE) {
        if (raw.data.mouse.lLastX || raw.data.mouse.lLastY)
            say("raw-motion %ld %ld", raw.data.mouse.lLastX, raw.data.mouse.lLastY);
        if (raw.data.mouse.usButtonFlags & RI_MOUSE_WHEEL)
            say("raw-wheel");
        else if (raw.data.mouse.usButtonFlags)
            say("raw-button %x", raw.data.mouse.usButtonFlags);
    }
}

static LRESULT CALLBACK procedure(HWND window, UINT message, WPARAM w, LPARAM l) {
    const char* which = second && window == second ? " second" : "";
    switch (message) {
        case WM_SETFOCUS: say("focus%s", which); break;
        case WM_KILLFOCUS: say("unfocus%s", which); break;
        case WM_KEYDOWN:
        case WM_SYSKEYDOWN:
            if (!(l & (1 << 30)))
                say("down %02x%s", (unsigned)w, which);
            return 0;
        case WM_KEYUP:
        case WM_SYSKEYUP: say("up %02x%s", (unsigned)w, which); return 0;
        case WM_LBUTTONDOWN: say("button%s", which); break;
        case WM_LBUTTONUP: say("button-up%s", which); break;
        case WM_MOUSEWHEEL: say("wheel%s", which); break;
        case WM_INPUT: raw_input((HRAWINPUT)l); break;
        case WM_DESTROY: PostQuitMessage(0); return 0;
    }
    return DefWindowProcA(window, message, w, l);
}

int main(int argc, char** argv) {
    if (argc != 3 && argc != 4) {
        fprintf(stderr, "usage: %s TITLE FRAME_MS [SECOND]\n", argv[0]);
        return 2;
    }
    const DWORD frame_ms = strtoul(argv[2], NULL, 10);
    WNDCLASSA class      = {.lpfnWndProc = procedure, .hInstance = GetModuleHandleA(NULL), .lpszClassName = "hyprmasq-wine-probe"};
    RegisterClassA(&class);
    HWND           window    = CreateWindowExA(0, class.lpszClassName, argv[1], WS_OVERLAPPEDWINDOW | WS_VISIBLE, 0, 0, 400, 300, NULL, NULL, class.hInstance, NULL);
    RAWINPUTDEVICE devices[] = {{.usUsagePage = 1, .usUsage = 6, .hwndTarget = window}, {.usUsagePage = 1, .usUsage = 2, .hwndTarget = window}};
    if (!window || !RegisterRawInputDevices(devices, 2, sizeof(devices[0])))
        return 1;
    if (argc == 4)
        second = CreateWindowExA(0, class.lpszClassName, argv[3], WS_OVERLAPPEDWINDOW | WS_VISIBLE, 0, 0, 400, 300, NULL, NULL, class.hInstance, NULL);
    timeBeginPeriod(1);
    int foreground = -1, held = 0;
    for (unsigned frame = 0;; ++frame) {
        for (MSG message; PeekMessageA(&message, NULL, 0, 0, PM_REMOVE);) {
            if (message.message == WM_QUIT)
                return 0;
            TranslateMessage(&message);
            DispatchMessageA(&message);
        }
        const int is_foreground = GetForegroundWindow() == window;
        if (is_foreground != foreground)
            say("foreground %s", (foreground = is_foreground) ? "yes" : "no");
        const int down = (GetAsyncKeyState(VK_ESCAPE) & 0x8000) != 0;
        if (down != held)
            say("%s %02x", (held = down) ? "held" : "let-go", VK_ESCAPE);
        HDC    dc    = GetDC(window);
        HBRUSH brush = CreateSolidBrush(RGB(frame % 2 ? 40 : 60, 70, 100));
        RECT   area;
        GetClientRect(window, &area);
        FillRect(dc, &area, brush);
        DeleteObject(brush);
        ReleaseDC(window, dc);
        Sleep(frame_ms);
    }
}
