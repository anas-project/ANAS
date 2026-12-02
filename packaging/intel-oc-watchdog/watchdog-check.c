// SPDX-License-Identifier: GPL-2.0
/* Explicit real-host checks; --expire deliberately causes a hardware reset. */
#include <errno.h>
#include <fcntl.h>
#include <linux/watchdog.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <time.h>
#include <unistd.h>

static int fd = -1;
static volatile sig_atomic_t cancelled;

static void cancel(int signal_number)
{
	(void)signal_number;
	cancelled = 1;
}

static void stop(void)
{
	if (fd >= 0) {
		int option = WDIOS_DISABLECARD;
		if (ioctl(fd, WDIOC_SETOPTIONS, &option))
			perror("disable watchdog");
		if (write(fd, "V", 1) != 1)
			perror("magic close");
		close(fd);
		fd = -1;
	}
}

static void check(int result, const char *operation)
{
	if (result < 0) {
		perror(operation);
		exit(EXIT_FAILURE);
	}
}

int main(int argc, char **argv)
{
	struct watchdog_info info;
	struct timespec rt, mono;
	int timeout = 300;
	int expire = argc == 2 && !strcmp(argv[1], "--expire");

	if (argc != 2 || (!expire && strcmp(argv[1], "--check"))) {
		fprintf(stderr, "usage: %s --check | --expire (RESETS HOST)\n", argv[0]);
		return EXIT_FAILURE;
	}
	atexit(stop);
	signal(SIGTERM, cancel);
	signal(SIGINT, cancel);
	signal(SIGHUP, cancel);
	fd = open("/dev/watchdog0", O_RDWR | O_CLOEXEC);
	check(fd, "open watchdog0");
	check(ioctl(fd, WDIOC_GETSUPPORT, &info), "get support");
	if (strcmp((char *)info.identity, "intel_oc_wdt")) {
		fprintf(stderr, "unexpected hardware identity\n");
		return EXIT_FAILURE;
	}
	check(ioctl(fd, WDIOC_SETTIMEOUT, &timeout), "set timeout");
	check(ioctl(fd, WDIOC_GETTIMEOUT, &timeout), "get timeout");
	if (timeout != 300)
		return EXIT_FAILURE;
	check(ioctl(fd, WDIOC_KEEPALIVE, NULL), "keepalive");
	clock_gettime(CLOCK_REALTIME, &rt);
	clock_gettime(CLOCK_MONOTONIC, &mono);
	printf("identity=%s timeout=%d options=0x%x epoch=%ld.%09ld uptime=%ld.%09ld mode=%s\n",
	       info.identity, timeout, info.options, rt.tv_sec, rt.tv_nsec,
	       mono.tv_sec, mono.tv_nsec, expire ? "expire" : "check");
	fflush(stdout);
	if (expire) {
		/* Keep the file open: neither systemd nor the watchdog core feeds it. */
		while (!cancelled)
			sleep(1);
		return EXIT_SUCCESS;
	}
	sleep(2);
	check(ioctl(fd, WDIOC_KEEPALIVE, NULL), "second keepalive");
	stop();
	puts("controlled stop completed");
	return EXIT_SUCCESS;
}
