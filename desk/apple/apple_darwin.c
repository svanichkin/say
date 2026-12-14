//go:build darwin && !ios

// The library of the system look's screens (Swift), opened as Say runs: what
// it exports (mac/Window.swift, mac/Bridge.swift).
#include <dlfcn.h>
#include <stddef.h>
#include "apple_darwin.h"

extern char *appleCall(char *name, char *args, void **bytes, long *n);

static void (*start)(char *(*)(const char *, const char *, void **, long *));
static void (*gpu)(int, void *);
static void (*window)(int);
static void (*event)(const char *, const char *, void *, long);

int appleOpen(const char *path) {
	void *lib = dlopen(path, RTLD_NOW | RTLD_LOCAL);
	if (!lib) {
		return 0;
	}
	start = dlsym(lib, "sayStart");
	window = dlsym(lib, "sayWindow");
	gpu = dlsym(lib, "sayGPU");
	event = dlsym(lib, "sayEvent");
	if (!start || !window || !event) {
		return 0;
	}
	start((char *(*)(const char *, const char *, void **, long *))appleCall);
	return 1;
}

const char *appleError(void) { return dlerror(); }
void appleWindow(int on) { window(on); }
void appleEvent(const char *name, const char *args, void *bytes, long n) { event(name, args, bytes, n); }

int appleGPU(int id, void *surface) {
	if (!gpu) return 0;
	if (surface) gpu(id, surface);
	return 1;
}
