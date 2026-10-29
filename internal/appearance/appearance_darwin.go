//go:build darwin && cgo

// Package appearance inspects native window materials and system preferences.
package appearance

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -fblocks -mmacosx-version-min=14.0
#cgo LDFLAGS: -framework AppKit
#include "appearance_darwin.h"
*/
import "C"

// Initialize must run on the UI thread before creating windows.
func Initialize() { C.ksana_appearance_initialize() }

// ReduceTransparency reads an atomic cache, not AppKit, on the rendering path.
func ReduceTransparency() bool { return C.ksana_reduce_transparency() != 0 }

// WindowMaterial inspects the actual AppKit hierarchy on the UI thread:
// 0 means no system material, 1 a legacy visual effect, 2 Liquid Glass.
func WindowMaterial(handle uintptr) int { return int(C.ksana_window_material(C.uintptr_t(handle))) }

func NativeGlassAvailable() bool { return C.ksana_liquid_glass_available() != 0 }

// SquareWindowMaterial joins the material flush to the title bar.
// The system still clips the outer window corners. Call on the UI thread.
func SquareWindowMaterial(handle uintptr) { C.ksana_square_window_material(C.uintptr_t(handle)) }
