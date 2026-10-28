#import <AppKit/AppKit.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <CoreText/CoreText.h>
#include "capture_darwin.h"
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

MSFrame ms_capture(uint32_t display_id) {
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
                config.width = (size_t)llround(filter.contentRect.size.width * filter.pointPixelScale);
                config.height = (size_t)llround(filter.contentRect.size.height * filter.pointPixelScale);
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
            out.width = CGImageGetWidth(result.image);
            out.metadata_ms = result.metadata_ms;
            out.capture_ms = result.capture_ms;
            CFAbsoluteTime conversionStarted = CFAbsoluteTimeGetCurrent();
            out.height = CGImageGetHeight(result.image);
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
            CGContextDrawImage(ctx, CGRectMake(0, 0, out.width, out.height), result.image);
            CGContextRelease(ctx);
            out.conversion_ms = (CFAbsoluteTimeGetCurrent() - conversionStarted) * 1000;
            return out;
        }
        out.error = strdup("需要 macOS 14 或更高版本"); return out;
    }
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
