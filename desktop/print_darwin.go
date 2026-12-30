//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

// findWebView returns the first WKWebView in the view hierarchy of view.
static WKWebView *findWebView(NSView *view) {
	if ([view isKindOfClass:[WKWebView class]]) {
		return (WKWebView *)view;
	}
	for (NSView *sub in view.subviews) {
		WKWebView *found = findWebView(sub);
		if (found != nil) {
			return found;
		}
	}
	return nil;
}

// printWebView opens the print panel for the webview of nsWindow (the main
// window, or NSApp's main/key window when nil) on A4 portrait with 15 mm
// margins. Wails' own print uses automatic pagination and the shared print
// info (landscape, no margins). Wails v3 places the WKWebView as a subview of
// the window's content view, so it is found by walking the hierarchy.
static void printWebView(void *nsWindow) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *window = (__bridge NSWindow *)nsWindow;
		if (window == nil) {
			window = [NSApp mainWindow];
		}
		if (window == nil) {
			window = [NSApp keyWindow];
		}
		if (window == nil) {
			return;
		}
		WKWebView *webView = findWebView(window.contentView);
		if (webView == nil) {
			return;
		}

		NSPrintInfo *info = [[NSPrintInfo sharedPrintInfo] copy];
		const CGFloat margin = 15.0 / 25.4 * 72.0; // 15 mm in points
		info.paperName = @"iso-a4";
		info.paperSize = NSMakeSize(595.28, 841.89); // A4 in points
		info.orientation = NSPaperOrientationPortrait;
		info.leftMargin = margin;
		info.rightMargin = margin;
		info.topMargin = margin;
		info.bottomMargin = margin;
		info.horizontalPagination = NSPrintingPaginationModeFit;
		info.verticalPagination = NSPrintingPaginationModeAutomatic;
		info.horizontallyCentered = NO;
		info.verticallyCentered = NO;

		NSPrintOperation *op = [webView printOperationWithPrintInfo:info];
		op.showsPrintPanel = YES;
		op.showsProgressPanel = YES;
		// WKWebView prints a blank page unless the operation's view has a frame.
		op.view.frame = webView.bounds;
		[op runOperationModalForWindow:window delegate:nil didRunSelector:nil contextInfo:nil];
	});
}
*/
import "C"

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// printPage opens the native macOS print panel for the window's webview.
func printPage(w *application.WebviewWindow) {
	var nsWindow unsafe.Pointer
	if w != nil {
		nsWindow = w.NativeWindow()
	}
	C.printWebView(nsWindow)
}
