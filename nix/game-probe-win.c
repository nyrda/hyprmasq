// VM fixture: hyprmasq-game-probe as a Windows program, which the test runs in Wine.
//
//   hyprmasq-game-probe.exe TITLE FPS
//
// It draws its window FPS times a second. Before each frame it takes the messages that have come, and then reads the
// state of the letters and of the left mouse button by GetAsyncKeyState, as games do, and by GetKeyState.
//
// After each frame that changed a count, it logs "VK events E polled P sync S" for the virtual key: how often its press
// came as a message, and in how many frames each of the two said that it was down after one in which it was up.
#include <windows.h>
#include <stdio.h>
#include <stdlib.h>

static struct {
    int asyncDown, syncDown, events, polled, sync, toldEvents, toldPolled, toldSync;
} keys[256];

static LRESULT CALLBACK proc(HWND window, UINT message, WPARAM w, LPARAM l) {
    switch (message) {
        case WM_KEYDOWN:
        case WM_SYSKEYDOWN:
            // Bit 30 tells a repeat.
            keys[w & 255].events += !(l & (1 << 30));
            return 0;
        case WM_LBUTTONDOWN:
        case WM_LBUTTONDBLCLK: ++keys[VK_LBUTTON].events; return 0;
        case WM_DESTROY: PostQuitMessage(0); return 0;
    }
    return DefWindowProcA(window, message, w, l);
}

static void pollKeys(void) {
    for (int vk = 1; vk < 256; ++vk) {
        if (vk != VK_LBUTTON && (vk < 'A' || vk > 'Z'))
            continue;
        const int async = !!(GetAsyncKeyState(vk) & 0x8000), sync = !!(GetKeyState(vk) & 0x8000);
        keys[vk].polled += async && !keys[vk].asyncDown;
        keys[vk].sync += sync && !keys[vk].syncDown;
        keys[vk].asyncDown = async;
        keys[vk].syncDown  = sync;
        if (keys[vk].events == keys[vk].toldEvents && keys[vk].polled == keys[vk].toldPolled && keys[vk].sync == keys[vk].toldSync)
            continue;
        keys[vk].toldEvents = keys[vk].events;
        keys[vk].toldPolled = keys[vk].polled;
        keys[vk].toldSync   = keys[vk].sync;
        printf("%d events %d polled %d sync %d\n", vk, keys[vk].events, keys[vk].polled, keys[vk].sync);
        fflush(stdout);
    }
}

int main(int argc, char** argv) {
    if (argc != 3 || atoi(argv[2]) < 1) {
        fprintf(stderr, "usage: hyprmasq-game-probe.exe TITLE FPS\n");
        return 2;
    }
    const WNDCLASSA class = {.lpfnWndProc = proc, .hInstance = GetModuleHandleA(NULL), .lpszClassName = "hyprmasq-game-probe", .hCursor = LoadCursorA(NULL, IDC_ARROW)};
    RegisterClassA(&class);
    HWND window = CreateWindowA("hyprmasq-game-probe", argv[1], WS_OVERLAPPEDWINDOW | WS_VISIBLE, CW_USEDEFAULT, CW_USEDEFAULT, 320, 240, NULL, NULL, class.hInstance, NULL);
    LARGE_INTEGER frequency, now, due;
    QueryPerformanceFrequency(&frequency);
    QueryPerformanceCounter(&due);
    timeBeginPeriod(1);
    for (unsigned frame = 0;; ++frame) {
        for (MSG message; PeekMessageA(&message, NULL, 0, 0, PM_REMOVE);) {
            if (message.message == WM_QUIT)
                return 0;
            TranslateMessage(&message);
            DispatchMessageA(&message);
        }
        pollKeys();
        RECT rect;
        GetClientRect(window, &rect);
        const int gray  = 40 + 8 * (frame % 16);
        HDC       dc    = GetDC(window);
        HBRUSH    brush = CreateSolidBrush(RGB(gray, gray, gray));
        FillRect(dc, &rect, brush);
        DeleteObject(brush);
        ReleaseDC(window, dc);
        GdiFlush();
        due.QuadPart += frequency.QuadPart / atoi(argv[2]);
        for (QueryPerformanceCounter(&now); now.QuadPart < due.QuadPart; QueryPerformanceCounter(&now)) {
            const long long ms = (due.QuadPart - now.QuadPart) * 1000 / frequency.QuadPart;
            Sleep(ms > 1 ? (DWORD)(ms - 1) : 0);
        }
    }
}
