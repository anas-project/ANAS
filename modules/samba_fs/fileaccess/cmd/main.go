package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"reflect"
	"syscall"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	samba "github.com/anas-project/ANAS/modules/samba_fs/fileaccess"
)

const requestEnvironment = "ANAS_FILE_ACCESS_REQUEST"
const maxJSONBytes = 65536

type identityResolver interface {
	Resolve(context.Context, string) (samba.Candidate, error)
}

type resolverFactory func(samba.Config) (identityResolver, error)
type preparationFactory func(samba.PreparationConfig) (samba.DirectoryPreparation, error)

func main() {
	var input io.Reader = os.Stdin
	// An env-only invocation from a terminal must not wait for someone to
	// close stdin. A pipe/file is still inspected to reject two inputs.
	if os.Getenv(requestEnvironment) != "" {
		if info, err := os.Stdin.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			input = bytes.NewReader(nil)
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Getenv, input, os.Stdout, os.Stderr,
		func(config samba.Config) (identityResolver, error) { return samba.NewResolver(config) })
	cancel()
	os.Exit(code)
}

func run(ctx context.Context, args []string, getenv func(string) string, input io.Reader, output, diagnostic io.Writer, create resolverFactory) int {
	return runWithPreparation(ctx, args, getenv, input, output, diagnostic, create,
		func(config samba.PreparationConfig) (samba.DirectoryPreparation, error) {
			return samba.NewDirectoryPreparer(config)
		})
}

func runWithPreparation(ctx context.Context, args []string, getenv func(string) string, input io.Reader, output, diagnostic io.Writer, create resolverFactory, prepare preparationFactory) int {
	fail := func(message string, code int) int {
		fmt.Fprintln(diagnostic, message)
		return code
	}
	// Include input/output in the deadline. Closing real standard streams on
	// cancellation interrupts pipes that never send EOF or consume a result.
	// Production streams implement io.Closer; injected in-memory streams do
	// not need interruption.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for _, stream := range []any{input, output, diagnostic} {
		if closer, ok := stream.(io.Closer); ok {
			stopClosing := context.AfterFunc(ctx, func() { _ = closer.Close() })
			defer stopClosing()
		}
	}
	if err := ctx.Err(); err != nil {
		return fail("file access request was canceled or timed out", 1)
	}
	if len(args) == 2 && args[0] == "ensure-share-volume" {
		if os.Geteuid() != 0 || getenv(requestEnvironment) != "" {
			return fail("shared directory preparation is unavailable", 2)
		}
		if err := samba.EnsureShareVolume("/userdata", args[1]); err != nil {
			return fail("shared directory could not be prepared: "+err.Error(), 1)
		}
		return 0
	}
	if len(args) == 1 && args[0] == "ensure-smb-session" {
		if os.Geteuid() != 0 || os.Getegid() != 0 || getenv(requestEnvironment) != "" || input == nil {
			return fail("Samba session adapter is unavailable", 2)
		}
		body, err := io.ReadAll(io.LimitReader(input, samba.SMBSessionMaxBytes+1))
		if err != nil {
			return fail("Samba session input is unavailable", 2)
		}
		session, err := samba.ParseSMBSession(body)
		if err != nil {
			return fail("Samba session input is invalid", 2)
		}
		config, err := samba.ConfigFromEnv(getenv)
		if err != nil {
			return fail("Samba session provider configuration is invalid", 1)
		}
		resolver, err := create(config)
		if err != nil {
			return fail("Samba session identity is unavailable", 1)
		}
		dirs, err := prepare(samba.PreparationConfig{DataRoot: "/userdata", StateRoot: "/var/lib/samba/anas-file-access", HostRoot: getenv("SAMBA_FS_USERDATA_PATH")})
		if err != nil {
			return fail("Samba Home preparation is unavailable", 1)
		}
		provider, err := samba.NewPreparedProvider(resolver, dirs)
		if err != nil {
			return fail("Samba session provider is unavailable", 1)
		}
		home, err := provider.EnsureSMBSession(ctx, config.Workgroup, session)
		if err != nil {
			return fail("Samba session Home could not be verified", 1)
		}
		reply, err := samba.EncodeSMBHome(session, home)
		if err != nil || ctx.Err() != nil {
			return fail("Samba Home result is invalid", 1)
		}
		if n, err := output.Write(reply); err != nil || n != len(reply) {
			return fail("Samba Home result could not be written", 1)
		}
		return 0
	}
	if len(args) != 1 || !(args[0] == "reconcile-home" || args[0] == "inspect-application" || args[0] == "inspect-identity" || args[0] == "ensure" || args[0] == "inspect" || args[0] == "revoke") {
		return fail("usage: anas-samba-file-access <reconcile-home|inspect-application|inspect-identity|ensure|inspect|revoke|ensure-smb-session>", 2)
	}
	raw, err := readRequest(getenv(requestEnvironment), input)
	if err != nil {
		return fail("file identity request input is invalid", 2)
	}
	if args[0] == "inspect-application" {
		if q, e := access.ParseApplicationQuery(raw); e == nil {
			cfg, e := samba.ConfigFromEnv(getenv)
			if e != nil {
				return fail("application directory unavailable", 1)
			}
			cfg.ApplicationConsumer = q.Consumer
			cfg.AdministratorOnly = q.Schema == access.AdministratorSchema
			resolver, e := create(cfg)
			if e != nil {
				return fail("application resolver unavailable", 1)
			}
			c, e := resolver.Resolve(ctx, q.Anchor)
			if e != nil || ctx.Err() != nil || c.Identity.Anchor != q.Anchor || c.Identity.Validate() != nil || c.Mapping.Validate() != nil {
				return fail("application access unverified", 1)
			}
			if json.NewEncoder(output).Encode(access.ApplicationAccess{Query: q, Allowed: true}) != nil {
				return fail("application result unavailable", 1)
			}
			return 0
		}
		return fail("invalid application query", 2)
	}
	request, err := access.ParseRequest(raw)
	if err != nil {
		return fail("file identity request does not satisfy the contract", 2)
	}
	if err := ctx.Err(); err != nil {
		return fail("file access request was canceled or timed out", 1)
	}
	if args[0] == "revoke" {
		// No AD lookup: a deleted/disabled identity must still be revocable.
		// No directory mutation: files, Home claims and other consumers remain.
		ack, err := access.AcknowledgeProviderRevocation(request)
		if err != nil || json.NewEncoder(output).Encode(ack) != nil {
			return fail("Provider revocation could not be acknowledged", 1)
		}
		return 0
	}
	config, err := samba.ConfigFromEnv(getenv)
	if err != nil {
		return fail("file identity provider configuration is unavailable or invalid", 1)
	}
	if request.Context.RequireApplicationGroup {
		config.ApplicationConsumer = request.Context.Consumer
	}
	resolver, err := create(config)
	if err != nil {
		return fail("file identity provider cannot be initialized", 1)
	}
	reconcile := args[0] == "reconcile-home"
	if reconcile && (!request.Context.RequireApplicationGroup || request.Spec.Scope != "personal") {
		return fail("invalid Home reconciliation scope", 2)
	}
	if args[0] != "inspect-identity" && !reconcile {
		// These paths belong to the Module deployment, not the JSON request or
		// command-line caller. The host root is a scoped Module environment fact.
		directories, err := prepare(samba.PreparationConfig{
			DataRoot: "/userdata", StateRoot: "/var/lib/samba/anas-file-access", HostRoot: getenv("SAMBA_FS_USERDATA_PATH"),
		})
		if err != nil {
			return fail("file preparation configuration is unavailable or unsupported", 1)
		}
		provider, err := samba.NewPreparedProvider(resolver, directories)
		if err != nil {
			return fail("file preparation provider cannot be initialized", 1)
		}
		var result access.Result
		if args[0] == "ensure" {
			result, err = provider.Ensure(ctx, request)
		} else {
			result, err = provider.Inspect(ctx, request)
		}
		if err != nil {
			return fail("file directory preparation could not be verified", 1)
		}
		return writeResult(ctx, result, output, diagnostic)
	}
	candidate, err := resolver.Resolve(ctx, request.Spec.Actor)
	if err != nil || ctx.Err() != nil {
		// Directory responses and child stderr never cross this boundary.
		return fail("file identity could not be verified", 1)
	}
	digest, err := request.Spec.Digest()
	if err != nil {
		return fail("file identity request does not satisfy the contract", 2)
	}
	result := access.Result{
		APIVersion: access.APIVersion, Stage: access.StageIdentityResolved, SpecDigest: digest,
		Context: request.Context, Identity: candidate.Identity, Mapping: candidate.Mapping,
	}
	if request.Context.RequireApplicationGroup {
		result.HomeLabel = candidate.AccountName
	}
	if err := result.Validate(request); err != nil {
		return fail("file identity observation does not satisfy the contract", 1)
	}
	if reconcile {
		directories, err := prepare(samba.PreparationConfig{DataRoot: "/userdata", StateRoot: "/var/lib/samba/anas-file-access", HostRoot: getenv("SAMBA_FS_USERDATA_PATH")})
		mover, ok := directories.(interface {
			ReconcileHome(context.Context, samba.Candidate) error
		})
		if err != nil || !ok || result.HomeLabel == "" || mover.ReconcileHome(ctx, candidate) != nil {
			return fail("Home reconciliation not confirmed", 1)
		}
		after, err := resolver.Resolve(ctx, request.Spec.Actor)
		if err != nil || !reflect.DeepEqual(candidate, after) {
			return fail("Home identity changed during reconciliation", 1)
		}
	}
	return writeResult(ctx, result, output, diagnostic)
}

func writeResult(ctx context.Context, result access.Result, output, diagnostic io.Writer) int {
	fail := func(message string) int {
		fmt.Fprintln(diagnostic, message)
		return 1
	}
	if ctx.Err() != nil {
		return fail("file access request was canceled or timed out")
	}
	body, err := json.Marshal(result)
	if err != nil || len(body)+1 > maxJSONBytes {
		return fail("file identity result cannot be encoded")
	}
	body = append(body, '\n')
	if n, err := output.Write(body); err != nil || n != len(body) || ctx.Err() != nil {
		return fail("file identity result cannot be written")
	}
	return 0
}

func readRequest(environment string, input io.Reader) ([]byte, error) {
	if len(environment) > maxJSONBytes {
		return nil, errors.New("request exceeds limit")
	}
	if input == nil {
		input = bytes.NewReader(nil)
	}
	raw, err := io.ReadAll(io.LimitReader(input, maxJSONBytes+1))
	if err != nil || len(raw) > maxJSONBytes {
		return nil, errors.New("request input is unavailable or too large")
	}
	if environment != "" {
		if len(bytes.TrimSpace(raw)) != 0 {
			return nil, errors.New("request has two input sources")
		}
		return []byte(environment), nil
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("request is missing")
	}
	return raw, nil
}
