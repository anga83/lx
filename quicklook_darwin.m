#import <AppKit/AppKit.h>
#import <QuickLookUI/QuickLookUI.h>

@interface LXQuickLookItem : NSObject <QLPreviewItem> {
	NSURL *_url;
	NSString *_title;
}
- (instancetype)initWithURL:(NSURL *)url;
@end

@implementation LXQuickLookItem
- (instancetype)initWithURL:(NSURL *)url {
	self = [super init];
	if (self != nil) {
		_url = [url retain];
		_title = [[url lastPathComponent] copy];
	}
	return self;
}

- (NSURL *)previewItemURL {
	return _url;
}

- (NSString *)previewItemTitle {
	return _title;
}

- (void)dealloc {
	[_url release];
	[_title release];
	[super dealloc];
}
@end

@interface LXQuickLookController : NSResponder <QLPreviewPanelDataSource, QLPreviewPanelDelegate> {
	LXQuickLookItem *_item;
}
- (instancetype)initWithURL:(NSURL *)url;
@end

@implementation LXQuickLookController
- (instancetype)initWithURL:(NSURL *)url {
	self = [super init];
	if (self != nil) {
		_item = [[LXQuickLookItem alloc] initWithURL:url];
	}
	return self;
}

- (BOOL)acceptsFirstResponder {
	return YES;
}

- (BOOL)acceptsPreviewPanelControl:(QLPreviewPanel *)panel {
	return YES;
}

- (void)beginPreviewPanelControl:(QLPreviewPanel *)panel {
	panel.dataSource = self;
	panel.delegate = self;
	[panel reloadData];
	panel.currentPreviewItemIndex = 0;
}

- (void)endPreviewPanelControl:(QLPreviewPanel *)panel {
	panel.dataSource = nil;
	panel.delegate = nil;
}

- (NSInteger)numberOfPreviewItemsInPreviewPanel:(QLPreviewPanel *)panel {
	return 1;
}

- (id<QLPreviewItem>)previewPanel:(QLPreviewPanel *)panel previewItemAtIndex:(NSInteger)index {
	return index == 0 ? _item : nil;
}

- (BOOL)previewPanel:(QLPreviewPanel *)panel handleEvent:(NSEvent *)event {
	if (event.type == NSEventTypeKeyDown && event.keyCode == 53) {
		[panel orderOut:nil];
		[NSApp stopModal];
		return YES;
	}
	return NO;
}

- (void)windowWillClose:(NSNotification *)notification {
	if (notification.object == [QLPreviewPanel sharedPreviewPanel]) {
		[NSApp stopModal];
	}
}

- (void)dealloc {
	[_item release];
	[super dealloc];
}
@end

const char *lx_quicklook_preview(const char *path) {
	@autoreleasepool {
		NSApplication *application = [NSApplication sharedApplication];
		if (![application setActivationPolicy:NSApplicationActivationPolicyAccessory]) {
			return "Could not set Quick Look activation policy";
		}

		NSString *filePath = [NSString stringWithUTF8String:path];
		if (filePath == nil) {
			return "Could not decode Quick Look path";
		}

		NSURL *url = [NSURL fileURLWithPath:filePath];
		LXQuickLookController *controller = [[LXQuickLookController alloc] initWithURL:url];
		QLPreviewPanel *panel = [QLPreviewPanel sharedPreviewPanel];
		NSResponder *previousResponder = [[panel nextResponder] retain];
		NSResponder *previousFirstResponder = [[panel firstResponder] retain];

		[panel setNextResponder:controller];
		[application activateIgnoringOtherApps:YES];
		[panel makeKeyAndOrderFront:nil];
		if (![panel makeFirstResponder:controller]) {
			[panel orderOut:nil];
			[panel setNextResponder:previousResponder];
			[previousResponder release];
			[previousFirstResponder release];
			[controller release];
			return "Could not set the Quick Look panel's first responder";
		}
		[panel updateController];
		if (panel.currentController != controller) {
			[panel orderOut:nil];
			if (previousFirstResponder != nil) {
				[panel makeFirstResponder:previousFirstResponder];
			}
			[panel setNextResponder:previousResponder];
			[previousResponder release];
			[previousFirstResponder release];
			[controller release];
			return "Could not take control of the Quick Look panel";
		}
		[application runModalForWindow:panel];

		[panel orderOut:nil];
		if (previousFirstResponder != nil) {
			[panel makeFirstResponder:previousFirstResponder];
		}
		[panel setNextResponder:previousResponder];
		[panel setDelegate:nil];
		[panel setDataSource:nil];
		[previousResponder release];
		[previousFirstResponder release];
		[controller release];
		return NULL;
	}
}
