//go:build darwin

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"structs"
	"sync"
	"unicode/utf8"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	nsApplicationActivationPolicyAccessory = 1
	nsWindowStyleMaskBorderless            = 0
	nsBackingStoreBuffered                 = 2
	nsEventTypeKeyDown                     = 10
	nsKeyCodeEscape                        = 53
)

func maybeRunQuickLookHelper(args []string) (bool, error) {
	if len(args) == 0 || args[0] != quickLookHelperFlag {
		return false, nil
	}
	if len(args) != 2 {
		return true, errors.New("internal Quick Look helper requires one file or directory path")
	}
	return true, runQuickLookHelper(args[1])
}

func runQuickLookHelper(path string) error {
	if !utf8.ValidString(path) {
		return errors.New("path is not valid UTF-8")
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("cannot access %q: %w", path, err)
	}
	if !info.Mode().IsRegular() && !info.IsDir() {
		return fmt.Errorf("%q is not a regular file or directory", path)
	}

	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("cannot resolve %q: %w", path, err)
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return runQuickLookPanel(absolutePath)
}

type quickLookPoint struct {
	_ structs.HostLayout
	x float64
	y float64
}

type quickLookSize struct {
	_      structs.HostLayout
	width  float64
	height float64
}

type quickLookRect struct {
	_      structs.HostLayout
	origin quickLookPoint
	size   quickLookSize
}

var (
	quickLookClassOnce sync.Once
	quickLookClasses   struct {
		item        objc.Class
		dataSource  objc.Class
		delegate    objc.Class
		controller  objc.Class
		hostWindow  objc.Class
		appDelegate objc.Class
		err         error
	}

	quickLookState struct {
		app             objc.ID
		panel           objc.ID
		item            objc.ID
		dataSource      objc.ID
		delegate        objc.ID
		controller      objc.ID
		appDelegate     objc.ID
		hostWindow      objc.ID
		url             objc.ID
		controlAcquired bool
		acceptsCalls    int
		activated       bool
		startupStarted  bool
		startupErr      error
	}
)

func runQuickLookPanel(path string) error {
	for _, framework := range []string{
		"/System/Library/Frameworks/Foundation.framework/Foundation",
		"/System/Library/Frameworks/AppKit.framework/AppKit",
		"/System/Library/Frameworks/QuickLookUI.framework/QuickLookUI",
	} {
		if _, err := purego.Dlopen(framework, purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
			return fmt.Errorf("load %s: %w", filepath.Base(filepath.Dir(framework)), err)
		}
	}

	if err := registerQuickLookClasses(); err != nil {
		return err
	}

	poolClass := objc.GetClass("NSAutoreleasePool")
	pool := sendID(objc.ID(poolClass), "alloc")
	pool = sendID(pool, "init")
	defer sendID(pool, "drain")

	appClass := objc.GetClass("NSApplication")
	if appClass == 0 {
		return errors.New("NSApplication is unavailable")
	}
	app := sendID(objc.ID(appClass), "sharedApplication")
	if app == 0 {
		return errors.New("could not create NSApplication")
	}
	quickLookState.app = app
	if !objc.Send[bool](app, selector("setActivationPolicy:"), nsApplicationActivationPolicyAccessory) {
		return errors.New("could not set the accessory activation policy")
	}

	stringClass := objc.GetClass("NSString")
	pathString := objc.Send[objc.ID](objc.ID(stringClass), selector("stringWithUTF8String:"), path+"\x00")
	urlClass := objc.GetClass("NSURL")
	quickLookState.url = objc.Send[objc.ID](objc.ID(urlClass), selector("fileURLWithPath:"), pathString)
	if quickLookState.url == 0 {
		return errors.New("could not create a file URL")
	}

	quickLookState.item = sendID(objc.ID(quickLookClasses.item), "new")
	quickLookState.dataSource = sendID(objc.ID(quickLookClasses.dataSource), "new")
	quickLookState.delegate = sendID(objc.ID(quickLookClasses.delegate), "new")
	quickLookState.controller = sendID(objc.ID(quickLookClasses.controller), "new")
	quickLookState.appDelegate = sendID(objc.ID(quickLookClasses.appDelegate), "new")
	if quickLookState.item == 0 || quickLookState.dataSource == 0 ||
		quickLookState.delegate == 0 || quickLookState.controller == 0 ||
		quickLookState.appDelegate == 0 {
		return errors.New("could not initialize Quick Look responder objects")
	}

	window := objc.Send[objc.ID](
		objc.ID(quickLookClasses.hostWindow),
		selector("alloc"),
	)
	window = objc.Send[objc.ID](
		window,
		selector("initWithContentRect:styleMask:backing:defer:"),
		quickLookRect{size: quickLookSize{width: 1, height: 1}},
		nsWindowStyleMaskBorderless,
		nsBackingStoreBuffered,
		false,
	)
	if window == 0 {
		return errors.New("could not create the AppKit host window")
	}
	quickLookState.hostWindow = window
	sendID(window, "setOpaque:", false)
	clearColor := sendID(objc.ID(objc.GetClass("NSColor")), "clearColor")
	sendID(window, "setBackgroundColor:", clearColor)
	sendID(window, "setAlphaValue:", float64(0))
	sendID(window, "setIgnoresMouseEvents:", true)
	sendID(window, "setReleasedWhenClosed:", false)
	sendID(window, "setNextResponder:", quickLookState.controller)
	sendID(quickLookState.controller, "setNextResponder:", app)

	panelClass := objc.GetClass("QLPreviewPanel")
	quickLookState.panel = objc.Send[objc.ID](objc.ID(panelClass), selector("sharedPreviewPanel"))
	if quickLookState.panel == 0 {
		return errors.New("could not create the shared Quick Look panel")
	}

	sendID(app, "setDelegate:", quickLookState.appDelegate)
	sendID(
		quickLookState.appDelegate,
		"performSelector:withObject:afterDelay:",
		selector("lxQuickLookActivationTimeout"),
		objc.ID(0),
		float64(3),
	)
	sendID(app, "activateIgnoringOtherApps:", true)
	sendID(app, "run")
	sendID(quickLookState.panel, "orderOut:", objc.ID(0))
	sendID(window, "orderOut:", objc.ID(0))
	if quickLookState.startupErr != nil {
		return quickLookState.startupErr
	}
	if !quickLookState.startupStarted {
		return errors.New("Quick Look helper exited before it opened a preview")
	}
	return quickLookState.startupErr
}

func registerQuickLookClasses() error {
	quickLookClassOnce.Do(func() {
		for _, name := range []string{
			"NSObject",
			"NSResponder",
			"NSWindow",
		} {
			if objc.GetClass(name) == 0 {
				quickLookClasses.err = fmt.Errorf("%s is unavailable", name)
				return
			}
		}

		protocols := make(map[string]*objc.Protocol, 4)
		for _, name := range []string{
			"QLPreviewItem",
			"QLPreviewPanelDataSource",
			"QLPreviewPanelDelegate",
		} {
			protocol := objc.GetProtocol(name)
			if protocol == nil {
				quickLookClasses.err = fmt.Errorf("%s protocol is unavailable", name)
				return
			}
			protocols[name] = protocol
		}

		var err error
		quickLookClasses.item, err = objc.RegisterClass(
			"LXQuickLookPreviewItem",
			objc.GetClass("NSObject"),
			[]*objc.Protocol{protocols["QLPreviewItem"]},
			nil,
			[]objc.MethodDef{{
				Cmd: selector("previewItemURL"),
				Fn: func(_ objc.ID, _ objc.SEL) objc.ID {
					return quickLookState.url
				},
			}},
		)
		if err != nil {
			quickLookClasses.err = fmt.Errorf("register preview item: %w", err)
			return
		}

		quickLookClasses.dataSource, err = objc.RegisterClass(
			"LXQuickLookDataSource",
			objc.GetClass("NSObject"),
			[]*objc.Protocol{protocols["QLPreviewPanelDataSource"]},
			nil,
			[]objc.MethodDef{
				{
					Cmd: selector("numberOfPreviewItemsInPreviewPanel:"),
					Fn:  quickLookNumberOfPreviewItems,
				},
				{
					Cmd: selector("previewPanel:previewItemAtIndex:"),
					Fn:  quickLookPreviewItemAtIndex,
				},
			},
		)
		if err != nil {
			quickLookClasses.err = fmt.Errorf("register preview data source: %w", err)
			return
		}

		quickLookClasses.delegate, err = objc.RegisterClass(
			"LXQuickLookPanelDelegate",
			objc.GetClass("NSObject"),
			[]*objc.Protocol{protocols["QLPreviewPanelDelegate"]},
			nil,
			[]objc.MethodDef{
				{
					Cmd: selector("previewPanel:handleEvent:"),
					Fn:  quickLookPanelHandleEvent,
				},
				{
					Cmd: selector("windowWillClose:"),
					Fn:  quickLookPanelWindowWillClose,
				},
			},
		)
		if err != nil {
			quickLookClasses.err = fmt.Errorf("register preview panel delegate: %w", err)
			return
		}

		quickLookClasses.controller, err = objc.RegisterClass(
			"LXQuickLookPanelController",
			objc.GetClass("NSResponder"),
			nil,
			nil,
			[]objc.MethodDef{
				{
					Cmd: selector("acceptsFirstResponder"),
					Fn: func(_ objc.ID, _ objc.SEL) bool {
						return true
					},
				},
				{
					Cmd: selector("acceptsPreviewPanelControl:"),
					Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) bool {
						quickLookState.acceptsCalls++
						return true
					},
				},
				{
					Cmd: selector("beginPreviewPanelControl:"),
					Fn:  quickLookPanelBeginControl,
				},
				{
					Cmd: selector("endPreviewPanelControl:"),
					Fn:  quickLookPanelEndControl,
				},
			},
		)
		if err != nil {
			quickLookClasses.err = fmt.Errorf("register panel controller: %w", err)
			return
		}

		quickLookClasses.hostWindow, err = objc.RegisterClass(
			"LXQuickLookHostWindow",
			objc.GetClass("NSWindow"),
			nil,
			nil,
			[]objc.MethodDef{{
				Cmd: selector("canBecomeKeyWindow"),
				Fn: func(_ objc.ID, _ objc.SEL) bool {
					return true
				},
			}},
		)
		if err != nil {
			quickLookClasses.err = fmt.Errorf("register host window: %w", err)
			return
		}

		quickLookClasses.appDelegate, err = objc.RegisterClass(
			"LXQuickLookApplicationDelegate",
			objc.GetClass("NSObject"),
			nil,
			nil,
			[]objc.MethodDef{
				{
					Cmd: selector("applicationDidBecomeActive:"),
					Fn:  quickLookApplicationDidBecomeActive,
				},
				{
					Cmd: selector("lxQuickLookShowPanel"),
					Fn:  quickLookShowPanel,
				},
				{
					Cmd: selector("lxQuickLookActivationTimeout"),
					Fn:  quickLookActivationTimeout,
				},
			},
		)
		if err != nil {
			quickLookClasses.err = fmt.Errorf("register application delegate: %w", err)
		}
	})
	return quickLookClasses.err
}

func quickLookApplicationDidBecomeActive(_ objc.ID, _ objc.SEL, _ objc.ID) {
	quickLookState.activated = true
	sendID(
		quickLookState.appDelegate,
		"performSelector:withObject:afterDelay:",
		selector("lxQuickLookShowPanel"),
		objc.ID(0),
		float64(0.1),
	)
}

func quickLookActivationTimeout(_ objc.ID, _ objc.SEL) {
	if quickLookState.startupStarted {
		return
	}
	if !quickLookState.activated {
		quickLookState.startupErr = fmt.Errorf(
			"accessory helper did not activate (active=%t policy=%d)",
			objc.Send[bool](quickLookState.app, selector("isActive")),
			objc.Send[int](quickLookState.app, selector("activationPolicy")),
		)
	} else {
		quickLookState.startupErr = errors.New("accessory helper activated but did not open a preview")
	}
	sendID(quickLookState.app, "stop:", objc.ID(0))
}

func quickLookShowPanel(_ objc.ID, _ objc.SEL) {
	if quickLookState.startupStarted {
		return
	}

	window := quickLookState.hostWindow
	sendID(window, "makeKeyAndOrderFront:", objc.ID(0))
	if !objc.Send[bool](window, selector("isKeyWindow")) {
		quickLookState.startupErr = errors.New("the accessory helper could not make its host window key")
		sendID(quickLookState.app, "stop:", objc.ID(0))
		return
	}
	if !objc.Send[bool](window, selector("makeFirstResponder:"), quickLookState.controller) {
		quickLookState.startupErr = errors.New("could not install the Quick Look controller in the host responder chain")
		sendID(quickLookState.app, "stop:", objc.ID(0))
		return
	}

	sendID(quickLookState.panel, "updateController")
	if current := objc.Send[objc.ID](quickLookState.panel, selector("currentController")); current != quickLookState.controller {
		sendID(quickLookState.panel, "makeKeyAndOrderFront:", objc.ID(0))
		sendID(quickLookState.panel, "updateController")
	}
	if current := objc.Send[objc.ID](quickLookState.panel, selector("currentController")); current != quickLookState.controller {
		keyWindow := objc.Send[objc.ID](quickLookState.app, selector("keyWindow"))
		firstResponder := objc.Send[objc.ID](window, selector("firstResponder"))
		quickLookState.startupErr = fmt.Errorf(
			"Quick Look panel did not accept the helper responder (active=%t policy=%d visible=%t canKey=%t keyWindow=%#x hostKey=%t firstResponder=%#x controller=%#x acceptsCalls=%d currentController=%#x)",
			objc.Send[bool](quickLookState.app, selector("isActive")),
			objc.Send[int](quickLookState.app, selector("activationPolicy")),
			objc.Send[bool](window, selector("isVisible")),
			objc.Send[bool](window, selector("canBecomeKeyWindow")),
			keyWindow,
			objc.Send[bool](window, selector("isKeyWindow")),
			firstResponder,
			quickLookState.controller,
			quickLookState.acceptsCalls,
			current,
		)
		sendID(quickLookState.panel, "orderOut:", objc.ID(0))
		sendID(window, "orderOut:", objc.ID(0))
		sendID(quickLookState.app, "stop:", objc.ID(0))
		return
	}
	if !quickLookState.controlAcquired {
		quickLookState.startupErr = errors.New("Quick Look did not begin control of its shared panel")
		sendID(quickLookState.panel, "orderOut:", objc.ID(0))
		sendID(window, "orderOut:", objc.ID(0))
		sendID(quickLookState.app, "stop:", objc.ID(0))
		return
	}

	quickLookState.startupStarted = true
	sendID(quickLookState.panel, "makeKeyAndOrderFront:", objc.ID(0))
	if !objc.Send[bool](quickLookState.panel, selector("isVisible")) {
		quickLookState.startupStarted = false
		quickLookState.startupErr = errors.New("Quick Look panel did not become visible")
		sendID(quickLookState.app, "stop:", objc.ID(0))
		return
	}
}

func quickLookNumberOfPreviewItems(_ objc.ID, _ objc.SEL, _ objc.ID) int {
	return 1
}

func quickLookPreviewItemAtIndex(_ objc.ID, _ objc.SEL, _ objc.ID, index int) objc.ID {
	if index != 0 {
		return objc.ID(0)
	}
	return quickLookState.item
}

func quickLookPanelBeginControl(_ objc.ID, _ objc.SEL, panel objc.ID) {
	quickLookState.panel = panel
	sendID(panel, "setDataSource:", quickLookState.dataSource)
	sendID(panel, "setDelegate:", quickLookState.delegate)
	sendID(panel, "reloadData")
	sendID(panel, "setCurrentPreviewItemIndex:", 0)
	quickLookState.controlAcquired = true
}

func quickLookPanelEndControl(_ objc.ID, _ objc.SEL, panel objc.ID) {
	sendID(panel, "setDataSource:", objc.ID(0))
	sendID(panel, "setDelegate:", objc.ID(0))
	quickLookState.controlAcquired = false
}

func quickLookPanelHandleEvent(_ objc.ID, _ objc.SEL, panel, event objc.ID) bool {
	eventType := objc.Send[int](event, selector("type"))
	keyCode := objc.Send[uint16](event, selector("keyCode"))
	if eventType != nsEventTypeKeyDown || keyCode != nsKeyCodeEscape {
		return false
	}
	sendID(panel, "orderOut:", objc.ID(0))
	sendID(quickLookState.app, "stop:", objc.ID(0))
	return true
}

func quickLookPanelWindowWillClose(_ objc.ID, _ objc.SEL, notification objc.ID) {
	window := objc.Send[objc.ID](notification, selector("object"))
	if window == quickLookState.panel {
		sendID(quickLookState.app, "stop:", objc.ID(0))
	}
}

func sendID(object objc.ID, name string, args ...any) objc.ID {
	return object.Send(selector(name), args...)
}

func selector(name string) objc.SEL {
	return objc.RegisterName(name)
}
