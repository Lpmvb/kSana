#import <AppKit/AppKit.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <CoreText/CoreText.h>
#include "capture_darwin.h"
#include <math.h>
#include <unistd.h>

// The completion blocks own this object, including after a timeout. No
// callback ever points to a returned stack frame or released Go memory.
@interface MSResult : NSObject
@property(nonatomic) CGImageRef image;
@property(nonatomic, strong) NSString *failure;
@property(nonatomic) double metadata_ms;
@property(nonatomic) double capture_ms;
@end
@implementation MSResult
- (void)dealloc { if (_image) CGImageRelease(_image); }
@end

int ms_has_permission(void) { return CGPreflightScreenCaptureAccess(); }
int ms_request_permission(void) { return CGRequestScreenCaptureAccess(); }

// MyGo's Frameless hides the titlebar but retains NSWindowStyleMaskTitled.
// AppKit constrains those windows below the menu bar when ordering them in.
// A screenshot overlay must cover the display frame, not its visibleFrame.
void ms_configure_overlay(uintptr_t handle) {
    NSWindow *window = (__bridge NSWindow *)(void *)handle;
    NSCAssert([NSThread isMainThread], @"Overlay setup requires the main thread");
    window.styleMask = NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel;
    window.level = NSScreenSaverWindowLevel;
    window.hasShadow = NO;
    window.animationBehavior = NSWindowAnimationBehaviorNone;
}

// Native regression check after ordering/focusing: geometry and the input
// surface must both cover the exact screen, including its menu-bar region.
int ms_verify_overlay(uintptr_t handle, uint32_t display_id) {
    NSWindow *window = (__bridge NSWindow *)(void *)handle;
    for (NSScreen *screen in NSScreen.screens) {
        if ([screen.deviceDescription[@"NSScreenNumber"] unsignedIntValue] != display_id) continue;
        NSRect content = [window.contentView convertRect:window.contentView.bounds toView:nil];
        content = [window convertRectToScreen:content];
        return window.isVisible && window.level > NSMainMenuWindowLevel &&
            !(window.styleMask & NSWindowStyleMaskTitled) &&
            (window.styleMask & NSWindowStyleMaskNonactivatingPanel) &&
            NSEqualRects(window.frame, screen.frame) && NSEqualRects(content, screen.frame);
    }
    return 0;
}

static NSString *ms_capture_error(NSError *error) {
    if ([error.domain isEqualToString:SCStreamErrorDomain] && error.code == SCStreamErrorUserDeclined) {
        return @"系统拒绝了屏幕录制访问。若 kSana 已开启权限，请完全退出后从 /Applications/kSana.app 重新打开；更新后仍被拒绝时，请在系统设置的“屏幕与系统音频录制”中移除旧 kSana，重新添加 /Applications/kSana.app 并允许。";
    }
    return error ? [NSString stringWithFormat:@"%@（%@，%ld）", error.localizedDescription, error.domain, (long)error.code] : @"系统未返回截图";
}

// Copies a system image into a tightly packed top-down sRGB buffer. The
// caller owns the pixels and reports any error to Go before exiting.
static MSFrame ms_convert_image(CGImageRef image) {
    MSFrame out = {0};
    out.width = CGImageGetWidth(image);
    out.height = CGImageGetHeight(image);
    out.stride = out.width * 4;
    if (!out.width || !out.height || out.width > 32768 || out.height > 32768 ||
        out.stride * out.height > 512 * 1024 * 1024) {
        out.error = strdup("截图尺寸超出内存限制"); return out;
    }
    out.pixels = calloc(out.height, out.stride);
    if (!out.pixels) { out.error = strdup("无法分配截图内存"); return out; }
    CGColorSpaceRef space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    CGContextRef ctx = CGBitmapContextCreate(out.pixels, out.width, out.height, 8,
        out.stride, space, kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big);
    CGColorSpaceRelease(space);
    if (!ctx) { free(out.pixels); out.pixels = NULL; out.error = strdup("无法创建截图画布"); return out; }
    CGContextDrawImage(ctx, CGRectMake(0, 0, out.width, out.height), image);
    CGContextRelease(ctx);
    return out;
}

static char *ms_dup_string(NSString *value) {
    return strdup(value.UTF8String ?: "");
}

// Virtual-display drivers expose invisible, full-screen layer-0 windows in
// accessory processes. They sit above real windows in CGWindowList often
// enough to steal hover, and a window with no title and a whole display's
// frame cannot be the window the user sees.
static bool ms_covers_display(CGRect frame) {
    uint32_t count = 0;
    if (CGGetActiveDisplayList(0, NULL, &count) != kCGErrorSuccess || count == 0) return false;
    CGDirectDisplayID *ids = calloc(count, sizeof(CGDirectDisplayID));
    if (!ids) return false;
    bool covers = false;
    if (CGGetActiveDisplayList(count, ids, &count) == kCGErrorSuccess) {
        for (uint32_t i = 0; i < count; i++) {
            CGRect bounds = CGDisplayBounds(ids[i]);
            if (fabs(frame.origin.x - bounds.origin.x) < 2 && fabs(frame.origin.y - bounds.origin.y) < 2 &&
                fabs(frame.size.width - bounds.size.width) < 2 && fabs(frame.size.height - bounds.size.height) < 2) {
                covers = true;
                break;
            }
        }
    }
    free(ids);
    return covers;
}

// CGWindowList documents front-to-back order, so the first window whose
// frame contains a point is the visible one there. Layer 0 excludes the
// desktop, menu bar extras and panels; our own process is the overlay.
MSWindowInfo *ms_list_windows(size_t *count) {
    *count = 0;
    @autoreleasepool {
        CFArrayRef list = CGWindowListCopyWindowInfo(
            kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements, kCGNullWindowID);
        if (!list) return NULL;
        CFIndex total = CFArrayGetCount(list);
        MSWindowInfo *out = total > 0 ? calloc((size_t)total, sizeof(MSWindowInfo)) : NULL;
        if (!out) { CFRelease(list); return NULL; }
        size_t kept = 0;
        pid_t self = getpid();
        for (CFIndex i = 0; i < total; i++) {
            NSDictionary *info = (__bridge NSDictionary *)CFArrayGetValueAtIndex(list, i);
            NSNumber *layer = info[(__bridge NSString *)kCGWindowLayer];
            if (!layer || layer.intValue != 0) continue;
            NSNumber *owner = info[(__bridge NSString *)kCGWindowOwnerPID];
            if (!owner || owner.intValue == self) continue;
            NSNumber *alpha = info[(__bridge NSString *)kCGWindowAlpha];
            if (alpha && alpha.doubleValue <= 0.01) continue;
            NSNumber *sharing = info[(__bridge NSString *)kCGWindowSharingState];
            if (sharing && sharing.intValue == 0) continue;
            NSNumber *onscreen = info[(__bridge NSString *)kCGWindowIsOnscreen];
            if (onscreen && !onscreen.boolValue) continue;
            CGRect frame = CGRectZero;
            NSDictionary *bounds = info[(__bridge NSString *)kCGWindowBounds];
            if (!bounds || !CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)bounds, &frame)) continue;
            if (frame.size.width < 40 || frame.size.height < 40) continue;
            NSString *application = info[(__bridge NSString *)kCGWindowOwnerName];
            if (application.length == 0) continue;
            NSString *title = info[(__bridge NSString *)kCGWindowName];
            NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:owner.intValue];
            if (app && app.activationPolicy != NSApplicationActivationPolicyRegular &&
                title.length == 0 && ms_covers_display(frame)) continue;
            MSWindowInfo *w = &out[kept++];
            w->window_id = (uint32_t)[info[(__bridge NSString *)kCGWindowNumber] unsignedIntValue];
            w->x = frame.origin.x;
            w->y = frame.origin.y;
            w->width = frame.size.width;
            w->height = frame.size.height;
            w->application = ms_dup_string(application);
            w->title = ms_dup_string(title);
        }
        CFRelease(list);
        *count = kept;
        return out;
    }
}

void ms_free_windows(MSWindowInfo *windows, size_t count) {
    if (!windows) return;
    for (size_t i = 0; i < count; i++) {
        free(windows[i].application);
        free(windows[i].title);
    }
    free(windows);
}

// Captures one window independently of the desktop: content behind other
// windows is included, and the overlay showing this call is never part of
// the result. The clear background keeps rounded corners transparent.
MSFrame ms_capture_window(uint32_t window_id) {
    @autoreleasepool {
        MSFrame out = {0};
        if (@available(macOS 14.0, *)) {
            MSResult *result = [MSResult new];
            CFAbsoluteTime started = CFAbsoluteTimeGetCurrent();
            dispatch_semaphore_t done = dispatch_semaphore_create(0);
            [SCShareableContent getShareableContentExcludingDesktopWindows:NO
                onScreenWindowsOnly:YES completionHandler:^(SCShareableContent *content, NSError *error) {
                result.metadata_ms = (CFAbsoluteTimeGetCurrent() - started) * 1000;
                if (error) {
                    result.failure = ms_capture_error(error);
                    dispatch_semaphore_signal(done);
                    return;
                }
                SCWindow *target = nil;
                for (SCWindow *window in content.windows) {
                    if (window.windowID == window_id) { target = window; break; }
                }
                if (!target) {
                    result.failure = @"窗口已关闭或无法截取，请重新选择";
                    dispatch_semaphore_signal(done);
                    return;
                }
                SCContentFilter *filter = [[SCContentFilter alloc] initWithDesktopIndependentWindow:target];
                SCStreamConfiguration *config = [SCStreamConfiguration new];
                config.width = (size_t)llround(filter.contentRect.size.width * filter.pointPixelScale);
                config.height = (size_t)llround(filter.contentRect.size.height * filter.pointPixelScale);
                config.showsCursor = NO;
                config.capturesAudio = NO;
                config.scalesToFit = YES;
                config.ignoreShadowsSingleWindow = YES;
                CFAbsoluteTime captureStarted = CFAbsoluteTimeGetCurrent();
                [SCScreenshotManager captureImageWithFilter:filter configuration:config
                    completionHandler:^(CGImageRef image, NSError *captureError) {
                    result.capture_ms = (CFAbsoluteTimeGetCurrent() - captureStarted) * 1000;
                    if (image) result.image = CGImageRetain(image);
                    else result.failure = ms_capture_error(captureError);
                    dispatch_semaphore_signal(done);
                }];
            }];
            if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 8 * NSEC_PER_SEC))) {
                out.error = strdup("窗口截图超时，请重试"); return out;
            }
            if (!result.image) {
                out.error = strdup((result.failure ?: @"窗口截图失败").UTF8String); return out;
            }
            CFAbsoluteTime conversionStarted = CFAbsoluteTimeGetCurrent();
            out = ms_convert_image(result.image);
            out.conversion_ms = (CFAbsoluteTimeGetCurrent() - conversionStarted) * 1000;
            out.metadata_ms = result.metadata_ms;
            out.capture_ms = result.capture_ms;
            return out;
        }
        out.error = strdup("需要 macOS 14 或更高版本"); return out;
    }
}

static MSFrame ms_capture_display(uint32_t display_id, bool partial, double x, double y, double width, double height) {
    @autoreleasepool {
        MSFrame out = {0};
        if (@available(macOS 14.0, *)) {
            MSResult *result = [MSResult new];
            CFAbsoluteTime started = CFAbsoluteTimeGetCurrent();
            dispatch_semaphore_t done = dispatch_semaphore_create(0);
            [SCShareableContent getShareableContentExcludingDesktopWindows:NO
                onScreenWindowsOnly:YES completionHandler:^(SCShareableContent *content, NSError *error) {
                result.metadata_ms = (CFAbsoluteTimeGetCurrent() - started) * 1000;
                if (error) {
                    result.failure = ms_capture_error(error);
                    dispatch_semaphore_signal(done);
                    return;
                }
                SCDisplay *target = nil;
                for (SCDisplay *d in content.displays) {
                    if (d.displayID == display_id) { target = d; break; }
                }
                if (!target) {
                    result.failure = @"目标显示器已断开";
                    dispatch_semaphore_signal(done);
                    return;
                }
                NSMutableArray<SCWindow *> *excluded = [NSMutableArray array];
                for (SCWindow *window in content.windows) {
                    if (window.owningApplication.processID == getpid()) [excluded addObject:window];
                }
                SCContentFilter *filter = [[SCContentFilter alloc] initWithDisplay:target excludingWindows:excluded];
                SCStreamConfiguration *config = [SCStreamConfiguration new];
                if (partial) {
                    config.sourceRect = CGRectMake(x, y, width, height);
                    config.width = (size_t)llround(width * filter.pointPixelScale);
                    config.height = (size_t)llround(height * filter.pointPixelScale);
                } else {
                    config.width = (size_t)llround(filter.contentRect.size.width * filter.pointPixelScale);
                    config.height = (size_t)llround(filter.contentRect.size.height * filter.pointPixelScale);
                }
                config.showsCursor = NO;
                config.capturesAudio = NO;
                CFAbsoluteTime captureStarted = CFAbsoluteTimeGetCurrent();
                [SCScreenshotManager captureImageWithFilter:filter configuration:config
                    completionHandler:^(CGImageRef image, NSError *captureError) {
                    result.capture_ms = (CFAbsoluteTimeGetCurrent() - captureStarted) * 1000;
                    if (image) result.image = CGImageRetain(image);
                    else result.failure = ms_capture_error(captureError);
                    dispatch_semaphore_signal(done);
                }];
            }];
            if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 8 * NSEC_PER_SEC))) {
                out.error = strdup("截图超时，请重试"); return out;
            }
            if (!result.image) {
                out.error = strdup((result.failure ?: @"截图失败").UTF8String); return out;
            }
            CFAbsoluteTime conversionStarted = CFAbsoluteTimeGetCurrent();
            out = ms_convert_image(result.image);
            out.conversion_ms = (CFAbsoluteTimeGetCurrent() - conversionStarted) * 1000;
            out.metadata_ms = result.metadata_ms;
            out.capture_ms = result.capture_ms;
            return out;
        }
        out.error = strdup("需要 macOS 14 或更高版本"); return out;
    }
}

MSFrame ms_capture(uint32_t display_id) {
    return ms_capture_display(display_id, false, 0, 0, 0, 0);
}

MSFrame ms_capture_rect(uint32_t display_id, double x, double y, double width, double height) {
    return ms_capture_display(display_id, true, x, y, width, height);
}

void ms_free_frame(MSFrame frame) { free(frame.pixels); free(frame.error); }

void ms_draw_text(unsigned char *pixels, int width, int height, int stride,
                  double x, double y, double size, const char *text, double red, double green, double blue) {
    @autoreleasepool {
        CGColorSpaceRef space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
        CGContextRef ctx = CGBitmapContextCreate(pixels, width, height, 8, stride, space,
            kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big);
        CGColorSpaceRelease(space);
        if (!ctx) return;
        // Bitmap rows are top to bottom. Flip glyphs and use top-left coordinates.
        CGContextTranslateCTM(ctx, 0, height);
        CGContextScaleCTM(ctx, 1, -1);
        CGContextSetTextMatrix(ctx, CGAffineTransformMakeScale(1, -1));
        NSFont *font = [NSFont systemFontOfSize:size weight:NSFontWeightSemibold];
        NSAttributedString *str = [[NSAttributedString alloc] initWithString:
            [NSString stringWithUTF8String:text] attributes:@{
                NSFontAttributeName: font,
                NSForegroundColorAttributeName: [NSColor colorWithSRGBRed:red green:green blue:blue alpha:1]
            }];
        CTLineRef line = CTLineCreateWithAttributedString((__bridge CFAttributedStringRef)str);
        CGContextSetTextPosition(ctx, x, y + size);
        CTLineDraw(line, ctx);
        CFRelease(line);
        CGContextRelease(ctx);
    }
}
