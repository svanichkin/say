int appleOpen(const char *path);
const char *appleError(void);
void appleWindow(int on);
void appleEvent(const char *name, const char *args, void *bytes, long n);
int appleGPU(int id, void *surface);
