#import <AppKit/AppKit.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <AVFoundation/AVFoundation.h>
#import <CoreMedia/CoreMedia.h>
#include "recording_darwin.h"
#include <math.h>
#include <string.h>
#include <unistd.h>

#pragma clang diagnostic ignored "-Wunguarded-availability-new"

static void ms_set_error(char **out, NSString *message) {
    if (out) *out = strdup(((message ?: @"录屏失败")).UTF8String);
}

static NSString *ms_recording_error(NSError *error) {
    if (!error) return @"录屏失败";
    if ([error.domain isEqualToString:SCStreamErrorDomain] && error.code == SCStreamErrorUserDeclined) {
        return @"系统拒绝了屏幕录制访问。请在系统设置 → 隐私与安全性 → 屏幕与系统音频录制中允许 kSana；更新应用后如仍被拒绝，请移除旧 kSana 并重新添加。";
    }
    return [NSString stringWithFormat:@"%@（%@，%ld）", error.localizedDescription, error.domain, (long)error.code];
}

// Shared with the one-shot screenshot path: this is the same TCC grant and
// the same modal-alert behavior.
static SCShareableContent *ms_shareable_content(NSError **error) {
    dispatch_semaphore_t done = dispatch_semaphore_create(0);
    __block SCShareableContent *content = nil;
    __block NSError *failure = nil;
    [SCShareableContent getShareableContentExcludingDesktopWindows:NO
        onScreenWindowsOnly:YES completionHandler:^(SCShareableContent *value, NSError *err) {
        content = value;
        failure = err;
        dispatch_semaphore_signal(done);
    }];
    if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 8 * NSEC_PER_SEC))) {
        if (error) *error = [NSError errorWithDomain:@"kSana" code:1
            userInfo:@{NSLocalizedDescriptionKey: @"查询可录制内容超时，请重试"}];
        return nil;
    }
    if (error) *error = failure;
    return content;
}

static long long ms_file_size(NSString *path) {
    NSDictionary *attributes = [NSFileManager.defaultManager attributesOfItemAtPath:path error:nil];
    return attributes ? (long long)[attributes[NSFileSize] longLongValue] : 0;
}

static void ms_fill_info(MSRecordingInfo *info, double duration, long long size, int width, int height, int audio) {
    if (!info) return;
    info->duration_seconds = duration;
    info->file_size = size;
    info->width = width;
    info->height = height;
    info->has_audio = audio;
}

API_AVAILABLE(macos(15.0))
@interface MSRecorder : NSObject <SCStreamDelegate, SCRecordingOutputDelegate>
@property (nonatomic, strong) SCStream *stream;
@property (nonatomic, strong) SCRecordingOutput *output;
@property (nonatomic, strong) dispatch_semaphore_t finished;
@property (nonatomic, copy) NSString *path;
@property (nonatomic, copy) NSString *failure;
@property (nonatomic) BOOL finishedFlag;
@property (nonatomic) BOOL stopStarted;
@property (nonatomic, strong) dispatch_semaphore_t stopDone;
@property (nonatomic) BOOL captureAudio;
@property (nonatomic) int width;
@property (nonatomic) int height;
@end

@implementation MSRecorder

- (instancetype)init {
    self = [super init];
    if (self) _finished = dispatch_semaphore_create(0);
    return self;
}

- (void)recordingOutput:(SCRecordingOutput *)recordingOutput didFailWithError:(NSError *)error {
    @synchronized(self) {
        if (!self.failure) self.failure = ms_recording_error(error);
        self.finishedFlag = YES;
    }
    dispatch_semaphore_signal(self.finished);
}

- (void)recordingOutputDidFinishRecording:(SCRecordingOutput *)recordingOutput {
    @synchronized(self) { self.finishedFlag = YES; }
    dispatch_semaphore_signal(self.finished);
}

- (void)stream:(SCStream *)stream didStopWithError:(NSError *)error {
    @synchronized(self) {
        if (!self.failure) self.failure = ms_recording_error(error);
    }
}

- (NSString *)currentFailure {
    @synchronized(self) { return self.failure; }
}

- (MSRecordingInfo)currentInfo {
    MSRecordingInfo info = {0};
    double duration = self.output ? CMTimeGetSeconds(self.output.recordedDuration) : 0;
    long long size = self.output ? (long long)self.output.recordedFileSize : 0;
    if (size <= 0) size = ms_file_size(self.path);
    ms_fill_info(&info, duration, size, self.width, self.height, self.captureAudio ? 1 : 0);
    return info;
}

@end

int ms_recording_supported(void) {
    if (@available(macOS 15.0, *)) return 1;
    return 0;
}

MSRecorderRef ms_record_start(MSRecordingConfig config, MSRecordingInfo *info, char **error) {
    if (info) memset(info, 0, sizeof(*info));
    if (@available(macOS 15.0, *)) {
        @autoreleasepool {
            if (!config.path || !config.path[0]) {
                ms_set_error(error, @"录像文件路径为空");
                return NULL;
            }
            NSString *path = [NSString stringWithUTF8String:config.path];
            // ScreenCaptureKit can return a snapshot from just before the
            // HUD appeared. Retry briefly so this process is present in the
            // application/window list before building the exclusion filter.
            SCShareableContent *content = nil;
            SCDisplay *target = nil;
            NSMutableArray<SCRunningApplication *> *applications = nil;
            NSMutableArray<SCWindow *> *windows = nil;
            for (int attempt = 0; attempt < 5; attempt++) {
                NSError *failure = nil;
                content = ms_shareable_content(&failure);
                if (!content) {
                    ms_set_error(error, ms_recording_error(failure));
                    return NULL;
                }
                target = nil;
                for (SCDisplay *display in content.displays) {
                    if (display.displayID == config.display_id) { target = display; break; }
                }
                if (!target) {
                    if (attempt < 4) usleep(100 * 1000);
                    continue;
                }
                applications = [NSMutableArray array];
                NSString *bundle = NSBundle.mainBundle.bundleIdentifier;
                pid_t self = getpid();
                for (SCRunningApplication *application in content.applications) {
                    if (application.processID == self ||
                        (bundle.length && [application.bundleIdentifier isEqualToString:bundle])) {
                        [applications addObject:application];
                    }
                }
                windows = [NSMutableArray array];
                for (SCWindow *window in content.windows) {
                    if (window.owningApplication.processID == self) [windows addObject:window];
                }
                if (applications.count > 0 || windows.count > 0) break;
                if (attempt < 4) usleep(100 * 1000);
            }
            if (!target) {
                ms_set_error(error, @"目标显示器已断开，请重新选择");
                return NULL;
            }
            CGRect bounds = CGRectMake(0, 0, target.width, target.height);
            CGRect region = config.has_region
                ? CGRectMake(config.x, config.y, config.width, config.height)
                : bounds;
            region = CGRectIntersection(region, bounds);
            if (region.size.width < 8 || region.size.height < 8) {
                ms_set_error(error, @"录制区域至少需要 8 × 8 点");
                return NULL;
            }

            // The HUD is shown before this call. Prefer excluding the whole
            // app; fall back to the app's windows when ScreenCaptureKit
            // omits LSUIElement apps.
            SCContentFilter *filter = nil;
            if (applications.count > 0) {
                filter = [[SCContentFilter alloc] initWithDisplay:target
                    excludingApplications:applications exceptingWindows:@[]];
            } else {
                filter = [[SCContentFilter alloc] initWithDisplay:target excludingWindows:windows];
            }
            if (info) {
                info->self_apps = (int)applications.count;
                info->self_windows = (int)windows.count;
            }
            NSLog(@"kSana recording filter: display=%u region=%.0fx%.0f apps=%lu windows=%lu",
                config.display_id, region.size.width, region.size.height,
                (unsigned long)applications.count, (unsigned long)windows.count);

            float scale = filter.pointPixelScale > 0 ? filter.pointPixelScale : 1;
            size_t width = (size_t)llround(region.size.width * scale);
            size_t height = (size_t)llround(region.size.height * scale);
            width &= ~(size_t)1;  // H.264 needs even dimensions.
            height &= ~(size_t)1;
            if (width < 16 || height < 16 || width > 8192 || height > 8192) {
                ms_set_error(error, @"录制尺寸超出支持范围");
                return NULL;
            }

            SCStreamConfiguration *streamConfig = [SCStreamConfiguration new];
            streamConfig.width = width;
            streamConfig.height = height;
            if (config.has_region) {
                streamConfig.sourceRect = region;
                streamConfig.scalesToFit = YES;
            }
            streamConfig.minimumFrameInterval = CMTimeMake(1, 30);
            streamConfig.pixelFormat = kCVPixelFormatType_32BGRA;
            streamConfig.colorSpaceName = kCGColorSpaceSRGB;
            streamConfig.queueDepth = 5;
            streamConfig.showsCursor = config.show_cursor != 0;
            if (@available(macOS 15.0, *)) streamConfig.showMouseClicks = config.show_clicks != 0;
            streamConfig.capturesAudio = config.capture_audio != 0;
            streamConfig.excludesCurrentProcessAudio = YES;
            streamConfig.sampleRate = 48000;
            streamConfig.channelCount = 2;

            SCRecordingOutputConfiguration *recordingConfig = [SCRecordingOutputConfiguration new];
            recordingConfig.outputURL = [NSURL fileURLWithPath:path];
            recordingConfig.videoCodecType = AVVideoCodecTypeH264;
            recordingConfig.outputFileType = AVFileTypeMPEG4;

            MSRecorder *recorder = [MSRecorder new];
            recorder.path = path;
            recorder.width = (int)width;
            recorder.height = (int)height;
            recorder.captureAudio = config.capture_audio != 0;
            SCRecordingOutput *output = [[SCRecordingOutput alloc] initWithConfiguration:recordingConfig delegate:recorder];
            recorder.output = output;
            SCStream *stream = [[SCStream alloc] initWithFilter:filter configuration:streamConfig delegate:recorder];
            recorder.stream = stream;

            NSError *addError = nil;
            if (![stream addRecordingOutput:output error:&addError]) {
                ms_set_error(error, ms_recording_error(addError));
                return NULL;
            }

            dispatch_semaphore_t started = dispatch_semaphore_create(0);
            __block NSError *startError = nil;
            [stream startCaptureWithCompletionHandler:^(NSError *err) {
                startError = err;
                dispatch_semaphore_signal(started);
            }];
            if (dispatch_semaphore_wait(started, dispatch_time(DISPATCH_TIME_NOW, 10 * NSEC_PER_SEC))) {
                [stream stopCaptureWithCompletionHandler:^(NSError *ignored) {}];
                ms_set_error(error, @"录屏启动超时，请重试");
                return NULL;
            }
            if (startError) {
                ms_set_error(error, ms_recording_error(startError));
                return NULL;
            }
            ms_fill_info(info, 0, 0, (int)width, (int)height, config.capture_audio ? 1 : 0);
            return (__bridge_retained void *)recorder;
        }
    }
    ms_set_error(error, @"录屏需要 macOS 15 或更高版本；截图功能仍可使用");
    return NULL;
}

int ms_record_stop(MSRecorderRef ref, MSRecordingInfo *info, char **error) {
    if (info) memset(info, 0, sizeof(*info));
    if (!ref) {
        ms_set_error(error, @"录屏尚未开始");
        return 1;
    }
    MSRecorder *recorder = (__bridge MSRecorder *)ref;
    dispatch_semaphore_t waitFor = nil;
    BOOL first = NO;
    @synchronized(recorder) {
        if (recorder.stopStarted) {
            waitFor = recorder.stopDone;
        } else {
            recorder.stopStarted = YES;
            recorder.stopDone = dispatch_semaphore_create(0);
            waitFor = recorder.stopDone;
            first = YES;
        }
    }
    if (!first) {
        // Another thread (quit or stop) is already finalizing. Wait for the
        // same completion instead of returning a file that is still open.
        if (dispatch_semaphore_wait(waitFor, dispatch_time(DISPATCH_TIME_NOW, 20 * NSEC_PER_SEC))) {
            ms_set_error(error, @"等待录像停止超时；文件可能不完整");
            return 1;
        }
        MSRecordingInfo current = [recorder currentInfo];
        if (info) *info = current;
        NSString *failure = [recorder currentFailure];
        if (failure) { ms_set_error(error, failure); return 1; }
        return 0;
    }

    dispatch_semaphore_t stopped = dispatch_semaphore_create(0);
    __block NSError *stopError = nil;
    [recorder.stream stopCaptureWithCompletionHandler:^(NSError *err) {
        stopError = err;
        dispatch_semaphore_signal(stopped);
    }];
    long stopWait = dispatch_semaphore_wait(stopped, dispatch_time(DISPATCH_TIME_NOW, 10 * NSEC_PER_SEC));
    // The stop completion only means capture stopped. The MP4 is complete
    // when the recording output delegate reports finish, and only then may
    // the caller rename the file or show "saved".
    long finishWait = dispatch_semaphore_wait(recorder.finished, dispatch_time(DISPATCH_TIME_NOW, 15 * NSEC_PER_SEC));

    NSString *failure = [recorder currentFailure];
    if (stopWait != 0) failure = @"停止录制超时；文件可能不完整";
    else if (finishWait != 0) failure = @"等待录像完成超时；文件可能不完整";
    else if (stopError && !failure) failure = ms_recording_error(stopError);

    MSRecordingInfo current = [recorder currentInfo];
    if (info) *info = current;
    if (failure) ms_set_error(error, failure);
    dispatch_semaphore_signal(recorder.stopDone);
    return failure ? 1 : 0;
}

int ms_record_status(MSRecorderRef ref, MSRecordingStatus *status) {
    if (status) memset(status, 0, sizeof(*status));
    if (!ref) return 1;
    MSRecorder *recorder = (__bridge MSRecorder *)ref;
    @synchronized(recorder) {
        if (status) {
            if (recorder.failure) {
                status->state = 1;
                status->error = strdup(recorder.failure.UTF8String);
            } else if (recorder.finishedFlag) {
                status->state = 2;
            } else {
                status->state = 0;
            }
            if (recorder.output) {
                status->duration_seconds = CMTimeGetSeconds(recorder.output.recordedDuration);
                status->file_size = (long long)recorder.output.recordedFileSize;
            }
        }
    }
    return 0;
}

void ms_record_free(MSRecorderRef ref) {
    if (!ref) return;
    MSRecorder *recorder = (__bridge_transfer MSRecorder *)ref;
    recorder.stream = nil;
    recorder.output = nil;
}

void ms_record_free_error(char *error) {
    free(error);
}

int ms_probe_video(const char *path, MSRecordingInfo *info, char **error) {
    if (info) memset(info, 0, sizeof(*info));
    if (!path) { ms_set_error(error, @"录像路径为空"); return 1; }
    @autoreleasepool {
        NSString *file = [NSString stringWithUTF8String:path];
        if (![NSFileManager.defaultManager fileExistsAtPath:file]) {
            ms_set_error(error, @"录像文件不存在");
            return 1;
        }
        AVURLAsset *asset = [AVURLAsset URLAssetWithURL:[NSURL fileURLWithPath:file] options:nil];
        NSArray<AVAssetTrack *> *videos = [asset tracksWithMediaType:AVMediaTypeVideo];
        if (videos.count == 0) {
            ms_set_error(error, @"录像中没有视频轨");
            return 1;
        }
        AVAssetTrack *video = videos.firstObject;
        CGSize size = CGSizeApplyAffineTransform(video.naturalSize, video.preferredTransform);
        double duration = CMTimeGetSeconds(asset.duration);
        if (!isfinite(duration) || duration <= 0) {
            ms_set_error(error, @"录像时长为零");
            return 1;
        }
        ms_fill_info(info, duration, ms_file_size(file),
                     (int)llround(fabs(size.width)), (int)llround(fabs(size.height)),
                     [asset tracksWithMediaType:AVMediaTypeAudio].count > 0 ? 1 : 0);
        return 0;
    }
}

int ms_sample_video_pixel(const char *path, double seconds, int x, int y,
                          int *red, int *green, int *blue, char **error) {
    if (!path) { ms_set_error(error, @"录像路径为空"); return 1; }
    @autoreleasepool {
        AVURLAsset *asset = [AVURLAsset URLAssetWithURL:[NSURL fileURLWithPath:
            [NSString stringWithUTF8String:path]] options:nil];
        AVAssetImageGenerator *generator = [AVAssetImageGenerator assetImageGeneratorWithAsset:asset];
        generator.appliesPreferredTrackTransform = YES;
        // Partial files may not have a frame exactly at the requested time.
        generator.requestedTimeToleranceBefore = CMTimeMakeWithSeconds(0.1, 600);
        generator.requestedTimeToleranceAfter = CMTimeMakeWithSeconds(0.1, 600);
        NSError *failure = nil;
        CMTime actual = kCMTimeZero;
        CGImageRef image = [generator copyCGImageAtTime:CMTimeMakeWithSeconds(seconds, 600)
            actualTime:&actual error:&failure];
        if (!image) {
            ms_set_error(error, ms_recording_error(failure));
            return 1;
        }
        NSBitmapImageRep *rep = [[NSBitmapImageRep alloc] initWithCGImage:image];
        CGImageRelease(image);
        if (!rep) { ms_set_error(error, @"无法读取录像帧"); return 1; }
        if (x < 0 || y < 0 || x >= rep.pixelsWide || y >= rep.pixelsHigh) {
            ms_set_error(error, @"取样点超出录像画面");
            return 1;
        }
        NSColor *color = [[rep colorAtX:x y:y] colorUsingColorSpace:[NSColorSpace sRGBColorSpace]];
        if (!color) { ms_set_error(error, @"无法读取取样颜色"); return 1; }
        if (red) *red = (int)llround(color.redComponent * 255);
        if (green) *green = (int)llround(color.greenComponent * 255);
        if (blue) *blue = (int)llround(color.blueComponent * 255);
        return 0;
    }
}

void ms_configure_private_window(uintptr_t handle) {
    NSWindow *window = (__bridge NSWindow *)(void *)handle;
    if (!window) return;
    if (NSThread.isMainThread) {
        window.sharingType = NSWindowSharingNone;
        return;
    }
    dispatch_async(dispatch_get_main_queue(), ^{
        window.sharingType = NSWindowSharingNone;
    });
}
