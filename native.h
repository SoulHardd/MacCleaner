#include <stdlib.h>
typedef struct {
    double cpu, temperature;
    unsigned long long memory, used, swap;
    int pressure, thermal, battery, charging, external, cycles;
    char chip[128], model[128], system[64], sensor[96];
} Sample;
double readCPU(Sample *sample);
Sample sampleSystem(void);
char *appIdentifier(const char *path);
char *runningIDs(void);
char *trashPath(const char *path);
int menuEnabled(void);
char *iconData(const char *path);
int requestQuit(int pid);
void setMonitor(int enabled, const char *title, const char *items, const char *metric, double fraction, int english);
char *preferences(void);
void savePreferences(const char *json);
int systemEnglish(void);
void setGlass(int enabled,int dark);
void showInFinder(const char *path);
void openLoginSettings(void);
