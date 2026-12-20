#import <Cocoa/Cocoa.h>
#import <IOKit/IOKitLib.h>
#import <IOKit/ps/IOPowerSources.h>
#import <IOKit/ps/IOPSKeys.h>
#import <mach/mach.h>
#import <sys/sysctl.h>
#import <dlfcn.h>
#import "native.h"

// Optional Apple Silicon thermal services. Keep the public thermal state
// available even on systems where these IOKit symbols or sensors are absent.
static double sensorTemperature(Sample *sample) {
    static CFTypeRef client;
    static CFArrayRef (*services)(CFTypeRef);
    static CFTypeRef (*property)(CFTypeRef, CFStringRef);
    static CFTypeRef (*readEvent)(CFTypeRef, int64_t, int32_t, int64_t);
    static double (*value)(CFTypeRef, uint32_t);
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        CFTypeRef (*create)(CFAllocatorRef) = dlsym(RTLD_DEFAULT, "IOHIDEventSystemClientCreate");
        void (*match)(CFTypeRef, CFDictionaryRef) = dlsym(RTLD_DEFAULT, "IOHIDEventSystemClientSetMatching");
        services = dlsym(RTLD_DEFAULT, "IOHIDEventSystemClientCopyServices");
        property = dlsym(RTLD_DEFAULT, "IOHIDServiceClientCopyProperty");
        readEvent = dlsym(RTLD_DEFAULT, "IOHIDServiceClientCopyEvent");
        value = dlsym(RTLD_DEFAULT, "IOHIDEventGetFloatValue");
        if (create && match && services && property && readEvent && value) {
            client = create(kCFAllocatorDefault);
            if (client) match(client, (CFDictionaryRef)@{@"PrimaryUsagePage":@0xff00, @"PrimaryUsage":@5});
        }
    });
    if (!client) return 0;
    NSArray *sensors = (NSArray *)services(client);
    double hottest = 0;
    BOOL foundCPU = NO;
    for (id sensor in sensors) {
        NSString *name = [(NSString *)property(sensor, CFSTR("Product")) autorelease];
        if (![name isKindOfClass:NSString.class]) continue;
        BOOL cpu = [name hasPrefix:@"pACC MTR Temp"] || [name hasPrefix:@"eACC MTR Temp"] ||
                   [name hasPrefix:@"pACC Temp"] || [name hasPrefix:@"eACC Temp"];
        if (!cpu && (foundCPU || ![name hasPrefix:@"PMU tdie"])) continue;
        CFTypeRef event = readEvent(sensor, 15, 0, 0);
        if (!event) continue;
        double temp = value(event, 15 << 16);
        CFRelease(event);
        if (temp > 5 && temp < 125 && (temp > hottest || (cpu && !foundCPU))) {
            hottest = temp;
            foundCPU = cpu;
            strlcpy(sample->sensor, name.UTF8String, sizeof(sample->sensor));
        }
    }
    [sensors release];
    return hottest;
}

static void readBattery(Sample *sample) {
    sample->battery = sample->cycles = -1;
    CFTypeRef info = IOPSCopyPowerSourcesInfo();
    if (!info) return;
    CFArrayRef sources = IOPSCopyPowerSourcesList(info);
    for (id source in (NSArray *)sources) {
        NSDictionary *data = (NSDictionary *)IOPSGetPowerSourceDescription(info, source);
        if (![data[@kIOPSTypeKey] isEqualToString:@kIOPSInternalBatteryType]) continue;
        double max = [data[@kIOPSMaxCapacityKey] doubleValue];
        if (max > 0) sample->battery = round(100 * [data[@kIOPSCurrentCapacityKey] doubleValue] / max);
        sample->charging = [data[@kIOPSIsChargingKey] boolValue];
        sample->external = [data[@kIOPSPowerSourceStateKey] isEqualToString:@kIOPSACPowerValue];
        break;
    }
    if (sources) CFRelease(sources);
    CFRelease(info);
    io_service_t battery = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching("AppleSmartBattery"));
    if (battery) {
        NSNumber *cycles = (NSNumber *)IORegistryEntryCreateCFProperty(battery, CFSTR("CycleCount"), NULL, 0);
        if (cycles) sample->cycles = cycles.intValue;
        [cycles release];
        IOObjectRelease(battery);
    }
}

Sample sampleSystem(void) {
    @autoreleasepool {
        Sample sample = {0};
        NSProcessInfo *info = NSProcessInfo.processInfo;
        NSOperatingSystemVersion v = info.operatingSystemVersion;
        snprintf(sample.system, sizeof(sample.system), "macOS %ld.%ld.%ld", (long)v.majorVersion, (long)v.minorVersion, (long)v.patchVersion);
        size_t len = sizeof(sample.chip);
        sysctlbyname("machdep.cpu.brand_string", sample.chip, &len, NULL, 0);
        len = sizeof(sample.model);
        sysctlbyname("hw.model", sample.model, &len, NULL, 0);
        sample.memory = info.physicalMemory;
        sample.thermal = (int)info.thermalState;
        sample.temperature = readCPU(&sample);
        if (!sample.temperature) sample.temperature = sensorTemperature(&sample);
        len = sizeof(sample.pressure);
        sysctlbyname("kern.memorystatus_vm_pressure_level", &sample.pressure, &len, NULL, 0);
        struct xsw_usage swap = {0};
        len = sizeof(swap);
        if (!sysctlbyname("vm.swapusage", &swap, &len, NULL, 0)) sample.swap = swap.xsu_used;
        mach_port_t host = mach_host_self();
        vm_statistics64_data_t vm;
        mach_msg_type_number_t count = HOST_VM_INFO64_COUNT;
        if (host_statistics64(host, HOST_VM_INFO64, (host_info64_t)&vm, &count) == KERN_SUCCESS) {
            int64_t pages = (int64_t)vm.internal_page_count - vm.purgeable_count + vm.wire_count + vm.compressor_page_count;
            if (pages > 0) sample.used = MIN(sample.memory, pages * (uint64_t)vm_kernel_page_size);
        }
        static host_cpu_load_info_data_t previous;
        host_cpu_load_info_data_t cpu;
        count = HOST_CPU_LOAD_INFO_COUNT;
        sample.cpu = -1;
        if (host_statistics(host, HOST_CPU_LOAD_INFO, (host_info_t)&cpu, &count) == KERN_SUCCESS) {
            uint64_t ticks = 0;
            for (int i=0; i<CPU_STATE_MAX; i++) ticks += cpu.cpu_ticks[i] - previous.cpu_ticks[i];
            unsigned idle = cpu.cpu_ticks[CPU_STATE_IDLE] - previous.cpu_ticks[CPU_STATE_IDLE];
            if (previous.cpu_ticks[CPU_STATE_IDLE] && ticks) sample.cpu = 100.0 * (ticks-idle) / ticks;
            previous = cpu;
        }
        mach_port_deallocate(mach_task_self(), host);
        readBattery(&sample);
        return sample;
    }
}

char *appIdentifier(const char *path) {
    @autoreleasepool {
        NSString *dir = [NSString stringWithUTF8String:path];
        NSDictionary *plist = [NSDictionary dictionaryWithContentsOfFile:[dir stringByAppendingPathComponent:@"Contents/Info.plist"]];
        NSString *identifier = plist[@"CFBundleIdentifier"];
        if (![identifier isKindOfClass:NSString.class]) return NULL;
        return strdup(identifier.UTF8String);
    }
}

char *runningIDs(void) {
    @autoreleasepool {
        NSMutableArray *ids = [NSMutableArray array];
        for (NSRunningApplication *app in NSWorkspace.sharedWorkspace.runningApplications) {
            if (app.bundleIdentifier) [ids addObject:app.bundleIdentifier];
        }
        return strdup([ids componentsJoinedByString:@"\n"].UTF8String);
    }
}

char *trashPath(const char *path) {
    @autoreleasepool {
        NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
        NSError *error = nil;
        if ([NSFileManager.defaultManager trashItemAtURL:url resultingItemURL:nil error:&error]) return NULL;
        return strdup((error.localizedDescription ?: @"Не удалось переместить в Корзину").UTF8String);
    }
}

void showInFinder(const char *path) {
    @autoreleasepool {
        NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
        dispatch_async(dispatch_get_main_queue(), ^{
            [NSWorkspace.sharedWorkspace activateFileViewerSelectingURLs:@[url]];
        });
    }
}
void openLoginSettings(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:@"x-apple.systempreferences:com.apple.LoginItems-Settings.extension"]];
    });
}

extern void goSelectMetric(char *metric);
@interface MCMonitor : NSObject
@end
@implementation MCMonitor
- (void)showWindow:(id)sender {
    [NSApp unhide:nil];
    [NSApp activateIgnoringOtherApps:YES];
    for (NSWindow *w in NSApp.windows) {
        if (w.canBecomeMainWindow) {
            [w deminiaturize:nil];
            [w makeKeyAndOrderFront:nil];
            break;
        }
    }
}
- (void)selectMetric:(NSMenuItem *)sender {
    goSelectMetric((char *)[sender.representedObject UTF8String]);
}
- (void)quit:(id)sender { [NSApp terminate:nil]; }
@end

int menuEnabled(void) {
    @autoreleasepool { return [NSUserDefaults.standardUserDefaults boolForKey:@"MonitorPinned"]; }
}


char *iconData(const char *path) {
    @autoreleasepool {
        NSString *file = [NSString stringWithUTF8String:path];
        __block char *encoded = NULL;
        dispatch_sync(dispatch_get_main_queue(), ^{
            NSImage *icon = [NSWorkspace.sharedWorkspace iconForFile:file];
            NSBitmapImageRep *bitmap = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL
                pixelsWide:64 pixelsHigh:64 bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES
                isPlanar:NO colorSpaceName:NSDeviceRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
            [NSGraphicsContext saveGraphicsState];
            NSGraphicsContext.currentContext = [NSGraphicsContext graphicsContextWithBitmapImageRep:bitmap];
            [icon drawInRect:NSMakeRect(0,0,64,64)];
            [NSGraphicsContext restoreGraphicsState];
            NSData *png = [bitmap representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
            if (png) encoded = strdup([png base64EncodedStringWithOptions:0].UTF8String);
            [bitmap release];
        });
        return encoded;
    }
}

int requestQuit(int pid) {
    @autoreleasepool {
        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
        if (!app || app.activationPolicy!=NSApplicationActivationPolicyRegular) return 0;
        return [app terminate] ? 1 : -1;
    }
}

char *preferences(void) {
    @autoreleasepool {
        NSString *value = [NSUserDefaults.standardUserDefaults stringForKey:@"Preferences"];
        return strdup((value ?: @"{}").UTF8String);
    }
}
void savePreferences(const char *json) {
    @autoreleasepool {
        [NSUserDefaults.standardUserDefaults setObject:[NSString stringWithUTF8String:json] forKey:@"Preferences"];
    }
}
int systemEnglish(void) {
    @autoreleasepool { return ![NSLocale.preferredLanguages.firstObject hasPrefix:@"ru"]; }
}

void setGlass(int enabled,int dark) {
    dispatch_async(dispatch_get_main_queue(), ^{
        for (NSWindow *window in NSApp.windows) {
            if (![window.title isEqualToString:@"MacCleaner"] && ![window isKindOfClass:NSClassFromString(@"WailsWindow")]) continue;
            window.appearance = dark<0 ? nil : [NSAppearance appearanceNamed:dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
            NSView *base = window.contentView;
            static NSView *glass = nil;
            if (@available(macOS 26.0,*)) {
                if (!glass) {
                    NSGlassEffectView *surface = [[NSGlassEffectView alloc] initWithFrame:base.bounds];
                    surface.autoresizingMask = NSViewWidthSizable|NSViewHeightSizable;
                    surface.cornerRadius = 20;
                    glass = surface;
                    [base addSubview:glass positioned:NSWindowBelow relativeTo:base.subviews.lastObject];
                }
                glass.hidden = !enabled;
            }
            break;
        }
    });
}

@interface MCChart : NSView
@property(retain) NSArray *points;
@property(copy) NSString *caption;
@end
@implementation MCChart
- (void)dealloc {
    [_points release];
    [_caption release];
    [super dealloc];
}
- (void)drawRect:(NSRect)rect {
    NSDictionary *captionStyle=@{NSFontAttributeName:[NSFont systemFontOfSize:13 weight:NSFontWeightSemibold],
                                 NSForegroundColorAttributeName:NSColor.labelColor};
    [self.caption drawAtPoint:NSMakePoint(14,79) withAttributes:captionStyle];
    NSRect graph=NSMakeRect(15,9,self.bounds.size.width-30,59);
    [[NSColor.controlAccentColor colorWithAlphaComponent:.09] setFill];
    [[NSBezierPath bezierPathWithRoundedRect:graph xRadius:8 yRadius:8] fill];
    NSBezierPath *path=[NSBezierPath bezierPath];
    path.lineWidth=2;
    path.lineJoinStyle=NSLineJoinStyleRound;
    [NSColor.controlAccentColor setStroke];
    for (NSInteger i=0;i<self.points.count;i++) {
        CGFloat x=graph.origin.x+5+(graph.size.width-10)*i/MAX(1,self.points.count-1);
        CGFloat y=graph.origin.y+4+(graph.size.height-8)*[self.points[i] doubleValue];
        if (i==0) [path moveToPoint:NSMakePoint(x,y)];
        else [path lineToPoint:NSMakePoint(x,y)];
    }
    [path stroke];
}
@end

void setMonitor(int enabled,const char *title,const char *items,const char *metric,double fraction,int english) {
    @autoreleasepool {
        NSString *label=[NSString stringWithUTF8String:title];
        NSString *mode=[NSString stringWithUTF8String:metric];
        NSArray *lines=[[NSString stringWithUTF8String:items] componentsSeparatedByString:@"\n"];
        dispatch_async(dispatch_get_main_queue(), ^{
            static NSStatusItem *item;
            static MCMonitor *actions;
            static NSMutableArray *values;
            static NSString *previous;
            if (menuEnabled()!=enabled) [NSUserDefaults.standardUserDefaults setBool:enabled forKey:@"MonitorPinned"];
            if (!enabled) {
                if (item) [NSStatusBar.systemStatusBar removeStatusItem:item];
                [item release];
                item=nil;
                [values removeAllObjects];
                [previous release];
                previous = nil;
                return;
            }
            if (!item) {
                if (!actions) actions=[MCMonitor new];
                if (!values) values=[NSMutableArray new];
                item=[[NSStatusBar.systemStatusBar statusItemWithLength:NSVariableStatusItemLength] retain];
                NSMenu *menu=[[[NSMenu alloc] initWithTitle:@"MacCleaner"] autorelease];
                menu.autoenablesItems=NO;
                NSMenuItem *top=[[[NSMenuItem alloc] initWithTitle:@"" action:nil keyEquivalent:@""] autorelease];
                top.view=[[[MCChart alloc] initWithFrame:NSMakeRect(0,0,286,104)] autorelease];
                [menu addItem:top];
                for (int i=0;i<5;i++) [menu addItemWithTitle:@"" action:nil keyEquivalent:@""];
                [menu addItem:NSMenuItem.separatorItem];
                NSMenuItem *choose = [menu addItemWithTitle:@"" action:nil keyEquivalent:@""];
                NSMenu *choices = [[[NSMenu alloc] initWithTitle:@""] autorelease];
                for (NSString *key in @[@"cpu",@"ram",@"disk",@"heat",@"power",@"icon"]) {
                    NSMenuItem *option = [choices addItemWithTitle:key action:@selector(selectMetric:) keyEquivalent:@""];
                    option.target = actions;
                    option.representedObject = key;
                }
                choose.submenu = choices;
                [menu addItemWithTitle:@"" action:@selector(showWindow:) keyEquivalent:@""].target=actions;
                [menu addItemWithTitle:@"" action:@selector(quit:) keyEquivalent:@""].target=actions;
                item.menu=menu;
            }
            if (![previous isEqualToString:mode]) {
                [values removeAllObjects];
                [previous release];
                previous=[mode copy];
                NSDictionary *symbols=@{@"cpu":@"cpu",@"ram":@"memorychip",@"heat":@"thermometer.medium",
                                        @"power":@"battery.75",@"disk":@"internaldrive"};
                NSImage *icon = [mode isEqualToString:@"icon"] ? [[NSApp.applicationIconImage copy] autorelease] :
                                [NSImage imageWithSystemSymbolName:symbols[mode] accessibilityDescription:mode];
                icon.size=NSMakeSize(19,19);
                item.button.image=icon;
                item.button.imagePosition=label.length ? NSImageLeft : NSImageOnly;
            }
            item.button.enabled=YES;
            item.button.font=[NSFont monospacedDigitSystemFontOfSize:13 weight:NSFontWeightSemibold];
            item.button.title=label;
            item.button.toolTip=lines[0];
            if (fraction>=0) [values addObject:@(MIN(1,fraction))];
            if (values.count>30) [values removeObjectAtIndex:0];
            MCChart *chart=(MCChart *)[item.menu itemAtIndex:0].view;
            chart.points=values;
            chart.caption=lines[0];
            chart.needsDisplay=YES;
            for (int i=1;i<=5;i++) {
                NSMenuItem *row=[item.menu itemAtIndex:i];
                row.attributedTitle=[[[NSAttributedString alloc] initWithString:lines[i] attributes:@{
                    NSFontAttributeName:[NSFont monospacedDigitSystemFontOfSize:13 weight:NSFontWeightMedium],
                    NSForegroundColorAttributeName:NSColor.labelColor}] autorelease];
            }
            NSMenuItem *choose=[item.menu itemAtIndex:7];
            choose.title=english?@"Menu bar indicator":@"Индикатор в строке меню";
            NSArray *titles=english?@[@"CPU",@"Memory",@"Free space",@"Temperature",@"Battery",@"App icon only"]:
                                    @[@"Процессор",@"Память",@"Свободное место",@"Температура",@"Заряд",@"Только иконка"];
            for (NSInteger i=0;i<titles.count;i++) {
                NSMenuItem *option=[choose.submenu itemAtIndex:i];
                option.title=titles[i];
                option.state=[mode isEqualToString:option.representedObject]?NSControlStateValueOn:NSControlStateValueOff;
            }
            [item.menu itemAtIndex:8].title=english?@"Open MacCleaner":@"Открыть MacCleaner";
            [item.menu itemAtIndex:9].title=english?@"Quit MacCleaner":@"Завершить MacCleaner";
        });
    }
}
