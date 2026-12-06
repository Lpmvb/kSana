#include <stdint.h>
#include <stddef.h>

typedef struct {
    unsigned char *pixels;
    size_t width, height, stride;
    char *error;
    double metadata_ms, capture_ms, conversion_ms;
} MSFrame;

// On-screen normal windows in front-to-back order. Strings are owned by
// the list and released by ms_free_windows.
typedef struct {
    uint32_t window_id;
    double x, y, width, height;
    char *application;
    char *title;
} MSWindowInfo;

int ms_has_permission(void);
int ms_request_permission(void);
void ms_configure_overlay(uintptr_t handle);
int ms_verify_overlay(uintptr_t handle, uint32_t display_id);
MSFrame ms_capture(uint32_t display_id);
// Points relative to the display's top left. The result is only that rectangle.
MSFrame ms_capture_rect(uint32_t display_id, double x, double y, double width, double height);
MSFrame ms_capture_window(uint32_t window_id);
MSWindowInfo *ms_list_windows(size_t *count);
void ms_free_windows(MSWindowInfo *windows, size_t count);
void ms_free_frame(MSFrame frame);
void ms_draw_text(unsigned char *pixels, int width, int height, int stride,
                  double x, double y, double size, const char *text, double red, double green, double blue);
