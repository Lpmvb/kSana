#ifndef KSANA_RECORDING_DARWIN_H
#define KSANA_RECORDING_DARWIN_H

#include <stdint.h>
#include <stddef.h>

// MSRecorderRef is an opaque, retained ScreenCaptureKit recorder. The Go
// caller owns it until ms_record_free; ms_record_stop must run first.
typedef void *MSRecorderRef;

typedef struct {
    uint32_t display_id;
    // Local point rectangle on the display. has_region=0 records the whole
    // display and ignores x/y/width/height.
    double x, y, width, height;
    int has_region;
    int capture_audio;
    int show_cursor;
    int show_clicks;
    const char *path;
} MSRecordingConfig;

typedef struct {
    double duration_seconds;
    long long file_size;
    int width;
    int height;
    int has_audio;
    int self_apps;
    int self_windows;
} MSRecordingInfo;

typedef struct {
    int state; // 0 active, 1 failed, 2 finished
    double duration_seconds;
    long long file_size;
    char *error;
} MSRecordingStatus;

int ms_recording_supported(void);

// ms_record_start blocks while ScreenCaptureKit prepares the stream. Run it
// off the UI thread. On success the returned recorder is retained and info
// carries the encoded pixel size.
MSRecorderRef ms_record_start(MSRecordingConfig config, MSRecordingInfo *info, char **error);

// ms_record_stop stops capture, waits for the recording delegate to finish
// writing the MP4, and returns the final duration and file size. It is
// idempotent; only a zero return means the file is complete.
int ms_record_stop(MSRecorderRef recorder, MSRecordingInfo *info, char **error);

// ms_record_status is safe to poll from a worker. state 1 carries the error
// that ended the stream; state 2 means the recording finished before stop.
int ms_record_status(MSRecorderRef recorder, MSRecordingStatus *status);

void ms_record_free(MSRecorderRef recorder);
void ms_record_free_error(char *error);

// ms_probe_video reads duration, pixel size and audio-track presence from a
// finished MP4 with AVFoundation.
int ms_probe_video(const char *path, MSRecordingInfo *info, char **error);

// ms_sample_video_pixel reads one top-left-origin pixel from a decoded frame.
int ms_sample_video_pixel(const char *path, double seconds, int x, int y,
                          int *red, int *green, int *blue, char **error);

// ms_configure_private_window marks an NSWindow as not shareable. Call on the
// main thread; ScreenCaptureKit may still need the content filter exclusion.
void ms_configure_private_window(uintptr_t handle);

#endif
