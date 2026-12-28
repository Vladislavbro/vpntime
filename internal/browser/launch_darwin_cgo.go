//go:build darwin && cgo

package browser

/*
#cgo darwin CFLAGS: -x objective-c -fobjc-arc
#cgo darwin LDFLAGS: -framework AppKit

#import <AppKit/AppKit.h>
#import <stdlib.h>
#import <string.h>

static pid_t launchAppViaWorkspace(const char *appPathCStr, const char *tzCStr, char **argv, int argc, char **errOut) {
	@autoreleasepool {
		NSString *appPath = [NSString stringWithUTF8String:appPathCStr];
		if (appPath == nil || appPath.length == 0) {
			if (errOut != NULL) {
				*errOut = strdup("invalid app bundle path");
			}
			return -1;
		}
		NSURL *appURL = [NSURL fileURLWithPath:appPath isDirectory:YES];

		NSWorkspaceOpenConfiguration *config = [NSWorkspaceOpenConfiguration configuration];
		config.createsNewApplicationInstance = YES;
		config.activates = YES;
		config.addsToRecentItems = NO;

		NSMutableArray<NSString *> *nsArgs = [NSMutableArray arrayWithCapacity:(NSUInteger)argc];
		for (int i = 0; i < argc; i++) {
			if (argv[i] != NULL) {
				NSString *arg = [NSString stringWithUTF8String:argv[i]];
				if (arg != nil) {
					[nsArgs addObject:arg];
				}
			}
		}
		config.arguments = nsArgs;

		if (tzCStr != NULL && tzCStr[0] != '\0') {
			NSString *tz = [NSString stringWithUTF8String:tzCStr];
			if (tz != nil) {
				config.environment = @{ @"TZ": tz };
			}
		}

		__block pid_t resultPID = -1;
		__block NSString *resultErr = nil;
		dispatch_semaphore_t sem = dispatch_semaphore_create(0);

		[[NSWorkspace sharedWorkspace] openApplicationAtURL:appURL
											  configuration:config
										  completionHandler:^(NSRunningApplication *app, NSError *error) {
			if (error != nil) {
				resultErr = [error localizedDescription];
			} else if (app != nil && app.processIdentifier > 0) {
				resultPID = app.processIdentifier;
			} else {
				resultErr = @"LaunchServices did not return a running application PID";
			}
			dispatch_semaphore_signal(sem);
		}];

		dispatch_time_t timeout = dispatch_time(DISPATCH_TIME_NOW, (int64_t)(15 * NSEC_PER_SEC));
		if (dispatch_semaphore_wait(sem, timeout) != 0) {
			if (errOut != NULL) {
				*errOut = strdup("timed out waiting for LaunchServices");
			}
			return -1;
		}

		if (resultPID <= 0) {
			if (errOut != NULL) {
				const char *msg = resultErr != nil ? [resultErr UTF8String] : "failed to launch application";
				*errOut = strdup(msg != NULL ? msg : "failed to launch application");
			}
			return -1;
		}

		return resultPID;
	}
}
*/
import "C"

import (
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

func startBrowserProcess(b Browser, args []string, tz string) (*Process, error) {
	bundle := appBundlePath(b.Path)
	if bundle == "" {
		return startDirectProcess(b, args, tz)
	}

	pid, err := launchViaWorkspace(bundle, tz, args)
	if err != nil {
		return nil, fmt.Errorf("start %s: %w", b.Name, err)
	}

	return &Process{
		waitFn: func() error {
			return waitForPID(pid)
		},
		terminateFn: func() bool {
			err := syscall.Kill(pid, syscall.SIGTERM)
			return err == nil
		},
		killFn: func() error {
			err := syscall.Kill(pid, syscall.SIGKILL)
			if errors.Is(err, syscall.ESRCH) {
				return nil
			}
			return err
		},
	}, nil
}

func launchViaWorkspace(bundlePath, tz string, args []string) (int, error) {
	cBundle := C.CString(bundlePath)
	defer C.free(unsafe.Pointer(cBundle))

	var cTZ *C.char
	if tz != "" {
		cTZ = C.CString(tz)
		defer C.free(unsafe.Pointer(cTZ))
	}

	var cArgv **C.char
	argc := len(args)
	if argc > 0 {
		ptrSize := unsafe.Sizeof((*C.char)(nil))
		raw := C.malloc(C.size_t(argc) * C.size_t(ptrSize))
		if raw == nil {
			return 0, errors.New("out of memory allocating argv")
		}
		defer C.free(raw)

		slice := unsafe.Slice((**C.char)(raw), argc)
		for i, arg := range args {
			cs := C.CString(arg)
			slice[i] = cs
		}
		defer func() {
			for i := 0; i < argc; i++ {
				if slice[i] != nil {
					C.free(unsafe.Pointer(slice[i]))
				}
			}
		}()
		cArgv = (**C.char)(raw)
	}

	var cErr *C.char
	pid := C.launchAppViaWorkspace(cBundle, cTZ, cArgv, C.int(argc), &cErr)
	if cErr != nil {
		defer C.free(unsafe.Pointer(cErr))
	}
	if pid <= 0 {
		if cErr != nil {
			return 0, errors.New(C.GoString(cErr))
		}
		return 0, errors.New("failed to launch application via LaunchServices")
	}
	return int(pid), nil
}

func waitForPID(pid int) error {
	if pid <= 0 {
		return nil
	}

	kq, err := syscall.Kqueue()
	if err != nil {
		return pollWaitPID(pid)
	}
	defer syscall.Close(kq)

	changes := []syscall.Kevent_t{{
		Ident:  uint64(pid),
		Filter: syscall.EVFILT_PROC,
		Flags:  syscall.EV_ADD | syscall.EV_ONESHOT,
		Fflags: syscall.NOTE_EXIT,
	}}

	for {
		_, err := syscall.Kevent(kq, changes, nil, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		if err != nil {
			return pollWaitPID(pid)
		}
		break
	}

	events := make([]syscall.Kevent_t, 1)
	for {
		n, err := syscall.Kevent(kq, nil, events, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return pollWaitPID(pid)
		}
		if n > 0 {
			return nil
		}
	}
}

func pollWaitPID(pid int) error {
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
}
