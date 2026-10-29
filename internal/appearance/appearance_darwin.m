#import <AppKit/AppKit.h>
#import <stdatomic.h>
#include "appearance_darwin.h"

static atomic_bool reduceTransparency;
static id accessibilityObserver;

void ksana_appearance_initialize(void) {
    NSCAssert(NSThread.isMainThread, @"Appearance setup requires the UI thread");
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        NSWorkspace *workspace = NSWorkspace.sharedWorkspace;
        atomic_store(&reduceTransparency, workspace.accessibilityDisplayShouldReduceTransparency);
        accessibilityObserver = [workspace.notificationCenter
            addObserverForName:NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification
            object:nil queue:NSOperationQueue.mainQueue usingBlock:^(NSNotification *note) {
                atomic_store(&reduceTransparency, NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceTransparency);
            }];
    });
}

int ksana_reduce_transparency(void) { return atomic_load(&reduceTransparency); }
int ksana_liquid_glass_available(void) { return NSClassFromString(@"NSGlassEffectView") != Nil; }

static int materialInView(NSView *view) {
    Class glassClass = NSClassFromString(@"NSGlassEffectView");
    if (glassClass && [view isKindOfClass:glassClass]) return 2;
    int result = [view isKindOfClass:NSVisualEffectView.class] ? 1 : 0;
    for (NSView *child in view.subviews) {
        result = MAX(result, materialInView(child));
        if (result == 2) return result;
    }
    return result;
}

int ksana_window_material(uintptr_t handle) {
    NSCAssert(NSThread.isMainThread, @"Material verification requires the UI thread");
    NSWindow *window = (__bridge NSWindow *)(void *)handle;
    return window ? materialInView(window.contentView) : 0;
}

static void squareMaterialInView(NSView *view) {
    if (@available(macOS 26.0, *)) {
        if ([view isKindOfClass:NSGlassEffectView.class]) {
            ((NSGlassEffectView *)view).cornerRadius = 0;
        }
    }
    for (NSView *child in view.subviews) squareMaterialInView(child);
}

void ksana_square_window_material(uintptr_t handle) {
    NSCAssert(NSThread.isMainThread, @"Material setup requires the UI thread");
    NSWindow *window = (__bridge NSWindow *)(void *)handle;
    if (window) squareMaterialInView(window.contentView);
}
