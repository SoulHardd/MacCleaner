#import <IOKit/IOKitLib.h>
#import <Foundation/Foundation.h>
#import "native.h"

// Read-only AppleSMC request ABI. Only use named CPU keys for matching chips.
// Sensor map references are in README.md.
typedef struct {
    uint32_t key;
    uint8_t reserved[24];
    uint32_t length, type;
    uint8_t attributes, padding[3], result, status, command, align;
    uint32_t index;
    uint8_t bytes[32];
} MCRequest;
_Static_assert(sizeof(MCRequest)==80, "SMC request layout changed");

static BOOL readFloat(io_connect_t connection, const char *name, float *value) {
    MCRequest request = {0}, response = {0};
    for (int i=0;i<4;i++) request.key=(request.key<<8)|name[i];
    request.command=9;
    size_t size=sizeof(response);
    if (IOConnectCallStructMethod(connection,2,&request,sizeof(request),&response,&size)!=KERN_SUCCESS ||
        response.result || response.length!=4 || response.type!=0x666c7420) return NO;
    request.length=4;
    request.type=response.type;
    request.attributes=response.attributes;
    request.command=5;
    size=sizeof(response);
    if (IOConnectCallStructMethod(connection,2,&request,sizeof(request),&response,&size)!=KERN_SUCCESS ||
        response.result || size<52) return NO;
    memcpy(value,response.bytes,4);
    return *value>5 && *value<125;
}

double readCPU(Sample *sample) {
    static io_connect_t connection;
    static dispatch_once_t once;
    dispatch_once(&once,^{
        io_service_t service=IOServiceGetMatchingService(kIOMainPortDefault,IOServiceMatching("AppleSMC"));
        if (!service) return;
        if (IOServiceOpen(service,mach_task_self(),0,&connection)!=KERN_SUCCESS) connection=0;
        IOObjectRelease(service);
    });
    if (!connection) return 0;
    const char *suffixes=NULL;
    if (!strcmp(sample->chip,"Apple M5")) suffixes="04CGXay8KUdgjm";
    if (!strcmp(sample->chip,"Apple M4")) suffixes="159DVYbe";
    if (!strcmp(sample->chip,"Apple M2")) suffixes="159DXbfj";
    if (!strcmp(sample->chip,"Apple M1")) suffixes="15DHLPXb";
    if (!suffixes) return 0;
    double peak=0;
    char key[]="Tp00";
    for (const char *c=suffixes;*c;c++) {
        key[3]=*c;
        float temp;
        if (readFloat(connection,key,&temp) && temp>peak) {
            peak=temp;
            strlcpy(sample->sensor,key,sizeof(sample->sensor));
        }
    }
    return peak;
}
