/* TEST_CASES: FILEACCESS-T-027 */
/* SPDX-License-Identifier: GPL-3.0-or-later
 * Home admission using Samba's authenticated session, never %U/%u or a shell.
 * Build against the SAME Samba source/package version as the member server.
 */
#include "includes.h"
#include "smbd/smbd.h"
#include "libcli/security/security.h"
#include "librpc/gen_ndr/auth.h"
#include "anas_home_build.h"
#include <poll.h>
#include <sys/socket.h>
#include <sys/syscall.h>
#include <linux/openat2.h>
#include <linux/close_range.h>

#define HOME_HELPER "/usr/local/bin/anas-samba-file-access"
#define HOME_ROOT "/userdata/Home"
#define FRAME_LIMIT 2048
#define REPLY_LIMIT 1024
#define DEADLINE_MS 35000

static uint32_t get32(const uint8_t *p)
{
	return (uint32_t)p[0] | (uint32_t)p[1] << 8 |
	       (uint32_t)p[2] << 16 | (uint32_t)p[3] << 24;
}

static uint64_t get64(const uint8_t *p)
{
	return (uint64_t)get32(p) | (uint64_t)get32(p + 4) << 32;
}

static void put32(uint8_t *p, uint32_t n)
{
	p[0] = n; p[1] = n >> 8; p[2] = n >> 16; p[3] = n >> 24;
}

static int64_t monotonic_ms(void)
{
	struct timespec now;
	if (clock_gettime(CLOCK_MONOTONIC, &now) != 0) return -1;
	return (int64_t)now.tv_sec * 1000 + now.tv_nsec / 1000000;
}

/* Only this fixed, root-owned ELF is executed. No names or paths become argv
 * syntax, environment overrides, executable selections, or shell commands. */
static int home_exchange(const uint8_t *request, size_t request_size,
			 uint8_t *reply, size_t *reply_size)
{
	int fds[2] = {-1, -1}, executable = -1, status = 0, result = -1;
	pid_t child = -1, waited;
	struct stat st;
	struct sigaction old_action, default_action = {.sa_handler = SIG_DFL};
	bool signal_changed = false, child_reaped = false;
	const char *stage = "deadline";
	int saved_errno;
	int64_t deadline = monotonic_ms();
	size_t used = 0;
	if (deadline < 0 || request_size > FRAME_LIMIT) goto done;
	deadline += DEADLINE_MS;
	stage = "helper-executable";
	executable = open(HOME_HELPER, O_RDONLY | O_NOFOLLOW | O_CLOEXEC);
	if (executable < 0 || fstat(executable, &st) != 0 || !S_ISREG(st.st_mode) ||
	    st.st_uid != 0 || st.st_nlink != 1 || (st.st_mode & 0022) != 0 ||
	    (st.st_mode & 0111) == 0) goto done;
	stage = "helper-socket";
	if (socketpair(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0, fds) != 0) goto done;
	sigemptyset(&default_action.sa_mask);
	if (sigaction(SIGCHLD, &default_action, &old_action) != 0) goto done;
	signal_changed = true;
	stage = "helper-fork";
	child = fork();
	if (child < 0) goto done;
	if (child == 0) {
		char *const argv[] = {HOME_HELPER, "ensure-smb-session", NULL};
		int nullfd;
		close(fds[0]);
		if (setsid() < 0 || dup2(fds[1], STDIN_FILENO) < 0 ||
		    dup2(fds[1], STDOUT_FILENO) < 0) _exit(125);
		nullfd = open("/dev/null", O_WRONLY | O_CLOEXEC);
		if (nullfd < 0 || dup2(nullfd, STDERR_FILENO) < 0) _exit(125);
		/* Close unrelated Samba descriptors on exec; preserve only the fixed
		 * executable fd until fexecve resolves it. Linux close_range CLOEXEC
		 * avoids copying SMB sockets and cached file handles into the helper. */
		if (syscall(SYS_close_range, 3U, ~0U, CLOSE_RANGE_CLOEXEC) != 0) _exit(124);
		fexecve(executable, argv, environ);
		_exit(errno == ENOSYS ? 127 : 126);
	}
	close(fds[1]); fds[1] = -1;
	/* The bounded frame fits the socket buffer. MSG_NOSIGNAL ensures an
	 * early helper failure cannot terminate the serving Samba process. */
	stage = "helper-send";
	if (send(fds[0], request, request_size, MSG_NOSIGNAL) != (ssize_t)request_size ||
	    shutdown(fds[0], SHUT_WR) != 0) goto done;
	stage = "helper-reply";
	for (;;) {
		struct pollfd pollfd = {.fd = fds[0], .events = POLLIN};
		int64_t now = monotonic_ms();
		ssize_t n;
		int ready;
		if (now < 0 || now >= deadline || used == REPLY_LIMIT) goto done;
		ready = poll(&pollfd, 1, (int)(deadline - now));
		if (ready < 0 && errno == EINTR) continue;
		if (ready <= 0 || pollfd.revents & (POLLERR | POLLNVAL)) goto done;
		n = read(fds[0], reply + used, REPLY_LIMIT - used);
		if (n < 0 && errno == EINTR) continue;
		if (n < 0) goto done;
		if (n == 0) break;
		used += (size_t)n;
	}
	stage = "helper-wait";
	for (;;) {
		waited = waitpid(child, &status, WNOHANG);
		if (waited == child) { child = -1; child_reaped = true; break; }
		if (waited < 0 && errno != EINTR) goto done;
		if (monotonic_ms() >= deadline) goto done;
		poll(NULL, 0, 5);
	}
	if (!WIFEXITED(status) || WEXITSTATUS(status) != 0) goto done;
	*reply_size = used;
	result = 0;
done:
	saved_errno = errno;
	if (result != 0) {
		/* Only fixed stages and numeric status are logged. Never log the
		 * frame, account, SID, environment or helper diagnostics. */
		DBG_WARNING("ANAS Home helper rejected stage=%s errno=%d child_exit=%d child_signal=%d\n",
			stage, saved_errno,
			child_reaped && WIFEXITED(status) ? WEXITSTATUS(status) : -1,
			child_reaped && WIFSIGNALED(status) ? WTERMSIG(status) : 0);
	}
	if (child > 0) {
		kill(-child, SIGKILL);
		kill(child, SIGKILL);
		while (waitpid(child, &status, 0) < 0 && errno == EINTR) {}
	}
	if (signal_changed) sigaction(SIGCHLD, &old_action, NULL);
	if (fds[0] >= 0) close(fds[0]);
	if (fds[1] >= 0) close(fds[1]);
	if (executable >= 0) close(executable);
	return result;
}

static int anas_home_connect(vfs_handle_struct *handle, const char *service,
			     const char *user)
{
	const struct auth_session_info *session;
	struct dom_sid_buf sidbuf;
	const char *sid, *account, *domain;
	uint8_t request[FRAME_LIMIT], reply[REPLY_LIMIT];
	size_t lengths[3], offset = 28, reply_size = 0;
	uint32_t uid, gid, path_size;
	char path[REPLY_LIMIT];
	struct stat st;
	struct open_how how = {.flags = O_RDONLY | O_DIRECTORY | O_CLOEXEC,
		.resolve = RESOLVE_BENEATH | RESOLVE_NO_SYMLINKS | RESOLVE_NO_XDEV};
	int root = -1, home = -1, result = -1;
	const char *stage = "connection";
	if (handle == NULL || handle->conn == NULL || service == NULL ||
	    strcmp(service, "Home") != 0 || geteuid() != 0 || getegid() != 0 ||
	    handle->conn->force_user || handle->conn->ipc || handle->conn->printer ||
	    handle->conn->connectpath == NULL || strcmp(handle->conn->connectpath, HOME_ROOT) != 0) goto done;
	stage = "session";
	session = handle->conn->session_info;
	if (session == NULL || session->info == NULL || session->unix_token == NULL ||
	    session->security_token == NULL || session->security_token->num_sids == 0 ||
	    session->info->user_flags & NETLOGON_GUEST || session->unix_info == NULL ||
	    user == NULL || session->unix_info->unix_name == NULL ||
	    strcmp(user, session->unix_info->unix_name) != 0) goto done;
	stage = "identity";
	uid = session->unix_token->uid; gid = session->unix_token->gid;
	account = session->info->account_name; domain = session->info->domain_name;
	sid = dom_sid_str_buf(&session->security_token->sids[0], &sidbuf);
	if (uid == 0 || gid == 0 || uid == UINT32_MAX || gid == UINT32_MAX ||
	    account == NULL || domain == NULL || sid == NULL) goto done;
	lengths[0] = strlen(sid); lengths[1] = strlen(account); lengths[2] = strlen(domain);
	memcpy(request, "ANASSMB1", 8);
	put32(request + 8, uid); put32(request + 12, gid);
	stage = "request";
	for (unsigned i = 0; i < 3; i++) {
		const char *value = i == 0 ? sid : (i == 1 ? account : domain);
		if (lengths[i] == 0 || lengths[i] > FRAME_LIMIT - offset) goto done;
		put32(request + 16 + i * 4, lengths[i]);
		memcpy(request + offset, value, lengths[i]); offset += lengths[i];
	}
	stage = "exchange";
	if (home_exchange(request, offset, reply, &reply_size) != 0) goto done;
	stage = "reply";
	if (reply_size < 36 ||
	    memcmp(reply, "ANASHM01", 8) != 0 || get32(reply + 8) != uid || get32(reply + 12) != gid) goto done;
	path_size = get32(reply + 32);
	if (path_size == 0 || path_size >= sizeof(path) || path_size != reply_size - 36 ||
	    memchr(reply + 36, 0, path_size) != NULL) goto done;
	memcpy(path, reply + 36, path_size); path[path_size] = 0;
	if (strncmp(path, HOME_ROOT "/", sizeof(HOME_ROOT)) != 0 ||
	    strcmp(path + sizeof(HOME_ROOT), account) != 0 || strchr(account, '/') != NULL ||
	    strcmp(account, ".") == 0 || strcmp(account, "..") == 0) goto done;
	stage = "parent";
	root = open(HOME_ROOT, O_RDONLY | O_DIRECTORY | O_CLOEXEC | O_NOFOLLOW);
	if (root < 0 || fstat(root, &st) != 0 || st.st_uid != 0 || st.st_mode & 0022) goto done;
	stage = "home-object";
	home = syscall(SYS_openat2, root, account, &how, sizeof(how));
	if (home < 0 || fstat(home, &st) != 0 || !S_ISDIR(st.st_mode) ||
	    st.st_uid != uid || st.st_gid != gid || (st.st_mode & 07777) != 0700 ||
	    (uint64_t)st.st_dev != get64(reply + 16) || (uint64_t)st.st_ino != get64(reply + 24)) goto done;
	stage = "connection-path";
	if (!set_conn_connectpath(handle->conn, path)) goto done;
	stage = "next-connect";
	result = SMB_VFS_NEXT_CONNECT(handle, service, user);
done:
	if (home >= 0) close(home);
	if (root >= 0) close(root);
	if (result != 0) {
		int saved_errno = errno;
		errno = EACCES;
		DBG_WARNING("ANAS Home rejected stage=%s errno=%d\n", stage, saved_errno);
	}
	return result;
}

static struct vfs_fn_pointers anas_home_fns = {.connect_fn = anas_home_connect};

_PUBLIC_ NTSTATUS samba_init_module(TALLOC_CTX *ctx);
_PUBLIC_ NTSTATUS samba_init_module(TALLOC_CTX *ctx)
{
	(void)ctx;
	if (strcmp(samba_version_string(), ANAS_SAMBA_RUNTIME_VERSION) != 0) {
		return NT_STATUS_REVISION_MISMATCH;
	}
	return smb_register_vfs(SMB_VFS_INTERFACE_VERSION, "anas_home", &anas_home_fns);
}
