#include <stdint.h>
#include <stddef.h>

typedef struct {
    unsigned char *pixels;
    size_t width, height, stride;
    char *error;
    double metadata_ms, capture_ms, conversion_ms;
} MSFrame;

int ms_has_permission(void);
int ms_request_permission(void);
void ms_configure_overlay(uintptr_t handle);
int ms_verify_overlay(uintptr_t handle, uint32_t display_id);
MSFrame ms_capture(uint32_t display_id);
void ms_free_frame(MSFrame frame);
void ms_draw_text(unsigned char *pixels, int width, int height, int stride,
                  double x, double y, double size, const char *text, double red, double green, double blue);
