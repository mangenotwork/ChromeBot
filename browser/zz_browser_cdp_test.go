package browser

// zz_browser_cdp_test.go: coverage for the generated CDP* wrappers (prefix cdX).
//
// Strategy: the 474 exported CDP* functions are invoked reflectively, first
// with zero values (parameter-validation branches) and then with dummy
// non-zero values (string "{}", int 1, bool true, struct zero value). Every
// call runs in its own goroutine with a watchdog; panic and hang are recorded
// and reported via t.Logf / t.Fatalf-on-hang. No assertion is made on the
// returned CDP payloads in the bulk pass.
//
// A few representatives get exact assertions (response contains id/result)
// and a silent-server timeout check.

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

type cdXNamedFn struct {
	Name string
	Fn   any
}

type cdXCallResult struct {
	Panicked any
	Hung     bool
	Err      error
	Content  string
}

var cdXErrType = reflect.TypeOf((*error)(nil)).Elem()

type cdXStats struct {
	Total      int
	OK         int
	Err        int
	Panic      int
	Hang       int
	PanicNames []string
	HangNames  []string
	ErrNames   []string
}

func (s *cdXStats) String() string {
	return fmt.Sprintf("total=%d ok=%d err=%d panic=%d hang=%d", s.Total, s.OK, s.Err, s.Panic, s.Hang)
}

func cdXDummyValue(t reflect.Type) reflect.Value {
	switch t.Kind() {
	case reflect.String:
		// "{}" is a non-empty string and a syntactically valid JSON object, so
		// wrappers that embed the argument as raw JSON still get a well formed
		// request (with "d" they would send invalid JSON and time out).
		// Convert so named string types (CDP enum params) accept it too.
		return reflect.ValueOf("{}").Convert(t)
	case reflect.Bool:
		return reflect.ValueOf(true).Convert(t)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return reflect.ValueOf(1).Convert(t)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return reflect.ValueOf(1).Convert(t)
	case reflect.Float32, reflect.Float64:
		return reflect.ValueOf(1.0).Convert(t)
	case reflect.Slice:
		v := reflect.MakeSlice(t, 1, 1)
		v.Index(0).Set(cdXDummyValue(t.Elem()))
		return v
	case reflect.Array:
		v := reflect.New(t).Elem()
		for i := 0; i < t.Len(); i++ {
			v.Index(i).Set(cdXDummyValue(t.Elem()))
		}
		return v
	case reflect.Map:
		return reflect.MakeMap(t)
	case reflect.Func:
		return reflect.MakeFunc(t, func([]reflect.Value) []reflect.Value { return nil })
	case reflect.Struct:
		return reflect.Zero(t)
	case reflect.Interface, reflect.Ptr:
		return reflect.Zero(t)
	default:
		return reflect.Zero(t)
	}
}

func cdXBuildArgs(fn reflect.Value, dummy bool) []reflect.Value {
	t := fn.Type()
	n := t.NumIn()
	variadic := t.IsVariadic()
	fixed := n
	if variadic {
		fixed--
	}
	args := make([]reflect.Value, 0, n)
	for i := 0; i < fixed; i++ {
		if dummy {
			args = append(args, cdXDummyValue(t.In(i)))
			continue
		}
		// A zero (nil) func-typed argument is lethal here: some wrappers hand
		// callbacks to a spawned goroutine (CDPExtensionsTriggerActionWithCallback),
		// where a nil call panics outside any recoverable stack. Use a no-op
		// function instead so the process survives.
		if t.In(i).Kind() == reflect.Func {
			args = append(args, cdXDummyValue(t.In(i)))
			continue
		}
		args = append(args, reflect.Zero(t.In(i)))
	}
	if variadic {
		et := t.In(n - 1).Elem()
		if dummy {
			args = append(args, cdXDummyValue(et))
		}
	}
	return args
}

func cdXInvoke(name string, fn any, args []reflect.Value, watchdog time.Duration) cdXCallResult {
	done := make(chan cdXCallResult, 1)
	go func() {
		var res cdXCallResult
		defer func() {
			if r := recover(); r != nil {
				res.Panicked = r
			}
			done <- res
		}()
		vals := reflect.ValueOf(fn).Call(args)
		if len(vals) > 0 {
			last := vals[len(vals)-1]
			if last.Type() == cdXErrType {
				if !last.IsNil() {
					res.Err = last.Interface().(error)
				}
			}
			for i := 0; i < len(vals); i++ {
				if vals[i].Kind() == reflect.String {
					res.Content = vals[i].String()
				}
			}
		}
	}()
	select {
	case res := <-done:
		return res
	case <-time.After(watchdog):
		return cdXCallResult{Hung: true}
	}
}

func cdXRecord(stats *cdXStats, phase, name string, res cdXCallResult) {
	stats.Total++
	switch {
	case res.Hung:
		stats.Hang++
		stats.HangNames = append(stats.HangNames, phase+":"+name)
	case res.Panicked != nil:
		stats.Panic++
		stats.PanicNames = append(stats.PanicNames, phase+":"+name+" => "+fmt.Sprint(res.Panicked))
	case res.Err != nil:
		stats.Err++
		stats.ErrNames = append(stats.ErrNames, phase+":"+name+" => "+res.Err.Error())
	default:
		stats.OK++
	}
}

func cdXFmtNames(names []string, limit int) string {
	if len(names) <= limit {
		return strings.Join(names, "; ")
	}
	return strings.Join(names[:limit], "; ") + fmt.Sprintf("; ... (+%d more)", len(names)-limit)
}

func TestCdXBrowserClose(t *testing.T) {
	f := hpXStartFakeCDP(t)
	hpXResetGlobals(t)
	chromeInstance = &ChromeProcess{Port: hpXPort(t, f), NextID: brXUniqueIDBase()}
	isInitialized = true
	if !DefaultBrowserWS() {
		t.Fatalf("DefaultBrowserWS() = false")
	}
	content, err := CDPBrowserClose()
	if err != nil {
		t.Fatalf("CDPBrowserClose err = %v", err)
	}
	if !strings.Contains(content, `"id"`) || !strings.Contains(content, `"result"`) {
		t.Fatalf("CDPBrowserClose content = %q, want id/result", content)
	}
	if chromeInstance.BrowserWSConn != nil {
		t.Fatalf("BrowserWSConn should be closed and nil after Browser.close")
	}
}

func TestCdXEmulationAndRuntime(t *testing.T) {
	f := hpXStartFakeCDP(t)
	hpXResetGlobals(t)
	chromeInstance = &ChromeProcess{Port: hpXPort(t, f), NextID: brXUniqueIDBase()}
	isInitialized = true

	content, err := CDPEmulationSetDeviceMetricsOverride(`{"width":100,"height":200,"deviceScaleFactor":1,"mobile":false}`)
	if err != nil {
		t.Fatalf("CDPEmulationSetDeviceMetricsOverride err = %v", err)
	}
	if !strings.Contains(content, `"id"`) || !strings.Contains(content, `"result"`) {
		t.Fatalf("Emulation content = %q, want id/result", content)
	}

	content, err = CDPRuntimeEvaluate("1+1", true, false)
	if err != nil {
		t.Fatalf("CDPRuntimeEvaluate err = %v", err)
	}
	if !strings.Contains(content, `"id"`) || !strings.Contains(content, `"result"`) {
		t.Fatalf("RuntimeEvaluate content = %q, want id/result", content)
	}

	// Invalid params must not panic: the wrapper checks/branches on the JSON.
	if _, err := CDPEmulationSetDeviceMetricsOverride(""); err == nil {
		t.Logf("CDPEmulationSetDeviceMetricsOverride(\"\") accepted empty params")
	}
}

func TestCdXSilentServerTimeout(t *testing.T) {
	t.Run("browser-close", func(t *testing.T) {
		f := brXStartFake(t)
		f.setSilent(true)
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{Port: f.port(t), NextID: brXUniqueIDBase()}
		isInitialized = true
		start := time.Now()
		content, err := CDPBrowserClose()
		el := time.Since(start)
		if err == nil {
			t.Fatalf("CDPBrowserClose did not time out, content = %q", content)
		}
		if el < 4*time.Second || el > 9*time.Second {
			t.Fatalf("CDPBrowserClose timeout took %v, want ~5s", el)
		}
	})
	t.Run("set-device-metrics", func(t *testing.T) {
		f := brXStartFake(t)
		f.setSilent(true)
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{Port: f.port(t), NextID: brXUniqueIDBase()}
		isInitialized = true
		start := time.Now()
		content, err := CDPEmulationSetDeviceMetricsOverride("{}")
		el := time.Since(start)
		if err == nil {
			t.Fatalf("CDPEmulationSetDeviceMetricsOverride did not time out, content = %q", content)
		}
		if el < 4*time.Second || el > 9*time.Second {
			t.Fatalf("Emulation timeout took %v, want ~5s", el)
		}
	})
}

func TestCdXBulkInvoke(t *testing.T) {
	watchdog := 7 * time.Second

	zeroStats := &cdXStats{}
	t.Run("zero-values-nil-instance", func(t *testing.T) {
		brXDrain()
		hpXResetGlobals(t)
		chromeInstance = nil
		isInitialized = false
		for _, e := range cdXFns {
			brXDrain()
			args := cdXBuildArgs(reflect.ValueOf(e.Fn), false)
			res := cdXInvoke(e.Name, e.Fn, args, watchdog)
			cdXRecord(zeroStats, "zero", e.Name, res)
		}
		t.Logf("zero phase: %s", zeroStats)
		if zeroStats.Panic > 0 {
			t.Logf("zero phase panics (%d): %s", zeroStats.Panic, cdXFmtNames(zeroStats.PanicNames, 40))
		}
		if zeroStats.Total != len(cdXFns) {
			t.Fatalf("zero phase total = %d, want %d", zeroStats.Total, len(cdXFns))
		}
		if zeroStats.Hang > 0 {
			t.Fatalf("zero phase hangs: %s", cdXFmtNames(zeroStats.HangNames, 20))
		}
	})

	dummyStats := &cdXStats{}
	t.Run("dummy-values-fake-instance", func(t *testing.T) {
		f := brXStartFake(t)
		brXDrain()
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{
			Port:           f.port(t),
			NextID:         brXUniqueIDBase(),
			NowTabTargetId: "t1",
			NowTabWSUrl:    f.wsBase + "/devtools/page/t1",
		}
		isInitialized = true
		for _, e := range cdXFns {
			brXDrain()
			args := cdXBuildArgs(reflect.ValueOf(e.Fn), true)
			res := cdXInvoke(e.Name, e.Fn, args, watchdog)
			cdXRecord(dummyStats, "dummy", e.Name, res)
		}
		t.Logf("dummy phase: %s", dummyStats)
		if dummyStats.Panic > 0 {
			t.Logf("dummy phase panics (%d): %s", dummyStats.Panic, cdXFmtNames(dummyStats.PanicNames, 40))
		}
		if dummyStats.Total != len(cdXFns) {
			t.Fatalf("dummy phase total = %d, want %d", dummyStats.Total, len(cdXFns))
		}
		if dummyStats.Hang > 0 {
			t.Fatalf("dummy phase hangs: %s", cdXFmtNames(dummyStats.HangNames, 20))
		}
	})

	// Summary; no fake CDP response fields are asserted here.
	sorted := make([]string, 0, len(dummyStats.ErrNames))
	sorted = append(sorted, dummyStats.ErrNames...)
	sort.Strings(sorted)
	t.Logf("CDP bulk summary: zero[%s] dummy[%s]", zeroStats, dummyStats)
	t.Logf("dummy phase errors (%d): %s", len(sorted), cdXFmtNames(sorted, 30))
}

// cdXFns lists every exported CDP* function of the browser package (generated
// from go doc; keep in sync when new wrappers are added).
var cdXFns = []cdXNamedFn{
	{"CDPBackgroundServiceClearEvents", CDPBackgroundServiceClearEvents},
	{"CDPBackgroundServiceSetRecording", CDPBackgroundServiceSetRecording},
	{"CDPBackgroundServiceStartObserving", CDPBackgroundServiceStartObserving},
	{"CDPBackgroundServiceStopObserving", CDPBackgroundServiceStopObserving},
	{"CDPBrowserClose", CDPBrowserClose},
	{"CDPBrowserGetWindowBounds", CDPBrowserGetWindowBounds},
	{"CDPBrowserGetWindowForTarget", CDPBrowserGetWindowForTarget},
	{"CDPBrowserResetPermissions", CDPBrowserResetPermissions},
	{"CDPBrowserSetContentsSize", CDPBrowserSetContentsSize},
	{"CDPBrowserSetContentsSizeFn", CDPBrowserSetContentsSizeFn},
	{"CDPBrowserSetWindowBounds", CDPBrowserSetWindowBounds},
	{"CDPCSSAddRule", CDPCSSAddRule},
	{"CDPCSSColectClassNames", CDPCSSColectClassNames},
	{"CDPCSSCreateStyleSheet", CDPCSSCreateStyleSheet},
	{"CDPCSSDisable", CDPCSSDisable},
	{"CDPCSSEnable", CDPCSSEnable},
	{"CDPCSSForcePseudoState", CDPCSSForcePseudoState},
	{"CDPCSSForceStartingStyle", CDPCSSForceStartingStyle},
	{"CDPCSSGetBackgroundColors", CDPCSSGetBackgroundColors},
	{"CDPCSSGetComputedStyleForNode", CDPCSSGetComputedStyleForNode},
	{"CDPCSSGetEnvironmentVariables", CDPCSSGetEnvironmentVariables},
	{"CDPCSSGetInlineStylesForNode", CDPCSSGetInlineStylesForNode},
	{"CDPCSSGetMatchedStylesForNode", CDPCSSGetMatchedStylesForNode},
	{"CDPCSSGetMediaQueries", CDPCSSGetMediaQueries},
	{"CDPCSSGetPlatformFontsForNode", CDPCSSGetPlatformFontsForNode},
	{"CDPCSSGetStyleSheetText", CDPCSSGetStyleSheetText},
	{"CDPCSSSetContainerQueryText", CDPCSSSetContainerQueryText},
	{"CDPCSSSetEffectivePropertyValueForNode", CDPCSSSetEffectivePropertyValueForNode},
	{"CDPCSSSetKeyframeKey", CDPCSSSetKeyframeKey},
	{"CDPCSSSetMediaText", CDPCSSSetMediaText},
	{"CDPCSSSetPropertyRulePropertyName", CDPCSSSetPropertyRulePropertyName},
	{"CDPCSSSetRuleSelector", CDPCSSSetRuleSelector},
	{"CDPCSSSetStyleSheetText", CDPCSSSetStyleSheetText},
	{"CDPCSSSetStyleTexts", CDPCSSSetStyleTexts},
	{"CDPCSSStartRuleUsageTracking", CDPCSSStartRuleUsageTracking},
	{"CDPCSSStopRuleUsageTracking", CDPCSSStopRuleUsageTracking},
	{"CDPCSSTakeCoverageDelta", CDPCSSTakeCoverageDelta},
	{"CDPCacheStorageDeleteCache", CDPCacheStorageDeleteCache},
	{"CDPCacheStorageDeleteEntry", CDPCacheStorageDeleteEntry},
	{"CDPCacheStorageRequestCacheNames", CDPCacheStorageRequestCacheNames},
	{"CDPCacheStorageRequestCachedResponse", CDPCacheStorageRequestCachedResponse},
	{"CDPDOMDebuggerGetEventListeners", CDPDOMDebuggerGetEventListeners},
	{"CDPDOMDebuggerRemoveDOMBreakpoint", CDPDOMDebuggerRemoveDOMBreakpoint},
	{"CDPDOMDebuggerRemoveEventListenerBreakpoint", CDPDOMDebuggerRemoveEventListenerBreakpoint},
	{"CDPDOMDebuggerRemoveXHRBreakpoint", CDPDOMDebuggerRemoveXHRBreakpoint},
	{"CDPDOMDebuggerSetDOMBreakpoint", CDPDOMDebuggerSetDOMBreakpoint},
	{"CDPDOMDebuggerSetEventListenerBreakpoint", CDPDOMDebuggerSetEventListenerBreakpoint},
	{"CDPDOMDebuggerSetXHRBreakpoint", CDPDOMDebuggerSetXHRBreakpoint},
	{"CDPDOMDescribeNode", CDPDOMDescribeNode},
	{"CDPDOMDisable", CDPDOMDisable},
	{"CDPDOMEnable", CDPDOMEnable},
	{"CDPDOMFocus", CDPDOMFocus},
	{"CDPDOMGetAttributes", CDPDOMGetAttributes},
	{"CDPDOMGetBoxModel", CDPDOMGetBoxModel},
	{"CDPDOMGetDocument", CDPDOMGetDocument},
	{"CDPDOMGetNodeForLocation", CDPDOMGetNodeForLocation},
	{"CDPDOMGetOuterHTML", CDPDOMGetOuterHTML},
	{"CDPDOMHideHighlight", CDPDOMHideHighlight},
	{"CDPDOMHighlightNode", CDPDOMHighlightNode},
	{"CDPDOMHighlightRect", CDPDOMHighlightRect},
	{"CDPDOMMoveTo", CDPDOMMoveTo},
	{"CDPDOMQuerySelector", CDPDOMQuerySelector},
	{"CDPDOMQuerySelectorAll", CDPDOMQuerySelectorAll},
	{"CDPDOMRemoveAttribute", CDPDOMRemoveAttribute},
	{"CDPDOMRemoveNode", CDPDOMRemoveNode},
	{"CDPDOMRequestChildNodes", CDPDOMRequestChildNodes},
	{"CDPDOMRequestNode", CDPDOMRequestNode},
	{"CDPDOMResolveNode", CDPDOMResolveNode},
	{"CDPDOMScrollIntoViewIfNeeded", CDPDOMScrollIntoViewIfNeeded},
	{"CDPDOMSetAttributeValue", CDPDOMSetAttributeValue},
	{"CDPDOMSetAttributesAsText", CDPDOMSetAttributesAsText},
	{"CDPDOMSetFileInputFiles", CDPDOMSetFileInputFiles},
	{"CDPDOMSetNodeName", CDPDOMSetNodeName},
	{"CDPDOMSetNodeValue", CDPDOMSetNodeValue},
	{"CDPDOMSetOuterHTML", CDPDOMSetOuterHTML},
	{"CDPDOMSnapshotCaptureSnapshot", CDPDOMSnapshotCaptureSnapshot},
	{"CDPDOMSnapshotDisable", CDPDOMSnapshotDisable},
	{"CDPDOMSnapshotEnable", CDPDOMSnapshotEnable},
	{"CDPDOMStorageClear", CDPDOMStorageClear},
	{"CDPDOMStorageDisable", CDPDOMStorageDisable},
	{"CDPDOMStorageEnable", CDPDOMStorageEnable},
	{"CDPDOMStorageGetDOMStorageItems", CDPDOMStorageGetDOMStorageItems},
	{"CDPDOMStorageRemoveDOMStorageItem", CDPDOMStorageRemoveDOMStorageItem},
	{"CDPDOMStorageSetDOMStorageItem", CDPDOMStorageSetDOMStorageItem},
	{"CDPDebuggerContinueToLocation", CDPDebuggerContinueToLocation},
	{"CDPDebuggerDisable", CDPDebuggerDisable},
	{"CDPDebuggerDisassembleWasmModule", CDPDebuggerDisassembleWasmModule},
	{"CDPDebuggerEnable", CDPDebuggerEnable},
	{"CDPDebuggerEvaluateOnCallFrame", CDPDebuggerEvaluateOnCallFrame},
	{"CDPDebuggerGetPossibleBreakpoints", CDPDebuggerGetPossibleBreakpoints},
	{"CDPDebuggerGetScriptSource", CDPDebuggerGetScriptSource},
	{"CDPDebuggerGetStackTrace", CDPDebuggerGetStackTrace},
	{"CDPDebuggerPause", CDPDebuggerPause},
	{"CDPDebuggerRestartFrame", CDPDebuggerRestartFrame},
	{"CDPDebuggerResume", CDPDebuggerResume},
	{"CDPDebuggerSearchInContent", CDPDebuggerSearchInContent},
	{"CDPDebuggerSetAsyncCallStackDepth", CDPDebuggerSetAsyncCallStackDepth},
	{"CDPDebuggerSetBreakpoint", CDPDebuggerSetBreakpoint},
	{"CDPDebuggerSetBreakpointByUrl", CDPDebuggerSetBreakpointByUrl},
	{"CDPDebuggerSetBreakpointsActive", CDPDebuggerSetBreakpointsActive},
	{"CDPDebuggerSetInstrumentationBreakpoint", CDPDebuggerSetInstrumentationBreakpoint},
	{"CDPDebuggerSetPauseOnExceptions", CDPDebuggerSetPauseOnExceptions},
	{"CDPDebuggerSetScriptSource", CDPDebuggerSetScriptSource},
	{"CDPDebuggerSetSkipAllPauses", CDPDebuggerSetSkipAllPauses},
	{"CDPDebuggerSetVariableValue", CDPDebuggerSetVariableValue},
	{"CDPDebuggerStepInto", CDPDebuggerStepInto},
	{"CDPDebuggerStepOut", CDPDebuggerStepOut},
	{"CDPDebuggerStepOver", CDPDebuggerStepOver},
	{"CDPEmulationClearDeviceMetricsOverride", CDPEmulationClearDeviceMetricsOverride},
	{"CDPEmulationClearGeolocationOverride", CDPEmulationClearGeolocationOverride},
	{"CDPEmulationClearIdleOverride", CDPEmulationClearIdleOverride},
	{"CDPEmulationSetCPUThrottlingRate", CDPEmulationSetCPUThrottlingRate},
	{"CDPEmulationSetDefaultBackgroundColorOverride", CDPEmulationSetDefaultBackgroundColorOverride},
	{"CDPEmulationSetDeviceMetricsOverride", CDPEmulationSetDeviceMetricsOverride},
	{"CDPEmulationSetEmulatedMedia", CDPEmulationSetEmulatedMedia},
	{"CDPEmulationSetEmulatedOSTextScale", CDPEmulationSetEmulatedOSTextScale},
	{"CDPEmulationSetEmulatedVisionDeficiency", CDPEmulationSetEmulatedVisionDeficiency},
	{"CDPEmulationSetGeolocationOverride", CDPEmulationSetGeolocationOverride},
	{"CDPEmulationSetIdleOverride", CDPEmulationSetIdleOverride},
	{"CDPEmulationSetScriptExecutionDisabled", CDPEmulationSetScriptExecutionDisabled},
	{"CDPEmulationSetTimezoneOverride", CDPEmulationSetTimezoneOverride},
	{"CDPEmulationSetTouchEmulationEnabled", CDPEmulationSetTouchEmulationEnabled},
	{"CDPEmulationSetUserAgentOverride", CDPEmulationSetUserAgentOverride},
	{"CDPExtensionsClearStorageItems", CDPExtensionsClearStorageItems},
	{"CDPExtensionsClearStorageItemsAllTypes", CDPExtensionsClearStorageItemsAllTypes},
	{"CDPExtensionsClearStorageItemsForPrivacy", CDPExtensionsClearStorageItemsForPrivacy},
	{"CDPExtensionsGetAllStorageItems", CDPExtensionsGetAllStorageItems},
	{"CDPExtensionsGetExtensions", CDPExtensionsGetExtensions},
	{"CDPExtensionsGetStorageItems", CDPExtensionsGetStorageItems},
	{"CDPExtensionsGetStorageStats", CDPExtensionsGetStorageStats},
	{"CDPExtensionsLoadUnpacked", CDPExtensionsLoadUnpacked},
	{"CDPExtensionsRemoveCookies", CDPExtensionsRemoveCookies},
	{"CDPExtensionsRemoveIndexedDB", CDPExtensionsRemoveIndexedDB},
	{"CDPExtensionsRemoveLocalStorage", CDPExtensionsRemoveLocalStorage},
	{"CDPExtensionsRemoveStorageDataByAge", CDPExtensionsRemoveStorageDataByAge},
	{"CDPExtensionsRemoveStorageItems", CDPExtensionsRemoveStorageItems},
	{"CDPExtensionsRestoreFromBackup", CDPExtensionsRestoreFromBackup},
	{"CDPExtensionsSetCookies", CDPExtensionsSetCookies},
	{"CDPExtensionsSetIndexedDB", CDPExtensionsSetIndexedDB},
	{"CDPExtensionsSetLocalStorage", CDPExtensionsSetLocalStorage},
	{"CDPExtensionsSetStorageItems", CDPExtensionsSetStorageItems},
	{"CDPExtensionsTriggerAction", CDPExtensionsTriggerAction},
	{"CDPExtensionsTriggerActionWithCallback", CDPExtensionsTriggerActionWithCallback},
	{"CDPExtensionsTriggerActionWithTimeout", CDPExtensionsTriggerActionWithTimeout},
	{"CDPExtensionsTriggerBrowserAction", CDPExtensionsTriggerBrowserAction},
	{"CDPExtensionsTriggerPageAction", CDPExtensionsTriggerPageAction},
	{"CDPExtensionsUninstall", CDPExtensionsUninstall},
	{"CDPFedCMClickDialogButton", CDPFedCMClickDialogButton},
	{"CDPFedCMClickDialogButtonWithValidation", CDPFedCMClickDialogButtonWithValidation},
	{"CDPFedCMClickDialogCancelButton", CDPFedCMClickDialogCancelButton},
	{"CDPFedCMClickDialogConfirmButton", CDPFedCMClickDialogConfirmButton},
	{"CDPFedCMDisable", CDPFedCMDisable},
	{"CDPFedCMDismissDialog", CDPFedCMDismissDialog},
	{"CDPFedCMEnable", CDPFedCMEnable},
	{"CDPFedCMOpenAccountUrl", CDPFedCMOpenAccountUrl},
	{"CDPFedCMOpenConfigUrl", CDPFedCMOpenConfigUrl},
	{"CDPFedCMOpenLoginUrl", CDPFedCMOpenLoginUrl},
	{"CDPFedCMOpenUrl", CDPFedCMOpenUrl},
	{"CDPFedCMResetCooldown", CDPFedCMResetCooldown},
	{"CDPFedCMSelectAccount", CDPFedCMSelectAccount},
	{"CDPFetchCancelAuth", CDPFetchCancelAuth},
	{"CDPFetchContinueRequest", CDPFetchContinueRequest},
	{"CDPFetchContinueWithAuth", CDPFetchContinueWithAuth},
	{"CDPFetchContinueWithCredentials", CDPFetchContinueWithCredentials},
	{"CDPFetchDisable", CDPFetchDisable},
	{"CDPFetchEnable", CDPFetchEnable},
	{"CDPFetchFailRequest", CDPFetchFailRequest},
	{"CDPFetchFulfillRequest", CDPFetchFulfillRequest},
	{"CDPFetchGetResponseBody", CDPFetchGetResponseBody},
	{"CDPFetchGetResponseBodyAsJSON", CDPFetchGetResponseBodyAsJSON},
	{"CDPFetchGetResponseBodyAsString", CDPFetchGetResponseBodyAsString},
	{"CDPFetchTakeResponseBodyAsStream", CDPFetchTakeResponseBodyAsStream},
	{"CDPFetchUseDefaultAuth", CDPFetchUseDefaultAuth},
	{"CDPFileSystemGetDirectory", CDPFileSystemGetDirectory},
	{"CDPHeadlessExperimentalBeginFrame", CDPHeadlessExperimentalBeginFrame},
	{"CDPHeapProfilerAddInspectedHeapObject", CDPHeapProfilerAddInspectedHeapObject},
	{"CDPHeapProfilerCollectGarbage", CDPHeapProfilerCollectGarbage},
	{"CDPHeapProfilerDisable", CDPHeapProfilerDisable},
	{"CDPHeapProfilerEnable", CDPHeapProfilerEnable},
	{"CDPHeapProfilerGetHeapObjectId", CDPHeapProfilerGetHeapObjectId},
	{"CDPHeapProfilerGetObjectByHeapObjectId", CDPHeapProfilerGetObjectByHeapObjectId},
	{"CDPHeapProfilerGetSamplingProfile", CDPHeapProfilerGetSamplingProfile},
	{"CDPHeapProfilerStartSampling", CDPHeapProfilerStartSampling},
	{"CDPHeapProfilerStartTrackingHeapObjects", CDPHeapProfilerStartTrackingHeapObjects},
	{"CDPHeapProfilerStopSampling", CDPHeapProfilerStopSampling},
	{"CDPHeapProfilerStopTrackingHeapObjects", CDPHeapProfilerStopTrackingHeapObjects},
	{"CDPHeapProfilerTakeHeapSnapshot", CDPHeapProfilerTakeHeapSnapshot},
	{"CDPIOClose", CDPIOClose},
	{"CDPIORead", CDPIORead},
	{"CDPIndexedDBClearObjectStore", CDPIndexedDBClearObjectStore},
	{"CDPIndexedDBDeleteDatabase", CDPIndexedDBDeleteDatabase},
	{"CDPIndexedDBDeleteObjectStoreEntries", CDPIndexedDBDeleteObjectStoreEntries},
	{"CDPIndexedDBDisable", CDPIndexedDBDisable},
	{"CDPIndexedDBEnable", CDPIndexedDBEnable},
	{"CDPIndexedDBGetMetadata", CDPIndexedDBGetMetadata},
	{"CDPIndexedDBRequestData", CDPIndexedDBRequestData},
	{"CDPIndexedDBRequestDatabase", CDPIndexedDBRequestDatabase},
	{"CDPIndexedDBRequestDatabaseNames", CDPIndexedDBRequestDatabaseNames},
	{"CDPInputCancelDragging", CDPInputCancelDragging},
	{"CDPInputDispatchDragEvent", CDPInputDispatchDragEvent},
	{"CDPInputDispatchKeyEvent", CDPInputDispatchKeyEvent},
	{"CDPInputDispatchMouseEvent", CDPInputDispatchMouseEvent},
	{"CDPInputDispatchTouchEvent", CDPInputDispatchTouchEvent},
	{"CDPInputEmulateTouchFromMouseEvent", CDPInputEmulateTouchFromMouseEvent},
	{"CDPInputImeSetComposition", CDPInputImeSetComposition},
	{"CDPInputInsertText", CDPInputInsertText},
	{"CDPInputSetIgnoreInputEvents", CDPInputSetIgnoreInputEvents},
	{"CDPInputSetInterceptDrags", CDPInputSetInterceptDrags},
	{"CDPInspectorDisable", CDPInspectorDisable},
	{"CDPInspectorEnable", CDPInspectorEnable},
	{"CDPLayerTreeCompositingReasons", CDPLayerTreeCompositingReasons},
	{"CDPLayerTreeDisable", CDPLayerTreeDisable},
	{"CDPLayerTreeEnable", CDPLayerTreeEnable},
	{"CDPLayerTreeLoadSnapshot", CDPLayerTreeLoadSnapshot},
	{"CDPLayerTreeMakeSnapshot", CDPLayerTreeMakeSnapshot},
	{"CDPLayerTreeProfileSnapshot", CDPLayerTreeProfileSnapshot},
	{"CDPLayerTreeReleaseSnapshot", CDPLayerTreeReleaseSnapshot},
	{"CDPLayerTreeReplaySnapshot", CDPLayerTreeReplaySnapshot},
	{"CDPLayerTreeSnapshotCommandLog", CDPLayerTreeSnapshotCommandLog},
	{"CDPLogClear", CDPLogClear},
	{"CDPLogDisable", CDPLogDisable},
	{"CDPLogEnable", CDPLogEnable},
	{"CDPLogStartViolationsReport", CDPLogStartViolationsReport},
	{"CDPLogStopViolationsReport", CDPLogStopViolationsReport},
	{"CDPMediaDisable", CDPMediaDisable},
	{"CDPMediaEnable", CDPMediaEnable},
	{"CDPMemoryForciblyPurgeJavaScriptMemory", CDPMemoryForciblyPurgeJavaScriptMemory},
	{"CDPMemoryGetAllTimeSamplingProfile", CDPMemoryGetAllTimeSamplingProfile},
	{"CDPMemoryGetBrowserSamplingProfile", CDPMemoryGetBrowserSamplingProfile},
	{"CDPMemoryGetDOMCounters", CDPMemoryGetDOMCounters},
	{"CDPMemoryGetDOMCountersForLeakDetection", CDPMemoryGetDOMCountersForLeakDetection},
	{"CDPMemoryGetSamplingProfile", CDPMemoryGetSamplingProfile},
	{"CDPMemoryPrepareForLeakDetection", CDPMemoryPrepareForLeakDetection},
	{"CDPMemorySetPressureNotificationsSuppressed", CDPMemorySetPressureNotificationsSuppressed},
	{"CDPMemorySimulatePressureNotification", CDPMemorySimulatePressureNotification},
	{"CDPMemoryStartSampling", CDPMemoryStartSampling},
	{"CDPMemoryStopSampling", CDPMemoryStopSampling},
	{"CDPNetworkClearAcceptedEncodingsOverride", CDPNetworkClearAcceptedEncodingsOverride},
	{"CDPNetworkClearBrowserCache", CDPNetworkClearBrowserCache},
	{"CDPNetworkClearBrowserCookies", CDPNetworkClearBrowserCookies},
	{"CDPNetworkConfigureDurableMessages", CDPNetworkConfigureDurableMessages},
	{"CDPNetworkDeleteCookies", CDPNetworkDeleteCookies},
	{"CDPNetworkDisable", CDPNetworkDisable},
	{"CDPNetworkEmulateNetworkConditionsByRule", CDPNetworkEmulateNetworkConditionsByRule},
	{"CDPNetworkEnable", CDPNetworkEnable},
	{"CDPNetworkEnableDeviceBoundSessions", CDPNetworkEnableDeviceBoundSessions},
	{"CDPNetworkEnableReportingApi", CDPNetworkEnableReportingApi},
	{"CDPNetworkFetchSchemefulSite", CDPNetworkFetchSchemefulSite},
	{"CDPNetworkGetCertificate", CDPNetworkGetCertificate},
	{"CDPNetworkGetCookies", CDPNetworkGetCookies},
	{"CDPNetworkGetRequestPostData", CDPNetworkGetRequestPostData},
	{"CDPNetworkGetResponseBody", CDPNetworkGetResponseBody},
	{"CDPNetworkGetResponseBodyForInterception", CDPNetworkGetResponseBodyForInterception},
	{"CDPNetworkGetSecurityIsolationStatus", CDPNetworkGetSecurityIsolationStatus},
	{"CDPNetworkLoadNetworkResource", CDPNetworkLoadNetworkResource},
	{"CDPNetworkOverrideNetworkState", CDPNetworkOverrideNetworkState},
	{"CDPNetworkReplayXHR", CDPNetworkReplayXHR},
	{"CDPNetworkSearchInResponseBody", CDPNetworkSearchInResponseBody},
	{"CDPNetworkSetAcceptedEncodings", CDPNetworkSetAcceptedEncodings},
	{"CDPNetworkSetAttachDebugStack", CDPNetworkSetAttachDebugStack},
	{"CDPNetworkSetBlockedURLs", CDPNetworkSetBlockedURLs},
	{"CDPNetworkSetBypassServiceWorker", CDPNetworkSetBypassServiceWorker},
	{"CDPNetworkSetCacheDisabled", CDPNetworkSetCacheDisabled},
	{"CDPNetworkSetCookie", CDPNetworkSetCookie},
	{"CDPNetworkSetCookieControls", CDPNetworkSetCookieControls},
	{"CDPNetworkSetCookies", CDPNetworkSetCookies},
	{"CDPNetworkSetExtraHTTPHeaders", CDPNetworkSetExtraHTTPHeaders},
	{"CDPNetworkSetUserAgentOverride", CDPNetworkSetUserAgentOverride},
	{"CDPNetworkStreamResourceContent", CDPNetworkStreamResourceContent},
	{"CDPNetworkTakeResponseBodyForInterceptionAsStream", CDPNetworkTakeResponseBodyForInterceptionAsStream},
	{"CDPOverlayDisable", CDPOverlayDisable},
	{"CDPOverlayEnable", CDPOverlayEnable},
	{"CDPOverlayGetGridHighlightObjectsForTest", CDPOverlayGetGridHighlightObjectsForTest},
	{"CDPOverlayGetHighlightObjectForTest", CDPOverlayGetHighlightObjectForTest},
	{"CDPOverlayGetSourceOrderHighlightObjectForTest", CDPOverlayGetSourceOrderHighlightObjectForTest},
	{"CDPOverlayHideHighlight", CDPOverlayHideHighlight},
	{"CDPOverlayHighlightNode", CDPOverlayHighlightNode},
	{"CDPOverlayHighlightQuad", CDPOverlayHighlightQuad},
	{"CDPOverlayHighlightRect", CDPOverlayHighlightRect},
	{"CDPOverlayHighlightSourceOrder", CDPOverlayHighlightSourceOrder},
	{"CDPOverlaySetInspectMode", CDPOverlaySetInspectMode},
	{"CDPOverlaySetPausedInDebuggerMessage", CDPOverlaySetPausedInDebuggerMessage},
	{"CDPOverlaySetShowAdHighlights", CDPOverlaySetShowAdHighlights},
	{"CDPOverlaySetShowContainerQueryOverlays", CDPOverlaySetShowContainerQueryOverlays},
	{"CDPOverlaySetShowDebugBorders", CDPOverlaySetShowDebugBorders},
	{"CDPOverlaySetShowFPSCounter", CDPOverlaySetShowFPSCounter},
	{"CDPOverlaySetShowFlexOverlays", CDPOverlaySetShowFlexOverlays},
	{"CDPOverlaySetShowGridOverlays", CDPOverlaySetShowGridOverlays},
	{"CDPOverlaySetShowHinge", CDPOverlaySetShowHinge},
	{"CDPOverlaySetShowInspectedElementAnchor", CDPOverlaySetShowInspectedElementAnchor},
	{"CDPOverlaySetShowIsolatedElements", CDPOverlaySetShowIsolatedElements},
	{"CDPOverlaySetShowLayoutShiftRegions", CDPOverlaySetShowLayoutShiftRegions},
	{"CDPOverlaySetShowPaintRects", CDPOverlaySetShowPaintRects},
	{"CDPOverlaySetShowScrollBottleneckRects", CDPOverlaySetShowScrollBottleneckRects},
	{"CDPOverlaySetShowScrollSnapOverlays", CDPOverlaySetShowScrollSnapOverlays},
	{"CDPOverlaySetShowViewportSizeOnResize", CDPOverlaySetShowViewportSizeOnResize},
	{"CDPOverlaySetShowWindowControlsOverlay", CDPOverlaySetShowWindowControlsOverlay},
	{"CDPPWAChangeAppUserSettings", CDPPWAChangeAppUserSettings},
	{"CDPPWAGetOsAppState", CDPPWAGetOsAppState},
	{"CDPPWAInstall", CDPPWAInstall},
	{"CDPPWALaunch", CDPPWALaunch},
	{"CDPPWALaunchFilesInApp", CDPPWALaunchFilesInApp},
	{"CDPPWAOpenCurrentPageInApp", CDPPWAOpenCurrentPageInApp},
	{"CDPPWAUninstall", CDPPWAUninstall},
	{"CDPPageAddCompilationCache", CDPPageAddCompilationCache},
	{"CDPPageAddScriptToEvaluateOnNewDocument", CDPPageAddScriptToEvaluateOnNewDocument},
	{"CDPPageBringToFront", CDPPageBringToFront},
	{"CDPPageCaptureScreenshot", CDPPageCaptureScreenshot},
	{"CDPPageCaptureSnapshot", CDPPageCaptureSnapshot},
	{"CDPPageClearCompilationCache", CDPPageClearCompilationCache},
	{"CDPPageClose", CDPPageClose},
	{"CDPPageCrash", CDPPageCrash},
	{"CDPPageCreateIsolatedWorld", CDPPageCreateIsolatedWorld},
	{"CDPPageDisable", CDPPageDisable},
	{"CDPPageEnable", CDPPageEnable},
	{"CDPPageGenerateTestReport", CDPPageGenerateTestReport},
	{"CDPPageGetAdScriptAncestry", CDPPageGetAdScriptAncestry},
	{"CDPPageGetAnnotatedPageContent", CDPPageGetAnnotatedPageContent},
	{"CDPPageGetAppId", CDPPageGetAppId},
	{"CDPPageGetAppManifest", CDPPageGetAppManifest},
	{"CDPPageGetFrameTree", CDPPageGetFrameTree},
	{"CDPPageGetLayoutMetrics", CDPPageGetLayoutMetrics},
	{"CDPPageGetNavigationHistory", CDPPageGetNavigationHistory},
	{"CDPPageGetResourceContent", CDPPageGetResourceContent},
	{"CDPPageHandleJavaScriptDialog", CDPPageHandleJavaScriptDialog},
	{"CDPPageNavigate", CDPPageNavigate},
	{"CDPPageNavigateToHistoryEntry", CDPPageNavigateToHistoryEntry},
	{"CDPPagePrintToPDF", CDPPagePrintToPDF},
	{"CDPPageProduceCompilationCache", CDPPageProduceCompilationCache},
	{"CDPPageReload", CDPPageReload},
	{"CDPPageRemoveScriptToEvaluateOnNewDocument", CDPPageRemoveScriptToEvaluateOnNewDocument},
	{"CDPPageResetNavigationHistory", CDPPageResetNavigationHistory},
	{"CDPPageScreencastFrameAck", CDPPageScreencastFrameAck},
	{"CDPPageSetAdBlockingEnabled", CDPPageSetAdBlockingEnabled},
	{"CDPPageSetBypassCSP", CDPPageSetBypassCSP},
	{"CDPPageSetDocumentContent", CDPPageSetDocumentContent},
	{"CDPPageSetFontFamilies", CDPPageSetFontFamilies},
	{"CDPPageSetFontSizes", CDPPageSetFontSizes},
	{"CDPPageSetInterceptFileChooserDialog", CDPPageSetInterceptFileChooserDialog},
	{"CDPPageSetLifecycleEventsEnabled", CDPPageSetLifecycleEventsEnabled},
	{"CDPPageSetPrerenderingAllowed", CDPPageSetPrerenderingAllowed},
	{"CDPPageSetRPHRegistrationMode", CDPPageSetRPHRegistrationMode},
	{"CDPPageSetSPCTransactionMode", CDPPageSetSPCTransactionMode},
	{"CDPPageSetWebLifecycleState", CDPPageSetWebLifecycleState},
	{"CDPPageStartScreencast", CDPPageStartScreencast},
	{"CDPPageStopLoading", CDPPageStopLoading},
	{"CDPPageStopScreencast", CDPPageStopScreencast},
	{"CDPPageWaitForDebugger", CDPPageWaitForDebugger},
	{"CDPPerformanceDisable", CDPPerformanceDisable},
	{"CDPPerformanceEnable", CDPPerformanceEnable},
	{"CDPPerformanceGetMetrics", CDPPerformanceGetMetrics},
	{"CDPPerformanceTimelineEnable", CDPPerformanceTimelineEnable},
	{"CDPPreloadDisable", CDPPreloadDisable},
	{"CDPPreloadEnable", CDPPreloadEnable},
	{"CDPProfilerDisable", CDPProfilerDisable},
	{"CDPProfilerEnable", CDPProfilerEnable},
	{"CDPProfilerGetBestEffortCoverage", CDPProfilerGetBestEffortCoverage},
	{"CDPProfilerSetSamplingInterval", CDPProfilerSetSamplingInterval},
	{"CDPProfilerStart", CDPProfilerStart},
	{"CDPProfilerStartPreciseCoverage", CDPProfilerStartPreciseCoverage},
	{"CDPProfilerStop", CDPProfilerStop},
	{"CDPProfilerStopPreciseCoverage", CDPProfilerStopPreciseCoverage},
	{"CDPProfilerTakePreciseCoverage", CDPProfilerTakePreciseCoverage},
	{"CDPRuntimeAddBinding", CDPRuntimeAddBinding},
	{"CDPRuntimeAwaitPromise", CDPRuntimeAwaitPromise},
	{"CDPRuntimeCallFunctionOn", CDPRuntimeCallFunctionOn},
	{"CDPRuntimeCompileScript", CDPRuntimeCompileScript},
	{"CDPRuntimeDisable", CDPRuntimeDisable},
	{"CDPRuntimeDiscardConsoleEntries", CDPRuntimeDiscardConsoleEntries},
	{"CDPRuntimeEnable", CDPRuntimeEnable},
	{"CDPRuntimeEvaluate", CDPRuntimeEvaluate},
	{"CDPRuntimeGetExceptionDetails", CDPRuntimeGetExceptionDetails},
	{"CDPRuntimeGetHeapUsage", CDPRuntimeGetHeapUsage},
	{"CDPRuntimeGetIsolateId", CDPRuntimeGetIsolateId},
	{"CDPRuntimeGetProperties", CDPRuntimeGetProperties},
	{"CDPRuntimeGlobalLexicalScopeNames", CDPRuntimeGlobalLexicalScopeNames},
	{"CDPRuntimeQueryObjects", CDPRuntimeQueryObjects},
	{"CDPRuntimeReleaseObject", CDPRuntimeReleaseObject},
	{"CDPRuntimeReleaseObjectGroup", CDPRuntimeReleaseObjectGroup},
	{"CDPRuntimeRemoveBinding", CDPRuntimeRemoveBinding},
	{"CDPRuntimeRunIfWaitingForDebugger", CDPRuntimeRunIfWaitingForDebugger},
	{"CDPRuntimeRunScript", CDPRuntimeRunScript},
	{"CDPRuntimeSetAsyncCallStackDepth", CDPRuntimeSetAsyncCallStackDepth},
	{"CDPRuntimeSetCustomObjectFormatterEnabled", CDPRuntimeSetCustomObjectFormatterEnabled},
	{"CDPRuntimeSetMaxCallStackSizeToCapture", CDPRuntimeSetMaxCallStackSizeToCapture},
	{"CDPRuntimeTerminateExecution", CDPRuntimeTerminateExecution},
	{"CDPSecurityDisable", CDPSecurityDisable},
	{"CDPSecurityEnable", CDPSecurityEnable},
	{"CDPSecuritySetIgnoreCertificateErrors", CDPSecuritySetIgnoreCertificateErrors},
	{"CDPServiceWorkerDeliverPushMessage", CDPServiceWorkerDeliverPushMessage},
	{"CDPServiceWorkerDisable", CDPServiceWorkerDisable},
	{"CDPServiceWorkerDispatchPeriodicSyncEvent", CDPServiceWorkerDispatchPeriodicSyncEvent},
	{"CDPServiceWorkerDispatchSyncEvent", CDPServiceWorkerDispatchSyncEvent},
	{"CDPServiceWorkerEnable", CDPServiceWorkerEnable},
	{"CDPServiceWorkerSetForceUpdateOnPageLoad", CDPServiceWorkerSetForceUpdateOnPageLoad},
	{"CDPServiceWorkerSkipWaiting", CDPServiceWorkerSkipWaiting},
	{"CDPServiceWorkerStartWorker", CDPServiceWorkerStartWorker},
	{"CDPServiceWorkerStopAllWorkers", CDPServiceWorkerStopAllWorkers},
	{"CDPServiceWorkerStopWorker", CDPServiceWorkerStopWorker},
	{"CDPServiceWorkerUnregister", CDPServiceWorkerUnregister},
	{"CDPServiceWorkerUpdateRegistration", CDPServiceWorkerUpdateRegistration},
	{"CDPStorageClearCookies", CDPStorageClearCookies},
	{"CDPStorageClearDataForOrigin", CDPStorageClearDataForOrigin},
	{"CDPStorageClearDataForStorageKey", CDPStorageClearDataForStorageKey},
	{"CDPStorageClearSharedStorageEntries", CDPStorageClearSharedStorageEntries},
	{"CDPStorageClearTrustTokens", CDPStorageClearTrustTokens},
	{"CDPStorageDeleteSharedStorageEntry", CDPStorageDeleteSharedStorageEntry},
	{"CDPStorageDeleteStorageBucket", CDPStorageDeleteStorageBucket},
	{"CDPStorageGetAffectedUrlsForThirdPartyCookieMetadata", CDPStorageGetAffectedUrlsForThirdPartyCookieMetadata},
	{"CDPStorageGetCookies", CDPStorageGetCookies},
	{"CDPStorageGetInterestGroupDetails", CDPStorageGetInterestGroupDetails},
	{"CDPStorageGetRelatedWebsiteSets", CDPStorageGetRelatedWebsiteSets},
	{"CDPStorageGetSharedStorageEntries", CDPStorageGetSharedStorageEntries},
	{"CDPStorageGetSharedStorageMetadata", CDPStorageGetSharedStorageMetadata},
	{"CDPStorageGetStorageKey", CDPStorageGetStorageKey},
	{"CDPStorageGetTrustTokens", CDPStorageGetTrustTokens},
	{"CDPStorageGetUsageAndQuota", CDPStorageGetUsageAndQuota},
	{"CDPStorageOverrideQuotaForOrigin", CDPStorageOverrideQuotaForOrigin},
	{"CDPStorageResetSharedStorageBudget", CDPStorageResetSharedStorageBudget},
	{"CDPStorageRunBounceTrackingMitigations", CDPStorageRunBounceTrackingMitigations},
	{"CDPStorageSendPendingAttributionReports", CDPStorageSendPendingAttributionReports},
	{"CDPStorageSetAttributionReportingLocalTestingMode", CDPStorageSetAttributionReportingLocalTestingMode},
	{"CDPStorageSetAttributionReportingTracking", CDPStorageSetAttributionReportingTracking},
	{"CDPStorageSetCookies", CDPStorageSetCookies},
	{"CDPStorageSetInterestGroupAuctionTracking", CDPStorageSetInterestGroupAuctionTracking},
	{"CDPStorageSetProtectedAudienceKAnonymity", CDPStorageSetProtectedAudienceKAnonymity},
	{"CDPStorageSetSharedStorageEntry", CDPStorageSetSharedStorageEntry},
	{"CDPStorageSetSharedStorageTracking", CDPStorageSetSharedStorageTracking},
	{"CDPStorageSetStorageBucketTracking", CDPStorageSetStorageBucketTracking},
	{"CDPStorageTrackCacheStorageForOrigin", CDPStorageTrackCacheStorageForOrigin},
	{"CDPStorageTrackCacheStorageForStorageKey", CDPStorageTrackCacheStorageForStorageKey},
	{"CDPStorageTrackIndexedDBForOrigin", CDPStorageTrackIndexedDBForOrigin},
	{"CDPStorageTrackIndexedDBForStorageKey", CDPStorageTrackIndexedDBForStorageKey},
	{"CDPStorageUntrackCacheStorageForOrigin", CDPStorageUntrackCacheStorageForOrigin},
	{"CDPStorageUntrackCacheStorageForStorageKey", CDPStorageUntrackCacheStorageForStorageKey},
	{"CDPStorageUntrackIndexedDBForOrigin", CDPStorageUntrackIndexedDBForOrigin},
	{"CDPStorageUntrackIndexedDBForStorageKey", CDPStorageUntrackIndexedDBForStorageKey},
	{"CDPSystemInfoGetFeatureState", CDPSystemInfoGetFeatureState},
	{"CDPSystemInfoGetInfo", CDPSystemInfoGetInfo},
	{"CDPSystemInfoGetProcessInfo", CDPSystemInfoGetProcessInfo},
	{"CDPTargetActivateTarget", CDPTargetActivateTarget},
	{"CDPTargetAttachToTarget", CDPTargetAttachToTarget},
	{"CDPTargetCloseTarget", CDPTargetCloseTarget},
	{"CDPTargetCreateBrowserContext", CDPTargetCreateBrowserContext},
	{"CDPTargetCreateTarget", CDPTargetCreateTarget},
	{"CDPTargetDetachFromTarget", CDPTargetDetachFromTarget},
	{"CDPTargetDisposeBrowserContext", CDPTargetDisposeBrowserContext},
	{"CDPTargetGetBrowserContexts", CDPTargetGetBrowserContexts},
	{"CDPTargetGetTargetInfo", CDPTargetGetTargetInfo},
	{"CDPTargetGetTargets", CDPTargetGetTargets},
	{"CDPTetheringBind", CDPTetheringBind},
	{"CDPTetheringUnbind", CDPTetheringUnbind},
	{"CDPTracingEnd", CDPTracingEnd},
	{"CDPTracingGetCategories", CDPTracingGetCategories},
	{"CDPTracingGetTrackEventDescriptors", CDPTracingGetTrackEventDescriptors},
	{"CDPTracingRecordClockSyncMarker", CDPTracingRecordClockSyncMarker},
	{"CDPTracingRequestMemoryDump", CDPTracingRequestMemoryDump},
	{"CDPTracingStart", CDPTracingStart},
	{"CDPWebAudioDisable", CDPWebAudioDisable},
	{"CDPWebAudioEnable", CDPWebAudioEnable},
	{"CDPWebAudioGetRealtimeData", CDPWebAudioGetRealtimeData},
	{"CDPWebAuthnAddCredential", CDPWebAuthnAddCredential},
	{"CDPWebAuthnAddVirtualAuthenticator", CDPWebAuthnAddVirtualAuthenticator},
	{"CDPWebAuthnClearCredentials", CDPWebAuthnClearCredentials},
	{"CDPWebAuthnDisable", CDPWebAuthnDisable},
	{"CDPWebAuthnEnable", CDPWebAuthnEnable},
	{"CDPWebAuthnGetCredential", CDPWebAuthnGetCredential},
	{"CDPWebAuthnGetCredentials", CDPWebAuthnGetCredentials},
	{"CDPWebAuthnRemoveCredential", CDPWebAuthnRemoveCredential},
	{"CDPWebAuthnRemoveVirtualAuthenticator", CDPWebAuthnRemoveVirtualAuthenticator},
	{"CDPWebAuthnSetAutomaticPresenceSimulation", CDPWebAuthnSetAutomaticPresenceSimulation},
	{"CDPWebAuthnSetCredentialProperties", CDPWebAuthnSetCredentialProperties},
	{"CDPWebAuthnSetResponseOverrideBits", CDPWebAuthnSetResponseOverrideBits},
	{"CDPWebAuthnSetUserVerified", CDPWebAuthnSetUserVerified},
}
